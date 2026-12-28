package tree

import (
	"math"
	"sort"
	"strings"

	"forklearn/internal/model"
)

// Card geometry constants in logical canvas coordinates (DIPs).
const (
	RootWidth     float32 = 268
	RootHeight    float32 = 78
	ChapterWidth  float32 = 248
	ChapterHeight float32 = 76
	SectionWidth  float32 = 232
	SectionHeight float32 = 66
	NodeWidth     float32 = SectionWidth
	NodeHeight    float32 = SectionHeight
	ForkWidth     float32 = 220
	ForkHeight    float32 = 62
	ToggleSize    float32 = 24

	// Vertical central spine layout metrics.
	SpineGapX          float32 = 88 // distance from the central spine to a chapter's inner edge
	BranchIndentX      float32 = 64 // outward step for each deeper section / fork level
	ChapterBandGapY    float32 = 76 // vertical gap between chapter subtree bands
	ChapterAttachLeadY float32 = 26 // branch attach point sits this far above its chapter band
	BranchGapY         float32 = 26 // parent bottom to first child top
	SiblingGapY        float32 = 14 // gap between sibling subtree bands
	SpineTailY         float32 = 28 // spine extends this far past the last branch point
	SpineMinTailY      float32 = 24 // minimum spine tail when there are no branches

	// Horizontal central spine layout metrics (left-to-right spine with chapters
	// branching alternately upward and downward).
	HSpineGapY          float32 = 72 // distance from the horizontal spine to a chapter's inner edge
	HBranchIndentY      float32 = 56 // outward vertical step for each deeper section / fork level
	HChapterBandGapX    float32 = 80 // horizontal gap between chapter subtree bands
	HChapterAttachLeadX float32 = 26 // spine branch point sits this far left of its chapter band
	HBranchGapX         float32 = 46 // parent right edge to first child left edge
	HSiblingGapX        float32 = 38 // horizontal gap between sibling subtree bands
	HSpineTailX         float32 = 32 // spine extends this far past the last branch point
	HSpineMinTailX      float32 = 26 // minimum spine tail when there are no branches
)

// TreeOrientation selects the direction the central learning-tree spine runs.
type TreeOrientation string

const (
	// OrientationHorizontal lays the spine left-to-right with chapters branching
	// alternately upward and downward (best for wide desktop monitors).
	OrientationHorizontal TreeOrientation = "horizontal"
	// OrientationVertical lays the spine top-to-bottom with chapters branching
	// alternately left and right (best for portrait phone screens).
	OrientationVertical TreeOrientation = "vertical"
)

// NormalizeOrientation resolves empty or unknown orientations to the default
// horizontal layout so wide screens are utilized by default.
func NormalizeOrientation(o TreeOrientation) TreeOrientation {
	if o == OrientationVertical {
		return OrientationVertical
	}
	return OrientationHorizontal
}

// LayoutOptions controls visibility, orientation, active-path highlighting, and badge counts.
type LayoutOptions struct {
	ActiveNodeID   string
	Collapsed      map[string]bool
	ExerciseCounts map[string]int
	Orientation    TreeOrientation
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
	Wing                int // 0 = root/spine, +1 = right of the spine, -1 = left of the spine
	ChapterOrdinal      int // 1-based chapter index for chapters and their descendants
	Depth               int // 0 = root, 1 = chapter, 2 = section, 3+ = fork
	HasChildren         bool
	Collapsed           bool
	DirectChildren      int
	ForkCount           int // total descendant fork nodes under this node
	DirectExerciseCount int // exercises directly attached to this node
	ExerciseCount       int // exercises on this node plus all its descendants
	ChapterCount        int // chapter nodes in this subtree (including this node when it is a chapter)
	MasteredCount       int // mastered learning units (sections / leaf chapters) in this subtree
	TotalLeafCount      int // learning units (sections / leaf chapters) in this subtree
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
		X: b.X + b.W - ToggleSize - 10,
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

// Trunk describes the continuous central spine running outward from the root.
// For horizontal layouts Start/End lie on Y = 0 and extend rightward; for
// vertical layouts they lie on X = 0 and extend downward.
type Trunk struct {
	StartX, StartY         float32 // spine origin at the root card's outer edge
	EndX, EndY             float32 // spine far end, just past the last branch point
	ActiveEndX, ActiveEndY float32 // accent highlight reaches the active chapter's branch point
	Horizontal             bool
}

// Layout is the complete computed topology of a course learning tree.
type Layout struct {
	RootID      string
	Orientation TreeOrientation
	Nodes       []NodeBox
	ByID        map[string]NodeBox
	Edges       []Edge
	ActivePath  map[string]bool
	Bounds      Bounds
	Trunk       Trunk
}

// ComputeLayout computes the central-spine learning tree layout in the requested
// orientation (defaulting to horizontal):
//
// Horizontal (default):
//   - root sits at the left-center (X = 0, center Y = 0);
//   - a continuous horizontal trunk spine runs right along Y = 0 from the root;
//   - odd chapters (1, 3, 5, ...) branch upward (Wing = -1, Y < 0);
//   - even chapters (2, 4, 6, ...) branch downward (Wing = +1, Y > 0);
//   - chapters sit left-to-right along the spine and their sections / nested forks
//     cascade rightward and outward in the chapter's wing with bottom-up subtree width
//     allocation so cards never overlap, whether collapsed or fully expanded.
//
// Vertical:
//   - root sits centered at the top (center X = 0, top Y = 0);
//   - a continuous vertical trunk spine runs down along X = 0 from the root bottom;
//   - odd chapters branch right (Wing = +1, X > 0), even chapters branch left (Wing = -1);
//   - sections / forks cascade downward and outward on the same wing side with bottom-up
//     subtree height allocation so cards never overlap.
func ComputeLayout(nodes []model.Node, opts LayoutOptions) Layout {
	orientation := NormalizeOrientation(opts.Orientation)
	res := Layout{
		Orientation: orientation,
		ByID:        make(map[string]NodeBox, len(nodes)),
		ActivePath:  ActivePathSet(nodes, opts.ActiveNodeID),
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

	// Precompute descendant fork counts, exercise counts, chapter counts, and learning-unit
	// progress across the full tree (including collapsed subtrees so badges always reflect
	// accurate totals and cards show meaningful progress while chapters are collapsed).
	forkCounts := make(map[string]int, len(nodes))
	exCounts := make(map[string]int, len(nodes))
	chapterCounts := make(map[string]int, len(nodes))
	masteredCounts := make(map[string]int, len(nodes))
	leafCounts := make(map[string]int, len(nodes))
	visitedStats := make(map[string]bool, len(nodes))
	type subtreeStats struct {
		forks, ex, chapters, mastered, leaves int
	}
	var computeStats func(id string) subtreeStats
	computeStats = func(id string) subtreeStats {
		if visitedStats[id] {
			return subtreeStats{
				forks:    forkCounts[id],
				ex:       exCounts[id],
				chapters: chapterCounts[id],
				mastered: masteredCounts[id],
				leaves:   leafCounts[id],
			}
		}
		visitedStats[id] = true
		n, ok := byID[id]
		if !ok {
			return subtreeStats{}
		}
		directEx := opts.ExerciseCounts[id]
		st := subtreeStats{ex: directEx}
		hasSectionChild := false
		for _, ch := range childrenMap[id] {
			if ch.Kind == model.NodeKindSection {
				hasSectionChild = true
			}
			cs := computeStats(ch.ID)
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
		// Learning units are sections and leaf chapters (chapters without child sections).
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
		forkCounts[id] = st.forks
		exCounts[id] = st.ex
		chapterCounts[id] = st.chapters
		masteredCounts[id] = st.mastered
		leafCounts[id] = st.leaves
		return st
	}
	computeStats(root.ID)

	makeBox := func(n model.Node, x, y, w, h float32, wing, chapterOrdinal, depth int) NodeBox {
		return NodeBox{
			Node:                n,
			X:                   x,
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
			ChapterCount:        chapterCounts[n.ID],
			MasteredCount:       masteredCounts[n.ID],
			TotalLeafCount:      leafCounts[n.ID],
			OnActivePath:        res.ActivePath[n.ID],
			IsActive:            opts.ActiveNodeID == n.ID,
		}
	}

	rootW, rootH := cardSize(root)
	branchAttach := make(map[string]float32)
	activeBranchSet := false

	if orientation == OrientationHorizontal {
		// Horizontal central spine: measure visible subtree width bottom-up so
		// chapters to the right shift cleanly when earlier subtrees expand.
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
			total := w + HBranchGapX
			for i, ch := range kids {
				if i > 0 {
					total += HSiblingGapX
				}
				total += measureWidth(ch)
			}
			subWidth[n.ID] = total
			return total
		}

		// Place root card at the left-center (X = 0, center Y = 0).
		rootBox := makeBox(root, 0, -rootH/2, rootW, rootH, 0, 0, 0)
		res.Nodes = append(res.Nodes, rootBox)
		res.ByID[root.ID] = rootBox

		trunkStartX := rootBox.X + rootBox.W
		trunkEndX := trunkStartX + HSpineMinTailX
		trunkActiveX := trunkStartX

		if !opts.Collapsed[root.ID] {
			rootKids := childrenMap[root.ID]
			chapterOrd := 0
			miscOrd := 0
			bandLeft := trunkStartX + HChapterBandGapX
			lastAttachX := trunkStartX

			// Place a branch subtree cascading rightward and outward in its wing
			// (upward for the upper wing, downward for the lower wing).
			var placeSubtree func(n model.Node, wing, chapterOrdinal, depth int, leftX float32)
			placeSubtree = func(n model.Node, wing, chapterOrdinal, depth int, leftX float32) {
				w, h := cardSize(n)
				offset := HSpineGapY + float32(depth-1)*HBranchIndentY
				var y float32
				if wing < 0 {
					y = -offset - h
				} else {
					y = offset
				}
				box := makeBox(n, leftX, y, w, h, wing, chapterOrdinal, depth)
				res.Nodes = append(res.Nodes, box)
				res.ByID[n.ID] = box

				kids := childrenMap[n.ID]
				if len(kids) == 0 || opts.Collapsed[n.ID] {
					return
				}
				childLeft := leftX + w + HBranchGapX
				for _, ch := range kids {
					placeSubtree(ch, wing, chapterOrdinal, depth+1, childLeft)
					childLeft += measureWidth(ch) + HSiblingGapX
				}
			}

			for _, ch := range rootKids {
				// Odd chapters branch upward (-1), even chapters downward (+1).
				wing := -1
				ordinal := 0
				if ch.Kind == model.NodeKindChapter {
					chapterOrd++
					ordinal = chapterOrd
					if chapterOrd%2 == 0 {
						wing = 1
					}
				} else {
					miscOrd++
					if miscOrd%2 == 0 {
						wing = 1
					}
				}
				attachX := bandLeft - HChapterAttachLeadX
				if attachX < lastAttachX+16 {
					attachX = lastAttachX + 16
				}
				branchAttach[ch.ID] = attachX
				lastAttachX = attachX
				if !activeBranchSet && res.ActivePath[ch.ID] {
					trunkActiveX = attachX
					activeBranchSet = true
				}
				placeSubtree(ch, wing, ordinal, 1, bandLeft)
				bandLeft += measureWidth(ch) + HChapterBandGapX
			}
			if len(rootKids) > 0 {
				trunkEndX = lastAttachX + HSpineTailX
			}
		}
		res.Trunk = Trunk{
			StartX:     trunkStartX,
			StartY:     0,
			EndX:       trunkEndX,
			EndY:       0,
			ActiveEndX: trunkActiveX,
			ActiveEndY: 0,
			Horizontal: true,
		}
	} else {
		// Vertical central spine: measure visible subtree height bottom-up so
		// lower chapters shift down cleanly when expanded.
		subHeight := make(map[string]float32, len(nodes))
		visitedMeasure := make(map[string]bool, len(nodes))
		var measureHeight func(n model.Node) float32
		measureHeight = func(n model.Node) float32 {
			if visitedMeasure[n.ID] {
				return subHeight[n.ID]
			}
			visitedMeasure[n.ID] = true
			_, h := cardSize(n)
			kids := childrenMap[n.ID]
			if len(kids) == 0 || opts.Collapsed[n.ID] {
				subHeight[n.ID] = h
				return h
			}
			total := h + BranchGapY
			for i, ch := range kids {
				if i > 0 {
					total += SiblingGapY
				}
				total += measureHeight(ch)
			}
			subHeight[n.ID] = total
			return total
		}

		// Place root card centered at the top (center X = 0, top Y = 0).
		rootBox := makeBox(root, -rootW/2, 0, rootW, rootH, 0, 0, 0)
		res.Nodes = append(res.Nodes, rootBox)
		res.ByID[root.ID] = rootBox

		trunkTop := rootBox.Y + rootBox.H
		trunkBottom := trunkTop + SpineMinTailY
		trunkActiveTo := trunkTop

		if !opts.Collapsed[root.ID] {
			rootKids := childrenMap[root.ID]
			chapterOrd := 0
			miscOrd := 0
			bandTop := trunkTop + ChapterBandGapY
			lastAttachY := trunkTop

			// Place a branch subtree cascading downward and outward on its wing side.
			var placeSubtree func(n model.Node, wing, chapterOrdinal, depth int, topY float32)
			placeSubtree = func(n model.Node, wing, chapterOrdinal, depth int, topY float32) {
				w, h := cardSize(n)
				offset := SpineGapX + float32(depth-1)*BranchIndentX
				var x float32
				if wing > 0 {
					x = offset
				} else {
					x = -offset - w
				}
				box := makeBox(n, x, topY, w, h, wing, chapterOrdinal, depth)
				res.Nodes = append(res.Nodes, box)
				res.ByID[n.ID] = box

				kids := childrenMap[n.ID]
				if len(kids) == 0 || opts.Collapsed[n.ID] {
					return
				}
				childTop := topY + h + BranchGapY
				for _, ch := range kids {
					placeSubtree(ch, wing, chapterOrdinal, depth+1, childTop)
					childTop += measureHeight(ch) + SiblingGapY
				}
			}

			for _, ch := range rootKids {
				wing := 1
				ordinal := 0
				if ch.Kind == model.NodeKindChapter {
					chapterOrd++
					ordinal = chapterOrd
					if chapterOrd%2 == 0 {
						wing = -1
					}
				} else {
					miscOrd++
					if miscOrd%2 == 0 {
						wing = -1
					}
				}
				attachY := bandTop - ChapterAttachLeadY
				if attachY < lastAttachY+16 {
					attachY = lastAttachY + 16
				}
				branchAttach[ch.ID] = attachY
				lastAttachY = attachY
				if !activeBranchSet && res.ActivePath[ch.ID] {
					trunkActiveTo = attachY
					activeBranchSet = true
				}
				placeSubtree(ch, wing, ordinal, 1, bandTop)
				bandTop += measureHeight(ch) + ChapterBandGapY
			}
			if len(rootKids) > 0 {
				trunkBottom = lastAttachY + SpineTailY
			}
		}
		res.Trunk = Trunk{
			StartX:     0,
			StartY:     trunkTop,
			EndX:       0,
			EndY:       trunkBottom,
			ActiveEndX: 0,
			ActiveEndY: trunkActiveTo,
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
		edge := buildEdge(parentBox, box, branchAttach[box.Node.ID], orientation)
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

func buildEdge(parent, child NodeBox, spineAttach float32, orientation TreeOrientation) Edge {
	onPath := parent.OnActivePath && child.OnActivePath
	isFork := child.Node.Kind == model.NodeKindFork

	if orientation == OrientationVertical {
		// Root -> chapter branch: leaves the central vertical spine at (0, attachY)
		// and curves outward/downward into the chapter card's inner edge.
		if parent.Wing == 0 {
			fx := float32(0)
			fy := spineAttach
			var tx float32
			if child.Wing > 0 {
				tx = child.X
			} else {
				tx = child.X + child.W
			}
			ty := child.Y + child.H*0.42
			dx := tx - fx
			dy := ty - fy
			return Edge{
				FromID:       parent.Node.ID,
				ToID:         child.Node.ID,
				FromX:        fx,
				FromY:        fy,
				ToX:          tx,
				ToY:          ty,
				Ctrl1X:       fx,
				Ctrl1Y:       fy + dy*0.55,
				Ctrl2X:       fx + dx*0.65,
				Ctrl2Y:       ty,
				OnActivePath: onPath,
				IsFork:       isFork,
			}
		}

		// Parent -> section/fork branch: cascades downward and outward on the same wing side.
		dir := float32(1)
		if child.Wing < 0 {
			dir = -1
		}
		var fx, tx float32
		if dir > 0 {
			fx = parent.X + 26
			tx = child.X + 26
		} else {
			fx = parent.X + parent.W - 26
			tx = child.X + child.W - 26
		}
		fy := parent.Y + parent.H
		ty := child.Y
		dx := tx - fx
		dy := ty - fy
		return Edge{
			FromID:       parent.Node.ID,
			ToID:         child.Node.ID,
			FromX:        fx,
			FromY:        fy,
			ToX:          tx,
			ToY:          ty,
			Ctrl1X:       fx + dx*0.15,
			Ctrl1Y:       fy + dy*0.45,
			Ctrl2X:       tx - dx*0.05,
			Ctrl2Y:       ty - dy*0.45,
			OnActivePath: onPath,
			IsFork:       isFork,
		}
	}

	// Horizontal orientation.
	// Root -> chapter branch: leaves the horizontal spine at (attachX, 0) and
	// curves rightward/outward into the chapter card's inner edge (bottom for the
	// upper wing, top for the lower wing).
	if parent.Wing == 0 {
		fx := spineAttach
		fy := float32(0)
		tx := child.X + child.W*0.42
		ty := child.Y
		if child.Wing < 0 {
			ty = child.Y + child.H
		}
		dx := tx - fx
		dy := ty - fy
		return Edge{
			FromID:       parent.Node.ID,
			ToID:         child.Node.ID,
			FromX:        fx,
			FromY:        fy,
			ToX:          tx,
			ToY:          ty,
			Ctrl1X:       fx + dx*0.55,
			Ctrl1Y:       fy,
			Ctrl2X:       tx,
			Ctrl2Y:       fy + dy*0.65,
			OnActivePath: onPath,
			IsFork:       isFork,
		}
	}

	// Parent -> section/fork branch: cascades rightward and outward in the same wing.
	fy := parent.Y + 26
	ty := child.Y + 26
	if child.Wing < 0 {
		fy = parent.Y + parent.H - 26
		ty = child.Y + child.H - 26
	}
	fx := parent.X + parent.W
	tx := child.X
	dx := tx - fx
	dy := ty - fy
	return Edge{
		FromID:       parent.Node.ID,
		ToID:         child.Node.ID,
		FromX:        fx,
		FromY:        fy,
		ToX:          tx,
		ToY:          ty,
		Ctrl1X:       fx + dx*0.45,
		Ctrl1Y:       fy + dy*0.15,
		Ctrl2X:       tx - dx*0.45,
		Ctrl2Y:       ty - dy*0.05,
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
		base, maxW, h = RootWidth, 540, RootHeight
	case model.NodeKindChapter:
		base, maxW, h = ChapterWidth, 480, ChapterHeight
	case model.NodeKindFork:
		base, maxW, h = ForkWidth, 460, ForkHeight
	default:
		base, maxW, h = SectionWidth, 460, SectionHeight
	}
	title := strings.ReplaceAll(n.Title, "[待整理]", "")
	w := titleWidthFloat(title) + 76 // meta dot + paddings + toggle reserve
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
	Node           model.Node
	Depth          int
	HasChildren    bool
	DirectChildren int
	Collapsed      bool
}

// DefaultCollapsedChapters returns the default collapse state for a course learning tree:
// every chapter that has at least one child (section or fork) starts collapsed while the
// root stays expanded so the course root and its chapter nodes are immediately visible.
func DefaultCollapsedChapters(nodes []model.Node) map[string]bool {
	out := make(map[string]bool)
	if len(nodes) == 0 {
		return out
	}
	hasChild := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		if n.ParentID != "" && n.ParentID != n.ID {
			hasChild[n.ParentID] = true
		}
	}
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter && hasChild[n.ID] {
			out[n.ID] = true
		}
	}
	return out
}

// ExpandAncestorsOf returns a copy of collapsed with every ancestor of nodeID expanded.
// It returns the original map and false when no ancestor was collapsed.
func ExpandAncestorsOf(nodes []model.Node, collapsed map[string]bool, nodeID string) (map[string]bool, bool) {
	if nodeID == "" || len(collapsed) == 0 {
		return collapsed, false
	}
	byID := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	var next map[string]bool
	seen := make(map[string]bool)
	cur := nodeID
	for cur != "" && !seen[cur] {
		seen[cur] = true
		n, ok := byID[cur]
		if !ok {
			break
		}
		pid := n.ParentID
		if pid == "" || pid == n.ID {
			break
		}
		if collapsed[pid] {
			if next == nil {
				next = make(map[string]bool, len(collapsed))
				for k, v := range collapsed {
					if v {
						next[k] = true
					}
				}
			}
			delete(next, pid)
		}
		cur = pid
	}
	if next == nil {
		return collapsed, false
	}
	return next, true
}

// HasCollapsedCollapsibleNodes reports whether collapsed currently hides the children
// of at least one node that actually has children.
func HasCollapsedCollapsibleNodes(nodes []model.Node, collapsed map[string]bool) bool {
	if len(collapsed) == 0 {
		return false
	}
	hasChild := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		if n.ParentID != "" && n.ParentID != n.ID {
			hasChild[n.ParentID] = true
		}
	}
	for id, isCollapsed := range collapsed {
		if isCollapsed && hasChild[id] {
			return true
		}
	}
	return false
}

// BuildVisibleOutlineOrder returns the pre-order outline rows with descendants of
// collapsed nodes filtered out. Collapsed flags are filled on rows with children.
func BuildVisibleOutlineOrder(nodes []model.Node, collapsed map[string]bool) []OutlineRow {
	rows := BuildOutlineOrder(nodes)
	if len(rows) == 0 {
		return rows
	}
	out := make([]OutlineRow, 0, len(rows))
	hiddenBelow := -1
	for _, row := range rows {
		if hiddenBelow >= 0 {
			if row.Depth > hiddenBelow {
				continue
			}
			hiddenBelow = -1
		}
		if row.HasChildren && collapsed[row.Node.ID] {
			row.Collapsed = true
			hiddenBelow = row.Depth
		}
		out = append(out, row)
	}
	return out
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
		out = append(out, OutlineRow{
			Node:           n,
			Depth:          depth,
			HasChildren:    len(children[n.ID]) > 0,
			DirectChildren: len(children[n.ID]),
		})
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
