package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"kumari.local/backend/db"
	"kumari.local/backend/internal/service"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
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
		log.Fatal("kw init | api | worker | sync | bootstrap-admin <username> | rotate <identity> | enroll <subject> <username>")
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
	case "bootstrap-admin":
		if len(os.Args) != 3 {
			log.Fatal("bootstrap-admin <username>")
		}
		invite, e := a.BootstrapAdmin(ctx, os.Args[2])
		if e != nil {
			log.Fatal("Bootstrap could not issue an invitation. Use the approved username and check whether bootstrap has already begun.")
		}
		must(json.NewEncoder(os.Stdout).Encode(invite))
	case "enroll":
		if a.Mode != "test" {
			log.Fatal("CLI enrollment is available only in test mode")
		}
		// The password is read from stdin so it never appears in shell history or process arguments.
		if len(os.Args) != 4 {
			log.Fatal("enroll <subject> <username>; password on the first line of stdin")
		}
		line, e := bufio.NewReader(os.Stdin).ReadString('\n')
		if e != nil && e != io.EOF {
			log.Fatal("read password from stdin")
		}
		setupKey, e := a.Enroll(ctx, os.Args[2], os.Args[3], strings.TrimRight(line, "\r\n"))
		must(e)
		must(json.NewEncoder(os.Stdout).Encode(service.M{"username": os.Args[3], "setupKey": setupKey}))
		fmt.Fprintln(os.Stderr, "Enter this private setup key in a time-based authenticator entry.")
	case "freshness":
		// The watermark limit after which current eligibility is suppressed. Pending TNRD validation of the figure.
		if len(os.Args) != 3 {
			log.Fatal("freshness <hours, 1-168>")
		}
		h, e := strconv.Atoi(os.Args[2])
		if e != nil || h < 1 || h > 168 {
			log.Fatal("freshness must be between 1 and 168 hours")
		}
		_, e = a.DB.Exec(ctx, "update runtime set freshness_hours=$1", h)
		must(e)
		fmt.Printf("freshness limit set to %d hours\n", h)
	case "sync":
		must(a.Step(ctx, true))
	case "connectors":
		// Runs every connector that is due, once. The worker does the same on each pass. Failures are
		// recorded on each connector, so a rejected file is reported in the log rather than as a crash.
		if e := a.RunConnectors(ctx); e != nil {
			log.Print("connector run finished with failures; inspect connector status")
		}
	case "worker":
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		next := time.Now()
		for {
			pull := (a.Source != "" || a.SourceFile != "") && !time.Now().Before(next)
			if e := a.Step(ctx, pull); e != nil {
				log.Print("worker failed, inspect source health")
			}
			if e := a.RunConnectors(ctx); e != nil {
				log.Print("connector run failed, inspect connector status")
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
		if a.Mode == "pilot" {
			host, _, err := net.SplitHostPort(addr)
			if err != nil || !net.ParseIP(host).IsLoopback() {
				log.Fatal("Pilot requires a loopback KW_LISTEN behind a trusted HTTPS proxy")
			}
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
