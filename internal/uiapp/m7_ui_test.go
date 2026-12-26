package uiapp

import (
	"context"
	"strings"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/store"

	"github.com/egoist/mygo/ui"
)

type mockQuizAIEngine struct {
	id         string
	structured func(req ai.StructuredRequest) (string, error)
	stream     func(req ai.ChatRequest, onChunk func(ai.Chunk)) error
}

func (m *mockQuizAIEngine) ID() string          { return m.id }
func (m *mockQuizAIEngine) DisplayName() string { return "MockQuizAI" }
func (m *mockQuizAIEngine) StreamChat(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
	if m.stream != nil {
		return m.stream(req, onChunk)
	}
	if onChunk != nil {
		onChunk(ai.Chunk{Delta: "这是结合习题上下文的启发式精讲回复。", EngineUsed: m.id, Done: true})
	}
	return nil
}
func (m *mockQuizAIEngine) GenerateStructured(ctx context.Context, req ai.StructuredRequest) (string, error) {
	if m.structured != nil {
		return m.structured(req)
	}
	return `{"exercises":[]}`, nil
}

func waitQuizCondition(t *testing.T, tr *ui.Tester, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		tr.Frame()
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestM7QuizPanelSubtreeGradingVariantAndFork(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	var capturedForkContext string
	mockEng := &mockQuizAIEngine{
		id: "mock:m7",
		structured: func(req ai.StructuredRequest) (string, error) {
			if strings.Contains(req.Prompt, "母题信息") {
				return `{
  "q_type": "single_choice",
  "difficulty": "medium",
  "stem_md": "变式精练：若 $d_k = 100$，未缩放点积方差为：",
  "options": ["A. 10", "B. 50", "C. 100", "D. 1000"],
  "answer_md": "C",
  "analysis_md": "100 项独立分量方差之和为 100。"
}`, nil
			}
			return `{
  "exercises": [
    {
      "q_type": "fill_blank",
      "difficulty": "basic",
      "stem_md": "批量生成测试：若 $d_{\\text{model}}=768, h=12$，每头维度 $d_k =$ ______。",
      "options": [],
      "answer_md": "64",
      "analysis_md": "768 / 12 = 64。"
    }
  ]
}`, nil
		},
		stream: func(req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			capturedForkContext = req.ContextSummary
			if onChunk != nil {
				onChunk(ai.Chunk{Delta: "收到你的作答，", EngineUsed: "mock:m7"})
				onChunk(ai.Chunk{Delta: "我们来一步步推导 $d_k=64$ 时的点积方差。", EngineUsed: "mock:m7", Done: true})
			}
			return nil
		},
	}

	app, err := New(nil, st, Options{
		QuizEngine:     func() ai.Engine { return mockEng },
		ForkChatEngine: func() ai.Engine { return mockEng },
	})
	if err != nil {
		t.Fatalf("New app: %v", err)
	}

	defer app.Close()

	tr := ui.NewTester(app.View, 1360, 860)
	defer tr.Close()

	// 1. Switch to Study view, select node-ch2-s1, and open Quiz panel.
	app.ViewMode.Set(ViewModeStudy)
	app.SelectNode("node-ch2-s1")
	app.OpenQuizPanel()
	waitQuizCondition(t, tr, 3*time.Second, "seed exercise loaded for node-ch2-s1", func() bool {
		return len(app.Exercises.Get()) == 1 && app.Exercises.Get()[0].ID == "ex-seed-1"
	})

	// 2. Verify subtree aggregation on chapter node-ch2 (has ex-seed-1 in ch2-s1 and ex-seed-2 in ch2-s2).
	app.SelectNode("node-ch2")
	app.SetQuizIncludeSubtree(true)
	waitQuizCondition(t, tr, 3*time.Second, "subtree exercises loaded for node-ch2", func() bool {
		return len(app.Exercises.Get()) == 2
	})

	// Switch back to node-ch2-s1 single-node scope.
	app.SelectNode("node-ch2-s1")
	app.SetQuizIncludeSubtree(false)
	waitQuizCondition(t, tr, 3*time.Second, "single-node exercise loaded", func() bool {
		return len(app.Exercises.Get()) == 1
	})

	// 3. Submit single-choice answer -> instant grading sets status to correct & expands analysis.
	app.SubmitExerciseAnswerAsync("ex-seed-1", "C")
	waitQuizCondition(t, tr, 3*time.Second, "ex-seed-1 graded correct", func() bool {
		exs := app.Exercises.Get()
		return len(exs) == 1 && exs[0].Status == "correct" && exs[0].UserAnswer == "C"
	})
	if !app.QuizShowAnalysis.Peek()["ex-seed-1"] {
		t.Fatalf("expected analysis auto-expanded after grading")
	}

	// 4. Manual exercise creation via modal + status update + deletion.
	app.OpenQuizManualModal()
	app.QuizManualType.Set("fill_blank")
	app.QuizManualStem.Set("手动测试题：Softmax 输出之和恒等于 ______。")
	app.QuizManualAnswer.Set("1")
	app.QuizManualAnalysis.Set("概率分布归一化性质。")
	app.SubmitQuizManualModal()
	waitQuizCondition(t, tr, 3*time.Second, "manual exercise saved", func() bool {
		return len(app.Exercises.Get()) == 2
	})

	var manualID string
	for _, ex := range app.Exercises.Peek() {
		if ex.Origin == "manual" {
			manualID = ex.ID
			break
		}
	}
	if manualID == "" {
		t.Fatalf("expected manual exercise in list")
	}
	app.SetExerciseStatusAsync(manualID, "mastered")
	waitQuizCondition(t, tr, 3*time.Second, "manual exercise status mastered", func() bool {
		for _, ex := range app.Exercises.Get() {
			if ex.ID == manualID && ex.Status == "mastered" {
				return true
			}
		}
		return false
	})

	app.DeleteExerciseAsync(manualID)
	waitQuizCondition(t, tr, 3*time.Second, "manual exercise deleted", func() bool {
		return len(app.Exercises.Get()) == 1
	})

	// 5. AI batch generate via modal + single-exercise variant generation.
	app.OpenQuizBatchModal()
	app.QuizBatchCount.Set(1)
	app.QuizBatchType.Set("fill_blank")
	app.SubmitQuizBatchModal()
	waitQuizCondition(t, tr, 3*time.Second, "batch generated exercise added", func() bool {
		return len(app.Exercises.Get()) == 2
	})

	app.GenerateVariantAsync("ex-seed-1")
	waitQuizCondition(t, tr, 3*time.Second, "variant exercise added with parent_exercise_id", func() bool {
		for _, ex := range app.Exercises.Get() {
			if ex.ParentExerciseID == "ex-seed-1" {
				return true
			}
		}
		return false
	})

	// 6. One-click Exercise-to-Fork launches Fork workspace & injects exercise context into AI tutor.
	var seedEx model.Exercise
	for _, ex := range app.Exercises.Peek() {
		if ex.ID == "ex-seed-1" {
			seedEx = ex
			break
		}
	}
	app.StartForkFromExercise(seedEx)
	waitQuizCondition(t, tr, 4*time.Second, "exercise fork created and tutor replied", func() bool {
		active := app.ActiveNode.Get()
		msgs := app.ForkMessages.Get()
		return active.Kind == model.NodeKindFork &&
			active.OriginType == "exercise" &&
			active.OriginRefID == "ex-seed-1" &&
			len(msgs) >= 2 &&
			!app.ForkStreaming.Get()
	})

	if !strings.Contains(capturedForkContext, "绑定习题精讲上下文") || !strings.Contains(capturedForkContext, "学生当前作答：C") {
		t.Fatalf("expected exercise context injected into Fork AI prompt, got:\n%s", capturedForkContext)
	}

	// Verify JumpToForkOrigin returns to parent node and opens Quiz panel.
	app.JumpToForkOrigin(app.ActiveNodeID.Peek())
	tr.Frame()
	if app.ActiveNodeID.Peek() != "node-ch2-s1" || app.RightPanelTab.Peek() != RightTabQuiz {
		t.Fatalf("expected JumpToForkOrigin to return to node-ch2-s1 with Quiz tab open, got node=%s tab=%d",
			app.ActiveNodeID.Peek(), app.RightPanelTab.Peek())
	}
}
