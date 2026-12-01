package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"time"
)

const (
	StatusNew   = "new"
	StatusPut   = "put"
	StatusOK    = "ok"
	StatusError = "error"
	StatusKill  = "kill"
	StatusGone  = "gone" // Extension : maintient les tables à jour après un départ.
)

// Message contient les quatre champs demandés dans le sujet.
type Message struct {
	Message              string `json:"message"`
	IdentifiantMessage   string `json:"message_id"`
	IdentifiantProcessus string `json:"recipient"`
	Status               string `json:"status"`
}

//go:embed data/villes.json
var villesJSON []byte

type processOptions struct {
	ctx                 context.Context
	interval, killAfter time.Duration
	scenario            string
	logger              *log.Logger
	observe             func(Event)
}

func defaults() processOptions {
	return processOptions{ctx: context.Background(), interval: 3 * time.Second, killAfter: 15 * time.Second, logger: log.Default()}
}
func options(given []processOptions) processOptions {
	if len(given) > 0 {
		return given[0]
	}
	return defaults()
}
func (o processOptions) send(out chan<- Message, m Message) bool {
	select {
	case out <- m:
		return true
	case <-o.ctx.Done():
		return false
	}
}
func (o processOptions) event(kind, from, to string, m Message) {
	if o.observe != nil {
		o.observe(Event{Kind: kind, From: from, To: to, Message: m})
	}
}
func updatePeers(peers map[string]bool, m Message) bool {
	switch m.Status {
	case StatusNew:
		peers[m.IdentifiantProcessus] = true
		return true
	case StatusGone:
		delete(peers, m.IdentifiantProcessus)
		return true
	}
	return false
}

// premier_proc découvre parser, puis envoie un objet de l'annexe à chaque tick.
// La map pending reste locale à cette goroutine et est vidée à chaque retour.
func premier_proc(in <-chan Message, out chan<- Message, given ...processOptions) {
	defer close(out)
	o := options(given)
	peers := map[string]bool{"premier_proc": true}
	pending := map[string]string{}
	var data []json.RawMessage
	if err := json.Unmarshal(villesJSON, &data); err != nil {
		o.logger.Printf("annexe invalide : %v", err)
		return
	}
	ticker := time.NewTicker(o.interval)
	defer ticker.Stop()
	sequence := 0
	for {
		select {
		case <-o.ctx.Done():
			return
		case m, open := <-in:
			if !open {
				return
			}
			if updatePeers(peers, m) {
				continue
			}
			switch m.Status {
			case StatusKill:
				o.logger.Print("[premier_proc] arrêt")
				return
			case StatusOK, StatusError:
				if _, exists := pending[m.IdentifiantMessage]; exists {
					delete(pending, m.IdentifiantMessage)
					o.logger.Printf("[premier_proc] %s : %s %s (en attente : %d)", m.IdentifiantMessage, m.Status, m.Message, len(pending))
					o.event("settled", "premier_proc", "", m)
				}
			}
		case <-ticker.C:
			if !peers["parser"] {
				continue
			}
			id := fmt.Sprintf("premier_proc-%03d", sequence+1)
			payload := string(data[sequence%len(data)])
			recipient := "parser"
			if sequence == 1 && o.scenario == "bad-json" {
				payload = `{"ville": "Berlin",}`
			}
			if sequence == 1 && o.scenario == "unknown-target" {
				recipient = "absent"
			}
			sequence++
			pending[id] = payload
			m := Message{Message: payload, IdentifiantMessage: id, IdentifiantProcessus: recipient, Status: StatusPut}
			o.event("sent", "premier_proc", recipient, m)
			if !o.send(out, m) {
				return
			}
		}
	}
}

// second_proc parse un objet JSON en map et répond avec un destinataire vide.
func second_proc(in <-chan Message, out chan<- Message, given ...processOptions) {
	defer close(out)
	o := options(given)
	peers := map[string]bool{"parser": true}
	for {
		select {
		case <-o.ctx.Done():
			return
		case m, open := <-in:
			if !open {
				return
			}
			if updatePeers(peers, m) {
				continue
			}
			if m.Status == StatusKill {
				o.logger.Print("[parser] arrêt")
				return
			}
			if m.Status != StatusPut {
				continue
			}
			var object map[string]any
			err := json.Unmarshal([]byte(m.Message), &object)
			ack := Message{IdentifiantMessage: m.IdentifiantMessage, Status: StatusOK}
			if err != nil || object == nil {
				ack.Status = StatusError
				if err != nil {
					ack.Message = err.Error()
				} else {
					ack.Message = "un objet JSON est attendu, pas null"
				}
				o.logger.Printf("[parser] erreur : %s", ack.Message)
			} else {
				o.logger.Printf("[parser] objet reçu : %v", object)
				o.event("parsed", "parser", "", m)
			}
			if !o.send(out, ack) {
				return
			}
		}
	}
}

// troisieme_proc apprend les identifiants puis demande l'arrêt de tous,
// y compris lui-même, après le délai prévu par le sujet.
func troisieme_proc(in <-chan Message, out chan<- Message, given ...processOptions) {
	defer close(out)
	o := options(given)
	peers := map[string]bool{"tueur": true}
	timer := time.NewTimer(o.killAfter)
	defer timer.Stop()
	for {
		select {
		case <-o.ctx.Done():
			return
		case m, open := <-in:
			if !open {
				return
			}
			if updatePeers(peers, m) {
				continue
			}
			if m.Status == StatusKill {
				o.logger.Print("[tueur] arrêt")
				return
			}
		case <-timer.C:
			ids := make([]string, 0, len(peers))
			for id := range peers {
				if id != "tueur" {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			ids = append(ids, "tueur")
			for _, id := range ids {
				if !o.send(out, Message{IdentifiantProcessus: id, Status: StatusKill}) {
					return
				}
			}
		}
	}
}
