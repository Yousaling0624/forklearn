package tree

import (
	"testing"

	"forklearn/internal/model"
)

func buildSampleTree() []model.Node {
	return []model.Node{
		{ID: "root", CourseID: "c1", Kind: model.NodeKindRoot, OrderIndex: 0, Title: "Transformer 总纲"},
		{ID: "ch1", CourseID: "c1", ParentID: "root", Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第1章 动机"},
		{ID: "ch1-s1", CourseID: "c1", ParentID: "ch1", Kind: model.NodeKindSection, OrderIndex: 1, Title: "1.1 RNN 瓶颈"},
		{ID: "ch1-s2", CourseID: "c1", ParentID: "ch1", Kind: model.NodeKindSection, OrderIndex: 2, Title: "1.2 自注意力"},
		{ID: "ch2", CourseID: "c1", ParentID: "root", Kind: model.NodeKindChapter, OrderIndex: 2, Title: "第2章 缩放点积"},
		{ID: "ch2-s1", CourseID: "c1", ParentID: "ch2", Kind: model.NodeKindSection, OrderIndex: 1, Title: "2.1 缩放因子"},
		{ID: "ch2-s2", CourseID: "c1", ParentID: "ch2", Kind: model.NodeKindSection, OrderIndex: 2, Title: "2.2 多头注意力"},
		{ID: "ch3", CourseID: "c1", ParentID: "root", Kind: model.NodeKindChapter, OrderIndex: 3, Title: "第3章 位置编码"},
		{ID: "ch3-s1", CourseID: "c1", ParentID: "ch3", Kind: model.NodeKindSection, OrderIndex: 1, Title: "3.1 正弦编码"},
		{ID: "ch4", CourseID: "c1", ParentID: "root", Kind: model.NodeKindChapter, OrderIndex: 4, Title: "第4章 编解码器"},
		{ID: "ch4-s1", CourseID: "c1", ParentID: "ch4", Kind: model.NodeKindSection, OrderIndex: 1, Title: "4.1 因果掩码"},
		// 3-level nested forks under ch2-s1 + a sibling fork under ch2-s1
		{ID: "fork1", CourseID: "c1", ParentID: "ch2-s1", TrunkAncestorID: "ch2-s1", Kind: model.NodeKindFork, OrderIndex: 1, Title: "追问1：为什么是 sqrt(d_k)"},
		{ID: "fork1-sub1", CourseID: "c1", ParentID: "fork1", TrunkAncestorID: "ch2-s1", Kind: model.NodeKindFork, OrderIndex: 1, Title: "追问2：方差证明细节"},
		{ID: "fork1-sub2", CourseID: "c1", ParentID: "fork1-sub1", TrunkAncestorID: "ch2-s1", Kind: model.NodeKindFork, OrderIndex: 1, Title: "追问3：Softmax 雅可比矩阵"},
		{ID: "fork-sib", CourseID: "c1", ParentID: "ch2-s1", TrunkAncestorID: "ch2-s1", Kind: model.NodeKindFork, OrderIndex: 2, Title: "兄弟追问：温度系数对比"},
	}
}

func TestComputeLayoutOddEvenQuadrantsAndNoOverlap(t *testing.T) {
	nodes := buildSampleTree()
	exCounts := map[string]int{
		"ch1-s1":     2,
		"ch2-s1":     3,
		"fork1-sub2": 1,
	}

	layout := ComputeLayout(nodes, LayoutOptions{
		ActiveNodeID:   "fork1-sub2",
		ExerciseCounts: exCounts,
	})

	if layout.RootID != "root" {
		t.Fatalf("expected root ID 'root', got %q", layout.RootID)
	}
	if len(layout.Nodes) != len(nodes) {
		t.Fatalf("expected %d visible nodes, got %d", len(nodes), len(layout.Nodes))
	}

	// Odd chapters (1, 3) must lie strictly in the negative Y quadrant (upper wing).
	for _, id := range []string{"ch1", "ch1-s1", "ch1-s2", "ch3", "ch3-s1"} {
		box, ok := layout.ByID[id]
		if !ok {
			t.Fatalf("missing odd-wing node %q", id)
		}
		_, cy := box.Center()
		if box.Wing != -1 || cy >= 0 || box.Y+box.H > 0 {
			t.Fatalf("expected odd-wing node %q in Y<0 quadrant, got wing=%d rect=%+v", id, box.Wing, box.Rect())
		}
	}

	// Even chapters (2, 4) and their nested forks must lie strictly in the positive Y quadrant (lower wing).
	for _, id := range []string{"ch2", "ch2-s1", "ch2-s2", "ch4", "ch4-s1", "fork1", "fork1-sub1", "fork1-sub2", "fork-sib"} {
		box, ok := layout.ByID[id]
		if !ok {
			t.Fatalf("missing even-wing node %q", id)
		}
		_, cy := box.Center()
		if box.Wing != 1 || cy <= 0 || box.Y < 0 {
			t.Fatalf("expected even-wing node %q in Y>0 quadrant, got wing=%d rect=%+v", id, box.Wing, box.Rect())
		}
	}

	// Verify monotonic depth progression in both wings.
	if !(layout.ByID["ch1-s1"].Y < layout.ByID["ch1"].Y) {
		t.Fatalf("upper wing section should sit above chapter: sec=%v ch=%v", layout.ByID["ch1-s1"].Y, layout.ByID["ch1"].Y)
	}
	if !(layout.ByID["ch2-s1"].Y > layout.ByID["ch2"].Y &&
		layout.ByID["fork1"].Y > layout.ByID["ch2-s1"].Y &&
		layout.ByID["fork1-sub1"].Y > layout.ByID["fork1"].Y &&
		layout.ByID["fork1-sub2"].Y > layout.ByID["fork1-sub1"].Y) {
		t.Fatalf("lower wing depth should expand downward monotonically")
	}

	// Verify zero overlap between any pair of cards.
	for i := 0; i < len(layout.Nodes); i++ {
		for j := i + 1; j < len(layout.Nodes); j++ {
			a := layout.Nodes[i].Rect()
			b := layout.Nodes[j].Rect()
			if rectsOverlap(a, b) {
				t.Fatalf("cards overlap: %s (%+v) vs %s (%+v)", layout.Nodes[i].Node.ID, a, layout.Nodes[j].Node.ID, b)
			}
		}
	}

	// Verify active path from 3-level nested fork back to root.
	expectedActive := []string{"root", "ch2", "ch2-s1", "fork1", "fork1-sub1", "fork1-sub2"}
	for _, id := range expectedActive {
		if !layout.ActivePath[id] || !layout.ByID[id].OnActivePath {
			t.Fatalf("expected %q to be on active path", id)
		}
	}
	if layout.ActivePath["fork-sib"] || layout.ActivePath["ch1"] {
		t.Fatalf("non-ancestor nodes must not be on active path")
	}

	// Verify fork count and exercise count aggregation.
	if got := layout.ByID["ch2-s1"].ForkCount; got != 4 {
		t.Fatalf("expected ch2-s1 ForkCount=4, got %d", got)
	}
	if got := layout.ByID["ch2"].ForkCount; got != 4 {
		t.Fatalf("expected ch2 ForkCount=4, got %d", got)
	}
	if got := layout.ByID["ch2-s1"].ExerciseCount; got != 4 {
		t.Fatalf("expected ch2-s1 subtree ExerciseCount=4 (3 direct + 1 in fork1-sub2), got %d", got)
	}
	if got := layout.ByID["root"].ExerciseCount; got != 6 {
		t.Fatalf("expected root subtree ExerciseCount=6, got %d", got)
	}
}

func TestCollapseExpandAndHitTest(t *testing.T) {
	nodes := buildSampleTree()
	collapsed := map[string]bool{"ch2": true}

	layout := ComputeLayout(nodes, LayoutOptions{
		ActiveNodeID: "ch2",
		Collapsed:    collapsed,
	})

	if _, ok := layout.ByID["ch2-s1"]; ok {
		t.Fatalf("expected ch2-s1 to be hidden when ch2 is collapsed")
	}
	if _, ok := layout.ByID["fork1-sub2"]; ok {
		t.Fatalf("expected nested fork under ch2 to be hidden when ch2 is collapsed")
	}
	ch2Box := layout.ByID["ch2"]
	if !ch2Box.Collapsed || !ch2Box.HasChildren {
		t.Fatalf("expected ch2 to report Collapsed=true and HasChildren=true")
	}
	// Stats should still reflect full subtree counts even when collapsed.
	if ch2Box.ForkCount != 4 {
		t.Fatalf("expected collapsed ch2 to still report ForkCount=4, got %d", ch2Box.ForkCount)
	}

	cx, cy := ch2Box.Center()
	hit, ok := HitTest(layout, cx, cy)
	if !ok || hit.Node.ID != "ch2" {
		t.Fatalf("expected HitTest to find ch2, got ok=%v id=%q", ok, hit.Node.ID)
	}
	tr := ch2Box.ToggleRect()
	if !HitTestToggle(ch2Box, tr.X+tr.W/2, tr.Y+tr.H/2) {
		t.Fatalf("expected HitTestToggle to hit ch2 toggle rect")
	}
}

func TestResolveTrunkAncestorAndSubtreeCollection(t *testing.T) {
	nodes := buildSampleTree()

	// 3-level nested fork must resolve trunk_ancestor_id precisely to ch2-s1.
	for _, id := range []string{"ch2-s1", "fork1", "fork1-sub1", "fork1-sub2"} {
		if got := ResolveTrunkAncestorID(nodes, id); got != "ch2-s1" {
			t.Fatalf("ResolveTrunkAncestorID(%q) = %q, want ch2-s1", id, got)
		}
	}

	sub := CollectSubtreeIDs(nodes, "fork1")
	if len(sub) != 3 {
		t.Fatalf("expected fork1 subtree to have 3 nodes, got %v", sub)
	}
}

func rectsOverlap(a, b Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}
