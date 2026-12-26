package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"forklearn/internal/model"
)

// GetNode fetches a single learning node by ID.
func (s *Store) GetNode(ctx context.Context, nodeID string) (*model.Node, error) {
	var n model.Node
	var kindStr, genStr, learnStr string
	var fallbackInt int
	err := s.db.QueryRowContext(ctx, `
		SELECT
			id, course_id, COALESCE(parent_id, ''), COALESCE(trunk_ancestor_id, ''),
			kind, order_index, title, summary, objectives_json,
			source_file, source_start_line, source_end_line, content_md,
			is_fallback_node, gen_status, gen_error, learn_status,
			origin_type, origin_ref_id, quote_text, quote_anchor_json,
			pi_session_file, pi_entry_id, created_at, updated_at
		FROM nodes
		WHERE id = ?
	`, nodeID).Scan(
		&n.ID, &n.CourseID, &n.ParentID, &n.TrunkAncestorID,
		&kindStr, &n.OrderIndex, &n.Title, &n.Summary, &n.ObjectivesJSON,
		&n.SourceFile, &n.SourceStartLine, &n.SourceEndLine, &n.ContentMD,
		&fallbackInt, &genStr, &n.GenError, &learnStr,
		&n.OriginType, &n.OriginRefID, &n.QuoteText, &n.QuoteAnchorJSON,
		&n.PiSessionFile, &n.PiEntryID, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("node not found: %s", nodeID)
		}
		return nil, fmt.Errorf("get node %q: %w", nodeID, err)
	}
	n.Kind = model.NodeKind(kindStr)
	n.GenStatus = model.GenStatus(genStr)
	n.LearnStatus = model.LearnStatus(learnStr)
	n.IsFallbackNode = fallbackInt != 0
	return &n, nil
}

// GetNodeAncestorChain walks parent_id from nodeID up to the root node and returns
// the chain ordered from root (or highest ancestor) down to nodeID.
func (s *Store) GetNodeAncestorChain(ctx context.Context, nodeID string) ([]model.Node, error) {
	var rev []model.Node
	seen := make(map[string]struct{})
	curr := strings.TrimSpace(nodeID)
	for curr != "" {
		if _, dup := seen[curr]; dup {
			break
		}
		seen[curr] = struct{}{}
		n, err := s.GetNode(ctx, curr)
		if err != nil {
			if len(rev) == 0 {
				return nil, err
			}
			break
		}
		rev = append(rev, *n)
		curr = strings.TrimSpace(n.ParentID)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev, nil
}

// CreateMessage inserts a conversation message into the SQLite messages table (SSOT).
func (s *Store) CreateMessage(ctx context.Context, m model.Message) error {
	if strings.TrimSpace(m.ID) == "" {
		return errors.New("message id cannot be empty")
	}
	if strings.TrimSpace(m.NodeID) == "" {
		return errors.New("message node_id cannot be empty")
	}
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().Unix()
	}
	offlineInt := 0
	if m.IsOfflineFallback {
		offlineInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO messages(id, node_id, role, content_md, engine_used, pi_entry_id, is_offline_fallback, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, m.ID, m.NodeID, m.Role, m.ContentMD, m.EngineUsed, m.PiEntryID, offlineInt, m.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert message: %w", err)
	}
	return nil
}

// UpdateNodePiSession persists the Pi native session file and latest entry ID on a node.
func (s *Store) UpdateNodePiSession(ctx context.Context, nodeID, sessionFile, entryID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET pi_session_file = ?, pi_entry_id = ?, updated_at = ?
		WHERE id = ?
	`, sessionFile, entryID, time.Now().Unix(), nodeID)
	if err != nil {
		return fmt.Errorf("update node pi session: %w", err)
	}
	return nil
}
