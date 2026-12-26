package store

import (
	"context"
	"testing"

	"forklearn/internal/model"
)

func TestExercisesCRUDAndDedup(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("seed: %v", err)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) == 0 {
		t.Fatalf("list courses: %v", err)
	}
	courseID := courses[0].ID

	// 1. Create single exercise + variant linked by parent_exercise_id.
	parent, err := st.CreateExercise(ctx, model.Exercise{
		CourseID:    courseID,
		NodeID:      "node-ch2-s1",
		Origin:      "manual",
		QType:       "single_choice",
		Difficulty:  "basic",
		StemMD:      "测试单选母题：1 + 1 = ?",
		OptionsJSON: `["A. 1","B. 2","C. 3","D. 4"]`,
		AnswerMD:    "B",
		AnalysisMD:  "基本加法。",
		DedupHash:   "hash-parent-1",
	})
	if err != nil {
		t.Fatalf("CreateExercise parent: %v", err)
	}

	variant, err := st.CreateExercise(ctx, model.Exercise{
		CourseID:         courseID,
		NodeID:           "node-ch2-s1",
		ParentExerciseID: parent.ID,
		Origin:           "ai_generated",
		QType:            "single_choice",
		Difficulty:       "medium",
		StemMD:           "测试变式题：2 + 2 = ?",
		OptionsJSON:      `["A. 2","B. 4","C. 6","D. 8"]`,
		AnswerMD:         "B",
		DedupHash:        "hash-variant-1",
	})
	if err != nil {
		t.Fatalf("CreateExercise variant: %v", err)
	}

	gotVariant, err := st.GetExercise(ctx, variant.ID)
	if err != nil {
		t.Fatalf("GetExercise: %v", err)
	}
	if gotVariant.ParentExerciseID != parent.ID {
		t.Fatalf("expected parent_exercise_id=%s, got %s", parent.ID, gotVariant.ParentExerciseID)
	}

	// 2. Dedup batch insert: skip existing hash + duplicate within batch.
	created, skipped, err := st.CreateExercisesDedup(ctx, []model.Exercise{
		{
			CourseID:  courseID,
			NodeID:    "node-ch2-s1",
			Origin:    "textbook_exercise",
			QType:     "derivation",
			StemMD:    "重复母题",
			DedupHash: "hash-parent-1",
		},
		{
			CourseID:  courseID,
			NodeID:    "node-ch2-s2",
			Origin:    "textbook_exercise",
			QType:     "fill_blank",
			StemMD:    "新题 A",
			DedupHash: "hash-new-a",
		},
		{
			CourseID:  courseID,
			NodeID:    "node-ch2-s2",
			Origin:    "textbook_exercise",
			QType:     "fill_blank",
			StemMD:    "新题 A 重复",
			DedupHash: "hash-new-a",
		},
	})
	if err != nil {
		t.Fatalf("CreateExercisesDedup: %v", err)
	}
	if len(created) != 1 || skipped != 2 {
		t.Fatalf("expected created=1 skipped=2, got created=%d skipped=%d", len(created), skipped)
	}

	// 3. Subtree list across multiple node IDs.
	subList, err := st.ListExercisesByNodeIDs(ctx, courseID, []string{"node-ch2-s1", "node-ch2-s2"})
	if err != nil {
		t.Fatalf("ListExercisesByNodeIDs: %v", err)
	}
	if len(subList) < 4 {
		t.Fatalf("expected >=4 exercises across ch2-s1 & ch2-s2, got %d", len(subList))
	}

	// 4. Update attempt and status.
	if err := st.UpdateExerciseAttempt(ctx, parent.ID, "B", "回答正确！", "correct"); err != nil {
		t.Fatalf("UpdateExerciseAttempt: %v", err)
	}
	updated, err := st.GetExercise(ctx, parent.ID)
	if err != nil {
		t.Fatalf("GetExercise after attempt: %v", err)
	}
	if updated.UserAnswer != "B" || updated.AIFeedbackMD != "回答正确！" || updated.Status != "correct" {
		t.Fatalf("unexpected attempt fields: %+v", updated)
	}

	if err := st.UpdateExerciseStatus(ctx, parent.ID, "mastered"); err != nil {
		t.Fatalf("UpdateExerciseStatus: %v", err)
	}
	updated, _ = st.GetExercise(ctx, parent.ID)
	if updated.Status != "mastered" {
		t.Fatalf("expected mastered, got %s", updated.Status)
	}

	// 5. Delete parent sets child parent_exercise_id to NULL (ON DELETE SET NULL).
	if err := st.DeleteExercise(ctx, parent.ID); err != nil {
		t.Fatalf("DeleteExercise: %v", err)
	}
	gotVariant, err = st.GetExercise(ctx, variant.ID)
	if err != nil {
		t.Fatalf("variant should still exist after parent delete: %v", err)
	}
	if gotVariant.ParentExerciseID != "" {
		t.Fatalf("expected parent_exercise_id cleared on parent delete, got %q", gotVariant.ParentExerciseID)
	}
}
