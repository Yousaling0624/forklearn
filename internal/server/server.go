package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"forklearn/internal/store"
	"forklearn/internal/ui"
	"forklearn/static"
)

// Server serves the Hypermedia UI (templ + HTMX) and SSE endpoints over local HTTP.
type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

// New creates a configured HTTP handler backed by the SQLite store.
func New(st *store.Store) (*Server, error) {
	s := &Server{
		store: st,
		mux:   http.NewServeMux(),
	}

	staticFS, err := fs.Sub(static.Assets, ".")
	if err != nil {
		return nil, fmt.Errorf("init embedded static fs: %w", err)
	}

	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("GET /nodes/{id}", s.handleGetNode)
	s.mux.HandleFunc("POST /nodes/{id}/done", s.handleMarkDone)
	s.mux.HandleFunc("POST /nodes/{id}/fork", s.handleCreateFork)

	return s, nil
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	course, roots, active, err := s.loadActiveCourse(ctx)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, fmt.Sprintf("加载课程失败：%v", err))
		return
	}

	var crumbs []*store.Node
	if active != nil {
		crumbs = append(crumbs, active)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = ui.Layout(ui.PageData{
		CourseTitle: course.Title,
		Roots:       roots,
		ActiveNode:  active,
		Breadcrumbs: crumbs,
	}).Render(ctx, w)
}

func (s *Server) handleGetNode(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	node, err := s.store.GetNode(ctx, id)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "未找到对应的学习节点。")
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if node.NodeType == store.NodeTypeFork {
		_ = ui.ForkBody(node).Render(ctx, w)
		return
	}
	_ = ui.Reader(node).Render(ctx, w)
}

func (s *Server) handleMarkDone(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	node, err := s.store.GetNode(ctx, id)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "未找到对应的学习节点。")
		return
	}

	if err := s.store.MarkNodeDone(ctx, id, true); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "更新学习状态失败。")
		return
	}

	flat, err := s.store.ListCourseNodes(ctx, node.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "刷新学习树失败。")
		return
	}
	roots := store.BuildTree(flat)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = ui.Tree(roots, id).Render(ctx, w)
}

func (s *Server) handleCreateFork(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	parentID := r.PathValue("id")
	if err := r.ParseForm(); err != nil {
		s.renderError(w, r, http.StatusBadRequest, "无法解析提问表单。")
		return
	}
	question := strings.TrimSpace(r.FormValue("question"))
	if question == "" {
		s.renderError(w, r, http.StatusBadRequest, "请输入 Fork 提问内容。")
		return
	}

	parent, err := s.store.GetNode(ctx, parentID)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "未找到要分叉的主干节点。")
		return
	}

	forkNode := store.Node{
		ID:       "fork-" + shortID(),
		CourseID: parent.CourseID,
		ParentID: parent.ID,
		NodeType: store.NodeTypeFork,
		Title:    question,
		ContentMD: fmt.Sprintf(
			"已从节点 **%s** 创建独立 Fork 分支。\n\n> 接入 `pi --mode rpc` 后，此处将通过 SSE 流式返回基于课程只读教材生成的答疑内容。",
			parent.Title,
		),
	}
	if err := s.store.CreateNode(ctx, forkNode); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "创建 Fork 节点失败。")
		return
	}

	flat, err := s.store.ListCourseNodes(ctx, parent.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "刷新学习树失败。")
		return
	}
	roots := store.BuildTree(flat)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = ui.ForkBody(&forkNode).Render(ctx, w)
	_, _ = fmt.Fprint(w, `<nav id="learning-tree" class="sidebar-scroll" hx-swap-oob="outerHTML">`)
	_ = ui.Tree(roots, forkNode.ID).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</nav>`)
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = ui.ErrorNotice(msg).Render(r.Context(), w)
}

func (s *Server) loadActiveCourse(ctx context.Context) (store.Course, []*store.Node, *store.Node, error) {
	courses, err := s.store.ListCourses(ctx)
	if err != nil {
		return store.Course{}, nil, nil, err
	}

	var course store.Course
	if len(courses) == 0 {
		course, err = s.seedWelcomeCourse(ctx)
		if err != nil {
			return store.Course{}, nil, nil, err
		}
	} else {
		course = courses[0]
	}

	flat, err := s.store.ListCourseNodes(ctx, course.ID)
	if err != nil {
		return store.Course{}, nil, nil, err
	}
	roots := store.BuildTree(flat)

	var active *store.Node
	if len(roots) > 0 {
		active = roots[0]
	}
	return course, roots, active, nil
}

func (s *Server) seedWelcomeCourse(ctx context.Context) (store.Course, error) {
	course := store.Course{
		ID:          "welcome",
		Title:       "ForkLearn 快速入门",
		Description: "本地优先的树状深度学习工作流示例",
		WorkDir:     "workspaces/course_welcome",
	}
	if err := s.store.CreateCourse(ctx, course); err != nil {
		return store.Course{}, err
	}

	welcomeNodes := []store.Node{
		{
			ID:         "c1",
			CourseID:   course.ID,
			NodeType:   store.NodeTypeTrunk,
			Title:      "核心理念：主干与 Fork",
			OrderIndex: 1,
			IsDone:     true,
			ContentMD:  "# 核心理念：主干与 Fork\n\n在学习复杂课程时，线性对话很容易被临时追问打断上下文。**ForkLearn** 将课程大纲沉淀为左侧的**学习主干**，并在任意章节支持一键 **Fork 提问**，把答疑隔离在独立分支中。\n\n- **只读沙箱**：底层挂载 `pi --mode rpc --tools read,grep,find,ls`，确保本地教材不被误改。\n- **单二进制交付**：Go + `templ` + HTMX + Alpine.js + 原生 CSS，零 `node_modules`。",
		},
		{
			ID:         "c2",
			CourseID:   course.ID,
			NodeType:   store.NodeTypeTrunk,
			Title:      "导入教材与生成学习树",
			OrderIndex: 2,
			ContentMD:  "# 导入教材与生成学习树\n\n将 PDF、PPTX、DOCX 或 Markdown 资料导入课程目录后，系统通过 `MarkItDown` 或 `MinerU` 清洗为干净的 Markdown 存入 `workspaces/course_{id}/docs/`，再由 Pi 生成结构化的学习主干。\n\n你可以点击右下角按钮发起一条 Fork 提问，体验左侧学习树实时长出赭石色虚线分支。",
		},
		{
			ID:         "f1",
			CourseID:   course.ID,
			ParentID:   "c2",
			NodeType:   store.NodeTypeFork,
			Title:      "为什么需要 Branch Summary 回溯？",
			OrderIndex: 1,
			ContentMD:  "当你在某个知识点上展开多轮追问并彻底搞懂后，**Branch Summary** 会把这段分支答疑浓缩为一句话挂回主干，既避免冗长对话污染后续章节的上下文，又能让 AI 知道你已经补齐了这个盲区。",
		},
	}

	for _, n := range welcomeNodes {
		if err := s.store.CreateNode(ctx, n); err != nil {
			return store.Course{}, err
		}
	}
	return course, nil
}

func shortID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
