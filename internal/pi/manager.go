package pi

import (
	"context"
	"sync"
)

// Manager maintains a single persistent Pi RPC subprocess for the currently active course.
// Switching courses gracefully terminates the previous subprocess before starting the new one.
type Manager struct {
	mu       sync.Mutex
	courseID string
	client   *Client
}

// NewManager creates a course-scoped Pi subprocess manager.
func NewManager() *Manager {
	return &Manager{}
}

// Acquire returns the running Pi client for courseID, starting a new one (and closing any
// previous course's process) when switching courses.
func (m *Manager) Acquire(ctx context.Context, courseID, workDir string) (*Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.client != nil && m.courseID == courseID {
		return m.client, nil
	}
	if m.client != nil {
		_ = m.client.Close()
		m.client = nil
		m.courseID = ""
	}

	c, err := Start(ctx, workDir)
	if err != nil {
		return nil, err
	}
	m.courseID = courseID
	m.client = c
	return c, nil
}

// Active returns the currently active client if it matches courseID.
func (m *Manager) Active(courseID string) *Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.courseID == courseID {
		return m.client
	}
	return nil
}

// Close terminates any running Pi subprocess cleanly.
func (m *Manager) Close() error {
	m.mu.Lock()
	c := m.client
	m.client = nil
	m.courseID = ""
	m.mu.Unlock()

	if c != nil {
		return c.Close()
	}
	return nil
}
