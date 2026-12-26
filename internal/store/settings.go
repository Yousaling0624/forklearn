package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// GetSetting reads a JSON setting value from app_settings by key.
func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var val string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&val)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("get setting %q: %w", key, err)
	}
	return val, true, nil
}

// SetSetting upserts a JSON setting value into app_settings.
func (s *Store) SetSetting(ctx context.Context, key, valueJSON string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO app_settings(key, value_json)
		VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json
	`, key, valueJSON)
	if err != nil {
		return fmt.Errorf("set setting %q: %w", key, err)
	}
	return nil
}
