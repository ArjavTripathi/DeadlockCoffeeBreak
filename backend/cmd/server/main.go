// Command server runs the fantasy league API and the stats poller.
//
//	server        run the site
//	server demo   fill an empty database with past events, then exit
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/api"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/config"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/deadlock"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/demo"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/poller"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	if len(os.Args) > 1 {
		if os.Args[1] != "demo" {
			return errors.New("unknown command " + os.Args[1])
		}
		return demo.Load(ctx, st)
	}

	matches := deadlock.New(cfg.DeadlockAPIURL, cfg.DeadlockAPIKey)
	handler, err := api.New(cfg, st, matches, log)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: cfg.Addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute,
	}

	var background sync.WaitGroup
	background.Go(func() {
		p := &poller.Poller{Store: st, Matches: matches, Log: log}
		p.Run(ctx, cfg.PollInterval)
	})
	background.Go(func() {
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(grace)
	})

	log.Info("listening", "addr", cfg.Addr, "url", cfg.BaseURL)
	err = srv.ListenAndServe()
	stop()
	background.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
