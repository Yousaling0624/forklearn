package uiapp_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

type gatedMockForkEngine struct {
	mu      sync.Mutex
	gate    chan struct{}
	calls   int
	lastReq ai.ChatRequest
}

func (e *gatedMockForkEngine) ID() string          { return "mock:fork-tutor" }
func (e *gatedMockForkEngine) DisplayName() string { return "Mock Fork Tutor" }

func (e *gatedMockForkEngine) StreamChat(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
	e.mu.Lock()
	e.calls++
	e.lastReq = req
	gate := e.gate
	e.mu.Unlock()

	if onChunk != nil {
		onChunk(ai.Chunk{
			Delta:      "缩放因子 $\\sqrt{d_k}$ 的核心作用是",
			EngineUsed: e.ID(),
		})
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if onChunk != nil {
		onChunk(ai.Chunk{
			Delta:      "防止点积方差随维度增长而导致 Softmax 梯度消失。",
			EngineUsed: e.ID(),
			Done:       true,
		})
	}
	return nil
}

func (e *gatedMockForkEngine) GenerateStructured(ctx context.Context, req ai.StructuredRequest) (string, error) {
	return `{}`, nil
}

func TestTreeCanvasPanZoomCollapseAndCenter(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("奇数章排在上方、偶数章排在下方 · 拖拽平移 · 滚轮缩放") {
		t.Fatalf("expected GPU tree canvas control bar text, got %q", tt.Texts())
	}

	fullLayout := app.ComputeTreeLayout()
	if len(fullLayout.Nodes) < 8 {
		t.Fatalf("expected full expanded seed tree (>=8 nodes), got %d", len(fullLayout.Nodes))
	}

	// Collapse all chapters via toolbar button.
	if err := tt.Click("收起章"); err != nil {
		t.Fatalf("expected to click 收起章 button: %v", err)
	}
	tt.Frame()

	collapsedLayout := app.ComputeTreeLayout()
	if len(collapsedLayout.Nodes) >= len(fullLayout.Nodes) {
		t.Fatalf("expected collapsed layout to have fewer nodes: full=%d collapsed=%d", len(fullLayout.Nodes), len(collapsedLayout.Nodes))
	}

	// Expand all nodes again.
	if err := tt.Click("全量展开"); err != nil {
		t.Fatalf("expected to click 全量展开 button: %v", err)
	}
	tt.Frame()
	if len(app.ComputeTreeLayout().Nodes) != len(fullLayout.Nodes) {
		t.Fatalf("expected full expansion to restore %d nodes, got %d", len(fullLayout.Nodes), len(app.ComputeTreeLayout().Nodes))
	}

	// Zoom in and out via toolbar controls.
	z0 := app.TreeZoom.Peek()
	if err := tt.Click("+"); err != nil {
		t.Fatalf("expected to click + zoom button: %v", err)
	}
	tt.Frame()
	if app.TreeZoom.Peek() <= z0 {
		t.Fatalf("expected zoom in to increase TreeZoom: before=%.2f after=%.2f", z0, app.TreeZoom.Peek())
	}
	if err := tt.Click("−"); err != nil {
		t.Fatalf("expected to click − zoom button: %v", err)
	}
	tt.Frame()

	// Select a non-root node and center it.
	app.SelectNode("node-ch2-s1")
	tt.Frame()
	if err := tt.Click("居中当前"); err != nil {
		t.Fatalf("expected to click 居中当前 button: %v", err)
	}
	tt.Frame()
	if app.TreePanX.Peek() == 0 && app.TreePanY.Peek() == 0 {
		t.Fatalf("expected CenterActiveNode on non-root section to adjust pan offset")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in tree canvas test: %v", u)
	}
}

func TestForkBranchWorkflowStreamingNestedAndBackToTrunk(t *testing.T) {
	gate := make(chan struct{})
	mockEng := &gatedMockForkEngine{gate: gate}

	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		ForkChatEngine: func() ai.Engine { return mockEng },
	})
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()

	// Switch to Study split view on trunk section node-ch2-s1.
	app.SelectNode("node-ch2-s1")
	app.ViewMode.Set(uiapp.ViewModeStudy)
	tt.Frame()

	// Open Fork modal from trunk reader header.
	if err := tt.Click("新建分支"); err != nil {
		t.Fatalf("expected to click 发起 Fork button in study reader: %v (texts=%q)", err, tt.Texts())
	}
	tt.Frame()
	if !app.ForkModalOpen.Peek() {
		t.Fatal("expected Fork creation modal to open")
	}

	app.ForkModalTitle.Set("为什么除以 sqrt(d_k)")
	app.ForkModalQuote.Set("Scaled Dot-Product Attention 除以 sqrt(d_k)")
	app.ForkModalQuestion.Set("如果不除以 sqrt(d_k) 会发生什么？")
	tt.Frame()

	if err := tt.Click("新建分支"); err != nil {
		t.Fatalf("expected to click 创建分支 button: %v", err)
	}

	// Wait for fork node to be created and streaming preview to appear while gate is held.
	waitUntil(t, tt, "fork node created and streaming started", func() bool {
		n := app.ActiveNode.Peek()
		return n.Kind == model.NodeKindFork &&
			n.Title == "为什么除以 sqrt(d_k)" &&
			app.ForkStreaming.Peek() &&
			strings.Contains(app.ForkStreamPreview.Peek(), "核心作用是")
	})

	fork1 := app.ActiveNode.Peek()
	if fork1.TrunkAncestorID != "node-ch2-s1" {
		t.Fatalf("expected fork1 trunk_ancestor_id=node-ch2-s1, got %q", fork1.TrunkAncestorID)
	}
	if !tt.HasText("Scaled Dot-Product Attention 除以 sqrt(d_k)") {
		t.Fatalf("expected origin quote rendered in fork workspace, got %q", tt.Texts())
	}

	// Release streaming gate and verify full assistant reply is persisted in SQLite.
	close(gate)
	waitUntil(t, tt, "fork stream completed and persisted", func() bool {
		return !app.ForkStreaming.Peek() && len(app.ForkMessages.Peek()) >= 2
	})

	msgs, err := st.ListMessages(context.Background(), fork1.ID)
	if err != nil {
		t.Fatalf("ListMessages(fork1): %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != "user" || msgs[1].Role != "assistant" {
		t.Fatalf("expected 2 persisted messages (user+assistant), got %+v", msgs)
	}
	if !strings.Contains(msgs[1].ContentMD, "Softmax 梯度消失") {
		t.Fatalf("expected full streamed reply persisted in SQLite, got %q", msgs[1].ContentMD)
	}

	// Create a nested child Fork inside fork1.
	if err := tt.Click("新建子分支"); err != nil {
		t.Fatalf("expected to click 发起子分支 button: %v", err)
	}
	tt.Frame()
	app.ForkModalTitle.Set("Softmax 饱和区推导")
	app.ForkModalQuestion.Set("")
	tt.Frame()
	if err := tt.Click("新建分支"); err != nil {
		t.Fatalf("expected to click 创建分支 for nested child fork: %v", err)
	}

	waitUntil(t, tt, "nested child fork created", func() bool {
		n := app.ActiveNode.Peek()
		return n.Kind == model.NodeKindFork && n.Title == "Softmax 饱和区推导"
	})

	fork2 := app.ActiveNode.Peek()
	if fork2.ParentID != fork1.ID {
		t.Fatalf("expected fork2 parent_id=%q, got %q", fork1.ID, fork2.ParentID)
	}
	if fork2.TrunkAncestorID != "node-ch2-s1" {
		t.Fatalf("expected nested fork2 trunk_ancestor_id=node-ch2-s1, got %q", fork2.TrunkAncestorID)
	}

	// Click 「回溯主干」 from nested fork2 -> O(1) jump straight back to node-ch2-s1.
	if err := tt.Click("回溯主干"); err != nil {
		t.Fatalf("expected to click 回溯主干 button: %v", err)
	}
	tt.Frame()
	if app.ActiveNodeID.Peek() != "node-ch2-s1" {
		t.Fatalf("expected 回溯主干 to jump to node-ch2-s1, got %q", app.ActiveNodeID.Peek())
	}

	// Toggle learn status on trunk section to 已掌握 and verify persistence.
	if err := tt.Click("已掌握"); err != nil {
		t.Fatalf("expected to click 已掌握 status pill: %v", err)
	}
	waitUntil(t, tt, "learn status updated to mastered", func() bool {
		return app.ActiveNode.Peek().LearnStatus == model.LearnStatusMastered
	})
	persistedTrunk, err := st.GetNode(context.Background(), "node-ch2-s1")
	if err != nil || persistedTrunk.LearnStatus != model.LearnStatusMastered {
		t.Fatalf("expected persisted trunk learn_status=mastered, got %+v err=%v", persistedTrunk, err)
	}

	// Navigate back to fork1 and cascade-delete the entire Fork subtree (fork1 + fork2).
	app.SelectNode(fork1.ID)
	tt.Frame()
	if err := tt.Click("删除分支"); err != nil {
		t.Fatalf("expected to click 删除分支 button: %v", err)
	}
	tt.Frame()
	if !tt.HasText("确认删除") {
		t.Fatalf("expected delete confirmation dialog, got %q", tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("expected to click 确认删除 in confirm dialog: %v", err)
	}

	waitUntil(t, tt, "fork subtree cascade deleted and returned to trunk", func() bool {
		if app.ActiveNodeID.Peek() != "node-ch2-s1" {
			return false
		}
		for _, n := range app.Nodes.Peek() {
			if n.ID == fork1.ID || n.ID == fork2.ID {
				return false
			}
		}
		return true
	})

	if _, err := st.GetNode(context.Background(), "node-ch2-s1"); err != nil {
		t.Fatalf("expected trunk node-ch2-s1 intact after fork cascade delete, err=%v", err)
	}
	if _, err := st.GetNode(context.Background(), fork1.ID); err == nil {
		t.Fatalf("expected fork1 to be deleted from SQLite")
	}
	if _, err := st.GetNode(context.Background(), fork2.ID); err == nil {
		t.Fatalf("expected nested fork2 to be cascade-deleted from SQLite")
	}

	time.Sleep(20 * time.Millisecond)
	tt.Frame()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in fork workflow test: %v", u)
	}
}
