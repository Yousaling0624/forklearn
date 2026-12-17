package server

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"

	"forklearn/internal/store"
	"forklearn/internal/ui"
)

type sseMessage struct {
	Event string
	Data  string
}

type nodeStream struct {
	mu      sync.Mutex
	history []sseMessage
	subs    map[chan sseMessage]struct{}
	closed  bool
}

func newNodeStream() *nodeStream {
	return &nodeStream{
		subs: make(map[chan sseMessage]struct{}),
	}
}

func (ns *nodeStream) publish(event, data string) {
	msg := sseMessage{Event: event, Data: data}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	if ns.closed {
		return
	}
	// Keep only the latest delta/status snapshot so late subscribers immediately catch up.
	if event == "delta" || event == "status" {
		replaced := false
		for i := range ns.history {
			if ns.history[i].Event == event {
				ns.history[i] = msg
				replaced = true
				break
			}
		}
		if !replaced {
			ns.history = append(ns.history, msg)
		}
	} else {
		ns.history = append(ns.history, msg)
	}
	for ch := range ns.subs {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (ns *nodeStream) close() {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	if ns.closed {
		return
	}
	ns.closed = true
	for ch := range ns.subs {
		close(ch)
		delete(ns.subs, ch)
	}
}

func (ns *nodeStream) subscribe() ([]sseMessage, <-chan sseMessage, bool, func()) {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	snap := append([]sseMessage(nil), ns.history...)
	if ns.closed {
		return snap, nil, true, func() {}
	}
	ch := make(chan sseMessage, 32)
	ns.subs[ch] = struct{}{}
	unsub := func() {
		ns.mu.Lock()
		if _, ok := ns.subs[ch]; ok {
			delete(ns.subs, ch)
			close(ch)
		}
		ns.mu.Unlock()
	}
	return snap, ch, false, unsub
}

type streamHub struct {
	mu      sync.Mutex
	streams map[string]*nodeStream
}

func newStreamHub() *streamHub {
	return &streamHub{
		streams: make(map[string]*nodeStream),
	}
}

func (h *streamHub) create(nodeID string) *nodeStream {
	h.mu.Lock()
	defer h.mu.Unlock()
	ns := newNodeStream()
	h.streams[nodeID] = ns
	return ns
}

func (h *streamHub) get(nodeID string) (*nodeStream, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ns, ok := h.streams[nodeID]
	return ns, ok
}

func (h *streamHub) isActive(nodeID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	ns, ok := h.streams[nodeID]
	if !ok {
		return false
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	return !ns.closed
}

func (h *streamHub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, ns := range h.streams {
		ns.close()
		delete(h.streams, id)
	}
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event, data string) {
	if event != "" {
		_, _ = fmt.Fprintf(w, "event: %s\n", event)
	}
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	for _, line := range lines {
		_, _ = fmt.Fprintf(w, "data: %s\n", line)
	}
	_, _ = fmt.Fprint(w, "\n")
	flusher.Flush()
}

func renderPiStatusHTML(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return fmt.Sprintf(
		`<div class="pi-status"><span class="pi-status-dot"></span><span>%s</span></div>`,
		html.EscapeString(text),
	)
}

func (s *Server) startForkStream(forkNode store.Node, parent *store.Node, course store.Course, question string) {
	ns := s.streams.create(forkNode.ID)
	go func() {
		defer func() {
			ns.publish("status", "")
			ns.publish("done", "done")
			ns.close()
		}()

		ctx, cancel := context.WithTimeout(s.baseCtx, 3*time.Minute)
		defer cancel()

		ns.publish("status", renderPiStatusHTML("正在连接只读教材工作区（pi --mode rpc）..."))

		client, err := s.piMgr.Acquire(ctx, course.ID, course.WorkDir)
		if err != nil {
			fallback := buildFallbackForkAnswer(parent, question, err)
			_ = s.store.UpdateNodeContent(ctx, forkNode.ID, fallback, "")
			ns.publish("delta", ui.RenderMarkdownHTML(fallback))
			return
		}

		if parent != nil && parent.PiEntryID != "" {
			if navErr := client.SwitchBranch(parent.PiEntryID); navErr != nil {
				ns.publish("status", renderPiStatusHTML("未能定位父节点分支指针，将在当前会话继续答疑..."))
			}
		}

		prompt := question
		if parent != nil {
			prompt = fmt.Sprintf("当前正在学习章节《%s》。请基于只读教材目录回答用户的 Fork 追问：%s", parent.Title, question)
		}
		if sendErr := client.Prompt(prompt); sendErr != nil {
			fallback := buildFallbackForkAnswer(parent, question, sendErr)
			_ = s.store.UpdateNodeContent(ctx, forkNode.ID, fallback, "")
			ns.publish("delta", ui.RenderMarkdownHTML(fallback))
			return
		}

		var mdBuf strings.Builder
		var latestEntryID string
		dirty := false
		ticker := time.NewTicker(75 * time.Millisecond)
		defer ticker.Stop()

		flushDelta := func() {
			if !dirty {
				return
			}
			dirty = false
			ns.publish("delta", ui.RenderMarkdownHTML(mdBuf.String()))
		}

		for {
			select {
			case <-ctx.Done():
				flushDelta()
				if mdBuf.Len() > 0 {
					_ = s.store.UpdateNodeContent(context.Background(), forkNode.ID, mdBuf.String(), latestEntryID)
				}
				return
			case <-ticker.C:
				flushDelta()
			case ev, ok := <-client.Events():
				if !ok {
					flushDelta()
					if mdBuf.Len() > 0 {
						_ = s.store.UpdateNodeContent(context.Background(), forkNode.ID, mdBuf.String(), latestEntryID)
					}
					return
				}
				if ev.EntryID != "" {
					latestEntryID = ev.EntryID
				}
				switch ev.Type {
				case "text_delta":
					mdBuf.WriteString(ev.Delta)
					dirty = true
				case "tool_execution_start":
					label := "正在查阅课程教材..."
					if ev.ToolName != "" {
						label = fmt.Sprintf("正在调用只读工具 %s 查阅教材...", ev.ToolName)
					}
					ns.publish("status", renderPiStatusHTML(label))
				case "tool_execution_end":
					ns.publish("status", "")
				case "agent_end":
					finalMD := mdBuf.String()
					if strings.TrimSpace(finalMD) == "" {
						finalMD = "Pi 已完成本轮推理，但未返回文本内容。"
					}
					_ = s.store.UpdateNodeContent(context.Background(), forkNode.ID, finalMD, latestEntryID)
					ns.publish("delta", ui.RenderMarkdownHTML(finalMD))
					return
				case "error":
					errMsg := ev.Error
					if errMsg == "" {
						errMsg = "Pi 返回未知错误"
					}
					mdBuf.WriteString("\n\n> **Pi 提示**：" + errMsg)
					finalMD := mdBuf.String()
					_ = s.store.UpdateNodeContent(context.Background(), forkNode.ID, finalMD, latestEntryID)
					ns.publish("delta", ui.RenderMarkdownHTML(finalMD))
					return
				}
			}
		}
	}()
}

func buildFallbackForkAnswer(parent *store.Node, question string, cause error) string {
	parentTitle := "当前章节"
	if parent != nil && parent.Title != "" {
		parentTitle = parent.Title
	}
	return fmt.Sprintf(
		"已从主干节点 **%s** 创建独立 Fork 分支并记录你的问题：\n\n> %s\n\n当前环境未检测到可用的 `pi` RPC 进程（`%v`）。安装并配置 `pi` CLI 后，ForkLearn 会自动以只读模式（`--tools read,grep,find,ls`）在此处通过 SSE 流式返回基于本地教材的解答。\n\n你现在仍可点击右上角 **回溯主干**，体验分支摘要写回主干节点的完整工作流。",
		parentTitle,
		question,
		cause,
	)
}
