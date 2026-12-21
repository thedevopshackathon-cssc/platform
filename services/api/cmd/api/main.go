// Command api runs the hackathon server: REST API, live events and the terminal WebSocket.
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

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/auth"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/config"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/events"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/mail"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/httpapi"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/play"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/sim"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/store"
)

func main() {
	// "api healthcheck" asks the running server if it is healthy, for container health checks (the image has no curl).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	settings, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	storage, err := store.Open(ctx, settings.DatabaseURL)
	if err != nil {
		return err
	}
	defer storage.Close()

	simulator, err := sim.New(sim.Config{ChallengeDir: settings.ChallengeDir, ThemeFile: settings.ThemeFile})
	if err != nil {
		return err
	}
	service := play.New(storage, simulator, auth.NewSessions(storage.Pool, settings.SessionSecret), events.NewHub(), settings)
	if settings.SMTPHost != "" {
		service.Mailer = &mail.SMTP{Host: settings.SMTPHost, Port: settings.SMTPPort, Username: settings.SMTPUser, Password: settings.SMTPPassword, From: settings.SMTPFrom}
	} else {
		logger.Warn("HK_SMTP_HOST is not set: verification codes are only written to this log, no email is sent")
	}
	if err := service.SyncCatalog(ctx); err != nil {
		return err
	}
	if err := service.EnsureAdmin(ctx); err != nil {
		return err
	}

	// Rounds freeze and end by themselves when their time comes.
	go service.RunRoundTimers(ctx)

	// Teams that never confirmed their email within a day are removed, which frees their name and emails.
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if removed, err := service.PurgeStaleTeams(ctx); err != nil {
					logger.Error("could not remove unverified teams", "error", err)
				} else if removed > 0 {
					logger.Info("removed teams that never confirmed their email", "count", removed)
				}
			}
		}
	}()

	server := &http.Server{
		Addr:              settings.ListenAddr,
		Handler:           httpapi.New(service, settings, logger).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	logger.Info("api listening", "addr", settings.ListenAddr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

// healthcheck returns 0 when the local server answers /healthz.
func healthcheck() int {
	address := os.Getenv("HK_LISTEN_ADDR")
	if address == "" {
		address = ":8080"
	}
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://127.0.0.1" + address + "/api/v1/healthz")
	if err != nil {
		return 1
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 1
	}

	return 0
}
