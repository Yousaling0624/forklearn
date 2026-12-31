package web

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/curriculum"
	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/quiz"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
	"forklearn/internal/tree"
	"forklearn/internal/version"
	"forklearn/resources"
)

//go:embed static/*
var staticFS embed.FS

// Server exposes ForkLearn's SQLite store, AI manager, importer and curriculum
// features as a local HTTP + SSE API backed by a pure-Go embedded browser SPA.
type Server struct {
	// Store returns the currently active store (dynamic so data directory switches take effect).
	Store func() *store.Store
	// AIManager returns the currently active AI engine manager.
	AIManager func() *ai.Manager
	// RuntimeManager returns the currently active runtime environment manager.
	RuntimeManager func() *runtimeenv.Manager
	// OnDataChanged is invoked after browser mutations so the desktop UI can stay in sync.
	OnDataChanged func(courseID, nodeID string)

	mu      sync.Mutex
	httpSrv *http.Server
	ln      net.Listener
	url     string
	addr    string
	running bool
}

// Start binds addr (default 127.0.0.1:8765; supports :0 for ephemeral ports) and
// serves the embedded SPA + API in the background. Binding errors are returned
// synchronously before any goroutine starts.
func (s *Server) Start(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "127.0.0.1:8765"
	}

	s.mu.Lock()
	if s.running {
		url := s.url
		s.mu.Unlock()
		return url, errors.New(i18n.T("Web 服务已在运行"))
	}
	s.mu.Unlock()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}

	httpSrv := &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	urlStr := buildURL(ln.Addr())
	s.mu.Lock()
	if s.running {
		// Another concurrent Start won the race.
		s.mu.Unlock()
		_ = ln.Close()
		return urlStr, errors.New(i18n.T("Web 服务已在运行"))
	}
	s.httpSrv = httpSrv
	s.ln = ln
	s.addr = ln.Addr().String()
	s.url = urlStr
	s.running = true
	s.mu.Unlock()

	go func() {
		serveErr := httpSrv.Serve(ln)
		s.mu.Lock()
		if s.httpSrv == httpSrv {
			s.running = false
			s.httpSrv = nil
			s.ln = nil
			s.url = ""
			s.addr = ""
		}
		s.mu.Unlock()
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			// Server stopped unexpectedly; state has been cleared above.
			_ = serveErr
		}
	}()

	return urlStr, nil
}

// Stop gracefully shuts down the HTTP server and releases the listener.
func (s *Server) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	httpSrv := s.httpSrv
	s.running = false
	s.httpSrv = nil
	s.ln = nil
	s.url = ""
	s.addr = ""
	s.mu.Unlock()

	if httpSrv == nil {
		return nil
	}
	if err := httpSrv.Shutdown(ctx); err != nil {
		_ = httpSrv.Close()
		return err
	}
	return nil
}

// Running reports whether the HTTP server is currently listening.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// URL returns the browser-facing base URL (e.g. http://127.0.0.1:8765) while running.
func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url
}

// Addr returns the actual bound listener address (e.g. 127.0.0.1:8765).
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

func buildURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func (s *Server) store() (*store.Store, error) {
	if s.Store == nil {
		return nil, errors.New(i18n.T("存储尚未初始化"))
	}
	st := s.Store()
	if st == nil {
		return nil, errors.New(i18n.T("存储尚未初始化"))
	}
	return st, nil
}

func (s *Server) aiManager() *ai.Manager {
	if s.AIManager == nil {
		return nil
	}
	return s.AIManager()
}

func (s *Server) runtimeManager(st *store.Store) *runtimeenv.Manager {
	if s.RuntimeManager != nil {
		if rt := s.RuntimeManager(); rt != nil {
			return rt
		}
	}
	if st != nil {
		return runtimeenv.NewManager(st.RuntimeDir())
	}
	return nil
}

func (s *Server) notify(courseID, nodeID string) {
	if s.OnDataChanged != nil {
		s.OnDataChanged(courseID, nodeID)
	}
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)

	mux.HandleFunc("GET /api/courses", s.handleListCourses)
	mux.HandleFunc("POST /api/courses", s.handleCreateCourse)
	mux.HandleFunc("DELETE /api/courses/{id}", s.handleDeleteCourse)
	mux.HandleFunc("GET /api/courses/{id}/nodes", s.handleCourseNodes)
	mux.HandleFunc("GET /api/courses/{id}/assets/{path...}", s.handleCourseAsset)
	mux.HandleFunc("POST /api/courses/{id}/import/paste", s.handleImportPaste)
	mux.HandleFunc("POST /api/courses/{id}/import/upload", s.handleImportUpload)

	mux.HandleFunc("GET /api/nodes/{id}", s.handleGetNode)
	mux.HandleFunc("PATCH /api/nodes/{id}/status", s.handleUpdateNodeStatus)
	mux.HandleFunc("POST /api/nodes/{id}/generate/stream", s.handleGenerateLectureStream)

	mux.HandleFunc("GET /api/nodes/{id}/quickasks", s.handleListQuickAsks)
	mux.HandleFunc("POST /api/nodes/{id}/quickasks/stream", s.handleQuickAskStream)
	mux.HandleFunc("DELETE /api/quickasks/{id}", s.handleDeleteQuickAsk)

	mux.HandleFunc("GET /api/nodes/{id}/messages", s.handleListMessages)
	mux.HandleFunc("POST /api/nodes/{id}/forks", s.handleCreateFork)
	mux.HandleFunc("POST /api/nodes/{id}/messages/stream", s.handleForkMessageStream)
	mux.HandleFunc("DELETE /api/nodes/{id}/fork", s.handleDeleteFork)

	mux.HandleFunc("GET /api/nodes/{id}/exercises", s.handleListExercises)
	mux.HandleFunc("POST /api/nodes/{id}/exercises/generate", s.handleGenerateExercises)
	mux.HandleFunc("POST /api/exercises/{id}/grade", s.handleGradeExercise)
	mux.HandleFunc("DELETE /api/exercises/{id}", s.handleDeleteExercise)

	mux.HandleFunc("GET /api/search", s.handleSearch)

	mux.HandleFunc("GET /api/engines", s.handleListEngines)
	mux.HandleFunc("POST /api/engines/select", s.handleSelectEngine)

	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("POST /api/settings/language", s.handleSetLanguage)

	mux.HandleFunc("GET /icon.png", s.handleIcon)
	mux.HandleFunc("GET /favicon.ico", s.handleIcon)

	if sub, err := fs.Sub(staticFS, "static"); err == nil {
		mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))
	}
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /{path...}", s.handleSPAFallback)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hasPathTraversal(r.URL.Path) || hasPathTraversal(r.URL.EscapedPath()) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusBadRequest, i18n.T("非法的资源路径"))
				return
			}
			http.Error(w, "bad path", http.StatusBadRequest)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func hasPathTraversal(p string) bool {
	if p == "" {
		return false
	}
	lower := strings.ToLower(p)
	if strings.Contains(lower, "%2e%2e") || strings.Contains(lower, "%2f..") || strings.Contains(lower, "..%2f") || strings.Contains(lower, "%5c..") {
		return true
	}
	normalized := strings.ReplaceAll(p, "\\", "/")
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Response helpers
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<20))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func prepareSSE(w http.ResponseWriter) (http.Flusher, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, false
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	return flusher, true
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
	if flusher != nil {
		flusher.Flush()
	}
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func sanitizeUploadName(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ReplaceAll(name, "\x00", "")
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return ""
	}
	return name
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

// ---------------------------------------------------------------------------
// Static SPA handlers
// ---------------------------------------------------------------------------

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	raw, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "index.html not embedded", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(raw)
}

func (s *Server) handleSPAFallback(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, i18n.T("接口不存在"))
		return
	}
	s.handleIndex(w, r)
}

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(resources.IconPNG)
}

// ---------------------------------------------------------------------------
// Health, courses, assets, import
// ---------------------------------------------------------------------------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"name":     "ForkLearn",
		"version":  version.Version,
		"language": string(i18n.Current()),
		"time":     time.Now().Unix(),
	})
}

func (s *Server) handleListCourses(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	courses, err := st.ListCourses(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, nonNil(courses))
}

func (s *Server) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		writeError(w, http.StatusBadRequest, i18n.T("课程名称不能为空"))
		return
	}
	desc := strings.TrimSpace(body.Description)
	ctx := r.Context()
	now := time.Now().Unix()
	courseID := "course_" + randomHex(6)
	course := model.Course{
		ID:            courseID,
		Title:         title,
		Description:   desc,
		DirName:       courseID,
		OutlineStatus: "idle",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := st.CreateCourse(ctx, course); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rootID := "node_" + randomHex(6)
	summary := desc
	if summary == "" {
		summary = i18n.T("课程总纲，等待导入教材或手动补充讲义。")
	}
	rootNode := model.Node{
		ID:              rootID,
		CourseID:        courseID,
		TrunkAncestorID: rootID,
		Kind:            model.NodeKindRoot,
		OrderIndex:      0,
		Title:           title,
		Summary:         summary,
		ContentMD:       fmt.Sprintf("# %s\n\n%s\n", title, summary),
		GenStatus:       model.GenStatusIdle,
		LearnStatus:     model.LearnStatusTodo,
	}
	if err := st.CreateNode(ctx, rootNode); err != nil {
		_ = st.DeleteCourse(context.Background(), courseID)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.notify(courseID, rootID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"course":    course,
		"root_node": rootNode,
	})
}

func (s *Server) handleDeleteCourse(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	courseID := strings.TrimSpace(r.PathValue("id"))
	if _, err := st.GetCourse(r.Context(), courseID); err != nil {
		writeError(w, http.StatusNotFound, i18n.T("课程不存在"))
		return
	}
	if err := st.DeleteCourse(r.Context(), courseID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.notify(courseID, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type outlineNode struct {
	model.Node
	Depth int `json:"depth"`
}

func (s *Server) handleCourseNodes(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	courseID := strings.TrimSpace(r.PathValue("id"))
	course, err := st.GetCourse(r.Context(), courseID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("课程不存在"))
		return
	}
	nodes, err := st.ListNodes(r.Context(), courseID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	counts, err := st.CountExercisesByNode(r.Context(), courseID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if counts == nil {
		counts = map[string]int{}
	}
	rows := tree.BuildOutlineOrder(nodes)
	outline := make([]outlineNode, 0, len(rows))
	for _, row := range rows {
		outline = append(outline, outlineNode{Node: row.Node, Depth: row.Depth})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"course":          course,
		"nodes":           nonNil(nodes),
		"outline":         outline,
		"exercise_counts": counts,
	})
}

var allowedAssetExts = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
	".bmp":  "image/bmp",
	".avif": "image/avif",
	".ico":  "image/x-icon",
}

func safeRelAssetPath(rel string) (string, bool) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	if rel == "" || strings.HasPrefix(rel, "/") {
		return "", false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", false
		}
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	return cleaned, true
}

func (s *Server) handleCourseAsset(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	courseID := strings.TrimSpace(r.PathValue("id"))
	course, err := st.GetCourse(r.Context(), courseID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("课程不存在"))
		return
	}
	cleaned, ok := safeRelAssetPath(r.PathValue("path"))
	if !ok {
		writeError(w, http.StatusBadRequest, i18n.T("非法的资源路径"))
		return
	}
	ext := strings.ToLower(filepath.Ext(cleaned))
	contentType, ok := allowedAssetExts[ext]
	if !ok {
		writeError(w, http.StatusNotFound, i18n.T("资源不存在"))
		return
	}
	courseDir := st.CourseDir(course.DirName)
	relFS := filepath.FromSlash(cleaned)
	candidates := []string{
		filepath.Join(courseDir, relFS),
		filepath.Join(courseDir, "assets", relFS),
		filepath.Join(courseDir, "materials", relFS),
	}
	for _, candidate := range candidates {
		relCheck, relErr := filepath.Rel(courseDir, candidate)
		if relErr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) || filepath.IsAbs(relCheck) {
			continue
		}
		info, statErr := os.Stat(candidate)
		if statErr != nil || info.IsDir() {
			continue
		}
		f, openErr := os.Open(candidate)
		if openErr != nil {
			continue
		}
		if ct := mime.TypeByExtension(ext); ct != "" {
			contentType = ct
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=300")
		http.ServeContent(w, r, filepath.Base(candidate), info.ModTime(), f)
		_ = f.Close()
		return
	}
	writeError(w, http.StatusNotFound, i18n.T("资源不存在"))
}

type importResponse struct {
	Course        model.Course          `json:"course"`
	Files         []importer.FileStatus `json:"files"`
	CreatedNodes  []model.Node          `json:"created_nodes"`
	FallbackCount int                   `json:"fallback_count"`
	SourceMDPath  string                `json:"source_md_path"`
}

func (s *Server) buildPipeline(st *store.Store) *importer.Pipeline {
	var agentParser *importer.AgentFileParser
	if mgr := s.aiManager(); mgr != nil {
		agentParser = mgr.BuildImporterAgentParser()
	}
	return importer.NewPipeline(st, s.runtimeManager(st), agentParser)
}

func normalizeEnginePreference(raw string, fallback importer.EnginePreference) importer.EnginePreference {
	switch importer.EnginePreference(strings.ToLower(strings.TrimSpace(raw))) {
	case importer.EngineAgent, importer.EngineAuto, importer.EngineBuiltin, importer.EngineMarkItDown, importer.EngineMinerU, importer.EngineCustom:
		return importer.EnginePreference(strings.ToLower(strings.TrimSpace(raw)))
	default:
		return fallback
	}
}

func (s *Server) handleImportPaste(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	courseID := strings.TrimSpace(r.PathValue("id"))
	course, err := st.GetCourse(r.Context(), courseID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("课程不存在"))
		return
	}
	var body struct {
		Title           string `json:"title"`
		Content         string `json:"content"`
		Markdown        string `json:"markdown"`
		Engine          string `json:"engine"`
		PreferredEngine string `json:"preferred_engine"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		content = strings.TrimSpace(body.Markdown)
	}
	if content == "" {
		writeError(w, http.StatusBadRequest, i18n.T("粘贴的文本内容不能为空"))
		return
	}
	engineRaw := body.Engine
	if engineRaw == "" {
		engineRaw = body.PreferredEngine
	}
	req := importer.ImportRequest{
		CourseID:        courseID,
		CourseTitle:     course.Title,
		PastedTitle:     strings.TrimSpace(body.Title),
		PastedMarkdown:  content,
		PreferredEngine: normalizeEnginePreference(engineRaw, importer.EngineBuiltin),
	}
	pipe := s.buildPipeline(st)
	res, err := pipe.ImportPastedText(r.Context(), req, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeImportResult(w, res)
}

func (s *Server) handleImportUpload(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	courseID := strings.TrimSpace(r.PathValue("id"))
	course, err := st.GetCourse(r.Context(), courseID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("课程不存在"))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("上传文件解析失败"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	var headers []*multipart.FileHeader
	if r.MultipartForm != nil {
		for _, list := range r.MultipartForm.File {
			headers = append(headers, list...)
		}
	}
	if len(headers) == 0 {
		writeError(w, http.StatusBadRequest, i18n.T("上传文件不能为空"))
		return
	}

	tmpDir, err := os.MkdirTemp("", "forklearn-upload-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer os.RemoveAll(tmpDir)

	var paths []string
	usedNames := map[string]int{}
	for i, h := range headers {
		name := sanitizeUploadName(h.Filename)
		if name == "" {
			name = fmt.Sprintf("upload-%d.txt", i+1)
		}
		if seen := usedNames[name]; seen > 0 {
			ext := filepath.Ext(name)
			name = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), seen+1, ext)
		}
		usedNames[name]++
		dst := filepath.Join(tmpDir, name)
		src, openErr := h.Open()
		if openErr != nil {
			writeError(w, http.StatusBadRequest, openErr.Error())
			return
		}
		out, createErr := os.Create(dst)
		if createErr != nil {
			_ = src.Close()
			writeError(w, http.StatusInternalServerError, createErr.Error())
			return
		}
		_, copyErr := io.Copy(out, src)
		_ = out.Close()
		_ = src.Close()
		if copyErr != nil {
			writeError(w, http.StatusInternalServerError, copyErr.Error())
			return
		}
		paths = append(paths, dst)
	}

	engineRaw := strings.TrimSpace(r.FormValue("engine"))
	if engineRaw == "" {
		engineRaw = strings.TrimSpace(r.FormValue("preferred_engine"))
	}
	req := importer.ImportRequest{
		CourseID:        courseID,
		CourseTitle:     course.Title,
		FilePaths:       paths,
		PreferredEngine: normalizeEnginePreference(engineRaw, importer.EngineAuto),
	}
	pipe := s.buildPipeline(st)
	res, err := pipe.ImportFiles(r.Context(), req, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeImportResult(w, res)
}

func (s *Server) writeImportResult(w http.ResponseWriter, res *importer.ImportResult) {
	if res == nil {
		writeError(w, http.StatusInternalServerError, i18n.T("导入失败"))
		return
	}
	nextNodeID := ""
	if len(res.CreatedNodes) > 0 {
		nextNodeID = res.CreatedNodes[0].ID
	}
	s.notify(res.Course.ID, nextNodeID)
	writeJSON(w, http.StatusOK, importResponse{
		Course:        res.Course,
		Files:         nonNil(res.Files),
		CreatedNodes:  nonNil(res.CreatedNodes),
		FallbackCount: res.FallbackCount,
		SourceMDPath:  res.SourceMDPath,
	})
}

// ---------------------------------------------------------------------------
// Node detail / status / lecture generation
// ---------------------------------------------------------------------------

func (s *Server) handleGetNode(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	chain, _ := st.GetNodeAncestorChain(r.Context(), nodeID)
	nodes, _ := st.ListNodes(r.Context(), node.CourseID)
	forks := make([]model.Node, 0)
	for _, n := range nodes {
		if n.ParentID == nodeID && n.Kind == model.NodeKindFork {
			forks = append(forks, n)
		}
	}
	course, _ := st.GetCourse(r.Context(), node.CourseID)
	writeJSON(w, http.StatusOK, map[string]any{
		"node":      node,
		"ancestors": nonNil(chain),
		"forks":     forks,
		"course":    course,
	})
}

func (s *Server) handleUpdateNodeStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	var body struct {
		LearnStatus string `json:"learn_status"`
		Status      string `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	raw := strings.TrimSpace(body.LearnStatus)
	if raw == "" {
		raw = strings.TrimSpace(body.Status)
	}
	status := model.LearnStatus(raw)
	switch status {
	case model.LearnStatusTodo, model.LearnStatusLearning, model.LearnStatusMastered:
	default:
		writeError(w, http.StatusBadRequest, i18n.T("无效的学习状态"))
		return
	}
	if err := st.UpdateNodeLearnStatus(r.Context(), nodeID, status); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	node.LearnStatus = status
	s.notify(node.CourseID, node.ID)
	writeJSON(w, http.StatusOK, map[string]any{"node": node})
}

func (s *Server) handleGenerateLectureStream(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	if node.Kind == model.NodeKindFork {
		writeError(w, http.StatusBadRequest, i18n.T("分支节点无需生成精讲"))
		return
	}
	course, err := st.GetCourse(r.Context(), node.CourseID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("课程不存在"))
		return
	}
	mgr := s.aiManager()
	if mgr == nil {
		writeError(w, http.StatusServiceUnavailable, i18n.T("AI 管理器未初始化"))
		return
	}
	eng, engineLabel := mgr.ActiveEngine()
	if eng == nil {
		writeError(w, http.StatusConflict, i18n.T("当前未配置可用在线 AI 引擎，请在顶栏或设置中配置本地 CLI 或自定义模型源后再生成精讲"))
		return
	}

	materialsDir := st.CourseMaterialsDir(course.DirName)
	sourceMD := ""
	if raw, readErr := os.ReadFile(filepath.Join(materialsDir, "source.md")); readErr == nil {
		sourceMD = string(raw)
	}
	slice, sliceErr := curriculum.ExtractNodeSourceSlice(sourceMD, *node, 0)
	if sliceErr != nil {
		writeError(w, http.StatusUnprocessableEntity, sliceErr.Error())
		return
	}

	flusher, ok := prepareSSE(w)
	if !ok {
		writeError(w, http.StatusInternalServerError, i18n.T("当前连接不支持流式响应"))
		return
	}

	origStatus := node.GenStatus
	origErr := node.GenError
	_ = st.UpdateNodeGenStatus(context.Background(), node.ID, model.GenStatusGenerating, "")

	req := curriculum.BuildLectureChatRequest(*course, *node, slice, materialsDir)
	writeSSE(w, flusher, map[string]any{
		"type":         "start",
		"engine":       eng.ID(),
		"engine_label": engineLabel,
	})

	var buf strings.Builder
	engineUsed := eng.ID()
	streamErr := eng.StreamChat(r.Context(), req, func(ch ai.Chunk) {
		if r.Context().Err() != nil {
			return
		}
		if ch.EngineUsed != "" {
			engineUsed = ch.EngineUsed
		}
		if ch.Reset {
			buf.Reset()
			writeSSE(w, flusher, map[string]any{
				"type":   "reset",
				"engine": engineUsed,
			})
		}
		if ch.Delta != "" {
			buf.WriteString(ch.Delta)
			writeSSE(w, flusher, map[string]any{
				"type":   "delta",
				"delta":  ch.Delta,
				"engine": engineUsed,
			})
		}
	})

	if r.Context().Err() != nil || errors.Is(streamErr, context.Canceled) {
		_ = st.UpdateNodeGenStatus(context.Background(), node.ID, origStatus, origErr)
		return
	}
	if streamErr != nil {
		_ = st.UpdateNodeGenStatus(context.Background(), node.ID, model.GenStatusFailed, streamErr.Error())
		writeSSE(w, flusher, map[string]any{"type": "error", "error": streamErr.Error()})
		s.notify(course.ID, node.ID)
		return
	}
	finalMD := strings.TrimSpace(buf.String())
	if finalMD == "" {
		msg := i18n.T("AI 引擎返回了空白讲义内容")
		_ = st.UpdateNodeGenStatus(context.Background(), node.ID, model.GenStatusFailed, msg)
		writeSSE(w, flusher, map[string]any{"type": "error", "error": msg})
		s.notify(course.ID, node.ID)
		return
	}
	if curriculum.IsBinaryOrCorruptText(finalMD) {
		msg := curriculum.ErrBinarySourceData.Error()
		_ = st.UpdateNodeGenStatus(context.Background(), node.ID, model.GenStatusFailed, msg)
		writeSSE(w, flusher, map[string]any{"type": "error", "error": msg})
		s.notify(course.ID, node.ID)
		return
	}
	if saveErr := st.UpdateNodeLectureContent(context.Background(), node.ID, finalMD, "", model.GenStatusDone); saveErr != nil {
		writeSSE(w, flusher, map[string]any{"type": "error", "error": saveErr.Error()})
		s.notify(course.ID, node.ID)
		return
	}
	updated, _ := st.GetNode(context.Background(), node.ID)
	writeSSE(w, flusher, map[string]any{
		"type":    "done",
		"content": finalMD,
		"engine":  engineUsed,
		"node":    updated,
	})
	s.notify(course.ID, node.ID)
}

// ---------------------------------------------------------------------------
// QuickAsk annotations
// ---------------------------------------------------------------------------

func (s *Server) handleListQuickAsks(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	if _, err := st.GetNode(r.Context(), nodeID); err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	items, err := st.ListQuickAsks(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, nonNil(items))
}

func buildQuickAskSystemPrompt(node *model.Node, quoteText, prefixText, suffixText string) string {
	var b strings.Builder
	b.WriteString(i18n.T("你是 ForkLearn 学习树中的轻量答疑助手（QuickAsk）。请围绕用户当前阅读的讲义与划选摘录，给出精准、清晰、结构紧凑的中文解答，必要时使用规范的 LaTeX 数学公式（行内 `$...$`，块级 `$$...$$`）。\n"))
	if node != nil {
		b.WriteString(i18n.T("\n当前节点标题："))
		b.WriteString(node.Title)
		if node.Summary != "" {
			b.WriteString(i18n.T("\n节点摘要："))
			b.WriteString(node.Summary)
		}
		if node.ContentMD != "" {
			b.WriteString(i18n.T("\n节点讲义片段：\n"))
			b.WriteString(truncateRunes(node.ContentMD, 2400))
		}
	}
	if quoteText != "" {
		b.WriteString(i18n.T("\n\n用户划选的原文片段："))
		b.WriteString(quoteText)
		if prefixText != "" || suffixText != "" {
			b.WriteString(i18n.T("\n上下文："))
			b.WriteString(prefixText)
			b.WriteString("【")
			b.WriteString(quoteText)
			b.WriteString("】")
			b.WriteString(suffixText)
		}
	}
	return b.String()
}

func (s *Server) handleQuickAskStream(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	var body struct {
		Question   string `json:"question"`
		QuoteText  string `json:"quote_text"`
		PrefixText string `json:"prefix_text"`
		SuffixText string `json:"suffix_text"`
		Occurrence int    `json:"occurrence"`
		TargetType string `json:"target_type"`
		TargetID   string `json:"target_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	question := strings.TrimSpace(body.Question)
	if question == "" {
		writeError(w, http.StatusBadRequest, i18n.T("请输入你的问题"))
		return
	}
	targetType := strings.TrimSpace(body.TargetType)
	if targetType != "message" {
		targetType = "lesson"
	}
	targetID := strings.TrimSpace(body.TargetID)
	if targetID == "" {
		targetID = nodeID
	}
	occurrence := body.Occurrence
	if occurrence <= 0 {
		occurrence = 1
	}

	courseID := node.CourseID
	materialsDir := ""
	if course, cErr := st.GetCourse(r.Context(), courseID); cErr == nil && course != nil {
		materialsDir = st.CourseMaterialsDir(course.DirName)
	}
	systemPrompt := buildQuickAskSystemPrompt(node, strings.TrimSpace(body.QuoteText), body.PrefixText, body.SuffixText)

	flusher, ok := prepareSSE(w)
	if !ok {
		writeError(w, http.StatusInternalServerError, i18n.T("当前连接不支持流式响应"))
		return
	}
	writeSSE(w, flusher, map[string]any{"type": "start"})

	req := ai.ChatRequest{
		CourseID:     courseID,
		NodeID:       nodeID,
		MaterialsDir: materialsDir,
		SystemPrompt: systemPrompt,
		Prompt:       question,
		Messages:     []ai.ChatMessage{{Role: "user", Content: question}},
	}

	onChunk := func(ch ai.Chunk) {
		if r.Context().Err() != nil {
			return
		}
		payload := map[string]any{
			"engine":  ch.EngineUsed,
			"offline": ch.IsOfflineFallback,
		}
		if ch.Reset {
			payload["type"] = "reset"
			writeSSE(w, flusher, payload)
		}
		if ch.Delta != "" {
			payload["type"] = "delta"
			payload["delta"] = ch.Delta
			writeSSE(w, flusher, payload)
		}
	}

	var buf strings.Builder
	engineUsed := ""
	isOffline := false
	wrapped := func(ch ai.Chunk) {
		if ch.Reset {
			buf.Reset()
		}
		if ch.Delta != "" {
			buf.WriteString(ch.Delta)
		}
		if ch.EngineUsed != "" {
			engineUsed = ch.EngineUsed
		}
		if ch.IsOfflineFallback {
			isOffline = true
		}
		onChunk(ch)
	}

	var streamErr error
	if mgr := s.aiManager(); mgr != nil {
		streamErr = mgr.StreamChat(r.Context(), req, wrapped)
	} else {
		offline := ai.NewOfflineEngine(st)
		engineUsed = offline.ID()
		isOffline = true
		streamErr = offline.StreamChat(r.Context(), req, wrapped)
	}

	if r.Context().Err() != nil || errors.Is(streamErr, context.Canceled) {
		return
	}
	finalAnswer := strings.TrimSpace(buf.String())
	if streamErr != nil && finalAnswer == "" {
		writeSSE(w, flusher, map[string]any{"type": "error", "error": streamErr.Error()})
		return
	}
	if finalAnswer == "" {
		finalAnswer = i18n.T("（未获取到回答内容）")
	}

	saved, saveErr := st.CreateQuickAsk(context.Background(), model.QuickAsk{
		CourseID:   courseID,
		NodeID:     nodeID,
		TargetType: targetType,
		TargetID:   targetID,
		QuoteText:  strings.TrimSpace(body.QuoteText),
		PrefixText: body.PrefixText,
		SuffixText: body.SuffixText,
		Occurrence: occurrence,
		Question:   question,
		AnswerMD:   finalAnswer,
		EngineUsed: engineUsed,
		CreatedAt:  time.Now().UnixMilli(),
	})
	if saveErr != nil {
		writeSSE(w, flusher, map[string]any{"type": "error", "error": saveErr.Error()})
		return
	}
	items, _ := st.ListQuickAsks(context.Background(), nodeID)
	writeSSE(w, flusher, map[string]any{
		"type":       "done",
		"quick_ask":  saved,
		"quick_asks": nonNil(items),
		"engine":     engineUsed,
		"offline":    isOffline,
	})
	s.notify(courseID, nodeID)
}

func (s *Server) handleDeleteQuickAsk(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, i18n.T("批注 ID 不能为空"))
		return
	}
	if err := st.DeleteQuickAsk(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.notify("", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------------------
// Fork branches & messages
// ---------------------------------------------------------------------------

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	if _, err := st.GetNode(r.Context(), nodeID); err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	msgs, err := st.ListMessages(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, nonNil(msgs))
}

func (s *Server) handleCreateFork(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	parentID := strings.TrimSpace(r.PathValue("id"))
	parent, err := st.GetNode(r.Context(), parentID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	var body struct {
		Title       string `json:"title"`
		Summary     string `json:"summary"`
		QuoteText   string `json:"quote_text"`
		OriginType  string `json:"origin_type"`
		OriginRefID string `json:"origin_ref_id"`
	}
	if err := decodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	created, err := st.CreateForkNode(r.Context(), store.CreateForkParams{
		CourseID:    parent.CourseID,
		ParentID:    parentID,
		Title:       strings.TrimSpace(body.Title),
		Summary:     strings.TrimSpace(body.Summary),
		OriginType:  strings.TrimSpace(body.OriginType),
		OriginRefID: strings.TrimSpace(body.OriginRefID),
		QuoteText:   strings.TrimSpace(body.QuoteText),
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if parent.LearnStatus == model.LearnStatusTodo {
		_ = st.UpdateNodeLearnStatus(context.Background(), parent.ID, model.LearnStatusLearning)
	}
	s.notify(created.CourseID, created.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"node": created})
}

func (s *Server) handleForkMessageStream(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	if node.Kind != model.NodeKindFork {
		writeError(w, http.StatusBadRequest, i18n.T("仅支持在分支节点中发送追问"))
		return
	}
	var body struct {
		Message string `json:"message"`
		Content string `json:"content"`
		Prompt  string `json:"prompt"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	text := strings.TrimSpace(body.Message)
	if text == "" {
		text = strings.TrimSpace(body.Content)
	}
	if text == "" {
		text = strings.TrimSpace(body.Prompt)
	}
	if text == "" {
		writeError(w, http.StatusBadRequest, i18n.T("请输入你的问题"))
		return
	}

	userMsg := model.Message{
		ID:        "msg_" + randomHex(6),
		NodeID:    nodeID,
		Role:      "user",
		ContentMD: text,
		CreatedAt: time.Now().Unix(),
	}
	if err := st.CreateMessage(r.Context(), userMsg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	flusher, ok := prepareSSE(w)
	if !ok {
		writeError(w, http.StatusInternalServerError, i18n.T("当前连接不支持流式响应"))
		return
	}
	writeSSE(w, flusher, map[string]any{"type": "user_message", "message": userMsg})

	materialsDir := ""
	if course, cErr := st.GetCourse(r.Context(), node.CourseID); cErr == nil && course != nil {
		materialsDir = st.CourseMaterialsDir(course.DirName)
	}
	systemPrompt := i18n.T("你是 ForkLearn 专属课程导师。请结合祖先课程上下文、引用片段与当前分支对话历史，用清晰、准确、结构化的中文回答学生追问，必要时给出公式、代码或类比。")

	mgr := s.aiManager()
	targetEngineID := "offline"
	var eng ai.Engine
	if mgr != nil {
		eng, _ = mgr.ActiveEngine()
		if eng != nil {
			targetEngineID = eng.ID()
		}
	}
	convCtx, _ := ai.BuildConversationContext(r.Context(), st, nodeID, targetEngineID)
	req := ai.ChatRequest{
		CourseID:       node.CourseID,
		NodeID:         nodeID,
		MaterialsDir:   materialsDir,
		SystemPrompt:   systemPrompt,
		ContextSummary: convCtx.ContextSummary,
		Messages:       convCtx.Messages,
	}
	if req.Messages == nil {
		req.Messages = []ai.ChatMessage{{Role: "user", Content: text}}
	}

	var (
		acc               strings.Builder
		usedLabel         string
		isOfflineFallback bool
		piEntryID         string
	)
	onChunk := func(ch ai.Chunk) {
		if r.Context().Err() != nil {
			return
		}
		if ch.Reset {
			acc.Reset()
		}
		if ch.Delta != "" {
			acc.WriteString(ch.Delta)
		}
		if ch.EngineUsed != "" {
			usedLabel = ch.EngineUsed
		}
		if ch.IsOfflineFallback {
			isOfflineFallback = true
		}
		if ch.PiEntryID != "" {
			piEntryID = ch.PiEntryID
		}
		payload := map[string]any{
			"type":    "delta",
			"engine":  usedLabel,
			"offline": isOfflineFallback,
		}
		if ch.Reset {
			payload["type"] = "reset"
		}
		if ch.Delta != "" {
			payload["delta"] = ch.Delta
		}
		writeSSE(w, flusher, payload)
	}

	var streamErr error
	if mgr != nil {
		streamErr = mgr.StreamChat(r.Context(), req, onChunk)
	} else {
		offline := ai.NewOfflineEngine(st)
		usedLabel = offline.ID()
		isOfflineFallback = true
		streamErr = offline.StreamChat(r.Context(), req, onChunk)
	}

	if r.Context().Err() != nil || errors.Is(streamErr, context.Canceled) {
		return
	}
	reply := strings.TrimSpace(acc.String())
	if streamErr != nil && reply == "" {
		writeSSE(w, flusher, map[string]any{"type": "error", "error": streamErr.Error()})
		return
	}

	var assistantMsg *model.Message
	if reply != "" {
		saved := model.Message{
			ID:                "msg_" + randomHex(6),
			NodeID:            nodeID,
			Role:              "assistant",
			ContentMD:         reply,
			EngineUsed:        usedLabel,
			PiEntryID:         piEntryID,
			IsOfflineFallback: isOfflineFallback,
			CreatedAt:         time.Now().Unix(),
		}
		if err := st.CreateMessage(context.Background(), saved); err != nil {
			writeSSE(w, flusher, map[string]any{"type": "error", "error": err.Error()})
			return
		}
		assistantMsg = &saved
	}
	msgs, _ := st.ListMessages(context.Background(), nodeID)
	writeSSE(w, flusher, map[string]any{
		"type":     "done",
		"message":  assistantMsg,
		"messages": nonNil(msgs),
		"engine":   usedLabel,
		"offline":  isOfflineFallback,
	})
	s.notify(node.CourseID, nodeID)
}

func (s *Server) handleDeleteFork(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	if node.Kind != model.NodeKindFork {
		writeError(w, http.StatusBadRequest, i18n.T("仅支持删除分支节点"))
		return
	}
	parentID := node.ParentID
	count, err := st.DeleteForkSubtree(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.notify(node.CourseID, parentID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": count})
}

// ---------------------------------------------------------------------------
// Exercises
// ---------------------------------------------------------------------------

func (s *Server) listNodeExercises(ctx context.Context, st *store.Store, node *model.Node, includeSubtree bool) ([]model.Exercise, error) {
	if !includeSubtree {
		return st.ListExercises(ctx, node.CourseID, node.ID)
	}
	nodes, err := st.ListNodes(ctx, node.CourseID)
	if err != nil {
		return nil, err
	}
	ids := tree.CollectSubtreeIDs(nodes, node.ID)
	return st.ListExercisesByNodeIDs(ctx, node.CourseID, ids)
}

func (s *Server) handleListExercises(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	includeSubtree := r.URL.Query().Get("subtree") == "1" || strings.EqualFold(r.URL.Query().Get("subtree"), "true")
	items, err := s.listNodeExercises(r.Context(), st, node, includeSubtree)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (s *Server) handleGenerateExercises(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("id"))
	node, err := st.GetNode(r.Context(), nodeID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("节点不存在"))
		return
	}
	var body struct {
		Count          int    `json:"count"`
		QType          string `json:"q_type"`
		QTypePref      string `json:"q_type_pref"`
		Difficulty     string `json:"difficulty"`
		Focus          string `json:"focus"`
		IncludeSubtree bool   `json:"include_subtree"`
		Mode           string `json:"mode"`
	}
	if err := decodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}

	var eng ai.Engine
	if mgr := s.aiManager(); mgr != nil {
		eng, _ = mgr.ActiveEngine()
	}

	if strings.EqualFold(strings.TrimSpace(body.Mode), "extract") {
		res, err := quiz.ExtractFromNode(r.Context(), st, eng, node.CourseID, nodeID, body.IncludeSubtree)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		items, _ := s.listNodeExercises(context.Background(), st, node, body.IncludeSubtree)
		s.notify(node.CourseID, nodeID)
		writeJSON(w, http.StatusOK, map[string]any{
			"created":         nonNil(res.Created),
			"skipped":         res.Skipped,
			"used_ai":         res.UsedAI,
			"fallback_reason": res.FallbackReason,
			"exercises":       nonNil(items),
		})
		return
	}

	if eng == nil {
		writeError(w, http.StatusConflict, i18n.T("当前为离线模式，AI 出题需要配置至少一个可用的本地 CLI 或自定义模型源"))
		return
	}
	qTypePref := strings.TrimSpace(body.QTypePref)
	if qTypePref == "" {
		qTypePref = strings.TrimSpace(body.QType)
	}
	res, err := quiz.GenerateBatch(r.Context(), st, eng, quiz.BatchGenerateRequest{
		CourseID:       node.CourseID,
		NodeID:         nodeID,
		IncludeSubtree: body.IncludeSubtree,
		Count:          body.Count,
		QTypePref:      qTypePref,
		Difficulty:     body.Difficulty,
		FocusPrompt:    body.Focus,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	items, _ := s.listNodeExercises(context.Background(), st, node, body.IncludeSubtree)
	s.notify(node.CourseID, nodeID)
	writeJSON(w, http.StatusOK, map[string]any{
		"created":   nonNil(res.Created),
		"skipped":   res.Skipped,
		"exercises": nonNil(items),
	})
}

type gradeResponse struct {
	Exercise *model.Exercise `json:"exercise"`
	Result   struct {
		Correct    bool   `json:"correct"`
		Status     string `json:"status"`
		FeedbackMD string `json:"feedback_md"`
		UsedAI     bool   `json:"used_ai"`
	} `json:"result"`
}

func (s *Server) handleGradeExercise(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	exerciseID := strings.TrimSpace(r.PathValue("id"))
	ex, err := st.GetExercise(r.Context(), exerciseID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("习题不存在"))
		return
	}
	var body struct {
		Answer     string `json:"answer"`
		UserAnswer string `json:"user_answer"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	answer := strings.TrimSpace(body.Answer)
	if answer == "" {
		answer = strings.TrimSpace(body.UserAnswer)
	}
	var eng ai.Engine
	if mgr := s.aiManager(); mgr != nil {
		eng, _ = mgr.ActiveEngine()
	}
	updated, res, err := quiz.GradeExercise(r.Context(), st, eng, exerciseID, answer)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "请先输入或选择你的作答内容") {
			status = http.StatusBadRequest
		}
		writeError(w, status, err.Error())
		return
	}
	s.notify(ex.CourseID, ex.NodeID)
	var out gradeResponse
	out.Exercise = updated
	out.Result.Correct = res.Correct
	out.Result.Status = res.Status
	out.Result.FeedbackMD = res.FeedbackMD
	out.Result.UsedAI = res.UsedAI
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteExercise(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	exerciseID := strings.TrimSpace(r.PathValue("id"))
	ex, err := st.GetExercise(r.Context(), exerciseID)
	if err != nil {
		writeError(w, http.StatusNotFound, i18n.T("习题不存在"))
		return
	}
	if err := st.DeleteExercise(r.Context(), exerciseID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.notify(ex.CourseID, ex.NodeID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------------------
// Search, engines, settings
// ---------------------------------------------------------------------------

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	st, err := s.store()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	courseID := strings.TrimSpace(r.URL.Query().Get("course_id"))
	if q == "" {
		writeJSON(w, http.StatusOK, []model.SearchHit{})
		return
	}
	hits, err := st.SearchNodes(r.Context(), courseID, q, 30)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, nonNil(hits))
}

func (s *Server) handleListEngines(w http.ResponseWriter, r *http.Request) {
	mgr := s.aiManager()
	if mgr == nil {
		writeError(w, http.StatusServiceUnavailable, i18n.T("AI 管理器未初始化"))
		return
	}
	clis, provs, sel := mgr.Snapshot()
	eng, label := mgr.ActiveEngine()
	activeID := ""
	if eng != nil {
		activeID = eng.ID()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"clis":         nonNil(clis),
		"providers":    nonNil(provs),
		"selection":    sel,
		"active_label": label,
		"active_id":    activeID,
	})
}

func (s *Server) handleSelectEngine(w http.ResponseWriter, r *http.Request) {
	mgr := s.aiManager()
	if mgr == nil {
		writeError(w, http.StatusServiceUnavailable, i18n.T("AI 管理器未初始化"))
		return
	}
	var sel ai.EngineSelection
	if err := decodeJSON(r, &sel); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	if sel.Kind == "" {
		sel.Kind = ai.SelectionAuto
	}
	switch sel.Kind {
	case ai.SelectionAuto, ai.SelectionCLI, ai.SelectionProvider, ai.SelectionOffline:
	default:
		writeError(w, http.StatusBadRequest, i18n.T("无效的 AI 引擎选择"))
		return
	}
	if err := mgr.SetSelection(r.Context(), sel); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	eng, label := mgr.ActiveEngine()
	activeID := ""
	if eng != nil {
		activeID = eng.ID()
	}
	s.notify("", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"selection":    sel,
		"active_label": label,
		"active_id":    activeID,
	})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings := map[string]any{
		"language": string(i18n.Current()),
		"version":  version.Version,
		"languages": []string{
			string(i18n.LanguageZhCN),
			string(i18n.LanguageEn),
		},
	}
	if st, err := s.store(); err == nil {
		settings["data_dir"] = st.DataDir()
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleSetLanguage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Language string `json:"language"`
		Lang     string `json:"lang"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, i18n.T("请求格式无效"))
		return
	}
	tag := strings.TrimSpace(body.Language)
	if tag == "" {
		tag = strings.TrimSpace(body.Lang)
	}
	lang := i18n.Set(tag)
	if st, err := s.store(); err == nil {
		if raw, mErr := json.Marshal(string(lang)); mErr == nil {
			_ = st.SetSetting(context.Background(), i18n.SettingKey, string(raw))
		}
	}
	s.notify("", "")
	writeJSON(w, http.StatusOK, map[string]any{"language": string(lang)})
}
