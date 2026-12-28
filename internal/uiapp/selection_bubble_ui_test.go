package uiapp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

func TestSelectionPillHandsOffToSideChatAndAnswerBubbleReadOnly(t *testing.T) {
	chunk1 := "【气泡流段1】缩放因子使点积方差保持稳定，"
	chunk2 := "【气泡流段2】避免进入 Softmax 饱和区。"
	release := make(chan struct{})
	canceled := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		writeDelta := func(delta string) {
			payload, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{
					{"delta": map[string]string{"content": delta}},
				},
			})
			fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		}
		writeDelta(chunk1)
		select {
		case <-release:
			writeDelta(chunk2)
			fmt.Fprint(w, "data: [DONE]\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			close(canceled)
		}
	}))
	defer srv.Close()

	sseEngine := ai.NewOpenAIEngine(model.AIProvider{
		ID:      "prov-bubble-test",
		Name:    "Bubble SSE Test",
		BaseURL: srv.URL + "/v1",
		APIKey:  "test-key",
	}, "gpt-test", srv.Client())

	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		ForkChatEngine: func() ai.Engine { return sseEngine },
	})
	defer app.Close()

	ctx := context.Background()
	course := app.ActiveCourse.Peek()
	node, err := st.GetNode(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("GetNode: %v", err)
	}
	node.ContentMD = "### 缩放点积\n\n缩放因子用于稳定点积梯度的训练，这是关键一步。\n"
	if err := st.UpdateNodeLectureContent(ctx, node.ID, node.ContentMD, node.Summary, model.GenStatusDone); err != nil {
		t.Fatalf("UpdateNodeLectureContent: %v", err)
	}
	nodes, err := st.ListNodes(ctx, course.ID)
	if err != nil {
		t.Fatalf("ListNodes: %v", err)
	}
	app.Nodes.Set(nodes)

	tt := ui.NewTester(app.View, 1360, 860)
	defer tt.Close()

	app.SelectNode("node-ch2-s1")
	app.ViewMode.Set(uiapp.ViewModeStudy)
	app.RightPanelOpen.Set(false)
	tt.Frame()
	waitUntil(t, tt, "quick asks loaded for node-ch2-s1", func() bool {
		return len(app.QuickAsks.Peek()) > 0
	})
	beforeQAs := len(app.QuickAsks.Peek())

	// --- Part 1: Selection shows ONLY the compact action pill, no floating input box ---
	plain := uiapp.MarkdownToPlainText(node.ContentMD)
	anchor := uiapp.ComputeQuoteAnchor(plain, "缩放因子", strings.Index(plain, "缩放因子"))
	if anchor.Occurrence != 1 || anchor.QuoteText != "缩放因子" {
		t.Fatalf("unexpected anchor: %+v", anchor)
	}
	pointer := ui.Point{X: 620, Y: 320}
	tt.MoveTo(pointer)
	app.ApplySelection("lesson", "node-ch2-s1", anchor)
	tt.Frame()

	if !app.SelectionPillOpen.Peek() {
		t.Fatal("expected compact selection pill open after selecting text")
	}
	if !tt.HasText("快速提问") || !tt.HasText("转为分支") || !tt.HasText("复制") {
		t.Fatalf("expected floating selection pill actions, got %q", tt.Texts())
	}
	if r, ok := tt.Find("快速提问"); !ok {
		t.Fatalf("expected 快速提问 button in selection pill")
	} else if r.Center().Y >= pointer.Y {
		t.Fatalf("expected selection pill above pointer %.1f, got button at %+v", pointer.Y, r)
	}
	// No inline composer / floating input over the article.
	if tt.HasText("输入你的问题") || tt.HasExactText("提问") {
		t.Fatalf("selection pill must not show a floating inline input, got %q", tt.Texts())
	}
	for _, acc := range tt.AccessAll() {
		if acc.Role == ui.RoleTextField {
			t.Fatalf("expected no text input while selection pill is shown, got %+v", acc)
		}
	}
	if app.RightPanelOpen.Peek() {
		t.Fatal("selecting text must not open the right panel automatically")
	}

	// --- Part 2: Clicking 快速提问 dismisses the pill and focuses the SideChat input ---
	if err := tt.Click("快速提问"); err != nil {
		t.Fatalf("click 快速提问 in selection pill: %v (texts=%q)", err, tt.Texts())
	}
	tt.Frame()

	if app.SelectionPillOpen.Peek() {
		t.Fatal("expected selection pill dismissed after clicking 快速提问")
	}
	if tt.HasExactText("复制") {
		t.Fatalf("expected floating selection pill actions hidden after handoff, got %q", tt.Texts())
	}
	if !app.RightPanelOpen.Peek() || app.RightPanelTab.Peek() != uiapp.RightTabQuickAsk {
		t.Fatalf("expected right SideChat QuickAsk tab open, open=%v tab=%d", app.RightPanelOpen.Peek(), app.RightPanelTab.Peek())
	}
	if app.SelectedQuote.Peek() != "缩放因子" ||
		app.SelectedPrefix.Peek() != anchor.PrefixText ||
		app.SelectedSuffix.Peek() != anchor.SuffixText ||
		app.SelectedOccurrence.Peek() != 1 {
		t.Fatalf("expected selected quote metadata kept attached, quote=%q prefix=%q suffix=%q occ=%d",
			app.SelectedQuote.Peek(), app.SelectedPrefix.Peek(), app.SelectedSuffix.Peek(), app.SelectedOccurrence.Peek())
	}

	question := "为什么缩放因子能稳定训练？"
	tt.Type(question)
	tt.Frame()
	if app.QuickAskDraft.Peek() != question {
		t.Fatalf("expected SideChat input focused and typed draft %q, got %q", question, app.QuickAskDraft.Peek())
	}
	tt.Key(0, ui.KeyEnter)

	// --- Part 3: Answer streams live in the right-hand SideChat panel ---
	waitUntil(t, tt, "SideChat answer chunk 1 streamed live", func() bool {
		return app.QuickAskStreaming.Peek() &&
			strings.Contains(app.QuickAskStreamPreview.Peek(), chunk1) &&
			tt.HasText(chunk1)
	})
	if !app.RightPanelOpen.Peek() {
		t.Fatal("SideChat panel must stay open while streaming")
	}
	if !tt.HasText("停止") {
		t.Fatalf("expected 停止 button while streaming, got %q", tt.Texts())
	}

	close(release)
	waitUntil(t, tt, "SideChat answer completed and persisted", func() bool {
		return !app.QuickAskStreaming.Peek() &&
			!app.AnswerBubbleOpen.Peek() &&
			len(app.QuickAsks.Peek()) == beforeQAs+1
	})
	tt.Frame()

	if app.AnswerBubbleOpen.Peek() {
		t.Fatal("SideChat submission must not open a floating answer bubble")
	}
	if strings.TrimSpace(app.SelectedQuote.Peek()) != "" {
		t.Fatalf("expected selection cleared after save, got %q", app.SelectedQuote.Peek())
	}
	if !tt.HasText(chunk1) || !tt.HasText(chunk2) {
		t.Fatalf("expected SideChat saved card to show full streamed answer, got %q", tt.Texts())
	}

	savedList, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks after SideChat save: %v", err)
	}
	var saved model.QuickAsk
	foundSaved := false
	for _, qa := range savedList {
		if qa.Question == question {
			saved = qa
			foundSaved = true
		}
	}
	if !foundSaved {
		t.Fatalf("expected QuickAsk persisted in SQLite, got %+v", savedList)
	}
	if saved.QuoteText != "缩放因子" || saved.Occurrence != 1 {
		t.Fatalf("unexpected saved quote anchor: %+v", saved)
	}
	if !strings.Contains(saved.AnswerMD, chunk1) || !strings.Contains(saved.AnswerMD, chunk2) {
		t.Fatalf("expected full streamed answer persisted, got %q", saved.AnswerMD)
	}
	// Stored ContentMD must never be annotated.
	storedNode, err := st.GetNode(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("GetNode after save: %v", err)
	}
	if strings.Contains(storedNode.ContentMD, "quickask://") || strings.Contains(storedNode.ContentMD, "<mark>") {
		t.Fatalf("stored ContentMD must not be modified with annotations: %q", storedNode.ContentMD)
	}

	// --- Part 4: Clicking highlighted lesson text opens the read-only Answer Bubble ---
	if !tt.HasText("缩放因子") {
		t.Fatalf("expected lesson text still rendered, got %q", tt.Texts())
	}
	if !clickAccessLink(tt, "缩放因子") {
		t.Fatalf("expected annotated lesson text to render as a link; access=%+v", tt.AccessAll())
	}
	tt.Frame()
	if !app.AnswerBubbleOpen.Peek() {
		t.Fatalf("expected clicking annotated text to open answer bubble; texts=%q", tt.Texts())
	}
	if !tt.HasText("问："+question) || !tt.HasText(chunk1) || !tt.HasText(chunk2) {
		t.Fatalf("expected answer bubble content, got %q", tt.Texts())
	}
	if !tt.HasText("继续提问") || !tt.HasText("转为分支") || !tt.HasText("删除") {
		t.Fatalf("expected answer bubble actions, got %q", tt.Texts())
	}

	// --- Part 5: 继续提问 closes the bubble, reattaches quote, opens & focuses SideChat ---
	if err := tt.Click("继续提问"); err != nil {
		t.Fatalf("click 继续提问: %v", err)
	}
	tt.Frame()
	if app.AnswerBubbleOpen.Peek() {
		t.Fatal("expected answer bubble closed after 继续提问")
	}
	if !app.RightPanelOpen.Peek() || app.RightPanelTab.Peek() != uiapp.RightTabQuickAsk {
		t.Fatalf("expected right SideChat open after 继续提问, open=%v tab=%d", app.RightPanelOpen.Peek(), app.RightPanelTab.Peek())
	}
	if app.SelectedQuote.Peek() != "缩放因子" {
		t.Fatalf("expected quote re-attached after 继续提问, got %q", app.SelectedQuote.Peek())
	}
	if app.SelectionPillOpen.Peek() {
		t.Fatal("expected floating pill dismissed after 继续提问 handoff")
	}
	followQ := "继续追问缩放因子的取值"
	tt.Type(followQ)
	tt.Frame()
	if app.QuickAskDraft.Peek() != followQ {
		t.Fatalf("expected SideChat input focused after 继续提问, got draft %q", app.QuickAskDraft.Peek())
	}
	app.QuickAskDraft.Set("")
	tt.Frame()

	// Close SideChat so answer bubble actions are unambiguous, then verify × and Esc close it.
	app.RightPanelOpen.Set(false)
	tt.Frame()
	if !clickAccessLink(tt, "缩放因子") {
		t.Fatal("expected annotated lesson link to reopen answer bubble")
	}
	tt.Frame()
	if !app.AnswerBubbleOpen.Peek() {
		t.Fatal("expected answer bubble reopened")
	}
	if err := tt.Click("×"); err != nil {
		t.Fatalf("click × on answer bubble: %v", err)
	}
	tt.Frame()
	if app.AnswerBubbleOpen.Peek() {
		t.Fatal("expected answer bubble dismissed by ×")
	}

	// --- Part 6: Multiple QAs on same quote group in answer bubble; deleting removes highlight ---
	if !clickAccessLink(tt, "缩放因子") {
		t.Fatal("expected annotated lesson link to reopen answer bubble for grouping")
	}
	tt.Frame()
	if !app.AnswerBubbleOpen.Peek() {
		t.Fatal("expected answer bubble reopened")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.AnswerBubbleOpen.Peek() {
		t.Fatal("expected Escape to dismiss answer bubble")
	}

	qa2, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		CourseID:   course.ID,
		NodeID:     "node-ch2-s1",
		TargetType: "lesson",
		TargetID:   "node-ch2-s1",
		QuoteText:  anchor.QuoteText,
		PrefixText: anchor.PrefixText,
		SuffixText: anchor.SuffixText,
		Occurrence: anchor.Occurrence,
		Question:   "第二个问题：缩放因子具体取多少？",
		AnswerMD:   "通常取 $\\sqrt{d_k}$。",
		EngineUsed: "test:second",
	})
	if err != nil {
		t.Fatalf("CreateQuickAsk second: %v", err)
	}
	items, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks second: %v", err)
	}
	app.QuickAsks.Set(items)
	tt.Frame()
	if !clickAccessLink(tt, "缩放因子") {
		t.Fatal("expected annotated lesson link to reopen grouped answer bubble")
	}
	tt.Frame()
	waitUntil(t, tt, "grouped second QA shown in answer bubble", func() bool {
		return tt.HasText("2 条提问") && tt.HasText("第二个问题：缩放因子具体取多少？")
	})

	// Delete both QAs on this quote: first leaves bubble open with the sibling, last closes it.
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("click 删除 for first QA: %v", err)
	}
	waitUntil(t, tt, "first grouped QA deleted and bubble stays open", func() bool {
		return app.AnswerBubbleOpen.Peek() && len(app.QuickAsks.Peek()) == beforeQAs+1
	})
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("click 删除 for last QA: %v", err)
	}
	waitUntil(t, tt, "last QA deleted and answer bubble closed", func() bool {
		return !app.AnswerBubbleOpen.Peek() && len(app.QuickAsks.Peek()) == beforeQAs
	})
	tt.Frame()

	remaining, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks after delete: %v", err)
	}
	for _, qa := range remaining {
		if qa.ID == saved.ID || qa.ID == qa2.ID {
			t.Fatalf("expected deleted QuickAsk %q to be gone from SQLite", qa.ID)
		}
	}

	// Highlight must be gone: the excerpt no longer renders as a clickable link.
	if clickAccessLink(tt, "缩放因子") {
		tt.Frame()
		t.Fatalf("expected annotation highlight removed after deleting all QAs; answerOpen=%v", app.AnswerBubbleOpen.Peek())
	}
	if app.AnswerBubbleOpen.Peek() {
		t.Fatalf("expected no answer bubble after deleting all QAs; texts=%q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in selection bubble UI test: %v", u)
	}
}

// clickAccessLink clicks the center of the first visible link access node with
// the given accessible name.
func clickAccessLink(tt *ui.Tester, name string) bool {
	for _, acc := range tt.AccessAll() {
		if acc.Role == ui.RoleLink && acc.Name == name && acc.Bounds.W > 0 && acc.Bounds.H > 0 {
			tt.ClickAt(acc.Bounds.Center())
			return true
		}
	}
	return false
}
