package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func prefixes(t *testing.T, s ...string) []netip.Prefix {
	t.Helper()
	p, err := ParseTrustedProxies(s)
	require.NoError(t, err)
	return p
}

func TestClientAddr(t *testing.T) {
	t.Parallel()
	proxy := []string{"10.0.0.0/8", "2001:db8:f::/48", "192.0.2.50"}
	tests := []struct {
		name    string
		remote  string
		trusted []string
		headers map[string][]string
		ip      string
		port    int
	}{
		// Sem TRUSTED_PROXIES (padrão): cabeçalho nenhum é lido.
		{"sem proxies, socket direto", "203.0.113.7:51234", nil, nil, "203.0.113.7", 51234},
		{"sem proxies, True-Client-IP forjado é ignorado", "203.0.113.7:51234", nil,
			map[string][]string{"True-Client-IP": {"203.0.113.9"}}, "203.0.113.7", 51234},
		{"sem proxies, CF-Connecting-IP forjado é ignorado", "203.0.113.7:51234", nil,
			map[string][]string{"CF-Connecting-IP": {"203.0.113.9"}}, "203.0.113.7", 51234},
		{"sem proxies, X-Forwarded-For forjado é ignorado", "10.0.0.1:443", nil,
			map[string][]string{"X-Forwarded-For": {"203.0.113.9"}}, "10.0.0.1", 443},

		// Conexão de fora dos proxies confiáveis.
		{"fora do CIDR ignora CF-Connecting-IP", "198.51.100.7:54321", proxy,
			map[string][]string{"CF-Connecting-IP": {"203.0.113.9"}}, "198.51.100.7", 54321},
		{"fora do CIDR ignora True-Client-IP e X-Forwarded-For", "198.51.100.7:54321", proxy,
			map[string][]string{"True-Client-IP": {"203.0.113.9"}, "X-Forwarded-For": {"203.0.113.9"}}, "198.51.100.7", 54321},
		{"IPv6 fora do CIDR", "[2001:db8:e::1]:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"203.0.113.9"}}, "2001:db8:e::1", 443},

		// Conexão de proxy confiável.
		{"proxy confiável aceita CF-Connecting-IP", "10.0.0.1:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"198.51.100.10"}}, "198.51.100.10", 0},
		{"True-Client-IP não sobrescreve CF-Connecting-IP", "10.0.0.1:443", proxy,
			map[string][]string{"True-Client-IP": {"203.0.113.9"}, "CF-Connecting-IP": {"198.51.100.10"}}, "198.51.100.10", 0},
		{"True-Client-IP sem CF-Connecting-IP", "10.0.0.1:443", proxy,
			map[string][]string{"True-Client-IP": {"198.51.100.9"}}, "198.51.100.9", 0},
		{"CF-Connecting-IP inválido cai para True-Client-IP", "10.0.0.1:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"lixo"}, "True-Client-IP": {"198.51.100.9"}}, "198.51.100.9", 0},
		{"proxy IP solto (/32) é confiável", "192.0.2.50:80", proxy,
			map[string][]string{"CF-Connecting-IP": {"198.51.100.10"}}, "198.51.100.10", 0},
		{"vizinho do IP solto não é confiável", "192.0.2.51:80", proxy,
			map[string][]string{"CF-Connecting-IP": {"198.51.100.10"}}, "192.0.2.51", 80},
		{"proxy IPv6 confiável", "[2001:db8:f::2]:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"2001:db8::1"}}, "2001:db8::1", 0},
		{"proxy IPv4 mapeado em IPv6 é confiável", "[::ffff:10.1.2.3]:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"198.51.100.10"}}, "198.51.100.10", 0},
		{"espaços ao redor são aceitos", "10.0.0.1:443", proxy,
			map[string][]string{"CF-Connecting-IP": {" 198.51.100.10 "}}, "198.51.100.10", 0},
		{"IPv6 com zona perde a zona", "10.0.0.1:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"fe80::1%eth0"}}, "fe80::1", 0},
		{"IPv4 mapeado no cabeçalho vira IPv4", "10.0.0.1:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"::ffff:203.0.113.7"}}, "203.0.113.7", 0},
		{"lista no cabeçalho não é IP", "10.0.0.1:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"6.6.6.6, 198.51.100.9"}}, "10.0.0.1", 443},
		{"IP com porta no cabeçalho não é IP", "10.0.0.1:443", proxy,
			map[string][]string{"CF-Connecting-IP": {"198.51.100.9:4000"}}, "10.0.0.1", 443},
		{"sem cabeçalhos usa o socket do proxy", "10.0.0.1:443", proxy, nil, "10.0.0.1", 443},

		// X-Forwarded-For atrás de proxy confiável: último salto não confiável.
		{"X-Forwarded-For com um salto só", "10.0.0.1:443", proxy,
			map[string][]string{"X-Forwarded-For": {"198.51.100.9"}}, "198.51.100.9", 0},
		{"X-Forwarded-For pega o salto mais à direita", "10.0.0.1:443", proxy,
			map[string][]string{"X-Forwarded-For": {"6.6.6.6, 198.51.100.9"}}, "198.51.100.9", 0},
		{"X-Forwarded-For pula proxies confiáveis", "10.0.0.1:443", proxy,
			map[string][]string{"X-Forwarded-For": {"6.6.6.6, 198.51.100.9, 10.0.0.5"}}, "198.51.100.9", 0},
		{"X-Forwarded-For em vários cabeçalhos", "10.0.0.1:443", proxy,
			map[string][]string{"X-Forwarded-For": {"6.6.6.6", "198.51.100.9"}}, "198.51.100.9", 0},
		{"X-Forwarded-For com salto inválido para", "10.0.0.1:443", proxy,
			map[string][]string{"X-Forwarded-For": {"198.51.100.9, lixo, 10.0.0.5"}}, "10.0.0.1", 443},
		{"X-Forwarded-For só com proxies cai para o socket", "10.0.0.1:443", proxy,
			map[string][]string{"X-Forwarded-For": {"10.0.0.9, 10.0.0.5"}}, "10.0.0.1", 443},
		{"CF-Connecting-IP vence X-Forwarded-For", "10.0.0.1:443", proxy,
			map[string][]string{"X-Forwarded-For": {"6.6.6.6"}, "CF-Connecting-IP": {"198.51.100.10"}}, "198.51.100.10", 0},

		{"IPv4 mapeado no socket vira IPv4", "[::ffff:203.0.113.7]:9", nil, nil, "203.0.113.7", 9},
		{"RemoteAddr inválido nunca é proxy", "unix", []string{"0.0.0.0/0", "::/0"},
			map[string][]string{"CF-Connecting-IP": {"198.51.100.10"}}, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := http.Header{}
			for k, vs := range tt.headers {
				for _, v := range vs {
					h.Add(k, v)
				}
			}
			got := ClientAddr(tt.remote, h, prefixes(t, tt.trusted...))
			if tt.ip == "" {
				assert.False(t, got.IP.IsValid())
				return
			}
			assert.Equal(t, netip.MustParseAddr(tt.ip), got.IP)
			assert.Equal(t, tt.port, got.Port)
		})
	}
}

func TestParseTrustedProxies(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		items []string
		want  []string
		err   string
	}{
		{"vazio", nil, nil, ""},
		{"itens em branco são ignorados", []string{"", "  "}, nil, ""},
		{"CIDR IPv4 e IPv6", []string{"10.0.0.0/8", "fc00::/7"}, []string{"10.0.0.0/8", "fc00::/7"}, ""},
		{"CIDR com bits de host é normalizado", []string{"10.1.2.3/8"}, []string{"10.0.0.0/8"}, ""},
		{"IP solto vira /32 e /128", []string{" 127.0.0.1 ", "::1"}, []string{"127.0.0.1/32", "::1/128"}, ""},
		{"IP mapeado vira IPv4", []string{"::ffff:10.0.0.1"}, []string{"10.0.0.1/32"}, ""},
		{"CIDR malformado", []string{"10.0.0.0/8", "10.0.0.0/33"}, nil, `"10.0.0.0/33" não é um CIDR válido`},
		{"lixo", []string{"proxy.render.com"}, nil, `"proxy.render.com" não é um IP nem CIDR válido`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseTrustedProxies(tt.items)
			if tt.err != "" {
				require.ErrorContains(t, err, tt.err)
				require.ErrorContains(t, err, "TRUSTED_PROXIES")
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			var s []string
			for _, p := range got {
				s = append(s, p.String())
			}
			assert.Equal(t, tt.want, s)
		})
	}
}

func TestClientMiddleware(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		trusted []string
		ip      string
	}{
		{"sem proxies confiáveis ignora os cabeçalhos", nil, "192.0.2.1"},
		{"socket fora dos proxies confiáveis", []string{"10.0.0.0/8"}, "192.0.2.1"},
		{"socket é proxy confiável", []string{"192.0.2.0/24"}, "198.51.100.10"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got ClientInfo
			h := ClientMiddleware(prefixes(t, tt.trusted...))(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = ClientFrom(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil) // RemoteAddr 192.0.2.1:1234
			req.Header.Set("User-Agent", "Mozilla/5.0 teste")
			req.Header.Set("True-Client-IP", "203.0.113.9")
			req.Header.Set("CF-Connecting-IP", "198.51.100.10")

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
