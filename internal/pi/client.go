package pi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// ReadOnlyTools strictly locks Pi to read-only inspection of course materials.
const ReadOnlyTools = "read,grep,find,ls"

// Event represents a JSONL RPC event emitted by Pi on stdout.
type Event struct {
	Type     string          `json:"type"`
	Delta    string          `json:"delta,omitempty"`
	ToolName string          `json:"toolName,omitempty"`
	EntryID  string          `json:"entryId,omitempty"`
	Summary  string          `json:"summary,omitempty"`
	Error    string          `json:"error,omitempty"`
	Raw      json.RawMessage `json:"-"`
}

// Command represents a JSONL RPC request sent to Pi on stdin.
type Command struct {
	Type    string `json:"type"`
	Message string `json:"message,omitempty"`
	EntryID string `json:"entryId,omitempty"`
}

// Client manages a persistent `pi --mode rpc` child process for a single course workspace.
type Client struct {
	mu          sync.Mutex
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	cancel      context.CancelFunc
	docsDir     string
	sessionPath string
	events      chan Event
	done        chan struct{}
}

// Start launches a course-scoped Pi RPC subprocess locked to read-only tools.
func Start(parentCtx context.Context, courseWorkDir string) (*Client, error) {
	if courseWorkDir == "" {
		return nil, errors.New("course work dir is required")
	}

	docsDir := filepath.Join(courseWorkDir, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create pi docs dir %s: %w", docsDir, err)
	}
	sessionPath := filepath.Join(courseWorkDir, "session.jsonl")

	ctx, cancel := context.WithCancel(parentCtx)
	cmd := exec.CommandContext(
		ctx,
		"pi",
		"--mode", "rpc",
		"--tools", ReadOnlyTools,
		"--session", sessionPath,
	)
	cmd.Dir = docsDir

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open pi stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open pi stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start pi rpc process in %s: %w", docsDir, err)
	}

	c := &Client{
		cmd:         cmd,
		stdin:       stdin,
		cancel:      cancel,
		docsDir:     docsDir,
		sessionPath: sessionPath,
		events:      make(chan Event, 128),
		done:        make(chan struct{}),
	}

	go c.readLoop(stdout)
	return c, nil
}

func (c *Client) readLoop(r io.Reader) {
	defer close(c.events)
	defer close(c.done)

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		ev.Raw = append(json.RawMessage(nil), line...)
		c.events <- ev
	}
}

// Events returns the read-only stream of parsed Pi RPC events.
func (c *Client) Events() <-chan Event {
	return c.events
}

// Send writes a JSONL command to the Pi subprocess stdin.
func (c *Client) Send(cmd Command) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.stdin == nil {
		return errors.New("pi client is closed")
	}

	payload, err := json.Marshal(cmd)
	if err != nil {
		return fmt.Errorf("marshal pi command %s: %w", cmd.Type, err)
	}
	payload = append(payload, '\n')

	if _, err := c.stdin.Write(payload); err != nil {
		return fmt.Errorf("write pi command %s: %w", cmd.Type, err)
	}
	return nil
}

// SwitchBranch moves Pi's active session pointer to a specific JSONL entry ID.
func (c *Client) SwitchBranch(entryID string) error {
	if err := c.Send(Command{Type: "navigate_tree", EntryID: entryID}); err != nil {
		return fmt.Errorf("switch pi branch %s: %w", entryID, err)
	}
	return nil
}

// RequestBranchSummary asks Pi to summarize a branch when returning to the trunk.
func (c *Client) RequestBranchSummary(entryID string) error {
	if err := c.Send(Command{Type: "branch_summary", EntryID: entryID}); err != nil {
		return fmt.Errorf("request pi branch summary %s: %w", entryID, err)
	}
	return nil
}

// Prompt sends a user prompt on the currently selected session branch.
func (c *Client) Prompt(message string) error {
	if err := c.Send(Command{Type: "prompt", Message: message}); err != nil {
		return fmt.Errorf("send pi prompt: %w", err)
	}
	return nil
}

// Close gracefully terminates the Pi subprocess and waits for exit to avoid zombie processes.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if c.stdin != nil {
		_ = c.stdin.Close()
		c.stdin = nil
	}
	c.mu.Unlock()

	if c.cancel != nil {
		c.cancel()
	}
	if c.cmd != nil {
		_ = c.cmd.Wait()
	}
	<-c.done
	return nil
}
