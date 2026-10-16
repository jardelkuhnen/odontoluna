//go:build integration

package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

// Com o banco no ar o /healthz responde 200.
func TestHealthzWithDatabase(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)

	w := httptest.NewRecorder()
	New(config.Config{AppURL: appURL}, logging.New(io.Discard), pool, &mail.FakeSender{}).
		ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"data":{"status":"ok"}}`, w.Body.String())
}
