package tree

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"testing"

	"forklearn/internal/model"
)

type compilerFixture struct {
	CourseID string       `json:"courseId"`
	Title    string       `json:"title"`
	Nodes    []model.Node `json:"nodes"`
}

func loadCompiler48Nodes(t *testing.T) []model.Node {
	t.Helper()
	raw, err := os.ReadFile("testdata/compiler48.json")
	if err != nil {
		t.Fatalf("read compiler48 fixture: %v", err)
	}
	var fx compilerFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("decode compiler48 fixture: %v", err)
	}
	if len(fx.Nodes) != 48 {
		t.Fatalf("expected 48 fixture nodes, got %d", len(fx.Nodes))
	}
	return fx.Nodes
}

// withSampleForks returns a copy of nodes with extra fork children attached to the first
// section of the second chapter, mirroring the sample topology used in UI scenarios.
func withSampleForks(nodes []model.Node) []model.Node {
	out := append([]model.Node(nil), nodes...)
	var host string
	seen := 0
	for _, n := range out {
		if n.Kind == model.NodeKindChapter {
			seen++
			if seen == 2 {
				for _, c := range out {
					if c.ParentID == n.ID && c.Kind == model.NodeKindSection {
						host = c.ID
						break
					}
				}
			}
		}
		if host != "" {
			break
		}
	}
	if host == "" {
		return out
	}
	mk := func(id, parent, title string, order int) model.Node {
		return model.Node{
			ID:         id,
			CourseID:   out[0].CourseID,
			ParentID:   parent,
			Kind:       model.NodeKindFork,
			OrderIndex: order,
			Title:      title,
		}
	}
	out = append(out,
		mk("fork_sample_1", host, "为什么需要有限自动机", 900),
		mk("fork_sample_2", host, "NFA 到 DFA 的子集构造", 901),
		mk("fork_sample_3", "fork_sample_1", "正则表达式与 NFA 的等价性", 902),
	)
	return out
}

type overlapPair struct {
	A, B string
	Area float32
}

func projectedOverlaps(proj Projection3D) []overlapPair {
	var out []overlapPair
	for i := 0; i < len(proj.Nodes); i++ {
		a := proj.Nodes[i].Rect()
		for j := i + 1; j < len(proj.Nodes); j++ {
			b := proj.Nodes[j].Rect()
			ix := math.Min(float64(a.X+a.W), float64(b.X+b.W)) - math.Max(float64(a.X), float64(b.X))
			iy := math.Min(float64(a.Y+a.H), float64(b.Y+b.H)) - math.Max(float64(a.Y), float64(b.Y))
			if ix > 0.5 && iy > 0.5 {
				out = append(out, overlapPair{
					A:    proj.Nodes[i].Box.Node.ID,
					B:    proj.Nodes[j].Box.Node.ID,
					Area: float32(ix * iy),
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Area > out[j].Area })
	return out
}

func TestLayout3DCompiler48Spacing(t *testing.T) {
	const (
		viewW float32 = 1280
		viewH float32 = 696
	)
	nodes := loadCompiler48Nodes(t)
	collapsed := DefaultCollapsedChapters(nodes)

	collapsedLayout := ComputeLayout3D(nodes, LayoutOptions{Collapsed: collapsed})
	if len(collapsedLayout.Nodes) != 5 {
		t.Fatalf("expected root + 4 chapters collapsed, got %d", len(collapsedLayout.Nodes))
	}
	camC := FitCamera3D(collapsedLayout, viewW, viewH, DefaultCameraYaw3D, DefaultCameraPitch3D)
	projC := ProjectLayout3D(collapsedLayout, camC, viewW, viewH)
	ovC := projectedOverlaps(projC)
	var rootC ProjectedNode
	for _, pn := range projC.Nodes {
		if pn.Box.Node.ID == collapsedLayout.RootID {
			rootC = pn
		}
	}
	t.Logf("collapsed: radius=%.1f fitDist=%.1f rootW=%.1f chapterW=%.1f root=(%.0f,%.0f) overlaps=%d",
		collapsedLayout.Radius, camC.Dist, rootC.W, projC.Nodes[0].W, rootC.X, rootC.Y, len(ovC))
	for i, ov := range ovC {
		if i >= 5 {
			break
		}
		t.Logf("  collapsed overlap %s-%s area=%.1f", ov.A, ov.B, ov.Area)
	}
	if len(ovC) > 0 {
		t.Errorf("collapsed 48-node layout has %d overlapping card pairs (worst=%s-%s area=%.1f)", len(ovC), ovC[0].A, ovC[0].B, ovC[0].Area)
	}

	expandedLayout := ComputeLayout3D(nodes, LayoutOptions{})
	if len(expandedLayout.Nodes) != 48 {
		t.Fatalf("expected 48 expanded nodes, got %d", len(expandedLayout.Nodes))
	}
	camE := FitCamera3D(expandedLayout, viewW, viewH, DefaultCameraYaw3D, DefaultCameraPitch3D)
	projE := ProjectLayout3D(expandedLayout, camE, viewW, viewH)
	ovE := projectedOverlaps(projE)
	var rootE, secE ProjectedNode
	for _, pn := range projE.Nodes {
		if pn.Box.Node.ID == expandedLayout.RootID {
			rootE = pn
		}
		if pn.Box.Node.Kind == model.NodeKindSection && secE.W == 0 {
			secE = pn
		}
	}
	minX, maxX, minY, maxY := float32(1e9), float32(-1e9), float32(1e9), float32(-1e9)
	for _, pn := range projE.Nodes {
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
	t.Logf("expanded: radius=%.1f fitDist=%.1f rootW=%.1f sectionW=%.1f root=(%.0f,%.0f) overlaps=%d bbox=(%.0f..%.0f, %.0f..%.0f)",
		expandedLayout.Radius, camE.Dist, rootE.W, secE.W, rootE.X, rootE.Y, len(ovE), minX, maxX, minY, maxY)
	for i, ov := range ovE {
		if i >= 12 {
			break
		}
		t.Logf("  expanded overlap %s-%s area=%.1f", ov.A, ov.B, ov.Area)
	}
	if rootE.W < 56 {
		t.Errorf("expanded root card too small to read at fit zoom: %.1fpx wide", rootE.W)
	}
	if secE.W < 40 {
		t.Errorf("expanded section card too small to read at fit zoom: %.1fpx wide", secE.W)
	}
	// Root must stay unobstructed on screen: no other card may cover the root card's center.
	for _, pn := range projE.Nodes {
		if pn.Box.Node.ID == expandedLayout.RootID {
			continue
		}
		if pn.Rect().Contains(rootE.X, rootE.Y) {
			t.Errorf("expanded root center occluded by %s", pn.Box.Node.ID)
		}
	}
	// Every expanded card stays inside the viewport with margins.
	for _, pn := range projE.Nodes {
		r := pn.Rect()
		if r.X < 8 || r.Y < 8 || r.X+r.W > viewW-8 || r.Y+r.H > viewH-56 {
			t.Errorf("expanded node %s outside comfortable viewport: rect=(%.1f,%.1f,%.1f,%.1f)", pn.Box.Node.ID, r.X, r.Y, r.W, r.H)
		}
	}
	if len(ovE) > 0 {
		t.Errorf("expanded 48-node layout has %d overlapping card pairs (worst=%s-%s area=%.1f)", len(ovE), ovE[0].A, ovE[0].B, ovE[0].Area)
	}

	// Forks extend cleanly outward on the outer tier without covering existing cards.
	forkNodes := withSampleForks(nodes)
	forkLayout := ComputeLayout3D(forkNodes, LayoutOptions{})
	camF := FitCamera3D(forkLayout, viewW, viewH, DefaultCameraYaw3D, DefaultCameraPitch3D)
	projF := ProjectLayout3D(forkLayout, camF, viewW, viewH)
	ovF := projectedOverlaps(projF)
	withFork := 0
	for _, pn := range projF.Nodes {
		if pn.Box.Node.Kind == model.NodeKindFork {
			withFork++
		}
	}
	if withFork != 3 {
		t.Fatalf("expected 3 visible fork nodes, got %d", withFork)
	}
	t.Logf("expanded+forks: radius=%.1f fitDist=%.1f overlaps=%d", forkLayout.Radius, camF.Dist, len(ovF))
	for i, ov := range ovF {
		if i >= 8 {
			break
		}
		t.Logf("  fork overlap %s-%s area=%.1f", ov.A, ov.B, ov.Area)
	}
	if len(ovF) > 0 {
		t.Errorf("expanded+forks layout has %d overlapping card pairs (worst=%s-%s area=%.1f)", len(ovF), ovF[0].A, ovF[0].B, ovF[0].Area)
	}
}
