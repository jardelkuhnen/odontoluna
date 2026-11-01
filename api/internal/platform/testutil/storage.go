package testutil

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go/modules/minio"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

// minioImage é o MinIO da Chainguard, fixado por digest: a imagem oficial
// (minio/minio no Docker Hub e quay.io) deixou de ser publicada.
const minioImage = "cgr.dev/chainguard/minio@sha256:3b6e40c30ecd5cea627e382ff0b82ca841f58c52294578787043ee80c8ef7c82"

var (
	minioOnce sync.Once
	minioErr  error
	minioCtr  *minio.MinioContainer
	minioCfg  storage.Config // sem Bucket
)

// NewStorageConfig sobe o MinIO (uma vez por pacote de teste, removido por
// Main) e devolve a configuração de um bucket novo, só deste teste.
func NewStorageConfig(t testing.TB) storage.Config {
	t.Helper()
	minioOnce.Do(setupMinio)
	if minioErr != nil {
		t.Fatalf("testutil: %v", minioErr)
	}
	cfg := minioCfg
	cfg.Bucket = "test-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(cfg.Endpoint), Region: cfg.Region, UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
	})
	if _, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{Bucket: &cfg.Bucket}); err != nil {
		t.Fatalf("testutil: create bucket: %v", err)
	}
	return cfg
}

// ConfigWithStorage é Config() apontando para um bucket novo do MinIO.
func ConfigWithStorage(t testing.TB) config.Config {
	t.Helper()
	s := NewStorageConfig(t)
	cfg := Config()
	cfg.StorageEndpoint, cfg.StorageRegion, cfg.StorageBucket = s.Endpoint, s.Region, s.Bucket
	cfg.StorageAccessKeyID, cfg.StorageSecretAccessKey = s.AccessKeyID, s.SecretAccessKey
	return cfg
}

func setupMinio() {
	ctx := context.Background()
	ctr, err := minio.Run(ctx, minioImage)
	if err != nil {
		minioErr = fmt.Errorf("start minio: %w", err)
		return
	}
	minioCtr = ctr
	addr, err := ctr.ConnectionString(ctx)
	if err != nil {
		minioErr = fmt.Errorf("minio address: %w", err)
		return
	}
	minioCfg = storage.Config{
		Endpoint: "http://" + addr, Region: "us-east-1",
		AccessKeyID: ctr.Username, SecretAccessKey: ctr.Password,
	}
}

// terminateMinio remove o container; chamado por Main.
func terminateMinio() error {
	if minioCtr == nil {
		return nil
	}
	return minioCtr.Terminate(context.Background())
}
