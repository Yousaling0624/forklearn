package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"forklearn/internal/ingest"
	"forklearn/internal/pi"
	"forklearn/internal/store"
	"forklearn/internal/ui"
	"forklearn/static"
)

// Server serves the Hypermedia UI (templ + HTMX) and SSE endpoints over local HTTP.
type Server struct {
	store      *store.Store
	dataDir    string
	mux        *http.ServeMux
	piMgr      *pi.Manager
	streams    *streamHub
	baseCtx    context.Context
	baseCancel context.CancelFunc
}

// New creates a configured HTTP handler backed by the SQLite store.
func New(st *store.Store, dataDir string) (*Server, error) {
	if dataDir == "" {
		dataDir = "workspaces"
	}
	baseCtx, baseCancel := context.WithCancel(context.Background())
	s := &Server{
		store:      st,
		dataDir:    dataDir,
		mux:        http.NewServeMux(),
		piMgr:      pi.NewManager(),
		streams:    newStreamHub(),
		baseCtx:    baseCtx,
		baseCancel: baseCancel,
	}

	staticFS, err := fs.Sub(static.Assets, ".")
	if err != nil {
		baseCancel()
		return nil, fmt.Errorf("init embedded static fs: %w", err)
	}

	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("GET /courses/{id}", s.handleCourse)
	s.mux.HandleFunc("POST /courses", s.handleCreateCourse)
	s.mux.HandleFunc("GET /nodes/{id}", s.handleGetNode)
	s.mux.HandleFunc("POST /nodes/{id}/done", s.handleMarkDone)
	s.mux.HandleFunc("POST /nodes/{id}/fork", s.handleCreateFork)
	s.mux.HandleFunc("GET /nodes/{id}/stream", s.handleNodeStream)
	s.mux.HandleFunc("POST /nodes/{id}/return", s.handleReturnToTrunk)

	return s, nil
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// Close gracefully stops active SSE streams and any running Pi child process.
func (s *Server) Close() error {
	if s.baseCancel != nil {
		s.baseCancel()
	}
	if s.streams != nil {
		s.streams.closeAll()
	}
	if s.piMgr != nil {
		return s.piMgr.Close()
	}
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.renderCoursePage(w, r, "")
}

func (s *Server) handleCourse(w http.ResponseWriter, r *http.Request) {
	s.renderCoursePage(w, r, r.PathValue("id"))
}

func (s *Server) renderCoursePage(w http.ResponseWriter, r *http.Request, requestedCourseID string) {
	ctx := r.Context()
	course, courses, roots, active, err := s.loadCourseView(ctx, requestedCourseID)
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
		Course:      course,
		Courses:     courses,
		Roots:       roots,
		ActiveNode:  active,
		Breadcrumbs: crumbs,
	}).Render(ctx, w)
}

func (s *Server) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		if errForm := r.ParseForm(); errForm != nil {
			s.renderError(w, r, http.StatusBadRequest, "无法解析新建课程表单。")
			return
		}
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		s.renderError(w, r, http.StatusBadRequest, "请输入课程名称。")
		return
	}
	description := strings.TrimSpace(r.FormValue("description"))
	pastedMD := strings.TrimSpace(r.FormValue("markdown"))
	tool := ingest.Tool(strings.TrimSpace(r.FormValue("tool")))
	if tool == "" {
		tool = ingest.ToolMarkItDown
	}

	courseID := "c-" + shortID()
	workDir := filepath.Join(s.dataDir, "course_"+courseID)
	docsDir := filepath.Join(workDir, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, fmt.Sprintf("创建课程目录失败：%v", err))
		return
	}

	var combinedMD strings.Builder
	if file, header, err := r.FormFile("material"); err == nil && header != nil && header.Filename != "" {
		defer file.Close()
		tmpDir, tmpErr := os.MkdirTemp("", "forklearn-upload-*")
		if tmpErr != nil {
			s.renderError(w, r, http.StatusInternalServerError, fmt.Sprintf("创建临时目录失败：%v", tmpErr))
			return
		}
		defer os.RemoveAll(tmpDir)

		srcPath := filepath.Join(tmpDir, filepath.Base(header.Filename))
		out, createErr := os.Create(srcPath)
		if createErr != nil {
			s.renderError(w, r, http.StatusInternalServerError, fmt.Sprintf("保存上传文件失败：%v", createErr))
			return
		}
		_, copyErr := io.Copy(out, file)
		_ = out.Close()
		if copyErr != nil {
			s.renderError(w, r, http.StatusInternalServerError, fmt.Sprintf("读取上传文件失败：%v", copyErr))
			return
		}

		dstMDPath, convErr := ingest.ConvertToMarkdown(ctx, tool, srcPath, workDir)
		if convErr != nil {
			s.renderError(w, r, http.StatusBadRequest, fmt.Sprintf("文档转换失败：%v", convErr))
			return
		}
		if converted, readErr := os.ReadFile(dstMDPath); readErr == nil {
			combinedMD.Write(converted)
			combinedMD.WriteString("\n\n")
		}
	}

	if pastedMD != "" {
		outlinePath := filepath.Join(docsDir, "outline.md")
		_ = os.WriteFile(outlinePath, []byte(pastedMD), 0o644)
		combinedMD.WriteString(pastedMD)
	}

	course := store.Course{
		ID:          courseID,
		Title:       title,
		Description: description,
		WorkDir:     workDir,
	}
	if err := s.store.CreateCourse(ctx, course); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, fmt.Sprintf("保存课程失败：%v", err))
		return
	}

	sections := ingest.ExtractOutline(combinedMD.String(), title)
	for _, sec := range sections {
		node := store.Node{
			ID:         "n-" + shortID(),
			CourseID:   course.ID,
			NodeType:   store.NodeTypeTrunk,
			Title:      sec.Title,
			ContentMD:  sec.ContentMD,
			OrderIndex: sec.OrderIndex,
		}
		if err := s.store.CreateNode(ctx, node); err != nil {
			s.renderError(w, r, http.StatusInternalServerError, fmt.Sprintf("写入主干章节失败：%v", err))
			return
		}
	}

	http.Redirect(w, r, "/courses/"+course.ID, http.StatusSeeOther)
}

func (s *Server) handleGetNode(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	node, err := s.store.GetNode(ctx, id)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "未找到对应的学习节点。")
		return
	}

	course, err := s.store.GetCourse(ctx, node.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "加载所属课程失败。")
		return
	}
	flat, err := s.store.ListCourseNodes(ctx, node.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "刷新学习树失败。")
		return
	}
	crumbs := buildBreadcrumbs(flat, node.ID)
	roots := store.BuildTree(flat)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if node.NodeType == store.NodeTypeFork {
		_ = ui.ForkBody(node, s.streams.isActive(node.ID)).Render(ctx, w)
		_, _ = fmt.Fprint(w, `<div id="fork-header-actions" hx-swap-oob="innerHTML">`)
		_ = ui.ForkHeaderActions(node).Render(ctx, w)
		_, _ = fmt.Fprint(w, `</div>`)
	} else {
		_ = ui.Reader(node).Render(ctx, w)
		_, _ = fmt.Fprint(w, `<div id="fork-composer" class="fork-panel-composer" hx-swap-oob="outerHTML">`)
		_ = ui.ForkComposer(node).Render(ctx, w)
		_, _ = fmt.Fprint(w, `</div>`)
	}

	_, _ = fmt.Fprint(w, `<nav id="learning-tree" class="sidebar-scroll" aria-label="学习树大纲" hx-swap-oob="outerHTML">`)
	_ = ui.Tree(roots, node.ID).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</nav>`)

	_, _ = fmt.Fprint(w, `<div id="breadcrumb" class="breadcrumb" hx-swap-oob="outerHTML">`)
	_ = ui.Breadcrumb(course.Title, crumbs).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</div>`)
}

func (s *Server) handleMarkDone(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	node, err := s.store.GetNode(ctx, id)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "未找到对应的学习节点。")
		return
	}

	nextDone := !node.IsDone
	if err := s.store.MarkNodeDone(ctx, id, nextDone); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "更新学习状态失败。")
		return
	}
	node.IsDone = nextDone

	flat, err := s.store.ListCourseNodes(ctx, node.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "刷新学习树失败。")
		return
	}
	roots := store.BuildTree(flat)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = ui.Tree(roots, id).Render(ctx, w)
	_, _ = fmt.Fprint(w, `<article id="reader" class="reader-container" hx-swap-oob="outerHTML">`)
	_ = ui.Reader(node).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</article>`)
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
	course, err := s.store.GetCourse(ctx, parent.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "未找到所属课程。")
		return
	}

	forkNode := store.Node{
		ID:        "fork-" + shortID(),
		CourseID:  parent.CourseID,
		ParentID:  parent.ID,
		NodeType:  store.NodeTypeFork,
		Title:     question,
		ContentMD: "",
	}
	if err := s.store.CreateNode(ctx, forkNode); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "创建 Fork 节点失败。")
		return
	}

	s.startForkStream(forkNode, parent, course, question)

	flat, err := s.store.ListCourseNodes(ctx, parent.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "刷新学习树失败。")
		return
	}
	crumbs := buildBreadcrumbs(flat, forkNode.ID)
	roots := store.BuildTree(flat)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = ui.ForkBody(&forkNode, true).Render(ctx, w)

	_, _ = fmt.Fprint(w, `<div id="fork-header-actions" hx-swap-oob="innerHTML">`)
	_ = ui.ForkHeaderActions(&forkNode).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</div>`)

	_, _ = fmt.Fprint(w, `<nav id="learning-tree" class="sidebar-scroll" aria-label="学习树大纲" hx-swap-oob="outerHTML">`)
	_ = ui.Tree(roots, forkNode.ID).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</nav>`)

	_, _ = fmt.Fprint(w, `<div id="breadcrumb" class="breadcrumb" hx-swap-oob="outerHTML">`)
	_ = ui.Breadcrumb(course.Title, crumbs).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</div>`)
}

func (s *Server) handleNodeStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	nodeID := r.PathValue("id")
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ns, exists := s.streams.get(nodeID)
	if !exists {
		if node, err := s.store.GetNode(r.Context(), nodeID); err == nil {
			writeSSE(w, flusher, "delta", ui.RenderMarkdownHTML(node.ContentMD))
		}
		writeSSE(w, flusher, "status", "")
		writeSSE(w, flusher, "done", "done")
		return
	}

	history, ch, closed, unsub := ns.subscribe()
	defer unsub()

	for _, msg := range history {
		writeSSE(w, flusher, msg.Event, msg.Data)
	}
	if closed {
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			writeSSE(w, flusher, msg.Event, msg.Data)
			if msg.Event == "done" {
				return
			}
		}
	}
}

func (s *Server) handleReturnToTrunk(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	forkID := r.PathValue("id")
	forkNode, err := s.store.GetNode(ctx, forkID)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "未找到对应的 Fork 分支节点。")
		return
	}
	if forkNode.ParentID == "" {
		s.renderError(w, r, http.StatusBadRequest, "该节点没有关联的主干父节点。")
		return
	}

	parent, err := s.store.GetNode(ctx, forkNode.ParentID)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "未找到关联的主干节点。")
		return
	}

	// Switch Pi pointer back to the parent trunk entry when an active Pi process exists.
	if client := s.piMgr.Active(forkNode.CourseID); client != nil && parent.PiEntryID != "" {
		_ = client.SwitchBranch(parent.PiEntryID)
		if forkNode.PiEntryID != "" {
			_ = client.RequestBranchSummary(forkNode.PiEntryID)
		}
	}

	summary := distillBranchSummary(forkNode)
	if err := s.store.SetBranchSummary(ctx, parent.ID, summary); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "写入分支摘要失败。")
		return
	}
	parent.BranchSum = summary

	course, err := s.store.GetCourse(ctx, parent.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "加载课程信息失败。")
		return
	}
	flat, err := s.store.ListCourseNodes(ctx, parent.CourseID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "刷新学习树失败。")
		return
	}
	crumbs := buildBreadcrumbs(flat, parent.ID)
	roots := store.BuildTree(flat)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("HX-Trigger", "close-fork")
	_ = ui.Reader(parent).Render(ctx, w)

	_, _ = fmt.Fprint(w, `<nav id="learning-tree" class="sidebar-scroll" aria-label="学习树大纲" hx-swap-oob="outerHTML">`)
	_ = ui.Tree(roots, parent.ID).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</nav>`)

	_, _ = fmt.Fprint(w, `<div id="breadcrumb" class="breadcrumb" hx-swap-oob="outerHTML">`)
	_ = ui.Breadcrumb(course.Title, crumbs).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</div>`)

	_, _ = fmt.Fprint(w, `<div id="fork-composer" class="fork-panel-composer" hx-swap-oob="outerHTML">`)
	_ = ui.ForkComposer(parent).Render(ctx, w)
	_, _ = fmt.Fprint(w, `</div>`)
}

func distillBranchSummary(forkNode *store.Node) string {
	snippet := strings.TrimSpace(forkNode.ContentMD)
	snippet = strings.ReplaceAll(snippet, "\r\n", "\n")
	for _, line := range strings.Split(snippet, "\n") {
		clean := strings.TrimSpace(strings.TrimLeft(line, "#>-* "))
		if clean != "" {
			snippet = clean
			break
		}
	}
	runes := []rune(snippet)
	if len(runes) > 90 {
		snippet = string(runes[:90]) + "…"
	}
	if snippet == "" {
		return fmt.Sprintf("已完成分支提问「%s」并回溯至主干。", forkNode.Title)
	}
	return fmt.Sprintf("分支「%s」结论：%s", forkNode.Title, snippet)
}

func buildBreadcrumbs(flat []*store.Node, targetID string) []*store.Node {
	byID := make(map[string]*store.Node, len(flat))
	for _, n := range flat {
		byID[n.ID] = n
	}
	var rev []*store.Node
	seen := make(map[string]bool)
	for cur := byID[targetID]; cur != nil && !seen[cur.ID]; cur = byID[cur.ParentID] {
		seen[cur.ID] = true
		rev = append(rev, cur)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = ui.ErrorNotice(msg).Render(r.Context(), w)
}

func (s *Server) loadCourseView(ctx context.Context, requestedID string) (store.Course, []store.Course, []*store.Node, *store.Node, error) {
	courses, err := s.store.ListCourses(ctx)
	if err != nil {
		return store.Course{}, nil, nil, nil, err
	}

	var course store.Course
	if len(courses) == 0 {
		course, err = s.seedWelcomeCourse(ctx)
		if err != nil {
			return store.Course{}, nil, nil, nil, err
		}
		courses = []store.Course{course}
	} else {
		course = courses[0]
		if requestedID != "" {
			for _, c := range courses {
				if c.ID == requestedID {
					course = c
					break
				}
			}
		}
	}

	flat, err := s.store.ListCourseNodes(ctx, course.ID)
	if err != nil {
		return store.Course{}, nil, nil, nil, err
	}
	roots := store.BuildTree(flat)

	var active *store.Node
	if len(roots) > 0 {
		active = roots[0]
	}
	return course, courses, roots, active, nil
}

func (s *Server) seedWelcomeCourse(ctx context.Context) (store.Course, error) {
	course := store.Course{
		ID:          "welcome",
		Title:       "ForkLearn 快速入门",
		Description: "本地优先的树状深度学习工作流示例",
		WorkDir:     filepath.Join(s.dataDir, "course_welcome"),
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
			ContentMD:  "# 核心理念：主干与 Fork\n\n在学习复杂课程时，线性对话很容易被临时追问打断上下文。**ForkLearn** 将课程大纲沉淀为左侧的**学习主干**，并在任意章节支持一键 **Fork 提问**，把答疑隔离在独立分支中。\n\n- **只读沙箱**：底层挂载 `pi --mode rpc --tools read,grep,find,ls`，确保本地教材不被误改。\n- **单二进制交付**：MyGo (WebView) + Go + `templ` + HTMX + Alpine.js + 原生 CSS，零 `node_modules`。\n- **公式支持**：支持 KaTeX 行内公式 $E = mc^2$ 与块级公式渲染。",
		},
		{
			ID:         "c2",
			CourseID:   course.ID,
			NodeType:   store.NodeTypeTrunk,
			Title:      "导入教材与生成学习树",
			OrderIndex: 2,
			ContentMD:  "# 导入教材与生成学习树\n\n点击左侧栏顶部的 **+ 导入** 按钮，上传 PDF、PPTX、DOCX 或 Markdown（或直接粘贴讲义），系统通过 `MarkItDown` / `MinerU` 清洗为干净的 Markdown 存入 `workspaces/course_{id}/docs/`，并自动切分结构化的学习主干。\n\n你可以点击下方按钮发起一条 Fork 提问，体验左侧学习树实时长出赭石色虚线分支、右侧 SSE 流式响应以及一键 **回溯主干并摘要**。",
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
