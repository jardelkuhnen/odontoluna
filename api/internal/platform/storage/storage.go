// Package storage guarda arquivos em object storage privado compatível com
// S3 (Supabase Storage, MinIO, S3, R2). O arquivo nunca é público: o acesso
// é por URL pré-assinada de curta duração.
package storage

import (
	"context"
	"errors"
	"time"
)

// ErrObjectNotFound: não há objeto na chave.
var ErrObjectNotFound = errors.New("storage: object not found")

// Config descreve o bucket; vem das variáveis STORAGE_* (platform/config).
type Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// Store é o object storage. Interface porque o provedor é uma dependência
// externa trocável (AGENTS.md §5).
type Store interface {
	// PresignPut devolve a URL para enviar o objeto com PUT. Tipo e tamanho
	// entram na assinatura: o envio com outro Content-Type ou Content-Length
	// é recusado pelo storage.
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, error)
	// Put grava o objeto a partir da própria API (arquivos gerados no servidor).
	Put(ctx context.Context, key, contentType string, body []byte) error
	// PresignGet devolve a URL de leitura. Com inline, o navegador exibe o
	// arquivo; sem, baixa com filename como nome.
	PresignGet(ctx context.Context, key, filename string, inline bool, ttl time.Duration) (string, error)
	// Stat devolve o tamanho do objeto e seus primeiros n bytes (ou todos,
	// se forem menos). Sem objeto: ErrObjectNotFound.
	Stat(ctx context.Context, key string, n int) (Object, error)
	// Delete apaga o objeto; chave inexistente não é erro.
	Delete(ctx context.Context, key string) error
}

// Object é o resultado de Stat.
type Object struct {
	Size int64
	Head []byte
}
