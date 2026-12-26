package curriculum

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/store"
)

// EventKind categorizes lifecycle and streaming events emitted by the lecture queue.
type EventKind string

const (
	EventQueued      EventKind = "queued"
	EventStarted     EventKind = "started"
	EventStreamReset EventKind = "stream_reset"
	EventStreamDelta EventKind = "stream_delta"
	EventRetrying    EventKind = "retrying"
	EventCompleted   EventKind = "completed"
	EventFailed      EventKind = "failed"
	EventCanceled    EventKind = "canceled"
	EventPaused      EventKind = "paused"
	EventResumed     EventKind = "resumed"
	EventProgress    EventKind = "progress"
)

// ProgressSnapshot summarizes full-course lecture generation progress for UI signals.
type ProgressSnapshot struct {
	CourseID      string  `json:"course_id"`
	Total         int     `json:"total"`
	Completed     int     `json:"completed"`
	Failed        int     `json:"failed"`
	Queued        int     `json:"queued"`
	Running       bool    `json:"running"`
	Paused        bool    `json:"paused"`
	CurrentNodeID string  `json:"current_node_id"`
	CurrentTitle  string  `json:"current_title"`
	Percent       float64 `json:"percent"`
	StatusText    string  `json:"status_text"`
}

// Event carries a single queue state transition or streaming Markdown chunk.
type Event struct {
	Kind       EventKind
	CourseID   string
	NodeID     string
	NodeTitle  string
	Delta      string
	ContentMD  string
	Attempt    int
	Error      string
	EngineUsed string
	Progress   ProgressSnapshot
}

// QueueOption configures optional Queue behavior (event callback, backoff tuning, context window).
type QueueOption func(*Queue)

// WithOnEvent registers a callback invoked synchronously on each queue/streaming event.
func WithOnEvent(fn func(Event)) QueueOption {
	return func(q *Queue) {
		q.onEvent = fn
	}
}

// WithBackoff configures base exponential backoff and max retry attempts for 429 rate-limit errors.
func WithBackoff(base time.Duration, maxRetries int) QueueOption {
	return func(q *Queue) {
		if base > 0 {
			q.baseBackoff = base
		}
		if maxRetries >= 0 {
			q.maxRetries = maxRetries
		}
	}
}

// WithContextLines configures how many neighboring lines before/after a node's source range are attached.
func WithContextLines(n int) QueueOption {
	return func(q *Queue) {
		if n >= 0 {
			q.contextLines = n
		}
	}
}

type queueItem struct {
	courseID string
	nodeID   string
}

// Queue manages background AI lecture generation with priority preemption (Promote),
// pause/resume, cancellation, 429 exponential backoff retries, streaming preview events,
// and startup crash recovery.
type Queue struct {
	store        *store.Store
	resolver     EngineResolver
	onEvent      func(Event)
	baseBackoff  time.Duration
	maxRetries   int
	contextLines int

	mu           sync.Mutex
	pending      []queueItem
	paused       bool
	closed       bool
	activeItem   queueItem
	activeTitle  string
	activeCancel context.CancelFunc
	running      bool
	wakeCh       chan struct{}
	wg           sync.WaitGroup
}

// NewQueue creates a priority-preemptible background lecture generation queue.
func NewQueue(st *store.Store, resolver EngineResolver, opts ...QueueOption) *Queue {
	q := &Queue{
		store:        st,
		resolver:     resolver,
		baseBackoff:  1500 * time.Millisecond,
		maxRetries:   3,
		contextLines: 8,
		wakeCh:       make(chan struct{}, 1),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(q)
		}
	}
	return q
}

// SetOnEvent replaces the event listener thread-safely.
func (q *Queue) SetOnEvent(fn func(Event)) {
	q.mu.Lock()
	q.onEvent = fn
	q.mu.Unlock()
}

// RebindStore updates the store pointer after a data-directory switch.
func (q *Queue) RebindStore(st *store.Store) {
	q.mu.Lock()
	if q.activeCancel != nil {
		q.activeCancel()
	}
	q.pending = nil
	q.store = st
	q.mu.Unlock()
}

// RecoverOnStartup restores any nodes left in 'generating' state from an interrupted session
// back to 'queued' so they can be resumed cleanly.
func (q *Queue) RecoverOnStartup(ctx context.Context) (int64, error) {
	q.mu.Lock()
	st := q.store
	q.mu.Unlock()
	if st == nil {
		return 0, errors.New("queue store is nil")
	}
	return st.RecoverInterruptedGeneratingNodes(ctx)
}

// Enqueue adds nodeIDs for courseID to the pending queue (deduplicating already queued/active items),
// sets their gen_status to 'queued' in SQLite (preserving existing content_md), and starts the worker.
func (q *Queue) Enqueue(ctx context.Context, courseID string, nodeIDs []string, force bool) error {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return errors.New("lecture queue is closed")
	}
	st := q.store
	q.mu.Unlock()
	if st == nil {
		return errors.New("queue store is nil")
	}

	nodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		return err
	}
	nodeMap := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	var toAdd []queueItem
	for _, id := range nodeIDs {
		n, ok := nodeMap[id]
		if !ok {
			continue
		}
		if !IsLectureTarget(nodes, n.ID) {
			continue
		}
		if !force && n.GenStatus == model.GenStatusDone {
			continue
		}
		if err := st.UpdateNodeGenStatus(ctx, n.ID, model.GenStatusQueued, ""); err != nil {
			return err
		}
		toAdd = append(toAdd, queueItem{courseID: courseID, nodeID: n.ID})
	}

	q.mu.Lock()
	for _, item := range toAdd {
		if q.activeItem.nodeID == item.nodeID || q.indexOfLocked(item.nodeID) >= 0 {
			continue
		}
		q.pending = append(q.pending, item)
	}
	q.ensureWorkerLocked()
	q.signalLocked()
	q.mu.Unlock()

	if len(toAdd) > 0 {
		q.emit(Event{
			Kind:     EventQueued,
			CourseID: courseID,
			Progress: q.Progress(courseID),
		})
	}
	return nil
}

// EnqueueCourseTargets discovers all lecture targets (all sections + leaf chapters without child sections,
// excluding fallback nodes and non-leaf chapters) for courseID and enqueues them.
// When force is true (e.g. clicking the "生成精讲" primary button), ALL targets are re-queued and
// the queue is resumed immediately while preserving existing content_md until each node succeeds.
func (q *Queue) EnqueueCourseTargets(ctx context.Context, courseID string, force bool) ([]string, error) {
	q.mu.Lock()
	st := q.store
	q.mu.Unlock()
	if st == nil {
		return nil, errors.New("queue store is nil")
	}

	nodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		return nil, err
	}
	targets := LectureTargets(nodes)
	ids := make([]string, 0, len(targets))
	for _, t := range targets {
		if force || t.GenStatus != model.GenStatusDone {
			ids = append(ids, t.ID)
		}
	}

	if force {
		q.mu.Lock()
		q.paused = false
		q.mu.Unlock()
	}

	if len(ids) == 0 {
		q.emit(Event{
			Kind:     EventProgress,
			CourseID: courseID,
			Progress: q.Progress(courseID),
		})
		return nil, nil
	}

	if err := q.Enqueue(ctx, courseID, ids, force); err != nil {
		return nil, err
	}
	return ids, nil
}

// RegenerateNode queues a single target node at the front of the queue while preserving its old content_md
// until the new generation succeeds.
func (q *Queue) RegenerateNode(ctx context.Context, courseID, nodeID string) error {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return errors.New("lecture queue is closed")
	}
	st := q.store
	q.mu.Unlock()
	if st == nil {
		return errors.New("queue store is nil")
	}

	nodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		return err
	}
	if !IsLectureTarget(nodes, nodeID) {
		return fmt.Errorf("节点 %s 不是可精编的讲义目标（仅支持小节或无子节的叶章节）", nodeID)
	}
	if err := st.UpdateNodeGenStatus(ctx, nodeID, model.GenStatusQueued, ""); err != nil {
		return err
	}

	q.mu.Lock()
	q.paused = false
	if q.activeItem.nodeID != nodeID {
		if idx := q.indexOfLocked(nodeID); idx >= 0 {
			q.pending = append(q.pending[:idx], q.pending[idx+1:]...)
		}
		q.pending = append([]queueItem{{courseID: courseID, nodeID: nodeID}}, q.pending...)
	}
	q.ensureWorkerLocked()
	q.signalLocked()
	q.mu.Unlock()

	q.emit(Event{
		Kind:     EventQueued,
		CourseID: courseID,
		NodeID:   nodeID,
		Progress: q.Progress(courseID),
	})
	return nil
}

// Promote moves nodeID to the very front of the pending queue (priority preemption) so it will
// be scheduled immediately after the currently executing node finishes.
// If nodeID is not currently queued in memory but is an eligible unfinished lecture target in SQLite,
// Promote inserts it at the front of the queue and starts the worker.
func (q *Queue) Promote(nodeID string) bool {
	if strings.TrimSpace(nodeID) == "" {
		return false
	}

	q.mu.Lock()
	if q.closed || q.activeItem.nodeID == nodeID {
		q.mu.Unlock()
		return false
	}
	if idx := q.indexOfLocked(nodeID); idx >= 0 {
		if idx > 0 {
			item := q.pending[idx]
			copy(q.pending[1:idx+1], q.pending[0:idx])
			q.pending[0] = item
		}
		q.ensureWorkerLocked()
		q.signalLocked()
		courseID := q.pending[0].courseID
		q.mu.Unlock()
		q.emit(Event{
			Kind:     EventProgress,
			CourseID: courseID,
			NodeID:   nodeID,
			Progress: q.Progress(courseID),
		})
		return true
	}
	st := q.store
	q.mu.Unlock()

	if st == nil {
		return false
	}

	ctx := context.Background()
	node, err := st.GetNode(ctx, nodeID)
	if err != nil {
		return false
	}
	if node.GenStatus == model.GenStatusDone || node.IsFallbackNode {
		return false
	}
	nodes, err := st.ListNodes(ctx, node.CourseID)
	if err != nil || !IsLectureTarget(nodes, node.ID) {
		return false
	}
	_ = st.UpdateNodeGenStatus(ctx, node.ID, model.GenStatusQueued, "")

	q.mu.Lock()
	if q.closed || q.activeItem.nodeID == nodeID {
		q.mu.Unlock()
		return false
	}
	if idx := q.indexOfLocked(nodeID); idx >= 0 {
		if idx > 0 {
			item := q.pending[idx]
			copy(q.pending[1:idx+1], q.pending[0:idx])
			q.pending[0] = item
		}
	} else {
		q.pending = append([]queueItem{{courseID: node.CourseID, nodeID: node.ID}}, q.pending...)
	}
	q.ensureWorkerLocked()
	q.signalLocked()
	q.mu.Unlock()

	q.emit(Event{
		Kind:     EventQueued,
		CourseID: node.CourseID,
		NodeID:   node.ID,
		Progress: q.Progress(node.CourseID),
	})
	return true
}

// Pause pauses scheduling subsequent queued nodes until Resume is called.
func (q *Queue) Pause(courseID string) {
	q.mu.Lock()
	q.paused = true
	if courseID == "" {
		courseID = q.activeItem.courseID
	}
	if courseID == "" && len(q.pending) > 0 {
		courseID = q.pending[0].courseID
	}
	q.mu.Unlock()

	q.emit(Event{
		Kind:     EventPaused,
		CourseID: courseID,
		Progress: q.Progress(courseID),
	})
}

// Resume resumes scheduling queued nodes.
func (q *Queue) Resume(courseID string) {
	q.mu.Lock()
	q.paused = false
	if courseID == "" {
		courseID = q.activeItem.courseID
	}
	if courseID == "" && len(q.pending) > 0 {
		courseID = q.pending[0].courseID
	}
	if len(q.pending) > 0 {
		q.ensureWorkerLocked()
	}
	q.signalLocked()
	q.mu.Unlock()

	q.emit(Event{
		Kind:     EventResumed,
		CourseID: courseID,
		Progress: q.Progress(courseID),
	})
}

// CancelCurrent cancels the currently generating node (if any) without overwriting its saved content_md.
func (q *Queue) CancelCurrent() {
	q.mu.Lock()
	cancel := q.activeCancel
	q.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// CancelCourse drops all pending items for courseID and cancels the active item if it belongs to courseID.
func (q *Queue) CancelCourse(courseID string) {
	q.mu.Lock()
	var kept []queueItem
	for _, it := range q.pending {
		if it.courseID != courseID {
			kept = append(kept, it)
		}
	}
	q.pending = kept
	var cancel context.CancelFunc
	if q.activeItem.courseID == courseID {
		cancel = q.activeCancel
	}
	q.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	q.emit(Event{
		Kind:     EventProgress,
		CourseID: courseID,
		Progress: q.Progress(courseID),
	})
}

// Close cleanly stops the worker goroutine, cancels any in-flight generation, and waits for exit.
func (q *Queue) Close() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.closed = true
	q.pending = nil
	cancel := q.activeCancel
	q.signalLocked()
	q.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	q.wg.Wait()
}

// Progress computes a live ProgressSnapshot for courseID from SQLite target nodes and in-memory queue state.
func (q *Queue) Progress(courseID string) ProgressSnapshot {
	q.mu.Lock()
	st := q.store
	paused := q.paused
	activeItem := q.activeItem
	activeTitle := q.activeTitle
	pendingCount := 0
	for _, it := range q.pending {
		if courseID == "" || it.courseID == courseID {
			pendingCount++
		}
	}
	q.mu.Unlock()

	snap := ProgressSnapshot{
		CourseID: courseID,
		Paused:   paused,
	}
	if activeItem.nodeID != "" && (courseID == "" || activeItem.courseID == courseID) {
		snap.Running = true
		snap.CurrentNodeID = activeItem.nodeID
		snap.CurrentTitle = activeTitle
	}
	if st == nil || strings.TrimSpace(courseID) == "" {
		return snap
	}

	nodes, err := st.ListNodes(context.Background(), courseID)
	if err != nil {
		return snap
	}
	targets := LectureTargets(nodes)
	snap.Total = len(targets)
	for _, t := range targets {
		switch t.GenStatus {
		case model.GenStatusDone:
			snap.Completed++
		case model.GenStatusFailed:
			snap.Failed++
		case model.GenStatusQueued:
			snap.Queued++
		case model.GenStatusGenerating:
			if !snap.Running {
				snap.Running = true
				snap.CurrentNodeID = t.ID
				snap.CurrentTitle = t.Title
			}
		}
	}
	if pendingCount > snap.Queued {
		snap.Queued = pendingCount
	}
	if !snap.Running && pendingCount > 0 && !paused {
		snap.Running = true
	}

	if snap.Total > 0 {
		snap.Percent = float64(snap.Completed) / float64(snap.Total)
		if snap.Percent > 1 {
			snap.Percent = 1
		}
	}

	switch {
	case snap.Total == 0:
		snap.StatusText = "当前课程暂无可精编章节"
	case snap.Paused && (snap.Running || snap.Queued > 0):
		snap.StatusText = fmt.Sprintf("精讲已暂停 %d/%d", snap.Completed, snap.Total)
	case snap.Running && snap.CurrentTitle != "":
		snap.StatusText = fmt.Sprintf("精讲进度 %d/%d · 正在精编：%s", snap.Completed, snap.Total, snap.CurrentTitle)
	case snap.Running || snap.Queued > 0:
		snap.StatusText = fmt.Sprintf("精讲进度 %d/%d · 排队中 %d 节", snap.Completed, snap.Total, snap.Queued)
	case snap.Completed == snap.Total:
		snap.StatusText = fmt.Sprintf("精讲已完成 %d/%d", snap.Completed, snap.Total)
	case snap.Failed > 0:
		snap.StatusText = fmt.Sprintf("精讲进度 %d/%d（失败 %d 节）", snap.Completed, snap.Total, snap.Failed)
	default:
		snap.StatusText = fmt.Sprintf("精讲进度 %d/%d", snap.Completed, snap.Total)
	}
	return snap
}

func (q *Queue) indexOfLocked(nodeID string) int {
	for i, it := range q.pending {
		if it.nodeID == nodeID {
			return i
		}
	}
	return -1
}

func (q *Queue) signalLocked() {
	select {
	case q.wakeCh <- struct{}{}:
	default:
	}
}

func (q *Queue) ensureWorkerLocked() {
	if q.running || q.closed {
		return
	}
	q.running = true
	q.wg.Add(1)
	go q.workerLoop()
}

func (q *Queue) workerLoop() {
	defer func() {
		q.mu.Lock()
		q.running = false
		q.mu.Unlock()
		q.wg.Done()
	}()

	for {
		q.mu.Lock()
		if q.closed {
			q.mu.Unlock()
			return
		}
		if q.paused || len(q.pending) == 0 {
			q.mu.Unlock()
			<-q.wakeCh
			continue
		}
		item := q.pending[0]
		q.pending = q.pending[1:]
		nodeCtx, cancel := context.WithCancel(context.Background())
		q.activeItem = item
		q.activeTitle = ""
		q.activeCancel = cancel
		q.mu.Unlock()

		q.processNode(nodeCtx, item)

		cancel()
		q.mu.Lock()
		q.activeItem = queueItem{}
		q.activeTitle = ""
		q.activeCancel = nil
		q.mu.Unlock()
	}
}

func (q *Queue) processNode(nodeCtx context.Context, item queueItem) {
	q.mu.Lock()
	st := q.store
	resolver := q.resolver
	contextLines := q.contextLines
	baseBackoff := q.baseBackoff
	maxRetries := q.maxRetries
	q.mu.Unlock()

	if st == nil {
		return
	}

	bgCtx := context.Background()
	node, err := st.GetNode(bgCtx, item.nodeID)
	if err != nil {
		return
	}
	course, err := st.GetCourse(bgCtx, node.CourseID)
	if err != nil {
		return
	}

	q.mu.Lock()
	q.activeTitle = node.Title
	q.mu.Unlock()

	prevStatus := node.GenStatus
	materialsDir := st.CourseMaterialsDir(course.DirName)
	sourcePath := filepath.Join(materialsDir, "source.md")
	var sourceMD string
	if raw, readErr := os.ReadFile(sourcePath); readErr == nil {
		sourceMD = string(raw)
	}

	// Stage 1 validation: extract source slice & intercept binary/corrupt old data before touching AI.
	slice, sliceErr := ExtractNodeSourceSlice(sourceMD, *node, contextLines)
	if sliceErr != nil {
		_ = st.UpdateNodeGenStatus(bgCtx, node.ID, model.GenStatusFailed, sliceErr.Error())
		q.clearActive()
		q.emit(Event{
			Kind:      EventFailed,
			CourseID:  node.CourseID,
			NodeID:    node.ID,
			NodeTitle: node.Title,
			Error:     sliceErr.Error(),
			Progress:  q.Progress(node.CourseID),
		})
		return
	}

	var eng ai.Engine
	if resolver != nil {
		eng = resolver()
	}
	if eng == nil {
		errMsg := "当前未配置可用在线 AI 引擎，请在顶栏或设置中配置本地 CLI 或自定义模型源后再生成精讲"
		_ = st.UpdateNodeGenStatus(bgCtx, node.ID, model.GenStatusFailed, errMsg)
		q.clearActive()
		q.emit(Event{
			Kind:      EventFailed,
			CourseID:  node.CourseID,
			NodeID:    node.ID,
			NodeTitle: node.Title,
			Error:     errMsg,
			Progress:  q.Progress(node.CourseID),
		})
		return
	}

	// Mark node as generating in SQLite while preserving existing content_md.
	_ = st.UpdateNodeGenStatus(bgCtx, node.ID, model.GenStatusGenerating, "")
	q.emit(Event{
		Kind:       EventStarted,
		CourseID:   node.CourseID,
		NodeID:     node.ID,
		NodeTitle:  node.Title,
		EngineUsed: eng.ID(),
		Progress:   q.Progress(node.CourseID),
	})

	req := ai.ChatRequest{
		CourseID:        node.CourseID,
		NodeID:          node.ID,
		MaterialsDir:    materialsDir,
		SystemPrompt:    lectureSystemPrompt,
		Prompt:          buildLecturePrompt(*course, *node, slice),
		DisableFallback: true,
		// The lecture prompt already embeds all textbook excerpts; disable CLI workspace tools so
		// agents don't waste dozens of read/ls/grep round-trips exploring the course directory.
		DisableTools: true,
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if nodeCtx.Err() != nil {
			lastErr = nodeCtx.Err()
			break
		}

		// Always emit stream_reset before starting (or retrying) an attempt so stale/failed preview is cleared.
		q.emit(Event{
			Kind:       EventStreamReset,
			CourseID:   node.CourseID,
			NodeID:     node.ID,
			NodeTitle:  node.Title,
			Attempt:    attempt + 1,
			EngineUsed: eng.ID(),
			Progress:   q.Progress(node.CourseID),
		})

		var buf strings.Builder
		engineUsed := eng.ID()
		streamErr := eng.StreamChat(nodeCtx, req, func(ch ai.Chunk) {
			if ch.EngineUsed != "" {
				engineUsed = ch.EngineUsed
			}
			if ch.Reset {
				buf.Reset()
				q.emit(Event{
					Kind:       EventStreamReset,
					CourseID:   node.CourseID,
					NodeID:     node.ID,
					NodeTitle:  node.Title,
					Attempt:    attempt + 1,
					EngineUsed: engineUsed,
					Progress:   q.Progress(node.CourseID),
				})
			}
			if ch.Delta != "" {
				buf.WriteString(ch.Delta)
				q.emit(Event{
					Kind:       EventStreamDelta,
					CourseID:   node.CourseID,
					NodeID:     node.ID,
					NodeTitle:  node.Title,
					Delta:      ch.Delta,
					Attempt:    attempt + 1,
					EngineUsed: engineUsed,
					Progress:   q.Progress(node.CourseID),
				})
			}
		})

		if streamErr == nil {
			finalMD := strings.TrimSpace(buf.String())
			if finalMD == "" {
				streamErr = errors.New("AI 引擎返回了空白讲义内容")
			} else if IsBinaryOrCorruptText(finalMD) {
				streamErr = ErrBinarySourceData
			} else {
				// Persist final lecture content ONLY after full stream succeeds cleanly.
				if saveErr := st.UpdateNodeLectureContent(bgCtx, node.ID, finalMD, "", model.GenStatusDone); saveErr != nil {
					_ = st.UpdateNodeGenStatus(bgCtx, node.ID, model.GenStatusFailed, saveErr.Error())
					q.clearActive()
					q.emit(Event{
						Kind:      EventFailed,
						CourseID:  node.CourseID,
						NodeID:    node.ID,
						NodeTitle: node.Title,
						Error:     saveErr.Error(),
						Progress:  q.Progress(node.CourseID),
					})
					return
				}
				q.clearActive()
				q.emit(Event{
					Kind:       EventCompleted,
					CourseID:   node.CourseID,
					NodeID:     node.ID,
					NodeTitle:  node.Title,
					ContentMD:  finalMD,
					EngineUsed: engineUsed,
					Progress:   q.Progress(node.CourseID),
				})
				return
			}
		}

		lastErr = streamErr
		if nodeCtx.Err() != nil {
			break
		}

		if isRateLimitError(streamErr) && attempt < maxRetries {
			q.emit(Event{
				Kind:       EventRetrying,
				CourseID:   node.CourseID,
				NodeID:     node.ID,
				NodeTitle:  node.Title,
				Attempt:    attempt + 1,
				Error:      streamErr.Error(),
				EngineUsed: engineUsed,
				Progress:   q.Progress(node.CourseID),
			})
			delay := baseBackoff << attempt
			timer := time.NewTimer(delay)
			select {
			case <-nodeCtx.Done():
				timer.Stop()
				lastErr = nodeCtx.Err()
			case <-timer.C:
			}
			continue
		}
		break
	}

	// Handle cancellation vs failure without overwriting existing content_md.
	if nodeCtx.Err() != nil || errors.Is(lastErr, context.Canceled) {
		restoredStatus := model.GenStatusQueued
		if prevStatus == model.GenStatusDone {
			restoredStatus = model.GenStatusDone
		}
		_ = st.UpdateNodeGenStatus(bgCtx, node.ID, restoredStatus, "")
		q.clearActive()
		q.emit(Event{
			Kind:      EventCanceled,
			CourseID:  node.CourseID,
			NodeID:    node.ID,
			NodeTitle: node.Title,
			Progress:  q.Progress(node.CourseID),
		})
		return
	}

	errText := "精讲生成失败"
	if lastErr != nil {
		errText = lastErr.Error()
	}
	_ = st.UpdateNodeGenStatus(bgCtx, node.ID, model.GenStatusFailed, errText)
	q.clearActive()
	q.emit(Event{
		Kind:      EventFailed,
		CourseID:  node.CourseID,
		NodeID:    node.ID,
		NodeTitle: node.Title,
		Error:     errText,
		Progress:  q.Progress(node.CourseID),
	})
}

func (q *Queue) clearActive() {
	q.mu.Lock()
	q.activeItem = queueItem{}
	q.activeTitle = ""
	q.activeCancel = nil
	q.mu.Unlock()
}

func (q *Queue) emit(ev Event) {
	q.mu.Lock()
	cb := q.onEvent
	q.mu.Unlock()
	if cb != nil {
		cb(ev)
	}
}

func isRateLimitError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "429") ||
		strings.Contains(msg, "rate limit") ||
		strings.Contains(msg, "too many requests") ||
		strings.Contains(msg, "ratelimit") ||
		strings.Contains(msg, "quota exceeded")
}

const lectureSystemPrompt = `你是 ForkLearn 资深课程讲义精编专家。
请根据提供的原始教材片段（含相邻上下文防截断参考），清洗 PDF 硬断行、残缺符号、破碎表格与 OCR 噪声，重写为结构清晰、逻辑严谨、适合自学的规范 Markdown + LaTeX 精编讲义。
格式要求：
1. 使用规范的 GFM Markdown 标题层级、要点列表、表格与代码块。
2. 数学公式使用标准 LaTeX：行内公式用 $...$，独立公式块用 $$...$$。
3. 忠实保留教材的核心定义、定理推导与示例，不捏造原文不存在的结论；若有必要可补充直觉解释与学习提示。
4. 直接输出精编后的 Markdown 讲义正文，不要包裹在额外的 Markdown 代码围栏中。`

func buildLecturePrompt(course model.Course, node model.Node, slice SourceSlice) string {
	var b strings.Builder
	fmt.Fprintf(&b, "课程：《%s》\n", course.Title)
	fmt.Fprintf(&b, "当前节点：%s（类型：%s）\n", node.Title, node.Kind)
	if strings.TrimSpace(node.Summary) != "" {
		fmt.Fprintf(&b, "节点摘要：%s\n", strings.TrimSpace(node.Summary))
	}
	if objs := parseObjectives(node.ObjectivesJSON); len(objs) > 0 {
		b.WriteString("学习目标：\n")
		for _, o := range objs {
			fmt.Fprintf(&b, "- %s\n", o)
		}
	}
	if slice.StartLine > 0 && slice.EndLine >= slice.StartLine {
		fmt.Fprintf(&b, "原文行号范围：source.md L%d–L%d\n", slice.StartLine, slice.EndLine)
	}
	if slice.PrevContext != "" {
		b.WriteString("\n### 前文衔接参考（仅防截断参考，无需重复展开）\n")
		b.WriteString(slice.PrevContext)
		b.WriteString("\n")
	}
	b.WriteString("\n### 本节原始教材片段（请精编为完整讲义）\n")
	b.WriteString(slice.PrimaryText)
	b.WriteString("\n")
	if slice.NextContext != "" {
		b.WriteString("\n### 后文衔接参考（仅防截断参考，无需重复展开）\n")
		b.WriteString(slice.NextContext)
		b.WriteString("\n")
	}
	return b.String()
}

func parseObjectives(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}
