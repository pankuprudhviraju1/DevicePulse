package main

import (
	"context"
	"github.com/pankuprudhviraju1/nuvriq-uem/internal/device"
	"github.com/pankuprudhviraju1/nuvriq-uem/internal/httpapi"
	"github.com/pankuprudhviraju1/nuvriq-uem/internal/postgres"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	dsn := env("DATABASE_URL", "postgres://uem:uem@localhost:5432/uem?sslmode=disable")
	max, _ := strconv.Atoi(env("DB_MAX_CONNS", "20"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := postgres.Open(ctx, dsn, int32(max))
	if err != nil {
		log.Error("connect database", "error", err)
		os.Exit(1)
	}
	defer st.Close()
	inactive, err := time.ParseDuration(env("DEFAULT_INACTIVE_AFTER", "1440h"))
	if err != nil {
		log.Error("invalid DEFAULT_INACTIVE_AFTER", "error", err)
		os.Exit(1)
	}
	srv := &http.Server{Addr: env("HTTP_ADDR", ":8080"), Handler: httpapi.New(device.NewService(st), log, inactive), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		log.Info("api listening", "address", srv.Addr)
		if e := srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
			log.Error("serve", "error", e)
			stop()
		}
	}()
	<-ctx.Done()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(c)
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
