package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/db"
	"github.com/nosignal0k/flow/internal/httpapi"
	"github.com/nosignal0k/flow/internal/scheduler"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/pgstore"
	"github.com/nosignal0k/flow/internal/version"
	"github.com/nosignal0k/flow/internal/webhook"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "serve":
		err = runServe()
	case "migrate":
		err = runMigrate()
	case "version":
		fmt.Printf("flow %s\n", version.Version)
	case "healthcheck":
		err = runHealthcheck()
	case "export":
		fmt.Fprintln(os.Stderr, "flow export: readable UTF-8 JSON backup export will be implemented in Milestone 5")
		os.Exit(1)
	case "import":
		fmt.Fprintln(os.Stderr, "flow import: atomic JSON backup import will be implemented in Milestone 5")
		os.Exit(1)
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}

	if err != nil {
		slog.Error("command failed", "cmd", os.Args[1], "err", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`flow - self-hosted minimalist team & Agent project management system

Usage:
  flow <command>

Commands:
  serve        Run database migrations and start the HTTP API & Web server
  migrate      Apply embedded PostgreSQL SQL migrations and exit
  healthcheck  Probe local /api/v1/health endpoint (for container healthchecks)
  export       Export readable UTF-8 JSON backup (Milestone 5)
  import       Import readable UTF-8 JSON backup (Milestone 5)
  version      Print build version`)
}

func runMigrate() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := db.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	slog.Info("database migrations applied successfully")
	return nil
}

func runServe() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	st := pgstore.New(pool)
	oauthMgr := auth.NewOAuthManager(cfg)
	svc := service.New(st, cfg, oauthMgr)

	sched := scheduler.New(svc, time.Minute, slog.Default())
	sched.Start(ctx)
	defer sched.Stop()

	whWorker := webhook.NewWorker(st, cfg.WebhookAllowPrivate, slog.Default())
	svc.SetWebhookWaker(whWorker)
	whWorker.Start(ctx)
	defer whWorker.Stop()

	webFS, err := loadEmbeddedWebFS()
	if err != nil {
		return fmt.Errorf("load embedded web assets: %w", err)
	}
	srvHandler := httpapi.NewServer(svc, cfg, webFS)
	defer srvHandler.Close()

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srvHandler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("flow server listening", "addr", cfg.ListenAddr, "version", version.Version)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down flow server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
}

func healthcheckURL(listenAddr string) string {
	addr := strings.TrimSpace(listenAddr)
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err == nil {
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		addr = net.JoinHostPort(host, port)
	}
	return fmt.Sprintf("http://%s/api/v1/health", addr)
}

func runHealthcheck() error {
	url := healthcheckURL(os.Getenv("FLOW_LISTEN_ADDR"))
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck returned status %d", resp.StatusCode)
	}
	return nil
}
