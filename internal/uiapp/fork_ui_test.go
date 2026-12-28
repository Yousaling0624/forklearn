package uiapp_test

import (
	"context"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/tree"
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

	if !tt.HasText("主干横向延伸 · 章节上下交替生长 · 拖拽平移 · 滚轮缩放") {
		t.Fatalf("expected GPU tree canvas control bar text, got %q", tt.Texts())
	}
	if app.TreeOrientation.Peek() != tree.OrientationHorizontal {
		t.Fatalf("expected desktop learning tree to default to horizontal, got %q", app.TreeOrientation.Peek())
	}
	if app.ComputeTreeLayout().Orientation != tree.OrientationHorizontal {
		t.Fatalf("expected default layout to be horizontal")
	}

	// Chapters start collapsed by default: only root + chapters are visible.
	collapsedLayout := app.ComputeTreeLayout()
	if len(collapsedLayout.Nodes) >= len(app.Nodes.Peek()) {
		t.Fatalf("expected default collapsed layout to hide children: visible=%d total=%d", len(collapsedLayout.Nodes), len(app.Nodes.Peek()))
	}
	if _, ok := collapsedLayout.ByID["node-ch1-s1"]; ok {
		t.Fatal("expected section node-ch1-s1 hidden by default")
	}
	if _, ok := collapsedLayout.ByID["node-fork-softmax"]; ok {
		t.Fatal("expected fork node-fork-softmax hidden by default")
	}
	if !app.TreeCollapsed.Peek()["node-ch1"] || !app.TreeCollapsed.Peek()["node-ch2"] || !app.TreeCollapsed.Peek()["node-ch3"] {
		t.Fatalf("expected default TreeCollapsed to collapse all chapters with children, got %+v", app.TreeCollapsed.Peek())
	}
	if app.TreeCollapsed.Peek()["node-root"] {
		t.Fatal("expected root to stay expanded by default")
	}
	if !app.OutlineCollapsed.Peek()["node-ch1"] || !app.OutlineCollapsed.Peek()["node-ch2"] {
		t.Fatalf("expected default OutlineCollapsed to collapse all chapters with children, got %+v", app.OutlineCollapsed.Peek())
	}

	// Expand all nodes via toolbar button.
	if err := tt.Click("一键展开"); err != nil {
		t.Fatalf("expected to click 一键展开 button: %v", err)
	}
	tt.Frame()
	fullLayout := app.ComputeTreeLayout()
	if len(fullLayout.Nodes) != len(app.Nodes.Peek()) {
		t.Fatalf("expected full expansion to show all %d nodes, got %d", len(app.Nodes.Peek()), len(fullLayout.Nodes))
	}
	if _, ok := fullLayout.ByID["node-ch1-s1"]; !ok {
		t.Fatal("expected section node-ch1-s1 visible after 一键展开")
	}
	if _, ok := fullLayout.ByID["node-fork-softmax"]; !ok {
		t.Fatal("expected fork node-fork-softmax visible after 一键展开")
	}

	// Collapse chapters again via toolbar button.
	if err := tt.Click("收起小节"); err != nil {
		t.Fatalf("expected to click 收起小节 button: %v", err)
	}
	tt.Frame()
	if got := len(app.ComputeTreeLayout().Nodes); got != len(collapsedLayout.Nodes) {
		t.Fatalf("expected 收起小节 to restore default collapsed node count %d, got %d", len(collapsedLayout.Nodes), got)
	}
	if _, ok := app.ComputeTreeLayout().ByID["node-ch2-s1"]; ok {
		t.Fatal("expected section node-ch2-s1 hidden after 收起小节")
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

	// Selecting a nested section auto-expands its ancestor chapter in both trees.
	app.SelectNode("node-ch2-s1")
	tt.Frame()
	if app.TreeCollapsed.Peek()["node-ch2"] {
		t.Fatal("expected TreeCollapsed ancestor chapter node-ch2 auto-expanded after SelectNode(section)")
	}
	if app.OutlineCollapsed.Peek()["node-ch2"] {
		t.Fatal("expected OutlineCollapsed ancestor chapter node-ch2 auto-expanded after SelectNode(section)")
	}
	if !app.TreeCollapsed.Peek()["node-ch1"] {
		t.Fatal("expected unrelated chapter node-ch1 to remain collapsed")
	}
	expandedLayout := app.ComputeTreeLayout()
	box, ok := expandedLayout.ByID["node-ch2-s1"]
	if !ok {
		t.Fatal("expected section node-ch2-s1 visible after auto-expanding ancestor chapter")
	}
	if _, ok := expandedLayout.ByID["node-fork-softmax"]; !ok {
		t.Fatal("expected fork child of node-ch2-s1 visible after auto-expanding ancestor chapter")
	}

	// Center the selected section.
	if err := tt.Click("居中当前"); err != nil {
		t.Fatalf("expected to click 居中当前 button: %v", err)
	}
	tt.Frame()
	cx, cy := box.Center()
	zoom := app.TreeZoom.Peek()
	if math.Abs(float64(app.TreePanX.Peek()+cx*zoom)) > 0.01 || math.Abs(float64(app.TreePanY.Peek()+cy*zoom)) > 0.01 {
		t.Fatalf("expected CenterActiveNode pan (-cx*zoom, -cy*zoom)=(%.2f, %.2f), got (%.2f, %.2f)",
			-cx*zoom, -cy*zoom, app.TreePanX.Peek(), app.TreePanY.Peek())
	}

	// One-click orientation toggle: horizontal -> vertical -> horizontal, re-fitting each time.
	if err := tt.Click("切换竖向"); err != nil {
		t.Fatalf("expected to click 切换竖向 button: %v", err)
	}
	tt.Frame()
	if app.TreeOrientation.Peek() != tree.OrientationVertical {
		t.Fatalf("expected 切换竖向 to switch orientation to vertical, got %q", app.TreeOrientation.Peek())
	}
	verticalLayout := app.ComputeTreeLayout()
	if verticalLayout.Orientation != tree.OrientationVertical || verticalLayout.Trunk.Horizontal {
		t.Fatalf("expected vertical spine layout after toggle, got %q horizontalTrunk=%v", verticalLayout.Orientation, verticalLayout.Trunk.Horizontal)
	}
	if !tt.HasText("已切换为竖向布局") {
		t.Fatalf("expected vertical switch status after toggling vertical, got %q", tt.Texts())
	}
	if !tt.HasText("切换横向") {
		t.Fatalf("expected toolbar button to read 切换横向 in vertical mode, got %q", tt.Texts())
	}
	if err := tt.Click("切换横向"); err != nil {
		t.Fatalf("expected to click 切换横向 button: %v", err)
	}
	tt.Frame()
	if app.TreeOrientation.Peek() != tree.OrientationHorizontal {
		t.Fatalf("expected 切换横向 to switch orientation back to horizontal, got %q", app.TreeOrientation.Peek())
	}
	horizontalLayout := app.ComputeTreeLayout()
	if horizontalLayout.Orientation != tree.OrientationHorizontal || !horizontalLayout.Trunk.Horizontal {
		t.Fatalf("expected horizontal spine layout after toggle back, got %q horizontalTrunk=%v", horizontalLayout.Orientation, horizontalLayout.Trunk.Horizontal)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in tree canvas test: %v", u)
	}
}

func TestStudyOutlineDefaultCollapsedChevronToggleAndSync(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()

	if !app.OutlineCollapsed.Peek()["node-ch1"] || !app.OutlineCollapsed.Peek()["node-ch2"] || !app.OutlineCollapsed.Peek()["node-ch3"] {
		t.Fatalf("expected default OutlineCollapsed to collapse all chapters with children, got %+v", app.OutlineCollapsed.Peek())
	}
	if app.OutlineCollapsed.Peek()["node-root"] {
		t.Fatal("expected root expanded by default in OutlineCollapsed")
	}

	if err := tt.Click("沉浸分屏研读"); err != nil {
		t.Fatalf("expected to switch to study split view: %v", err)
	}
	tt.Frame()
	if !tt.HasText("课程目录") {
		t.Fatalf("expected outline sidebar header, got %q", tt.Texts())
	}

	// Chapters start collapsed: chapter rows and header toggle visible, section rows hidden.
	if !tt.HasText("第 1 章 序列建模与自注意力动机") {
		t.Fatalf("expected chapter title visible in outline, got %q", tt.Texts())
	}
	if tt.HasText("1.1 从 RNN 瓶颈到 O(1) 全局注意力") {
		t.Fatal("expected section 1.1 hidden in outline by default")
	}
	if !tt.HasText("一键展开") {
		t.Fatalf("expected outline header 一键展开 toggle, got %q", tt.Texts())
	}

	// Click the first chapter chevron to expand only that chapter.
	chevron, ok := tt.Find("▸")
	if !ok {
		t.Fatalf("expected collapsed chapter chevron ▸ in outline, got %q", tt.Texts())
	}
	tt.ClickAt(chevron.Center())
	tt.Frame()
	if app.OutlineCollapsed.Peek()["node-ch1"] {
		t.Fatalf("expected chevron click to expand node-ch1, got %+v", app.OutlineCollapsed.Peek())
	}
	if !tt.HasText("1.1 从 RNN 瓶颈到 O(1) 全局注意力") {
		t.Fatalf("expected section 1.1 visible after expanding node-ch1, got %q", tt.Texts())
	}
	if tt.HasText("2.1 缩放点积注意力与 Softmax 梯度稳定") {
		t.Fatal("expected other chapter sections still hidden after expanding only node-ch1")
	}

	// Click the same chevron location again to collapse node-ch1.
	tt.ClickAt(chevron.Center())
	tt.Frame()
	if !app.OutlineCollapsed.Peek()["node-ch1"] {
		t.Fatalf("expected second chevron click to collapse node-ch1, got %+v", app.OutlineCollapsed.Peek())
	}
	if tt.HasText("1.1 从 RNN 瓶颈到 O(1) 全局注意力") {
		t.Fatal("expected section 1.1 hidden again after collapsing node-ch1")
	}

	// Header toggle expands all chapters and flips label.
	if err := tt.Click("一键展开"); err != nil {
		t.Fatalf("expected to click outline header 一键展开: %v", err)
	}
	tt.Frame()
	if len(app.OutlineCollapsed.Peek()) != 0 {
		t.Fatalf("expected 一键展开 to clear OutlineCollapsed, got %+v", app.OutlineCollapsed.Peek())
	}
	if !tt.HasText("1.1 从 RNN 瓶颈到 O(1) 全局注意力") || !tt.HasText("2.1 缩放点积注意力与 Softmax 梯度稳定") {
		t.Fatalf("expected all sections visible after outline 一键展开, got %q", tt.Texts())
	}
	if !tt.HasText("收起小节") {
		t.Fatalf("expected outline header label 收起小节 when fully expanded, got %q", tt.Texts())
	}

	// Header toggle collapses all chapters again.
	if err := tt.Click("收起小节"); err != nil {
		t.Fatalf("expected to click outline header 收起小节: %v", err)
	}
	tt.Frame()
	if !app.OutlineCollapsed.Peek()["node-ch1"] || !app.OutlineCollapsed.Peek()["node-ch2"] || !app.OutlineCollapsed.Peek()["node-ch3"] {
		t.Fatalf("expected 收起小节 to collapse all chapters, got %+v", app.OutlineCollapsed.Peek())
	}
	if tt.HasText("1.1 从 RNN 瓶颈到 O(1) 全局注意力") {
		t.Fatal("expected section 1.1 hidden after outline 收起小节")
	}
	if !tt.HasText("一键展开") {
		t.Fatalf("expected outline header label 一键展开 after collapsing all, got %q", tt.Texts())
	}

	// Selecting a nested section auto-expands only its ancestor chapter.
	app.SelectNode("node-ch2-s1")
	tt.Frame()
	if app.OutlineCollapsed.Peek()["node-ch2"] {
		t.Fatalf("expected SelectNode section to auto-expand parent chapter node-ch2, got %+v", app.OutlineCollapsed.Peek())
	}
	if !app.OutlineCollapsed.Peek()["node-ch1"] {
		t.Fatalf("expected unrelated chapter node-ch1 to stay collapsed, got %+v", app.OutlineCollapsed.Peek())
	}
	if !tt.HasText("2.1 缩放点积注意力与 Softmax 梯度稳定") {
		t.Fatalf("expected selected section 2.1 visible in outline, got %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads in outline test: %v", u)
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
