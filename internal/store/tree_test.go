package store

import (
	"context"
	"testing"

	"forklearn/internal/model"
)

func TestNestedForkTrunkAncestorAndCascadeDelete(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Create 3-level nested forks under section node-ch2-s1 + a sibling fork.
	f1, err := st.CreateForkNode(ctx, CreateForkParams{
		CourseID:   "seed-transformer-101",
		ParentID:   "node-ch2-s1",
		Title:      "一层追问：缩放因子",
		OriginType: "lesson_quote",
		QuoteText:  "除以 sqrt(d_k)",
	})
	if err != nil {
		t.Fatalf("create fork1: %v", err)
	}
	f2, err := st.CreateForkNode(ctx, CreateForkParams{
		CourseID: "seed-transformer-101",
		ParentID: f1.ID,
		Title:    "二层追问：方差推导",
	})
	if err != nil {
		t.Fatalf("create fork2: %v", err)
	}
	f3, err := st.CreateForkNode(ctx, CreateForkParams{
		CourseID: "seed-transformer-101",
		ParentID: f2.ID,
		Title:    "三层追问：Softmax 饱和区",
	})
	if err != nil {
		t.Fatalf("create fork3: %v", err)
	}
	sib, err := st.CreateForkNode(ctx, CreateForkParams{
		CourseID: "seed-transformer-101",
		ParentID: "node-ch2-s1",
		Title:    "兄弟分支：温度参数",
	})
	if err != nil {
		t.Fatalf("create sibling fork: %v", err)
	}

	for name, n := range map[string]model.Node{"f1": f1, "f2": f2, "f3": f3, "sib": sib} {
		if n.TrunkAncestorID != "node-ch2-s1" {
			t.Fatalf("%s trunk_ancestor_id = %q, want node-ch2-s1", name, n.TrunkAncestorID)
		}
	}

	// Add messages to f2 and f3 to verify cascade cleanup.
	if err := st.CreateMessage(ctx, model.Message{ID: "m_f2", NodeID: f2.ID, Role: "user", ContentMD: "问 f2"}); err != nil {
		t.Fatalf("create msg f2: %v", err)
	}
	if err := st.CreateMessage(ctx, model.Message{ID: "m_f3", NodeID: f3.ID, Role: "assistant", ContentMD: "答 f3"}); err != nil {
		t.Fatalf("create msg f3: %v", err)
	}

	// Refuses deleting trunk node.
	if _, err := st.DeleteForkSubtree(ctx, "node-ch2-s1"); err == nil {
		t.Fatal("expected DeleteForkSubtree on trunk section to fail")
	}

	// Cascade delete f2 (should remove f2 and f3, keeping trunk node-ch2-s1, f1, and sibling intact).
	deleted, err := st.DeleteForkSubtree(ctx, f2.ID)
	if err != nil {
		t.Fatalf("delete fork2 subtree: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("expected 2 nodes deleted (f2 + f3), got %d", deleted)
	}

	if _, err := st.GetNode(ctx, f2.ID); err == nil {
		t.Fatal("expected f2 to be deleted")
	}
	if _, err := st.GetNode(ctx, f3.ID); err == nil {
		t.Fatal("expected f3 to be cascade-deleted")
	}
	if msgs, err := st.ListMessages(ctx, f3.ID); err != nil || len(msgs) != 0 {
		t.Fatalf("expected f3 messages deleted, got len=%d err=%v", len(msgs), err)
	}
	if _, err := st.GetNode(ctx, "node-ch2-s1"); err != nil {
		t.Fatalf("trunk node-ch2-s1 must remain intact: %v", err)
	}
	if _, err := st.GetNode(ctx, f1.ID); err != nil {
		t.Fatalf("parent fork f1 must remain intact: %v", err)
	}
	if _, err := st.GetNode(ctx, sib.ID); err != nil {
		t.Fatalf("sibling fork must remain intact: %v", err)
	}

	// Verify learn status update.
	if err := st.UpdateNodeLearnStatus(ctx, "node-ch2-s1", model.LearnStatusMastered); err != nil {
		t.Fatalf("update learn status: %v", err)
	}
	updated, err := st.GetNode(ctx, "node-ch2-s1")
	if err != nil {
		t.Fatalf("get updated node: %v", err)
	}
	if updated.LearnStatus != model.LearnStatusMastered {
		t.Fatalf("expected LearnStatusMastered, got %s", updated.LearnStatus)
	}
}
