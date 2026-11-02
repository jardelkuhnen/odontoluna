// Package testutil sobe o Postgres dos testes de integração e cria dados
// de apoio (AGENTS.md §11). Só é importado por arquivos com
// //go:build integration.
package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx" do database/sql, usado pelo goose
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
)

// Banco com as migrações aplicadas; cada teste recebe uma cópia dele.
const templateDB = "odontoluna_template"

var (
	setupOnce sync.Once
	setupErr  error
	baseURL   *url.URL
	admin     *pgxpool.Pool // no banco "postgres": cria e apaga os bancos de teste
	pgCtr     *postgres.PostgresContainer

	// CREATE DATABASE ... TEMPLATE falha se outra cópia do mesmo template
	// estiver em andamento; serializar custa pouco.
	createMu sync.Mutex
)

// NewDB devolve um pool para um banco novo, com as migrações aplicadas e
// isolado dos outros testes; o banco é apagado no fim do teste. O container
// sobe uma vez por pacote de teste (processo) e é removido por Main; o Ryuk
// é só a rede de segurança para um processo que morre antes disso.
func NewDB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool, drop, err := newDB(context.Background())
	if err != nil {
		t.Fatalf("testutil: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		if err := drop(); err != nil {
			t.Errorf("testutil: %v", err)
		}
	})
	return pool
}

// NewSharedDB é o NewDB para dados que vivem o processo inteiro (dataset dos
// benchmarks, criado uma vez em vez de uma por teste). Não há limpeza: Main
// remove o container, e com ele o banco, no fim do pacote.
func NewSharedDB(ctx context.Context) (*pgxpool.Pool, error) {
	pool, _, err := newDB(ctx)
	return pool, err
}

// newDB copia o template; drop apaga a cópia (depois de fechar o pool).
func newDB(ctx context.Context) (pool *pgxpool.Pool, drop func() error, err error) {
	setupOnce.Do(setup)
	if setupErr != nil {
		return nil, nil, setupErr
	}
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	createMu.Lock()
	_, err = admin.Exec(ctx, "create database "+name+" template "+templateDB)
	createMu.Unlock()
	if err != nil {
		return nil, nil, fmt.Errorf("create database: %w", err)
	}
	pool, err = database.New(ctx, dbURL(name))
	if err != nil {
		return nil, nil, err
	}
	drop = func() error {
		if _, err := admin.Exec(context.Background(), "drop database "+name+" with (force)"); err != nil {
			return fmt.Errorf("drop database: %w", err)
		}
		return nil
	}
	return pool, drop, nil
}

// Main roda os testes do pacote e remove os containers (Postgres e MinIO) no
// fim.
// Todo pacote que usa NewDB declara:
//
//	func TestMain(m *testing.M) { os.Exit(testutil.Main(m)) }
func Main(m *testing.M) int {
	code := m.Run()
	if admin != nil {
		admin.Close()
	}
	if err := terminateMinio(); err != nil {
		fmt.Fprintf(os.Stderr, "testutil: terminate minio: %v\n", err)
		if code == 0 {
			code = 1
		}
	}
	if pgCtr != nil {
		if err := pgCtr.Terminate(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "testutil: terminate postgres: %v\n", err)
			if code == 0 {
				code = 1
			}
		}
	}
	return code
}

// Migrate aplica as migrações (goose) no banco da URL.
func Migrate(ctx context.Context, connString string) error {
	p, closeDB, err := migrations(connString)
	if err != nil {
		return err
	}
	defer closeDB()
	_, err = p.Up(ctx)
	return err
}

// Rollback desfaz todas as migrações, para testar os blocos Down.
func Rollback(ctx context.Context, connString string) error {
	p, closeDB, err := migrations(connString)
	if err != nil {
		return err
	}
	defer closeDB()
	_, err = p.DownTo(ctx, 0)
	return err
}

func migrations(connString string) (*goose.Provider, func(), error) {
	sqlDB, err := sql.Open("pgx", connString)
	if err != nil {
		return nil, nil, fmt.Errorf("open database: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migrationsDir()))
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("goose: %w", err)
	}
	return p, func() { _ = sqlDB.Close() }, nil
}

func setup() {
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:16",
		postgres.WithDatabase(templateDB),
		postgres.BasicWaitStrategies(),
	)
	pgCtr = ctr // mesmo com erro: Run devolve o container criado para o Terminate
	if err != nil {
		setupErr = fmt.Errorf("start postgres: %w", err)
		return
	}
	connString, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		setupErr = err
		return
	}
	if baseURL, err = url.Parse(connString); err != nil {
		setupErr = err
		return
	}
	// Migrate fecha suas conexões ao terminar: o template não pode ter
	// conexões abertas na hora de ser copiado.
	if err := Migrate(ctx, connString); err != nil {
		setupErr = fmt.Errorf("migrate: %w", err)
		return
	}
	if admin, err = pgxpool.New(ctx, dbURL("postgres")); err != nil {
		setupErr = err
	}
}

func dbURL(name string) string {
	u := *baseURL
	u.Path = "/" + name
	return u.String()
}

// migrationsDir acha api/db/migrations a partir deste arquivo, para os
// testes funcionarem a partir de qualquer pacote.
func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "db", "migrations")
}
