package uiapp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"forklearn/internal/model"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

func uiTestClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second}
}

func uiTestPostJSON(t *testing.T, url string, body any) (int, []byte) {
	t.Helper()
	return uiTestDoJSON(t, http.MethodPost, url, body)
}

func uiTestDoJSON(t *testing.T, method, url string, body any) (int, []byte) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, url, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := uiTestClient().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func TestWebServerStartStopFromApp(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	t.Cleanup(func() {
		_ = app.StopWebServer()
	})

	if app.WebServerRunning.Peek() {
		t.Fatal("web server should be stopped initially")
	}
	if app.WebServerPort.Peek() != "8765" {
		t.Fatalf("default port = %q, want 8765", app.WebServerPort.Peek())
	}

	app.WebServerPort.Set("0")
	if err := app.StartWebServer(); err != nil {
		t.Fatalf("StartWebServer on ephemeral port: %v", err)
	}
	t.Cleanup(func() {
		_ = app.StopWebServer()
	})
	if !app.WebServerRunning.Peek() {
		t.Fatal("expected WebServerRunning=true after StartWebServer")
	}
	url := app.WebServerURL.Peek()
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("WebServerURL = %q", url)
	}
	if app.WebServerPort.Peek() == "0" || app.WebServerPort.Peek() == "" {
		t.Fatalf("WebServerPort should reflect the bound ephemeral port, got %q", app.WebServerPort.Peek())
	}
	if app.WebServerError.Peek() != "" {
		t.Fatalf("unexpected WebServerError: %q", app.WebServerError.Peek())
	}

	// Health endpoint is reachable while running.
	resp, err := uiTestClient().Get(url + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d body=%s", resp.StatusCode, string(raw))
	}
	var health map[string]any
	if err := json.Unmarshal(raw, &health); err != nil || health["ok"] != true {
		t.Fatalf("health payload = %s (err=%v)", string(raw), err)
	}

	// Stop from the App signals + release the port.
	if err := app.StopWebServer(); err != nil {
		t.Fatalf("StopWebServer: %v", err)
	}
	if app.WebServerRunning.Peek() || app.WebServerURL.Peek() != "" {
		t.Fatalf("state after stop: running=%v url=%q", app.WebServerRunning.Peek(), app.WebServerURL.Peek())
	}
	short := &http.Client{Timeout: 500 * time.Millisecond}
	if resp, err := short.Get(url + "/api/health"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected health request to fail after StopWebServer")
	}

	// Restart and verify App.Close() stops the embedded server too.
	app.WebServerPort.Set("0")
	if err := app.StartWebServer(); err != nil {
		t.Fatalf("restart StartWebServer: %v", err)
	}
	url2 := app.WebServerURL.Peek()
	if url2 == "" || !app.WebServerRunning.Peek() {
		t.Fatal("expected web server running after restart")
	}
	app.Close()
	if app.WebServerRunning.Peek() {
		t.Fatal("expected App.Close() to stop the web server")
	}
	if resp, err := short.Get(url2 + "/api/health"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected web server unreachable after App.Close()")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestWebServerControlNarrowTopBar(t *testing.T) {
	controls := &stubWindowControls{}
	var copiedClipboard string
	app, _, _ := newTestApp(t, &stubDialogs{}, uiapp.Options{
		WindowControls:  controls,
		CopyClipboardFn: func(text string) { copiedClipboard = text },
	})
	tt := ui.NewTester(app.View, 960, 640)
	defer tt.Close()
	t.Cleanup(func() {
		_ = app.StopWebServer()
	})

	waitUntil(t, tt, "narrow layout", func() bool {
		return app.LayoutNarrow.Peek()
	})
	tt.Frame()

	labels := []string{
		"切换课程", "+ 新建", "导入资料", "学习树拓扑", "沉浸分屏研读",
		"全局搜索", "切换 AI 引擎", "Web 端服务", "设置", "最小化", "最大化", "关闭",
	}
	for _, label := range labels {
		rect, ok := tt.Find(label)
		if !ok || rect.W <= 0 || rect.H <= 0 {
			t.Fatalf("expected %q to render in narrow top bar, rect=%+v ok=%v", label, rect, ok)
		}
		if rect.X < 0 || rect.X+rect.W > 960.5 {
			t.Fatalf("%q overflows narrow top bar: %+v", label, rect)
		}
	}

	// Open the Web popover from the compact top bar control.
	if err := tt.Click("Web 端服务"); err != nil {
		t.Fatalf("click Web 端服务: %v", err)
	}
	tt.Frame()
	if !app.WebPopoverOpen.Peek() {
		t.Fatal("expected Web popover to open")
	}
	if _, ok := tt.Find("端口"); !ok {
		t.Fatalf("expected port label in Web popover; texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("启动 Web 服务"); !ok {
		t.Fatalf("expected start button in Web popover; texts=%q", tt.Texts())
	}

	// Start on an ephemeral port via the popover button.
	app.WebServerPort.Set("0")
	if err := tt.Click("启动 Web 服务"); err != nil {
		t.Fatalf("click 启动 Web 服务: %v", err)
	}
	waitUntil(t, tt, "web server started from popover", func() bool {
		return app.WebServerRunning.Peek()
	})
	tt.Frame()
	url := app.WebServerURL.Peek()
	if url == "" {
		t.Fatal("expected WebServerURL after start")
	}
	if _, ok := tt.Find(url); !ok {
		t.Fatalf("expected clickable URL %q in popover; texts=%q", url, tt.Texts())
	}
	if _, ok := tt.Find("复制地址"); !ok {
		t.Fatalf("expected copy URL button in popover; texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("打开浏览器"); !ok {
		t.Fatalf("expected open browser button in popover; texts=%q", tt.Texts())
	}

	// Copy URL writes the running address to the clipboard.
	if err := tt.Click("复制地址"); err != nil {
		t.Fatalf("click 复制地址: %v", err)
	}
	if copiedClipboard != url {
		t.Fatalf("copied clipboard = %q, want %q", copiedClipboard, url)
	}

	// Open browser records the URL through the platform opener.
	if err := tt.Click("打开浏览器"); err != nil {
		t.Fatalf("click 打开浏览器: %v", err)
	}
	opened := tt.OpenedURLs()
	foundURL := false
	for _, u := range opened {
		if u == url {
			foundURL = true
			break
		}
	}
	if !foundURL {
		t.Fatalf("opened URLs = %v, want %q", opened, url)
	}

	// Stop from the popover and verify the state + port release.
	if err := tt.Click("停止 Web 服务"); err != nil {
		t.Fatalf("click 停止 Web 服务: %v", err)
	}
	waitUntil(t, tt, "web server stopped from popover", func() bool {
		return !app.WebServerRunning.Peek()
	})
	tt.Frame()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestWebMutationRefreshesDesktopSignals(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	app.WebServerPort.Set("0")
	if err := app.StartWebServer(); err != nil {
		t.Fatalf("StartWebServer: %v", err)
	}
	t.Cleanup(func() {
		_ = app.StopWebServer()
	})
	baseURL := app.WebServerURL.Peek()
	client := uiTestClient()

	// Browser creates a course → desktop Courses signal refreshes.
	initialCourses := len(app.Courses.Peek())
	status, raw := uiTestPostJSON(t, baseURL+"/api/courses", map[string]any{"title": "Web 同步测试课程"})
	if status != http.StatusCreated {
		t.Fatalf("create course status = %d body=%s", status, string(raw))
	}
	waitUntil(t, tt, "desktop Courses refreshed after web course creation", func() bool {
		return len(app.Courses.Peek()) == initialCourses+1
	})
	foundNewCourse := false
	for _, c := range app.Courses.Peek() {
		if c.Title == "Web 同步测试课程" {
			foundNewCourse = true
		}
	}
	if !foundNewCourse {
		t.Fatalf("new course not present in desktop Courses: %+v", app.Courses.Peek())
	}

	// Browser posts a QuickAsk on desktop's active node → desktop QuickAsks refreshes.
	activeNodeID := app.ActiveNodeID.Peek()
	if activeNodeID == "" {
		t.Fatal("expected an active node in seeded course")
	}
	initialQAs := len(app.QuickAsks.Peek())
	colorToken := "websync-gradient-token"
	if err := seedLectureContentForTest(app, activeNodeID, colorToken); err != nil {
		// The seeded node may already have content; directly posting the quickask still persists.
		t.Logf("seed lecture content skipped: %v", err)
	}
	status, raw = uiTestPostJSON(t, baseURL+"/api/nodes/"+activeNodeID+"/quickasks/stream", map[string]any{
		"question":    "Web 端同步验证问题",
		"quote_text":  colorToken,
		"occurrence":  1,
		"target_type": "lesson",
		"target_id":   activeNodeID,
	})
	if status != http.StatusOK {
		t.Fatalf("quickask stream status = %d body=%s", status, string(raw))
	}
	// Drain/parse the SSE frames enough to ensure the server finished persisting + notifying.
	var qaID string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var ev struct {
			Type     string `json:"type"`
			QuickAsk struct {
				ID string `json:"id"`
			} `json:"quick_ask"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &ev) == nil && ev.Type == "done" {
			qaID = ev.QuickAsk.ID
		}
	}
	if qaID == "" {
		t.Fatalf("quickask stream did not return done/quick_ask: %s", string(raw))
	}
	waitUntil(t, tt, "desktop QuickAsks refreshed after web quickask", func() bool {
		return len(app.QuickAsks.Peek()) == initialQAs+1
	})

	// Browser updates node learn status → desktop Nodes signal refreshes.
	status, raw = uiTestDoJSON(t, http.MethodPatch, baseURL+"/api/nodes/"+activeNodeID+"/status", map[string]any{"learn_status": "mastered"})
	if status != http.StatusOK {
		t.Fatalf("patch status = %d body=%s", status, string(raw))
	}
	waitUntil(t, tt, "desktop Nodes refreshed after web status update", func() bool {
		for _, n := range app.Nodes.Peek() {
			if n.ID == activeNodeID && n.LearnStatus == model.LearnStatusMastered {
				return true
			}
		}
		return false
	})

	// Browser deletes the quickask → desktop QuickAsks drains back to initial count.
	req, err := http.NewRequest(http.MethodDelete, baseURL+"/api/quickasks/"+qaID, nil)
	if err != nil {
		t.Fatalf("new delete request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("delete quickask: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete quickask status = %d", resp.StatusCode)
	}
	waitUntil(t, tt, "desktop QuickAsks refreshed after web delete", func() bool {
		return len(app.QuickAsks.Peek()) == initialQAs
	})

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

// seedLectureContentForTest writes a quote token into the active node's lecture content
// through the App's store so a web quickask can anchor a highlight to it.
func seedLectureContentForTest(app *uiapp.App, nodeID, token string) error {
	st := app.Store()
	if st == nil {
		return context.Canceled
	}
	node, err := st.GetNode(context.Background(), nodeID)
	if err != nil {
		return err
	}
	content := node.ContentMD
	if content == "" {
		content = "# 测试讲义\n\n"
	}
	content += "\n\n" + token + " 用于验证 Web 端批注与桌面端同步。\n"
	return st.UpdateNodeLectureContent(context.Background(), nodeID, content, node.Summary, model.GenStatusDone)
}
