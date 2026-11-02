package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	secret = []byte("0123456789abcdef0123456789abcdef")
	now    = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	claims = Claims{UserID: uuid.New(), ClinicID: uuid.New(), Role: Dentist}
)

func TestJWTRoundTrip(t *testing.T) {
	t.Parallel()
	j := NewJWT(secret)
	token, err := j.Issue(claims, now)
	require.NoError(t, err)

	got, err := j.Parse(token, now.Add(AccessTTL-time.Second))

	require.NoError(t, err)
	assert.NotEmpty(t, got.SessionID)
	got.SessionID = ""
	assert.Equal(t, claims, got)
}

func TestJWTSessionIDIsUniquePerToken(t *testing.T) {
	t.Parallel()
	j := NewJWT(secret)
	a, err := j.Issue(claims, now)
	require.NoError(t, err)
	b, err := j.Issue(claims, now)
	require.NoError(t, err)

	ca, err := j.Parse(a, now)
	require.NoError(t, err)
	cb, err := j.Parse(b, now)
	require.NoError(t, err)

	assert.NotEqual(t, ca.SessionID, cb.SessionID)
	assert.Equal(t, ca.SessionID, mustJTI(t, a))
}

func mustJTI(t *testing.T, token string) string {
	t.Helper()
	var got jwt.RegisteredClaims
	_, _, err := jwt.NewParser().ParseUnverified(token, &got)
	require.NoError(t, err)
	return got.ID
}

func TestJWTPayload(t *testing.T) {
	t.Parallel()
	token, err := NewJWT(secret).Issue(claims, now)
	require.NoError(t, err)

	var got jwt.MapClaims
	_, _, err = jwt.NewParser().ParseUnverified(token, &got)
	require.NoError(t, err)
	assert.Equal(t, claims.UserID.String(), got["sub"])
	assert.Equal(t, claims.ClinicID.String(), got["clinic_id"])
	assert.Equal(t, "dentist", got["role"])
	assert.Equal(t, float64(now.Unix()), got["iat"])
	assert.Equal(t, float64(now.Add(15*time.Minute).Unix()), got["exp"])
}

// sign assina claims arbitrárias, para testar tokens malformados.
func sign(t *testing.T, method jwt.SigningMethod, key any, c jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, c).SignedString(key)
	require.NoError(t, err)
	return s
}

func TestJWTParseRejects(t *testing.T) {
	t.Parallel()
	j := NewJWT(secret)
	valid, err := j.Issue(claims, now)
	require.NoError(t, err)
	exp := now.Add(time.Hour).Unix()
	good := func() jwt.MapClaims {
		return jwt.MapClaims{"sub": claims.UserID.String(), "clinic_id": claims.ClinicID.String(), "role": "admin", "exp": exp}
	}
	with := func(k string, v any) jwt.MapClaims { c := good(); c[k] = v; return c }
	without := func(k string) jwt.MapClaims { c := good(); delete(c, k); return c }

	tests := []struct {
		name  string
		token string
		at    time.Time
	}{
		{"expirado", valid, now.Add(AccessTTL)},
		{"outro segredo", sign(t, jwt.SigningMethodHS256, []byte("outro-segredo-com-32-bytes-000000"), good()), now},
		{"alg none", sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, good()), now},
		{"outro algoritmo HMAC", sign(t, jwt.SigningMethodHS512, secret, good()), now},
		{"adulterado", valid[:len(valid)-2] + "xx", now},
		{"lixo", "abc.def.ghi", now},
		{"sem exp", sign(t, jwt.SigningMethodHS256, secret, without("exp")), now},
		{"sub não é uuid", sign(t, jwt.SigningMethodHS256, secret, with("sub", "123")), now},
		{"clinic_id não é uuid", sign(t, jwt.SigningMethodHS256, secret, with("clinic_id", "x")), now},
		{"sem clinic_id", sign(t, jwt.SigningMethodHS256, secret, without("clinic_id")), now},
		{"papel desconhecido", sign(t, jwt.SigningMethodHS256, secret, with("role", "owner")), now},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := j.Parse(tt.token, tt.at)
			assert.ErrorIs(t, err, errInvalidToken)
		})
	}
}

func TestRoleValid(t *testing.T) {
	t.Parallel()
	for _, r := range []Role{Admin, Dentist, Reception} {
		assert.True(t, r.Valid(), r)
	}
	for _, r := range []Role{"", "owner", "Admin"} {
		assert.False(t, r.Valid(), r)
	}
}

func TestRefreshToken(t *testing.T) {
	t.Parallel()
	token, hash := NewRefreshToken()
	other, _ := NewRefreshToken()

	assert.Len(t, token, 43, "32 bytes em base64url sem padding")
	assert.NotEqual(t, token, other)
	assert.Equal(t, hash, HashRefreshToken(token))
	assert.Equal(t, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", HashRefreshToken("abc"))
}

func TestPassword(t *testing.T) {
	t.Parallel()
	hash, err := HashPassword("senha-forte-123")
	require.NoError(t, err)

	assert.True(t, CheckPassword(hash, "senha-forte-123"))
	assert.False(t, CheckPassword(hash, "senha-errada"))
	assert.False(t, CheckPassword("", "qualquer"), "usuário inexistente")
	assert.False(t, CheckPassword("hash-invalido", "senha-forte-123"))

	_, err = HashPassword(strings.Repeat("a", 73))
	assert.Error(t, err, "bcrypt limita a 72 bytes")
}

func TestContextGetters(t *testing.T) {
	t.Parallel()
	ctx := WithClaims(context.Background(), claims)

	assert.Equal(t, claims.ClinicID, ClinicID(ctx))
	assert.Equal(t, claims.UserID, UserID(ctx))
	assert.Equal(t, claims.Role, UserRole(ctx))
}

func TestContextGettersPanicWithoutClaims(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	assert.Panics(t, func() { ClinicID(ctx) })
	assert.Panics(t, func() { UserID(ctx) })
	assert.Panics(t, func() { UserRole(ctx) })
}

func serve(h http.Handler, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestAuthenticate(t *testing.T) {
	t.Parallel()
	j := NewJWT(secret)
	fresh, err := j.Issue(claims, time.Now())
	require.NoError(t, err)
	expired, err := j.Issue(claims, time.Now().Add(-AccessTTL-time.Second))
	require.NoError(t, err)

	var got Claims
	h := Authenticate(j)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = Claims{UserID: UserID(r.Context()), ClinicID: ClinicID(r.Context()), Role: UserRole(r.Context())}
		w.WriteHeader(http.StatusNoContent)
	}))

	w := serve(h, "Bearer "+fresh)
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Equal(t, claims, got)

	unauthorized := `{"error":{"code":"unauthorized","message":"Não autenticado"}}`
	for name, header := range map[string]string{
		"sem header":        "",
		"sem Bearer":        fresh,
		"outro esquema":     "Basic " + fresh,
		"Bearer sem token":  "Bearer ",
		"token expirado":    "Bearer " + expired,
		"token inválido":    "Bearer abc",
		"bearer minúsculo":  "bearer " + fresh,
		"espaço a mais":     "Bearer  " + fresh,
		"token com sufixo":  "Bearer " + fresh + "x",
		"prefixo duplicado": "Bearer Bearer " + fresh,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := serve(h, header)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.JSONEq(t, unauthorized, w.Body.String())
		})
	}
}

func TestRequireRole(t *testing.T) {
	t.Parallel()
	tests := []struct {
		role Role
		want int
	}{
		{Admin, http.StatusNoContent},
		{Dentist, http.StatusNoContent},
		{Reception, http.StatusForbidden},
	}
	h := RequireRole(Admin, Dentist)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest("GET", "/", nil)
			req = req.WithContext(WithClaims(req.Context(), Claims{UserID: uuid.New(), ClinicID: uuid.New(), Role: tt.role}))
			w := httptest.NewRecorder()

			h.ServeHTTP(w, req)

			assert.Equal(t, tt.want, w.Code)
			if tt.want == http.StatusForbidden {
				assert.JSONEq(t, `{"error":{"code":"forbidden","message":"Sem permissão para esta ação"}}`, w.Body.String())
			}
		})
	}
}
