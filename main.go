package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo"

	"forklearn/internal/server"
	"forklearn/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "local HTTP listen address (default random free port)")
	dataDir := flag.String("data", "workspaces", "local workspaces directory")
	headless := flag.Bool("headless", false, "run local HTTP server only without opening the MyGo WebView window")
	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dbPath := filepath.Join(*dataDir, "forklearn.db")
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		log.Fatalf("initialize sqlite store: %v", err)
	}
	defer st.Close()

	srv, err := server.New(st, *dataDir)
	if err != nil {
		log.Fatalf("initialize http server: %v", err)
	}
	defer srv.Close()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s: %v", *addr, err)
	}

	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	url := fmt.Sprintf("http://%s", ln.Addr().String())
	log.Printf("ForkLearn local server listening at %s", url)

	var shutdownOnce sync.Once
	shutdownHTTP := func() {
		shutdownOnce.Do(func() {
			cancel()
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()
			if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("http server shutdown error: %v", err)
			}
		})
	}
	defer shutdownHTTP()

	if *headless || !mygo.WebViewAvailable() {
		if !*headless {
			log.Printf("system WebView runtime unavailable, falling back to headless mode at %s", url)
		}
		sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()

		go func() {
			<-sigCtx.Done()
			shutdownHTTP()
		}()

		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
		return
	}

	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server error: %v", err)
			mygo.App.Quit()
		}
	}()

	mygo.App.SetName("ForkLearn")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "ForkLearn",
			URL:             url,
			Width:           1280,
			Height:          840,
			MinWidth:        960,
			MinHeight:       640,
			StateKey:        "main",
			BackgroundColor: "light-dark(#faf8f4, #181715)",
		})
	})
	mygo.App.OnQuit(shutdownHTTP)

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("mygo app error: %v", err)
	}
}
