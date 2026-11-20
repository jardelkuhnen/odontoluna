// Servidor HTTP da API.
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

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/observability"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

const (
	shutdownTimeout = 15 * time.Second
	// nrFlushTimeout é o tempo para o agente do New Relic enviar o que ainda
	// está em buffer ao encerrar.
	nrFlushTimeout = 5 * time.Second
)

func main() {
	logger := logging.New(os.Stdout)
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Falha de observabilidade não derruba a API: segue sem o agente (app nil).
	nrApp, err := observability.New(cfg.Observability())
	if err != nil {
		logger.Error("new relic disabled", "err", err)
	}
	// Roda depois do srv.Shutdown: as últimas requisições entram no envio final.
	defer nrApp.Shutdown(nrFlushTimeout)
	logger = observability.WrapLogger(nrApp, logger)
	slog.SetDefault(logger)

	sender, err := mail.NewSMTP(mail.SMTPConfig{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.MailFrom,
	})
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.New(cfg, logger, pool, sender, server.WithNewRelic(nrApp)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      35 * time.Second, // acima do timeout de 30 s por requisição
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// Sinal recebido: para de aceitar conexões e espera as requisições em curso.
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
