package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func runDemo(ctx context.Context, o processOptions) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	o.ctx = ctx
	q := NewQueue(o.observe)
	go q.Run(ctx)
	var wg sync.WaitGroup
	funcs := []struct {
		id  string
		run func(<-chan Message, chan<- Message, ...processOptions)
	}{{"premier_proc", premier_proc}, {"parser", second_proc}, {"tueur", troisieme_proc}}
	for _, p := range funcs {
		in, out, err := q.AddProcess(ctx, p.id)
		if err != nil {
			cancel()
			wg.Wait()
			<-q.done
			return err
		}
		wg.Add(1)
		go func(f func(<-chan Message, chan<- Message, ...processOptions), in <-chan Message, out chan<- Message) {
			defer wg.Done()
			f(in, out, o)
		}(p.run, in, out)
	}
	wg.Wait()
	cancel()
	<-q.done
	return nil
}
func main() {
	web := flag.Bool("web", false, "ouvrir le serveur de démonstration web")
	addr := flag.String("addr", "127.0.0.1:8080", "adresse du serveur web")
	interval := flag.Duration("interval", 3*time.Second, "intervalle entre deux messages")
	duration := flag.Duration("duration", 15*time.Second, "délai avant les messages kill")
	scenario := flag.String("scenario", "normal", "normal, bad-json ou unknown-target")
	flag.Parse()
	if *interval <= 0 || *duration <= 0 {
		log.Fatal("interval et duration doivent être positifs")
	}
	if !validScenario(*scenario) {
		log.Fatal("scénario inconnu")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *web {
		if err := serveWeb(ctx, *addr); err != nil {
			log.Fatal(err)
		}
		return
	}
	o := defaults()
	o.interval = *interval
	o.killAfter = *duration
	o.scenario = *scenario
	fmt.Println("File de messages Go : premier_proc, parser, tueur")
	if err := runDemo(ctx, o); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Tous les processus sont arrêtés.")
}
