package tree

import (
	"math"
	"sort"
	"strings"

	"forklearn/internal/model"
)

// Card geometry constants in logical canvas coordinates (DIPs).
const (
	RootWidth    float32 = 252
	RootHeight   float32 = 64
	NodeWidth    float32 = 228
	NodeHeight   float32 = 58
	ForkWidth    float32 = 212
	ForkHeight   float32 = 52
	SiblingGapX  float32 = 30
	ChapterGapX  float32 = 48
	TrunkOffsetY float32 = 96
	LevelGapY    float32 = 64
	ToggleSize   float32 = 18
)

// LayoutOptions controls visibility, active-path highlighting, and badge counts.
type LayoutOptions struct {
	ActiveNodeID   string
	Collapsed      map[string]bool
	ExerciseCounts map[string]int
}

// Rect is a simple 2D bounding box in world coordinates.
type Rect struct {
	X, Y, W, H float32
}

// Contains reports whether (x, y) lies inside r.
func (r Rect) Contains(x, y float32) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

// NodeBox holds the computed world-space geometry and metadata for one visible node.
type NodeBox struct {
	Node                model.Node
	X, Y, W, H          float32
	Wing                int // 0 = root/center, -1 = odd chapter upper wing (Y < 0), +1 = even chapter lower wing (Y > 0)
	ChapterOrdinal      int // 1-based chapter index for chapters and their descendants
	Depth               int // 0 = root, 1 = chapter, 2 = section, 3+ = fork
	HasChildren         bool
	Collapsed           bool
	DirectChildren      int
	ForkCount           int // total descendant fork nodes under this node
	DirectExerciseCount int // exercises directly attached to this node
	ExerciseCount       int // exercises on this node plus all its descendants
	OnActivePath        bool
	IsActive            bool
}

// Rect returns the card bounding box in world coordinates.
func (b NodeBox) Rect() Rect {
	return Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}
}

// Center returns the card center in world coordinates.
func (b NodeBox) Center() (float32, float32) {
	return b.X + b.W/2, b.Y + b.H/2
}

// ToggleRect returns the hit-test rectangle for the expand/collapse badge when HasChildren is true.
func (b NodeBox) ToggleRect() Rect {
	return Rect{
		X: b.X + b.W - ToggleSize - 8,
		Y: b.Y + (b.H-ToggleSize)/2,
		W: ToggleSize,
		H: ToggleSize,
	}
}

// Edge connects a parent card to a visible child card with cubic Bezier control points.
type Edge struct {
	FromID, ToID   string
	FromX, FromY   float32
	ToX, ToY       float32
	Ctrl1X, Ctrl1Y float32
	Ctrl2X, Ctrl2Y float32
	OnActivePath   bool
	IsFork         bool
}

// Bounds represents the world-space extent of all visible nodes.
type Bounds struct {
	MinX, MinY, MaxX, MaxY float32
}

// Width returns the horizontal span of Bounds.
func (b Bounds) Width() float32 {
	if b.MaxX <= b.MinX {
		return 0
	}
	return b.MaxX - b.MinX
}

// Height returns the vertical span of Bounds.
func (b Bounds) Height() float32 {
	if b.MaxY <= b.MinY {
		return 0
	}
	return b.MaxY - b.MinY
}

// Layout is the complete computed topology of a course learning tree.
type Layout struct {
	RootID     string
	Nodes      []NodeBox
	ByID       map[string]NodeBox
	Edges      []Edge
	ActivePath map[string]bool
	Bounds     Bounds
}

// ComputeLayout computes the odd-even learning tree layout:
//   - root sits at the left-center axis (center Y = 0);
//   - odd chapters (1, 3, 5, ...) branch into the upper wing (Y < 0);
//   - even chapters (2, 4, 6, ...) branch into the lower wing (Y > 0);
//   - sections and multi-level nested forks expand outward in their chapter's wing
//     with bottom-up subtree width allocation so cards never overlap.
func ComputeLayout(nodes []model.Node, opts LayoutOptions) Layout {
	res := Layout{
		ByID:       make(map[string]NodeBox, len(nodes)),
		ActivePath: ActivePathSet(nodes, opts.ActiveNodeID),
	}
	if len(nodes) == 0 {
		return res
	}

	byID := make(map[string]model.Node, len(nodes))
	childrenMap := make(map[string][]model.Node, len(nodes))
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

	// Precompute descendant fork counts and subtree exercise counts across the full tree
	// (including collapsed subtrees so badges always reflect accurate totals).
	forkCounts := make(map[string]int, len(nodes))
	exCounts := make(map[string]int, len(nodes))
	visitedStats := make(map[string]bool, len(nodes))
	var computeStats func(id string) (forks int, ex int)
	computeStats = func(id string) (int, int) {
		if visitedStats[id] {
			return forkCounts[id], exCounts[id]
		}
		visitedStats[id] = true
		directEx := opts.ExerciseCounts[id]
		totalForks := 0
		totalEx := directEx
		for _, ch := range childrenMap[id] {
			cf, ce := computeStats(ch.ID)
			if ch.Kind == model.NodeKindFork {
				totalForks += 1 + cf
			} else {
				totalForks += cf
			}
			totalEx += ce
		}
		forkCounts[id] = totalForks
		exCounts[id] = totalEx
		return totalForks, totalEx
	}
	computeStats(root.ID)

	// Measure visible subtree horizontal span bottom-up.
	subWidth := make(map[string]float32, len(nodes))
	visitedMeasure := make(map[string]bool, len(nodes))
	var measureWidth func(n model.Node) float32
	measureWidth = func(n model.Node) float32 {
		if visitedMeasure[n.ID] {
			return subWidth[n.ID]
		}
		visitedMeasure[n.ID] = true
		w, _ := cardSize(n)
		kids := childrenMap[n.ID]
		if len(kids) == 0 || opts.Collapsed[n.ID] {
			subWidth[n.ID] = w
			return w
		}
		var sum float32
		for i, ch := range kids {
			if i > 0 {
				sum += SiblingGapX
			}
			sum += measureWidth(ch)
		}
		if sum < w {
			sum = w
		}
		subWidth[n.ID] = sum
		return sum
	}

	// Place root card centered on Y = 0 at X = 0.
	rootW, rootH := cardSize(root)
	rootBox := NodeBox{
		Node:                root,
		X:                   0,
		Y:                   -rootH / 2,
		W:                   rootW,
		H:                   rootH,
		Wing:                0,
		Depth:               0,
		HasChildren:         len(childrenMap[root.ID]) > 0,
		Collapsed:           opts.Collapsed[root.ID],
		DirectChildren:      len(childrenMap[root.ID]),
		ForkCount:           forkCounts[root.ID],
		DirectExerciseCount: opts.ExerciseCounts[root.ID],
		ExerciseCount:       exCounts[root.ID],
		OnActivePath:        res.ActivePath[root.ID],
		IsActive:            opts.ActiveNodeID == root.ID,
	}
	res.Nodes = append(res.Nodes, rootBox)
	res.ByID[root.ID] = rootBox

	if !opts.Collapsed[root.ID] {
		rootKids := childrenMap[root.ID]
		// Separate direct chapters (for odd/even wing alternation) from any non-chapter direct children (e.g. root forks).
		type rootBranch struct {
			node    model.Node
			wing    int
			ordinal int
			width   float32
		}
		var oddBranches []rootBranch
		var evenBranches []rootBranch

		chapterOrd := 0
		miscOrd := 0
		for _, ch := range rootKids {
			w := measureWidth(ch)
			if ch.Kind == model.NodeKindChapter {
				chapterOrd++
				if chapterOrd%2 == 1 {
					oddBranches = append(oddBranches, rootBranch{node: ch, wing: -1, ordinal: chapterOrd, width: w})
				} else {
					evenBranches = append(evenBranches, rootBranch{node: ch, wing: 1, ordinal: chapterOrd, width: w})
				}
			} else {
				miscOrd++
				if miscOrd%2 == 1 {
					oddBranches = append(oddBranches, rootBranch{node: ch, wing: -1, ordinal: 0, width: w})
				} else {
					evenBranches = append(evenBranches, rootBranch{node: ch, wing: 1, ordinal: 0, width: w})
				}
			}
		}

		// Place recursive subtree anchored at (centerX, levelY) growing in wing direction (-1 up, +1 down).
		var placeSubtree func(n model.Node, centerX, anchorY float32, wing, chapterOrdinal, depth int)
		placeSubtree = func(n model.Node, centerX, anchorY float32, wing, chapterOrdinal, depth int) {
			w, h := cardSize(n)
			var y float32
			if wing < 0 {
				y = anchorY - h
			} else {
				y = anchorY
			}
			box := NodeBox{
				Node:                n,
				X:                   centerX - w/2,
				Y:                   y,
				W:                   w,
				H:                   h,
				Wing:                wing,
				ChapterOrdinal:      chapterOrdinal,
				Depth:               depth,
				HasChildren:         len(childrenMap[n.ID]) > 0,
				Collapsed:           opts.Collapsed[n.ID],
				DirectChildren:      len(childrenMap[n.ID]),
				ForkCount:           forkCounts[n.ID],
				DirectExerciseCount: opts.ExerciseCounts[n.ID],
				ExerciseCount:       exCounts[n.ID],
				OnActivePath:        res.ActivePath[n.ID],
				IsActive:            opts.ActiveNodeID == n.ID,
			}
			res.Nodes = append(res.Nodes, box)
			res.ByID[n.ID] = box

			kids := childrenMap[n.ID]
			if len(kids) == 0 || opts.Collapsed[n.ID] {
				return
			}

			var totalW float32
			for i, ch := range kids {
				if i > 0 {
					totalW += SiblingGapX
				}
				totalW += subWidth[ch.ID]
			}
			curX := centerX - totalW/2
			var nextAnchorY float32
			if wing < 0 {
				nextAnchorY = y - LevelGapY
			} else {
				nextAnchorY = y + h + LevelGapY
			}
			for _, ch := range kids {
				cw := subWidth[ch.ID]
				childCenterX := curX + cw/2
				placeSubtree(ch, childCenterX, nextAnchorY, wing, chapterOrdinal, depth+1)
				curX += cw + SiblingGapX
			}
		}

		// Lay out upper wing (odd chapters) and lower wing (even chapters) along X to the right of root.
		// Slight horizontal stagger on the lower wing creates an organic fishbone / mind-map rhythm.
		startX := rootW + 76
		curOddX := startX
		for _, b := range oddBranches {
			centerX := curOddX + b.width/2
			placeSubtree(b.node, centerX, -TrunkOffsetY, b.wing, b.ordinal, 1)
			curOddX += b.width + ChapterGapX
		}

		curEvenX := startX + 36
		for _, b := range evenBranches {
			centerX := curEvenX + b.width/2
			placeSubtree(b.node, centerX, TrunkOffsetY, b.wing, b.ordinal, 1)
			curEvenX += b.width + ChapterGapX
		}
	}

	// Build edges between all visible parent-child pairs.
	for _, box := range res.Nodes {
		if box.Node.ID == root.ID {
			continue
		}
		pid := box.Node.ParentID
		if pid == "" || res.ByID[pid].Node.ID == "" {
			pid = root.ID
		}
		parentBox, ok := res.ByID[pid]
		if !ok {
			continue
		}
		edge := buildEdge(parentBox, box)
		res.Edges = append(res.Edges, edge)
	}

	// Compute overall bounds.
	minX := float32(math.MaxFloat32)
	minY := float32(math.MaxFloat32)
	maxX := float32(-math.MaxFloat32)
	maxY := float32(-math.MaxFloat32)
	for _, b := range res.Nodes {
		if b.X < minX {
			minX = b.X
		}
		if b.Y < minY {
			minY = b.Y
		}
		if b.X+b.W > maxX {
			maxX = b.X + b.W
		}
		if b.Y+b.H > maxY {
			maxY = b.Y + b.H
		}
	}
	res.Bounds = Bounds{MinX: minX, MinY: minY, MaxX: maxX, MaxY: maxY}
	return res
}

func buildEdge(parent, child NodeBox) Edge {
	onPath := parent.OnActivePath && child.OnActivePath
	isFork := child.Node.Kind == model.NodeKindFork

	// Root -> direct wing branch: exits right edge of root, curves smoothly into top/bottom of chapter.
	if parent.Wing == 0 {
		fx := parent.X + parent.W
		fy := parent.Y + parent.H/2
		tx := child.X + child.W/2
		var ty float32
		if child.Wing < 0 {
			ty = child.Y + child.H
		} else {
			ty = child.Y
		}
		midX := fx + (tx-fx)*0.55
		return Edge{
			FromID:       parent.Node.ID,
			ToID:         child.Node.ID,
			FromX:        fx,
			FromY:        fy,
			ToX:          tx,
			ToY:          ty,
			Ctrl1X:       midX,
			Ctrl1Y:       fy,
			Ctrl2X:       tx,
			Ctrl2Y:       fy,
			OnActivePath: onPath,
			IsFork:       isFork,
		}
	}

	// Vertical wing expansion: exits outer edge of parent, enters inner edge of child.
	fx := parent.X + parent.W/2
	tx := child.X + child.W/2
	var fy, ty float32
	if child.Wing < 0 {
		fy = parent.Y
		ty = child.Y + child.H
	} else {
		fy = parent.Y + parent.H
		ty = child.Y
	}
	midY := (fy + ty) / 2
	return Edge{
		FromID:       parent.Node.ID,
		ToID:         child.Node.ID,
		FromX:        fx,
		FromY:        fy,
		ToX:          tx,
		ToY:          ty,
		Ctrl1X:       fx,
		Ctrl1Y:       midY,
		Ctrl2X:       tx,
		Ctrl2Y:       midY,
		OnActivePath: onPath,
		IsFork:       isFork,
	}
}

// cardSize returns the card width/height for a node. Width grows with the title so
// chapter and branch names are not needlessly truncated, up to a readable maximum.
func cardSize(n model.Node) (float32, float32) {
	var base, maxW, h float32
	switch n.Kind {
	case model.NodeKindRoot:
		base, maxW, h = RootWidth, 520, RootHeight
	case model.NodeKindFork:
		base, maxW, h = ForkWidth, 460, ForkHeight
	default:
		base, maxW, h = NodeWidth, 460, NodeHeight
	}
	title := strings.ReplaceAll(n.Title, "[待整理]", "")
	w := titleWidthFloat(title) + 56 // dot + paddings + toggle reserve
	if w < base {
		w = base
	}
	if w > maxW {
		w = maxW
	}
	return w, h
}

// titleWidthFloat estimates the rendered width of a single-line title at 13.5px.
func titleWidthFloat(title string) float32 {
	var w float32
	for _, r := range title {
		if r >= 0x2E80 {
			w += 14.2
		} else {
			w += 7.4
		}
	}
	return w
}

func sortNodes(nodes []model.Node) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].OrderIndex != nodes[j].OrderIndex {
			return nodes[i].OrderIndex < nodes[j].OrderIndex
		}
		if nodes[i].CreatedAt != nodes[j].CreatedAt {
			return nodes[i].CreatedAt < nodes[j].CreatedAt
		}
		return nodes[i].ID < nodes[j].ID
	})
}

// ResolveTrunkAncestorID returns the nearest non-fork trunk ancestor ID for a new child of parentID.
// If parentID itself is a trunk node (root/chapter/section), it returns parentID.
// If parentID is a fork (at any nesting depth), it walks parent_id upward until reaching a non-fork node.
func ResolveTrunkAncestorID(nodes []model.Node, parentID string) string {
	byID := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	seen := make(map[string]bool)
	curr := parentID
	for curr != "" && !seen[curr] {
		seen[curr] = true
		n, ok := byID[curr]
		if !ok {
			return ""
		}
		if n.Kind != model.NodeKindFork {
			return n.ID
		}
		if n.TrunkAncestorID != "" {
			if cand, ok := byID[n.TrunkAncestorID]; ok && cand.Kind != model.NodeKindFork {
				return cand.ID
			}
		}
		curr = n.ParentID
	}
	return ""
}

// ActivePathSet returns the set of node IDs from activeID up to the root node.
func ActivePathSet(nodes []model.Node, activeID string) map[string]bool {
	out := make(map[string]bool)
	if activeID == "" {
		return out
	}
	byID := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	curr := activeID
	for curr != "" && !out[curr] {
		n, ok := byID[curr]
		if !ok {
			break
		}
		out[curr] = true
		curr = n.ParentID
	}
	return out
}

// CollectSubtreeIDs returns rootID and all of its descendant node IDs.
func CollectSubtreeIDs(nodes []model.Node, rootID string) []string {
	if rootID == "" {
		return nil
	}
	children := make(map[string][]string, len(nodes))
	exists := false
	for _, n := range nodes {
		if n.ID == rootID {
			exists = true
		}
		if n.ParentID != "" {
			children[n.ParentID] = append(children[n.ParentID], n.ID)
		}
	}
	if !exists {
		return nil
	}
	out := []string{rootID}
	seen := map[string]bool{rootID: true}
	for i := 0; i < len(out); i++ {
		for _, ch := range children[out[i]] {
			if !seen[ch] {
				seen[ch] = true
				out = append(out, ch)
			}
		}
	}
	return out
}

// HitTest finds the topmost visible NodeBox containing (worldX, worldY).
func HitTest(layout Layout, worldX, worldY float32) (NodeBox, bool) {
	for i := len(layout.Nodes) - 1; i >= 0; i-- {
		if layout.Nodes[i].Rect().Contains(worldX, worldY) {
			return layout.Nodes[i], true
		}
	}
	return NodeBox{}, false
}

// HitTestToggle reports whether (worldX, worldY) hits the collapse/expand badge of box.
func HitTestToggle(box NodeBox, worldX, worldY float32) bool {
	if !box.HasChildren {
		return false
	}
	return box.ToggleRect().Contains(worldX, worldY)
}

// OutlineRow represents a flattened hierarchical row for the study-view outline sidebar.
type OutlineRow struct {
	Node  model.Node
	Depth int
}

// BuildOutlineOrder returns nodes in pre-order DFS traversal with exact nesting depths
// so multi-level nested forks appear directly beneath their parent nodes.
func BuildOutlineOrder(nodes []model.Node) []OutlineRow {
	if len(nodes) == 0 {
		return nil
	}
	byID := make(map[string]model.Node, len(nodes))
	children := make(map[string][]model.Node, len(nodes))
	var roots []model.Node
	for _, n := range nodes {
		byID[n.ID] = n
	}
	for _, n := range nodes {
		if n.ParentID == "" || byID[n.ParentID].ID == "" || n.ParentID == n.ID {
			roots = append(roots, n)
		} else {
			children[n.ParentID] = append(children[n.ParentID], n)
		}
	}
	sortNodes(roots)
	for pid := range children {
		sortNodes(children[pid])
	}

	out := make([]OutlineRow, 0, len(nodes))
	seen := make(map[string]bool, len(nodes))
	var walk func(n model.Node, depth int)
	walk = func(n model.Node, depth int) {
		if seen[n.ID] {
			return
		}
		seen[n.ID] = true
		out = append(out, OutlineRow{Node: n, Depth: depth})
		for _, ch := range children[n.ID] {
			walk(ch, depth+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	// Safety pass for any disconnected cycles.
	for _, n := range nodes {
		if !seen[n.ID] {
			walk(n, 0)
		}
	}
	return out
}
