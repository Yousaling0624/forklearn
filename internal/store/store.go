package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"forklearn/internal/config"
	"forklearn/internal/model"

	_ "modernc.org/sqlite"
)

// Store wraps the SQLite database handle and the active ForkLearn data directory.
type Store struct {
	db      *sql.DB
	dataDir string
	seedMu  sync.Mutex
}

// Open initializes the SQLite database inside dataDir with WAL, foreign keys, and FTS5 migrations.
func Open(ctx context.Context, dataDir string) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("dataDir cannot be empty")
	}
	absDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("abs dataDir: %w", err)
	}
	if err := config.EnsureDataLayout(absDir); err != nil {
		return nil, err
	}

	dbPath := filepath.Join(absDir, "forklearn.db")
	dsn := buildSQLiteDSN(dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single writer connection keeps WAL & foreign keys deterministic without lock contention.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := applyPragmas(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := runMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &Store{
		db:      db,
		dataDir: absDir,
	}
	if err := s.recoverCourseDeleteStaging(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := s.RepairMisplacedSectionChapters(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func buildSQLiteDSN(dbPath string) string {
	slashPath := filepath.ToSlash(dbPath)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	u := url.URL{
		Scheme: "file",
		Path:   slashPath,
	}
	q := u.Query()
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(ON)")
	q.Add("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()
	return u.String()
}

func applyPragmas(ctx context.Context, db *sql.DB) error {
	for _, stmt := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt, err)
		}
	}
	return nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DB exposes the underlying *sql.DB for advanced package queries and tests.
func (s *Store) DB() *sql.DB {
	return s.db
}

// DataDir returns the root data directory backing this store.
func (s *Store) DataDir() string {
	return s.dataDir
}

// CourseDir returns the on-disk root directory for a course's dir_name.
func (s *Store) CourseDir(dirName string) string {
	return filepath.Join(s.dataDir, "courses", dirName)
}

// CourseMaterialsDir returns the read-only materials directory for a course.
func (s *Store) CourseMaterialsDir(dirName string) string {
	return filepath.Join(s.CourseDir(dirName), "materials")
}

// ListCourses returns all courses ordered by creation time descending (builtin seed last if newer courses exist).
func (s *Store) ListCourses(ctx context.Context) ([]model.Course, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, description, dir_name, outline_status, is_builtin_seed, created_at, updated_at
		FROM courses
		ORDER BY created_at DESC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list courses: %w", err)
	}
	defer rows.Close()

	var out []model.Course
	for rows.Next() {
		var c model.Course
		var seedInt int
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.DirName, &c.OutlineStatus, &seedInt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan course: %w", err)
		}
		c.IsBuiltinSeed = seedInt != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCourse fetches a course by ID.
func (s *Store) GetCourse(ctx context.Context, courseID string) (*model.Course, error) {
	var c model.Course
	var seedInt int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, title, description, dir_name, outline_status, is_builtin_seed, created_at, updated_at
		FROM courses WHERE id = ?
	`, courseID).Scan(&c.ID, &c.Title, &c.Description, &c.DirName, &c.OutlineStatus, &seedInt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	c.IsBuiltinSeed = seedInt != 0
	return &c, nil
}

// CreateCourse inserts a new course and creates its standard disk directories (raw, materials, assets).
func (s *Store) CreateCourse(ctx context.Context, c model.Course) error {
	now := time.Now().Unix()
	if c.CreatedAt == 0 {
		c.CreatedAt = now
	}
	if c.UpdatedAt == 0 {
		c.UpdatedAt = now
	}
	if c.OutlineStatus == "" {
		c.OutlineStatus = "idle"
	}
	if c.DirName == "" {
		c.DirName = c.ID
	}

	if err := ensureCourseDiskDirs(s.CourseDir(c.DirName)); err != nil {
		return err
	}

	seedInt := 0
	if c.IsBuiltinSeed {
		seedInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO courses(id, title, description, dir_name, outline_status, is_builtin_seed, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.Title, c.Description, c.DirName, c.OutlineStatus, seedInt, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert course: %w", err)
	}
	return nil
}

// DeleteCourse transactionally removes a course (cascading nodes, messages, quick_asks, exercises, nodes_fts)
// and deletes its on-disk directory under courses/<dir_name>.
func (s *Store) DeleteCourse(ctx context.Context, courseID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete course: %w", err)
	}

	var dirName string
	err = tx.QueryRowContext(ctx, `SELECT dir_name FROM courses WHERE id = ?`, courseID).Scan(&dirName)
	if err != nil {
		_ = tx.Rollback()
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("course not found: %s", courseID)
		}
		return fmt.Errorf("lookup course dir_name: %w", err)
	}

	coursePath, err := s.courseDirForDelete(dirName)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	stagedPath, err := s.stageCourseDirForDeletion(dirName, coursePath)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM courses WHERE id = ?`, courseID); err != nil {
		_ = tx.Rollback()
		return restoreStagedCourseDir(coursePath, stagedPath, fmt.Errorf("delete course rows: %w", err))
	}
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		return restoreStagedCourseDir(coursePath, stagedPath, fmt.Errorf("commit delete course: %w", err))
	}

	if stagedPath != "" {
		// The database delete has committed. A failed best-effort cleanup must not
		// turn a completed deletion into an error; the next Open retries it.
		_ = os.RemoveAll(stagedPath)
		_ = os.Remove(filepath.Dir(stagedPath))
		_ = os.Remove(filepath.Join(s.dataDir, "courses", ".trash"))
	}
	return nil
}

func (s *Store) courseDirForDelete(dirName string) (string, error) {
	if strings.TrimSpace(dirName) == "" {
		return "", nil
	}
	if dirName != filepath.Base(dirName) ||
		dirName == "." ||
		dirName == ".." ||
		strings.EqualFold(dirName, ".trash") {
		return "", fmt.Errorf("unsafe course dir_name %q", dirName)
	}
	coursesRoot := filepath.Join(s.dataDir, "courses")
	coursePath := filepath.Join(coursesRoot, dirName)
	rel, err := filepath.Rel(coursesRoot, coursePath)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe course dir_name %q", dirName)
	}
	return coursePath, nil
}

func (s *Store) stageCourseDirForDeletion(dirName, coursePath string) (string, error) {
	if coursePath == "" {
		return "", nil
	}
	if _, err := os.Lstat(coursePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("stat course directory %s: %w", coursePath, err)
	}
	slotDir := filepath.Join(s.dataDir, "courses", ".trash", dirName)
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		return "", fmt.Errorf("create course delete staging directory: %w", err)
	}
	stagedPath := filepath.Join(slotDir, fmt.Sprintf("%d-%s", time.Now().UnixNano(), randomStoreHex(8)))
	if err := os.Rename(coursePath, stagedPath); err != nil {
		return "", fmt.Errorf("stage course directory %s for deletion: %w", coursePath, err)
	}
	return stagedPath, nil
}

func restoreStagedCourseDir(coursePath, stagedPath string, cause error) error {
	if stagedPath == "" {
		return cause
	}
	if err := os.Rename(stagedPath, coursePath); err != nil {
		return errors.Join(cause, fmt.Errorf("restore course directory %s: %w", coursePath, err))
	}
	_ = os.Remove(filepath.Dir(stagedPath))
	return cause
}

func (s *Store) recoverCourseDeleteStaging(ctx context.Context) error {
	trashDir := filepath.Join(s.dataDir, "courses", ".trash")
	slots, err := os.ReadDir(trashDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read course delete staging: %w", err)
	}
	for _, slot := range slots {
		if !slot.IsDir() {
			_ = os.Remove(filepath.Join(trashDir, slot.Name()))
			continue
		}
		dirName := slot.Name()
		coursePath, err := s.courseDirForDelete(dirName)
		if err != nil {
			return err
		}
		slotDir := filepath.Join(trashDir, dirName)
		staged, err := os.ReadDir(slotDir)
		if err != nil {
			return fmt.Errorf("read course delete slot %s: %w", dirName, err)
		}
		var referenced int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM courses WHERE dir_name = ?`, dirName).Scan(&referenced); err != nil {
			return fmt.Errorf("check staged course %s: %w", dirName, err)
		}
		if referenced > 0 && len(staged) > 0 {
			if _, statErr := os.Lstat(coursePath); errors.Is(statErr, os.ErrNotExist) {
				stagedPath := filepath.Join(slotDir, staged[0].Name())
				if err := os.Rename(stagedPath, coursePath); err != nil {
					return fmt.Errorf("restore staged course directory %s: %w", coursePath, err)
				}
			}
		}
		_ = os.RemoveAll(slotDir)
	}
	_ = os.Remove(trashDir)
	return nil
}

// CreateNode inserts a new node row into the nodes table (and triggers FTS5 indexing).
func (s *Store) CreateNode(ctx context.Context, n model.Node) error {
	now := time.Now().Unix()
	if n.CreatedAt == 0 {
		n.CreatedAt = now
	}
	if n.UpdatedAt == 0 {
		n.UpdatedAt = now
	}
	if n.Kind == "" {
		n.Kind = model.NodeKindSection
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

	_, err := s.db.ExecContext(ctx, `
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
		return fmt.Errorf("insert node: %w", err)
	}
	return nil
}

// ListNodes returns all nodes for a course ordered by kind hierarchy and order_index.
func (s *Store) ListNodes(ctx context.Context, courseID string) ([]model.Node, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			id, course_id, COALESCE(parent_id, ''), COALESCE(trunk_ancestor_id, ''),
			kind, order_index, title, summary, objectives_json,
			source_file, source_start_line, source_end_line, content_md,
			is_fallback_node, gen_status, gen_error, learn_status,
			origin_type, origin_ref_id, quote_text, quote_anchor_json,
			pi_session_file, pi_entry_id, created_at, updated_at
		FROM nodes
		WHERE course_id = ?
		ORDER BY order_index ASC, created_at ASC, id ASC
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	defer rows.Close()

	var out []model.Node
	for rows.Next() {
		var n model.Node
		var kindStr, genStr, learnStr string
		var fallbackInt int
		if err := rows.Scan(
			&n.ID, &n.CourseID, &n.ParentID, &n.TrunkAncestorID,
			&kindStr, &n.OrderIndex, &n.Title, &n.Summary, &n.ObjectivesJSON,
			&n.SourceFile, &n.SourceStartLine, &n.SourceEndLine, &n.ContentMD,
			&fallbackInt, &genStr, &n.GenError, &learnStr,
			&n.OriginType, &n.OriginRefID, &n.QuoteText, &n.QuoteAnchorJSON,
			&n.PiSessionFile, &n.PiEntryID, &n.CreatedAt, &n.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		n.Kind = model.NodeKind(kindStr)
		n.GenStatus = model.GenStatus(genStr)
		n.LearnStatus = model.LearnStatus(learnStr)
		n.IsFallbackNode = fallbackInt != 0
		out = append(out, n)
	}
	return out, rows.Err()
}

// ListMessages returns all conversation messages for a node in chronological order.
func (s *Store) ListMessages(ctx context.Context, nodeID string) ([]model.Message, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, node_id, role, content_md, engine_used, pi_entry_id, is_offline_fallback, created_at
		FROM messages
		WHERE node_id = ?
		ORDER BY created_at ASC, rowid ASC
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer rows.Close()

	var out []model.Message
	for rows.Next() {
		var m model.Message
		var offlineInt int
		if err := rows.Scan(&m.ID, &m.NodeID, &m.Role, &m.ContentMD, &m.EngineUsed, &m.PiEntryID, &offlineInt, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		m.IsOfflineFallback = offlineInt != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListQuickAsks returns all QuickAsk records for a node.
func (s *Store) ListQuickAsks(ctx context.Context, nodeID string) ([]model.QuickAsk, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, course_id, node_id, target_type, target_id, quote_text, prefix_text, suffix_text, occurrence, question, answer_md, engine_used, created_at
		FROM quick_asks
		WHERE node_id = ?
		ORDER BY created_at ASC, id ASC
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("list quick_asks: %w", err)
	}
	defer rows.Close()

	var out []model.QuickAsk
	for rows.Next() {
		var qa model.QuickAsk
		if err := rows.Scan(
			&qa.ID, &qa.CourseID, &qa.NodeID, &qa.TargetType, &qa.TargetID,
			&qa.QuoteText, &qa.PrefixText, &qa.SuffixText, &qa.Occurrence,
			&qa.Question, &qa.AnswerMD, &qa.EngineUsed, &qa.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan quick_ask: %w", err)
		}
		out = append(out, qa)
	}
	return out, rows.Err()
}

// ListExercises returns all exercises for a course (or filtered to a nodeID when non-empty).
func (s *Store) ListExercises(ctx context.Context, courseID, nodeID string) ([]model.Exercise, error) {
	query := `
		SELECT id, course_id, node_id, COALESCE(parent_exercise_id, ''), origin, q_type, difficulty,
		       stem_md, options_json, answer_md, analysis_md, user_answer, ai_feedback_md, status, dedup_hash, created_at, updated_at
		FROM exercises
		WHERE course_id = ?
	`
	args := []any{courseID}
	if strings.TrimSpace(nodeID) != "" {
		query += ` AND node_id = ?`
		args = append(args, nodeID)
	}
	query += ` ORDER BY created_at ASC, id ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list exercises: %w", err)
	}
	defer rows.Close()

	var out []model.Exercise
	for rows.Next() {
		var ex model.Exercise
		if err := rows.Scan(
			&ex.ID, &ex.CourseID, &ex.NodeID, &ex.ParentExerciseID, &ex.Origin, &ex.QType, &ex.Difficulty,
			&ex.StemMD, &ex.OptionsJSON, &ex.AnswerMD, &ex.AnalysisMD, &ex.UserAnswer, &ex.AIFeedbackMD,
			&ex.Status, &ex.DedupHash, &ex.CreatedAt, &ex.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan exercise: %w", err)
		}
		out = append(out, ex)
	}
	return out, rows.Err()
}

func ensureCourseDiskDirs(courseDir string) error {
	for _, sub := range []string{
		courseDir,
		filepath.Join(courseDir, "raw"),
		filepath.Join(courseDir, "materials"),
		filepath.Join(courseDir, "materials", "sections"),
		filepath.Join(courseDir, "assets"),
	} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return fmt.Errorf("create course dir %s: %w", sub, err)
		}
	}
	return nil
}

func nullableString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
