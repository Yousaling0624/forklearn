package uiapp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"forklearn/internal/model"
	"forklearn/internal/store"
	"forklearn/internal/tree"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

func tree3DEnter(t *testing.T, app *uiapp.App, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("3D 探索"); err != nil {
		t.Fatalf("click 3D 探索: %v (texts=%q)", err, tt.Texts())
	}
	tt.Frame()
	if !app.Tree3DMode.Peek() {
		t.Fatal("expected Tree3DMode enabled after clicking 3D 探索")
	}
	if b := app.Tree3DCanvasBounds(); b.W <= 0 || b.H <= 0 {
		t.Fatalf("expected 3D canvas painted with bounds, got %+v", b)
	}
}

func tree3DDist3(a, b tree.Vec3) float32 {
	d := a.Sub(b)
	return float32(math.Sqrt(float64(d.Dot(d))))
}

func tree3DNodePoint(t *testing.T, app *uiapp.App, id string) ui.Point {
	t.Helper()
	proj := app.Tree3DProjection()
	pn, ok := proj.ByID[id]
	if !ok {
		t.Fatalf("node %s is not projected in the current 3D view", id)
	}
	r := pn.Rect()
	cands := [][2]float32{
		{pn.X, pn.Y},
		{r.X + r.W*0.3, pn.Y},
		{r.X + r.W*0.7, pn.Y},
		{r.X + r.W*0.5, r.Y + r.H*0.35},
		{r.X + r.W*0.5, r.Y + r.H*0.65},
		{r.X + r.W*0.35, r.Y + r.H*0.65},
	}
	b := app.Tree3DCanvasBounds()
	for _, c := range cands {
		if c[1] > b.H-80 {
			continue
		}
		if _, isToggle := tree.HitTestToggle3D(proj, c[0], c[1]); isToggle {
			continue
		}
		if hit, ok := tree.HitTest3D(proj, c[0], c[1]); ok && hit.Box.Node.ID == id {
			return ui.Point{X: b.X + c[0], Y: b.Y + c[1]}
		}
	}
	t.Fatalf("no unobstructed screen point found to click node %s", id)
	return ui.Point{}
}

func tree3DTogglePoint(t *testing.T, app *uiapp.App, id string) ui.Point {
	t.Helper()
	proj := app.Tree3DProjection()
	pn, ok := proj.ByID[id]
	if !ok {
		t.Fatalf("node %s is not projected in the current 3D view", id)
	}
	tr := pn.ToggleRect()
	if tr.W <= 0 {
		t.Fatalf("node %s has no toggle badge", id)
	}
	cands := [][2]float32{
		{tr.X + tr.W/2, tr.Y + tr.H/2},
		{tr.X + tr.W*0.35, tr.Y + tr.H*0.35},
		{tr.X + tr.W*0.65, tr.Y + tr.H*0.65},
	}
	b := app.Tree3DCanvasBounds()
	for _, c := range cands {
		if hit, ok := tree.HitTestToggle3D(proj, c[0], c[1]); ok && hit.Box.Node.ID == id {
			return ui.Point{X: b.X + c[0], Y: b.Y + c[1]}
		}
	}
	t.Fatalf("toggle badge of node %s is obstructed in the current 3D view", id)
	return ui.Point{}
}

func tree3DFindEmptyPoint(t *testing.T, app *uiapp.App) ui.Point {
	t.Helper()
	proj := app.Tree3DProjection()
	b := app.Tree3DCanvasBounds()
	anchorOn := app.Tree3DCardAnchorOn.Peek()
	ax, atop := app.Tree3DCardAnchorX.Peek(), app.Tree3DCardAnchorTop.Peek()
	for y := b.H * 0.12; y < b.H-90; y += 18 {
		for x := b.W * 0.06; x < b.W*0.94; x += 18 {
			if anchorOn && x >= ax-180 && x <= ax+180 && y >= atop-300 && y <= atop+300 {
				continue
			}
			blocked := false
			for _, pn := range proj.Nodes {
				r := pn.Rect()
				if x >= r.X-16 && x <= r.X+r.W+16 && y >= r.Y-16 && y <= r.Y+r.H+16 {
					blocked = true
					break
				}
			}
			if blocked {
				continue
			}
			return ui.Point{X: b.X + x, Y: b.Y + y}
		}
	}
	t.Fatal("no empty canvas point found in the 3D view")
	return ui.Point{}
}

func TestTree3DModeToggleToolbarAndCameraFit(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("2D") || !tt.HasText("3D 探索") {
		t.Fatalf("expected 2D / 3D 探索 mode toggle in tree toolbar, got %q", tt.Texts())
	}
	if !tt.HasText("适应视图") {
		t.Fatalf("expected 2D fit button before switching modes, got %q", tt.Texts())
	}
	if tt.HasText("环绕") || tt.HasText("重置视角") {
		t.Fatalf("did not expect 3D controls in 2D mode, got %q", tt.Texts())
	}
	if !tt.HasText("切换竖向") {
		t.Fatalf("expected 2D orientation toggle in 2D toolbar, got %q", tt.Texts())
	}

	tree3DEnter(t, app, tt)

	if !tt.HasText("已切换至 3D 探索模式") {
		t.Fatalf("expected 3D switch status message, got %q", tt.Texts())
	}
	if !tt.HasText("环绕") || !tt.HasText("重置视角") {
		t.Fatalf("expected 环绕 / 重置视角 controls in 3D toolbar, got %q", tt.Texts())
	}
	if tt.HasText("适应视图") {
		t.Fatal("expected 适应视图 to be replaced by 重置视角 in 3D mode")
	}
	if tt.HasText("切换竖向") || tt.HasText("切换横向") {
		t.Fatalf("did not expect 2D orientation toggle in 3D toolbar, got %q", tt.Texts())
	}
	app.StatusMessage.Set("")
	tt.Frame()
	if !tt.HasText("3D 探索：拖拽旋转 · 右键/Shift 平移 · 滚轮缩放 · 双击进入研读") {
		t.Fatalf("expected 3D interaction hint in status bar, got %q", tt.Texts())
	}

	// Camera is fitted to the whole 3D layout at the default orientation.
	layout := app.ComputeTree3DLayout()
	bounds := app.Tree3DCanvasBounds()
	want := tree.FitCamera3D(layout, bounds.W, bounds.H, tree.DefaultCameraYaw3D, tree.DefaultCameraPitch3D)
	cam := app.Tree3DCamera()
	if math.Abs(float64(cam.Yaw-want.Yaw)) > 0.02 || math.Abs(float64(cam.Pitch-want.Pitch)) > 0.02 {
		t.Fatalf("expected default fitted orientation yaw=%.3f pitch=%.3f, got yaw=%.3f pitch=%.3f", want.Yaw, want.Pitch, cam.Yaw, cam.Pitch)
	}
	if math.Abs(float64(cam.Dist-want.Dist)) > 1.0 || tree3DDist3(cam.Target, want.Target) > 0.5 {
		t.Fatalf("expected fitted camera dist=%.1f target=%+v, got dist=%.1f target=%+v", want.Dist, want.Target, cam.Dist, cam.Target)
	}
	if cam.Dist <= tree.MinCameraDist3D || cam.Dist >= tree.MaxCameraDist3D {
		t.Fatalf("expected fitted camera distance inside orbit bounds, got %.1f", cam.Dist)
	}
	for _, box := range layout.Nodes {
		if _, ok := app.Tree3DProjection().ByID[box.Node.ID]; !ok {
			t.Fatalf("expected fitted view to project node %s", box.Node.ID)
		}
	}

	// Back to 2D: 2D toolbar restored and 2D pan/zoom state untouched.
	panX, panY, zoom := app.TreePanX.Peek(), app.TreePanY.Peek(), app.TreeZoom.Peek()
	if err := tt.Click("2D"); err != nil {
		t.Fatalf("click 2D: %v", err)
	}
	tt.Frame()
	if app.Tree3DMode.Peek() {
		t.Fatal("expected Tree3DMode disabled after clicking 2D")
	}
	if !tt.HasText("已切换回 2D 学习树") || !tt.HasText("适应视图") {
		t.Fatalf("expected 2D mode restored, got %q", tt.Texts())
	}
	if tt.HasText("环绕") || tt.HasText("重置视角") {
		t.Fatalf("did not expect 3D controls in 2D mode after switching back, got %q", tt.Texts())
	}
	if !tt.HasText("切换竖向") {
		t.Fatalf("expected 2D orientation toggle restored after switching back, got %q", tt.Texts())
	}
	if app.TreePanX.Peek() != panX || app.TreePanY.Peek() != panY || app.TreeZoom.Peek() != zoom {
		t.Fatalf("expected 2D camera preserved across 3D toggle: got pan=(%.2f,%.2f) zoom=%.3f", app.TreePanX.Peek(), app.TreePanY.Peek(), app.TreeZoom.Peek())
	}

	// Re-entering 3D refits to the default orientation.
	tree3DEnter(t, app, tt)
	cam = app.Tree3DCamera()
	if math.Abs(float64(cam.Yaw-tree.DefaultCameraYaw3D)) > 0.02 || math.Abs(float64(cam.Dist-want.Dist)) > 1.0 {
		t.Fatalf("expected fresh fitted 3D camera on re-entry, got yaw=%.3f dist=%.1f", cam.Yaw, cam.Dist)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestTree3DOrbitDragPanZoomAndReset(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()
	tree3DEnter(t, app, tt)

	bounds := app.Tree3DCanvasBounds()
	center := ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2}

	// Auto-orbit slowly advances yaw while enabled.
	if err := tt.Click("环绕"); err != nil {
		t.Fatalf("click 环绕: %v", err)
	}
	tt.Frame()
	if !app.Tree3DOrbit.Peek() {
		t.Fatal("expected Tree3DOrbit enabled after clicking 环绕")
	}
	yaw0 := app.Tree3DCamera().Yaw
	tt.Advance(600 * time.Millisecond)
	camOrbit := app.Tree3DCamera()
	if camOrbit.Yaw <= yaw0+0.03 {
		t.Fatalf("expected auto-orbit to advance yaw: before=%.3f after=%.3f", yaw0, camOrbit.Yaw)
	}

	// Manual primary drag orbits yaw/pitch and pauses auto-orbit while held.
	beforeDrag := app.Tree3DCamera()
	tt.PressButton(center, 0, 1)
	tt.MoveTo(ui.Point{X: center.X + 70, Y: center.Y + 24})
	dragged := app.Tree3DCamera()
	if dragged.Yaw >= beforeDrag.Yaw-0.2 {
		t.Fatalf("expected drag right to decrease yaw: before=%.3f after=%.3f", beforeDrag.Yaw, dragged.Yaw)
	}
	if dragged.Pitch <= beforeDrag.Pitch+0.05 {
		t.Fatalf("expected drag down to increase pitch: before=%.3f after=%.3f", beforeDrag.Pitch, dragged.Pitch)
	}
	tt.Advance(200 * time.Millisecond)
	held := app.Tree3DCamera()
	if math.Abs(float64(held.Yaw-dragged.Yaw)) > 0.005 {
		t.Fatalf("expected auto-orbit paused while dragging: held yaw=%.4f dragged yaw=%.4f", held.Yaw, dragged.Yaw)
	}
	tt.ReleaseButton(ui.Point{X: center.X + 70, Y: center.Y + 24}, 0)
	tt.Frame()

	// Turning auto-orbit off settles the camera and bakes the current yaw.
	if err := tt.Click("环绕"); err != nil {
		t.Fatalf("click 环绕 off: %v", err)
	}
	tt.Frame()
	if app.Tree3DOrbit.Peek() {
		t.Fatal("expected Tree3DOrbit disabled after second click")
	}
	tt.Frame()
	yawOff := app.Tree3DCamera().Yaw
	tt.Advance(300 * time.Millisecond)
	if math.Abs(float64(app.Tree3DCamera().Yaw-yawOff)) > 0.01 {
		t.Fatalf("expected yaw to stay put with orbit off: %.4f -> %.4f", yawOff, app.Tree3DCamera().Yaw)
	}

	// Right-button drag pans the camera target.
	tx0, ty0, tz0 := app.Tree3DTargetX.Peek(), app.Tree3DTargetY.Peek(), app.Tree3DTargetZ.Peek()
	p0 := ui.Point{X: bounds.X + 260, Y: bounds.Y + 160}
	tt.PressButton(p0, 1, 1)
	tt.MoveTo(ui.Point{X: p0.X + 90, Y: p0.Y + 10})
	tt.ReleaseButton(ui.Point{X: p0.X + 90, Y: p0.Y + 10}, 1)
	tt.Frame()
	targetMoved := tree3DDist3(
		tree.Vec3{X: app.Tree3DTargetX.Peek(), Y: app.Tree3DTargetY.Peek(), Z: app.Tree3DTargetZ.Peek()},
		tree.Vec3{X: tx0, Y: ty0, Z: tz0},
	)
	if targetMoved < 5 {
		t.Fatalf("expected right-drag to pan camera target, moved %.3f", targetMoved)
	}
	tx1, ty1, tz1 := app.Tree3DTargetX.Peek(), app.Tree3DTargetY.Peek(), app.Tree3DTargetZ.Peek()

	// Shift + primary drag pans as well.
	tt.HoldModifiers(ui.Shift)
	p1 := ui.Point{X: bounds.X + 320, Y: bounds.Y + 200}
	tt.PressButton(p1, 0, 1)
	tt.MoveTo(ui.Point{X: p1.X, Y: p1.Y + 70})
	tt.ReleaseButton(ui.Point{X: p1.X, Y: p1.Y + 70}, 0)
	tt.HoldModifiers(0)
	tt.Frame()
	targetMoved2 := tree3DDist3(
		tree.Vec3{X: app.Tree3DTargetX.Peek(), Y: app.Tree3DTargetY.Peek(), Z: app.Tree3DTargetZ.Peek()},
		tree.Vec3{X: tx1, Y: ty1, Z: tz1},
	)
	if targetMoved2 < 5 {
		t.Fatalf("expected Shift+drag to pan camera target, moved %.3f", targetMoved2)
	}

	// Scroll wheel zoom changes camera distance and eases the rendered camera.
	scrollAt := ui.Point{X: bounds.X + 320, Y: bounds.Y + 200}
	dist0 := app.Tree3DDist.Peek()
	tt.Scroll(scrollAt, 0, -120)
	tt.Frame()
	distIn := app.Tree3DDist.Peek()
	if distIn >= dist0 {
		t.Fatalf("expected wheel up to zoom in (decrease distance): before=%.1f after=%.1f", dist0, distIn)
	}
	tt.Advance(600 * time.Millisecond)
	if cam := app.Tree3DCamera(); cam.Dist >= dist0-1 {
		t.Fatalf("expected camera to ease toward zoomed-in distance %.1f, got %.1f", distIn, cam.Dist)
	}
	tt.Scroll(scrollAt, 0, 240)
	tt.Frame()
	if app.Tree3DDist.Peek() <= distIn+1 {
		t.Fatalf("expected wheel down to zoom out: before=%.1f after=%.1f", distIn, app.Tree3DDist.Peek())
	}

	// Toolbar zoom buttons adjust 3D distance.
	dBeforePlus := app.Tree3DDist.Peek()
	if err := tt.Click("+"); err != nil {
		t.Fatalf("click +: %v", err)
	}
	tt.Frame()
	if app.Tree3DDist.Peek() >= dBeforePlus {
		t.Fatalf("expected + to decrease camera distance: before=%.1f after=%.1f", dBeforePlus, app.Tree3DDist.Peek())
	}
	if err := tt.Click("−"); err != nil {
		t.Fatalf("click −: %v", err)
	}
	tt.Frame()

	// Reset returns to the default orientation and fits the whole scene.
	if err := tt.Click("重置视角"); err != nil {
		t.Fatalf("click 重置视角: %v", err)
	}
	tt.Frame()
	if app.Tree3DOrbit.Peek() {
		t.Fatal("expected reset to stop auto-orbit")
	}
	tt.Advance(1500 * time.Millisecond)
	layout := app.ComputeTree3DLayout()
	want := tree.FitCamera3D(layout, bounds.W, bounds.H, tree.DefaultCameraYaw3D, tree.DefaultCameraPitch3D)
	cam := app.Tree3DCamera()
	if math.Abs(float64(cam.Yaw-want.Yaw)) > 0.02 || math.Abs(float64(cam.Pitch-want.Pitch)) > 0.02 {
		t.Fatalf("expected reset orientation yaw=%.3f pitch=%.3f, got yaw=%.3f pitch=%.3f", want.Yaw, want.Pitch, cam.Yaw, cam.Pitch)
	}
	if math.Abs(float64(cam.Dist-want.Dist)) > 1.0 || tree3DDist3(cam.Target, want.Target) > 1.0 {
		t.Fatalf("expected reset camera dist=%.1f target=%+v, got dist=%.1f target=%+v", want.Dist, want.Target, cam.Dist, cam.Target)
	}
	if w, g := math.Abs(float64(app.Tree3DYaw.Peek()-want.Yaw)), math.Abs(float64(app.Tree3DPitch.Peek()-want.Pitch)); w > 0.02 || g > 0.02 {
		t.Fatalf("expected reset goal angles to match default fit, got yaw=%.3f pitch=%.3f", app.Tree3DYaw.Peek(), app.Tree3DPitch.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestTree3DExpandCollapseAndToggleBadge(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()
	tree3DEnter(t, app, tt)

	total := len(app.Nodes.Peek())
	collapsedCount := len(app.ComputeTree3DLayout().Nodes)
	if collapsedCount >= total {
		t.Fatalf("expected default collapsed 3D layout to hide children: visible=%d total=%d", collapsedCount, total)
	}
	if _, ok := app.ComputeTree3DLayout().ByID["node-ch1-s1"]; ok {
		t.Fatal("expected section node-ch1-s1 hidden by default in 3D")
	}

	// Expand all via toolbar.
	if err := tt.Click("一键展开"); err != nil {
		t.Fatalf("click 一键展开 in 3D: %v", err)
	}
	tt.Frame()
	expanded := app.ComputeTree3DLayout()
	if len(expanded.Nodes) != total {
		t.Fatalf("expected 一键展开 to show all %d nodes in 3D, got %d", total, len(expanded.Nodes))
	}
	for _, id := range []string{"node-ch1-s1", "node-ch2-s1", "node-fork-softmax"} {
		if _, ok := expanded.ByID[id]; !ok {
			t.Fatalf("expected %s visible in expanded 3D layout", id)
		}
	}

	// Collapse all chapters via toolbar.
	if err := tt.Click("收起小节"); err != nil {
		t.Fatalf("click 收起小节 in 3D: %v", err)
	}
	tt.Frame()
	if got := len(app.ComputeTree3DLayout().Nodes); got != collapsedCount {
		t.Fatalf("expected 收起小节 to restore collapsed layout of %d nodes, got %d", collapsedCount, got)
	}
	if _, ok := app.ComputeTree3DLayout().ByID["node-ch2-s1"]; ok {
		t.Fatal("expected section node-ch2-s1 hidden after 收起小节 in 3D")
	}

	// Settle the camera, then click a chapter's collapse badge on the canvas.
	tt.Advance(800 * time.Millisecond)
	togglePt := tree3DTogglePoint(t, app, "node-ch1")
	tt.ClickAt(togglePt)
	tt.Frame()
	if app.TreeCollapsed.Peek()["node-ch1"] {
		t.Fatal("expected clicking 3D toggle badge to expand node-ch1")
	}
	if _, ok := app.ComputeTree3DLayout().ByID["node-ch1-s1"]; !ok {
		t.Fatal("expected section node-ch1-s1 visible after expanding node-ch1 from the 3D badge")
	}
	if !app.TreeCollapsed.Peek()["node-ch2"] {
		t.Fatal("expected unrelated chapter node-ch2 to remain collapsed")
	}
	tt.Advance(500 * time.Millisecond)

	// Clicking the expanded badge again collapses the chapter.
	togglePt2 := tree3DTogglePoint(t, app, "node-ch1")
	tt.ClickAt(togglePt2)
	tt.Frame()
	if !app.TreeCollapsed.Peek()["node-ch1"] {
		t.Fatal("expected clicking 3D toggle badge again to collapse node-ch1")
	}
	if _, ok := app.ComputeTree3DLayout().ByID["node-ch1-s1"]; ok {
		t.Fatal("expected section node-ch1-s1 hidden again after collapsing from the 3D badge")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestTree3DSelectFlyToDetailHoverAndDoubleClick(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()
	tree3DEnter(t, app, tt)
	tt.Advance(600 * time.Millisecond)

	// Hover over chapter 1 shows the lightweight card.
	hoverPt := tree3DNodePoint(t, app, "node-ch1")
	tt.MoveTo(hoverPt)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if app.TreeHoverNodeID.Peek() != "node-ch1" {
		t.Fatalf("expected hover on node-ch1, got %q", app.TreeHoverNodeID.Peek())
	}
	if !app.Tree3DCardAnchorOn.Peek() {
		t.Fatal("expected 3D card anchor to follow the hovered node")
	}
	if !tt.HasText("剖析循环神经网络串行计算与长程信息衰减问题") {
		t.Fatalf("expected hover card summary for node-ch1, got %q", tt.Texts())
	}

	// Click selects the node, opens the detail card with actions, and flies the camera in.
	distBefore := app.Tree3DDist.Peek()
	tt.ClickAt(hoverPt)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if app.ActiveNodeID.Peek() != "node-ch1" {
		t.Fatalf("expected click to select node-ch1, active=%q", app.ActiveNodeID.Peek())
	}
	if app.Tree3DDetailID.Peek() != "node-ch1" {
		t.Fatalf("expected detail card for node-ch1, got %q", app.Tree3DDetailID.Peek())
	}
	if app.Tree3DDist.Peek() >= distBefore {
		t.Fatalf("expected fly-to to pull camera closer: before=%.1f goal=%.1f", distBefore, app.Tree3DDist.Peek())
	}
	if !tt.HasText("剖析循环神经网络串行计算与长程信息衰减问题") || !tt.HasText("进入研读") || !tt.HasText("新建分支") {
		t.Fatalf("expected detail card content and actions, got %q", tt.Texts())
	}
	tt.Advance(1500 * time.Millisecond)
	box := app.ComputeTree3DLayout().ByID["node-ch1"]
	cam := app.Tree3DCamera()
	if tree3DDist3(cam.Target, box.Pos) > 1.0 {
		t.Fatalf("expected fly-to camera target at node position %+v, got %+v", box.Pos, cam.Target)
	}
	if cam.Dist >= distBefore*0.8 {
		t.Fatalf("expected fly-to camera distance to ease in: before=%.1f now=%.1f", distBefore, cam.Dist)
	}

	// Clicking empty canvas clears the detail card.
	emptyPt := tree3DFindEmptyPoint(t, app)
	tt.ClickAt(emptyPt)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if app.Tree3DDetailID.Peek() != "" {
		t.Fatalf("expected empty click to dismiss the detail card, got %q", app.Tree3DDetailID.Peek())
	}
	if app.Tree3DCardAnchorOn.Peek() {
		t.Fatal("expected 3D card anchor cleared after dismissing the detail card")
	}

	// Double-click enters split study view.
	tt.Advance(1200 * time.Millisecond)
	dblPt := tree3DNodePoint(t, app, "node-ch3")
	tt.ClickCount(dblPt, 2)
	tt.Frame()
	if app.ViewMode.Peek() != uiapp.ViewModeStudy {
		t.Fatalf("expected double-click on a 3D node to enter study view, got mode=%d", app.ViewMode.Peek())
	}

	// Returning to the tree restores 3D exploration mode.
	app.ViewMode.Set(uiapp.ViewModeTree)
	tt.Frame()
	tt.Frame()
	if !app.Tree3DMode.Peek() {
		t.Fatal("expected 3D mode to persist when returning from study view")
	}
	if !tt.HasText("环绕") || !tt.HasText("重置视角") {
		t.Fatalf("expected 3D toolbar restored after returning to tree view, got %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

// --- 48-node 编译原理 regression coverage -----------------------------------

type compiler48Fixture struct {
	CourseID string       `json:"courseId"`
	Title    string       `json:"title"`
	Nodes    []model.Node `json:"nodes"`
}

func loadCompiler48Fixture(t *testing.T) (compiler48Fixture, []model.Node) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "tree", "testdata", "compiler48.json"))
	if err != nil {
		t.Fatalf("read compiler48 fixture: %v", err)
	}
	var fx compiler48Fixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("decode compiler48 fixture: %v", err)
	}
	if len(fx.Nodes) != 48 {
		t.Fatalf("expected 48 fixture nodes, got %d", len(fx.Nodes))
	}
	out := append([]model.Node(nil), fx.Nodes...)
	// Attach three sample fork nodes under the first section of the second chapter,
	// matching the real UI scenario (fork + its own nested fork).
	chapters := 0
	host := ""
	for _, n := range out {
		if n.Kind != model.NodeKindChapter {
			continue
		}
		chapters++
		if chapters != 2 {
			continue
		}
		for _, c := range out {
			if c.ParentID == n.ID && c.Kind == model.NodeKindSection {
				host = c.ID
				break
			}
		}
		break
	}
	if host == "" {
		t.Fatal("fixture has no section under second chapter")
	}
	courseID := out[0].CourseID
	mkFork := func(id, parent, title string, order int) model.Node {
		return model.Node{
			ID:          id,
			CourseID:    courseID,
			ParentID:    parent,
			Kind:        model.NodeKindFork,
			OrderIndex:  order,
			Title:       title,
			LearnStatus: model.LearnStatusTodo,
		}
	}
	out = append(out,
		mkFork("fork_sample_1", host, "为什么需要有限自动机", 900),
		mkFork("fork_sample_2", host, "NFA 到 DFA 的子集构造", 901),
		mkFork("fork_sample_3", "fork_sample_1", "正则表达式与 NFA 的等价性", 902),
	)
	return fx, out
}

func seedCompiler48Course(t *testing.T, app *uiapp.App, st *store.Store, fx compiler48Fixture, nodes []model.Node) {
	t.Helper()
	ctx := context.Background()
	course := model.Course{
		ID:            fx.CourseID,
		Title:         fx.Title,
		Description:   "编译原理 48 节点 3D 探索回归课程",
		DirName:       fx.CourseID,
		OutlineStatus: "ready",
	}
	if err := st.CreateCourse(ctx, course); err != nil {
		t.Fatalf("create compiler48 course: %v", err)
	}
	for _, n := range nodes {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("create node %s: %v", n.ID, err)
		}
	}
	courses, err := st.ListCourses(ctx)
	if err != nil {
		t.Fatalf("list courses after seeding: %v", err)
	}
	app.Courses.Set(courses)
}

type tree3DOverlapPair struct {
	A, B string
	Area float32
}

func tree3DProjectedOverlaps(proj tree.Projection3D) []tree3DOverlapPair {
	var out []tree3DOverlapPair
	for i := 0; i < len(proj.Nodes); i++ {
		a := proj.Nodes[i].Rect()
		for j := i + 1; j < len(proj.Nodes); j++ {
			b := proj.Nodes[j].Rect()
			ix := float32(math.Min(float64(a.X+a.W), float64(b.X+b.W)) - math.Max(float64(a.X), float64(b.X)))
			iy := float32(math.Min(float64(a.Y+a.H), float64(b.Y+b.H)) - math.Max(float64(a.Y), float64(b.Y)))
			if ix > 0.5 && iy > 0.5 {
				out = append(out, tree3DOverlapPair{A: proj.Nodes[i].Box.Node.ID, B: proj.Nodes[j].Box.Node.ID, Area: ix * iy})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Area > out[j].Area })
	return out
}

func tree3DFindRootUnoccluded(t *testing.T, proj tree.Projection3D, rootID string) (bool, string) {
	t.Helper()
	root, ok := proj.ByID[rootID]
	if !ok {
		t.Fatalf("root %s missing from projection", rootID)
	}
	rootRect := root.Rect()
	for id, pn := range proj.ByID {
		if id == rootID {
			continue
		}
		r := pn.Rect()
		ix := float32(math.Min(float64(rootRect.X+rootRect.W), float64(r.X+r.W)) - math.Max(float64(rootRect.X), float64(r.X)))
		iy := float32(math.Min(float64(rootRect.Y+rootRect.H), float64(r.Y+r.H)) - math.Max(float64(rootRect.Y), float64(r.Y)))
		if ix > 0.5 && iy > 0.5 {
			return false, fmt.Sprintf("node %s overlaps root rect (%.1fx%.1f)", id, ix, iy)
		}
	}
	if hit, ok := tree.HitTest3D(proj, root.X, root.Y); !ok || hit.Box.Node.ID != rootID {
		got := ""
		if ok {
			got = hit.Box.Node.ID
		}
		return false, fmt.Sprintf("root center hit resolves to %q", got)
	}
	return true, ""
}

func tree3DPixelDiffCount(a, b *image.RGBA) int {
	if a == nil || b == nil || a.Rect != b.Rect {
		return -1
	}
	diff := 0
	for i := 0; i+3 < len(a.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
			diff++
		}
	}
	return diff
}

func saveTree3DScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("FORKLEARN_VERIFY_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create screenshot dir %s: %v", dir, err)
	}
	tt.Frame()
	img := tt.Image()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create screenshot %s: %v", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode screenshot %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close screenshot %s: %v", path, err)
	}
	t.Logf("saved screenshot %s (%dx%d)", path, img.Rect.Dx(), img.Rect.Dy())
}

func TestTree3DCompiler48LayoutZoomAndOrbitDrag(t *testing.T) {
	app, _, st := newTestApp(t, &stubDialogs{})
	defer app.Close()

	fx, nodes := loadCompiler48Fixture(t)
	seedCompiler48Course(t, app, st, fx, nodes)

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()

	app.SelectCourse(fx.CourseID, "")
	waitUntil(t, tt, "compiler48 course loaded", func() bool {
		return app.ActiveCourseID.Peek() == fx.CourseID && len(app.Nodes.Peek()) == len(nodes)
	})

	tree3DEnter(t, app, tt)
	tt.Advance(900 * time.Millisecond)
	bounds := app.Tree3DCanvasBounds()
	if bounds.W <= 400 || bounds.H <= 300 {
		t.Fatalf("unexpected 3D canvas bounds %+v", bounds)
	}

	// 1) Collapsed (root + 4 chapters): fitted zoom near 100%, spacious, zero overlap.
	collapsed := app.ComputeTree3DLayout()
	if len(collapsed.Nodes) != 5 {
		t.Fatalf("expected root + 4 chapters collapsed, got %d visible nodes", len(collapsed.Nodes))
	}
	camC := app.Tree3DCamera()
	wantC := tree.FitCamera3D(collapsed, bounds.W, bounds.H, camC.Yaw, camC.Pitch)
	zoomC := tree.ZoomPercent3D(app.Tree3DDist.Peek(), wantC.Dist)
	if zoomC < 70 || zoomC > 130 {
		t.Fatalf("expected initial 3D zoom in 70%%–130%%, got %d%% (dist=%.1f fit=%.1f)", zoomC, app.Tree3DDist.Peek(), wantC.Dist)
	}
	if !tt.HasText(fmt.Sprintf("%d%%", zoomC)) {
		t.Fatalf("expected zoom label %d%% in toolbar, texts=%q", zoomC, tt.Texts())
	}
	projC := app.Tree3DProjection()
	if ov := tree3DProjectedOverlaps(projC); len(ov) > 0 {
		t.Fatalf("collapsed 3D layout has %d overlapping pairs (worst %s-%s area=%.1f)", len(ov), ov[0].A, ov[0].B, ov[0].Area)
	}
	if ok, why := tree3DFindRootUnoccluded(t, projC, collapsed.RootID); !ok {
		t.Fatalf("collapsed layout root occluded: %s", why)
	}
	saveTree3DScreenshot(t, tt, "desktop_3d_collapsed.png")

	// 2) Fully expanded (48 + 3 sample forks): clean spacing, readable cards, root uncovered.
	if err := tt.Click("一键展开"); err != nil {
		t.Fatalf("click 一键展开: %v", err)
	}
	waitUntil(t, tt, "all 51 nodes expanded in 3D", func() bool {
		return len(app.ComputeTree3DLayout().Nodes) == len(nodes)
	})
	tt.Advance(1800 * time.Millisecond)

	expanded := app.ComputeTree3DLayout()
	camE := app.Tree3DCamera()
	wantE := tree.FitCamera3D(expanded, bounds.W, bounds.H, camE.Yaw, camE.Pitch)
	zoomE := tree.ZoomPercent3D(app.Tree3DDist.Peek(), wantE.Dist)
	if zoomE < 70 || zoomE > 130 {
		t.Fatalf("expected expanded fit zoom in 70%%–130%%, got %d%% (dist=%.1f fit=%.1f)", zoomE, app.Tree3DDist.Peek(), wantE.Dist)
	}
	projE := app.Tree3DProjection()
	if ov := tree3DProjectedOverlaps(projE); len(ov) > 0 {
		t.Fatalf("expanded 3D layout has %d overlapping pairs (worst %s-%s area=%.1f)", len(ov), ov[0].A, ov[0].B, ov[0].Area)
	}
	if ok, why := tree3DFindRootUnoccluded(t, projE, expanded.RootID); !ok {
		t.Fatalf("expanded layout root occluded: %s", why)
	}
	rootBox := projE.ByID[expanded.RootID]
	if rootBox.W < 56 {
		t.Fatalf("expanded root card too small to read: %.1fpx wide", rootBox.W)
	}
	minCardW := float32(math.MaxFloat32)
	smallSections := 0
	sectionCount := 0
	for _, pn := range projE.Nodes {
		w := pn.Rect().W
		if w < minCardW {
			minCardW = w
		}
		if pn.Box.Node.Kind == model.NodeKindSection {
			sectionCount++
			if w < 32 {
				smallSections++
			}
		}
	}
	if smallSections > 0 {
		t.Fatalf("%d/%d expanded section cards narrower than 32px (min card width %.1fpx)", smallSections, sectionCount, minCardW)
	}
	for _, id := range []string{"fork_sample_1", "fork_sample_2", "fork_sample_3"} {
		if _, ok := projE.ByID[id]; !ok {
			t.Fatalf("expected sample fork %s in expanded projection", id)
		}
	}
	// No card may spill outside the comfortable viewport margins.
	for _, pn := range projE.Nodes {
		r := pn.Rect()
		if r.X < 4 || r.X+r.W > bounds.W-4 || r.Y < 4 || r.Y+r.H > bounds.H-4 {
			t.Fatalf("card %s falls outside viewport padding: rect=(%.1f,%.1f %.1fx%.1f) canvas=%.0fx%.0f",
				pn.Box.Node.ID, r.X, r.Y, r.W, r.H, bounds.W, bounds.H)
		}
	}
	saveTree3DScreenshot(t, tt, "desktop_3d_expanded.png")

	// 3) Simulated left-mouse drag on empty canvas rotates the camera and repaints pixels.
	start := tree3DFindEmptyPoint(t, app)
	camBeforeDrag := app.Tree3DCamera()
	imgBefore := tt.Image()
	tt.PressButton(start, 0, 1)
	tt.MoveTo(ui.Point{X: start.X + 50, Y: start.Y + 14})
	tt.MoveTo(ui.Point{X: start.X + 100, Y: start.Y + 28})
	tt.MoveTo(ui.Point{X: start.X + 150, Y: start.Y + 42})
	camAfterDrag := app.Tree3DCamera()
	if camAfterDrag.Yaw >= camBeforeDrag.Yaw-0.25 {
		t.Fatalf("left-drag right must decrease yaw: before=%.3f after=%.3f", camBeforeDrag.Yaw, camAfterDrag.Yaw)
	}
	if camAfterDrag.Pitch <= camBeforeDrag.Pitch+0.05 {
		t.Fatalf("left-drag down must increase pitch: before=%.3f after=%.3f", camBeforeDrag.Pitch, camAfterDrag.Pitch)
	}
	tt.ReleaseButton(ui.Point{X: start.X + 150, Y: start.Y + 42}, 0)
	tt.Advance(1200 * time.Millisecond)
	camSettled := app.Tree3DCamera()
	if camSettled.Yaw >= camBeforeDrag.Yaw-0.25 || camSettled.Pitch <= camBeforeDrag.Pitch+0.05 {
		t.Fatalf("rotation did not persist after release: before yaw=%.3f pitch=%.3f, after yaw=%.3f pitch=%.3f",
			camBeforeDrag.Yaw, camBeforeDrag.Pitch, camSettled.Yaw, camSettled.Pitch)
	}
	if app.Tree3DDetailID.Peek() != "" {
		t.Fatalf("drag must not select a node, detail=%q", app.Tree3DDetailID.Peek())
	}
	imgAfter := tt.Image()
	if diff := tree3DPixelDiffCount(imgBefore, imgAfter); diff < 20000 {
		t.Fatalf("expected drag to visibly repaint the 3D view, changed pixels=%d", diff)
	} else {
		t.Logf("drag rotation yaw %.3f -> %.3f, pitch %.3f -> %.3f, changed pixels=%d",
			camBeforeDrag.Yaw, camSettled.Yaw, camBeforeDrag.Pitch, camSettled.Pitch, diff)
	}
	saveTree3DScreenshot(t, tt, "desktop_3d_rotated.png")

	// 4) Dragging from the interactive detail card overlay also orbits the camera.
	rootPt := tree3DNodePoint(t, app, expanded.RootID)
	tt.ClickAt(rootPt)
	tt.Frame()
	if app.Tree3DDetailID.Peek() != expanded.RootID {
		t.Fatalf("expected clicking root to open detail card, got %q", app.Tree3DDetailID.Peek())
	}
	tt.Advance(1600 * time.Millisecond)
	if !tt.HasText("课程总纲") {
		t.Fatalf("expected root detail card meta label, texts=%q", tt.Texts())
	}
	labelRect, ok := tt.Find("课程总纲")
	if !ok {
		t.Fatal("could not locate root detail card label")
	}
	cardStart := labelRect.Center()
	beforeCardDrag := app.Tree3DCamera()
	tt.PressButton(cardStart, 0, 1)
	tt.MoveTo(ui.Point{X: cardStart.X + 60, Y: cardStart.Y + 16})
	tt.MoveTo(ui.Point{X: cardStart.X + 120, Y: cardStart.Y + 32})
	afterCardDrag := app.Tree3DCamera()
	if afterCardDrag.Yaw >= beforeCardDrag.Yaw-0.2 {
		t.Fatalf("drag on detail card must orbit yaw: before=%.3f after=%.3f", beforeCardDrag.Yaw, afterCardDrag.Yaw)
	}
	if afterCardDrag.Pitch <= beforeCardDrag.Pitch+0.05 {
		t.Fatalf("drag down on detail card must raise pitch: before=%.3f after=%.3f", beforeCardDrag.Pitch, afterCardDrag.Pitch)
	}
	tt.ReleaseButton(ui.Point{X: cardStart.X + 120, Y: cardStart.Y + 32}, 0)
	tt.Advance(900 * time.Millisecond)
	if app.Tree3DDetailID.Peek() != expanded.RootID {
		t.Fatalf("dragging on detail card must not dismiss it, detail=%q", app.Tree3DDetailID.Peek())
	}

	// 5) Relative zoom always stays within 40%–220%.
	if err := tt.Click("重置视角"); err != nil {
		t.Fatalf("click 重置视角: %v", err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	resetLayout := app.ComputeTree3DLayout()
	resetCam := app.Tree3DCamera()
	resetFit := tree.FitCamera3D(resetLayout, bounds.W, bounds.H, resetCam.Yaw, resetCam.Pitch)
	for i := 0; i < 40; i++ {
		app.ZoomTreeBy(1.15)
	}
	tt.Frame()
	if z := tree.ZoomPercent3D(app.Tree3DDist.Peek(), resetFit.Dist); z > 220 {
		t.Fatalf("zoom in must clamp at 220%%, got %d%%", z)
	}
	for i := 0; i < 80; i++ {
		app.ZoomTreeBy(1.0 / 1.15)
	}
	tt.Frame()
	if z := tree.ZoomPercent3D(app.Tree3DDist.Peek(), resetFit.Dist); z < 40 {
		t.Fatalf("zoom out must clamp at 40%%, got %d%%", z)
	}
	if !tt.HasText("40%") {
		t.Fatalf("expected clamped zoom label 40%%, texts=%q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}
