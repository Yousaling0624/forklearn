package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"forklearn/internal/model"
)

// CreateQuickAsk inserts a new QuickAsk annotation record into quick_asks and returns the persisted row.
func (s *Store) CreateQuickAsk(ctx context.Context, qa model.QuickAsk) (model.QuickAsk, error) {
	if strings.TrimSpace(qa.CourseID) == "" || strings.TrimSpace(qa.NodeID) == "" {
		return model.QuickAsk{}, errors.New("quick_ask requires course_id and node_id")
	}
	if strings.TrimSpace(qa.Question) == "" {
		return model.QuickAsk{}, errors.New("quick_ask question cannot be empty")
	}
	if strings.TrimSpace(qa.ID) == "" {
		qa.ID = "qa_" + randomQuickAskHex(6)
	}
	if qa.TargetType != "lesson" && qa.TargetType != "message" {
		qa.TargetType = "lesson"
	}
	if qa.Occurrence <= 0 {
		qa.Occurrence = 1
	}
	if qa.CreatedAt == 0 {
		qa.CreatedAt = time.Now().UnixMilli()
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO quick_asks(
			id, course_id, node_id, target_type, target_id,
			quote_text, prefix_text, suffix_text, occurrence,
			question, answer_md, engine_used, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		qa.ID, qa.CourseID, qa.NodeID, qa.TargetType, qa.TargetID,
		qa.QuoteText, qa.PrefixText, qa.SuffixText, qa.Occurrence,
		qa.Question, qa.AnswerMD, qa.EngineUsed, qa.CreatedAt,
	)
	if err != nil {
		return model.QuickAsk{}, fmt.Errorf("insert quick_ask: %w", err)
	}
	return qa, nil
}

// DeleteQuickAsk removes a single QuickAsk annotation by ID.
func (s *Store) DeleteQuickAsk(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("quick_ask id cannot be empty")
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM quick_asks WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete quick_ask: %w", err)
	}
	return nil
}

func randomQuickAskHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
