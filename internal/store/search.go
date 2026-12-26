package store

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"forklearn/internal/model"
)

// SearchNodes performs Chinese-friendly hybrid full-text search across node title, summary, and content_md.
// Queries with >= 3 runes use FTS5 trigram matching (with LIKE fallback if no FTS hit);
// queries with 1-2 runes automatically fall back to parameterized LIKE.
// Pass an empty courseID to search across all courses.
func (s *Store) SearchNodes(ctx context.Context, courseID, query string, limit int) ([]model.SearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 30
	}

	if utf8.RuneCountInString(q) >= 3 {
		hits, err := s.searchNodesFTS(ctx, courseID, q, limit)
		if err == nil && len(hits) > 0 {
			return hits, nil
		}
	}
	return s.searchNodesLIKE(ctx, courseID, q, limit)
}

func (s *Store) searchNodesFTS(ctx context.Context, courseID, query string, limit int) ([]model.SearchHit, error) {
	ftsExpr := quoteFTSLiteral(query)
	var (
		sqlStmt string
		args    []any
	)
	if strings.TrimSpace(courseID) != "" {
		sqlStmt = `
			SELECT n.course_id, n.id, n.kind, n.title, n.summary,
			       COALESCE(snippet(nodes_fts, 4, '【', '】', '…', 20), '')
			FROM nodes_fts
			JOIN nodes n ON n.id = nodes_fts.node_id
			WHERE nodes_fts.course_id = ? AND nodes_fts MATCH ?
			ORDER BY bm25(nodes_fts, 0.0, 0.0, 4.0, 2.0, 1.0), n.order_index ASC
			LIMIT ?
		`
		args = []any{courseID, ftsExpr, limit}
	} else {
		sqlStmt = `
			SELECT n.course_id, n.id, n.kind, n.title, n.summary,
			       COALESCE(snippet(nodes_fts, 4, '【', '】', '…', 20), '')
			FROM nodes_fts
			JOIN nodes n ON n.id = nodes_fts.node_id
			WHERE nodes_fts MATCH ?
			ORDER BY bm25(nodes_fts, 0.0, 0.0, 4.0, 2.0, 1.0), n.order_index ASC
			LIMIT ?
		`
		args = []any{ftsExpr, limit}
	}

	rows, err := s.db.QueryContext(ctx, sqlStmt, args...)
	if err != nil {
		return nil, fmt.Errorf("fts search: %w", err)
	}
	defer rows.Close()

	var out []model.SearchHit
	for rows.Next() {
		var h model.SearchHit
		var kindStr string
		if err := rows.Scan(&h.CourseID, &h.NodeID, &kindStr, &h.Title, &h.Summary, &h.Snippet); err != nil {
			return nil, fmt.Errorf("scan fts hit: %w", err)
		}
		h.Kind = model.NodeKind(kindStr)
		if strings.TrimSpace(h.Snippet) == "" {
			h.Snippet = h.Summary
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) searchNodesLIKE(ctx context.Context, courseID, query string, limit int) ([]model.SearchHit, error) {
	escaped := escapeLike(strings.ToLower(query))
	pattern := "%" + escaped + "%"

	var (
		sqlStmt string
		args    []any
	)
	if strings.TrimSpace(courseID) != "" {
		sqlStmt = `
			SELECT course_id, id, kind, title, summary, content_md
			FROM nodes
			WHERE course_id = ?
			  AND (
			      LOWER(title) LIKE ? ESCAPE '\'
			      OR LOWER(summary) LIKE ? ESCAPE '\'
			      OR LOWER(content_md) LIKE ? ESCAPE '\'
			  )
			ORDER BY
			    CASE
			        WHEN LOWER(title) LIKE ? ESCAPE '\' THEN 0
			        WHEN LOWER(summary) LIKE ? ESCAPE '\' THEN 1
			        ELSE 2
			    END,
			    order_index ASC
			LIMIT ?
		`
		args = []any{courseID, pattern, pattern, pattern, pattern, pattern, limit}
	} else {
		sqlStmt = `
			SELECT course_id, id, kind, title, summary, content_md
			FROM nodes
			WHERE LOWER(title) LIKE ? ESCAPE '\'
			   OR LOWER(summary) LIKE ? ESCAPE '\'
			   OR LOWER(content_md) LIKE ? ESCAPE '\'
			ORDER BY
			    CASE
			        WHEN LOWER(title) LIKE ? ESCAPE '\' THEN 0
			        WHEN LOWER(summary) LIKE ? ESCAPE '\' THEN 1
			        ELSE 2
			    END,
			    order_index ASC
			LIMIT ?
		`
		args = []any{pattern, pattern, pattern, pattern, pattern, limit}
	}

	rows, err := s.db.QueryContext(ctx, sqlStmt, args...)
	if err != nil {
		return nil, fmt.Errorf("like search: %w", err)
	}
	defer rows.Close()

	var out []model.SearchHit
	for rows.Next() {
		var h model.SearchHit
		var kindStr, contentMD string
		if err := rows.Scan(&h.CourseID, &h.NodeID, &kindStr, &h.Title, &h.Summary, &contentMD); err != nil {
			return nil, fmt.Errorf("scan like hit: %w", err)
		}
		h.Kind = model.NodeKind(kindStr)
		h.Snippet = extractSnippet(contentMD, h.Summary, query)
		out = append(out, h)
	}
	return out, rows.Err()
}

func quoteFTSLiteral(q string) string {
	return `"` + strings.ReplaceAll(q, `"`, `""`) + `"`
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func extractSnippet(content, summary, query string) string {
	lowerContent := strings.ToLower(content)
	lowerQuery := strings.ToLower(query)
	idx := strings.Index(lowerContent, lowerQuery)
	if idx < 0 {
		if summary != "" {
			return summary
		}
		runes := []rune(strings.TrimSpace(content))
		if len(runes) > 80 {
			return string(runes[:80]) + "…"
		}
		return string(runes)
	}

	// Convert byte offset to rune offset for safe UTF-8 slicing.
	runeStart := utf8.RuneCountInString(content[:idx])
	runeLen := utf8.RuneCountInString(query)
	runes := []rune(content)

	from := max(0, runeStart-20)
	to := min(len(runes), runeStart+runeLen+30)
	snippet := strings.ReplaceAll(string(runes[from:to]), "\n", " ")
	if from > 0 {
		snippet = "…" + snippet
	}
	if to < len(runes) {
		snippet += "…"
	}
	return snippet
}
