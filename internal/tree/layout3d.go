package tree

import (
	"math"
	"sort"

	"forklearn/internal/model"
)

// 3D exploration layout geometry constants (world units are logical DIPs).
// The 3D scene is centered on the root at (0, 0, 0) with Y pointing up.
const (
	layout3DGoldenAngle float32 = 2.399963229728653 // radians (~137.5°)
	layout3DPhase       float32 = 0.55

	// Sections fan outward from their chapter along the chapter's radial direction.
	layout3DSecBaseDist float32 = 200
	layout3DSecArc      float32 = 84
	layout3DSecLane     float32 = 232
	layout3DSecDroop    float32 = 34

	// Forks step further out along the same radial direction with a clean 3D arc.
	layout3DForkStep  float32 = 208
	layout3DForkLane  float32 = 218
	layout3DForkDroop float32 = 30

	// Perspective camera defaults.
	DefaultFOV3D         float32 = 0.82 // vertical field of view in radians (~47°)
	NearPlane3D          float32 = 12
	MinCameraDist3D      float32 = 190
	MaxCameraDist3D      float32 = 5600
	MinCameraPitch3D     float32 = -1.15
	MaxCameraPitch3D     float32 = 1.15
	DefaultCameraYaw3D   float32 = -0.62
	DefaultCameraPitch3D float32 = 0.34
)

// Vec3 is a point or vector in 3D world space (Y up).
type Vec3 struct {
	X, Y, Z float32
}

// Add returns v + o.
func (v Vec3) Add(o Vec3) Vec3 { return Vec3{X: v.X + o.X, Y: v.Y + o.Y, Z: v.Z + o.Z} }

// Sub returns v - o.
func (v Vec3) Sub(o Vec3) Vec3 { return Vec3{X: v.X - o.X, Y: v.Y - o.Y, Z: v.Z - o.Z} }

// Scale returns v * k.
func (v Vec3) Scale(k float32) Vec3 { return Vec3{X: v.X * k, Y: v.Y * k, Z: v.Z * k} }

// Dot returns the dot product of v and o.
func (v Vec3) Dot(o Vec3) float32 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }

// Cross returns the cross product v × o.
func (v Vec3) Cross(o Vec3) Vec3 {
	return Vec3{
		X: v.Y*o.Z - v.Z*o.Y,
		Y: v.Z*o.X - v.X*o.Z,
		Z: v.X*o.Y - v.Y*o.X,
	}
}

// Len returns the Euclidean length of v.
func (v Vec3) Len() float32 {
	return float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
}

// Normalize returns v scaled to unit length, or the zero vector when v is degenerate.
func (v Vec3) Normalize() Vec3 {
	l := v.Len()
	if l < 1e-5 {
		return Vec3{}
	}
	return v.Scale(1 / l)
}

// LerpVec3 linearly interpolates between a and b.
func LerpVec3(a, b Vec3, t float32) Vec3 {
	return a.Add(b.Sub(a).Scale(t))
}

// NodeBox3D holds the computed 3D world-space geometry and metadata for one visible node.
// Cards are camera-facing billboards centered at Pos with world-space size W × H.
type NodeBox3D struct {
	Node                model.Node
	Pos                 Vec3
	W, H                float32
	Depth               int // 0 = root, 1 = chapter/trunk node, 2 = section, 3+ = fork
	ChapterOrdinal      int
	HasChildren         bool
	Collapsed           bool
	DirectChildren      int
	ForkCount           int
	DirectExerciseCount int
	ExerciseCount       int
	ChapterCount        int
	MasteredCount       int
	TotalLeafCount      int
	OnActivePath        bool
	IsActive            bool
}

// Edge3D connects a parent card center to a visible child card center with a spatial cubic Bezier.
type Edge3D struct {
	FromID, ToID string
	From, To     Vec3
	Ctrl1, Ctrl2 Vec3
	OnActivePath bool
	IsFork       bool
}

// Layout3D is the complete computed 3D topology of a course learning tree.
type Layout3D struct {
	RootID     string
	Nodes      []NodeBox3D
	ByID       map[string]NodeBox3D
	Edges      []Edge3D
	ActivePath map[string]bool
	Center     Vec3
	Radius     float32
}

type subtree3DStats struct {
	forks    int
	ex       int
	chapters int
	mastered int
	leaves   int
}

// ComputeLayout3D computes the 3D exploration layout:
//   - the root sits at the origin (0, 0, 0);
//   - root children (chapters) are distributed along a tiered golden-angle dome around the root,
//     giving generous separation in X, Y and Z;
//   - sections orbit outward from their chapter in a 3D fan along the chapter's radial direction;
//   - forks branch outward from their parent along clean spatial arcs;
//   - collapsed nodes keep their own position and hide their descendants.
func ComputeLayout3D(nodes []model.Node, opts LayoutOptions) Layout3D {
	res := Layout3D{
		ByID:       make(map[string]NodeBox3D, len(nodes)),
		ActivePath: ActivePathSet(nodes, opts.ActiveNodeID),
	}
	if len(nodes) == 0 {
		return res
	}

	byID := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}

	var root model.Node
	foundRoot := false
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot {
			root = n
			foundRoot = true
			break
		}
	}
	if !foundRoot {
		root = nodes[0]
	}
	res.RootID = root.ID

	childrenMap := make(map[string][]model.Node, len(nodes))
	for _, n := range nodes {
		if n.ID == root.ID {
			continue
		}
		pid := n.ParentID
		if pid == "" || byID[pid].ID == "" || pid == n.ID {
			pid = root.ID
		}
		childrenMap[pid] = append(childrenMap[pid], n)
	}
	for pid := range childrenMap {
		sortNodes(childrenMap[pid])
	}

	stats := computeSubtreeStats3D(root.ID, byID, childrenMap, opts.ExerciseCounts)

	rootW, rootH := cardSize(root)
	rootBox := NodeBox3D{
		Node:                root,
		Pos:                 Vec3{},
		W:                   rootW,
		H:                   rootH,
		Depth:               0,
		HasChildren:         len(childrenMap[root.ID]) > 0,
		Collapsed:           opts.Collapsed[root.ID],
		DirectChildren:      len(childrenMap[root.ID]),
		ForkCount:           stats[root.ID].forks,
		DirectExerciseCount: opts.ExerciseCounts[root.ID],
		ExerciseCount:       stats[root.ID].ex,
		ChapterCount:        stats[root.ID].chapters,
		MasteredCount:       stats[root.ID].mastered,
		TotalLeafCount:      stats[root.ID].leaves,
		OnActivePath:        res.ActivePath[root.ID],
		IsActive:            opts.ActiveNodeID == root.ID,
	}
	res.Nodes = append(res.Nodes, rootBox)
	res.ByID[root.ID] = rootBox

	placeNode := func(n model.Node, pos Vec3, depth, chapterOrdinal int) NodeBox3D {
		w, h := cardSize(n)
		st := stats[n.ID]
		box := NodeBox3D{
			Node:                n,
			Pos:                 pos,
			W:                   w,
			H:                   h,
			Depth:               depth,
			ChapterOrdinal:      chapterOrdinal,
			HasChildren:         len(childrenMap[n.ID]) > 0,
			Collapsed:           opts.Collapsed[n.ID],
			DirectChildren:      len(childrenMap[n.ID]),
			ForkCount:           st.forks,
			DirectExerciseCount: opts.ExerciseCounts[n.ID],
			ExerciseCount:       st.ex,
			ChapterCount:        st.chapters,
			MasteredCount:       st.mastered,
			TotalLeafCount:      st.leaves,
			OnActivePath:        res.ActivePath[n.ID],
			IsActive:            opts.ActiveNodeID == n.ID,
		}
		res.Nodes = append(res.Nodes, box)
		res.ByID[n.ID] = box
		return box
	}

	up := Vec3{0, 1, 0}

	var placeSubtree func(n model.Node, pos, outDir Vec3, depth, chapterOrdinal int)
	placeSubtree = func(n model.Node, pos, outDir Vec3, depth, chapterOrdinal int) {
		placeNode(n, pos, depth, chapterOrdinal)
		if opts.Collapsed[n.ID] {
			return
		}
		kids := childrenMap[n.ID]
		if len(kids) == 0 {
			return
		}
		outDir = outDir.Normalize()
		if outDir.Len() < 0.5 {
			outDir = Vec3{X: 1}
		}
		// Tangent lies in the horizontal plane, perpendicular to the radial direction.
		tangent := Vec3{X: -outDir.Z, Z: outDir.X}
		k := len(kids)
		half := float32(k-1) / 2
		maxT := half
		if maxT < 1 {
			maxT = 1
		}
		baseDist, arc, lane, droop := layout3DForkStep, float32(0), layout3DForkLane, layout3DForkDroop
		if n.Kind == model.NodeKindChapter {
			baseDist, arc, lane, droop = layout3DSecBaseDist, layout3DSecArc, layout3DSecLane, layout3DSecDroop
		}
		for j, ch := range kids {
			t := float32(j) - half
			u := t / maxT
			out := baseDist + (1-u*u)*arc
			lateral := t * lane
			vertical := -u * u * droop
			childPos := pos.
				Add(outDir.Scale(out)).
				Add(tangent.Scale(lateral)).
				Add(up.Scale(vertical))
			placeSubtree(ch, childPos, outDir, depth+1, chapterOrdinal)
		}
	}

	if !opts.Collapsed[root.ID] {
		rootKids := childrenMap[root.ID]
		n := len(rootKids)
		spreadY := float32(64) + 20*float32(math.Sqrt(float64(n)))
		baseR := float32(238) + 16*float32(math.Sqrt(float64(n)))
		chapterOrd := 0
		for i, ch := range rootKids {
			var t float32
			if n > 1 {
				t = float32(i) / float32(n-1)
			} else {
				t = 0.5
			}
			y := spreadY * (1 - 2*t)
			theta := float32(i)*layout3DGoldenAngle + layout3DPhase
			r := baseR * (0.9 + 0.1*float32(i%2))
			pos := Vec3{
				X: float32(math.Cos(float64(theta))) * r,
				Y: y,
				Z: float32(math.Sin(float64(theta))) * r,
			}
			outDir := Vec3{
				X: float32(math.Cos(float64(theta))),
				Z: float32(math.Sin(float64(theta))),
			}
			ordinal := 0
			if ch.Kind == model.NodeKindChapter {
				chapterOrd++
				ordinal = chapterOrd
			}
			placeSubtree(ch, pos, outDir, 1, ordinal)
		}
	}

	// Build spatial Bezier edges between all visible parent-child pairs.
	for _, box := range res.Nodes {
		if box.Node.ID == root.ID {
			continue
		}
		pid := box.Node.ParentID
		if pid == "" || res.ByID[pid].Node.ID == "" {
			pid = root.ID
		}
		parent, ok := res.ByID[pid]
		if !ok {
			continue
		}
		res.Edges = append(res.Edges, buildEdge3D(parent, box))
	}

	res.Center, res.Radius = bounds3D(res.Nodes)
	return res
}

// buildEdge3D creates a spatial cubic Bezier from parent to child with an upward arch so edges
// lift off the cards and remain readable from any camera angle.
func buildEdge3D(parent, child NodeBox3D) Edge3D {
	chord := child.Pos.Sub(parent.Pos)
	chordLen := chord.Len()
	arch := chordLen * 0.12
	if arch < 24 {
		arch = 24
	}
	if arch > 92 {
		arch = 92
	}
	if child.Node.Kind == model.NodeKindFork {
		arch *= 1.12
	}
	up := Vec3{Y: 1}
	c1 := parent.Pos.Add(chord.Scale(0.28)).Add(up.Scale(arch))
	c2 := child.Pos.Sub(chord.Scale(0.30)).Add(up.Scale(arch * 1.25))
	return Edge3D{
		FromID:       parent.Node.ID,
		ToID:         child.Node.ID,
		From:         parent.Pos,
		To:           child.Pos,
		Ctrl1:        c1,
		Ctrl2:        c2,
		OnActivePath: parent.OnActivePath && child.OnActivePath,
		IsFork:       child.Node.Kind == model.NodeKindFork,
	}
}

func computeSubtreeStats3D(rootID string, byID map[string]model.Node, childrenMap map[string][]model.Node, exCounts map[string]int) map[string]subtree3DStats {
	out := make(map[string]subtree3DStats, len(byID))
	visited := make(map[string]bool, len(byID))
	var walk func(id string) subtree3DStats
	walk = func(id string) subtree3DStats {
		if visited[id] {
			return out[id]
		}
		visited[id] = true
		n, ok := byID[id]
		if !ok {
			return subtree3DStats{}
		}
		st := subtree3DStats{ex: exCounts[id]}
		hasSectionChild := false
		for _, ch := range childrenMap[id] {
			if ch.Kind == model.NodeKindSection {
				hasSectionChild = true
			}
			cs := walk(ch.ID)
			if ch.Kind == model.NodeKindFork {
				st.forks += 1 + cs.forks
			} else {
				st.forks += cs.forks
			}
			st.ex += cs.ex
			st.chapters += cs.chapters
			st.mastered += cs.mastered
			st.leaves += cs.leaves
		}
		if n.Kind == model.NodeKindChapter {
			st.chapters++
		}
		isLeafChapter := n.Kind == model.NodeKindChapter && !hasSectionChild
		if n.Kind == model.NodeKindSection || isLeafChapter {
			st.leaves++
			if n.LearnStatus == model.LearnStatusMastered {
				st.mastered++
			}
		}
		if st.forks < 0 {
			st.forks = 0
		}
		out[id] = st
		return st
	}
	walk(rootID)
	return out
}

func bounds3D(boxes []NodeBox3D) (Vec3, float32) {
	if len(boxes) == 0 {
		return Vec3{}, 0
	}
	minP := boxes[0].Pos
	maxP := boxes[0].Pos
	for _, b := range boxes[1:] {
		if b.Pos.X < minP.X {
			minP.X = b.Pos.X
		}
		if b.Pos.Y < minP.Y {
			minP.Y = b.Pos.Y
		}
		if b.Pos.Z < minP.Z {
			minP.Z = b.Pos.Z
		}
		if b.Pos.X > maxP.X {
			maxP.X = b.Pos.X
		}
		if b.Pos.Y > maxP.Y {
			maxP.Y = b.Pos.Y
		}
		if b.Pos.Z > maxP.Z {
			maxP.Z = b.Pos.Z
		}
	}
	center := LerpVec3(minP, maxP, 0.5)
	var radius float32
	for _, b := range boxes {
		cardHalf := float32(math.Hypot(float64(b.W), float64(b.H))) * 0.5
		if d := b.Pos.Sub(center).Len() + cardHalf; d > radius {
			radius = d
		}
	}
	if radius < 1 {
		radius = 1
	}
	return center, radius
}

// Camera3D describes an orbit camera around Target in spherical coordinates.
// Yaw rotates around the world Y axis, Pitch is the elevation angle, Dist is the camera distance.
type Camera3D struct {
	Yaw    float32
	Pitch  float32
	Dist   float32
	Target Vec3
	FOV    float32 // vertical field of view in radians
	Near   float32
}

// ClampPitch3D limits camera pitch to avoid gimbal flip.
func ClampPitch3D(pitch float32) float32 {
	if pitch < MinCameraPitch3D {
		return MinCameraPitch3D
	}
	if pitch > MaxCameraPitch3D {
		return MaxCameraPitch3D
	}
	return pitch
}

// ClampDist3D limits camera distance to the supported orbit range.
func ClampDist3D(dist float32) float32 {
	if dist < MinCameraDist3D {
		return MinCameraDist3D
	}
	if dist > MaxCameraDist3D {
		return MaxCameraDist3D
	}
	return dist
}

// NormalizeCamera3D fills defaults and clamps camera parameters.
func NormalizeCamera3D(cam Camera3D) Camera3D {
	if cam.FOV <= 0 {
		cam.FOV = DefaultFOV3D
	}
	if cam.Near <= 0 {
		cam.Near = NearPlane3D
	}
	cam.Dist = ClampDist3D(cam.Dist)
	cam.Pitch = ClampPitch3D(cam.Pitch)
	return cam
}

type cameraFrame3D struct {
	pos            Vec3
	right, up, fwd Vec3
	focal          float32
	viewW, viewH   float32
	near           float32
}

func computeCameraFrame3D(cam Camera3D, viewW, viewH float32) cameraFrame3D {
	cam = NormalizeCamera3D(cam)
	cosP := float32(math.Cos(float64(cam.Pitch)))
	sinP := float32(math.Sin(float64(cam.Pitch)))
	sinY := float32(math.Sin(float64(cam.Yaw)))
	cosY := float32(math.Cos(float64(cam.Yaw)))
	offsetDir := Vec3{X: cosP * sinY, Y: sinP, Z: cosP * cosY}
	pos := cam.Target.Add(offsetDir.Scale(cam.Dist))
	fwd := offsetDir.Scale(-1)
	right := fwd.Cross(Vec3{Y: 1}).Normalize()
	if right.Len() < 0.5 {
		right = Vec3{X: 1}
	}
	up := right.Cross(fwd).Normalize()
	focal := (viewH / 2) / float32(math.Tan(float64(cam.FOV)/2))
	return cameraFrame3D{pos: pos, right: right, up: up, fwd: fwd, focal: focal, viewW: viewW, viewH: viewH, near: cam.Near}
}

// CameraBasis3D returns the camera's right, up and forward unit vectors.
func CameraBasis3D(cam Camera3D) (right, up, fwd Vec3) {
	f := computeCameraFrame3D(cam, 1000, 600)
	return f.right, f.up, f.fwd
}

// FocalLength3D returns the perspective focal length in pixels for a view of height viewH.
func FocalLength3D(cam Camera3D, viewH float32) float32 {
	cam = NormalizeCamera3D(cam)
	if viewH <= 0 {
		viewH = 540
	}
	return (viewH / 2) / float32(math.Tan(float64(cam.FOV)/2))
}

// FitCamera3D frames the whole 3D layout inside the viewport for the given yaw and pitch.
func FitCamera3D(layout Layout3D, viewW, viewH, yaw, pitch float32) Camera3D {
	if viewW <= 0 {
		viewW = 960
	}
	if viewH <= 0 {
		viewH = 540
	}
	fov := DefaultFOV3D
	halfV := fov / 2
	aspect := viewW / viewH
	halfH := float32(math.Atan(math.Tan(float64(halfV)) * float64(aspect)))
	half := halfV
	if halfH < half {
		half = halfH
	}
	half *= 0.84 // leave breathing room for the floating toolbar and depth perspective
	if half < 0.12 {
		half = 0.12
	}
	radius := layout.Radius
	if radius < 180 {
		radius = 180
	}
	dist := radius / float32(math.Sin(float64(half)))
	return Camera3D{
		Yaw:    yaw,
		Pitch:  ClampPitch3D(pitch),
		Dist:   ClampDist3D(dist),
		Target: layout.Center,
		FOV:    fov,
		Near:   NearPlane3D,
	}
}

// ProjectPoint3D projects a world-space point into viewport coordinates (0..viewW, 0..viewH).
// It returns the screen position, view-space depth, perspective scale (pixels per world unit)
// and whether the point lies in front of the near plane.
func ProjectPoint3D(cam Camera3D, viewW, viewH float32, p Vec3) (sx, sy, depth, scale float32, ok bool) {
	f := computeCameraFrame3D(cam, viewW, viewH)
	rel := p.Sub(f.pos)
	z := rel.Dot(f.fwd)
	if z <= f.near {
		return 0, 0, z, 0, false
	}
	x := rel.Dot(f.right)
	y := rel.Dot(f.up)
	scale = f.focal / z
	sx = f.viewW/2 + x*scale
	sy = f.viewH/2 - y*scale
	return sx, sy, z, scale, true
}

// ProjectedNode is a visible node card projected into viewport coordinates.
type ProjectedNode struct {
	Box   NodeBox3D
	X, Y  float32 // projected card center
	W, H  float32 // projected card size
	Depth float32 // view-space depth (larger is farther)
	Scale float32 // perspective scale: screen pixels per world unit
	Fog   float32 // atmospheric attenuation: 0 crisp near, 1 attenuated far
}

// Rect returns the projected card rectangle.
func (p ProjectedNode) Rect() Rect {
	return Rect{X: p.X - p.W/2, Y: p.Y - p.H/2, W: p.W, H: p.H}
}

// ToggleRect returns the projected expand/collapse badge rectangle when the node has children.
func (p ProjectedNode) ToggleRect() Rect {
	if !p.Box.HasChildren {
		return Rect{}
	}
	size := ToggleSize * p.Scale
	return Rect{
		X: p.X + p.W/2 - (ToggleSize+10)*p.Scale,
		Y: p.Y - size/2,
		W: size,
		H: size,
	}
}

// ProjectedEdge is a spatial edge projected into viewport coordinates with endpoints snapping
// onto the card borders of its parent and child.
type ProjectedEdge struct {
	Edge                           Edge3D
	FromX, FromY, ToX, ToY         float32
	Ctrl1X, Ctrl1Y, Ctrl2X, Ctrl2Y float32
	Depth                          float32
	Fog                            float32
}

// Projection3D holds all projected nodes and edges for one camera frame.
// Nodes and Edges are sorted far-to-near for Painter's algorithm rendering.
type Projection3D struct {
	ViewW, ViewH float32
	Camera       Camera3D
	Nodes        []ProjectedNode
	ByID         map[string]ProjectedNode
	Edges        []ProjectedEdge
}

func fogAtDepth3D(depth, camDist, radius float32) float32 {
	if radius <= 0 {
		radius = 1
	}
	near := camDist - radius*0.55
	far := camDist + radius*0.85
	if far <= near {
		return 0
	}
	t := (depth - near) / (far - near)
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

// ProjectLayout3D projects a 3D layout through cam into viewport coordinates and sorts nodes and
// edges far-to-near (Painter's algorithm).
func ProjectLayout3D(layout Layout3D, cam Camera3D, viewW, viewH float32) Projection3D {
	cam = NormalizeCamera3D(cam)
	res := Projection3D{
		ViewW:  viewW,
		ViewH:  viewH,
		Camera: cam,
		ByID:   make(map[string]ProjectedNode, len(layout.Nodes)),
	}
	if viewW <= 0 || viewH <= 0 {
		return res
	}
	for _, box := range layout.Nodes {
		sx, sy, depth, scale, ok := ProjectPoint3D(cam, viewW, viewH, box.Pos)
		if !ok {
			continue
		}
		pn := ProjectedNode{
			Box:   box,
			X:     sx,
			Y:     sy,
			W:     box.W * scale,
			H:     box.H * scale,
			Depth: depth,
			Scale: scale,
			Fog:   fogAtDepth3D(depth, cam.Dist, layout.Radius),
		}
		res.Nodes = append(res.Nodes, pn)
		res.ByID[box.Node.ID] = pn
	}
	sort.SliceStable(res.Nodes, func(i, j int) bool {
		return res.Nodes[i].Depth > res.Nodes[j].Depth
	})

	for _, e := range layout.Edges {
		pFrom, okF := res.ByID[e.FromID]
		pTo, okT := res.ByID[e.ToID]
		if !okF || !okT {
			continue
		}
		c1x, c1y, _, _, ok1 := ProjectPoint3D(cam, viewW, viewH, e.Ctrl1)
		if !ok1 {
			c1x, c1y = lerp2(pFrom.X, pFrom.Y, pTo.X, pTo.Y, 1.0/3.0)
		}
		c2x, c2y, _, _, ok2 := ProjectPoint3D(cam, viewW, viewH, e.Ctrl2)
		if !ok2 {
			c2x, c2y = lerp2(pFrom.X, pFrom.Y, pTo.X, pTo.Y, 2.0/3.0)
		}
		fx, fy := snapRectEdge(pFrom.X, pFrom.Y, pFrom.W/2, pFrom.H/2, c1x-pFrom.X, c1y-pFrom.Y)
		tx, ty := snapRectEdge(pTo.X, pTo.Y, pTo.W/2, pTo.H/2, c2x-pTo.X, c2y-pTo.Y)
		depth := (pFrom.Depth + pTo.Depth) / 2
		res.Edges = append(res.Edges, ProjectedEdge{
			Edge:  e,
			FromX: fx, FromY: fy,
			ToX: tx, ToY: ty,
			Ctrl1X: c1x, Ctrl1Y: c1y,
			Ctrl2X: c2x, Ctrl2Y: c2y,
			Depth: depth,
			Fog:   fogAtDepth3D(depth, cam.Dist, layout.Radius),
		})
	}
	sort.SliceStable(res.Edges, func(i, j int) bool {
		return res.Edges[i].Depth > res.Edges[j].Depth
	})
	return res
}

func lerp2(x0, y0, x1, y1, t float32) (float32, float32) {
	return x0 + (x1-x0)*t, y0 + (y1-y0)*t
}

// snapRectEdge moves the anchor from a card center toward the direction (dx, dy) until it meets
// the card's bounding rectangle edge.
func snapRectEdge(cx, cy, halfW, halfH, dx, dy float32) (float32, float32) {
	if halfW < 1 {
		halfW = 1
	}
	if halfH < 1 {
		halfH = 1
	}
	if dx == 0 && dy == 0 {
		return cx, cy
	}
	tx := float32(math.MaxFloat32)
	if dx != 0 {
		ax := dx
		if ax < 0 {
			ax = -ax
		}
		tx = halfW / ax
	}
	ty := float32(math.MaxFloat32)
	if dy != 0 {
		ay := dy
		if ay < 0 {
			ay = -ay
		}
		ty = halfH / ay
	}
	t := tx
	if ty < t {
		t = ty
	}
	return cx + dx*t, cy + dy*t
}

// HitTest3D returns the front-most projected node containing viewport point (x, y).
func HitTest3D(proj Projection3D, x, y float32) (ProjectedNode, bool) {
	for i := len(proj.Nodes) - 1; i >= 0; i-- {
		if proj.Nodes[i].Rect().Contains(x, y) {
			return proj.Nodes[i], true
		}
	}
	return ProjectedNode{}, false
}

// HitTestToggle3D reports whether viewport point (x, y) hits the expand/collapse badge of the
// front-most card under it.
func HitTestToggle3D(proj Projection3D, x, y float32) (ProjectedNode, bool) {
	pn, ok := HitTest3D(proj, x, y)
	if !ok || !pn.Box.HasChildren {
		return ProjectedNode{}, false
	}
	if pn.ToggleRect().Contains(x, y) {
		return pn, true
	}
	return ProjectedNode{}, false
}
