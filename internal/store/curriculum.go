package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"forklearn/internal/model"
)

// UpdateNodeGenStatus updates only gen_status, gen_error, and updated_at for a node,
// preserving existing content_md until a new lecture generation succeeds.
func (s *Store) UpdateNodeGenStatus(ctx context.Context, nodeID string, status model.GenStatus, genError string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET gen_status = ?, gen_error = ?, updated_at = ?
		WHERE id = ?
	`, string(status), genError, time.Now().Unix(), nodeID)
	if err != nil {
		return fmt.Errorf("update node gen_status %q: %w", nodeID, err)
	}
	return nil
}

// UpdateNodeLectureContent atomically persists newly generated lecture content_md (and optional summary),
// clears gen_error, and updates gen_status (typically GenStatusDone).
func (s *Store) UpdateNodeLectureContent(ctx context.Context, nodeID, contentMD, summary string, status model.GenStatus) error {
	now := time.Now().Unix()
	if strings.TrimSpace(summary) != "" {
		_, err := s.db.ExecContext(ctx, `
			UPDATE nodes
			SET content_md = ?, summary = ?, gen_status = ?, gen_error = '', updated_at = ?
			WHERE id = ?
		`, contentMD, summary, string(status), now, nodeID)
		if err != nil {
			return fmt.Errorf("update node lecture content+summary %q: %w", nodeID, err)
		}
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET content_md = ?, gen_status = ?, gen_error = '', updated_at = ?
		WHERE id = ?
	`, contentMD, string(status), now, nodeID)
	if err != nil {
		return fmt.Errorf("update node lecture content %q: %w", nodeID, err)
	}
	return nil
}

// UpdateNodeRescanResult updates a node in place after re-scanning/re-parsing its raw source file.
func (s *Store) UpdateNodeRescanResult(
	ctx context.Context,
	nodeID, title, summary, contentMD string,
	isFallback bool,
	genStatus model.GenStatus,
	genError string,
	startLine, endLine int,
) error {
	fallbackInt := 0
	if isFallback {
		fallbackInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET title = ?, summary = ?, content_md = ?, is_fallback_node = ?,
		    gen_status = ?, gen_error = ?, source_start_line = ?, source_end_line = ?,
		    updated_at = ?
		WHERE id = ?
	`, title, summary, contentMD, fallbackInt, string(genStatus), genError, startLine, endLine, time.Now().Unix(), nodeID)
	if err != nil {
		return fmt.Errorf("update node rescan result %q: %w", nodeID, err)
	}
	return nil
}

// RecoverInterruptedGeneratingNodes resets any nodes left in 'generating' state (e.g. from a crash
// or forced shutdown) back to 'queued' so the background lecture queue can resume cleanly.
func (s *Store) RecoverInterruptedGeneratingNodes(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET gen_status = ?, gen_error = '', updated_at = ?
		WHERE gen_status = ?
	`, string(model.GenStatusQueued), time.Now().Unix(), string(model.GenStatusGenerating))
	if err != nil {
		return 0, fmt.Errorf("recover interrupted generating nodes: %w", err)
	}
	affected, _ := res.RowsAffected()
	return affected, nil
}

// ReplaceCourseOutlineNodes transactionally replaces a course's non-fallback trunk outline nodes
// (root, chapter, section) with the newly planned nodes and updates outline_status to 'ready'.
func (s *Store) ReplaceCourseOutlineNodes(ctx context.Context, courseID string, nodes []model.Node) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin replace outline: %w", err)
	}

	// Remove existing non-fallback nodes for this course (cascades dependent rows cleanly).
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM nodes
		WHERE course_id = ? AND is_fallback_node = 0
	`, courseID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("delete old outline nodes: %w", err)
	}

	now := time.Now().Unix()
	for _, n := range nodes {
		if n.CreatedAt == 0 {
			n.CreatedAt = now
		}
		if n.UpdatedAt == 0 {
			n.UpdatedAt = now
		}
		if n.ObjectivesJSON == "" {
			n.ObjectivesJSON = "[]"
		}
		if n.GenStatus == "" {
			n.GenStatus = model.GenStatusIdle
		}
		if n.LearnStatus == "" {
			n.LearnStatus = model.LearnStatusTodo
		}
		if n.OriginType == "" {
			n.OriginType = "node"
		}
		if n.QuoteAnchorJSON == "" {
			n.QuoteAnchorJSON = "{}"
		}
		fallbackInt := 0
		if n.IsFallbackNode {
			fallbackInt = 1
		}
		if _, err := tx.ExecContext(ctx, `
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
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert outline node %q: %w", n.Title, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE courses SET outline_status = 'ready', updated_at = ? WHERE id = ?
	`, now, courseID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("update course outline status: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit replace outline: %w", err)
	}
	return nil
}

// UpsertCourseOutlineNodes transactionally deletes obsolete trunk nodes (by ID), then
// inserts or updates the provided chapter/section/fallback nodes, and marks the course
// outline ready. Updating reused node IDs in place preserves attached forks and exercises.
func (s *Store) UpsertCourseOutlineNodes(ctx context.Context, courseID string, nodes []model.Node, deleteNodeIDs []string) error {
	return s.UpsertCourseOutlineNodesWithMigrations(ctx, courseID, nodes, deleteNodeIDs, nil)
}

// UpsertCourseOutlineNodesWithMigrations upserts outline nodes first, migrates references from
// obsolete/folded node IDs to surviving nodes, and only then deletes obsolete rows. Upserting
// before migrating allows obsolete N.M.K nodes to point at newly created N.M parents without
// violating foreign keys or losing attached user data to cascade deletes.
func (s *Store) UpsertCourseOutlineNodesWithMigrations(ctx context.Context, courseID string, nodes []model.Node, deleteNodeIDs []string, migrations map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert outline: %w", err)
	}

	now := time.Now().Unix()
	for _, n := range nodes {
		if n.CourseID == "" {
			n.CourseID = courseID
		}
		if n.CreatedAt == 0 {
			n.CreatedAt = now
		}
		if n.UpdatedAt == 0 {
			n.UpdatedAt = now
		}
		if n.ObjectivesJSON == "" {
			n.ObjectivesJSON = "[]"
		}
		if n.GenStatus == "" {
			n.GenStatus = model.GenStatusIdle
		}
		if n.LearnStatus == "" {
			n.LearnStatus = model.LearnStatusTodo
		}
		if n.OriginType == "" {
			n.OriginType = "node"
		}
		if n.QuoteAnchorJSON == "" {
			n.QuoteAnchorJSON = "{}"
		}
		fallbackInt := 0
		if n.IsFallbackNode {
			fallbackInt = 1
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE nodes
			SET parent_id = ?, trunk_ancestor_id = ?, kind = ?, order_index = ?,
			    title = ?, summary = ?, objectives_json = ?, source_file = ?,
			    source_start_line = ?, source_end_line = ?, content_md = ?,
			    is_fallback_node = ?, gen_status = ?, gen_error = ?, learn_status = ?,
			    updated_at = ?
			WHERE id = ? AND course_id = ?
		`,
			nullableString(n.ParentID), nullableString(n.TrunkAncestorID),
			string(n.Kind), n.OrderIndex, n.Title, n.Summary, n.ObjectivesJSON, n.SourceFile,
			n.SourceStartLine, n.SourceEndLine, n.ContentMD,
			fallbackInt, string(n.GenStatus), n.GenError, string(n.LearnStatus),
			n.UpdatedAt, n.ID, courseID,
		)
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("update outline node %q: %w", n.Title, err)
		}
		if affected, _ := res.RowsAffected(); affected > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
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
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert outline node %q: %w", n.Title, err)
		}
	}

	if err := migrateNodeReferencesTx(ctx, tx, migrations); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migrate obsolete outline references: %w", err)
	}

	var filteredDeleteIDs []string
	for _, id := range deleteNodeIDs {
		if strings.TrimSpace(id) != "" {
			filteredDeleteIDs = append(filteredDeleteIDs, id)
		}
	}
	orderedDeleteIDs, err := orderNodeIDsForDeletionTx(ctx, tx, courseID, filteredDeleteIDs)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("order obsolete outline deletes: %w", err)
	}
	for _, id := range orderedDeleteIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM nodes WHERE course_id = ? AND id = ?`, courseID, id); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("delete obsolete outline node %q: %w", id, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE courses SET outline_status = 'ready', updated_at = ? WHERE id = ?
	`, now, courseID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("update course outline status: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert outline: %w", err)
	}
	return nil
}
