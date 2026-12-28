package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"forklearn/internal/model"
	"forklearn/internal/outline"
)

type repairNode struct {
	ID              string
	CourseID        string
	ParentID        string
	TrunkAncestorID string
	Kind            model.NodeKind
	OrderIndex      int
	Title           string
	Summary         string
	ObjectivesJSON  string
	SourceFile      string
	SourceStartLine int
	SourceEndLine   int
	ContentMD       string
	IsFallbackNode  bool
	GenStatus       model.GenStatus
	GenError        string
	LearnStatus     model.LearnStatus
	OriginType      string
	OriginRefID     string
	QuoteText       string
	QuoteAnchorJSON string
	PiSessionFile   string
	PiEntryID       string
	CreatedAt       int64
	UpdatedAt       int64
}

type repairRun struct {
	ctx      context.Context
	tx       *sql.Tx
	now      int64
	courseID string
	root     *repairNode
	nodes    []*repairNode
	byID     map[string]*repairNode
	original map[string]repairNode
	inserted map[string]bool
	deleted  map[string]bool
	folded   map[string]string // folded node ID -> surviving parent section ID
}

// RepairMisplacedSectionChapters repairs legacy outlines where numbered subsection files or
// headings (e.g. "3.4 自上而下分析方法", "3.4.1 LL(1)分析法", "5.3.1 简单赋值语句") were imported
// as top-level chapter nodes or as sibling sections instead of being folded into their N.M
// parent section.
//
// The repair enforces one consistent hierarchy: Root -> Chapter (第N章) -> Section (N.M ...),
// with N.M.K content stored under a "### N.M.K ..." heading inside the parent section's
// content_md. It handles both legacy misplaced chapter nodes (Case A) and already-flattened
// sibling N.M.K section nodes (Case B), migrates user data (forks, messages, quick asks,
// exercises, origin references) before deleting redundant nodes, preserves the best generation
// and learning status, normalizes section ordering, creates missing "第N章" parents, and
// normalizes split-part chapter titles (e.g. "第5章 语义分析（1）：..." -> "第5章 语义分析").
// It is transactional and idempotent; it returns the number of nodes created, updated, or
// folded/deleted.
func (s *Store) RepairMisplacedSectionChapters(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin repair misplaced chapters: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	courseTitles := make(map[string]string)
	courseRows, err := tx.QueryContext(ctx, `SELECT id, title FROM courses`)
	if err != nil {
		return 0, fmt.Errorf("list courses for repair: %w", err)
	}
	for courseRows.Next() {
		var id, title string
		if scanErr := courseRows.Scan(&id, &title); scanErr != nil {
			_ = courseRows.Close()
			return 0, fmt.Errorf("scan course for repair: %w", scanErr)
		}
		courseTitles[id] = title
	}
	if err := courseRows.Close(); err != nil {
		return 0, fmt.Errorf("close course rows for repair: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT id, course_id, COALESCE(parent_id, ''), COALESCE(trunk_ancestor_id, ''),
		       kind, order_index, title, COALESCE(summary, ''), COALESCE(objectives_json, '[]'),
		       COALESCE(source_file, ''), COALESCE(source_start_line, 0), COALESCE(source_end_line, 0),
		       COALESCE(content_md, ''), COALESCE(is_fallback_node, 0), COALESCE(gen_status, 'idle'),
		       COALESCE(gen_error, ''), COALESCE(learn_status, 'todo'), COALESCE(origin_type, 'node'),
		       COALESCE(origin_ref_id, ''), COALESCE(quote_text, ''), COALESCE(quote_anchor_json, '{}'),
		       COALESCE(pi_session_file, ''), COALESCE(pi_entry_id, ''), created_at, updated_at
		FROM nodes
		ORDER BY course_id ASC, order_index ASC, created_at ASC, id ASC
	`)
	if err != nil {
		return 0, fmt.Errorf("list nodes for repair: %w", err)
	}
	var courseOrder []string
	courseNodes := make(map[string][]*repairNode)
	for rows.Next() {
		n := &repairNode{}
		var kind, genStatus, learnStatus string
		var fallback int
		if scanErr := rows.Scan(
			&n.ID, &n.CourseID, &n.ParentID, &n.TrunkAncestorID,
			&kind, &n.OrderIndex, &n.Title, &n.Summary, &n.ObjectivesJSON,
			&n.SourceFile, &n.SourceStartLine, &n.SourceEndLine,
			&n.ContentMD, &fallback, &genStatus,
			&n.GenError, &learnStatus, &n.OriginType,
			&n.OriginRefID, &n.QuoteText, &n.QuoteAnchorJSON,
			&n.PiSessionFile, &n.PiEntryID, &n.CreatedAt, &n.UpdatedAt,
		); scanErr != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan node for repair: %w", scanErr)
		}
		n.Kind = model.NodeKind(kind)
		n.IsFallbackNode = fallback != 0
		n.GenStatus = model.GenStatus(genStatus)
		n.LearnStatus = model.LearnStatus(learnStatus)
		if _, seen := courseNodes[n.CourseID]; !seen {
			courseOrder = append(courseOrder, n.CourseID)
		}
		courseNodes[n.CourseID] = append(courseNodes[n.CourseID], n)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close node rows for repair: %w", err)
	}

	totalModified := 0
	now := time.Now().Unix()

	for _, courseID := range courseOrder {
		loaded := courseNodes[courseID]
		run := &repairRun{
			ctx:      ctx,
			tx:       tx,
			now:      now,
			courseID: courseID,
			byID:     make(map[string]*repairNode, len(loaded)),
			original: make(map[string]repairNode, len(loaded)),
			inserted: make(map[string]bool),
			deleted:  make(map[string]bool),
			folded:   make(map[string]string),
		}
		for _, n := range loaded {
			run.original[n.ID] = *n
		}
		run.nodes = append(run.nodes, loaded...)
		for _, n := range run.nodes {
			run.byID[n.ID] = n
		}
		run.ensureRoot(courseTitles[courseID])
		run.phaseNormalizeNumberedNodes()
		run.phaseFoldSiblingSubsections()
		run.phaseFoldNestedSections()
		run.normalizeSectionContent()
		run.reorderChapterSections()
		run.normalizeChapterTitles()

		modified, err := run.apply(ctx, tx)
		if err != nil {
			return 0, err
		}
		totalModified += modified
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit repair misplaced chapters: %w", err)
	}
	committed = true
	return totalModified, nil
}

func compareSectionComponents(a, b []int) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

func (r *repairRun) ensureRoot(courseTitle string) {
	for _, n := range r.nodes {
		if r.live(n) && n.Kind == model.NodeKindRoot {
			r.root = n
			return
		}
	}
	title := strings.TrimSpace(courseTitle)
	if title == "" {
		title = "课程"
	}
	r.root = r.newNode("", model.NodeKindRoot, 0, title, fmt.Sprintf("# %s\n", title))
}

func (r *repairRun) newNode(parentID string, kind model.NodeKind, order int, title, content string) *repairNode {
	id := "node_" + randomStoreHex(6)
	for r.byID[id] != nil {
		id = "node_" + randomStoreHex(6)
	}
	n := &repairNode{
		ID:              id,
		CourseID:        r.courseID,
		ParentID:        parentID,
		TrunkAncestorID: id,
		Kind:            kind,
		OrderIndex:      order,
		Title:           title,
		ObjectivesJSON:  "[]",
		ContentMD:       content,
		GenStatus:       model.GenStatusIdle,
		LearnStatus:     model.LearnStatusTodo,
		OriginType:      "node",
		QuoteAnchorJSON: "{}",
		CreatedAt:       r.now,
		UpdatedAt:       r.now,
	}
	r.nodes = append(r.nodes, n)
	r.byID[id] = n
	r.inserted[id] = true
	return n
}

func (r *repairRun) live(n *repairNode) bool {
	if n == nil || r.deleted[n.ID] {
		return false
	}
	return r.byID[n.ID] != nil
}

func (r *repairRun) liveByID(id string) *repairNode {
	if id == "" {
		return nil
	}
	n := r.byID[id]
	if !r.live(n) {
		return nil
	}
	return n
}

func (r *repairRun) parentIDOf(n *repairNode) string {
	if n == nil {
		return ""
	}
	if n.ParentID == "" {
		return r.root.ID
	}
	return n.ParentID
}

func (r *repairRun) childrenOf(parentID string) []*repairNode {
	var out []*repairNode
	for _, n := range r.nodes {
		if !r.live(n) || n.ID == r.root.ID {
			continue
		}
		if r.parentIDOf(n) == parentID {
			out = append(out, n)
		}
	}
	return out
}

func (r *repairRun) liveChapters() []*repairNode {
	var chapters []*repairNode
	for _, n := range r.nodes {
		if r.live(n) && n.Kind == model.NodeKindChapter {
			chapters = append(chapters, n)
		}
	}
	sort.SliceStable(chapters, func(i, j int) bool {
		return repairNodeOrderLess(chapters[i], chapters[j])
	})
	return chapters
}

func isRepairNumberedTitle(title string) bool {
	info, ok := outline.ParseSectionNumber(strings.TrimSpace(title))
	return ok && info.Depth >= 2 && info.Chapter > 0
}

func (r *repairRun) ensureNumericChapter(num, hintOrder int, chapterByNum map[int]*repairNode) *repairNode {
	if existing := chapterByNum[num]; existing != nil && r.live(existing) {
		return existing
	}
	order := hintOrder
	if order <= 0 {
		maxOrder := 0
		for _, n := range r.nodes {
			if r.live(n) && n.Kind == model.NodeKindChapter && r.parentIDOf(n) == r.root.ID && n.OrderIndex > maxOrder {
				maxOrder = n.OrderIndex
			}
		}
		order = maxOrder + 1
	}
	title := outline.ChapterTitleForNumber(num)
	n := r.newNode(r.root.ID, model.NodeKindChapter, order, title, fmt.Sprintf("# %s\n", title))
	chapterByNum[num] = n
	return n
}

func (r *repairRun) resolveTargetChapter(n *repairNode, info outline.SectionNumberInfo, chapterByNum map[int]*repairNode) *repairNode {
	seen := make(map[string]bool)
	p := r.liveByID(r.parentIDOf(n))
	for p != nil && p.ID != r.root.ID && !seen[p.ID] {
		seen[p.ID] = true
		if p.Kind == model.NodeKindChapter && !p.IsFallbackNode && !isRepairNumberedTitle(p.Title) {
			if num, ok := outline.ChapterNumber(p.Title); !ok || num == info.Chapter {
				if ok && num > 0 {
					existing := chapterByNum[num]
					if existing == nil || (outline.IsBareChapterTitle(existing.Title) && !outline.IsBareChapterTitle(p.Title)) {
						chapterByNum[num] = p
					}
				}
				return p
			}
		}
		if p.ParentID == "" {
			break
		}
		p = r.liveByID(p.ParentID)
	}
	return r.ensureNumericChapter(info.Chapter, n.OrderIndex, chapterByNum)
}

// phaseNormalizeNumberedNodes converts misplaced numbered chapter nodes (e.g. "3.4 ...",
// "5.3.1 ...") into sections, moves top-level numbered sections under their 第N章 chapter, and
// synthesizes missing chapters. Nested descendants are folded by the following phases.
func (r *repairRun) phaseNormalizeNumberedNodes() {
	chapterByNum := make(map[int]*repairNode)
	for _, n := range r.nodes {
		if !r.live(n) || n.Kind != model.NodeKindChapter || n.IsFallbackNode {
			continue
		}
		if r.parentIDOf(n) != r.root.ID || isRepairNumberedTitle(n.Title) {
			continue
		}
		if num, ok := outline.ChapterNumber(n.Title); ok {
			existing := chapterByNum[num]
			if existing == nil || (outline.IsBareChapterTitle(existing.Title) && !outline.IsBareChapterTitle(n.Title)) {
				chapterByNum[num] = n
			}
		}
	}

	var candidates []*repairNode
	for _, n := range r.nodes {
		if !r.live(n) || n.IsFallbackNode {
			continue
		}
		info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title))
		if !ok || info.Depth < 2 || info.Chapter <= 0 {
			continue
		}
		if n.Kind == model.NodeKindChapter || (n.Kind == model.NodeKindSection && r.parentIDOf(n) == r.root.ID) {
			candidates = append(candidates, n)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].OrderIndex != candidates[j].OrderIndex {
			return candidates[i].OrderIndex < candidates[j].OrderIndex
		}
		if candidates[i].CreatedAt != candidates[j].CreatedAt {
			return candidates[i].CreatedAt < candidates[j].CreatedAt
		}
		return candidates[i].ID < candidates[j].ID
	})

	for _, c := range candidates {
		if !r.live(c) {
			continue
		}
		info, ok := outline.ParseSectionNumber(strings.TrimSpace(c.Title))
		if !ok || info.Depth < 2 || info.Chapter <= 0 {
			continue
		}
		target := r.resolveTargetChapter(c, info, chapterByNum)
		if target == nil {
			continue
		}
		c.Kind = model.NodeKindSection
		c.ParentID = target.ID
		if c.TrunkAncestorID != c.ID {
			c.TrunkAncestorID = c.ID
		}
	}
}

func (r *repairRun) synthesizeSectionParent(chapter *repairNode, info outline.SectionNumberInfo, firstChild *repairNode) *repairNode {
	title := info.Section
	content := fmt.Sprintf("## %s\n", title)
	order := firstChild.OrderIndex
	return r.newNode(chapter.ID, model.NodeKindSection, order, title, content)
}

// phaseFoldSiblingSubsections implements Case B: sibling N.M.K section nodes directly under
// 第N章 are folded into the N.M parent section (synthesizing a parent when none exists).
func (r *repairRun) phaseFoldSiblingSubsections() {
	for _, ch := range r.liveChapters() {
		direct := r.childrenOf(ch.ID)
		sort.SliceStable(direct, func(i, j int) bool {
			return repairNodeOrderLess(direct[i], direct[j])
		})
		baseBySection := make(map[string]*repairNode)
		for _, c := range direct {
			if !r.live(c) || c.IsFallbackNode || c.Kind != model.NodeKindSection {
				continue
			}
			info, ok := outline.ParseSectionNumber(strings.TrimSpace(c.Title))
			if !ok || info.Depth != 2 {
				continue
			}
			if baseBySection[info.Section] == nil {
				baseBySection[info.Section] = c
			}
		}
		for _, c := range direct {
			if !r.live(c) || c.IsFallbackNode || c.Kind != model.NodeKindSection {
				continue
			}
			info, ok := outline.ParseSectionNumber(strings.TrimSpace(c.Title))
			if !ok || info.Depth < 2 {
				continue
			}
			var parent *repairNode
			if info.Depth == 2 {
				keeper := baseBySection[info.Section]
				if keeper == nil || keeper.ID == c.ID {
					continue
				}
				parent = keeper
			} else {
				parent = baseBySection[info.Section]
				if parent == nil {
					parent = r.synthesizeSectionParent(ch, info, c)
					baseBySection[info.Section] = parent
				}
			}
			if parent == nil || parent.ID == c.ID {
				continue
			}
			r.foldSubtreeInto(parent, c)
		}
	}
}

// phaseFoldNestedSections implements Case A and any remaining nested non-fork hierarchy:
// all non-fork descendants of a section are folded into that section's content.
func (r *repairRun) phaseFoldNestedSections() {
	for _, ch := range r.liveChapters() {
		kids := r.childrenOf(ch.ID)
		sort.SliceStable(kids, func(i, j int) bool {
			return repairNodeOrderLess(kids[i], kids[j])
		})
		for _, c := range kids {
			if r.live(c) && c.Kind == model.NodeKindSection {
				r.foldNonForkDescendantsInto(c)
			}
		}
	}
	// Safety sweep for sections not parented directly under a chapter.
	var sections []*repairNode
	for _, n := range r.nodes {
		if r.live(n) && n.Kind == model.NodeKindSection {
			sections = append(sections, n)
		}
	}
	sort.SliceStable(sections, func(i, j int) bool {
		return repairNodeOrderLess(sections[i], sections[j])
	})
	for _, sec := range sections {
		if r.live(sec) {
			r.foldNonForkDescendantsInto(sec)
		}
	}
}

func (r *repairRun) foldNonForkDescendantsInto(parent *repairNode) {
	kids := r.childrenOf(parent.ID)
	if len(kids) == 0 {
		return
	}
	sort.SliceStable(kids, func(i, j int) bool {
		return repairNodeOrderLess(kids[i], kids[j])
	})
	for _, k := range kids {
		if !r.live(k) || k.Kind == model.NodeKindFork {
			continue
		}
		r.foldSubtreeInto(parent, k)
	}
}

func (r *repairRun) foldSubtreeInto(parent, sub *repairNode) {
	if parent == nil || sub == nil || parent.ID == sub.ID {
		return
	}
	var group []*repairNode
	var collect func(n *repairNode)
	collect = func(n *repairNode) {
		if !r.live(n) || n.Kind == model.NodeKindFork {
			return
		}
		group = append(group, n)
		kids := r.childrenOf(n.ID)
		sort.SliceStable(kids, func(i, j int) bool {
			return repairNodeOrderLess(kids[i], kids[j])
		})
		for _, k := range kids {
			if k.Kind == model.NodeKindFork {
				continue
			}
			collect(k)
		}
	}
	collect(sub)
	if len(group) == 0 {
		return
	}
	for _, n := range group {
		mergeRepairNodeInto(parent, n)
		r.folded[n.ID] = parent.ID
	}
	for _, n := range group {
		r.deleted[n.ID] = true
	}
}

func repairNodeOrderLess(a, b *repairNode) bool {
	ai, aok := outline.ParseSectionNumber(strings.TrimSpace(a.Title))
	bi, bok := outline.ParseSectionNumber(strings.TrimSpace(b.Title))
	if aok && bok {
		if cmp := compareSectionComponents(ai.Components, bi.Components); cmp != 0 {
			return cmp < 0
		}
	} else if aok != bok {
		if a.SourceStartLine > 0 && b.SourceStartLine > 0 && a.SourceStartLine != b.SourceStartLine {
			return a.SourceStartLine < b.SourceStartLine
		}
		return aok
	}
	if a.SourceStartLine > 0 && b.SourceStartLine > 0 && a.SourceStartLine != b.SourceStartLine {
		return a.SourceStartLine < b.SourceStartLine
	}
	if a.OrderIndex != b.OrderIndex {
		return a.OrderIndex < b.OrderIndex
	}
	if a.CreatedAt != b.CreatedAt {
		return a.CreatedAt < b.CreatedAt
	}
	return a.ID < b.ID
}

func repairLearnStatusRank(status model.LearnStatus) int {
	switch status {
	case model.LearnStatusMastered:
		return 3
	case model.LearnStatusLearning:
		return 2
	default:
		return 1
	}
}

func mergeRepairNodeInto(parent, child *repairNode) {
	if parent == nil || child == nil || parent.ID == child.ID {
		return
	}
	if repairLearnStatusRank(child.LearnStatus) > repairLearnStatusRank(parent.LearnStatus) {
		parent.LearnStatus = child.LearnStatus
	}
	parent.ContentMD = outline.FoldSubsectionContent(parent.ContentMD, child.Title, child.ContentMD)
	if strings.TrimSpace(parent.Summary) == "" && strings.TrimSpace(child.Summary) != "" {
		parent.Summary = child.Summary
	}
}

func (r *repairRun) normalizeSectionContent() {
	for _, n := range r.nodes {
		if !r.live(n) || n.Kind != model.NodeKindSection {
			continue
		}
		normalized := outline.NormalizeSubsectionHeadings(n.ContentMD)
		if normalized != n.ContentMD {
			n.ContentMD = normalized
		}
	}
}

func (r *repairRun) migrateFoldedReferences() error {
	if len(r.folded) == 0 {
		return nil
	}
	return migrateNodeReferencesTx(r.ctx, r.tx, r.folded)
}

func (r *repairRun) reorderChapterSections() {
	for _, chapter := range r.liveChapters() {
		var sections []*repairNode
		for _, child := range r.childrenOf(chapter.ID) {
			if r.live(child) && child.Kind == model.NodeKindSection {
				sections = append(sections, child)
			}
		}
		if len(sections) == 0 {
			continue
		}
		sort.SliceStable(sections, func(i, j int) bool {
			return repairNodeOrderLess(sections[i], sections[j])
		})
		base := 0
		for _, sec := range sections {
			if sec.OrderIndex > 0 && (base == 0 || sec.OrderIndex < base) {
				base = sec.OrderIndex
			}
		}
		if base <= 0 {
			base = 1
		}
		for i, sec := range sections {
			desired := base + i
			if sec.OrderIndex != desired {
				sec.OrderIndex = desired
			}
		}
	}
}

func (r *repairRun) normalizeChapterTitles() {
	for _, n := range r.nodes {
		if !r.live(n) || n.Kind != model.NodeKindChapter || n.IsFallbackNode {
			continue
		}
		cleaned := outline.CleanChapterTitle(n.Title)
		if cleaned == "" || cleaned == n.Title {
			continue
		}
		num, ok := outline.ChapterNumber(cleaned)
		if !ok || num <= 0 {
			continue
		}
		hasNumberedSection := false
		for _, child := range r.childrenOf(n.ID) {
			if !r.live(child) || child.Kind != model.NodeKindSection {
				continue
			}
			info, isNum := outline.ParseSectionNumber(strings.TrimSpace(child.Title))
			if isNum && info.Chapter == num {
				hasNumberedSection = true
				break
			}
		}
		if hasNumberedSection {
			n.Title = cleaned
		}
	}
}

func insertRepairNode(ctx context.Context, tx *sql.Tx, n *repairNode) error {
	fallbackInt := 0
	if n.IsFallbackNode {
		fallbackInt = 1
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO nodes(
			id, course_id, parent_id, trunk_ancestor_id,
			kind, order_index, title, summary, objectives_json,
			source_file, source_start_line, source_end_line, content_md,
			is_fallback_node, gen_status, gen_error, learn_status,
			origin_type, origin_ref_id, quote_text, quote_anchor_json,
			pi_session_file, pi_entry_id, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		n.ID, n.CourseID, nullableString(n.ParentID), nullableString(n.TrunkAncestorID),
		string(n.Kind), n.OrderIndex, n.Title, n.Summary, n.ObjectivesJSON,
		n.SourceFile, n.SourceStartLine, n.SourceEndLine, n.ContentMD,
		fallbackInt, string(n.GenStatus), n.GenError, string(n.LearnStatus),
		n.OriginType, n.OriginRefID, n.QuoteText, n.QuoteAnchorJSON,
		n.PiSessionFile, n.PiEntryID, n.CreatedAt, n.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert repaired node %s: %w", n.ID, err)
	}
	return nil
}

func repairNodeChangeSets(original, current *repairNode) ([]string, []any) {
	var sets []string
	var args []any
	add := func(column string, oldValue, newValue any) {
		if oldValue == newValue {
			return
		}
		sets = append(sets, column+" = ?")
		args = append(args, newValue)
	}
	add("parent_id", nullableString(original.ParentID), nullableString(current.ParentID))
	add("trunk_ancestor_id", nullableString(original.TrunkAncestorID), nullableString(current.TrunkAncestorID))
	add("kind", string(original.Kind), string(current.Kind))
	add("order_index", original.OrderIndex, current.OrderIndex)
	add("title", original.Title, current.Title)
	add("summary", original.Summary, current.Summary)
	add("objectives_json", original.ObjectivesJSON, current.ObjectivesJSON)
	add("source_file", original.SourceFile, current.SourceFile)
	add("source_start_line", original.SourceStartLine, current.SourceStartLine)
	add("source_end_line", original.SourceEndLine, current.SourceEndLine)
	add("content_md", original.ContentMD, current.ContentMD)
	fallbackOrig := 0
	if original.IsFallbackNode {
		fallbackOrig = 1
	}
	fallbackCur := 0
	if current.IsFallbackNode {
		fallbackCur = 1
	}
	add("is_fallback_node", fallbackOrig, fallbackCur)
	add("gen_status", string(original.GenStatus), string(current.GenStatus))
	add("gen_error", original.GenError, current.GenError)
	add("learn_status", string(original.LearnStatus), string(current.LearnStatus))
	add("origin_type", original.OriginType, current.OriginType)
	add("origin_ref_id", original.OriginRefID, current.OriginRefID)
	add("quote_text", original.QuoteText, current.QuoteText)
	add("quote_anchor_json", original.QuoteAnchorJSON, current.QuoteAnchorJSON)
	add("pi_session_file", original.PiSessionFile, current.PiSessionFile)
	add("pi_entry_id", original.PiEntryID, current.PiEntryID)
	return sets, args
}

func (r *repairRun) apply(ctx context.Context, tx *sql.Tx) (int, error) {
	modified := 0

	for _, n := range r.nodes {
		if !r.inserted[n.ID] {
			continue
		}
		if err := insertRepairNode(ctx, tx, n); err != nil {
			return 0, err
		}
		modified++
	}

	// Inserted synthesized parents must exist before references are migrated onto them.
	if err := r.migrateFoldedReferences(); err != nil {
		return 0, fmt.Errorf("migrate folded node references: %w", err)
	}

	for _, n := range r.nodes {
		if r.inserted[n.ID] || r.deleted[n.ID] {
			continue
		}
		original, ok := r.original[n.ID]
		if !ok {
			continue
		}
		sets, args := repairNodeChangeSets(&original, n)
		if len(sets) == 0 {
			continue
		}
		sets = append(sets, "updated_at = ?")
		args = append(args, r.now, n.ID, r.courseID)
		query := `UPDATE nodes SET ` + strings.Join(sets, ", ") + ` WHERE id = ? AND course_id = ?`
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return 0, fmt.Errorf("update repaired node %s: %w", n.ID, err)
		}
		modified++
	}

	var deleteIDs []string
	for id := range r.deleted {
		if _, ok := r.original[id]; ok {
			deleteIDs = append(deleteIDs, id)
		}
	}
	sort.Strings(deleteIDs)
	orderedDeletes, err := orderNodeIDsForDeletionTx(ctx, tx, r.courseID, deleteIDs)
	if err != nil {
		return 0, fmt.Errorf("order folded node deletes: %w", err)
	}
	for _, id := range orderedDeletes {
		res, err := tx.ExecContext(ctx, `DELETE FROM nodes WHERE id = ? AND course_id = ?`, id, r.courseID)
		if err != nil {
			return 0, fmt.Errorf("delete folded node %s: %w", id, err)
		}
		if affected, _ := res.RowsAffected(); affected > 0 {
			modified++
		}
	}
	return modified, nil
}
