package store_test

import (
	"context"
	"testing"

	"forklearn/internal/model"
	"forklearn/internal/store"
)

func TestQuickAskCRUD(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("EnsureBuiltinSeed: %v", err)
	}

	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) == 0 {
		t.Fatalf("expected seeded course: %v", err)
	}
	courseID := courses[0].ID

	initial, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks: %v", err)
	}

	created, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		CourseID:   courseID,
		NodeID:     "node-ch2-s1",
		TargetType: "lesson",
		TargetID:   "node-ch2-s1",
		QuoteText:  "Softmax",
		PrefixText: "随后经过 ",
		SuffixText: " 归一化得到注意力权重",
		Occurrence: 2,
		Question:   "为什么这里必须用 Softmax 而不是线性归一化？",
		AnswerMD:   "Softmax 保证权重非负且放大高分差异。",
		EngineUsed: "mock:sse",
	})
	if err != nil {
		t.Fatalf("CreateQuickAsk: %v", err)
	}
	if created.ID == "" || created.Occurrence != 2 {
		t.Fatalf("unexpected created QuickAsk: %+v", created)
	}

	afterCreate, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks after create: %v", err)
	}
	if len(afterCreate) != len(initial)+1 {
		t.Fatalf("expected %d quick_asks, got %d", len(initial)+1, len(afterCreate))
	}

	if err := st.DeleteQuickAsk(ctx, created.ID); err != nil {
		t.Fatalf("DeleteQuickAsk: %v", err)
	}
	afterDelete, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("ListQuickAsks after delete: %v", err)
	}
	if len(afterDelete) != len(initial) {
		t.Fatalf("expected %d quick_asks after delete, got %d", len(initial), len(afterDelete))
	}
}
