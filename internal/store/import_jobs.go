package store

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"forklearn/internal/model"
)

// CourseRawDir returns the raw archive directory for a course's dir_name.
func (s *Store) CourseRawDir(dirName string) string {
	return filepath.Join(s.CourseDir(dirName), "raw")
}

// CourseAssetsDir returns the extracted assets directory for a course's dir_name.
func (s *Store) CourseAssetsDir(dirName string) string {
	return filepath.Join(s.CourseDir(dirName), "assets")
}

// RuntimeDir returns the private portable runtime directory (<data_dir>/runtime).
func (s *Store) RuntimeDir() string {
	return filepath.Join(s.dataDir, "runtime")
}

// UpdateCourseOutlineStatus updates a course's outline_status and updated_at timestamp.
func (s *Store) UpdateCourseOutlineStatus(ctx context.Context, courseID, status string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE courses SET outline_status = ?, updated_at = ? WHERE id = ?
	`, status, time.Now().Unix(), courseID)
	if err != nil {
		return fmt.Errorf("update course outline status: %w", err)
	}
	return nil
}

// CreateImportJob inserts a new asynchronous import job record.
func (s *Store) CreateImportJob(ctx context.Context, job model.ImportJob) error {
	now := time.Now().Unix()
	if job.CreatedAt == 0 {
		job.CreatedAt = now
	}
	if job.UpdatedAt == 0 {
		job.UpdatedAt = now
	}
	if job.Status == "" {
		job.Status = "queued"
	}
	if job.PreferredEngine == "" {
		job.PreferredEngine = "agent"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO import_jobs(
			id, course_id, status, preferred_engine,
			total_files, done_files, current_file, log_text,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		job.ID, job.CourseID, job.Status, job.PreferredEngine,
		job.TotalFiles, job.DoneFiles, job.CurrentFile, job.LogText,
		job.CreatedAt, job.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create import job: %w", err)
	}
	return nil
}

// UpdateImportJob updates progress, status, current file, and log text of an import job.
func (s *Store) UpdateImportJob(ctx context.Context, job model.ImportJob) error {
	job.UpdatedAt = time.Now().Unix()
	_, err := s.db.ExecContext(ctx, `
		UPDATE import_jobs
		SET status = ?, preferred_engine = ?, total_files = ?, done_files = ?,
		    current_file = ?, log_text = ?, updated_at = ?
		WHERE id = ?
	`,
		job.Status, job.PreferredEngine, job.TotalFiles, job.DoneFiles,
		job.CurrentFile, job.LogText, job.UpdatedAt, job.ID,
	)
	if err != nil {
		return fmt.Errorf("update import job: %w", err)
	}
	return nil
}

// GetImportJob retrieves a single import job by ID.
func (s *Store) GetImportJob(ctx context.Context, jobID string) (*model.ImportJob, error) {
	var job model.ImportJob
	err := s.db.QueryRowContext(ctx, `
		SELECT id, course_id, status, preferred_engine,
		       total_files, done_files, current_file, log_text,
		       created_at, updated_at
		FROM import_jobs WHERE id = ?
	`, jobID).Scan(
		&job.ID, &job.CourseID, &job.Status, &job.PreferredEngine,
		&job.TotalFiles, &job.DoneFiles, &job.CurrentFile, &job.LogText,
		&job.CreatedAt, &job.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// ListImportJobs returns import jobs for a course ordered newest first.
func (s *Store) ListImportJobs(ctx context.Context, courseID string) ([]model.ImportJob, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, course_id, status, preferred_engine,
		       total_files, done_files, current_file, log_text,
		       created_at, updated_at
		FROM import_jobs
		WHERE course_id = ?
		ORDER BY created_at DESC, id DESC
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("list import jobs: %w", err)
	}
	defer rows.Close()

	var out []model.ImportJob
	for rows.Next() {
		var job model.ImportJob
		if err := rows.Scan(
			&job.ID, &job.CourseID, &job.Status, &job.PreferredEngine,
			&job.TotalFiles, &job.DoneFiles, &job.CurrentFile, &job.LogText,
			&job.CreatedAt, &job.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan import job: %w", err)
		}
		out = append(out, job)
	}
	return out, rows.Err()
}
