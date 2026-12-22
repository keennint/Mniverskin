package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"skinapi/internal/api"
	"skinapi/internal/config"
	"skinapi/internal/diskcache"
	_ "skinapi/internal/provider/all"
	"skinapi/internal/service"
	_ "skinapi/internal/skintype/all"
)

func main() {
	cfg := config.Load()
	var handler slog.Handler = slog.NewTextHandler(os.Stderr, nil)
	if cfg.LogJSON {
		handler = slog.NewJSONHandler(os.Stderr, nil)
	}
	slog.SetDefault(slog.New(handler))

	svc, err := service.New(cfg.Providers)
	if err != nil {
		log.Fatal(err)
	}
	svc.SetStagger(time.Duration(cfg.ProviderStaggerMS) * time.Millisecond)
	svc.SetAdaptive(true)
	svc.SetMissTTL(time.Duration(cfg.MissTTLSeconds) * time.Second)
	pctx, stopPrewarm := context.WithCancel(context.Background())
	defer stopPrewarm()
	svc.StartPrewarm(pctx, 15*time.Second)
	// CacheMaxMB <= 0 disables the disk cache: diskcache.Open would treat it as unlimited.
	if cfg.CacheDir != "" {
		if cfg.CacheMaxMB <= 0 {
			slog.Warn("disk cache disabled: CACHE_MAX_MB must be > 0 when CACHE_DIR is set", "cacheMaxMB", cfg.CacheMaxMB)
		} else if d, err := diskcache.Open(cfg.CacheDir, int64(cfg.CacheMaxMB)<<20); err != nil {
			slog.Warn("disk cache disabled", "dir", cfg.CacheDir, "err", err)
		} else {
			svc.SetDisk(d)
			slog.Info("disk cache", "dir", cfg.CacheDir, "maxMB", cfg.CacheMaxMB)
		}
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(cfg, svc),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		MaxHeaderBytes:    16 << 10,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		slog.Info("listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Warn("shutdown", "err", err)
	}
}
