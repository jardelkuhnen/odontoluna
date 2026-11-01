//go:build integration

package storage_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func TestMain(m *testing.M) { os.Exit(testutil.Main(m)) }

func TestS3RoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := storage.NewS3(testutil.NewStorageConfig(t))
	body := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("y"), 1000)...)

	url, err := s.PresignPut(ctx, "c/p/doc", "application/pdf", int64(len(body)), time.Minute)
	require.NoError(t, err)
	req, _ := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/pdf")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusOK, resp.StatusCode)

	obj, err := s.Stat(ctx, "c/p/doc", 8)
	require.NoError(t, err)
	assert.Equal(t, int64(len(body)), obj.Size)
	assert.Equal(t, body[:8], obj.Head)

	getURL, err := s.PresignGet(ctx, "c/p/doc", "exame final.pdf", false, time.Minute)
	require.NoError(t, err)
	resp, err = http.Get(getURL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	assert.Equal(t, body, got)
	assert.Contains(t, resp.Header.Get("Content-Disposition"), `filename="exame final.pdf"`)

	inlineURL, err := s.PresignGet(ctx, "c/p/doc", "exame final.pdf", true, time.Minute)
	require.NoError(t, err)
	resp, err = http.Get(inlineURL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Contains(t, resp.Header.Get("Content-Disposition"), "inline")

	require.NoError(t, s.Delete(ctx, "c/p/doc"))
	_, err = s.Stat(ctx, "c/p/doc", 8)
	assert.ErrorIs(t, err, storage.ErrObjectNotFound)
	assert.NoError(t, s.Delete(ctx, "c/p/doc"), "apagar de novo não é erro")
}

func TestS3StatShortObject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := storage.NewS3(testutil.NewStorageConfig(t))
	url, err := s.PresignPut(ctx, "k", "image/png", 3, time.Minute)
	require.NoError(t, err)
	req, _ := http.NewRequest(http.MethodPut, url, bytes.NewReader([]byte("abc")))
	req.Header.Set("Content-Type", "image/png")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	obj, err := s.Stat(ctx, "k", 12)

	require.NoError(t, err)
	assert.Equal(t, storage.Object{Size: 3, Head: []byte("abc")}, obj)
}
