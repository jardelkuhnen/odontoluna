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
		tci    string
		cf     string
		ip     string
		port   int
	}{
		{"True-Client-IP vence", "10.0.0.1:80", "198.51.100.9", "198.51.100.10", "198.51.100.9", 0},
		{"CF-Connecting-IP quando falta True-Client-IP", "10.0.0.1:80", "", "198.51.100.10", "198.51.100.10", 0},
		{"True-Client-IP inválido cai para CF-Connecting-IP", "10.0.0.1:80", "lixo", "198.51.100.10", "198.51.100.10", 0},
		{"ambos inválidos caem para o socket", "203.0.113.7:51234", "lixo", "x", "203.0.113.7", 51234},
		{"sem cabeçalhos usa o socket com porta", "203.0.113.7:51234", "", "", "203.0.113.7", 51234},
		{"espaços ao redor são aceitos", "10.0.0.1:80", " 198.51.100.9 ", "", "198.51.100.9", 0},
		{"IPv6 do cabeçalho", "10.0.0.1:80", "2001:db8::1", "", "2001:db8::1", 0},
		{"IPv6 com zona perde a zona", "10.0.0.1:80", "fe80::1%eth0", "", "fe80::1", 0},
		{"IPv4 mapeado em IPv6 vira IPv4", "10.0.0.1:80", "::ffff:203.0.113.7", "", "203.0.113.7", 0},
		{"IPv4 mapeado no socket vira IPv4", "[::ffff:203.0.113.7]:9", "", "", "203.0.113.7", 9},
		{"lista no cabeçalho não é IP", "10.0.0.1:80", "6.6.6.6, 198.51.100.9", "", "10.0.0.1", 80},
		{"IP com porta no cabeçalho não é IP", "10.0.0.1:80", "198.51.100.9:4000", "", "10.0.0.1", 80},
		{"RemoteAddr inválido sem cabeçalhos", "unix", "", "", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ClientAddr(tt.remote, tt.tci, tt.cf)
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
	tests := []struct {
		name    string
		headers map[string]string
		ip      string
	}{
		{"True-Client-IP", map[string]string{"True-Client-IP": "198.51.100.9"}, "198.51.100.9"},
		{"CF-Connecting-IP", map[string]string{"CF-Connecting-IP": "198.51.100.10"}, "198.51.100.10"},
		{"X-Forwarded-For forjado é ignorado", map[string]string{"X-Forwarded-For": "6.6.6.6"}, "192.0.2.1"},
		{"X-Forwarded-For não vence o Cloudflare", map[string]string{"X-Forwarded-For": "6.6.6.6, 7.7.7.7", "True-Client-IP": "198.51.100.9"}, "198.51.100.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got ClientInfo
			h := ClientMiddleware()(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = ClientFrom(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil) // RemoteAddr 192.0.2.1:1234
			req.Header.Set("User-Agent", "Mozilla/5.0 teste")
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}

			h.ServeHTTP(httptest.NewRecorder(), req)

			assert.Equal(t, netip.MustParseAddr(tt.ip), got.IP)
			assert.Equal(t, "Mozilla/5.0 teste", got.UserAgent)
		})
	}
}

func TestClientFromWithoutMiddleware(t *testing.T) {
	t.Parallel()
	assert.False(t, ClientFrom(httptest.NewRequest(http.MethodGet, "/", nil).Context()).IP.IsValid())
}
