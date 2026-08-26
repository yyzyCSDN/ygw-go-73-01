package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"idcpowercooling/internal/service"
)

func main() {
	cfg := ParseConfig()
	if err := ValidateTopology(DefaultTopology()); err != nil {
		log.Fatalf("topology: %v", err)
	}
	svc, err := BuildService(cfg)
	if err != nil {
		log.Fatalf("build service: %v", err)
	}
	monitor := service.NewMonitor(svc)
	server := NewServer(svc, monitor, cfg.DataDir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go monitor.Run(ctx, cfg.Interval)
	httpServer := &http.Server{Addr: cfg.Addr, Handler: server.Routes()}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		cancel()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	log.Printf("idcmon listening on %s, data dir %s", cfg.Addr, cfg.DataDir)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}
