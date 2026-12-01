package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
)

var ErrQueueClosed = errors.New("la queue est arrêtée")

type registration struct {
	id    string
	reply chan registrationResult
}
type registrationResult struct {
	in, out chan Message
	err     error
}
type process struct {
	in, out  chan Message
	mailbox  []Message
	stopping bool
}
type delivery struct{ sender, recipient string }

// Queue appartient exclusivement à Run : aucun accès concurrent aux maps.
// Chaque processus a deux channels et une boîte FIFO, qui sert de tampon.
type Queue struct {
	processes map[string]*process
	pending   map[string]delivery
	add       chan registration
	done      chan struct{}
	observe   func(Event)
}

func NewQueue(observe func(Event)) *Queue {
	return &Queue{processes: make(map[string]*process), pending: make(map[string]delivery), add: make(chan registration), done: make(chan struct{}), observe: observe}
}

// AddProcess fonctionne pendant Run. Un identifiant ne peut être enregistré deux fois.
// Le processus lit in, écrit out, puis ferme out lorsqu'il se termine.
func (q *Queue) AddProcess(ctx context.Context, id string) (<-chan Message, chan<- Message, error) {
	r := registration{id: id, reply: make(chan registrationResult, 1)}
	select {
	case q.add <- r:
	case <-q.done:
		return nil, nil, ErrQueueClosed
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	// Une fois la demande acceptée, attendre sa réponse évite une inscription orpheline.
	result := <-r.reply
	return result.in, result.out, result.err
}

func (q *Queue) emit(kind, from, to string, msg Message) {
	if q.observe != nil {
		q.observe(Event{Kind: kind, From: from, To: to, Message: msg})
	}
}
func (q *Queue) enqueue(id string, m Message) {
	if p, ok := q.processes[id]; ok {
		p.mailbox = append(p.mailbox, m)
	}
}
func (q *Queue) register(r registration) {
	if r.id == "" {
		r.reply <- registrationResult{err: errors.New("identifiant vide")}
		return
	}
	if _, ok := q.processes[r.id]; ok {
		r.reply <- registrationResult{err: fmt.Errorf("processus %q déjà enregistré", r.id)}
		return
	}
	p := &process{in: make(chan Message), out: make(chan Message)}
	ids := make([]string, 0, len(q.processes))
	for id := range q.processes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		q.enqueue(id, Message{Message: r.id, IdentifiantProcessus: r.id, Status: StatusNew})
		p.mailbox = append(p.mailbox, Message{Message: id, IdentifiantProcessus: id, Status: StatusNew})
	}
	q.processes[r.id] = p
	q.emit("registered", r.id, "queue", Message{Status: StatusNew})
	r.reply <- registrationResult{in: p.in, out: p.out}
}
func (q *Queue) fail(sender string, m Message, reason string) {
	m.Status = StatusError
	m.Message = reason
	m.IdentifiantProcessus = ""
	q.enqueue(sender, m)
	q.emit("error", "queue", sender, m)
}
func (q *Queue) route(sender string, m Message) {
	switch m.Status {
	case StatusPut:
		if m.IdentifiantMessage == "" {
			q.fail(sender, m, "identifiant de message vide")
			return
		}
		if _, ok := q.pending[m.IdentifiantMessage]; ok {
			q.fail(sender, m, "identifiant de message déjà en attente")
			return
		}
		p, ok := q.processes[m.IdentifiantProcessus]
		if !ok || p.stopping {
			q.fail(sender, m, "destinataire inconnu ou en cours d'arrêt")
			return
		}
		q.pending[m.IdentifiantMessage] = delivery{sender, m.IdentifiantProcessus}
		q.enqueue(m.IdentifiantProcessus, m)
		q.emit("put", sender, m.IdentifiantProcessus, m)
	case StatusOK, StatusError:
		d, ok := q.pending[m.IdentifiantMessage]
		if !ok || d.recipient != sender {
			q.emit("ignored", sender, "queue", m)
			return
		}
		delete(q.pending, m.IdentifiantMessage)
		m.IdentifiantProcessus = ""
		q.enqueue(d.sender, m)
		q.emit("ack", sender, d.sender, m)
	case StatusKill:
		if p, ok := q.processes[m.IdentifiantProcessus]; ok && !p.stopping {
			p.stopping = true
			q.enqueue(m.IdentifiantProcessus, m)
			q.emit("kill", sender, m.IdentifiantProcessus, m)
		}
	default:
		q.fail(sender, m, "statut non pris en charge")
	}
}
func (q *Queue) remove(id string) {
	close(q.processes[id].in)
	delete(q.processes, id)
	for mid, d := range q.pending {
		if d.sender == id || d.recipient == id {
			delete(q.pending, mid)
			if d.sender != id {
				q.fail(d.sender, Message{IdentifiantMessage: mid}, "destinataire arrêté avant confirmation")
			}
		}
	}
	for peer := range q.processes {
		q.enqueue(peer, Message{Message: id, IdentifiantProcessus: id, Status: StatusGone})
	}
	q.emit("stopped", id, "queue", Message{Status: StatusGone})
}

// Run multiplexe un nombre dynamique de channels avec reflect.Select.
// Les envois ne bloquent jamais le routage : ils sont sélectionnés seulement
// quand le destinataire est prêt. L'ordre FIFO est conservé par destinataire.
// L'annulation du contexte sert uniquement à arrêter l'application, pas à
// expirer des messages : aucun timeout et aucune répétition du protocole.
func (q *Queue) Run(ctx context.Context) {
	defer close(q.done)
	defer func() {
		for _, p := range q.processes {
			close(p.in)
		}
	}()
	for {
		cases := []reflect.SelectCase{
			{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(ctx.Done())},
			{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(q.add)},
		}
		type operation struct {
			id   string
			send bool
		}
		ops := []operation{{}, {}}
		for id, p := range q.processes {
			cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(p.out)})
			ops = append(ops, operation{id: id})
			if len(p.mailbox) > 0 {
				cases = append(cases, reflect.SelectCase{Dir: reflect.SelectSend, Chan: reflect.ValueOf(p.in), Send: reflect.ValueOf(p.mailbox[0])})
				ops = append(ops, operation{id: id, send: true})
			}
		}
		chosen, value, ok := reflect.Select(cases)
		switch chosen {
		case 0:
			return
		case 1:
			q.register(value.Interface().(registration))
		default:
			op := ops[chosen]
			if op.send {
				p := q.processes[op.id]
				p.mailbox[0] = Message{}
				p.mailbox = p.mailbox[1:]
			} else if !ok {
				q.remove(op.id)
			} else {
				q.route(op.id, value.Interface().(Message))
			}
		}
	}
}
