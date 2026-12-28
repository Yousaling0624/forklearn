package tree

import (
	"math"
	"sort"

	"forklearn/internal/model"
)

// Compact 3D-only card sizes (world units are logical DIPs). The 2D layout keeps its own
// larger cards; the 3D exploration scene uses slimmer pill-like cards so dense trees stay
// legible without giant foreground banners.
const (
	RootWidth3D     float32 = 184
	RootHeight3D    float32 = 48
	ChapterWidth3D  float32 = 168
	ChapterHeight3D float32 = 44
	SectionWidth3D  float32 = 144
	SectionHeight3D float32 = 34
	ForkWidth3D     float32 = 140
	ForkHeight3D    float32 = 32
	ToggleSize3D    float32 = 18
)

// Perspective visual-scale clamp: relative to the perspective scale at the camera target
// depth (cam.Dist). Near cards never explode past 1.18x and far cards never shrink below
// 0.62x of their base size at a given zoom.
const (
	ScaleRelMin3D float32 = 0.64
	ScaleRelMax3D float32 = 1.08
)

// 3D layout tuning constants (world units are logical DIPs).
const (
	layout3DChapterRingCollapsed float32 = 330
	layout3DChapterRingMinExpand float32 = 460
	layout3DChapterRingMaxExpand float32 = 480

	layout3DSectionTiers    int     = 4
	layout3DSectionTierBase float32 = 192
	layout3DSectionTierStep float32 = 168
	layout3DSectionPitch    float32 = 168

	layout3DSectorGap    float32 = 0.16
	layout3DSectorUsable float32 = 0.86
	layout3DSectorMin    float32 = 0.5

	// Fork terrace: forks sit on dedicated rows beyond the outer section tier, with each
	// nested fork level stepping radially outward by layout3DForkStep.
	layout3DForkStep       float32 = 168
	layout3DForkNestedStep float32 = 104
	layout3DForkLane       float32 = 150
	layout3DForkDroop      float32 = 16

	// Perspective camera defaults: elevated 3/4 isometric-like view.
	DefaultFOV3D         float32 = 0.82 // vertical field of view in radians (~47°)
	NearPlane3D          float32 = 12
	MinCameraDist3D      float32 = 190
	MaxCameraDist3D      float32 = 5600
	MinCameraPitch3D     float32 = -1.15
	MaxCameraPitch3D     float32 = 1.15
	DefaultCameraYaw3D   float32 = -0.38 // ~ -22°
	DefaultCameraPitch3D float32 = 0.58  // ~ 33°
	defaultCameraDist3D  float32 = 1200

	// MaxFitVisualScale3D caps how much the default fit may enlarge cards for tiny trees.
	MaxFitVisualScale3D float32 = 1.05

	// Relative zoom bounds shown in the toolbar and enforced on wheel / buttons / pinch.
	ZoomPercentMin3D = 40
	ZoomPercentMax3D = 220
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

// CardSize3D returns the compact 3D card dimensions for a node kind.
func CardSize3D(kind model.NodeKind) (float32, float32) {
	switch kind {
	case model.NodeKindRoot:
		return RootWidth3D, RootHeight3D
	case model.NodeKindChapter:
		return ChapterWidth3D, ChapterHeight3D
	case model.NodeKindFork:
		return ForkWidth3D, ForkHeight3D
	default:
		return SectionWidth3D, SectionHeight3D
	}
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

type chapterPlan3D struct {
	node        model.Node
	weight      int
	need        float32
	sector      float32
	center      float32
	pos         Vec3
	forks       []forkPlan3D
	levelCounts []int
}

// forkPlan3D describes one visible fork waiting to be placed on the chapter's fork terrace.
type forkPlan3D struct {
	node      model.Node
	level     int    // 1 = fork child of a section, 2 = nested fork, ...
	parentKey string // "" when parentKey is a section; otherwise the parent fork ID
	sectionID string // nearest section ancestor
}

// tierDistance3D returns the radial distance from the chapter center for a section tier.
func tierDistance3D(tier int, scale float32) float32 {
	return (layout3DSectionTierBase + float32(tier)*layout3DSectionTierStep) * scale
}

func tierYOffset3D(tier int) float32 {
	return float32(tier)*10 - 6
}

// tierCapacity3D returns how many cards fit on one tier arc of half-angle phiMax while
// keeping adjacent cards at least layout3DSectionPitch world units apart along the arc.
func tierCapacity3D(dist, phiMax float32) int {
	if dist <= 1 || phiMax <= 0 {
		return 1
	}
	ratio := layout3DSectionPitch / (2 * dist)
	if ratio >= 1 {
		return 1
	}
	step := float32(math.Asin(float64(ratio)))
	c := int(math.Floor(float64(phiMax/step))) + 1
	if c < 1 {
		c = 1
	}
	return c
}

// sectionTierCounts3D distributes n section cards across the concentric tiers for an arc
// half-angle phiMax, filling inner tiers first and spilling outward.
func sectionTierCounts3D(n int, phiMax, tierScale float32) []int {
	counts := make([]int, layout3DSectionTiers)
	rem := n
	for k := 0; k < layout3DSectionTiers && rem > 0; k++ {
		c := tierCapacity3D(tierDistance3D(k, tierScale), phiMax)
		if c > rem {
			c = rem
		}
		counts[k] = c
		rem -= c
	}
	if rem > 0 {
		counts[layout3DSectionTiers-1] += rem
	}
	return counts
}

// forkTierDistance3D returns the radial distance from the chapter center for a fork terrace
// row (1-based). Row 1 sits one layout3DSectionTierStep beyond the outermost section tier.
func forkTierDistance3D(level int, scale float32) float32 {
	row := layout3DSectionTiers + level - 1
	return (layout3DSectionTierBase + float32(row)*layout3DSectionTierStep) * scale
}

// requiredSector3D returns the smallest angular sector (radians) that gives nSections section
// cards comfortable tier capacity and holds levelCounts[level-1] forks on each fork terrace
// row at the given tier scale.
func requiredSector3D(nSections int, levelCounts []int, tierScale float32) float32 {
	hasForks := false
	for _, c := range levelCounts {
		if c > 0 {
			hasForks = true
			break
		}
	}
	if nSections <= 0 && !hasForks {
		return 0
	}
	feasible := func(phiMax float32) bool {
		secCap := 0
		for k := 0; k < layout3DSectionTiers; k++ {
			secCap += tierCapacity3D(tierDistance3D(k, tierScale), phiMax)
		}
		if secCap < nSections {
			return false
		}
		for i, c := range levelCounts {
			if c <= 0 {
				continue
			}
			if tierCapacity3D(forkTierDistance3D(i+1, tierScale), phiMax) < c {
				return false
			}
		}
		return true
	}
	lo, hi := float32(0), float32(math.Pi*0.6)
	if !feasible(hi) {
		// Extremely wide chapter: let the solver grow tier distances; return the max span.
		return hi / (0.5 * layout3DSectorUsable)
	}
	for i := 0; i < 28; i++ {
		mid := (lo + hi) / 2
		if feasible(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi / (0.5 * layout3DSectorUsable)
}

// ComputeLayout3D computes the 3D exploration layout:
//   - the root sits at the origin (0, 0, 0);
//   - root children (chapters) sit on an adaptive 3D ring whose radius grows when sections
//     are expanded, each chapter owning an angular sector sized to its visible descendants;
//   - sections under a chapter are arranged in concentric terraced tiers (a stepped fan /
//     dome) fanning outward within the chapter's sector, with gentle vertical offsets;
//   - forks branch outward from their parent along clean spatial arcs;
//   - collapsed nodes hide their descendants; the chapter ring reflows outward when sections
//     are expanded so the enlarged constellation stays spacious.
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

	// Visible counts per subtree (respecting collapsed state).
	visMemo := make(map[string]int, len(nodes))
	var visCount func(id string) int
	visCount = func(id string) int {
		if v, ok := visMemo[id]; ok {
			return v
		}
		v := 1
		if !opts.Collapsed[id] {
			for _, ch := range childrenMap[id] {
				v += visCount(ch.ID)
			}
		}
		visMemo[id] = v
		return v
	}
	visCount(root.ID)

	rootW, rootH := CardSize3D(root.Kind)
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
		w, h := CardSize3D(n.Kind)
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

	// placeForkSubtree places a fork node and recursively places nested fork descendants
	// outward along the radial direction from the root.
	var placeForkSubtree func(n model.Node, pos Vec3, outDir Vec3, depth, ordinal int)
	placeForkSubtree = func(n model.Node, pos Vec3, outDir Vec3, depth, ordinal int) {
		placeNode(n, pos, depth, ordinal)
		if opts.Collapsed[n.ID] {
			return
		}
		kids := childrenMap[n.ID]
		if len(kids) == 0 {
			return
		}
		od := outDir.Normalize()
		if od.Len() < 0.5 {
			od = Vec3{X: 1}
		}
		tangent := Vec3{X: -od.Z, Z: od.X}
		k := len(kids)
		half := float32(k-1) / 2
		for j, fk := range kids {
			lateral := (float32(j) - half) * layout3DForkLane
			if k == 1 {
				lateral = 0
			}
			yOff := -layout3DForkDroop
			if j%2 == 1 {
				yOff = layout3DForkDroop * 0.5
			}
			fpos := pos.
				Add(od.Scale(layout3DForkNestedStep)).
				Add(tangent.Scale(lateral)).
				Add(Vec3{Y: yOff})
			placeForkSubtree(fk, fpos, od, depth+1, ordinal)
		}
	}

	// collectChapterForks lists the visible forks of a chapter in deterministic order,
	// grouped by nesting level (1 = fork attached directly to a section).
	collectChapterForks := func(ch model.Node) ([]forkPlan3D, []int) {
		var out []forkPlan3D
		maxLevel := 0
		var walk func(sectionID, parentKey string, level int, kids []model.Node)
		walk = func(sectionID, parentKey string, level int, kids []model.Node) {
			for _, f := range kids {
				out = append(out, forkPlan3D{node: f, level: level, parentKey: parentKey, sectionID: sectionID})
				if level > maxLevel {
					maxLevel = level
				}
				if !opts.Collapsed[f.ID] {
					walk(sectionID, f.ID, level+1, childrenMap[f.ID])
				}
			}
		}
		if !opts.Collapsed[ch.ID] {
			for _, sec := range childrenMap[ch.ID] {
				if opts.Collapsed[sec.ID] {
					continue
				}
				walk(sec.ID, "", 1, childrenMap[sec.ID])
			}
		}
		counts := make([]int, maxLevel)
		for _, f := range out {
			counts[f.level-1]++
		}
		return out, counts
	}

	secPhi := make(map[string]float32, len(nodes))
	placedForkPhi := make(map[string]float32, len(nodes))

	// placeSection places a section card and remembers its angular offset within the
	// chapter sector so attached forks can line up on the outer terrace.
	placeSection := func(sec model.Node, pos Vec3, ordinal int, phi float32) {
		placeNode(sec, pos, 2, ordinal)
		secPhi[sec.ID] = phi
	}

	// placeChapterForks lays forks out on dedicated terrace rows beyond the outer section
	// tier. Each nesting level shares the angular packing of that row; forks target the angle
	// of their parent so branches extend outward cleanly.
	placeChapterForks := func(pos Vec3, thetaCenter, usable float32, ordinal int, tierScale float32, forks []forkPlan3D, levelCounts []int) {
		if len(forks) == 0 {
			return
		}
		phiMax := usable / 2
		for level := 1; level <= len(levelCounts); level++ {
			var items []forkPlan3D
			for _, f := range forks {
				if f.level == level {
					items = append(items, f)
				}
			}
			if len(items) == 0 {
				continue
			}
			d := forkTierDistance3D(level, tierScale)
			ratio := layout3DSectionPitch / (2 * d)
			if ratio >= 0.999 {
				ratio = 0.999
			}
			delta := 2 * float32(math.Asin(float64(ratio)))
			type slot struct {
				idx    int
				target float32
			}
			slots := make([]slot, len(items))
			for i, f := range items {
				var t float32
				if f.parentKey == "" {
					t = secPhi[f.sectionID]
				} else {
					t = placedForkPhi[f.parentKey]
				}
				if t < -phiMax {
					t = -phiMax
				}
				if t > phiMax {
					t = phiMax
				}
				slots[i] = slot{idx: i, target: t}
			}
			sort.SliceStable(slots, func(a, b int) bool {
				if slots[a].target != slots[b].target {
					return slots[a].target < slots[b].target
				}
				return items[slots[a].idx].node.ID < items[slots[b].idx].node.ID
			})
			packed := make([]float32, len(items))
			for i := range slots {
				t := slots[i].target
				if i > 0 && t < packed[i-1]+delta {
					t = packed[i-1] + delta
				}
				packed[i] = t
			}
			if packed[len(packed)-1] > phiMax {
				packed[len(packed)-1] = phiMax
				for i := len(packed) - 2; i >= 0; i-- {
					if packed[i] > packed[i+1]-delta {
						packed[i] = packed[i+1] - delta
					}
				}
			}
			if packed[0] < -phiMax {
				for i := range packed {
					if len(packed) > 1 {
						packed[i] = -phiMax + 2*phiMax*float32(i)/float32(len(packed)-1)
					} else {
						packed[i] = 0
					}
				}
			}
			yOff := tierYOffset3D(layout3DSectionTiers + level - 1)
			for i := range slots {
				f := items[slots[i].idx]
				phi := packed[i]
				ang := thetaCenter + phi
				dir := Vec3{X: float32(math.Cos(float64(ang))), Z: float32(math.Sin(float64(ang)))}
				fpos := pos.Add(dir.Scale(d)).Add(Vec3{Y: yOff})
				placeNode(f.node, fpos, 2+level, ordinal)
				placedForkPhi[f.node.ID] = phi
			}
		}
	}

	placeChapterSections := func(ch model.Node, pos Vec3, thetaCenter, sector float32, ordinal int, tierScale float32, forks []forkPlan3D, levelCounts []int) {
		if opts.Collapsed[ch.ID] {
			return
		}
		kids := childrenMap[ch.ID]
		if len(kids) == 0 {
			return
		}
		usable := sector * layout3DSectorUsable
		if maxUsable := float32(math.Pi) * 1.15; usable > maxUsable {
			usable = maxUsable
		}
		phiMax := usable / 2
		counts := sectionTierCounts3D(len(kids), phiMax, tierScale)
		idx := 0
		for k := 0; k < layout3DSectionTiers; k++ {
			cnt := counts[k]
			if cnt <= 0 {
				continue
			}
			d := tierDistance3D(k, tierScale)
			yOff := tierYOffset3D(k)
			// Each tier spans only the arc it needs to keep adjacent cards at least
			// layout3DSectionPitch apart, centered on the chapter's sector center.
			halfSpan := phiMax
			if cnt > 1 {
				ratio := layout3DSectionPitch / (2 * d)
				if ratio >= 1 {
					ratio = 0.999
				}
				stepAngle := 2 * float32(math.Asin(float64(ratio)))
				if need := stepAngle * float32(cnt-1) / 2; need < halfSpan {
					halfSpan = need
				}
			} else {
				halfSpan = 0
			}
			for j := 0; j < cnt && idx < len(kids); j++ {
				var phi float32
				if cnt > 1 {
					phi = -halfSpan + 2*halfSpan*float32(j)/float32(cnt-1)
				}
				ang := thetaCenter + phi
				dir := Vec3{X: float32(math.Cos(float64(ang))), Z: float32(math.Sin(float64(ang)))}
				childPos := pos.Add(dir.Scale(d)).Add(Vec3{Y: yOff})
				placeSection(kids[idx], childPos, ordinal, phi)
				idx++
			}
		}
		// Safety net for any leftover children (very wide chapters).
		for ; idx < len(kids); idx++ {
			d := tierDistance3D(layout3DSectionTiers-1, tierScale) + layout3DSectionTierStep*float32(idx-len(kids)+1)
			dir := Vec3{X: float32(math.Cos(float64(thetaCenter))), Z: float32(math.Sin(float64(thetaCenter)))}
			placeSection(kids[idx], pos.Add(dir.Scale(d)), ordinal, 0)
		}
		placeChapterForks(pos, thetaCenter, usable, ordinal, tierScale, forks, levelCounts)
	}

	if !opts.Collapsed[root.ID] {
		rootKids := childrenMap[root.ID]
		n := len(rootKids)
		if n > 0 {
			plans := make([]chapterPlan3D, n)
			anyExpanded := false
			maxVis := 1
			bigIdx := 0
			totalWeight := 0
			for i, ch := range rootKids {
				v := visCount(ch.ID)
				if v < 1 {
					v = 1
				}
				plans[i].node = ch
				plans[i].weight = v
				if ch.Kind == model.NodeKindChapter {
					plans[i].forks, plans[i].levelCounts = collectChapterForks(ch)
				}
				totalWeight += v
				if v > maxVis {
					maxVis = v
					bigIdx = i
				}
				if v > 1 {
					anyExpanded = true
				}
			}

			ringR := layout3DChapterRingCollapsed
			if anyExpanded {
				ringR = 430 + 5.5*float32(maxVis) + 6*float32(maxInt(0, n-4))
				if ringR < layout3DChapterRingMinExpand {
					ringR = layout3DChapterRingMinExpand
				}
				if ringR > layout3DChapterRingMaxExpand {
					ringR = layout3DChapterRingMaxExpand
				}
			}

			gap := layout3DSectorGap
			avail := 2*float32(math.Pi) - gap*float32(n)
			if avail < 0.5 {
				gap = 0
				avail = 2 * float32(math.Pi)
			}
			minSector := layout3DSectorMin
			if cardNeed := 2 * float32(math.Asin(math.Min(float64((ChapterWidth3D/2+12)/ringR), 0.95))) * 1.15; cardNeed > minSector {
				minSector = cardNeed
			}

			tierScale := float32(1)
			for iter := 0; iter < 28; iter++ {
				totalNeed := float32(0)
				for i := range plans {
					ch := plans[i].node
					direct := 0
					if !opts.Collapsed[ch.ID] {
						direct = len(childrenMap[ch.ID])
					}
					need := requiredSector3D(direct, plans[i].levelCounts, tierScale)
					if need < minSector {
						need = minSector
					}
					plans[i].need = need
					totalNeed += need
				}
				if totalNeed <= avail || iter == 27 {
					break
				}
				tierScale *= 1.06
			}

			totalNeed := float32(0)
			for i := range plans {
				totalNeed += plans[i].need
			}
			spare := avail - totalNeed
			if spare < 0 {
				spare = 0
			}
			for i := range plans {
				extra := float32(0)
				if spare > 0 && totalWeight > 0 {
					extra = spare * float32(plans[i].weight) / float32(totalWeight)
				}
				plans[i].sector = plans[i].need + extra
			}

			// Lay sectors out sequentially around the circle.
			angle := float32(0)
			for i := range plans {
				plans[i].center = angle + plans[i].sector/2
				angle += plans[i].sector + gap
			}

			// Rotate the whole ring so the biggest chapter sits at the side of the default
			// camera, where radial tiers separate cleanly on screen without perspective
			// compression. When every chapter
			// is collapsed, center a gap on the camera azimuth instead.
			thetaCam := float32(math.Pi/2) - float32(DefaultCameraYaw3D)
			var delta float32
			if anyExpanded {
				delta = wrapAngle3D(thetaCam + float32(math.Pi)/2 - plans[bigIdx].center)
			} else {
				gapCenter := 2*float32(math.Pi) - gap/2
				delta = wrapAngle3D(thetaCam - gapCenter)
			}
			for i := range plans {
				plans[i].center = wrapAngle3D(plans[i].center + delta)
			}

			chapterOrd := 0
			for i := range plans {
				ch := plans[i].node
				theta := plans[i].center
				y := float32(0)
				if n > 1 {
					if i%2 == 0 {
						y = 18
					} else {
						y = -18
					}
				}
				pos := Vec3{
					X: float32(math.Cos(float64(theta))) * ringR,
					Y: y,
					Z: float32(math.Sin(float64(theta))) * ringR,
				}
				ordinal := 0
				if ch.Kind == model.NodeKindChapter {
					chapterOrd++
					ordinal = chapterOrd
				}
				plans[i].pos = pos
				placeNode(ch, pos, 1, ordinal)
				if ch.Kind == model.NodeKindChapter {
					placeChapterSections(ch, pos, theta, plans[i].sector, ordinal, tierScale, plans[i].forks, plans[i].levelCounts)
				} else if !opts.Collapsed[ch.ID] {
					// Non-chapter root child: keep its subtree visible as forks.
					outDir := Vec3{X: float32(math.Cos(float64(theta))), Z: float32(math.Sin(float64(theta)))}
					for _, kid := range childrenMap[ch.ID] {
						pos2 := pos.Add(outDir.Scale(layout3DForkStep))
						placeForkSubtree(kid, pos2, outDir, 2, ordinal)
					}
				}
			}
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

func wrapAngle3D(a float32) float32 {
	const twoPi = 2 * float32(math.Pi)
	x := float32(math.Mod(float64(a)+math.Pi, float64(twoPi)))
	if x < 0 {
		x += twoPi
	}
	return x - float32(math.Pi)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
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
	if arch > 72 {
		arch = 72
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

// ZoomDistBounds3D returns the allowed camera distance range relative to a fitted camera
// distance: zooming in to ZoomPercentMax3D% and out to ZoomPercentMin3D%, intersected with the
// global orbit range. The default fitted view is always 100%.
func ZoomDistBounds3D(fitDist float32) (minDist, maxDist float32) {
	if fitDist <= 0 {
		fitDist = defaultCameraDist3D
	}
	minDist = ClampDist3D(fitDist / (float32(ZoomPercentMax3D) / 100))
	maxDist = ClampDist3D(fitDist / (float32(ZoomPercentMin3D) / 100))
	if maxDist < minDist {
		maxDist = minDist
	}
	return minDist, maxDist
}

// ClampZoomDist3D clamps dist into the relative zoom range for fitDist.
func ClampZoomDist3D(dist, fitDist float32) float32 {
	lo, hi := ZoomDistBounds3D(fitDist)
	if dist < lo {
		return lo
	}
	if dist > hi {
		return hi
	}
	return dist
}

// ZoomPercent3D converts a camera distance into the displayed relative zoom percentage.
func ZoomPercent3D(dist, fitDist float32) int {
	if fitDist <= 0 {
		fitDist = defaultCameraDist3D
	}
	if dist <= 0 {
		return 100
	}
	p := int(math.Round(float64(fitDist / dist * 100)))
	if p < ZoomPercentMin3D {
		p = ZoomPercentMin3D
	}
	if p > ZoomPercentMax3D {
		p = ZoomPercentMax3D
	}
	return p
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

// visualScale3D returns the clamped on-screen pixels-per-world-unit for a card at view depth.
// The clamp bounds the perspective depth ratio relative to the target depth so foreground
// cards never explode into giant banners while camera zoom still scales cards naturally.
func visualScale3D(cam Camera3D, depth, viewH float32) float32 {
	ref := FocalLength3D(cam, viewH) / cam.Dist
	if depth <= cam.Near {
		return ref * ScaleRelMax3D
	}
	rel := cam.Dist / depth
	if rel < ScaleRelMin3D {
		rel = ScaleRelMin3D
	}
	if rel > ScaleRelMax3D {
		rel = ScaleRelMax3D
	}
	return ref * rel
}

// FitCamera3D frames the whole 3D layout inside the viewport for the given yaw and pitch.
// It fits actual projected card bounds (not just a bounding sphere), centers the projected
// content inside the safe area (reserving room for the bottom floating toolbar), and picks
// the largest zoom that keeps every card comfortably inside the margins.
func FitCamera3D(layout Layout3D, viewW, viewH, yaw, pitch float32) Camera3D {
	if viewW <= 0 {
		viewW = 960
	}
	if viewH <= 0 {
		viewH = 540
	}
	cam := Camera3D{
		Yaw:    yaw,
		Pitch:  ClampPitch3D(pitch),
		Dist:   defaultCameraDist3D,
		Target: layout.Center,
		FOV:    DefaultFOV3D,
		Near:   NearPlane3D,
	}
	if len(layout.Nodes) == 0 {
		return cam
	}
	padX := float32(44)
	if viewW < 520 {
		padX = 18
	}
	padTop := float32(26)
	padBottom := float32(96) // room for the floating bottom toolbar
	if viewH < 420 {
		padTop, padBottom = 14, 64
	}
	focal := FocalLength3D(cam, viewH)
	cardVisual := func(dist, depth float32) float32 {
		rel := dist / depth
		if rel < ScaleRelMin3D {
			rel = ScaleRelMin3D
		}
		if rel > ScaleRelMax3D {
			rel = ScaleRelMax3D
		}
		return (focal / dist) * rel
	}
	fitsAt := func(target Vec3, dist float32) bool {
		c := cam
		c.Target = target
		c.Dist = dist
		for _, box := range layout.Nodes {
			sx, sy, depth, _, ok := ProjectPoint3D(c, viewW, viewH, box.Pos)
			if !ok {
				return false
			}
			vs := cardVisual(dist, depth)
			hw := box.W * vs / 2
			hh := box.H * vs / 2
			if sx-hw < padX || sx+hw > viewW-padX || sy-hh < padTop || sy+hh > viewH-padBottom {
				return false
			}
		}
		return true
	}
	fitDist := func(target Vec3) float32 {
		lo, hi := MinCameraDist3D, MaxCameraDist3D
		if !fitsAt(target, hi) {
			return hi
		}
		for i := 0; i < 36; i++ {
			mid := (lo + hi) / 2
			if fitsAt(target, mid) {
				hi = mid
			} else {
				lo = mid
			}
		}
		dist := hi
		// For tiny layouts (single root, collapsed chapters), don't zoom past base card size.
		if minDist := focal / MaxFitVisualScale3D; dist < minDist {
			dist = minDist
		}
		return ClampDist3D(dist)
	}
	right, up, _ := CameraBasis3D(cam)
	target := layout.Center
	desiredCX := viewW / 2
	desiredCY := (padTop + (viewH - padBottom)) / 2
	dist := fitDist(target)
	for pass := 0; pass < 4; pass++ {
		c := cam
		c.Target = target
		c.Dist = dist
		minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
		maxX, maxY := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
		for _, box := range layout.Nodes {
			sx, sy, depth, _, ok := ProjectPoint3D(c, viewW, viewH, box.Pos)
			if !ok {
				continue
			}
			vs := cardVisual(dist, depth)
			hw, hh := box.W*vs/2, box.H*vs/2
			if sx-hw < minX {
				minX = sx - hw
			}
			if sx+hw > maxX {
				maxX = sx + hw
			}
			if sy-hh < minY {
				minY = sy - hh
			}
			if sy+hh > maxY {
				maxY = sy + hh
			}
		}
		if maxX <= minX || maxY <= minY {
			break
		}
		dxPix := (minX+maxX)/2 - desiredCX
		dyPix := (minY+maxY)/2 - desiredCY
		if math.Abs(float64(dxPix)) < 0.5 && math.Abs(float64(dyPix)) < 0.5 {
			break
		}
		scaleRef := focal / dist
		target = target.
			Add(right.Scale(dxPix / scaleRef)).
			Add(up.Scale(-dyPix / scaleRef))
		dist = fitDist(target)
	}
	cam.Target = target
	cam.Dist = dist
	return cam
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
	Scale float32 // visual scale: screen pixels per world unit (perspective-clamped)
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
	size := ToggleSize3D * p.Scale
	return Rect{
		X: p.X + p.W/2 - (ToggleSize3D+8)*p.Scale,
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
		sx, sy, depth, _, ok := ProjectPoint3D(cam, viewW, viewH, box.Pos)
		if !ok {
			continue
		}
		vs := visualScale3D(cam, depth, viewH)
		pn := ProjectedNode{
			Box:   box,
			X:     sx,
			Y:     sy,
			W:     box.W * vs,
			H:     box.H * vs,
			Depth: depth,
			Scale: vs,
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
