package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"
)

//go:embed web/*
var webFiles embed.FS

type Event struct {
	Sequence int     `json:"sequence"`
	Elapsed  float64 `json:"elapsed"`
	Kind     string  `json:"kind"`
	From     string  `json:"from"`
	To       string  `json:"to"`
	Message  Message `json:"message"`
}
type demoState struct {
	Running  bool    `json:"running"`
	Scenario string  `json:"scenario"`
	Events   []Event `json:"events"`
}
type demoServer struct {
	mu     sync.Mutex
	state  demoState
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func validScenario(s string) bool { return s == "normal" || s == "bad-json" || s == "unknown-target" }
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (d *demoServer) handler(ctx context.Context) http.Handler {
	mux := http.NewServeMux()
	files, _ := fs.Sub(webFiles, "web")
	mux.Handle("GET /", http.FileServer(http.FS(files)))
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		defer d.mu.Unlock()
		writeJSON(w, 200, d.state)
	})
	mux.HandleFunc("POST /api/run", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Scenario string `json:"scenario"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			http.Error(w, "Requête JSON invalide", 400)
			return
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF || !validScenario(body.Scenario) {
			http.Error(w, "Scénario invalide", 400)
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.state.Running {
			http.Error(w, "Une démonstration est déjà en cours", 409)
			return
		}
		runCtx, cancel := context.WithCancel(ctx)
		d.cancel = cancel
		d.state = demoState{Running: true, Scenario: body.Scenario, Events: []Event{}}
		started := time.Now()
		o := defaults()
		o.interval = 600 * time.Millisecond
		o.killAfter = 8 * time.Second
		o.scenario = body.Scenario
		o.logger = log.New(io.Discard, "", 0)
		o.observe = func(e Event) {
			d.mu.Lock()
			defer d.mu.Unlock()
			e.Sequence = len(d.state.Events) + 1
			e.Elapsed = time.Since(started).Seconds()
			d.state.Events = append(d.state.Events, e)
		}
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			defer cancel()
			_ = runDemo(runCtx, o)
			d.mu.Lock()
			d.state.Running = false
			d.mu.Unlock()
		}()
		writeJSON(w, 202, map[string]string{"status": "started"})
	})
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		if d.cancel != nil {
			d.cancel()
		}
		d.mu.Unlock()
		writeJSON(w, 200, map[string]string{"status": "stopping"})
	})
	return mux
}
func serveWeb(ctx context.Context, addr string) error {
	d := &demoServer{state: demoState{Events: []Event{}}}
	server := &http.Server{Addr: addr, Handler: d.handler(ctx), ReadHeaderTimeout: 5 * time.Second}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = server.Close()
		case <-done:
		}
	}()
	log.Printf("Démonstration : http://%s", addr)
	err := server.ListenAndServe()
	close(done)
	d.mu.Lock()
	if d.cancel != nil {
		d.cancel()
	}
	d.mu.Unlock()
	d.wg.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
