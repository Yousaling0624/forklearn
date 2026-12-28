package ai

import (
	"context"
	"fmt"
	"os"
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/store"
)

// ConversationContext holds the assembled cross-engine context from SQLite SSOT
// along with optional Pi native session branching hints.
type ConversationContext struct {
	ContextSummary  string
	Messages        []ChatMessage
	PiSessionFile   string
	PiParentEntryID string
	CanReusePiTree  bool
}

const maxTrunkExcerptRunes = 1600

// BuildConversationContext constructs the conversation context for nodeID strictly from SQLite (SSOT).
// It gathers:
//  1. The nearest non-fork trunk ancestor's title, summary, and lecture excerpt;
//  2. Any bound quote or exercise origin metadata along the fork chain;
//  3. Chronological ancestor + current node messages from the SQLite messages table.
//
// When targetEngineID is "cli:pi" and the branch has an uninterrupted Pi session chain whose session file
// exists on disk, CanReusePiTree is true and PiSessionFile / PiParentEntryID are populated for native Pi
// session branching. Switching to any other engine (or returning to Pi after another engine replied)
// seamlessly falls back to the full SQLite message chain.
func BuildConversationContext(ctx context.Context, st *store.Store, nodeID string, targetEngineID string) (ConversationContext, error) {
	var out ConversationContext
	if st == nil || strings.TrimSpace(nodeID) == "" {
		return out, nil
	}

	chain, err := st.GetNodeAncestorChain(ctx, nodeID)
	if err != nil {
		return out, fmt.Errorf("load node ancestor chain: %w", err)
	}
	if len(chain) == 0 {
		return out, nil
	}

	current := chain[len(chain)-1]

	// Locate nearest non-fork trunk ancestor.
	var trunk *model.Node
	for i := len(chain) - 1; i >= 0; i-- {
		if chain[i].Kind != model.NodeKindFork {
			n := chain[i]
			trunk = &n
			break
		}
	}
	if trunk == nil && strings.TrimSpace(current.TrunkAncestorID) != "" {
		if n, err := st.GetNode(ctx, current.TrunkAncestorID); err == nil {
			trunk = n
		}
	}

	var sb strings.Builder
	if trunk != nil {
		sb.WriteString(i18n.T("所属主干节点："))
		sb.WriteString(trunk.Title)
		sb.WriteString("\n")
		if strings.TrimSpace(trunk.Summary) != "" {
			sb.WriteString(i18n.T("讲义摘要："))
			sb.WriteString(strings.TrimSpace(trunk.Summary))
			sb.WriteString("\n")
		}
		if excerpt := truncateRunes(strings.TrimSpace(trunk.ContentMD), maxTrunkExcerptRunes); excerpt != "" {
			sb.WriteString(i18n.T("讲义正文摘录：\n"))
			sb.WriteString(excerpt)
			sb.WriteString("\n")
		}
	}

	// Include bound quote/exercise origin context from fork nodes in the chain.
	for _, n := range chain {
		if n.Kind != model.NodeKindFork {
			continue
		}
		if n.OriginType == "exercise" && strings.TrimSpace(n.OriginRefID) != "" {
			if ex, exErr := st.GetExercise(ctx, n.OriginRefID); exErr == nil && ex != nil {
				sb.WriteString(i18n.Tf("分支「%s」绑定习题精讲上下文：\n", n.Title))
				sb.WriteString(i18n.Tf("- 题型：%s | 难度：%s | 状态：%s\n", ex.QType, ex.Difficulty, ex.Status))
				sb.WriteString(i18n.T("- 题干：\n"))
				sb.WriteString(strings.TrimSpace(ex.StemMD))
				sb.WriteString("\n")
				if opts := strings.TrimSpace(ex.OptionsJSON); opts != "" && opts != "[]" {
					sb.WriteString(i18n.T("- 选项："))
					sb.WriteString(opts)
					sb.WriteString("\n")
				}
				if ans := strings.TrimSpace(ex.AnswerMD); ans != "" {
					sb.WriteString(i18n.T("- 标准答案："))
					sb.WriteString(ans)
					sb.WriteString("\n")
				}
				if ana := strings.TrimSpace(ex.AnalysisMD); ana != "" {
					sb.WriteString(i18n.T("- 参考解析："))
					sb.WriteString(ana)
					sb.WriteString("\n")
				}
				if ua := strings.TrimSpace(ex.UserAnswer); ua != "" {
					sb.WriteString(i18n.T("- 学生当前作答："))
					sb.WriteString(ua)
					sb.WriteString("\n")
				}
				if fb := strings.TrimSpace(ex.AIFeedbackMD); fb != "" {
					sb.WriteString(i18n.T("- 批改反馈："))
					sb.WriteString(fb)
					sb.WriteString("\n")
				}
				continue
			}
		}
		if strings.TrimSpace(n.QuoteText) != "" {
			sb.WriteString(i18n.Tf("分支「%s」绑定摘录（来源：%s）：%s\n", n.Title, n.OriginType, strings.TrimSpace(n.QuoteText)))
		}
	}
	out.ContextSummary = strings.TrimSpace(sb.String())

	// Collect messages along the fork chain in chronological order (parent forks -> current node).
	var allMsgs []ChatMessage
	var lastSessionFile string
	var lastPiEntryID string
	var lastAssistantEngine string
	var hasNonPiAssistant bool

	for _, n := range chain {
		if strings.TrimSpace(n.PiSessionFile) != "" {
			lastSessionFile = strings.TrimSpace(n.PiSessionFile)
		}
		if strings.TrimSpace(n.PiEntryID) != "" {
			lastPiEntryID = strings.TrimSpace(n.PiEntryID)
		}
		// Only gather messages from fork nodes and the active node itself.
		if n.Kind != model.NodeKindFork && n.ID != current.ID {
			continue
		}
		msgs, err := st.ListMessages(ctx, n.ID)
		if err != nil {
			return out, fmt.Errorf("list messages for node %s: %w", n.ID, err)
		}
		for _, m := range msgs {
			allMsgs = append(allMsgs, ChatMessage{
				Role:       m.Role,
				Content:    m.ContentMD,
				EngineUsed: m.EngineUsed,
				PiEntryID:  m.PiEntryID,
			})
			if m.Role == "assistant" {
				lastAssistantEngine = m.EngineUsed
				if m.PiEntryID != "" {
					lastPiEntryID = m.PiEntryID
				}
				if m.EngineUsed != "" && m.EngineUsed != "cli:pi" && m.EngineUsed != "pi" {
					hasNonPiAssistant = true
				}
			}
		}
	}
	out.Messages = allMsgs

	// Determine whether Pi native session branching can be reused.
	if (targetEngineID == "cli:pi" || targetEngineID == "pi") &&
		lastSessionFile != "" && lastPiEntryID != "" &&
		!hasNonPiAssistant && (lastAssistantEngine == "" || lastAssistantEngine == "cli:pi" || lastAssistantEngine == "pi") {
		if info, err := os.Stat(lastSessionFile); err == nil && !info.IsDir() {
			out.PiSessionFile = lastSessionFile
			out.PiParentEntryID = lastPiEntryID
			out.CanReusePiTree = true
		}
	}

	return out, nil
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + i18n.T("\n…（已截断）")
}
