package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const schemaSQL = `
PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;

CREATE TABLE IF NOT EXISTS courses (
    id          TEXT PRIMARY KEY,
    title       TEXT NOT NULL,
    description TEXT DEFAULT '',
    work_dir    TEXT NOT NULL,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS nodes (
    id          TEXT PRIMARY KEY,
    course_id   TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    parent_id   TEXT REFERENCES nodes(id) ON DELETE CASCADE,
    pi_entry_id TEXT DEFAULT '',
    node_type   TEXT NOT NULL CHECK (node_type IN ('trunk', 'sub', 'fork')),
    title       TEXT NOT NULL,
    content_md  TEXT DEFAULT '',
    branch_sum  TEXT DEFAULT '',
    is_done     INTEGER DEFAULT 0,
    order_index INTEGER DEFAULT 0,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_nodes_course_parent ON nodes(course_id, parent_id);
`

// NodeType distinguishes trunk chapters, sub-sections, and forked Q&A branches.
type NodeType string

const (
	NodeTypeTrunk NodeType = "trunk"
	NodeTypeSub   NodeType = "sub"
	NodeTypeFork  NodeType = "fork"
)

// Course represents a learning course and its isolated local workspace.
type Course struct {
	ID          string
	Title       string
	Description string
	WorkDir     string
	CreatedAt   time.Time
}

// Node represents a node in the learning tree (trunk, sub-section, or fork).
type Node struct {
	ID         string
	CourseID   string
	ParentID   string
	PiEntryID  string
	NodeType   NodeType
	Title      string
	ContentMD  string
	BranchSum  string
	IsDone     bool
	OrderIndex int
	CreatedAt  time.Time
	Children   []*Node
}

// Store wraps pure-Go SQLite persistence for courses and learning tree nodes.
type Store struct {
	db *sql.DB
}

// Open initializes (or opens) the SQLite database at dbPath and applies migrations.
func Open(ctx context.Context, dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db directory %s: %w", filepath.Dir(dbPath), err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply sqlite schema: %w", err)
	}

	return &Store{db: db}, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// CreateCourse inserts a new course record.
func (s *Store) CreateCourse(ctx context.Context, c Course) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO courses (id, title, description, work_dir) VALUES (?, ?, ?, ?)`,
		c.ID, c.Title, c.Description, c.WorkDir,
	)
	if err != nil {
		return fmt.Errorf("create course %s: %w", c.ID, err)
	}
	return nil
}

// ListCourses returns all courses ordered by creation time descending.
func (s *Store) ListCourses(ctx context.Context) ([]Course, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, title, description, work_dir, created_at FROM courses ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list courses: %w", err)
	}
	defer rows.Close()

	var courses []Course
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.WorkDir, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan course: %w", err)
		}
		courses = append(courses, c)
	}
	return courses, rows.Err()
}

// GetCourse fetches a course by ID.
func (s *Store) GetCourse(ctx context.Context, id string) (Course, error) {
	var c Course
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, title, description, work_dir, created_at FROM courses WHERE id = ?`,
		id,
	).Scan(&c.ID, &c.Title, &c.Description, &c.WorkDir, &c.CreatedAt)
	if err != nil {
		return Course{}, fmt.Errorf("get course %s: %w", id, err)
	}
	return c, nil
}

// CreateNode inserts a new node into the learning tree.
func (s *Store) CreateNode(ctx context.Context, n Node) error {
	var parentID any
	if n.ParentID != "" {
		parentID = n.ParentID
	}
	done := 0
	if n.IsDone {
		done = 1
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO nodes (id, course_id, parent_id, pi_entry_id, node_type, title, content_md, branch_sum, is_done, order_index)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.CourseID, parentID, n.PiEntryID, string(n.NodeType), n.Title, n.ContentMD, n.BranchSum, done, n.OrderIndex,
	)
	if err != nil {
		return fmt.Errorf("create node %s: %w", n.ID, err)
	}
	return nil
}

// GetNode retrieves a single node by ID.
func (s *Store) GetNode(ctx context.Context, id string) (*Node, error) {
	var n Node
	var parentID sql.NullString
	var nodeType string
	var isDone int

	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, course_id, parent_id, pi_entry_id, node_type, title, content_md, branch_sum, is_done, order_index, created_at
		 FROM nodes WHERE id = ?`,
		id,
	).Scan(
		&n.ID, &n.CourseID, &parentID, &n.PiEntryID, &nodeType,
		&n.Title, &n.ContentMD, &n.BranchSum, &isDone, &n.OrderIndex, &n.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("get node %s: %w", id, err)
	}
	n.ParentID = parentID.String
	n.NodeType = NodeType(nodeType)
	n.IsDone = isDone != 0
	return &n, nil
}

// ListCourseNodes returns all flat nodes belonging to a course ordered by order_index, created_at.
func (s *Store) ListCourseNodes(ctx context.Context, courseID string) ([]*Node, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, course_id, parent_id, pi_entry_id, node_type, title, content_md, branch_sum, is_done, order_index, created_at
		 FROM nodes WHERE course_id = ? ORDER BY order_index ASC, created_at ASC`,
		courseID,
	)
	if err != nil {
		return nil, fmt.Errorf("list nodes for course %s: %w", courseID, err)
	}
	defer rows.Close()

	var nodes []*Node
	for rows.Next() {
		var n Node
		var parentID sql.NullString
		var nodeType string
		var isDone int
		if err := rows.Scan(
			&n.ID, &n.CourseID, &parentID, &n.PiEntryID, &nodeType,
			&n.Title, &n.ContentMD, &n.BranchSum, &isDone, &n.OrderIndex, &n.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		n.ParentID = parentID.String
		n.NodeType = NodeType(nodeType)
		n.IsDone = isDone != 0
		nodes = append(nodes, &n)
	}
	return nodes, rows.Err()
}

// BuildTree converts flat adjacency-list nodes into a rooted forest.
func BuildTree(flat []*Node) []*Node {
	byID := make(map[string]*Node, len(flat))
	for _, n := range flat {
		n.Children = nil
		byID[n.ID] = n
	}

	var roots []*Node
	for _, n := range flat {
		if n.ParentID == "" {
			roots = append(roots, n)
			continue
		}
		if parent, ok := byID[n.ParentID]; ok {
			parent.Children = append(parent.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	return roots
}

// UpdateNodeContent updates cached Markdown content and optional Pi entry ID.
func (s *Store) UpdateNodeContent(ctx context.Context, id, contentMD, piEntryID string) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE nodes SET content_md = ?, pi_entry_id = COALESCE(NULLIF(?, ''), pi_entry_id) WHERE id = ?`,
		contentMD, piEntryID, id,
	)
	if err != nil {
		return fmt.Errorf("update node content %s: %w", id, err)
	}
	return nil
}

// MarkNodeDone sets the completion state of a node.
func (s *Store) MarkNodeDone(ctx context.Context, id string, done bool) error {
	v := 0
	if done {
		v = 1
	}
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET is_done = ? WHERE id = ?`, v, id)
	if err != nil {
		return fmt.Errorf("mark node done %s: %w", id, err)
	}
	return nil
}

// SetBranchSummary stores the distilled branch summary when returning to the trunk.
func (s *Store) SetBranchSummary(ctx context.Context, id, summary string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET branch_sum = ? WHERE id = ?`, summary, id)
	if err != nil {
		return fmt.Errorf("set branch summary %s: %w", id, err)
	}
	return nil
}
