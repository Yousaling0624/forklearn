package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type migration struct {
	version int
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		sql: `
-- 1. Schema version tracking
CREATE TABLE IF NOT EXISTS schema_migrations (
    version     INTEGER PRIMARY KEY,
    applied_at  INTEGER NOT NULL
);

-- 2. Courses
CREATE TABLE IF NOT EXISTS courses (
    id              TEXT PRIMARY KEY,
    title           TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    dir_name        TEXT NOT NULL UNIQUE,
    outline_status  TEXT NOT NULL DEFAULT 'idle',
    is_builtin_seed INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

-- 3. Async import jobs
CREATE TABLE IF NOT EXISTS import_jobs (
    id               TEXT PRIMARY KEY,
    course_id        TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    status           TEXT NOT NULL,
    preferred_engine TEXT NOT NULL DEFAULT 'auto',
    total_files      INTEGER NOT NULL DEFAULT 0,
    done_files       INTEGER NOT NULL DEFAULT 0,
    current_file     TEXT NOT NULL DEFAULT '',
    log_text         TEXT NOT NULL DEFAULT '',
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);

-- 4. Four-level learning tree nodes (root / chapter / section / fork)
CREATE TABLE IF NOT EXISTS nodes (
    id                TEXT PRIMARY KEY,
    course_id         TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    parent_id         TEXT REFERENCES nodes(id) ON DELETE CASCADE,
    trunk_ancestor_id TEXT REFERENCES nodes(id) ON DELETE SET NULL,
    kind              TEXT NOT NULL CHECK (kind IN ('root', 'chapter', 'section', 'fork')),
    order_index       INTEGER NOT NULL DEFAULT 0,
    title             TEXT NOT NULL,
    summary           TEXT NOT NULL DEFAULT '',
    objectives_json   TEXT NOT NULL DEFAULT '[]',
    source_file       TEXT NOT NULL DEFAULT '',
    source_start_line INTEGER NOT NULL DEFAULT 0,
    source_end_line   INTEGER NOT NULL DEFAULT 0,
    content_md        TEXT NOT NULL DEFAULT '',
    is_fallback_node  INTEGER NOT NULL DEFAULT 0,
    gen_status        TEXT NOT NULL DEFAULT 'idle',
    gen_error         TEXT NOT NULL DEFAULT '',
    learn_status      TEXT NOT NULL DEFAULT 'todo' CHECK (learn_status IN ('todo', 'learning', 'mastered')),
    origin_type       TEXT NOT NULL DEFAULT 'node',
    origin_ref_id     TEXT NOT NULL DEFAULT '',
    quote_text        TEXT NOT NULL DEFAULT '',
    quote_anchor_json TEXT NOT NULL DEFAULT '{}',
    pi_session_file   TEXT NOT NULL DEFAULT '',
    pi_entry_id       TEXT NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_nodes_course_parent ON nodes(course_id, parent_id, order_index);
CREATE INDEX IF NOT EXISTS idx_nodes_trunk ON nodes(trunk_ancestor_id);

-- 5. FTS5 trigram virtual table for Chinese-friendly full-text search
CREATE VIRTUAL TABLE IF NOT EXISTS nodes_fts USING fts5(
    course_id UNINDEXED,
    node_id UNINDEXED,
    title,
    summary,
    content_md,
    tokenize='trigram'
);

CREATE TRIGGER IF NOT EXISTS nodes_ai AFTER INSERT ON nodes BEGIN
    INSERT INTO nodes_fts(course_id, node_id, title, summary, content_md)
    VALUES (new.course_id, new.id, new.title, new.summary, new.content_md);
END;

CREATE TRIGGER IF NOT EXISTS nodes_ad AFTER DELETE ON nodes BEGIN
    DELETE FROM nodes_fts WHERE node_id = old.id;
END;

CREATE TRIGGER IF NOT EXISTS nodes_au AFTER UPDATE OF course_id, title, summary, content_md ON nodes BEGIN
    DELETE FROM nodes_fts WHERE node_id = old.id;
    INSERT INTO nodes_fts(course_id, node_id, title, summary, content_md)
    VALUES (new.course_id, new.id, new.title, new.summary, new.content_md);
END;

-- 6. Fork conversation messages
CREATE TABLE IF NOT EXISTS messages (
    id                  TEXT PRIMARY KEY,
    node_id             TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    role                TEXT NOT NULL CHECK (role IN ('system', 'user', 'assistant')),
    content_md          TEXT NOT NULL,
    engine_used         TEXT NOT NULL DEFAULT '',
    pi_entry_id         TEXT NOT NULL DEFAULT '',
    is_offline_fallback INTEGER NOT NULL DEFAULT 0,
    created_at          INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_messages_node ON messages(node_id, created_at);

-- 7. QuickAsk inline quote Q&A
CREATE TABLE IF NOT EXISTS quick_asks (
    id          TEXT PRIMARY KEY,
    course_id   TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    node_id     TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('lesson', 'message')),
    target_id   TEXT NOT NULL DEFAULT '',
    quote_text  TEXT NOT NULL,
    prefix_text TEXT NOT NULL DEFAULT '',
    suffix_text TEXT NOT NULL DEFAULT '',
    occurrence  INTEGER NOT NULL DEFAULT 1,
    question    TEXT NOT NULL,
    answer_md   TEXT NOT NULL,
    engine_used TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_quick_asks_node ON quick_asks(node_id, created_at);

-- 8. Textbook examples, exercises & AI variants
CREATE TABLE IF NOT EXISTS exercises (
    id                 TEXT PRIMARY KEY,
    course_id          TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    node_id            TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    parent_exercise_id TEXT REFERENCES exercises(id) ON DELETE SET NULL,
    origin             TEXT NOT NULL CHECK (origin IN ('textbook_example', 'textbook_exercise', 'ai_generated', 'manual')),
    q_type             TEXT NOT NULL CHECK (q_type IN ('single_choice', 'fill_blank', 'derivation')),
    difficulty         TEXT NOT NULL DEFAULT 'medium' CHECK (difficulty IN ('basic', 'medium', 'advanced')),
    stem_md            TEXT NOT NULL,
    options_json       TEXT NOT NULL DEFAULT '[]',
    answer_md          TEXT NOT NULL DEFAULT '',
    analysis_md        TEXT NOT NULL DEFAULT '',
    user_answer        TEXT NOT NULL DEFAULT '',
    ai_feedback_md     TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'unanswered' CHECK (status IN ('unanswered', 'correct', 'review', 'mastered')),
    dedup_hash         TEXT NOT NULL DEFAULT '',
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_exercises_node ON exercises(course_id, node_id);
CREATE INDEX IF NOT EXISTS idx_exercises_dedup ON exercises(course_id, dedup_hash);

-- 9. Custom AI providers & app settings
CREATE TABLE IF NOT EXISTS ai_providers (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    base_url    TEXT NOT NULL,
    api_key     TEXT NOT NULL DEFAULT '',
    models_json TEXT NOT NULL DEFAULT '[]',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS app_settings (
    key         TEXT PRIMARY KEY,
    value_json  TEXT NOT NULL
);
`,
	},
}

func runMigrations(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			applied_at INTEGER NOT NULL
		);
	`); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	for _, m := range migrations {
		var exists int
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, m.version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check migration %d: %w", m.version, err)
		}
		if exists > 0 {
			continue
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`, m.version, time.Now().Unix()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}
	return nil
}
