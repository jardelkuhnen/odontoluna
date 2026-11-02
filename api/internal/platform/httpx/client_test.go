package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClientAddr(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		remote string
		xff    []string
		hops   int
		ip     string
		port   int
	}{
		{"sem proxy usa RemoteAddr", "203.0.113.7:51234", nil, 0, "203.0.113.7", 51234},
		{"sem proxy ignora X-Forwarded-For forjado", "203.0.113.7:51234", []string{"1.1.1.1"}, 0, "203.0.113.7", 51234},
		{"um proxy usa o último da cadeia", "10.0.0.1:80", []string{"198.51.100.9"}, 1, "198.51.100.9", 0},
		{"um proxy ignora o que o cliente forjou antes", "10.0.0.1:80", []string{"6.6.6.6, 198.51.100.9"}, 1, "198.51.100.9", 0},
		{"vários cabeçalhos viram uma cadeia", "10.0.0.1:80", []string{"6.6.6.6", "198.51.100.9"}, 1, "198.51.100.9", 0},
		{"dois proxies pegam o penúltimo", "10.0.0.1:80", []string{"198.51.100.9, 172.16.0.5"}, 2, "198.51.100.9", 0},
		{"porta escrita pelo proxy", "10.0.0.1:80", []string{"198.51.100.9:40000"}, 1, "198.51.100.9", 40000},
		{"IPv6 com porta", "10.0.0.1:80", []string{"[2001:db8::1]:40000"}, 1, "2001:db8::1", 40000},
		{"IPv6 com zona perde a zona", "10.0.0.1:80", []string{"fe80::1%eth0"}, 1, "fe80::1", 0},
		{"IPv6 com zona e porta", "10.0.0.1:80", []string{"[fe80::1%eth0]:99"}, 1, "fe80::1", 99},
		{"IPv6 sem porta", "10.0.0.1:80", []string{"2001:db8::1"}, 1, "2001:db8::1", 0},
		{"IPv4 mapeado em IPv6 vira IPv4", "[::ffff:203.0.113.7]:9", nil, 0, "203.0.113.7", 9},
		{"cadeia mais curta que os proxies", "10.0.0.1:80", []string{"198.51.100.9"}, 2, "", 0},
		{"sem cabeçalho com proxy", "10.0.0.1:80", nil, 1, "", 0},
		{"entrada inválida", "10.0.0.1:80", []string{"lixo"}, 1, "", 0},
		{"RemoteAddr inválido", "unix", nil, 0, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ClientAddr(tt.remote, tt.xff, tt.hops)
			if tt.ip == "" {
				assert.False(t, got.IP.IsValid())
				return
			}
			assert.Equal(t, netip.MustParseAddr(tt.ip), got.IP)
			assert.Equal(t, tt.port, got.Port)
		})
	}
}

func TestClientMiddleware(t *testing.T) {
	t.Parallel()
	var got ClientInfo
	h := ClientMiddleware(1)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = ClientFrom(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "198.51.100.9")
	req.Header.Set("User-Agent", "Mozilla/5.0 teste")

	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.Equal(t, netip.MustParseAddr("198.51.100.9"), got.IP)
	assert.Equal(t, "Mozilla/5.0 teste", got.UserAgent)
}

func TestClientFromWithoutMiddleware(t *testing.T) {
	t.Parallel()
	assert.False(t, ClientFrom(httptest.NewRequest(http.MethodGet, "/", nil).Context()).IP.IsValid())
}
