package uiapp

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/tree"
)

// applyDefaultCollapse resets both the tree canvas and the study outline sidebar to the
// default chapter-collapsed state for nodes, while keeping activeID's ancestors expanded.
func (a *App) applyDefaultCollapse(nodes []model.Node, activeID string) {
	collapsed := tree.DefaultCollapsedChapters(nodes)
	if activeID != "" {
		collapsed, _ = tree.ExpandAncestorsOf(nodes, collapsed, activeID)
	}
	a.TreeCollapsed.Set(cloneBoolMap(collapsed))
	a.OutlineCollapsed.Set(cloneBoolMap(collapsed))
}

// expandAncestorsEverywhere expands any collapsed ancestors of nodeID in both the tree
// canvas collapse map and the study outline collapse map so a directly navigated node is visible.
func (a *App) expandAncestorsEverywhere(nodeID string) {
	nodes := a.Nodes.Peek()
	if next, changed := tree.ExpandAncestorsOf(nodes, a.TreeCollapsed.Peek(), nodeID); changed {
		a.TreeCollapsed.Set(next)
	}
	if next, changed := tree.ExpandAncestorsOf(nodes, a.OutlineCollapsed.Peek(), nodeID); changed {
		a.OutlineCollapsed.Set(next)
	}
}

// ToggleOutlineNodeCollapse toggles sidebar expand/collapse state for nodeID.
func (a *App) ToggleOutlineNodeCollapse(nodeID string) {
	if strings.TrimSpace(nodeID) == "" {
		return
	}
	next := cloneBoolMap(a.OutlineCollapsed.Peek())
	if next[nodeID] {
		delete(next, nodeID)
	} else {
		next[nodeID] = true
	}
	a.OutlineCollapsed.Set(next)
}

func pickDefaultNodeID(nodes []model.Node) string {
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot {
			return n.ID
		}
	}
	if len(nodes) > 0 {
		return nodes[0].ID
	}
	return ""
}

func hasNodeID(nodes []model.Node, id string) bool {
	for _, n := range nodes {
		if n.ID == id {
			return true
		}
	}
	return false
}

func coursesEqual(a, b []model.Course) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func nodesEqual(a, b []model.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func searchHitsEqual(a, b []model.SearchHit) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stringsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func fileStatusesEqual(a, b []importer.FileStatus) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func boolMapEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func intMapEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func messagesEqual(a, b []model.Message) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func quickAsksEqual(a, b []model.QuickAsk) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func randomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", os.Getpid())
	}
	return hex.EncodeToString(buf)
}

func sameCleanPath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func nodeKindLabel(kind model.NodeKind) string {
	switch kind {
	case model.NodeKindRoot:
		return i18n.T("总纲")
	case model.NodeKindChapter:
		return i18n.T("章")
	case model.NodeKindSection:
		return i18n.T("节")
	case model.NodeKindFork:
		return i18n.T("分支")
	default:
		return string(kind)
	}
}

func learnStatusLabel(st model.LearnStatus) string {
	switch st {
	case model.LearnStatusMastered:
		return i18n.T("已掌握")
	case model.LearnStatusLearning:
		return i18n.T("学习中")
	default:
		return i18n.T("待学习")
	}
}
