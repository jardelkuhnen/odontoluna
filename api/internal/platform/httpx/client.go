package httpx

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
)

// ClientInfo é de onde veio a requisição: IP e porta de origem (o Marco Civil
// trata IP sem porta como insuficiente em IPv4 compartilhado/CGNAT) e o user
// agent. Port 0 quer dizer porta desconhecida.
type ClientInfo struct {
	IP        netip.Addr
	Port      int
	UserAgent string
}

type clientKey struct{}

// WithClient guarda a origem da requisição no contexto.
func WithClient(ctx context.Context, c ClientInfo) context.Context {
	return context.WithValue(ctx, clientKey{}, c)
}

// ClientFrom devolve a origem guardada pelo ClientMiddleware; sem ela,
// ClientInfo zerado (IP inválido).
func ClientFrom(ctx context.Context) ClientInfo {
	c, _ := ctx.Value(clientKey{}).(ClientInfo)
	return c
}

// ClientMiddleware coloca a origem da requisição no contexto. proxyHops é o
// número de proxies confiáveis na frente da API (0: ninguém; 1: o Render).
func ClientMiddleware(proxyHops int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := ClientAddr(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), proxyHops)
			c.UserAgent = r.UserAgent()
			next.ServeHTTP(w, r.WithContext(WithClient(r.Context(), c)))
		})
	}
}

// ClientAddr descobre o IP e a porta de origem. Sem proxy confiável
// (proxyHops <= 0), vale o RemoteAddr e X-Forwarded-For é ignorado: o
// cliente o forja à vontade. Com proxyHops = n, cada proxy confiável
// acrescenta ao fim de X-Forwarded-For o endereço de quem falou com ele; o
// cliente real é o n-ésimo da direita para a esquerda, e o que vem antes é
// forjável. Cadeia mais curta que n, ou entrada inválida: sem IP (inválido).
// A porta só existe quando o proxy a escreve na entrada ("ip:porta"); senão 0.
func ClientAddr(remoteAddr string, xff []string, proxyHops int) ClientInfo {
	if proxyHops <= 0 {
		return parseHostPort(remoteAddr)
	}
	var chain []string
	for _, h := range xff {
		for _, e := range strings.Split(h, ",") {
			if e = strings.TrimSpace(e); e != "" {
				chain = append(chain, e)
			}
		}
	}
	if len(chain) < proxyHops {
		return ClientInfo{}
	}
	return parseHostPort(chain[len(chain)-proxyHops])
}

// parseHostPort lê (sem zona IPv6, que o tipo inet não aceita) "ip", "ip:porta", "[v6]:porta" ou "v6".
func parseHostPort(s string) ClientInfo {
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ClientInfo{IP: ap.Addr().WithZone("").Unmap(), Port: int(ap.Port())}
	}
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host, port = s, ""
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return ClientInfo{}
	}
	p, _ := strconv.Atoi(port)
	return ClientInfo{IP: ip.WithZone("").Unmap(), Port: p}
}
