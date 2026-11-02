package httpx

import (
	"context"
	"net/http"
	"net/netip"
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

// ClientMiddleware coloca a origem da requisição no contexto.
func ClientMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := ClientAddr(r.RemoteAddr, r.Header.Get("True-Client-IP"), r.Header.Get("CF-Connecting-IP"))
			c.UserAgent = r.UserAgent()
			next.ServeHTTP(w, r.WithContext(WithClient(r.Context(), c)))
		})
	}
}

// ClientAddr descobre o IP e a porta de origem. Em produção a API fica atrás
// do Cloudflare, que preenche True-Client-IP e CF-Connecting-IP com o IP real
// e sobrescreve o que o cliente enviar; vale o primeiro que for um IP válido
// (net/netip), nesta ordem: True-Client-IP, CF-Connecting-IP, socket (dev e
// local, sem proxy). X-Forwarded-For nunca é lido: o cliente o forja. Os
// cabeçalhos não trazem a porta de origem; ela só existe quando o IP vem do
// socket, senão fica 0 (desconhecida).
func ClientAddr(remoteAddr, trueClientIP, cfConnectingIP string) ClientInfo {
	for _, h := range []string{trueClientIP, cfConnectingIP} {
		if ip, err := netip.ParseAddr(strings.TrimSpace(h)); err == nil {
			return ClientInfo{IP: ip.WithZone("").Unmap()}
		}
	}
	return parseHostPort(remoteAddr)
}

// parseHostPort lê o RemoteAddr ("ip:porta" ou "[v6]:porta"), sem zona IPv6,
// que o tipo inet não aceita.
func parseHostPort(s string) ClientInfo {
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		return ClientInfo{}
	}
	return ClientInfo{IP: ap.Addr().WithZone("").Unmap(), Port: int(ap.Port())}
}
