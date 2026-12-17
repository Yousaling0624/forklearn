package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forklearn/internal/store"
)

func newTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv, err := New(st, t.TempDir())
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, st
}

func TestIndexAndNodeNavigationOOB(t *testing.T) {
	srv, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "ForkLearn 快速入门") {
		t.Fatalf("expected seeded welcome course title in HTML")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/nodes/c2", nil)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /nodes/c2 status = %d, want 200", rec2.Code)
	}
	body2 := rec2.Body.String()
	if !strings.Contains(body2, `hx-swap-oob="outerHTML"`) || !strings.Contains(body2, `/nodes/c2/fork`) {
		t.Fatalf("expected OOB sync for tree, breadcrumb, and fork composer")
	}
}

func TestForkStreamAndReturnToTrunk(t *testing.T) {
	srv, st := newTestServer(t)

	// Seed welcome course first.
	recInit := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recInit, httptest.NewRequest(http.MethodGet, "/", nil))

	form := url.Values{"question": {"什么是状态最小化？"}}
	reqFork := httptest.NewRequest(http.MethodPost, "/nodes/c2/fork", strings.NewReader(form.Encode()))
	reqFork.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recFork := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recFork, reqFork)
	if recFork.Code != http.StatusOK {
		t.Fatalf("POST /nodes/c2/fork status = %d, want 200", recFork.Code)
	}
	if !strings.Contains(recFork.Body.String(), "sse-connect") {
		t.Fatalf("expected SSE container in fork response")
	}

	// Find created fork node.
	nodes, err := st.ListCourseNodes(context.Background(), "welcome")
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	var createdFork *store.Node
	for _, n := range nodes {
		if n.NodeType == store.NodeTypeFork && n.Title == "什么是状态最小化？" {
			createdFork = n
			break
		}
	}
	if createdFork == nil {
		t.Fatalf("created fork node not found in sqlite")
	}

	// Consume SSE stream to completion.
	reqSSE := httptest.NewRequest(http.MethodGet, "/nodes/"+createdFork.ID+"/stream", nil)
	recSSE := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSSE, reqSSE)
	if recSSE.Code != http.StatusOK {
		t.Fatalf("GET SSE status = %d, want 200", recSSE.Code)
	}
	if !strings.Contains(recSSE.Body.String(), "event: done") {
		t.Fatalf("expected SSE stream to emit done event, got: %s", recSSE.Body.String())
	}

	// Return to trunk and verify branch summary is saved on parent c2.
	reqRet := httptest.NewRequest(http.MethodPost, "/nodes/"+createdFork.ID+"/return", nil)
	recRet := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recRet, reqRet)
	if recRet.Code != http.StatusOK {
		t.Fatalf("POST return status = %d, want 200", recRet.Code)
	}
	if recRet.Header().Get("HX-Trigger") != "close-fork" {
		t.Fatalf("expected HX-Trigger: close-fork header")
	}
	parent, err := st.GetNode(context.Background(), "c2")
	if err != nil {
		t.Fatalf("get parent node: %v", err)
	}
	if parent.BranchSum == "" {
		t.Fatalf("expected non-empty branch summary written back to parent node")
	}
}

func TestCreateCourseFromMarkdown(t *testing.T) {
	srv, st := newTestServer(t)

	form := url.Values{
		"title":       {"编译原理精讲"},
		"description": {"期末复习"},
		"markdown":    {"# 词法分析\n正则与有限自动机。\n\n## 语法分析\nLL(1) 与 LR(1)。"},
	}
	req := httptest.NewRequest(http.MethodPost, "/courses", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /courses status = %d, want 303", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/courses/c-") {
		t.Fatalf("unexpected redirect location: %s", loc)
	}

	courseID := strings.TrimPrefix(loc, "/courses/")
	nodes, err := st.ListCourseNodes(context.Background(), courseID)
	if err != nil {
		t.Fatalf("list course nodes: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 trunk nodes, got %d", len(nodes))
	}
}
