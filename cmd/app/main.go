package main

import (
	"context"
	"database/sql"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	api "takt/internal/adapters/input/http"
	"takt/internal/adapters/output/postgres"
	"takt/internal/adapters/output/webhook"
	"takt/internal/application/commands"
	"takt/internal/application/platform"
	"takt/internal/application/queries"
	"takt/internal/infrastructure/outbox"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, e := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(20)
	secret, e := webhookKey()
	if e != nil {
		log.Fatal(e)
	}
	opts := postgres.Options{Trusted: env("CRM_URL", "http://127.0.0.1:8098/events"), Token: env("CRM_KEY", "local-demo"), Key: secret}
	store, e := postgres.New(ctx, db, opts)
	if e != nil {
		log.Fatal(e)
	}
	adminKey, e := platformKey()
	if e != nil {
		log.Fatal(e)
	}
	businesses := commands.New(store, store, time.Now)
	control := platform.New(store, adminKey, businesses)
	demo := os.Getenv("DEMO") == "1"
	if demo {
		if e = seed(ctx, store, opts); e != nil {
			log.Fatal(e)
		}
	}
	if e = store.ListenCalendar(ctx, os.Getenv("DATABASE_URL")); e != nil {
		log.Fatal(e)
	}
	go outbox.Run(ctx, store, webhook.New(opts.Trusted))
	server := &http.Server{BaseContext: func(net.Listener) context.Context { return ctx }, Addr: env("ADDR", "127.0.0.1:8087"), Handler: api.New(businesses, queries.New(store, store), control, "web/dist", demo), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second}
	go func() {
		<-ctx.Done()
		stop, finish := context.WithTimeout(context.Background(), 5*time.Second)
		defer finish()
		server.Shutdown(stop)
	}()
	log.Print("Такт • ", server.Addr)
	if e = server.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
