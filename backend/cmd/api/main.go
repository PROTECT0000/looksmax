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
	"github.com/go-chi/httprate"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"looksmax/internal/agent"
	"looksmax/internal/analytics"
	"looksmax/internal/app"
	"looksmax/internal/auth"
	"looksmax/internal/config"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
	"looksmax/internal/metrics"
	"looksmax/internal/storage"
	"looksmax/internal/web"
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
	logger := slog.Default()
	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()
	metrics.RegisterPoolCollector(database.Pool)

	store, err := storage.NewS3(ctx, storage.S3Config{
		Endpoint: cfg.S3Endpoint, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		Bucket: cfg.S3Bucket, Region: cfg.S3Region, UseSSL: cfg.S3UseSSL,
		PublicEndpoint: cfg.S3PublicEndpoint, PublicUseSSL: cfg.S3PublicUseSSL,
	})
	if err != nil {
		return err
	}

	baseLLM, err := llm.New(cfg.LLM)
	if err != nil {
		return err
	}
	client := llm.Instrument(baseLLM, llm.InstrumentOptions{
		DB: database, DailyQuota: cfg.AIDailyQuota,
		InputPricePerMTok: cfg.LLM.InputPricePerMTok, OutputPricePerMTok: cfg.LLM.OutputPricePerMTok,
		Logger: logger, ModelFor: cfg.LLM.ModelFor,
	})
	embedder, err := llm.NewEmbedder(cfg.Embedding)
	if err != nil {
		return err
	}
	if embedder == nil {
		logger.Warn("embeddings disabled (EMBEDDING_API_KEY empty): search uses full-text + trigram only")
	}

	tracker := analytics.NewPgTracker(database, logger)
	tracker.Start(ctx)
	defer tracker.Close()
	analytics.StartRefresher(ctx, database, 0)

	// Agent harness: tools from every module, then the runner that uses them.
	reg := agent.NewRegistry()
	deps := &app.Deps{
		Cfg: cfg, DB: database, Store: store, LLM: client, Tracker: tracker, Registry: reg, Logger: logger,
	}
	if embedder != nil {
		deps.Embedder = embedder
	}
	app.RegisterTools(reg, deps)
	deps.Runner = agent.NewRunner(agent.RunnerDeps{
		LLM: client, DB: database, Registry: reg, Profiles: app.Profiles(),
		LoadImage: deps.Services().Media.LoadImage, Logger: logger,
		InputPricePerMTok: cfg.LLM.InputPricePerMTok, OutputPricePerMTok: cfg.LLM.OutputPricePerMTok,
	})
	if cfg.WorkerEnabled {
		if err := app.StartWorkers(ctx, deps); err != nil {
			return err
		}
	}

	tokens := auth.NewTokens(cfg.JWTSecret, cfg.AccessTokenTTL)
	authH := &auth.Handler{DB: database, Tokens: tokens, RefreshTTL: cfg.RefreshTokenTTL, Secure: cfg.IsProduction(), Tracker: tracker}
	analyticsH := &analytics.Handler{DB: database, Tracker: tracker}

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
		api.Use(httprate.LimitByIP(300, time.Minute))
		api.Group(func(pub chi.Router) {
			pub.Use(httprate.LimitByIP(20, time.Minute)) // brute-force protection for auth
			authH.PublicRoutes(pub)
		})
		api.Group(func(p chi.Router) {
			p.Use(httpx.RequireAuth(tokens))
			authH.Routes(p)
			analyticsH.Routes(p)
			app.Mount(p, deps)
		})
	})
	if spa := web.Handler(); spa != nil {
		r.Handle("/*", spa)
	}

	// No WriteTimeout: SSE streams (coach, Food Lens) can run for minutes.
	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: r, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	metricsSrv := &http.Server{Addr: cfg.MetricsAddr, Handler: promhttp.HandlerFor(metrics.Registry, promhttp.HandlerOpts{}), ReadHeaderTimeout: 5 * time.Second}

	errCh := make(chan error, 2)
	go func() { errCh <- metricsSrv.ListenAndServe() }()
	go func() {
		logger.Info("api listening", "addr", cfg.HTTPAddr, "metrics", cfg.MetricsAddr, "llm_provider", cfg.LLM.Provider, "llm_model", cfg.LLM.Model)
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
