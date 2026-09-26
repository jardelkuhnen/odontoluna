// CLI de operação: migrações (goose) e dados de demonstração.
//
//	cli migrate up|down|status
//	cli seed demo
//
// Roda a partir de api/ (make -C api migrate|seed): as migrações são lidas
// de db/migrations, relativo ao diretório atual.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/caarlos0/env/v11"
	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx" do database/sql, usado pelo goose
	"github.com/pressly/goose/v3"

	"github.com/jardelkuhnen/odontoluna/api/cmd/cli/seed"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
)

const (
	migrationsDir = "db/migrations"
	usage         = "uso: cli migrate up|down|status | cli seed demo"
)

// A CLI só precisa do banco; config.Load exigiria também JWT_SECRET.
type cliConfig struct {
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
}

type command int

const (
	migrateUp command = iota + 1
	migrateDown
	migrateStatus
	seedDemo
)

var errUsage = errors.New(usage)

func main() {
	logger := logging.New(os.Stdout)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, logger); err != nil {
		logger.Error("cli failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer, logger *slog.Logger) error {
	cmd, err := parse(args)
	if err != nil {
		return err
	}
	cfg, err := env.ParseAs[cliConfig]()
	if err != nil {
		return err
	}
	if cmd == seedDemo {
		return runSeed(ctx, cfg.DatabaseURL, logger)
	}
	return runMigrate(ctx, cmd, cfg.DatabaseURL, out)
}

func parse(args []string) (command, error) {
	if len(args) != 2 {
		return 0, errUsage
	}
	switch args[0] + " " + args[1] {
	case "migrate up":
		return migrateUp, nil
	case "migrate down":
		return migrateDown, nil
	case "migrate status":
		return migrateStatus, nil
	case "seed demo":
		return seedDemo, nil
	}
	return 0, errUsage
}

func runMigrate(ctx context.Context, cmd command, url string, out io.Writer) error {
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	p, err := newProvider(sqlDB, os.DirFS(migrationsDir))
	if err != nil {
		return err
	}

	switch cmd {
	case migrateUp:
		results, err := p.Up(ctx)
		printResults(out, results)
		return err
	case migrateDown:
		result, err := p.Down(ctx)
		if result != nil {
			printResults(out, []*goose.MigrationResult{result})
		}
		return err
	default:
		statuses, err := p.Status(ctx)
		if err != nil {
			return err
		}
		for _, s := range statuses {
			applied := "pending"
			if s.State == goose.StateApplied {
				applied = s.AppliedAt.UTC().Format("2006-01-02T15:04:05Z")
			}
			_, _ = fmt.Fprintf(out, "%-22s %s\n", applied, s.Source.Path)
		}
		return nil
	}
}

// newProvider permite migração fora de ordem: a 00011 entrou antes das
// 00002–00010, reservadas a outras tarefas (docs/plan/mvp-tasks.md). Sem a
// opção, um banco que já tem a 00011 recusaria as de número menor.
func newProvider(sqlDB *sql.DB, migrations fs.FS) (*goose.Provider, error) {
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations, goose.WithAllowOutofOrder(true))
	if err != nil {
		return nil, fmt.Errorf("goose: %w", err)
	}
	return p, nil
}

func printResults(out io.Writer, results []*goose.MigrationResult) {
	if len(results) == 0 {
		_, _ = fmt.Fprintln(out, "nada a fazer")
	}
	for _, r := range results {
		_, _ = fmt.Fprintln(out, r)
	}
}

func runSeed(ctx context.Context, url string, logger *slog.Logger) error {
	pool, err := database.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	clinicID, err := seed.Demo(ctx, pool)
	if err != nil {
		return err
	}
	logger.Info("demo seeded", "clinic_id", clinicID)
	return nil
}
