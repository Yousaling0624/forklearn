package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/config"
	"forklearn/internal/i18n"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
	"forklearn/internal/uiapp"
	"forklearn/internal/version"
	"forklearn/internal/web"
	"forklearn/resources"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	webMode := flag.Bool("web", false, "run headless Web server mode without the desktop UI")
	port := flag.Int("port", 8765, "port to listen on in --web mode (bound to 127.0.0.1)")
	addr := flag.String("addr", "", "explicit listen address for --web mode (overrides --port)")
	flag.Parse()

	if *webMode {
		runHeadlessWeb(*port, *addr)
		return
	}

	mygo.App.SetName("ForkLearn")
	mygo.App.SetVersion(version.Version)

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
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:             "ForkLearn",
			Width:             1280,
			Height:            820,
			MinWidth:          960,
			MinHeight:         640,
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			Content:           ui.View(app.View),
		})
		app.AttachWindow(win)
		if err := win.SetIcon(resources.IconPNG); err != nil {
			log.Printf("set window icon: %v", err)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// runHeadlessWeb starts the pure-Go HTTP + SSE Web server without opening the desktop UI.
func runHeadlessWeb(port int, explicitAddr string) {
	cfgMgr, err := config.NewDefaultManager()
	if err != nil {
		log.Fatalf("init config manager: %v", err)
	}

	ctx := context.Background()
	st, err := store.Open(ctx, cfgMgr.DataDir())
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer func() {
		if closeErr := st.Close(); closeErr != nil {
			log.Printf("close store: %v", closeErr)
		}
	}()

	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		log.Fatalf("ensure builtin seed: %v", err)
	}

	loadSavedLanguage(st)

	rtMgr := runtimeenv.NewManager(st.RuntimeDir())
	aiMgr := ai.NewManager(st, st.RuntimeDir(), ai.ManagerOptions{})
	if _, _, _, refreshErr := aiMgr.Refresh(ctx); refreshErr != nil {
		_, _, _ = aiMgr.ReloadProviders(ctx)
	}

	srv := &web.Server{
		Store:          func() *store.Store { return st },
		AIManager:      func() *ai.Manager { return aiMgr },
		RuntimeManager: func() *runtimeenv.Manager { return rtMgr },
	}

	listenAddr := explicitAddr
	if listenAddr == "" {
		listenAddr = fmt.Sprintf("127.0.0.1:%d", port)
	}
	url, err := srv.Start(listenAddr)
	if err != nil {
		log.Fatalf("start web server on %s: %v", listenAddr, err)
	}
	log.Printf("ForkLearn Web server listening on %s (press Ctrl+C to stop)", url)

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-sigCtx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Stop(shutdownCtx); err != nil {
		log.Printf("stop web server: %v", err)
	}
	log.Printf("ForkLearn Web server stopped")
}

func loadSavedLanguage(st *store.Store) {
	_ = i18n.Set(string(i18n.LanguageZhCN))
	if raw, ok, err := st.GetSetting(context.Background(), i18n.SettingKey); err == nil && ok {
		var tag string
		if json.Unmarshal([]byte(raw), &tag) == nil {
			_ = i18n.Set(tag)
		}
	}
}
