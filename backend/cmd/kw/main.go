package main

import (
	"context"
	"encoding/json"
	"fmt"
	"kumari.local/backend/db"
	"kumari.local/backend/internal/service"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	if len(os.Args) < 2 {
		log.Fatal("kw init | api | worker | sync | rotate <identity>")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	a, err := service.Open(ctx)
	must(err)
	defer a.DB.Close()
	switch os.Args[1] {
	case "init":
		must(db.Migrate(ctx, a.DB))
		t, e := a.Init(ctx)
		must(e)
		must(json.NewEncoder(os.Stdout).Encode(t))
		return
	case "rotate":
		if len(os.Args) != 3 {
			log.Fatal("role required")
		}
		t, e := a.Rotate(ctx, os.Args[2])
		must(e)
		fmt.Println(t)
		return
	}
	var mode string
	must(a.DB.QueryRow(ctx, "select mode from runtime").Scan(&mode))
	if mode != a.Mode {
		log.Fatal("wrong database for KW_MODE")
	}
	switch os.Args[1] {
	case "sync":
		must(a.Step(ctx, true))
	case "worker":
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		next := time.Now()
		for {
			pull := (a.Source != "" || a.SourceFile != "") && !time.Now().Before(next)
			if e := a.Step(ctx, pull); e != nil {
				log.Print("worker failed, inspect source health")
			}
			if pull {
				next = time.Now().Add(5 * time.Minute)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	case "api":
		addr := os.Getenv("KW_LISTEN")
		if addr == "" {
			addr = "127.0.0.1:8080"
		}
		srv := &http.Server{Addr: addr, Handler: a.Handler(), ReadTimeout: 30 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second, ReadHeaderTimeout: 5 * time.Second}
		go func() {
			<-ctx.Done()
			stop, done := context.WithTimeout(context.Background(), 8*time.Second)
			defer done()
			srv.Shutdown(stop)
		}()
		log.Printf("Kumari Works %s at %s", a.Mode, addr)
		if e := srv.ListenAndServe(); e != http.ErrServerClosed {
			must(e)
		}
	default:
		log.Fatal("unknown command")
	}
}
