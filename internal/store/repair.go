package store

import (
	"context"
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
	IsFallbackNode  bool
	CreatedAt       int64
}

type repairNodePatch struct {
	setKind       bool
	kind          string
	setParent     bool
	parentID      string
	setTrunk      bool
	trunkAncestor string
	setOrder      bool
	orderIndex    int
	setTitle      bool
	title         string
}

// RepairMisplacedSectionChapters repairs legacy outlines where numbered section files/headings
// (e.g. "3.4 自上而下分析方法", "5.3 赋值语句的翻译") were imported as top-level chapter nodes
// instead of sections under "第N章".
//
// The repair is transactional, preserves every node ID (and therefore all attached forks,
// messages, quick asks, exercises, content_md, and learn_status), flattens child sections
// under the parent chapter, creates missing "第N章" parent chapters, and normalizes split-part
// chapter titles (e.g. "第5章 语义分析（1）：..." -> "第5章 语义分析"). It is idempotent and
// returns the number of nodes created or updated.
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
		       kind, order_index, title, COALESCE(is_fallback_node, 0), created_at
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
		var kind string
		var fallback int
		if scanErr := rows.Scan(&n.ID, &n.CourseID, &n.ParentID, &n.TrunkAncestorID, &kind, &n.OrderIndex, &n.Title, &fallback, &n.CreatedAt); scanErr != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan node for repair: %w", scanErr)
		}
		n.Kind = model.NodeKind(kind)
		n.IsFallbackNode = fallback != 0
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
		nodes := courseNodes[courseID]
		byID := make(map[string]*repairNode, len(nodes))
		children := make(map[string][]*repairNode, len(nodes))
		var root *repairNode
		for _, n := range nodes {
			byID[n.ID] = n
			if n.Kind == model.NodeKindRoot && root == nil {
				root = n
			}
		}
		if root == nil {
			rootID := "node_" + randomStoreHex(6)
			title := strings.TrimSpace(courseTitles[courseID])
			if title == "" {
				title = "课程"
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO nodes(
					id, course_id, parent_id, trunk_ancestor_id,
					kind, order_index, title, summary, objectives_json,
					source_file, source_start_line, source_end_line, content_md,
					is_fallback_node, gen_status, gen_error, learn_status,
					origin_type, origin_ref_id, quote_text, quote_anchor_json,
					pi_session_file, pi_entry_id, created_at, updated_at
				) VALUES (?, ?, NULL, ?, 'root', 0, ?, '', '[]', '', 0, 0, ?, 0, 'idle', '', 'todo', 'node', '', '', '{}', '', '', ?, ?)
			`, rootID, courseID, rootID, title, fmt.Sprintf("# %s\n", title), now, now); err != nil {
				return 0, fmt.Errorf("create root for repair: %w", err)
			}
			root = &repairNode{
				ID:              rootID,
				CourseID:        courseID,
				TrunkAncestorID: rootID,
				Kind:            model.NodeKindRoot,
				Title:           title,
				CreatedAt:       now,
			}
			byID[rootID] = root
			nodes = append(nodes, root)
			totalModified++
		}
		for _, n := range nodes {
			if n.ID == root.ID {
				continue
			}
			parentID := n.ParentID
			if parentID == "" {
				parentID = root.ID
			}
			children[parentID] = append(children[parentID], n)
		}

		patches := make(map[string]*repairNodePatch)
		patchFor := func(id string) *repairNodePatch {
			if p, ok := patches[id]; ok {
				return p
			}
			p := &repairNodePatch{}
			patches[id] = p
			return p
		}
		effectiveKind := func(n *repairNode) string {
			if p := patches[n.ID]; p != nil && p.setKind {
				return p.kind
			}
			return string(n.Kind)
		}
		effectiveParent := func(n *repairNode) string {
			if p := patches[n.ID]; p != nil && p.setParent {
				return p.parentID
			}
			if n.ParentID == "" {
				return root.ID
			}
			return n.ParentID
		}

		isTopLevelChapter := func(n *repairNode) bool {
			if n.Kind != model.NodeKindChapter || n.IsFallbackNode {
				return false
			}
			return n.ParentID == "" || n.ParentID == root.ID
		}
		isMisplaced := func(n *repairNode) (outline.SectionNumberInfo, bool) {
			info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title))
			if !ok || info.Depth < 2 || info.Chapter <= 0 {
				return outline.SectionNumberInfo{}, false
			}
			return info, true
		}

		misplacedByNum := make(map[int][]*repairNode)
		chapterByNum := make(map[int]*repairNode)
		for _, n := range nodes {
			if !isTopLevelChapter(n) {
				continue
			}
			if _, ok := isMisplaced(n); ok {
				continue
			}
			if num, ok := outline.ChapterNumber(n.Title); ok {
				if existing, exists := chapterByNum[num]; !exists ||
					(outline.IsBareChapterTitle(existing.Title) && !outline.IsBareChapterTitle(n.Title)) {
					chapterByNum[num] = n
				}
			}
		}
		for _, n := range nodes {
			if !isTopLevelChapter(n) {
				continue
			}
			info, ok := isMisplaced(n)
			if !ok {
				continue
			}
			misplacedByNum[info.Chapter] = append(misplacedByNum[info.Chapter], n)
		}

		if len(misplacedByNum) > 0 {
			nums := make([]int, 0, len(misplacedByNum))
			for num := range misplacedByNum {
				nums = append(nums, num)
			}
			sort.Ints(nums)

			for _, num := range nums {
				group := misplacedByNum[num]
				target := chapterByNum[num]
				if target == nil {
					order := 0
					for _, m := range group {
						if m.OrderIndex > 0 && (order == 0 || m.OrderIndex < order) {
							order = m.OrderIndex
						}
					}
					title := outline.ChapterTitleForNumber(num)
					newID := "node_" + randomStoreHex(6)
					for byID[newID] != nil {
						newID = "node_" + randomStoreHex(6)
					}
					if _, err := tx.ExecContext(ctx, `
						INSERT INTO nodes(
							id, course_id, parent_id, trunk_ancestor_id,
							kind, order_index, title, summary, objectives_json,
							source_file, source_start_line, source_end_line, content_md,
							is_fallback_node, gen_status, gen_error, learn_status,
							origin_type, origin_ref_id, quote_text, quote_anchor_json,
							pi_session_file, pi_entry_id, created_at, updated_at
						) VALUES (?, ?, ?, ?, 'chapter', ?, ?, '', '[]', '', 0, 0, ?, 0, 'idle', '', 'todo', 'node', '', '', '{}', '', '', ?, ?)
					`, newID, courseID, root.ID, newID, order, title, fmt.Sprintf("# %s\n", title), now, now); err != nil {
						return 0, fmt.Errorf("create parent chapter for repair: %w", err)
					}
					target = &repairNode{
						ID:              newID,
						CourseID:        courseID,
						ParentID:        root.ID,
						TrunkAncestorID: newID,
						Kind:            model.NodeKindChapter,
						OrderIndex:      order,
						Title:           title,
						CreatedAt:       now,
					}
					byID[newID] = target
					nodes = append(nodes, target)
					chapterByNum[num] = target
					totalModified++
				}

				var ensureForkTrunk func(parentID, trunkID string)
				ensureForkTrunk = func(parentID, trunkID string) {
					for _, c := range children[parentID] {
						if c.Kind != model.NodeKindFork {
							continue
						}
						if c.TrunkAncestorID != trunkID {
							p := patchFor(c.ID)
							p.setTrunk = true
							p.trunkAncestor = trunkID
						}
						ensureForkTrunk(c.ID, trunkID)
					}
				}

				var flatten func(parentID string)
				flatten = func(parentID string) {
					for _, c := range children[parentID] {
						switch c.Kind {
						case model.NodeKindSection:
							p := patchFor(c.ID)
							p.setParent = true
							p.parentID = target.ID
							if c.TrunkAncestorID != c.ID {
								p.setTrunk = true
								p.trunkAncestor = c.ID
							}
						case model.NodeKindChapter:
							p := patchFor(c.ID)
							p.setKind = true
							p.kind = string(model.NodeKindSection)
							p.setParent = true
							p.parentID = target.ID
							if c.TrunkAncestorID != c.ID {
								p.setTrunk = true
								p.trunkAncestor = c.ID
							}
							ensureForkTrunk(c.ID, c.ID)
							flatten(c.ID)
						}
					}
				}

				for _, m := range group {
					p := patchFor(m.ID)
					p.setKind = true
					p.kind = string(model.NodeKindSection)
					p.setParent = true
					p.parentID = target.ID
					if m.TrunkAncestorID != m.ID {
						p.setTrunk = true
						p.trunkAncestor = m.ID
					}
					ensureForkTrunk(m.ID, m.ID)
					flatten(m.ID)
				}

				// Re-sequence all direct section children of the target chapter (existing sections,
				// newly reparented misplaced sections, and flattened child sections) by numeric
				// section order so the outline reads 3.1, 3.2, ..., 3.4, 3.4.1, ..., 3.5.
				var chapterSections []*repairNode
				for _, n := range nodes {
					if effectiveKind(n) == string(model.NodeKindSection) && effectiveParent(n) == target.ID {
						chapterSections = append(chapterSections, n)
					}
				}
				sort.SliceStable(chapterSections, func(i, j int) bool {
					ai, aok := outline.ParseSectionNumber(chapterSections[i].Title)
					bj, bok := outline.ParseSectionNumber(chapterSections[j].Title)
					switch {
					case aok && bok:
						if cmp := compareSectionComponents(ai.Components, bj.Components); cmp != 0 {
							return cmp < 0
						}
					case aok != bok:
						return aok
					}
					if chapterSections[i].OrderIndex != chapterSections[j].OrderIndex {
						return chapterSections[i].OrderIndex < chapterSections[j].OrderIndex
					}
					if chapterSections[i].CreatedAt != chapterSections[j].CreatedAt {
						return chapterSections[i].CreatedAt < chapterSections[j].CreatedAt
					}
					return chapterSections[i].ID < chapterSections[j].ID
				})
				base := 0
				for _, n := range chapterSections {
					if n.OrderIndex > 0 && (base == 0 || n.OrderIndex < base) {
						base = n.OrderIndex
					}
				}
				if base <= 0 {
					base = 1
				}
				for i, n := range chapterSections {
					desired := base + i
					if n.OrderIndex != desired {
						p := patchFor(n.ID)
						p.setOrder = true
						p.orderIndex = desired
					}
				}
			}
		}

		// Normalize split-part chapter titles (e.g. "第5章 语义分析（1）：..." -> "第5章 语义分析")
		// when the chapter contains merged N.x sections.
		for _, n := range nodes {
			if effectiveKind(n) != string(model.NodeKindChapter) || n.IsFallbackNode {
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
			for _, c := range nodes {
				if effectiveKind(c) != string(model.NodeKindSection) || effectiveParent(c) != n.ID {
					continue
				}
				if info, secOK := outline.ParseSectionNumber(c.Title); secOK && info.Chapter == num {
					hasNumberedSection = true
					break
				}
			}
			if !hasNumberedSection {
				continue
			}
			p := patchFor(n.ID)
			p.setTitle = true
			p.title = cleaned
		}

		// Apply patches (only genuinely changed fields) and count modified nodes.
		for _, n := range nodes {
			p := patches[n.ID]
			if p == nil {
				continue
			}
			var sets []string
			var args []any
			if p.setKind && string(n.Kind) != p.kind {
				sets = append(sets, "kind = ?")
				args = append(args, p.kind)
				n.Kind = model.NodeKind(p.kind)
			}
			if p.setParent && n.ParentID != p.parentID {
				sets = append(sets, "parent_id = ?")
				args = append(args, p.parentID)
				n.ParentID = p.parentID
			}
			if p.setTrunk && n.TrunkAncestorID != p.trunkAncestor {
				sets = append(sets, "trunk_ancestor_id = ?")
				args = append(args, p.trunkAncestor)
				n.TrunkAncestorID = p.trunkAncestor
			}
			if p.setOrder && n.OrderIndex != p.orderIndex {
				sets = append(sets, "order_index = ?")
				args = append(args, p.orderIndex)
				n.OrderIndex = p.orderIndex
			}
			if p.setTitle && n.Title != p.title {
				sets = append(sets, "title = ?")
				args = append(args, p.title)
				n.Title = p.title
			}
			if len(sets) == 0 {
				continue
			}
			sets = append(sets, "updated_at = ?")
			args = append(args, now, n.ID)
			if _, err := tx.ExecContext(ctx, "UPDATE nodes SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
				return 0, fmt.Errorf("update repaired node %q: %w", n.ID, err)
			}
			totalModified++
		}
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
