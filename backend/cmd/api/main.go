// Command api runs the Looksmax HTTP API, background workers and the metrics endpoint.
//
//	api            serve (default)
//	api migrate    apply database migrations with the owner role
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"looksmax/internal/analytics"
	"looksmax/internal/auth"
	"looksmax/internal/config"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/metrics"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "migrate":
		err = db.Migrate(ctx, cfg.DatabaseOwnerURL)
	case "serve":
		err = serve(ctx, cfg)
	default:
		slog.Error("unknown command", "cmd", cmd)
		os.Exit(2)
	}
	if err != nil {
		slog.Error(cmd+" failed", "err", err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, cfg config.Config) error {
	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	tokens := auth.NewTokens(cfg.JWTSecret, cfg.AccessTokenTTL)
	var tracker analytics.Tracker = analytics.Noop{}
	authH := &auth.Handler{DB: database, Tokens: tokens, RefreshTTL: cfg.RefreshTokenTTL, Secure: cfg.IsProduction(), Tracker: tracker}

	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, httpx.Recoverer, httpx.Metrics, httpx.Logger)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := database.Pool.Ping(r.Context()); err != nil {
			httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_unavailable"})
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Route("/api", func(api chi.Router) {
		authH.PublicRoutes(api)
		api.Group(func(p chi.Router) {
			p.Use(httpx.RequireAuth(tokens))
			authH.Routes(p)
		})
	})

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	metricsSrv := &http.Server{Addr: cfg.MetricsAddr, Handler: promhttp.HandlerFor(metrics.Registry, promhttp.HandlerOpts{}), ReadHeaderTimeout: 5 * time.Second}

	errCh := make(chan error, 2)
	go func() { errCh <- metricsSrv.ListenAndServe() }()
	go func() {
		slog.Info("api listening", "addr", cfg.HTTPAddr, "metrics", cfg.MetricsAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = metricsSrv.Shutdown(shutdownCtx)
	return srv.Shutdown(shutdownCtx)
}
