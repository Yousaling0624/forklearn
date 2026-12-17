package store

import (
	"context"
	"testing"
)

func TestStoreCourseAndTree(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	course := Course{
		ID:          "c-compilers",
		Title:       "编译原理",
		Description: "词法分析、语法分析与代码生成",
		WorkDir:     "workspaces/course_c-compilers",
	}
	if err := st.CreateCourse(ctx, course); err != nil {
		t.Fatalf("CreateCourse failed: %v", err)
	}

	nodes := []Node{
		{ID: "n1", CourseID: course.ID, NodeType: NodeTypeTrunk, Title: "词法分析与正规式", OrderIndex: 1, IsDone: true},
		{ID: "n2", CourseID: course.ID, NodeType: NodeTypeTrunk, Title: "NFA 与子集构造法", OrderIndex: 2},
		{ID: "f1", CourseID: course.ID, ParentID: "n2", NodeType: NodeTypeFork, Title: "ε-闭包为什么能消除空转移", OrderIndex: 1},
	}
	for _, n := range nodes {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("CreateNode %s failed: %v", n.ID, err)
		}
	}

	flat, err := st.ListCourseNodes(ctx, course.ID)
	if err != nil {
		t.Fatalf("ListCourseNodes failed: %v", err)
	}
	roots := BuildTree(flat)
	if len(roots) != 2 {
		t.Fatalf("expected 2 roots, got %d", len(roots))
	}
	if len(roots[1].Children) != 1 || roots[1].Children[0].ID != "f1" {
		t.Fatalf("expected fork child f1 under n2, got %+v", roots[1].Children)
	}
}
