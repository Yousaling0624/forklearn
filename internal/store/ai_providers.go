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

// ListAIProviders returns all saved custom OpenAI-compatible model providers ordered by creation time.
func (s *Store) ListAIProviders(ctx context.Context) ([]model.AIProvider, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, base_url, api_key, models_json, created_at, updated_at
		FROM ai_providers
		ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list ai_providers: %w", err)
	}
	defer rows.Close()

	var out []model.AIProvider
	for rows.Next() {
		var p model.AIProvider
		if err := rows.Scan(&p.ID, &p.Name, &p.BaseURL, &p.APIKey, &p.ModelsJSON, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan ai_provider: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetAIProvider fetches a custom provider by ID.
func (s *Store) GetAIProvider(ctx context.Context, id string) (*model.AIProvider, error) {
	var p model.AIProvider
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, base_url, api_key, models_json, created_at, updated_at
		FROM ai_providers
		WHERE id = ?
	`, id).Scan(&p.ID, &p.Name, &p.BaseURL, &p.APIKey, &p.ModelsJSON, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("ai provider not found: %s", id)
		}
		return nil, fmt.Errorf("get ai_provider %q: %w", id, err)
	}
	return &p, nil
}

// CreateAIProvider inserts a new custom model provider.
func (s *Store) CreateAIProvider(ctx context.Context, p model.AIProvider) error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("provider id cannot be empty")
	}
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("provider name cannot be empty")
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		return errors.New("provider base_url cannot be empty")
	}
	now := time.Now().Unix()
	if p.CreatedAt == 0 {
		p.CreatedAt = now
	}
	if p.UpdatedAt == 0 {
		p.UpdatedAt = now
	}
	if strings.TrimSpace(p.ModelsJSON) == "" {
		p.ModelsJSON = "[]"
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO ai_providers(id, name, base_url, api_key, models_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, p.ID, strings.TrimSpace(p.Name), strings.TrimSpace(p.BaseURL), strings.TrimSpace(p.APIKey), p.ModelsJSON, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert ai_provider: %w", err)
	}
	return nil
}

// UpdateAIProvider updates an existing custom model provider's fields.
func (s *Store) UpdateAIProvider(ctx context.Context, p model.AIProvider) error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("provider id cannot be empty")
	}
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("provider name cannot be empty")
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		return errors.New("provider base_url cannot be empty")
	}
	if strings.TrimSpace(p.ModelsJSON) == "" {
		p.ModelsJSON = "[]"
	}
	p.UpdatedAt = time.Now().Unix()

	res, err := s.db.ExecContext(ctx, `
		UPDATE ai_providers
		SET name = ?, base_url = ?, api_key = ?, models_json = ?, updated_at = ?
		WHERE id = ?
	`, strings.TrimSpace(p.Name), strings.TrimSpace(p.BaseURL), strings.TrimSpace(p.APIKey), p.ModelsJSON, p.UpdatedAt, p.ID)
	if err != nil {
		return fmt.Errorf("update ai_provider: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("ai provider not found: %s", p.ID)
	}
	return nil
}

// DeleteAIProvider removes a custom model provider by ID.
func (s *Store) DeleteAIProvider(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ai_providers WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete ai_provider: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("ai provider not found: %s", id)
	}
	return nil
}
