package uiapp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

func TestRepeatedPhraseAnchorComputationAndDualLocate(t *testing.T) {
	plain := "第一段先介绍注意力权重的基本定义，帮助建立直觉。\n" +
		"第二段推导缩放点积后，经过 Softmax 归一化得到注意力权重矩阵，用于加权求和。\n" +
		"第三段讨论多头机制下不同子空间的注意力权重分布差异。"

	phrase := "注意力权重"
	plainRunes := []rune(plain)
	var positions []int
	pRunes := []rune(phrase)
	for i := 0; i <= len(plainRunes)-len(pRunes); i++ {
		if string(plainRunes[i:i+len(pRunes)]) == phrase {
			positions = append(positions, i)
		}
	}
	if len(positions) != 3 {
		t.Fatalf("expected 3 occurrences of %q, found %d", phrase, len(positions))
	}

	// Compute anchor for the 2nd occurrence.
	anchor2 := uiapp.ComputeQuoteAnchor(plain, phrase, positions[1])
	if anchor2.Occurrence != 2 {
		t.Fatalf("expected occurrence=2, got %d", anchor2.Occurrence)
	}
	if !strings.Contains(anchor2.PrefixText, "Softmax 归一化得到") {
		t.Fatalf("expected prefix context around 2nd occurrence, got %q", anchor2.PrefixText)
	}
	if !strings.Contains(anchor2.SuffixText, "矩阵，用于加权求和") {
		t.Fatalf("expected suffix context around 2nd occurrence, got %q", anchor2.SuffixText)
	}

	// Exact locate in unmodified text.
	start, end, found := uiapp.LocateQuoteAnchor(plain, anchor2)
	if !found || start != positions[1] || end != positions[1]+len(pRunes) {
		t.Fatalf("expected exact locate at [%d,%d), got found=%v [%d,%d)", positions[1], positions[1]+len(pRunes), found, start, end)
	}

	// Shift document by prepending a new paragraph containing another identical phrase.
	// Dual matching (prefix/suffix context) must still pinpoint the original 2nd (now 3rd) occurrence!
	shiftedPrefix := "新增导言：注意力权重在现代架构中非常核心。\n"
	shiftedPlain := shiftedPrefix + plain
	expectedShiftedStart := len([]rune(shiftedPrefix)) + positions[1]

	s2, e2, found2 := uiapp.LocateQuoteAnchor(shiftedPlain, anchor2)
	if !found2 || s2 != expectedShiftedStart || e2 != expectedShiftedStart+len(pRunes) {
		t.Fatalf("expected fuzzy context locate at shifted pos %d, got found=%v [%d,%d)", expectedShiftedStart, found2, s2, e2)
	}
}

func TestStudyReaderMathAssetsSelectionQuickAskAndDelete(t *testing.T) {
	var copiedText string
	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		CopyClipboardFn: func(text string) { copiedText = text },
	})
	defer app.Close()

	// Write a valid local SVG asset into the active course's assets/ directory.
	course := app.ActiveCourse.Peek()
	assetsDir := st.CourseAssetsDir(course.DirName)
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="32" viewBox="0 0 64 32"><rect width="64" height="32" fill="#007aff"/></svg>`)
	if err := os.WriteFile(filepath.Join(assetsDir, "attention_arch.svg"), svgBytes, 0o644); err != nil {
		t.Fatalf("write local svg asset: %v", err)
	}

	// Update node-ch2-s1 content to include inline/display math, code block, and the local SVG image.
	ctx := context.Background()
	node, err := st.GetNode(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("GetNode: %v", err)
	}
	node.ContentMD = "### 缩放点积注意力\n\n行内公式 $\\sqrt{d_k}$ 与块级公式：\n\n$$\\text{Attention}(Q,K,V)=\\text{softmax}\\left(\\frac{QK^T}{\\sqrt{d_k}}\\right)V$$\n\n![注意力结构图](assets/attention_arch.svg)\n\n```python\nscores = q @ k.T / math.sqrt(d_k)\n```\n\n第一次提及 Softmax 概念；第二次在公式后再次提及 Softmax 归一化权重。\n"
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
	tt.Frame()

	// Wait for seeded QuickAsk list to load for node-ch2-s1.
	waitUntil(t, tt, "quick asks loaded for node-ch2-s1", func() bool {
		return len(app.QuickAsks.Peek()) > 0
	})

	// Verify Markdown reader renders heading and code content without crashing on math/assets.
	if !tt.HasText("缩放点积注意力") {
		t.Fatalf("expected lesson heading rendered, got %q", tt.Texts())
	}

	// Simulate user completing a text selection -> floating bar should appear.
	plain := uiapp.MarkdownToPlainText(node.ContentMD)
	anchor := uiapp.ComputeQuoteAnchor(plain, "Softmax", strings.LastIndex(plain, "Softmax"))
	app.ApplySelection("lesson", "node-ch2-s1", anchor)
	tt.Frame()

	if !tt.HasText("快速提问") || !tt.HasText("转为分支") {
		t.Fatalf("expected floating selection action bar buttons, got %q", tt.Texts())
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("expected to click 复制 on selection floating bar: %v", err)
	}
	tt.Frame()
	if copiedText != "Softmax" {
		t.Fatalf("expected copied selection 'Softmax', got %q", copiedText)
	}

	// Create a known QuickAsk annotation for localization and deletion tests.
	qa, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		CourseID:   course.ID,
		NodeID:     "node-ch2-s1",
		TargetType: "lesson",
		TargetID:   "node-ch2-s1",
		QuoteText:  anchor.QuoteText,
		PrefixText: anchor.PrefixText,
		SuffixText: anchor.SuffixText,
		Occurrence: anchor.Occurrence,
		Question:   "第二次出现的 Softmax 具体作用是什么？",
		AnswerMD:   "将缩放后的点积分数映射为概率分布。",
		EngineUsed: "test:local",
	})
	if err != nil {
		t.Fatalf("CreateQuickAsk: %v", err)
	}
	items, _ := st.ListQuickAsks(ctx, "node-ch2-s1")
	app.QuickAsks.Set(items)
	tt.Frame()

	// Locate original excerpt in reader.
	app.LocateQuickAskInReader(qa)
	tt.Frame()
	if !tt.HasText("原文定位命中") {
		t.Fatalf("expected located anchor banner in reader, got %q", tt.Texts())
	}

	// Delete QuickAsk annotation and verify removal from both UI and SQLite.
	beforeCount := len(app.QuickAsks.Peek())
	app.DeleteQuickAskAsync(qa.ID)
	waitUntil(t, tt, "quick ask deleted", func() bool {
		return len(app.QuickAsks.Peek()) == beforeCount-1
	})
	remaining, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks after delete: %v", err)
	}
	for _, r := range remaining {
		if r.ID == qa.ID {
			t.Fatalf("expected QuickAsk %q to be deleted from SQLite", qa.ID)
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in M6 reader test: %v", u)
	}
}

type sseGateRound struct {
	chunk1   string
	chunk2   string
	release  chan struct{}
	canceled chan struct{}
}

func TestGatedSSEQuickAskAndForkStreamingPlusNodeSwitchCancel(t *testing.T) {
	var (
		mu       sync.Mutex
		reqIndex int
		rounds   = []*sseGateRound{
			{
				chunk1:   "【QuickAsk流段1】缩放因子防止点积过大，",
				chunk2:   "【QuickAsk流段2】从而保持 Softmax 梯度稳定。",
				release:  make(chan struct{}),
				canceled: make(chan struct{}),
			},
			{
				chunk1:   "【Fork流段1】当维度 d_k 增大时，",
				chunk2:   "【Fork流段2】点积方差线性增长。",
				release:  make(chan struct{}),
				canceled: make(chan struct{}),
			},
			{
				chunk1:   "【待取消流段1】这段回答将在切换节点时被中断，",
				chunk2:   "【不应到达的流段2】不应写入数据库。",
				release:  make(chan struct{}),
				canceled: make(chan struct{}),
			},
		}
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		idx := reqIndex
		reqIndex++
		mu.Unlock()
		if idx >= len(rounds) {
			http.Error(w, "unexpected extra request", http.StatusInternalServerError)
			return
		}
		rd := rounds[idx]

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

		writeDelta(rd.chunk1)

		select {
		case <-rd.release:
			writeDelta(rd.chunk2)
			fmt.Fprint(w, "data: [DONE]\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			close(rd.canceled)
			return
		}
	}))
	defer srv.Close()

	sseEngine := ai.NewOpenAIEngine(model.AIProvider{
		ID:      "prov-sse-test",
		Name:    "Gated SSE Test",
		BaseURL: srv.URL + "/v1",
		APIKey:  "test-key",
	}, "gpt-test", srv.Client())

	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		ForkChatEngine: func() ai.Engine { return sseEngine },
	})
	defer app.Close()

	tt := ui.NewTester(app.View, 1360, 860)
	defer tt.Close()

	app.SelectNode("node-ch2-s1")
	app.ViewMode.Set(uiapp.ViewModeStudy)
	tt.Frame()

	// --- Part A: Right-panel QuickAsk incremental SSE streaming before stream ends ---
	beforeQAs, _ := st.ListQuickAsks(context.Background(), "node-ch2-s1")
	app.QuickAskDraft.Set("为什么 Softmax 前要缩放？")
	tt.Frame()
	if err := tt.Click("快速提问"); err != nil {
		t.Fatalf("expected to click 快速提问 button in right panel: %v (texts=%q)", err, tt.Texts())
	}

	// Assert chunk 1 is rendered incrementally BEFORE releasing the SSE gate.
	waitUntil(t, tt, "QuickAsk chunk 1 streamed live before SSE end", func() bool {
		return app.QuickAskStreaming.Peek() &&
			strings.Contains(app.QuickAskStreamPreview.Peek(), "【QuickAsk流段1】") &&
			tt.HasText("【QuickAsk流段1】")
	})

	// Release gate 0 -> stream finishes and persists combined answer to SQLite quick_asks.
	close(rounds[0].release)
	waitUntil(t, tt, "QuickAsk SSE completed and persisted", func() bool {
		return !app.QuickAskStreaming.Peek() && len(app.QuickAsks.Peek()) == len(beforeQAs)+1
	})
	afterQAs, err := st.ListQuickAsks(context.Background(), "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks after QuickAsk SSE: %v", err)
	}
	lastQA := afterQAs[len(afterQAs)-1]
	if !strings.Contains(lastQA.AnswerMD, "【QuickAsk流段1】") || !strings.Contains(lastQA.AnswerMD, "【QuickAsk流段2】") {
		t.Fatalf("expected full streamed QuickAsk persisted, got %q", lastQA.AnswerMD)
	}

	// --- Part B: Right-panel 「Fork 深入」 incremental SSE streaming before stream ends ---
	app.QuickAskDraft.Set("请深入推导点积方差")
	tt.Frame()
	if err := tt.Click("转为分支深入追问"); err != nil {
		t.Fatalf("expected to click Fork 深入 button in right panel: %v", err)
	}

	waitUntil(t, tt, "Fork chunk 1 streamed live before SSE end", func() bool {
		return app.ActiveNode.Peek().Kind == model.NodeKindFork &&
			app.ForkStreaming.Peek() &&
			strings.Contains(app.ForkStreamPreview.Peek(), "【Fork流段1】") &&
			tt.HasText("【Fork流段1】")
	})
	forkNodeID := app.ActiveNodeID.Peek()

	close(rounds[1].release)
	waitUntil(t, tt, "Fork SSE completed and persisted", func() bool {
		return !app.ForkStreaming.Peek() && len(app.ForkMessages.Peek()) >= 2
	})
	forkMsgs, err := st.ListMessages(context.Background(), forkNodeID)
	if err != nil || len(forkMsgs) < 2 {
		t.Fatalf("expected persisted Fork messages, got %+v err=%v", forkMsgs, err)
	}
	if !strings.Contains(forkMsgs[1].ContentMD, "【Fork流段2】") {
		t.Fatalf("expected full streamed Fork reply persisted, got %q", forkMsgs[1].ContentMD)
	}

	// --- Part C: Switching nodes mid-stream cancels the in-flight SSE stream & cleans state ---
	app.SelectNode("node-ch2-s1")
	tt.Frame()
	countBeforeCancel, _ := st.ListQuickAsks(context.Background(), "node-ch2-s1")
	otherCountBefore, _ := st.ListQuickAsks(context.Background(), "node-ch1-s1")

	app.QuickAskDraft.Set("这个提问将被切换节点取消")
	tt.Frame()
	if err := tt.Click("快速提问"); err != nil {
		t.Fatalf("expected to click 快速提问 for cancel test: %v", err)
	}

	waitUntil(t, tt, "third QuickAsk stream received chunk 1", func() bool {
		return app.QuickAskStreaming.Peek() && strings.Contains(app.QuickAskStreamPreview.Peek(), "【待取消流段1】")
	})

	// Switch to a different node while round[2] SSE stream is still open!
	app.SelectNode("node-ch1-s1")
	tt.Frame()

	if app.QuickAskStreaming.Peek() {
		t.Fatal("expected QuickAskStreaming to be false immediately after switching node")
	}
	if app.QuickAskStreamPreview.Peek() != "" {
		t.Fatalf("expected QuickAskStreamPreview to be cleared on node switch, got %q", app.QuickAskStreamPreview.Peek())
	}

	// Verify the SSE server observed HTTP context cancellation promptly.
	select {
	case <-rounds[2].canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for in-flight SSE request to be canceled on node switch")
	}

	// Ensure no partial QuickAsk leaked into SQLite for either node.
	countAfterCancel, _ := st.ListQuickAsks(context.Background(), "node-ch2-s1")
	otherCountAfter, _ := st.ListQuickAsks(context.Background(), "node-ch1-s1")
	if len(countAfterCancel) != len(countBeforeCancel) {
		t.Fatalf("canceled stream should not persist QuickAsk on old node: before=%d after=%d", len(countBeforeCancel), len(countAfterCancel))
	}
	if len(otherCountAfter) != len(otherCountBefore) {
		t.Fatalf("canceled stream should not persist QuickAsk on new node: before=%d after=%d", len(otherCountBefore), len(otherCountAfter))
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in gated SSE test: %v", u)
	}
}
