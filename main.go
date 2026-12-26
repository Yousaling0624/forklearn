package main

import (
	"context"
	"log"

	"forklearn/internal/config"
	"forklearn/internal/store"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.SetName("ForkLearn")
	mygo.App.SetVersion("0.1.0")

	cfgMgr, err := config.NewDefaultManager()
	if err != nil {
		log.Fatalf("init config manager: %v", err)
	}

	ctx := context.Background()
	st, err := store.Open(ctx, cfgMgr.DataDir())
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		_ = st.Close()
		log.Fatalf("ensure builtin seed: %v", err)
	}

	app, err := uiapp.New(cfgMgr, st)
	if err != nil {
		_ = st.Close()
		log.Fatalf("init uiapp: %v", err)
	}
	defer func() {
		if activeStore := app.Store(); activeStore != nil {
			if closeErr := activeStore.Close(); closeErr != nil {
				log.Printf("close store: %v", closeErr)
			}
		}
	}()

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "ForkLearn",
			Width:   1280,
			Height:  820,
			Content: ui.View(app.View),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
