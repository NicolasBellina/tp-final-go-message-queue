package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"sync"
	"testing"
	"time"
)

func TestAnnex(t *testing.T) {
	var cities []map[string]any
	if err := json.Unmarshal(villesJSON, &cities); err != nil {
		t.Fatal(err)
	}
	if len(cities) != 10 || cities[0]["ville"] != "Paris" || cities[9]["ville"] != "Athènes" {
		t.Fatal("annexe incomplète")
	}
}
func TestParserValidation(t *testing.T) {
	for _, tc := range []struct{ json, status string }{{`{"ville":"Paris"}`, StatusOK}, {`{"ville":}`, StatusError}, {`[1,2]`, StatusError}, {`null`, StatusError}} {
		t.Run(tc.json, func(t *testing.T) {
			in, out := make(chan Message), make(chan Message)
			o := defaults()
			o.logger = log.New(io.Discard, "", 0)
			go second_proc(in, out, o)
			in <- Message{Message: tc.json, IdentifiantMessage: "test", Status: StatusPut}
			m := receive(t, out)
			if m.Status != tc.status || m.IdentifiantMessage != "test" || m.IdentifiantProcessus != "" {
				t.Fatal(m)
			}
			in <- Message{Status: StatusKill}
			select {
			case _, ok := <-out:
				if ok {
					t.Fatal("channel non fermé")
				}
			case <-time.After(time.Second):
				t.Fatal("parseur non arrêté")
			}
		})
	}
}
func TestCompleteScenarios(t *testing.T) {
	for _, scenario := range []string{"normal", "bad-json", "unknown-target"} {
		t.Run(scenario, func(t *testing.T) {
			o := defaults()
			o.interval = 2 * time.Millisecond
			o.killAfter = 100 * time.Millisecond
			o.scenario = scenario
			o.logger = log.New(io.Discard, "", 0)
			var mu sync.Mutex
			events := []Event{}
			o.observe = func(e Event) { mu.Lock(); events = append(events, e); mu.Unlock() }
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := runDemo(ctx, o); err != nil {
				t.Fatal(err)
			}
			if ctx.Err() != nil {
				t.Fatal("l'arrêt automatique n'a pas terminé")
			}
			parsed, settled, failures, kills := 0, 0, 0, 0
			for _, e := range events {
				switch e.Kind {
				case "parsed":
					parsed++
				case "settled":
					settled++
				case "kill":
					kills++
				case "error":
					failures++
				case "ack":
					if e.Message.Status == StatusError {
						failures++
					}
				}
			}
			if parsed == 0 || settled == 0 || kills != 3 {
				t.Fatalf("parsing=%d retours=%d kill=%d", parsed, settled, kills)
			}
			if scenario != "normal" && failures == 0 {
				t.Fatal("erreur de scénario non observée")
			}
		})
	}
}
func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	o := defaults()
	o.logger = log.New(io.Discard, "", 0)
	done := make(chan struct{})
	go func() { _ = runDemo(ctx, o); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("annulation bloquée")
	}
}
