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

	"github.com/alexander-nielson/date-alex/content"
	"github.com/alexander-nielson/date-alex/internal/config"
	"github.com/alexander-nielson/date-alex/internal/handlers"
	"github.com/alexander-nielson/date-alex/internal/middleware"
	"github.com/alexander-nielson/date-alex/internal/notify"
	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/internal/store"
	staticassets "github.com/alexander-nielson/date-alex/ui/static"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.LoadFromEnv()
	if err != nil {
		logger.Error("invalid configuration", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var threadStore store.ThreadStore
	if cfg.GCPProjectID != "" {
		fs, err := store.NewFirestoreStore(ctx, cfg.GCPProjectID, cfg.FirestoreDatabaseID, cfg.FirestoreCollection)
		if err != nil {
			logger.Error("failed to initialize firestore store", "err", err)
			os.Exit(1)
		}
		threadStore = fs
		logger.Info("using firestore store", "collection", cfg.FirestoreCollection)
	} else {
		threadStore = store.NewMemoryStore()
		logger.Info("GCP_PROJECT_ID unset; using in-memory store for local dev")
	}
	defer func() {
		if err := threadStore.Close(); err != nil {
			logger.Error("failed closing store", "err", err)
		}
	}()

	profile := content.MustLoad()
	turnstile := security.NewTurnstileVerifier(cfg.TurnstileSecretKey)
	dispatcher := notify.NewAsyncDispatcher(cfg, logger)

	handlerChain := newServerHandler(cfg, profile, threadStore, turnstile, dispatcher)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handlerChain,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server error", "err", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutting down gracefully")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown error", "err", err)
			os.Exit(1)
		}
		if err := dispatcher.Shutdown(shutdownCtx); err != nil {
			logger.Error("notifier drain error", "err", err)
		}
	}
}

func newServerHandler(
	cfg *config.Config,
	profile *content.Profile,
	threadStore store.ThreadStore,
	turnstile security.TurnstileVerifier,
	notifier handlers.ThreadNotifier,
) http.Handler {
	home := &handlers.HomeHandler{
		Profile:          profile,
		BaseURL:          cfg.BaseURL,
		TurnstileSiteKey: cfg.TurnstileSiteKey,
		SigningSecret:    cfg.AdminSigningSecret,
	}
	sub := &handlers.SubmissionHandler{
		Profile:          profile,
		Store:            threadStore,
		Turnstile:        turnstile,
		Notifier:         notifier,
		SigningSecret:    cfg.AdminSigningSecret,
		BaseURL:          cfg.BaseURL,
		IsCloudEnv:       cfg.IsCloudEnv(),
		IPDailyLimit:     cfg.IPDailyLimit,
		GlobalDailyLimit: cfg.GlobalDailyLimit,
	}
	scr := &handlers.ScrollHandler{
		Store:            threadStore,
		Turnstile:        turnstile,
		Notifier:         notifier,
		SigningSecret:    cfg.AdminSigningSecret,
		BaseURL:          cfg.BaseURL,
		TurnstileSiteKey: cfg.TurnstileSiteKey,
		IsCloudEnv:       cfg.IsCloudEnv(),
	}

	rateLimiter := middleware.NewIPRateLimiter(cfg.IsCloudEnv())
	chatRateLimiter := middleware.NewChatRateLimiter(cfg.IsCloudEnv())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handlers.Healthz)
	mux.HandleFunc("GET /robots.txt", handlers.RobotsTxt)
	mux.HandleFunc("GET /llms.txt", handlers.AIAgentsTxt)
	mux.HandleFunc("GET /ai.txt", handlers.AIAgentsTxt)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(staticassets.FaviconICO())
	})
	mux.HandleFunc("GET /apple-touch-icon.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(staticassets.AppleTouchIconPNG())
	})
	mux.HandleFunc("GET /", home.ServeHome)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticassets.DistFS()))))

	mux.Handle("POST /submit/poem", rateLimiter.Middleware(http.HandlerFunc(sub.HandlePoem)))
	mux.Handle("POST /submit/date", rateLimiter.Middleware(http.HandlerFunc(sub.HandleDate)))
	mux.Handle("POST /submit/message", rateLimiter.Middleware(http.HandlerFunc(sub.HandleMessage)))

	mux.HandleFunc("GET /scroll/{token}", scr.ViewScroll)
	mux.HandleFunc("GET /scroll/{token}/stream", scr.StreamScroll)
	mux.Handle("POST /scroll/{token}/reply", chatRateLimiter.Middleware(http.HandlerFunc(scr.HandleReply)))
	mux.Handle("POST /scroll/{token}/upgrade", chatRateLimiter.Middleware(http.HandlerFunc(scr.HandleUpgrade)))

	return middleware.RequireCloudflareOrigin(cfg)(middleware.SecurityHeaders(mux))
}
