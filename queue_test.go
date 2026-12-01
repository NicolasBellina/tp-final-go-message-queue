package main

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func testQueue(t *testing.T) *Queue {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	q := NewQueue(nil)
	go q.Run(ctx)
	t.Cleanup(func() {
		cancel()
		select {
		case <-q.done:
		case <-time.After(2 * time.Second):
			t.Error("queue bloquée à l'arrêt")
		}
	})
	return q
}
func register(t *testing.T, q *Queue, id string) (<-chan Message, chan<- Message) {
	t.Helper()
	in, out, err := q.AddProcess(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return in, out
}
func receive(t *testing.T, in <-chan Message) Message {
	t.Helper()
	select {
	case m, ok := <-in:
		if !ok {
			t.Fatal("channel fermé trop tôt")
		}
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("message attendu non reçu")
		return Message{}
	}
}
func until(t *testing.T, in <-chan Message, status string) Message {
	t.Helper()
	for {
		m := receive(t, in)
		if m.Status == status {
			return m
		}
	}
}
func TestRegistrationAndDiscovery(t *testing.T) {
	q := testQueue(t)
	a, _ := register(t, q, "a")
	b, _ := register(t, q, "b")
	c, _ := register(t, q, "c")
	if _, _, err := q.AddProcess(context.Background(), "a"); err == nil {
		t.Fatal("doublon accepté")
	}
	if _, _, err := q.AddProcess(context.Background(), ""); err == nil {
		t.Fatal("identifiant vide accepté")
	}
	for _, check := range []struct {
		in   <-chan Message
		want []string
	}{{a, []string{"b", "c"}}, {b, []string{"a", "c"}}, {c, []string{"a", "b"}}} {
		for _, id := range check.want {
			m := receive(t, check.in)
			if m.Status != StatusNew || m.IdentifiantProcessus != id {
				t.Fatalf("notification incorrecte : %+v", m)
			}
		}
	}
}
func TestMissingRecipient(t *testing.T) {
	q := testQueue(t)
	in, out := register(t, q, "a")
	out <- Message{IdentifiantMessage: "a-1", IdentifiantProcessus: "absent", Status: StatusPut}
	m := receive(t, in)
	if m.Status != StatusError || m.IdentifiantMessage != "a-1" {
		t.Fatalf("erreur non corrélée : %+v", m)
	}
}
func TestAcknowledgementCorrelation(t *testing.T) {
	for _, status := range []string{StatusOK, StatusError} {
		t.Run(status, func(t *testing.T) {
			q := testQueue(t)
			a, ao := register(t, q, "a")
			b, bo := register(t, q, "b")
			_, co := register(t, q, "imposteur")
			ao <- Message{Message: `{"ville":"Paris"}`, IdentifiantMessage: "a-1", IdentifiantProcessus: "b", Status: StatusPut}
			m := until(t, b, StatusPut)
			if m.IdentifiantMessage != "a-1" {
				t.Fatal(m)
			}
			// Un autre processus ne peut pas confirmer le message à la place du destinataire.
			co <- Message{IdentifiantMessage: "a-1", Status: StatusOK}
			bo <- Message{Message: "résultat du parseur", IdentifiantMessage: "a-1", Status: status}
			ack := until(t, a, status)
			if ack.IdentifiantMessage != "a-1" || ack.Message != "résultat du parseur" || ack.IdentifiantProcessus != "" {
				t.Fatalf("retour incorrect : %+v", ack)
			}
		})
	}
}
func TestSlowRecipientFIFO(t *testing.T) {
	q := testQueue(t)
	a, ao := register(t, q, "a")
	b, bo := register(t, q, "b")
	c, co := register(t, q, "c")
	// b ne lit rien pendant 200 envois. Il ne doit pas bloquer a -> c.
	for i := 0; i < 200; i++ {
		ao <- Message{Message: fmt.Sprint(i), IdentifiantMessage: fmt.Sprintf("a-%d", i), IdentifiantProcessus: "b", Status: StatusPut}
	}
	ao <- Message{IdentifiantMessage: "control", IdentifiantProcessus: "c", Status: StatusPut}
	if m := until(t, c, StatusPut); m.IdentifiantMessage != "control" {
		t.Fatal(m)
	}
	co <- Message{IdentifiantMessage: "control", Status: StatusOK}
	until(t, a, StatusOK)
	for i := 0; i < 200; i++ {
		m := until(t, b, StatusPut)
		if m.Message != fmt.Sprint(i) {
			t.Fatalf("ordre FIFO : %s au lieu de %d", m.Message, i)
		}
		bo <- Message{IdentifiantMessage: m.IdentifiantMessage, Status: StatusOK}
	}
}
func TestDuplicateIDPreservesOriginal(t *testing.T) {
	q := testQueue(t)
	a, ao := register(t, q, "a")
	b, bo := register(t, q, "b")
	c, co := register(t, q, "c")
	ao <- Message{IdentifiantMessage: "unique", IdentifiantProcessus: "b", Status: StatusPut}
	until(t, b, StatusPut)
	co <- Message{IdentifiantMessage: "unique", IdentifiantProcessus: "b", Status: StatusPut}
	until(t, c, StatusError)
	bo <- Message{IdentifiantMessage: "unique", Status: StatusOK}
	until(t, a, StatusOK)
}
func TestRecipientExitFailsPending(t *testing.T) {
	q := testQueue(t)
	a, ao := register(t, q, "a")
	b, bo := register(t, q, "b")
	ao <- Message{IdentifiantMessage: "a-1", IdentifiantProcessus: "b", Status: StatusPut}
	until(t, b, StatusPut)
	close(bo)
	if m := until(t, a, StatusError); m.IdentifiantMessage != "a-1" {
		t.Fatal(m)
	}
	if m := until(t, a, StatusGone); m.IdentifiantProcessus != "b" {
		t.Fatal(m)
	}
}
func TestKillRouting(t *testing.T) {
	q := testQueue(t)
	a, _ := register(t, q, "a")
	_, ko := register(t, q, "tueur")
	ko <- Message{IdentifiantProcessus: "a", Status: StatusKill}
	until(t, a, StatusKill)
}
func TestClosedQueueRegistration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	q := NewQueue(nil)
	go q.Run(ctx)
	cancel()
	<-q.done
	if _, _, err := q.AddProcess(context.Background(), "a"); err != ErrQueueClosed {
		t.Fatalf("erreur attendue : %v", err)
	}
}
