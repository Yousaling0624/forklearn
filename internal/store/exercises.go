package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"forklearn/internal/model"
)

// GetExercise loads a single exercise by its ID.
func (s *Store) GetExercise(ctx context.Context, id string) (*model.Exercise, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("exercise id cannot be empty")
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, course_id, node_id, COALESCE(parent_exercise_id, ''), origin, q_type, difficulty,
		       stem_md, options_json, answer_md, analysis_md, user_answer, ai_feedback_md, status,
		       dedup_hash, created_at, updated_at
		FROM exercises
		WHERE id = ?
	`, id)
	ex, err := scanExercise(row)
	if err != nil {
		return nil, fmt.Errorf("get exercise %s: %w", id, err)
	}
	return &ex, nil
}

// CreateExercise inserts a single exercise row and returns the persisted record.
func (s *Store) CreateExercise(ctx context.Context, ex model.Exercise) (model.Exercise, error) {
	ex, err := normalizeExerciseForInsert(ex)
	if err != nil {
		return model.Exercise{}, err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO exercises(
			id, course_id, node_id, parent_exercise_id, origin, q_type, difficulty,
			stem_md, options_json, answer_md, analysis_md, user_answer, ai_feedback_md, status,
			dedup_hash, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		ex.ID, ex.CourseID, ex.NodeID, nullExerciseRef(ex.ParentExerciseID), ex.Origin, ex.QType, ex.Difficulty,
		ex.StemMD, ex.OptionsJSON, ex.AnswerMD, ex.AnalysisMD, ex.UserAnswer, ex.AIFeedbackMD, ex.Status,
		ex.DedupHash, ex.CreatedAt, ex.UpdatedAt,
	)
	if err != nil {
		return model.Exercise{}, fmt.Errorf("insert exercise: %w", err)
	}
	return ex, nil
}

// CreateExercisesDedup transactionally inserts exercises while skipping any item whose
// non-empty dedup_hash already exists in the same course (or appeared earlier in items).
func (s *Store) CreateExercisesDedup(ctx context.Context, items []model.Exercise) ([]model.Exercise, int, error) {
	if len(items) == 0 {
		return nil, 0, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("begin create exercises dedup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Collect existing dedup hashes per course_id involved in this batch.
	existingHashes := make(map[string]map[string]bool)
	for _, raw := range items {
		cid := strings.TrimSpace(raw.CourseID)
		if cid == "" {
			continue
		}
		if _, loaded := existingHashes[cid]; loaded {
			continue
		}
		hashSet := make(map[string]bool)
		rows, qErr := tx.QueryContext(ctx, `SELECT dedup_hash FROM exercises WHERE course_id = ? AND dedup_hash != ''`, cid)
		if qErr != nil {
			return nil, 0, fmt.Errorf("load existing dedup hashes: %w", qErr)
		}
		for rows.Next() {
			var h string
			if scanErr := rows.Scan(&h); scanErr != nil {
				_ = rows.Close()
				return nil, 0, fmt.Errorf("scan existing dedup hash: %w", scanErr)
			}
			if h != "" {
				hashSet[h] = true
			}
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			_ = rows.Close()
			return nil, 0, fmt.Errorf("iterate existing dedup hashes: %w", rowsErr)
		}
		if closeErr := rows.Close(); closeErr != nil {
			return nil, 0, fmt.Errorf("close existing dedup hashes: %w", closeErr)
		}
		existingHashes[cid] = hashSet
	}

	var created []model.Exercise
	skipped := 0
	for _, raw := range items {
		ex, normErr := normalizeExerciseForInsert(raw)
		if normErr != nil {
			skipped++
			continue
		}
		if ex.DedupHash != "" {
			if existingHashes[ex.CourseID][ex.DedupHash] {
				skipped++
				continue
			}
		}
		_, execErr := tx.ExecContext(ctx, `
			INSERT INTO exercises(
				id, course_id, node_id, parent_exercise_id, origin, q_type, difficulty,
				stem_md, options_json, answer_md, analysis_md, user_answer, ai_feedback_md, status,
				dedup_hash, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			ex.ID, ex.CourseID, ex.NodeID, nullExerciseRef(ex.ParentExerciseID), ex.Origin, ex.QType, ex.Difficulty,
			ex.StemMD, ex.OptionsJSON, ex.AnswerMD, ex.AnalysisMD, ex.UserAnswer, ex.AIFeedbackMD, ex.Status,
			ex.DedupHash, ex.CreatedAt, ex.UpdatedAt,
		)
		if execErr != nil {
			return nil, skipped, fmt.Errorf("insert exercise %s: %w", ex.ID, execErr)
		}
		if ex.DedupHash != "" {
			if existingHashes[ex.CourseID] == nil {
				existingHashes[ex.CourseID] = make(map[string]bool)
			}
			existingHashes[ex.CourseID][ex.DedupHash] = true
		}
		created = append(created, ex)
	}

	if err := tx.Commit(); err != nil {
		return nil, skipped, fmt.Errorf("commit create exercises dedup: %w", err)
	}
	return created, skipped, nil
}

// ListExercisesByNodeIDs returns all exercises in courseID whose node_id is in nodeIDs.
// If nodeIDs is empty, it returns an empty slice.
func (s *Store) ListExercisesByNodeIDs(ctx context.Context, courseID string, nodeIDs []string) ([]model.Exercise, error) {
	if strings.TrimSpace(courseID) == "" || len(nodeIDs) == 0 {
		return nil, nil
	}
	placeholders := make([]string, 0, len(nodeIDs))
	args := make([]any, 0, len(nodeIDs)+1)
	args = append(args, courseID)
	for _, id := range nodeIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	if len(placeholders) == 0 {
		return nil, nil
	}

	query := fmt.Sprintf(`
		SELECT id, course_id, node_id, COALESCE(parent_exercise_id, ''), origin, q_type, difficulty,
		       stem_md, options_json, answer_md, analysis_md, user_answer, ai_feedback_md, status,
		       dedup_hash, created_at, updated_at
		FROM exercises
		WHERE course_id = ? AND node_id IN (%s)
		ORDER BY created_at ASC, id ASC
	`, strings.Join(placeholders, ","))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list exercises by node ids: %w", err)
	}
	defer rows.Close()

	var out []model.Exercise
	for rows.Next() {
		ex, scanErr := scanExercise(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan exercise: %w", scanErr)
		}
		out = append(out, ex)
	}
	return out, rows.Err()
}

// UpdateExerciseAttempt saves a learner's answer, grading/diagnostic feedback, and resulting status.
func (s *Store) UpdateExerciseAttempt(ctx context.Context, id, userAnswer, aiFeedbackMD, status string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("exercise id cannot be empty")
	}
	status = normalizeExerciseStatus(status)
	now := time.Now().UnixMilli()
	res, err := s.db.ExecContext(ctx, `
		UPDATE exercises
		SET user_answer = ?, ai_feedback_md = ?, status = ?, updated_at = ?
		WHERE id = ?
	`, userAnswer, aiFeedbackMD, status, now, id)
	if err != nil {
		return fmt.Errorf("update exercise attempt: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// UpdateExerciseStatus updates only the mastery status of an exercise.
func (s *Store) UpdateExerciseStatus(ctx context.Context, id, status string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("exercise id cannot be empty")
	}
	status = normalizeExerciseStatus(status)
	now := time.Now().UnixMilli()
	res, err := s.db.ExecContext(ctx, `
		UPDATE exercises
		SET status = ?, updated_at = ?
		WHERE id = ?
	`, status, now, id)
	if err != nil {
		return fmt.Errorf("update exercise status: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteExercise removes an exercise by ID. Any child variants have parent_exercise_id set to NULL.
func (s *Store) DeleteExercise(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("exercise id cannot be empty")
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM exercises WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete exercise: %w", err)
	}
	return nil
}

type exerciseScanner interface {
	Scan(dest ...any) error
}

func scanExercise(sc exerciseScanner) (model.Exercise, error) {
	var ex model.Exercise
	err := sc.Scan(
		&ex.ID, &ex.CourseID, &ex.NodeID, &ex.ParentExerciseID, &ex.Origin, &ex.QType, &ex.Difficulty,
		&ex.StemMD, &ex.OptionsJSON, &ex.AnswerMD, &ex.AnalysisMD, &ex.UserAnswer, &ex.AIFeedbackMD, &ex.Status,
		&ex.DedupHash, &ex.CreatedAt, &ex.UpdatedAt,
	)
	return ex, err
}

func normalizeExerciseForInsert(ex model.Exercise) (model.Exercise, error) {
	ex.CourseID = strings.TrimSpace(ex.CourseID)
	ex.NodeID = strings.TrimSpace(ex.NodeID)
	ex.StemMD = strings.TrimSpace(ex.StemMD)
	if ex.CourseID == "" || ex.NodeID == "" {
		return model.Exercise{}, errors.New("exercise requires course_id and node_id")
	}
	if ex.StemMD == "" {
		return model.Exercise{}, errors.New("exercise stem_md cannot be empty")
	}
	if strings.TrimSpace(ex.ID) == "" {
		ex.ID = "ex_" + randomExerciseHex(6)
	}
	switch ex.Origin {
	case "textbook_example", "textbook_exercise", "ai_generated", "manual":
	default:
		ex.Origin = "manual"
	}
	switch ex.QType {
	case "single_choice", "fill_blank", "derivation":
	default:
		ex.QType = "derivation"
	}
	switch ex.Difficulty {
	case "basic", "medium", "advanced":
	default:
		ex.Difficulty = "medium"
	}
	if strings.TrimSpace(ex.OptionsJSON) == "" {
		ex.OptionsJSON = "[]"
	}
	ex.Status = normalizeExerciseStatus(ex.Status)
	now := time.Now().UnixMilli()
	if ex.CreatedAt == 0 {
		ex.CreatedAt = now
	}
	if ex.UpdatedAt == 0 {
		ex.UpdatedAt = ex.CreatedAt
	}
	return ex, nil
}

func normalizeExerciseStatus(status string) string {
	switch status {
	case "unanswered", "correct", "review", "mastered":
		return status
	default:
		return "unanswered"
	}
}

func nullExerciseRef(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.TrimSpace(s)
}

func randomExerciseHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
