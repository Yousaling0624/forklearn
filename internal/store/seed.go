package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"forklearn/resources/seed"
)

const (
	builtinSeedSettingKey   = "builtin_seed_v1"
	builtinSeedSettingValue = `{"version":1}`
)

type seedBundle struct {
	Course    seedCourse     `json:"course"`
	Nodes     []seedNode     `json:"nodes"`
	Messages  []seedMessage  `json:"messages"`
	QuickAsks []seedQuickAsk `json:"quick_asks"`
	Exercises []seedExercise `json:"exercises"`
}

type seedCourse struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	DirName       string `json:"dir_name"`
	OutlineStatus string `json:"outline_status"`
	IsBuiltinSeed bool   `json:"is_builtin_seed"`
}

type seedNode struct {
	ID              string `json:"id"`
	ParentID        string `json:"parent_id"`
	TrunkAncestorID string `json:"trunk_ancestor_id"`
	Kind            string `json:"kind"`
	OrderIndex      int    `json:"order_index"`
	Title           string `json:"title"`
	Summary         string `json:"summary"`
	ObjectivesJSON  string `json:"objectives_json"`
	SourceFile      string `json:"source_file"`
	ContentMD       string `json:"content_md"`
	GenStatus       string `json:"gen_status"`
	LearnStatus     string `json:"learn_status"`
	OriginType      string `json:"origin_type"`
	OriginRefID     string `json:"origin_ref_id"`
	QuoteText       string `json:"quote_text"`
	QuoteAnchorJSON string `json:"quote_anchor_json"`
}

type seedMessage struct {
	ID         string `json:"id"`
	NodeID     string `json:"node_id"`
	Role       string `json:"role"`
	ContentMD  string `json:"content_md"`
	EngineUsed string `json:"engine_used"`
}

type seedQuickAsk struct {
	ID         string `json:"id"`
	NodeID     string `json:"node_id"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	QuoteText  string `json:"quote_text"`
	PrefixText string `json:"prefix_text"`
	SuffixText string `json:"suffix_text"`
	Occurrence int    `json:"occurrence"`
	Question   string `json:"question"`
	AnswerMD   string `json:"answer_md"`
	EngineUsed string `json:"engine_used"`
}

type seedExercise struct {
	ID          string `json:"id"`
	NodeID      string `json:"node_id"`
	Origin      string `json:"origin"`
	QType       string `json:"q_type"`
	Difficulty  string `json:"difficulty"`
	StemMD      string `json:"stem_md"`
	OptionsJSON string `json:"options_json"`
	AnswerMD    string `json:"answer_md"`
	AnalysisMD  string `json:"analysis_md"`
	Status      string `json:"status"`
}

type outlineEntry struct {
	NodeID    string `json:"node_id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	File      string `json:"file"`
}

// EnsureBuiltinSeed populates the built-in onboarding course《Transformer 与注意力机制精读》
// once in a fresh database, and materializes its read-only materials/ files on disk.
// A persisted setting records that seed handling has completed, so deleting all courses
// later does not cause the seed to be imported again.
func (s *Store) EnsureBuiltinSeed(ctx context.Context) (bool, error) {
	s.seedMu.Lock()
	defer s.seedMu.Unlock()

	recorded, err := s.builtinSeedRecorded(ctx)
	if err != nil {
		return false, err
	}
	if recorded {
		return false, nil
	}

	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM courses`).Scan(&count); err != nil {
		return false, fmt.Errorf("count courses: %w", err)
	}
	if count > 0 {
		// Existing installations predate the marker. Record completion without
		// unexpectedly injecting the seed into a populated database.
		if err := s.SetSetting(ctx, builtinSeedSettingKey, builtinSeedSettingValue); err != nil {
			return false, err
		}
		return false, nil
	}

	var bundle seedBundle
	if err := json.Unmarshal(seed.TransformerCourseJSON, &bundle); err != nil {
		return false, fmt.Errorf("parse transformer_course.json: %w", err)
	}

	courseDir := s.CourseDir(bundle.Course.DirName)
	if err := ensureCourseDiskDirs(courseDir); err != nil {
		return false, err
	}

	// Build materials/source.md, per-section markdown files, and outline.json with exact line numbers.
	lineRanges, err := materializeSeedMaterials(courseDir, bundle)
	if err != nil {
		return false, fmt.Errorf("materialize seed materials: %w", err)
	}

	now := time.Now().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var marker string
	switch err := tx.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, builtinSeedSettingKey).Scan(&marker); {
	case err == nil:
		return false, nil
	case !errors.Is(err, sql.ErrNoRows):
		return false, fmt.Errorf("check seed marker: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM courses`).Scan(&count); err != nil {
		return false, fmt.Errorf("recheck courses before seed: %w", err)
	}
	if count > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO app_settings(key, value_json)
			VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json
		`, builtinSeedSettingKey, builtinSeedSettingValue); err != nil {
			return false, fmt.Errorf("record existing seed state: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return false, fmt.Errorf("commit existing seed state: %w", err)
		}
		return false, nil
	}

	seedFlag := 0
	if bundle.Course.IsBuiltinSeed {
		seedFlag = 1
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO courses(id, title, description, dir_name, outline_status, is_builtin_seed, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, bundle.Course.ID, bundle.Course.Title, bundle.Course.Description, bundle.Course.DirName, bundle.Course.OutlineStatus, seedFlag, now, now); err != nil {
		return false, fmt.Errorf("insert seed course: %w", err)
	}

	for i, n := range bundle.Nodes {
		objectives := n.ObjectivesJSON
		if objectives == "" {
			objectives = "[]"
		}
		originType := n.OriginType
		if originType == "" {
			originType = "node"
		}
		anchorJSON := n.QuoteAnchorJSON
		if anchorJSON == "" {
			anchorJSON = "{}"
		}
		lr := lineRanges[n.ID]
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO nodes(
				id, course_id, parent_id, trunk_ancestor_id, kind, order_index,
				title, summary, objectives_json,
				source_file, source_start_line, source_end_line, content_md,
				is_fallback_node, gen_status, gen_error, learn_status,
				origin_type, origin_ref_id, quote_text, quote_anchor_json,
				created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, '', ?, ?, ?, ?, ?, ?, ?)
		`,
			n.ID, bundle.Course.ID, nullableString(n.ParentID), nullableString(n.TrunkAncestorID),
			n.Kind, n.OrderIndex, n.Title, n.Summary, objectives,
			n.SourceFile, lr[0], lr[1], n.ContentMD,
			n.GenStatus, n.LearnStatus,
			originType, n.OriginRefID, n.QuoteText, anchorJSON,
			now+int64(i), now+int64(i),
		); err != nil {
			return false, fmt.Errorf("insert seed node %s: %w", n.ID, err)
		}
	}

	for i, m := range bundle.Messages {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO messages(id, node_id, role, content_md, engine_used, pi_entry_id, is_offline_fallback, created_at)
			VALUES (?, ?, ?, ?, ?, '', 0, ?)
		`, m.ID, m.NodeID, m.Role, m.ContentMD, m.EngineUsed, now+int64(i)); err != nil {
			return false, fmt.Errorf("insert seed message %s: %w", m.ID, err)
		}
	}

	for i, qa := range bundle.QuickAsks {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO quick_asks(id, course_id, node_id, target_type, target_id, quote_text, prefix_text, suffix_text, occurrence, question, answer_md, engine_used, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, qa.ID, bundle.Course.ID, qa.NodeID, qa.TargetType, qa.TargetID, qa.QuoteText, qa.PrefixText, qa.SuffixText, qa.Occurrence, qa.Question, qa.AnswerMD, qa.EngineUsed, now+int64(i)); err != nil {
			return false, fmt.Errorf("insert seed quick_ask %s: %w", qa.ID, err)
		}
	}

	for i, ex := range bundle.Exercises {
		opts := ex.OptionsJSON
		if opts == "" {
			opts = "[]"
		}
		hash := sha256.Sum256([]byte(strings.TrimSpace(ex.StemMD)))
		dedup := hex.EncodeToString(hash[:16])
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO exercises(
				id, course_id, node_id, parent_exercise_id, origin, q_type, difficulty,
				stem_md, options_json, answer_md, analysis_md, user_answer, ai_feedback_md, status, dedup_hash, created_at, updated_at
			) VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, '', '', ?, ?, ?, ?)
		`, ex.ID, bundle.Course.ID, ex.NodeID, ex.Origin, ex.QType, ex.Difficulty, ex.StemMD, opts, ex.AnswerMD, ex.AnalysisMD, ex.Status, dedup, now+int64(i), now+int64(i)); err != nil {
			return false, fmt.Errorf("insert seed exercise %s: %w", ex.ID, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO app_settings(key, value_json)
		VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json
	`, builtinSeedSettingKey, builtinSeedSettingValue); err != nil {
		return false, fmt.Errorf("record seed completion: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit seed tx: %w", err)
	}
	return true, nil
}

func (s *Store) builtinSeedRecorded(ctx context.Context) (bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, builtinSeedSettingKey).Scan(&value)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return false, fmt.Errorf("check seed marker: %w", err)
}

func materializeSeedMaterials(courseDir string, bundle seedBundle) (map[string][2]int, error) {
	materialsDir := filepath.Join(courseDir, "materials")
	sectionsDir := filepath.Join(materialsDir, "sections")

	var (
		sourceLines []string
		lineRanges  = make(map[string][2]int)
		outline     []outlineEntry
	)

	for _, n := range bundle.Nodes {
		if n.Kind == "fork" {
			continue
		}
		block := strings.TrimSpace(n.ContentMD)
		if block == "" {
			continue
		}
		if len(sourceLines) > 0 {
			sourceLines = append(sourceLines, "")
		}
		startLine := len(sourceLines) + 1
		blockLines := strings.Split(block, "\n")
		sourceLines = append(sourceLines, blockLines...)
		endLine := len(sourceLines)
		lineRanges[n.ID] = [2]int{startLine, endLine}

		secFile := fmt.Sprintf("%s.md", n.ID)
		if err := os.WriteFile(filepath.Join(sectionsDir, secFile), []byte(block+"\n"), 0o644); err != nil {
			return nil, fmt.Errorf("write section %s: %w", secFile, err)
		}
		outline = append(outline, outlineEntry{
			NodeID:    n.ID,
			Kind:      n.Kind,
			Title:     n.Title,
			StartLine: startLine,
			EndLine:   endLine,
			File:      "sections/" + secFile,
		})
	}

	sourceContent := strings.Join(sourceLines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(materialsDir, "source.md"), []byte(sourceContent), 0o644); err != nil {
		return nil, fmt.Errorf("write materials/source.md: %w", err)
	}

	outlineBytes, err := json.MarshalIndent(outline, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal outline.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(materialsDir, "outline.json"), append(outlineBytes, '\n'), 0o644); err != nil {
		return nil, fmt.Errorf("write materials/outline.json: %w", err)
	}

	return lineRanges, nil
}
