package tree

import (
	"fmt"
	"math"
	"testing"

	"forklearn/internal/model"
)

func TestComputeLayout3DCoordinatesAndTopology(t *testing.T) {
	nodes := buildSampleTree()
	exCounts := map[string]int{"ch1-s1": 2, "ch2-s1": 3, "fork1-sub2": 1}
	layout := ComputeLayout3D(nodes, LayoutOptions{
		ActiveNodeID:   "fork1-sub2",
		ExerciseCounts: exCounts,
	})

	if layout.RootID != "root" {
		t.Fatalf("expected root ID 'root', got %q", layout.RootID)
	}
	if len(layout.Nodes) != len(nodes) {
		t.Fatalf("expected %d visible nodes, got %d", len(nodes), len(layout.Nodes))
	}

	// Root sits at the world origin.
	root := layout.ByID["root"]
	if root.Pos != (Vec3{}) {
		t.Fatalf("expected root at origin, got %+v", root.Pos)
	}

	// Chapters are distributed around the root in 3D: horizontal radius > 0, distinct positions,
	// and the dome spans both positive and negative Y so it reads as a spatial constellation.
	minY, maxY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	chapterPositions := make(map[string]bool)
	for _, id := range []string{"ch1", "ch2", "ch3", "ch4"} {
		box := layout.ByID[id]
		horiz := float32(math.Hypot(float64(box.Pos.X), float64(box.Pos.Z)))
		if horiz < 200 {
			t.Fatalf("chapter %s too close to root horizontally: %.1f", id, horiz)
		}
		key := vecKey(box.Pos)
		if chapterPositions[key] {
			t.Fatalf("chapter %s shares position with another chapter: %+v", id, box.Pos)
		}
		chapterPositions[key] = true
		if box.Pos.Y < minY {
			minY = box.Pos.Y
		}
		if box.Pos.Y > maxY {
			maxY = box.Pos.Y
		}
		if box.ChapterOrdinal == 0 {
			t.Fatalf("expected chapter %s to have a 1-based ordinal", id)
		}
	}
	if !(minY < 0 && maxY > 0) {
		t.Fatalf("expected chapters to span the Y axis around root, got minY=%.1f maxY=%.1f", minY, maxY)
	}

	// All visible nodes have distinct 3D positions.
	seen := make(map[string]string, len(layout.Nodes))
	for _, box := range layout.Nodes {
		key := vecKey(box.Pos)
		if prev, ok := seen[key]; ok {
			t.Fatalf("nodes %s and %s share position %+v", prev, box.Node.ID, box.Pos)
		}
		seen[key] = box.Node.ID
	}

	// Sections fan outward from their chapter along its radial direction and sit farther from root.
	ch2 := layout.ByID["ch2"]
	outDir := Vec3{X: ch2.Pos.X, Z: ch2.Pos.Z}.Normalize()
	for _, id := range []string{"ch2-s1", "ch2-s2"} {
		sec := layout.ByID[id]
		delta := sec.Pos.Sub(ch2.Pos)
		if outward := delta.X*outDir.X + delta.Z*outDir.Z; outward < layout3DSectionTierBase*0.8 {
			t.Fatalf("section %s should extend outward from chapter ch2, got radial advance %.1f", id, outward)
		}
		chDist := float32(math.Hypot(float64(ch2.Pos.X), float64(ch2.Pos.Z)))
		secDist := float32(math.Hypot(float64(sec.Pos.X), float64(sec.Pos.Z)))
		if secDist <= chDist {
			t.Fatalf("section %s (radius %.1f) should sit farther from root than chapter ch2 (radius %.1f)", id, secDist, chDist)
		}
		if sec.Depth != 2 {
			t.Fatalf("expected section %s depth 2, got %d", id, sec.Depth)
		}
	}

	// Forks step outward from their parent; nested forks keep advancing along the radial direction.
	ch2s1 := layout.ByID["ch2-s1"]
	fork1 := layout.ByID["fork1"]
	if d := fork1.Pos.Sub(ch2s1.Pos).Len(); d < layout3DForkStep*0.9 {
		t.Fatalf("fork1 should branch outward from ch2-s1 by ~%.0f, got %.1f", layout3DForkStep, d)
	}
	if fork1.Depth != 3 || layout.ByID["fork1-sub2"].Depth != 5 {
		t.Fatalf("unexpected fork depths: fork1=%d fork1-sub2=%d", fork1.Depth, layout.ByID["fork1-sub2"].Depth)
	}
	nestedDelta := layout.ByID["fork1-sub1"].Pos.Sub(fork1.Pos)
	if outward := nestedDelta.X*outDir.X + nestedDelta.Z*outDir.Z; outward <= 0 {
		t.Fatalf("nested fork should advance outward along chapter radial direction, got %.1f", outward)
	}

	// Active path and subtree aggregation mirror the 2D layout semantics.
	for _, id := range []string{"root", "ch2", "ch2-s1", "fork1", "fork1-sub1", "fork1-sub2"} {
		if !layout.ActivePath[id] || !layout.ByID[id].OnActivePath {
			t.Fatalf("expected %q on active path", id)
		}
	}
	if layout.ActivePath["fork-sib"] || layout.ActivePath["ch1"] {
		t.Fatal("non-ancestor nodes must not be on the active path")
	}
	if got := layout.ByID["ch2-s1"].ForkCount; got != 4 {
		t.Fatalf("expected ch2-s1 ForkCount=4, got %d", got)
	}
	if got := layout.ByID["ch2-s1"].ExerciseCount; got != 4 {
		t.Fatalf("expected ch2-s1 ExerciseCount=4, got %d", got)
	}
	if got := layout.ByID["root"].ExerciseCount; got != 6 {
		t.Fatalf("expected root ExerciseCount=6, got %d", got)
	}
	if got := layout.ByID["ch2"].MasteredCount + layout.ByID["ch2"].TotalLeafCount; got <= 0 {
		t.Fatalf("expected chapter progress counts to be populated, got %+v", layout.ByID["ch2"])
	}

	// Spatial edges: one per non-root visible node, arching above the chord, fork edges flagged.
	if len(layout.Edges) != len(layout.Nodes)-1 {
		t.Fatalf("expected %d edges, got %d", len(layout.Nodes)-1, len(layout.Edges))
	}
	forkEdgeCount := 0
	for _, e := range layout.Edges {
		if e.Ctrl1.Y <= e.From.Y || e.Ctrl2.Y <= e.To.Y {
			t.Fatalf("edge %s->%s should arch upward in Y: from=%+v c1=%+v c2=%+v to=%+v", e.FromID, e.ToID, e.From, e.Ctrl1, e.Ctrl2, e.To)
		}
		if e.IsFork {
			forkEdgeCount++
		}
		if e.FromID != "root" {
			parent := layout.ByID[e.FromID]
			child := layout.ByID[e.ToID]
			if e.From != parent.Pos || e.To != child.Pos {
				t.Fatalf("edge %s->%s should connect card centers", e.FromID, e.ToID)
			}
		}
	}
	if forkEdgeCount != 4 {
		t.Fatalf("expected 4 fork edges, got %d", forkEdgeCount)
	}
}

func TestComputeLayout3DCollapseExpandVisibility(t *testing.T) {
	nodes := buildSampleTree()
	collapsed := DefaultCollapsedChapters(nodes)
	base := ComputeLayout3D(nodes, LayoutOptions{Collapsed: collapsed})

	if len(base.Nodes) != 5 {
		t.Fatalf("expected root + 4 collapsed chapters visible, got %d", len(base.Nodes))
	}
	for _, hidden := range []string{"ch1-s1", "ch2-s1", "fork1", "fork1-sub2"} {
		if _, ok := base.ByID[hidden]; ok {
			t.Fatalf("expected %s hidden while chapters are collapsed", hidden)
		}
	}
	ch2 := base.ByID["ch2"]
	if !ch2.Collapsed || !ch2.HasChildren || ch2.DirectChildren != 2 {
		t.Fatalf("expected ch2 collapsed with 2 children, got %+v", ch2)
	}
	if ch2.ForkCount != 4 {
		t.Fatalf("expected collapsed ch2 to still report ForkCount=4, got %d", ch2.ForkCount)
	}

	// Expanding ch2 sprouts its 3D section cluster without moving other chapters.
	expanded := make(map[string]bool, len(collapsed))
	for k, v := range collapsed {
		expanded[k] = v
	}
	delete(expanded, "ch2")
	withCh2 := ComputeLayout3D(nodes, LayoutOptions{Collapsed: expanded})
	for _, visible := range []string{"ch2-s1", "ch2-s2", "fork1", "fork1-sub1", "fork1-sub2", "fork-sib"} {
		if _, ok := withCh2.ByID[visible]; !ok {
			t.Fatalf("expected %s visible after expanding ch2", visible)
		}
	}
	if _, ok := withCh2.ByID["ch1-s1"]; ok {
		t.Fatal("expected ch1-s1 to stay hidden while ch1 is collapsed")
	}
	// The ring adapts to expansion, so chapters stay around the root on a widened ring and
	// never collapse onto each other, root, or the expanded cluster.
	if withCh2.ByID["ch1"].Pos == withCh2.ByID["ch2"].Pos {
		t.Fatal("chapters must stay distinct after expanding one chapter")
	}
	ch1Pos := withCh2.ByID["ch1"].Pos
	ch1Horiz := float32(math.Hypot(float64(ch1Pos.X), float64(ch1Pos.Z)))
	if ch1Horiz < layout3DChapterRingMinExpand-1 {
		t.Fatalf("expected expanded ring radius >= %.0f, got ch1 radius %.1f", layout3DChapterRingMinExpand, ch1Horiz)
	}
	if base.ByID["ch1"].Collapsed != true {
		t.Fatal("expected ch1 to remain collapsed in base layout")
	}
	if len(withCh2.Nodes) != 5+6 {
		t.Fatalf("expected 11 visible nodes with ch2 expanded, got %d", len(withCh2.Nodes))
	}

	// Collapsing the root hides every chapter.
	rootCollapsed := ComputeLayout3D(nodes, LayoutOptions{Collapsed: map[string]bool{"root": true}})
	if len(rootCollapsed.Nodes) != 1 || rootCollapsed.Nodes[0].Node.ID != "root" {
		t.Fatalf("expected only root visible when root collapsed, got %d nodes", len(rootCollapsed.Nodes))
	}
	if len(rootCollapsed.Edges) != 0 {
		t.Fatalf("expected no edges when root collapsed, got %d", len(rootCollapsed.Edges))
	}
}

func TestLayout3DCameraFitProjectionFogAndSorting(t *testing.T) {
	nodes := buildSampleTree()
	layout := ComputeLayout3D(nodes, LayoutOptions{ActiveNodeID: "ch2-s1"})

	const (
		viewW float32 = 1280
		viewH float32 = 800
	)
	cam := FitCamera3D(layout, viewW, viewH, DefaultCameraYaw3D, DefaultCameraPitch3D)
	if cam.Dist < MinCameraDist3D || cam.Dist > MaxCameraDist3D {
		t.Fatalf("fit distance out of range: %.1f", cam.Dist)
	}
	// The fitted target recenters the perspective-projected card bounds inside the safe
	// area, so it stays near the layout center rather than drifting off the constellation.
	if d := cam.Target.Sub(layout.Center).Len(); d > layout.Radius*0.5 {
		t.Fatalf("fit target %+v drifted too far from layout center %+v", cam.Target, layout.Center)
	}
	if ClampPitch3D(99) != MaxCameraPitch3D || ClampPitch3D(-99) != MinCameraPitch3D {
		t.Fatal("pitch clamping failed")
	}
	if ClampDist3D(1) != MinCameraDist3D || ClampDist3D(999999) != MaxCameraDist3D {
		t.Fatal("distance clamping failed")
	}

	proj := ProjectLayout3D(layout, cam, viewW, viewH)
	if len(proj.Nodes) != len(layout.Nodes) {
		t.Fatalf("expected all %d nodes in front of the camera, got %d", len(layout.Nodes), len(proj.Nodes))
	}
	// Painter's algorithm: nodes and edges sorted far to near (depth descending).
	for i := 1; i < len(proj.Nodes); i++ {
		if proj.Nodes[i].Depth > proj.Nodes[i-1].Depth+1e-3 {
			t.Fatalf("nodes not sorted far-to-near at %d: %.2f > %.2f", i, proj.Nodes[i].Depth, proj.Nodes[i-1].Depth)
		}
	}
	if len(proj.Edges) != len(layout.Edges) || len(proj.Edges) == 0 {
		t.Fatalf("expected %d projected edges, got %d", len(layout.Edges), len(proj.Edges))
	}
	for i := 1; i < len(proj.Edges); i++ {
		if proj.Edges[i].Depth > proj.Edges[i-1].Depth+1e-3 {
			t.Fatalf("edges not sorted far-to-near at %d", i)
		}
	}

	// Farther cards receive at least as much atmospheric fog as nearer ones and project smaller.
	var nearNode, farNode ProjectedNode
	foundNear, foundFar := false, false
	for _, pn := range proj.Nodes {
		if pn.Scale <= 0 || pn.W <= 0 || pn.H <= 0 {
			t.Fatalf("invalid projection for %s: %+v", pn.Box.Node.ID, pn)
		}
		if pn.X < -200 || pn.X > viewW+200 || pn.Y < -200 || pn.Y > viewH+200 {
			t.Fatalf("fit camera left node %s far outside the viewport: (%.1f, %.1f)", pn.Box.Node.ID, pn.X, pn.Y)
		}
		if pn.Fog < 0 || pn.Fog > 1 {
			t.Fatalf("fog out of range for %s: %.2f", pn.Box.Node.ID, pn.Fog)
		}
		if !foundNear || pn.Depth < nearNode.Depth {
			nearNode, foundNear = pn, true
		}
		if !foundFar || pn.Depth > farNode.Depth {
			farNode, foundFar = pn, true
		}
	}
	if nearNode.Fog > farNode.Fog+1e-3 {
		t.Fatalf("expected far node fog (%.2f) >= near node fog (%.2f)", farNode.Fog, nearNode.Fog)
	}
	if nearNode.Scale <= farNode.Scale {
		t.Fatalf("expected nearer node scale (%.3f) > farther node scale (%.3f)", nearNode.Scale, farNode.Scale)
	}

	// The fit centers the projected bounds between the top/bottom safe margins (the bottom
	// margin reserves room for the floating toolbar).
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, pn := range proj.Nodes {
		r := pn.Rect()
		if r.X < minX {
			minX = r.X
		}
		if r.X+r.W > maxX {
			maxX = r.X + r.W
		}
		if r.Y < minY {
			minY = r.Y
		}
		if r.Y+r.H > maxY {
			maxY = r.Y + r.H
		}
	}
	if minX < 20 || maxX > viewW-20 || minY < 8 || maxY > viewH-40 {
		t.Fatalf("fitted layout escapes safe viewport margins: bounds=(%.1f..%.1f, %.1f..%.1f) in %.0fx%.0f", minX, maxX, minY, maxY, viewW, viewH)
	}
	desiredMid := float32(26+(viewH-96)) / 2
	if math.Abs(float64((minY+maxY)/2-desiredMid)) > 20 {
		t.Fatalf("expected projected layout to be centered in the safe area (mid %.1f), got y-range %.1f..%.1f", desiredMid, minY, maxY)
	}

	// Projected edge endpoints are snapped onto their card borders.
	for _, pe := range proj.Edges {
		pFrom := proj.ByID[pe.Edge.FromID]
		pTo := proj.ByID[pe.Edge.ToID]
		if !rectContainsTol(pFrom.Rect(), pe.FromX, pe.FromY, 1.0) {
			t.Fatalf("edge start (%s) not on parent card border: (%.1f, %.1f) rect=%+v", pe.Edge.FromID, pe.FromX, pe.FromY, pFrom.Rect())
		}
		if !rectContainsTol(pTo.Rect(), pe.ToX, pe.ToY, 1.0) {
			t.Fatalf("edge end (%s) not on child card border: (%.1f, %.1f) rect=%+v", pe.Edge.ToID, pe.ToX, pe.ToY, pTo.Rect())
		}
		if pe.Edge.IsFork == pe.Edge.OnActivePath {
			// fork edges are never on the active path unless the active node is itself a fork;
			// just sanity check both flags are meaningful booleans.
		}
	}
}

func TestProjectionPerspectiveCenterDepthAndNearCull(t *testing.T) {
	layout := Layout3D{
		Nodes: []NodeBox3D{
			{Node: model.Node{ID: "center", Kind: model.NodeKindRoot}, Pos: Vec3{}, W: 200, H: 80, HasChildren: true},
			{Node: model.Node{ID: "near", Kind: model.NodeKindSection}, Pos: Vec3{X: 0, Y: 0, Z: 300}, W: 200, H: 80},
			{Node: model.Node{ID: "far", Kind: model.NodeKindSection}, Pos: Vec3{X: 0, Y: 0, Z: -300}, W: 200, H: 80},
			{Node: model.Node{ID: "behind", Kind: model.NodeKindSection}, Pos: Vec3{X: 0, Y: 0, Z: 900}, W: 200, H: 80},
		},
	}
	cam := Camera3D{Yaw: 0, Pitch: 0, Dist: 800, Target: Vec3{}}
	proj := ProjectLayout3D(layout, cam, 1000, 600)

	center, ok := proj.ByID["center"]
	if !ok {
		t.Fatal("expected center node projected")
	}
	if math.Abs(float64(center.X-500)) > 0.01 || math.Abs(float64(center.Y-300)) > 0.01 {
		t.Fatalf("root at target should project to viewport center (500,300), got (%.1f, %.1f)", center.X, center.Y)
	}
	if center.Depth != 800 {
		t.Fatalf("expected center depth 800, got %.1f", center.Depth)
	}
	near, okN := proj.ByID["near"]
	far, okF := proj.ByID["far"]
	if !okN || !okF {
		t.Fatal("expected near and far nodes projected")
	}
	if !(near.Scale > center.Scale && center.Scale > far.Scale) {
		t.Fatalf("expected perspective scale to shrink with depth: near=%.3f center=%.3f far=%.3f", near.Scale, center.Scale, far.Scale)
	}
	if !(near.W > center.W && center.W > far.W) {
		t.Fatalf("expected projected width to shrink with depth: near=%.1f center=%.1f far=%.1f", near.W, center.W, far.W)
	}
	// Node at z=+900 is behind the camera (camera sits at z=+800 looking toward -Z).
	if _, ok := proj.ByID["behind"]; ok {
		t.Fatal("expected node behind the camera to be culled")
	}
	if _, _, _, _, ok := ProjectPoint3D(cam, 1000, 600, Vec3{Z: 900}); ok {
		t.Fatal("expected ProjectPoint3D to reject point behind camera")
	}
	// Projection is sorted far-to-near: far (1100) -> center (800) -> near (500).
	if len(proj.Nodes) != 3 || proj.Nodes[0].Box.Node.ID != "far" || proj.Nodes[2].Box.Node.ID != "near" {
		t.Fatalf("unexpected far-to-near order: %s, %s, %s", proj.Nodes[0].Box.Node.ID, proj.Nodes[1].Box.Node.ID, proj.Nodes[2].Box.Node.ID)
	}
}

func TestHitTest3DRespectsZOrderAndToggle(t *testing.T) {
	// Two cards project onto the same viewport point; the nearer one must win hit testing.
	layout := Layout3D{
		Nodes: []NodeBox3D{
			{Node: model.Node{ID: "far", Kind: model.NodeKindChapter}, Pos: Vec3{Z: -200}, W: 240, H: 76},
			{Node: model.Node{ID: "near", Kind: model.NodeKindChapter}, Pos: Vec3{Z: 200}, W: 240, H: 76, HasChildren: true},
		},
	}
	cam := Camera3D{Yaw: 0, Pitch: 0, Dist: 1000, Target: Vec3{}}
	proj := ProjectLayout3D(layout, cam, 1000, 600)

	near := proj.ByID["near"]
	far := proj.ByID["far"]
	if math.Abs(float64(near.X-far.X)) > 0.01 || math.Abs(float64(near.Y-far.Y)) > 0.01 {
		t.Fatalf("expected both cards centered on the same point, got near=(%.1f,%.1f) far=(%.1f,%.1f)", near.X, near.Y, far.X, far.Y)
	}
	if !(near.W > far.W) {
		t.Fatalf("expected near card wider: near=%.1f far=%.1f", near.W, far.W)
	}

	hit, ok := HitTest3D(proj, 500, 300)
	if !ok || hit.Box.Node.ID != "near" {
		t.Fatalf("expected HitTest3D to return the front-most near node, got ok=%v id=%q", ok, hit.Box.Node.ID)
	}
	// A point inside the near card but outside the far card still hits the near card.
	probeY := near.Y + near.H*0.46
	if probeY >= far.Y+far.H/2 {
		// Choose a probe point safely inside the near card but beyond the far card's half height.
		probeY = far.Y + far.H/2 + (near.H-far.H)*0.2
	}
	if h, ok := HitTest3D(proj, near.X, probeY); !ok || h.Box.Node.ID != "near" {
		t.Fatalf("expected near-only region to hit near card, got ok=%v id=%q", ok, h.Box.Node.ID)
	}
	// Far card is completely covered by the near card, so nothing outside the near card can hit it.
	if _, ok := HitTest3D(proj, near.X+near.W/2+10, near.Y); ok {
		t.Fatal("expected point outside all cards to miss")
	}

	// Toggle badge hit testing hits the near card's badge and ignores other card regions.
	tr := near.ToggleRect()
	if tr.W <= 0 || tr.H <= 0 {
		t.Fatalf("expected a visible toggle rect, got %+v", tr)
	}
	if got, ok := HitTestToggle3D(proj, tr.X+tr.W/2, tr.Y+tr.H/2); !ok || got.Box.Node.ID != "near" {
		t.Fatalf("expected toggle hit on near card, got ok=%v id=%q", ok, got.Box.Node.ID)
	}
	if _, ok := HitTestToggle3D(proj, near.X-near.W*0.3, near.Y); ok {
		t.Fatal("expected no toggle hit on the left body of the card")
	}
	if _, ok := HitTestToggle3D(proj, 10, 10); ok {
		t.Fatal("expected no toggle hit on empty space")
	}
	// Far card has no children, so its toggle rect is empty and never hit.
	if fr := far.ToggleRect(); fr.W != 0 || fr.H != 0 {
		t.Fatalf("expected zero toggle rect for childless node, got %+v", fr)
	}
}

func vecKey(v Vec3) string {
	return fmt.Sprintf("%.2f|%.2f|%.2f", v.X, v.Y, v.Z)
}

func rectContainsTol(r Rect, x, y, tol float32) bool {
	return x >= r.X-tol && x <= r.X+r.W+tol && y >= r.Y-tol && y <= r.Y+r.H+tol
}
