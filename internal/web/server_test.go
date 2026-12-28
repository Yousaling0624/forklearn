package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
	"forklearn/resources"
)

func newTestWebServer(t *testing.T) (*Server, *store.Store, string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := st.Close(); closeErr != nil {
			t.Logf("close store: %v", closeErr)
		}
	})
	scanner := &ai.CLIScanner{
		RuntimeDir:   st.RuntimeDir(),
		LookPathFn:   func(string) (string, error) { return "", os.ErrNotExist },
		StatFn:       func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		GetenvFn:     func(string) string { return "" },
		RunVersionFn: func(context.Context, string) string { return "" },
	}
	aiMgr := ai.NewManager(st, st.RuntimeDir(), ai.ManagerOptions{Scanner: scanner})
	_, _, _, _ = aiMgr.Refresh(ctx)
	rtMgr := runtimeenv.NewManager(st.RuntimeDir())

	srv := &Server{
		Store:          func() *store.Store { return st },
		AIManager:      func() *ai.Manager { return aiMgr },
		RuntimeManager: func() *runtimeenv.Manager { return rtMgr },
	}
	baseURL, err := srv.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("start web server: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopErr := srv.Stop(stopCtx); stopErr != nil {
			t.Logf("stop web server: %v", stopErr)
		}
	})
	return srv, st, baseURL
}

func testHTTPClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}

func doRequest(t *testing.T, client *http.Client, method, url string, body any) (int, http.Header, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		switch v := body.(type) {
		case *bytes.Reader:
			reader = v
		case []byte:
			reader = bytes.NewReader(v)
		default:
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatalf("marshal request body: %v", err)
			}
			reader = bytes.NewReader(raw)
		}
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, url, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, url, err)
	}
	return resp.StatusCode, resp.Header, raw
}

func decodeMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode json object %q: %v", string(raw), err)
	}
	return out
}

func decodeSlice(t *testing.T, raw []byte) []any {
	t.Helper()
	var out []any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode json array %q: %v", string(raw), err)
	}
	return out
}

type createdCourse struct {
	Course   model.Course `json:"course"`
	RootNode model.Node   `json:"root_node"`
}

func createTestCourse(t *testing.T, client *http.Client, baseURL, title string) createdCourse {
	t.Helper()
	status, _, raw := doRequest(t, client, http.MethodPost, baseURL+"/api/courses", map[string]any{
		"title":       title,
		"description": "用于自动化测试的课程",
	})
	if status != http.StatusCreated {
		t.Fatalf("create course status = %d body=%s", status, string(raw))
	}
	var out createdCourse
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode create course response: %v", err)
	}
	return out
}

type sseEvent map[string]any

func postSSE(t *testing.T, client *http.Client, url string, body any) ([]sseEvent, http.Header) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal sse body: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new sse request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("post sse %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("sse status = %d body=%s", resp.StatusCode, string(errBody))
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("sse content-type = %q", ct)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var events []sseEvent
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		var ev sseEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			t.Fatalf("decode sse payload %q: %v", payload, err)
		}
		events = append(events, ev)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read sse stream: %v", err)
	}
	return events, resp.Header
}

func findSSEEvent(events []sseEvent, typ string) sseEvent {
	for _, ev := range events {
		if s, _ := ev["type"].(string); s == typ {
			return ev
		}
	}
	return nil
}

func collectDeltas(events []sseEvent) string {
	var b strings.Builder
	for _, ev := range events {
		if typ, _ := ev["type"].(string); typ == "delta" {
			if d, ok := ev["delta"].(string); ok {
				b.WriteString(d)
			}
		}
	}
	return b.String()
}

func TestStaticIndexAndIcon(t *testing.T) {
	_, _, baseURL := newTestWebServer(t)
	client := testHTTPClient()

	status, headers, raw := doRequest(t, client, http.MethodGet, baseURL+"/", nil)
	if status != http.StatusOK {
		t.Fatalf("GET / status = %d body=%s", status, string(raw))
	}
	if ct := headers.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("GET / content-type = %q", ct)
	}
	html := string(raw)
	for _, want := range []string{"ForkLearn", "/static/app.js", "/static/app.css", "/static/tree3d.js"} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html missing %q", want)
		}
	}

	status, headers, raw = doRequest(t, client, http.MethodGet, baseURL+"/icon.png", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /icon.png status = %d", status)
	}
	if ct := headers.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("GET /icon.png content-type = %q", ct)
	}
	if !bytes.Equal(raw, resources.IconPNG) {
		t.Fatalf("GET /icon.png bytes differ from embedded icon (%d vs %d)", len(raw), len(resources.IconPNG))
	}

	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/favicon.ico", nil)
	if status != http.StatusOK || !bytes.Equal(raw, resources.IconPNG) {
		t.Fatalf("GET /favicon.ico status=%d len=%d", status, len(raw))
	}

	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/static/app.js", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "renderMarkdown") {
		t.Fatalf("GET /static/app.js status=%d len=%d", status, len(raw))
	}

	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/static/tree3d.js", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ForkLearnTree3D") {
		t.Fatalf("GET /static/tree3d.js status=%d len=%d", status, len(raw))
	}
}

func TestCourseCRUDNodesStatusAndSearch(t *testing.T) {
	_, st, baseURL := newTestWebServer(t)
	client := testHTTPClient()

	created := createTestCourse(t, client, baseURL, "线性代数测试课")
	if created.Course.ID == "" || created.RootNode.ID == "" {
		t.Fatalf("create course response incomplete: %+v", created)
	}

	status, _, raw := doRequest(t, client, http.MethodGet, baseURL+"/api/courses", nil)
	if status != http.StatusOK {
		t.Fatalf("list courses status = %d body=%s", status, string(raw))
	}
	courses := decodeSlice(t, raw)
	if len(courses) != 1 {
		t.Fatalf("list courses len = %d, want 1", len(courses))
	}

	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/api/courses/"+created.Course.ID+"/nodes", nil)
	if status != http.StatusOK {
		t.Fatalf("course nodes status = %d body=%s", status, string(raw))
	}
	nodesResp := decodeMap(t, raw)
	nodes, _ := nodesResp["nodes"].([]any)
	outline, _ := nodesResp["outline"].([]any)
	if len(nodes) != 1 || len(outline) != 1 {
		t.Fatalf("expected 1 node/outline row, got nodes=%d outline=%d", len(nodes), len(outline))
	}
	if _, ok := nodesResp["exercise_counts"].(map[string]any); !ok {
		t.Fatalf("expected exercise_counts object, got %T", nodesResp["exercise_counts"])
	}

	// Status update
	status, _, raw = doRequest(t, client, http.MethodPatch, baseURL+"/api/nodes/"+created.RootNode.ID+"/status", map[string]any{
		"learn_status": "mastered",
	})
	if status != http.StatusOK {
		t.Fatalf("patch status status = %d body=%s", status, string(raw))
	}
	statusMap := decodeMap(t, raw)
	nodeObj, _ := statusMap["node"].(map[string]any)
	if nodeObj["learn_status"] != "mastered" {
		t.Fatalf("patched learn_status = %v, want mastered", nodeObj["learn_status"])
	}
	status, _, raw = doRequest(t, client, http.MethodPatch, baseURL+"/api/nodes/"+created.RootNode.ID+"/status", map[string]any{"learn_status": "bogus"})
	if status != http.StatusBadRequest {
		t.Fatalf("invalid status = %d, want 400", status)
	}

	// Verify GET /api/nodes/{id} detail with ancestors & forks
	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/api/nodes/"+created.RootNode.ID, nil)
	if status != http.StatusOK {
		t.Fatalf("get node status = %d body=%s", status, string(raw))
	}
	detail := decodeMap(t, raw)
	if _, ok := detail["node"].(map[string]any); !ok {
		t.Fatalf("node detail missing node: %s", string(raw))
	}
	if _, ok := detail["ancestors"].([]any); !ok {
		t.Fatalf("node detail missing ancestors: %s", string(raw))
	}
	if _, ok := detail["forks"].([]any); !ok {
		t.Fatalf("node detail missing forks: %s", string(raw))
	}

	// Seed searchable lecture content directly in SQLite, then exercise /api/search.
	uniqueToken := "quantumgradientdescentxyz"
	if err := st.UpdateNodeLectureContent(context.Background(), created.RootNode.ID,
		"# 梯度下降\n\n"+uniqueToken+" 是优化算法的核心概念。\n", "", model.GenStatusDone); err != nil {
		t.Fatalf("seed lecture content: %v", err)
	}
	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/api/search?q="+uniqueToken+"&course_id="+created.Course.ID, nil)
	if status != http.StatusOK {
		t.Fatalf("search status = %d body=%s", status, string(raw))
	}
	hits := decodeSlice(t, raw)
	if len(hits) == 0 {
		t.Fatalf("search for %q returned no hits: %s", uniqueToken, string(raw))
	}
	firstHit, _ := hits[0].(map[string]any)
	if firstHit["node_id"] != created.RootNode.ID {
		t.Fatalf("search hit node_id = %v, want %s", firstHit["node_id"], created.RootNode.ID)
	}

	// Delete course
	status, _, raw = doRequest(t, client, http.MethodDelete, baseURL+"/api/courses/"+created.Course.ID, nil)
	if status != http.StatusOK {
		t.Fatalf("delete course status = %d body=%s", status, string(raw))
	}
	status, _, _ = doRequest(t, client, http.MethodGet, baseURL+"/api/courses/"+created.Course.ID+"/nodes", nil)
	if status != http.StatusNotFound {
		t.Fatalf("get deleted course nodes status = %d, want 404", status)
	}
}

func TestQuickAskSSEAndPersistence(t *testing.T) {
	_, st, baseURL := newTestWebServer(t)
	client := testHTTPClient()
	created := createTestCourse(t, client, baseURL, "QuickAsk 测试课")

	// Empty question is rejected before streaming starts.
	status, _, _ := doRequest(t, client, http.MethodPost, baseURL+"/api/nodes/"+created.RootNode.ID+"/quickasks/stream", map[string]any{"question": "  "})
	if status != http.StatusBadRequest {
		t.Fatalf("empty quickask status = %d, want 400", status)
	}

	events, headers := postSSE(t, client, baseURL+"/api/nodes/"+created.RootNode.ID+"/quickasks/stream", map[string]any{
		"question":    "请解释梯度下降的基本思想",
		"quote_text":  "梯度下降",
		"prefix_text": "优化算法",
		"suffix_text": "的核心",
		"occurrence":  1,
		"target_type": "lesson",
		"target_id":   created.RootNode.ID,
	})
	if !strings.Contains(headers.Get("Cache-Control"), "no-cache") {
		t.Fatalf("sse cache-control = %q", headers.Get("Cache-Control"))
	}
	if findSSEEvent(events, "start") == nil {
		t.Fatalf("missing start event: %+v", events)
	}
	if findSSEEvent(events, "done") == nil {
		t.Fatalf("missing done event: %+v", events)
	}
	if deltas := collectDeltas(events); strings.TrimSpace(deltas) == "" {
		t.Fatalf("expected streamed answer deltas, events=%+v", events)
	}
	done := findSSEEvent(events, "done")
	qaObj, ok := done["quick_ask"].(map[string]any)
	if !ok {
		t.Fatalf("done event missing quick_ask: %+v", done)
	}
	qaID, _ := qaObj["id"].(string)
	if qaID == "" {
		t.Fatalf("created quick_ask missing id: %+v", qaObj)
	}
	if answer, _ := qaObj["answer_md"].(string); strings.TrimSpace(answer) == "" {
		t.Fatalf("created quick_ask has empty answer: %+v", qaObj)
	}
	if qaObj["question"] != "请解释梯度下降的基本思想" {
		t.Fatalf("created quick_ask question = %v", qaObj["question"])
	}
	if qaObj["quote_text"] != "梯度下降" {
		t.Fatalf("created quick_ask quote_text = %v", qaObj["quote_text"])
	}

	// Persisted in SQLite
	persisted, err := st.ListQuickAsks(context.Background(), created.RootNode.ID)
	if err != nil {
		t.Fatalf("list persisted quickasks: %v", err)
	}
	if len(persisted) != 1 || persisted[0].ID != qaID {
		t.Fatalf("persisted quickasks = %+v", persisted)
	}

	// Listed through REST API
	status, _, raw := doRequest(t, client, http.MethodGet, baseURL+"/api/nodes/"+created.RootNode.ID+"/quickasks", nil)
	if status != http.StatusOK {
		t.Fatalf("list quickasks status = %d body=%s", status, string(raw))
	}
	if list := decodeSlice(t, raw); len(list) != 1 {
		t.Fatalf("GET quickasks len = %d, want 1", len(list))
	}

	// Delete
	status, _, raw = doRequest(t, client, http.MethodDelete, baseURL+"/api/quickasks/"+qaID, nil)
	if status != http.StatusOK {
		t.Fatalf("delete quickask status = %d body=%s", status, string(raw))
	}
	persisted, err = st.ListQuickAsks(context.Background(), created.RootNode.ID)
	if err != nil {
		t.Fatalf("list quickasks after delete: %v", err)
	}
	if len(persisted) != 0 {
		t.Fatalf("quickasks after delete = %d, want 0", len(persisted))
	}
}

func TestForkMessageSSEAndDeleteSubtree(t *testing.T) {
	_, st, baseURL := newTestWebServer(t)
	client := testHTTPClient()
	created := createTestCourse(t, client, baseURL, "Fork 测试课")

	status, _, raw := doRequest(t, client, http.MethodPost, baseURL+"/api/nodes/"+created.RootNode.ID+"/forks", map[string]any{
		"title":         "关于梯度下降的追问",
		"quote_text":    "梯度下降",
		"origin_type":   "lesson_quote",
		"origin_ref_id": created.RootNode.ID,
	})
	if status != http.StatusCreated {
		t.Fatalf("create fork status = %d body=%s", status, string(raw))
	}
	forkResp := decodeMap(t, raw)
	forkObj, ok := forkResp["node"].(map[string]any)
	if !ok {
		t.Fatalf("create fork missing node: %s", string(raw))
	}
	forkID, _ := forkObj["id"].(string)
	if forkID == "" || forkObj["kind"] != "fork" || forkObj["parent_id"] != created.RootNode.ID {
		t.Fatalf("unexpected fork node: %+v", forkObj)
	}
	if forkObj["trunk_ancestor_id"] != created.RootNode.ID {
		t.Fatalf("fork trunk_ancestor_id = %v, want %s", forkObj["trunk_ancestor_id"], created.RootNode.ID)
	}

	// Initially no messages
	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/api/nodes/"+forkID+"/messages", nil)
	if status != http.StatusOK {
		t.Fatalf("list messages status = %d body=%s", status, string(raw))
	}
	if msgs := decodeSlice(t, raw); len(msgs) != 0 {
		t.Fatalf("initial messages len = %d, want 0", len(msgs))
	}

	// Stream a follow-up question
	events, _ := postSSE(t, client, baseURL+"/api/nodes/"+forkID+"/messages/stream", map[string]any{
		"message": "学习率过大或过小分别会发生什么？",
	})
	if userEv := findSSEEvent(events, "user_message"); userEv == nil {
		t.Fatalf("missing user_message event: %+v", events)
	} else if msg, ok := userEv["message"].(map[string]any); !ok || msg["role"] != "user" {
		t.Fatalf("unexpected user_message payload: %+v", userEv)
	}
	if findSSEEvent(events, "done") == nil {
		t.Fatalf("missing done event: %+v", events)
	}
	if deltas := collectDeltas(events); strings.TrimSpace(deltas) == "" {
		t.Fatalf("expected streamed assistant deltas, events=%+v", events)
	}
	done := findSSEEvent(events, "done")
	msgsAny, _ := done["messages"].([]any)
	if len(msgsAny) != 2 {
		t.Fatalf("done messages len = %d, want 2 (user+assistant): %+v", len(msgsAny), done)
	}
	lastMsg, _ := msgsAny[1].(map[string]any)
	if lastMsg["role"] != "assistant" {
		t.Fatalf("last message role = %v, want assistant", lastMsg["role"])
	}
	if content, _ := lastMsg["content_md"].(string); strings.TrimSpace(content) == "" {
		t.Fatalf("assistant message content is empty: %+v", lastMsg)
	}

	// Persisted in SQLite
	persisted, err := st.ListMessages(context.Background(), forkID)
	if err != nil {
		t.Fatalf("list persisted messages: %v", err)
	}
	if len(persisted) != 2 || persisted[0].Role != "user" || persisted[1].Role != "assistant" {
		t.Fatalf("persisted messages = %+v", persisted)
	}

	// Nested sub-branch via the fork node
	status, _, raw = doRequest(t, client, http.MethodPost, baseURL+"/api/nodes/"+forkID+"/forks", map[string]any{"title": "子分支"})
	if status != http.StatusCreated {
		t.Fatalf("create sub-fork status = %d body=%s", status, string(raw))
	}
	subResp := decodeMap(t, raw)
	subObj, _ := subResp["node"].(map[string]any)
	subID, _ := subObj["id"].(string)
	if subID == "" || subObj["parent_id"] != forkID {
		t.Fatalf("unexpected sub fork: %+v", subObj)
	}

	// Delete the fork subtree (fork + child + messages)
	status, _, raw = doRequest(t, client, http.MethodDelete, baseURL+"/api/nodes/"+forkID+"/fork", nil)
	if status != http.StatusOK {
		t.Fatalf("delete fork status = %d body=%s", status, string(raw))
	}
	delResp := decodeMap(t, raw)
	if deleted, _ := delResp["deleted"].(float64); deleted < 2 {
		t.Fatalf("deleted node count = %v, want >= 2", delResp["deleted"])
	}
	if _, err := st.GetNode(context.Background(), forkID); err == nil {
		t.Fatal("expected fork node to be deleted")
	}
	if _, err := st.GetNode(context.Background(), subID); err == nil {
		t.Fatal("expected sub-fork node to be deleted")
	}
	if msgs, _ := st.ListMessages(context.Background(), forkID); len(msgs) != 0 {
		t.Fatalf("expected fork messages deleted, got %d", len(msgs))
	}

	// Deleting a non-fork node is rejected.
	status, _, raw = doRequest(t, client, http.MethodDelete, baseURL+"/api/nodes/"+created.RootNode.ID+"/fork", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("delete non-fork status = %d body=%s, want 400", status, string(raw))
	}
}

func TestAssetServingAndTraversalRejection(t *testing.T) {
	srv, st, baseURL := newTestWebServer(t)
	client := testHTTPClient()
	created := createTestCourse(t, client, baseURL, "资源测试课")

	courseDir := st.CourseDir(created.Course.DirName)
	assetsDir := filepath.Join(courseDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	figBytes := []byte("\x89PNG\r\n\x1a\nfake-png-bytes")
	if err := os.WriteFile(filepath.Join(assetsDir, "fig.png"), figBytes, 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}
	if err := os.WriteFile(filepath.Join(courseDir, "secret.txt"), []byte("top-secret"), 0o644); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	// Normal asset fetch (assets/ prefix and root-relative filename)
	for _, rel := range []string{"fig.png", "assets/fig.png"} {
		status, headers, raw := doRequest(t, client, http.MethodGet, baseURL+"/api/courses/"+created.Course.ID+"/assets/"+rel, nil)
		if status != http.StatusOK {
			t.Fatalf("GET asset %q status = %d body=%s", rel, status, string(raw))
		}
		if ct := headers.Get("Content-Type"); !strings.Contains(ct, "image/png") {
			t.Fatalf("GET asset %q content-type = %q", rel, ct)
		}
		if !bytes.Equal(raw, figBytes) {
			t.Fatalf("GET asset %q bytes mismatch: %q", rel, string(raw))
		}
	}

	// Disallowed extension is never served even inside the course directory.
	status, _, _ := doRequest(t, client, http.MethodGet, baseURL+"/api/courses/"+created.Course.ID+"/assets/secret.txt", nil)
	if status != http.StatusNotFound {
		t.Fatalf("GET secret.txt status = %d, want 404", status)
	}

	// Traversal attempts are rejected at the middleware before reaching the handler.
	traversalTargets := []string{
		"/api/courses/" + created.Course.ID + "/assets/..%2F..%2Fsecret.txt",
		"/api/courses/" + created.Course.ID + "/assets/%2e%2e/%2e%2e/secret.txt",
		"/api/courses/" + created.Course.ID + "/assets/..%5Csecret.txt",
	}
	handler := srv.handler()
	for _, target := range traversalTargets {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("traversal %q status = %d, want 400; body=%s", target, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "error") && !strings.Contains(rec.Body.String(), "路径") {
			t.Fatalf("traversal %q unexpected body: %s", target, rec.Body.String())
		}
	}
}

func TestServerStartStopLifecycle(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	srv := &Server{
		Store: func() *store.Store { return st },
	}
	if srv.Running() {
		t.Fatal("new server should not be running")
	}

	// Invalid address fails synchronously.
	if _, err := srv.Start("127.0.0.1:-1"); err == nil {
		t.Fatal("expected error for invalid listen address")
	}
	if srv.Running() {
		t.Fatal("server should not be running after failed Start")
	}

	// Occupy a port to verify bind errors surface synchronously.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ephemeral port: %v", err)
	}
	busyAddr := ln.Addr().String()
	if _, err := srv.Start(busyAddr); err == nil {
		_ = ln.Close()
		t.Fatal("expected bind error on occupied address")
	}
	_ = ln.Close()

	// Ephemeral port lifecycle
	baseURL, err := srv.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("start server: %v", err)
	}
	if !srv.Running() {
		t.Fatal("server should report running")
	}
	if srv.URL() != baseURL || baseURL == "" {
		t.Fatalf("URL() = %q, baseURL = %q", srv.URL(), baseURL)
	}
	addr := srv.Addr()
	if !strings.HasPrefix(addr, "127.0.0.1:") || strings.HasSuffix(addr, ":0") {
		t.Fatalf("Addr() = %q, want bound non-zero port", addr)
	}

	// Starting again while running errors.
	if _, err := srv.Start("127.0.0.1:0"); err == nil {
		t.Fatal("expected error when starting an already running server")
	}

	client := testHTTPClient()
	status, _, raw := doRequest(t, client, http.MethodGet, baseURL+"/api/health", nil)
	if status != http.StatusOK {
		t.Fatalf("health status = %d body=%s", status, string(raw))
	}
	health := decodeMap(t, raw)
	if health["ok"] != true {
		t.Fatalf("health payload = %+v", health)
	}

	if err := srv.Stop(ctx); err != nil {
		t.Fatalf("stop server: %v", err)
	}
	if srv.Running() || srv.URL() != "" || srv.Addr() != "" {
		t.Fatalf("server state after stop: running=%v url=%q addr=%q", srv.Running(), srv.URL(), srv.Addr())
	}
	// Stopping an already stopped server is a no-op.
	if err := srv.Stop(ctx); err != nil {
		t.Fatalf("second stop: %v", err)
	}
	// The listener is released: connection should fail.
	shortClient := &http.Client{Timeout: 500 * time.Millisecond}
	if resp, err := shortClient.Get(baseURL + "/api/health"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected connection error after stopping server")
	}

	// Restart works.
	baseURL2, err := srv.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("restart server: %v", err)
	}
	if !srv.Running() || baseURL2 == "" {
		t.Fatal("server should be running after restart")
	}
	if err := srv.Stop(ctx); err != nil {
		t.Fatalf("stop restarted server: %v", err)
	}
}

func TestEnginesAndSettingsEndpoints(t *testing.T) {
	_, _, baseURL := newTestWebServer(t)
	client := testHTTPClient()

	status, _, raw := doRequest(t, client, http.MethodGet, baseURL+"/api/engines", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/engines status = %d body=%s", status, string(raw))
	}
	eng := decodeMap(t, raw)
	if _, ok := eng["clis"].([]any); !ok {
		t.Fatalf("engines missing clis: %s", string(raw))
	}
	if _, ok := eng["providers"].([]any); !ok {
		t.Fatalf("engines missing providers: %s", string(raw))
	}

	status, _, raw = doRequest(t, client, http.MethodPost, baseURL+"/api/engines/select", map[string]any{"kind": "offline"})
	if status != http.StatusOK {
		t.Fatalf("select offline status = %d body=%s", status, string(raw))
	}
	selResp := decodeMap(t, raw)
	selObj, _ := selResp["selection"].(map[string]any)
	if selObj["kind"] != "offline" {
		t.Fatalf("selection = %+v, want offline", selObj)
	}

	status, _, raw = doRequest(t, client, http.MethodGet, baseURL+"/api/settings", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/settings status = %d body=%s", status, string(raw))
	}
	settings := decodeMap(t, raw)
	if settings["language"] == "" {
		t.Fatalf("settings missing language: %s", string(raw))
	}

	status, _, raw = doRequest(t, client, http.MethodPost, baseURL+"/api/settings/language", map[string]any{"language": "en"})
	if status != http.StatusOK {
		t.Fatalf("set language status = %d body=%s", status, string(raw))
	}
	if langResp := decodeMap(t, raw); langResp["language"] != "en" {
		t.Fatalf("language response = %+v", langResp)
	}
	// Restore Chinese for other tests sharing the process-global i18n catalog.
	status, _, raw = doRequest(t, client, http.MethodPost, baseURL+"/api/settings/language", map[string]any{"language": "zh-CN"})
	if status != http.StatusOK {
		t.Fatalf("restore language status = %d body=%s", status, string(raw))
	}
}
