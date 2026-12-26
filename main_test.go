package main

import (
	"context"
	"testing"

	"forklearn/internal/config"
	"forklearn/internal/store"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

func TestMainAppViewWithSeedCourse(t *testing.T) {
	ctx := context.Background()
	cfgMgr, err := config.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("new config manager: %v", err)
	}

	st, err := store.Open(ctx, cfgMgr.DataDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	seeded, err := st.EnsureBuiltinSeed(ctx)
	if err != nil {
		t.Fatalf("ensure builtin seed: %v", err)
	}
	if !seeded {
		t.Fatal("expected empty store to import built-in seed course")
	}

	app, err := uiapp.New(cfgMgr, st)
	if err != nil {
		t.Fatalf("new uiapp: %v", err)
	}

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	if !tt.HasText("Transformer 与注意力机制精读") {
		t.Fatalf("expected seed course title in rendered view, got texts: %q", tt.Texts())
	}
	if !tt.HasText("学习树拓扑") || !tt.HasText("沉浸分屏研读") {
		t.Fatalf("expected dual view mode controls in topbar, got texts: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}
