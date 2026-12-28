package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"forklearn/internal/i18n"
	"forklearn/internal/model"
)

// CreateForkParams configures a new Fork branch node attached to any trunk node or existing Fork.
type CreateForkParams struct {
	ID              string
	CourseID        string
	ParentID        string
	Title           string
	Summary         string
	OriginType      string // node | lesson_quote | message_quote | exercise
	OriginRefID     string
	QuoteText       string
	QuoteAnchorJSON string
}

// CreateForkNode creates a persistent Fork node under ParentID, automatically computing
// trunk_ancestor_id so even deeply nested Forks resolve O(1) back to their nearest non-fork trunk node.
func (s *Store) CreateForkNode(ctx context.Context, p CreateForkParams) (model.Node, error) {
	parentID := strings.TrimSpace(p.ParentID)
	if parentID == "" {
		return model.Node{}, errors.New("parent_id cannot be empty")
	}

	parent, err := s.GetNode(ctx, parentID)
	if err != nil {
		return model.Node{}, fmt.Errorf("load parent node %q: %w", parentID, err)
	}

	courseID := strings.TrimSpace(p.CourseID)
	if courseID == "" {
		courseID = parent.CourseID
	}

	// Resolve nearest non-fork trunk ancestor.
	trunkAncestorID := ""
	if parent.Kind != model.NodeKindFork {
		trunkAncestorID = parent.ID
	} else if strings.TrimSpace(parent.TrunkAncestorID) != "" {
		if cand, err := s.GetNode(ctx, parent.TrunkAncestorID); err == nil && cand.Kind != model.NodeKindFork {
			trunkAncestorID = cand.ID
		}
	}
	if trunkAncestorID == "" {
		chain, err := s.GetNodeAncestorChain(ctx, parent.ID)
		if err == nil {
			for i := len(chain) - 1; i >= 0; i-- {
				if chain[i].Kind != model.NodeKindFork {
					trunkAncestorID = chain[i].ID
					break
				}
			}
		}
	}

	var maxOrder int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(order_index), 0) FROM nodes WHERE course_id = ? AND parent_id = ?
	`, courseID, parentID).Scan(&maxOrder); err != nil {
		return model.Node{}, fmt.Errorf("query sibling order_index: %w", err)
	}

	id := strings.TrimSpace(p.ID)
	if id == "" {
		id = "fork_" + randomStoreHex(6)
	}
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = i18n.Tf("关于「%s」的追问", parent.Title)
	}
	originType := strings.TrimSpace(p.OriginType)
	if originType == "" {
		if strings.TrimSpace(p.QuoteText) != "" {
			if parent.Kind == model.NodeKindFork {
				originType = "message_quote"
			} else {
				originType = "lesson_quote"
			}
		} else {
			originType = "node"
		}
	}
	originRefID := strings.TrimSpace(p.OriginRefID)
	if originRefID == "" {
		originRefID = parent.ID
	}
	anchorJSON := strings.TrimSpace(p.QuoteAnchorJSON)
	if anchorJSON == "" {
		anchorJSON = "{}"
	}

	now := time.Now().Unix()
	node := model.Node{
		ID:              id,
		CourseID:        courseID,
		ParentID:        parent.ID,
		TrunkAncestorID: trunkAncestorID,
		Kind:            model.NodeKindFork,
		OrderIndex:      maxOrder + 1,
		Title:           title,
		Summary:         strings.TrimSpace(p.Summary),
		ObjectivesJSON:  "[]",
		GenStatus:       model.GenStatusDone,
		LearnStatus:     model.LearnStatusLearning,
		OriginType:      originType,
		OriginRefID:     originRefID,
		QuoteText:       strings.TrimSpace(p.QuoteText),
		QuoteAnchorJSON: anchorJSON,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.CreateNode(ctx, node); err != nil {
		return model.Node{}, err
	}
	return node, nil
}

// DeleteForkSubtree transactionally deletes a Fork node and all of its nested descendant Fork nodes
// (via ON DELETE CASCADE) along with their messages, quick_asks, exercises, and FTS5 rows.
// Trunk nodes (root/chapter/section) are strictly protected and rejected.
func (s *Store) DeleteForkSubtree(ctx context.Context, nodeID string) (int, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return 0, errors.New("node_id cannot be empty")
	}

	n, err := s.GetNode(ctx, nodeID)
	if err != nil {
		return 0, err
	}
	if n.Kind != model.NodeKindFork {
		return 0, fmt.Errorf("refusing to delete trunk node %q (kind=%s): only fork branches can be deleted", nodeID, n.Kind)
	}

	var count int
	err = s.db.QueryRowContext(ctx, `
		WITH RECURSIVE sub(id) AS (
			SELECT id FROM nodes WHERE id = ?
			UNION ALL
			SELECT n.id FROM nodes n JOIN sub s ON n.parent_id = s.id
		)
		SELECT COUNT(*) FROM sub
	`, nodeID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count fork subtree %q: %w", nodeID, err)
	}

	if _, err := s.db.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, nodeID); err != nil {
		return 0, fmt.Errorf("delete fork subtree %q: %w", nodeID, err)
	}
	return count, nil
}

// UpdateNodeLearnStatus updates a node's learning mastery status (todo | learning | mastered).
func (s *Store) UpdateNodeLearnStatus(ctx context.Context, nodeID string, status model.LearnStatus) error {
	switch status {
	case model.LearnStatusTodo, model.LearnStatusLearning, model.LearnStatusMastered:
	default:
		return fmt.Errorf("invalid learn_status: %q", status)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE nodes SET learn_status = ?, updated_at = ? WHERE id = ?
	`, string(status), time.Now().Unix(), nodeID)
	if err != nil {
		return fmt.Errorf("update learn_status for %q: %w", nodeID, err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return fmt.Errorf("node not found: %s", nodeID)
	}
	return nil
}

// CountExercisesByNode returns a map of nodeID -> direct exercise count for courseID.
func (s *Store) CountExercisesByNode(ctx context.Context, courseID string) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT node_id, COUNT(*) FROM exercises WHERE course_id = ? GROUP BY node_id
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("count exercises by node: %w", err)
	}
	defer rows.Close()

	out := make(map[string]int)
	for rows.Next() {
		var nid string
		var cnt int
		if err := rows.Scan(&nid, &cnt); err != nil {
			return nil, fmt.Errorf("scan exercise count: %w", err)
		}
		out[nid] = cnt
	}
	return out, rows.Err()
}

func randomStoreHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
