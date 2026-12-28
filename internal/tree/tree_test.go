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

func TestComputeLayoutVerticalSpineAlternatingBranchesNoOverlap(t *testing.T) {
	nodes := buildSampleTree()
	exCounts := map[string]int{
		"ch1-s1":     2,
		"ch2-s1":     3,
		"fork1-sub2": 1,
	}

	layout := ComputeLayout(nodes, LayoutOptions{
		ActiveNodeID:   "fork1-sub2",
		ExerciseCounts: exCounts,
		Orientation:    OrientationVertical,
	})

	if layout.RootID != "root" {
		t.Fatalf("expected root ID 'root', got %q", layout.RootID)
	}
	if len(layout.Nodes) != len(nodes) {
		t.Fatalf("expected %d visible nodes, got %d", len(nodes), len(layout.Nodes))
	}

	// Root card sits centered at the top (center X = 0, top Y = 0).
	rootBox := layout.ByID["root"]
	if cx, _ := rootBox.Center(); cx < -0.01 || cx > 0.01 {
		t.Fatalf("expected root centered at X=0, got centerX=%.2f", cx)
	}
	if rootBox.Y != 0 {
		t.Fatalf("expected root top Y=0, got %.2f", rootBox.Y)
	}

	// Odd chapters (1, 3) and their descendants branch to the RIGHT of the spine.
	for _, id := range []string{"ch1", "ch1-s1", "ch1-s2", "ch3", "ch3-s1"} {
		box, ok := layout.ByID[id]
		if !ok {
			t.Fatalf("missing right-wing node %q", id)
		}
		if box.Wing != 1 || box.X <= 0 {
			t.Fatalf("expected right-wing node %q with Wing=1 and X>0, got wing=%d rect=%+v", id, box.Wing, box.Rect())
		}
	}

	// Even chapters (2, 4) and their nested forks branch to the LEFT of the spine.
	for _, id := range []string{"ch2", "ch2-s1", "ch2-s2", "ch4", "ch4-s1", "fork1", "fork1-sub1", "fork1-sub2", "fork-sib"} {
		box, ok := layout.ByID[id]
		if !ok {
			t.Fatalf("missing left-wing node %q", id)
		}
		if box.Wing != -1 || box.X >= 0 {
			t.Fatalf("expected left-wing node %q with Wing=-1 and X<0, got wing=%d rect=%+v", id, box.Wing, box.Rect())
		}
	}

	// Chapters progress monotonically downward along the vertical spine.
	if !(layout.ByID["ch1"].Y < layout.ByID["ch2"].Y &&
		layout.ByID["ch2"].Y < layout.ByID["ch3"].Y &&
		layout.ByID["ch3"].Y < layout.ByID["ch4"].Y) {
		t.Fatalf("chapters should progress monotonically downward: ch1=%.1f ch2=%.1f ch3=%.1f ch4=%.1f",
			layout.ByID["ch1"].Y, layout.ByID["ch2"].Y, layout.ByID["ch3"].Y, layout.ByID["ch4"].Y)
	}

	// Children (sections and nested forks) sit strictly below their parent and
	// grow outward on the same wing side.
	byParent := make(map[string][]NodeBox)
	for _, box := range layout.Nodes {
		if box.Node.ID == "root" || box.Node.ParentID == "" {
			continue
		}
		byParent[box.Node.ParentID] = append(byParent[box.Node.ParentID], box)
	}
	for pid, kids := range byParent {
		parent := layout.ByID[pid]
		for _, child := range kids {
			if child.Y < parent.Y+parent.H {
				t.Fatalf("child %s (Y=%.1f) must sit below parent %s bottom %.1f",
					child.Node.ID, child.Y, parent.Node.ID, parent.Y+parent.H)
			}
			if parent.Wing == 0 {
				continue
			}
			if child.Wing != parent.Wing {
				t.Fatalf("child %s wing=%d differs from parent %s wing=%d", child.Node.ID, child.Wing, parent.Node.ID, parent.Wing)
			}
			if parent.Wing > 0 && child.X <= parent.X {
				t.Fatalf("right-wing child %s X=%.1f should grow outward beyond parent %s X=%.1f", child.Node.ID, child.X, parent.Node.ID, parent.X)
			}
			if parent.Wing < 0 && child.X+child.W >= parent.X+parent.W {
				t.Fatalf("left-wing child %s right=%.1f should grow outward past parent %s right=%.1f",
					child.Node.ID, child.X+child.W, parent.Node.ID, parent.X+parent.W)
			}
		}
	}

	// Verify the continuous vertical trunk spine and active highlight.
	trunk := layout.Trunk
	if trunk.Horizontal || trunk.StartX != 0 || trunk.EndX != 0 || trunk.StartY != rootBox.Y+rootBox.H {
		t.Fatalf("unexpected vertical trunk start: %+v", trunk)
	}
	if !(trunk.EndY > trunk.StartY) {
		t.Fatalf("trunk should extend downward from root, got %+v", trunk)
	}
	var activeChapterEdge Edge
	foundActiveEdge := false
	for _, e := range layout.Edges {
		if e.FromID == "root" {
			if e.FromX != 0 {
				t.Fatalf("chapter edge %s->%s must leave the spine at X=0, got %.1f", e.FromID, e.ToID, e.FromX)
			}
			if e.ToID == "ch2" {
				activeChapterEdge = e
				foundActiveEdge = true
			}
		}
	}
	if !foundActiveEdge {
		t.Fatal("missing root->ch2 spine edge")
	}
	if trunk.ActiveEndY <= trunk.StartY || trunk.ActiveEndY != activeChapterEdge.FromY {
		t.Fatalf("expected trunk active highlight to reach active chapter ch2 branch point %.1f, got %.1f (top %.1f)",
			activeChapterEdge.FromY, trunk.ActiveEndY, trunk.StartY)
	}
	if !(trunk.EndY > activeChapterEdge.FromY) {
		t.Fatalf("trunk bottom %.1f should extend past last chapter branch point", trunk.EndY)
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

func TestComputeLayoutDefaultCollapsedChaptersNoOverlap(t *testing.T) {
	nodes := buildSampleTree()
	collapsed := DefaultCollapsedChapters(nodes)
	layout := ComputeLayout(nodes, LayoutOptions{
		ActiveNodeID: "root",
		Collapsed:    collapsed,
		Orientation:  OrientationVertical,
	})
	// Root + 4 collapsed chapters are visible; all children hidden.
	if len(layout.Nodes) != 5 {
		t.Fatalf("expected 5 visible nodes with default collapsed chapters, got %d", len(layout.Nodes))
	}
	for _, id := range []string{"ch1", "ch2", "ch3", "ch4"} {
		box := layout.ByID[id]
		if !box.Collapsed || !box.HasChildren {
			t.Fatalf("expected %s collapsed with children, got %+v", id, box)
		}
	}
	// Chapters still alternate right/left and stack downward with no overlap.
	if !(layout.ByID["ch1"].Wing == 1 && layout.ByID["ch2"].Wing == -1 &&
		layout.ByID["ch3"].Wing == 1 && layout.ByID["ch4"].Wing == -1) {
		t.Fatalf("unexpected alternating chapter wings")
	}
	if !(layout.ByID["ch1"].Y < layout.ByID["ch2"].Y &&
		layout.ByID["ch2"].Y < layout.ByID["ch3"].Y &&
		layout.ByID["ch3"].Y < layout.ByID["ch4"].Y) {
		t.Fatalf("collapsed chapters should progress downward monotonically")
	}
	for i := 0; i < len(layout.Nodes); i++ {
		for j := i + 1; j < len(layout.Nodes); j++ {
			if rectsOverlap(layout.Nodes[i].Rect(), layout.Nodes[j].Rect()) {
				t.Fatalf("collapsed cards overlap: %s vs %s", layout.Nodes[i].Node.ID, layout.Nodes[j].Node.ID)
			}
		}
	}
	// No active chapter branch is on the root path: trunk highlight stays at its top.
	if layout.Trunk.ActiveEndY != layout.Trunk.StartY {
		t.Fatalf("expected no trunk accent for root active node, got activeTo=%.1f top=%.1f", layout.Trunk.ActiveEndY, layout.Trunk.StartY)
	}
}

func TestCollapseExpandAndHitTest(t *testing.T) {
	nodes := buildSampleTree()
	collapsed := map[string]bool{"ch2": true}

	layout := ComputeLayout(nodes, LayoutOptions{
		ActiveNodeID: "ch2",
		Collapsed:    collapsed,
		Orientation:  OrientationVertical,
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

func TestComputeLayoutDefaultsToHorizontal(t *testing.T) {
	nodes := buildSampleTree()
	layout := ComputeLayout(nodes, LayoutOptions{ActiveNodeID: "root"})
	if layout.Orientation != OrientationHorizontal {
		t.Fatalf("expected empty orientation to default to horizontal, got %q", layout.Orientation)
	}
	if !layout.Trunk.Horizontal {
		t.Fatalf("expected default layout to use a horizontal trunk, got %+v", layout.Trunk)
	}
	rootBox := layout.ByID["root"]
	if rootBox.X != 0 {
		t.Fatalf("expected root left edge at X=0, got %.2f", rootBox.X)
	}
	if _, cy := rootBox.Center(); cy < -0.01 || cy > 0.01 {
		t.Fatalf("expected root centered vertically on the horizontal spine (Y=0), got centerY=%.2f", cy)
	}
	// Chapters alternate upward (-1) and downward (+1).
	if !(layout.ByID["ch1"].Wing == -1 && layout.ByID["ch2"].Wing == 1 &&
		layout.ByID["ch3"].Wing == -1 && layout.ByID["ch4"].Wing == 1) {
		t.Fatalf("unexpected horizontal chapter wings: ch1=%d ch2=%d ch3=%d ch4=%d",
			layout.ByID["ch1"].Wing, layout.ByID["ch2"].Wing, layout.ByID["ch3"].Wing, layout.ByID["ch4"].Wing)
	}
}

func TestComputeLayoutHorizontalSpineAlternatingWingsNoOverlap(t *testing.T) {
	nodes := buildSampleTree()
	exCounts := map[string]int{
		"ch1-s1":     2,
		"ch2-s1":     3,
		"fork1-sub2": 1,
	}
	layout := ComputeLayout(nodes, LayoutOptions{
		ActiveNodeID:   "fork1-sub2",
		ExerciseCounts: exCounts,
		Orientation:    OrientationHorizontal,
	})

	if layout.Orientation != OrientationHorizontal {
		t.Fatalf("expected horizontal orientation, got %q", layout.Orientation)
	}
	if len(layout.Nodes) != len(nodes) {
		t.Fatalf("expected %d visible nodes, got %d", len(nodes), len(layout.Nodes))
	}

	// Root card sits at the left-center (X = 0, center Y = 0).
	rootBox := layout.ByID["root"]
	if rootBox.X != 0 {
		t.Fatalf("expected root at X=0, got %.2f", rootBox.X)
	}
	if _, cy := rootBox.Center(); cy < -0.01 || cy > 0.01 {
		t.Fatalf("expected root centered on Y=0, got centerY=%.2f", cy)
	}

	// Odd chapters (1, 3) and their descendants branch UP (Wing=-1, Y<0).
	for _, id := range []string{"ch1", "ch1-s1", "ch1-s2", "ch3", "ch3-s1"} {
		box, ok := layout.ByID[id]
		if !ok {
			t.Fatalf("missing upper-wing node %q", id)
		}
		if box.Wing != -1 || box.Y >= 0 || box.Y+box.H > 0 {
			t.Fatalf("expected upper-wing node %q with Wing=-1 and entirely above the spine, got wing=%d rect=%+v", id, box.Wing, box.Rect())
		}
	}

	// Even chapters (2, 4) and their nested forks branch DOWN (Wing=+1, Y>0).
	for _, id := range []string{"ch2", "ch2-s1", "ch2-s2", "ch4", "ch4-s1", "fork1", "fork1-sub1", "fork1-sub2", "fork-sib"} {
		box, ok := layout.ByID[id]
		if !ok {
			t.Fatalf("missing lower-wing node %q", id)
		}
		if box.Wing != 1 || box.Y <= 0 {
			t.Fatalf("expected lower-wing node %q with Wing=+1 and Y>0, got wing=%d rect=%+v", id, box.Wing, box.Rect())
		}
	}

	// Chapters progress monotonically rightward along the horizontal spine.
	if !(layout.ByID["ch1"].X < layout.ByID["ch2"].X &&
		layout.ByID["ch2"].X < layout.ByID["ch3"].X &&
		layout.ByID["ch3"].X < layout.ByID["ch4"].X) {
		t.Fatalf("chapters should progress monotonically rightward: ch1=%.1f ch2=%.1f ch3=%.1f ch4=%.1f",
			layout.ByID["ch1"].X, layout.ByID["ch2"].X, layout.ByID["ch3"].X, layout.ByID["ch4"].X)
	}

	// Children sit to the right of their parent, stay on the same wing, and grow
	// outward (further from the horizontal spine) with each depth level.
	wingDistance := func(b NodeBox) float32 {
		if b.Wing < 0 {
			return -(b.Y + b.H)
		}
		return b.Y
	}
	byParent := make(map[string][]NodeBox)
	for _, box := range layout.Nodes {
		if box.Node.ID == "root" || box.Node.ParentID == "" {
			continue
		}
		byParent[box.Node.ParentID] = append(byParent[box.Node.ParentID], box)
	}
	for pid, kids := range byParent {
		parent := layout.ByID[pid]
		for _, child := range kids {
			if child.X < parent.X+parent.W {
				t.Fatalf("child %s (X=%.1f) must sit right of parent %s right edge %.1f",
					child.Node.ID, child.X, parent.Node.ID, parent.X+parent.W)
			}
			if parent.Wing == 0 {
				continue
			}
			if child.Wing != parent.Wing {
				t.Fatalf("child %s wing=%d differs from parent %s wing=%d", child.Node.ID, child.Wing, parent.Node.ID, parent.Wing)
			}
			if wingDistance(child) <= wingDistance(parent) {
				t.Fatalf("child %s distance %.1f should grow outward beyond parent %s distance %.1f",
					child.Node.ID, wingDistance(child), parent.Node.ID, wingDistance(parent))
			}
		}
	}

	// Verify the continuous horizontal trunk spine, active highlight, and edges.
	trunk := layout.Trunk
	if !trunk.Horizontal || trunk.StartY != 0 || trunk.EndY != 0 {
		t.Fatalf("unexpected horizontal trunk geometry: %+v", trunk)
	}
	if trunk.StartX != rootBox.X+rootBox.W {
		t.Fatalf("expected horizontal trunk to start at root right edge %.1f, got %.1f", rootBox.X+rootBox.W, trunk.StartX)
	}
	if !(trunk.EndX > trunk.StartX) {
		t.Fatalf("trunk should extend rightward from root, got %+v", trunk)
	}
	var activeChapterEdge Edge
	foundActiveEdge := false
	for _, e := range layout.Edges {
		if e.FromID == "root" {
			if e.FromY != 0 {
				t.Fatalf("chapter edge %s->%s must leave the spine at Y=0, got %.1f", e.FromID, e.ToID, e.FromY)
			}
			chBox := layout.ByID[e.ToID]
			wantToY := chBox.Y
			if chBox.Wing < 0 {
				wantToY = chBox.Y + chBox.H
			}
			if e.ToY != wantToY {
				t.Fatalf("chapter edge %s->%s should meet the card's inner edge Y=%.1f, got %.1f", e.FromID, e.ToID, wantToY, e.ToY)
			}
			if e.ToID == "ch2" {
				activeChapterEdge = e
				foundActiveEdge = true
			}
		}
	}
	if !foundActiveEdge {
		t.Fatal("missing root->ch2 spine edge")
	}
	if trunk.ActiveEndX <= trunk.StartX || trunk.ActiveEndX != activeChapterEdge.FromX {
		t.Fatalf("expected trunk active highlight to reach active chapter ch2 branch point %.1f, got %.1f (start %.1f)",
			activeChapterEdge.FromX, trunk.ActiveEndX, trunk.StartX)
	}
	if !(trunk.EndX > activeChapterEdge.FromX) {
		t.Fatalf("trunk end %.1f should extend past last chapter branch point", trunk.EndX)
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
	if got := layout.ByID["root"].ExerciseCount; got != 6 {
		t.Fatalf("expected root subtree ExerciseCount=6, got %d", got)
	}

	// Hit-testing works in the horizontal layout too.
	ch2Box := layout.ByID["ch2"]
	cx, cy := ch2Box.Center()
	hit, ok := HitTest(layout, cx, cy)
	if !ok || hit.Node.ID != "ch2" {
		t.Fatalf("expected HitTest to find ch2, got ok=%v id=%q", ok, hit.Node.ID)
	}
}

func TestComputeLayoutHorizontalDefaultCollapsedNoOverlap(t *testing.T) {
	nodes := buildSampleTree()
	collapsed := DefaultCollapsedChapters(nodes)
	layout := ComputeLayout(nodes, LayoutOptions{
		ActiveNodeID: "root",
		Collapsed:    collapsed,
		Orientation:  OrientationHorizontal,
	})
	if len(layout.Nodes) != 5 {
		t.Fatalf("expected 5 visible nodes with default collapsed chapters, got %d", len(layout.Nodes))
	}
	if !(layout.ByID["ch1"].Wing == -1 && layout.ByID["ch2"].Wing == 1 &&
		layout.ByID["ch3"].Wing == -1 && layout.ByID["ch4"].Wing == 1) {
		t.Fatalf("unexpected alternating horizontal chapter wings")
	}
	if !(layout.ByID["ch1"].Y+layout.ByID["ch1"].H < 0 && layout.ByID["ch2"].Y > 0 &&
		layout.ByID["ch3"].Y+layout.ByID["ch3"].H < 0 && layout.ByID["ch4"].Y > 0) {
		t.Fatalf("collapsed chapters should alternate above/below the spine")
	}
	if !(layout.ByID["ch1"].X < layout.ByID["ch2"].X &&
		layout.ByID["ch2"].X < layout.ByID["ch3"].X &&
		layout.ByID["ch3"].X < layout.ByID["ch4"].X) {
		t.Fatalf("collapsed chapters should progress rightward monotonically")
	}
	for i := 0; i < len(layout.Nodes); i++ {
		for j := i + 1; j < len(layout.Nodes); j++ {
			if rectsOverlap(layout.Nodes[i].Rect(), layout.Nodes[j].Rect()) {
				t.Fatalf("collapsed horizontal cards overlap: %s vs %s", layout.Nodes[i].Node.ID, layout.Nodes[j].Node.ID)
			}
		}
	}
	if layout.Trunk.ActiveEndX != layout.Trunk.StartX {
		t.Fatalf("expected no trunk accent for root active node, got activeTo=%.1f start=%.1f", layout.Trunk.ActiveEndX, layout.Trunk.StartX)
	}
}

func rectsOverlap(a, b Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}
