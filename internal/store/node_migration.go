package store

import (
	"context"
	"database/sql"
	"sort"
)

func resolveNodeMappings(mapping map[string]string) map[string]string {
	if len(mapping) == 0 {
		return nil
	}
	resolved := make(map[string]string, len(mapping))
	for from := range mapping {
		if from == "" {
			continue
		}
		current := from
		seen := map[string]bool{from: true}
		for {
			next, ok := mapping[current]
			if !ok || next == "" || next == current || seen[next] {
				break
			}
			seen[next] = true
			current = next
		}
		if current != from {
			resolved[from] = current
		}
	}
	return resolved
}

// migrateNodeReferencesTx moves user data and node references from folded/deleted node IDs to
// their surviving parent node IDs. It MUST run before the obsolete node rows are deleted because
// messages, quick_asks and exercises reference nodes with ON DELETE CASCADE, and forks reference
// their parent with ON DELETE CASCADE / trunk_ancestor with ON DELETE SET NULL.
func migrateNodeReferencesTx(ctx context.Context, tx *sql.Tx, mapping map[string]string) error {
	resolved := resolveNodeMappings(mapping)
	for from, to := range resolved {
		if from == "" || to == "" || from == to {
			continue
		}
		statements := []struct {
			query string
			args  []any
		}{
			{`UPDATE nodes SET parent_id = ? WHERE parent_id = ?`, []any{to, from}},
			{`UPDATE nodes SET trunk_ancestor_id = ? WHERE trunk_ancestor_id = ?`, []any{to, from}},
			{`UPDATE nodes SET origin_ref_id = ? WHERE origin_ref_id = ?`, []any{to, from}},
			{`UPDATE quick_asks SET node_id = ? WHERE node_id = ?`, []any{to, from}},
			{`UPDATE quick_asks SET target_id = ? WHERE target_id = ?`, []any{to, from}},
			{`UPDATE exercises SET node_id = ? WHERE node_id = ?`, []any{to, from}},
			{`UPDATE messages SET node_id = ? WHERE node_id = ?`, []any{to, from}},
		}
		for _, stmt := range statements {
			if _, err := tx.ExecContext(ctx, stmt.query, stmt.args...); err != nil {
				return err
			}
		}
	}
	return nil
}

// orderNodeIDsForDeletionTx returns ids sorted deepest-first so child rows are removed before
// their parents, keeping cascades predictable.
func orderNodeIDsForDeletionTx(ctx context.Context, tx *sql.Tx, courseID string, ids []string) ([]string, error) {
	if len(ids) <= 1 {
		return ids, nil
	}
	parents := make(map[string]string)
	rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(parent_id, '') FROM nodes WHERE course_id = ?`, courseID)
	if err != nil {
		return ids, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, parentID string
		if err := rows.Scan(&id, &parentID); err != nil {
			return ids, err
		}
		parents[id] = parentID
	}
	if err := rows.Err(); err != nil {
		return ids, err
	}
	depth := func(id string) int {
		depth := 0
		current := id
		seen := map[string]bool{}
		for {
			if seen[current] {
				break
			}
			seen[current] = true
			parentID, ok := parents[current]
			if !ok || parentID == "" {
				break
			}
			depth++
			current = parentID
		}
		return depth
	}
	ordered := append([]string(nil), ids...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return depth(ordered[i]) > depth(ordered[j])
	})
	return ordered, nil
}
