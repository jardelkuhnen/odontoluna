package httpx

import (
	"context"
	"fmt"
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

// ClientMiddleware coloca a origem da requisição no contexto. trusted são os
// proxies reversos confiáveis (TRUSTED_PROXIES); veja ClientAddr.
func ClientMiddleware(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := ClientAddr(r.RemoteAddr, r.Header, trusted)
			c.UserAgent = r.UserAgent()
			next.ServeHTTP(w, r.WithContext(WithClient(r.Context(), c)))
		})
	}
}

// ClientAddr descobre o IP e a porta de origem. O IP vai para a trilha de
// auditoria das assinaturas, então cabeçalho enviado pelo cliente nunca é
// aceito por si só: os cabeçalhos de proxy só são lidos quando a conexão
// (remoteAddr) vem de um proxy confiável. Fora disso, ou com trusted vazio,
// vale o socket com a porta.
//
// Vindo de proxy confiável, vale o primeiro IP válido, nesta ordem:
// CF-Connecting-IP (a borda do Cloudflare sempre o sobrescreve),
// True-Client-IP (só sobrescrito no plano Enterprise, por isso depois) e o
// último salto de X-Forwarded-For que não é proxy confiável (os saltos à
// esquerda dele o cliente pode forjar). Os cabeçalhos não trazem a porta de
// origem; ela fica 0 (desconhecida). Sem cabeçalho válido, vale o socket.
func ClientAddr(remoteAddr string, h http.Header, trusted []netip.Prefix) ClientInfo {
	peer := parseHostPort(remoteAddr)
	if !isTrusted(peer.IP, trusted) {
		return peer
	}
	for _, name := range []string{"CF-Connecting-IP", "True-Client-IP"} {
		if ip, ok := parseIP(h.Get(name)); ok {
			return ClientInfo{IP: ip}
		}
	}
	if ip, ok := forwardedFor(h.Values("X-Forwarded-For"), trusted); ok {
		return ClientInfo{IP: ip}
	}
	return peer
}

// forwardedFor anda X-Forwarded-For da direita para a esquerda, pulando os
// proxies confiáveis, e devolve o primeiro salto que não é um deles. Um salto
// que não é IP encerra a busca: o que vem antes dele não é confiável.
func forwardedFor(values []string, trusted []netip.Prefix) (netip.Addr, bool) {
	hops := strings.Split(strings.Join(values, ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		ip, ok := parseIP(hops[i])
		if !ok {
			return netip.Addr{}, false
		}
		if !isTrusted(ip, trusted) {
			return ip, true
		}
	}
	return netip.Addr{}, false
}

func isTrusted(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// parseIP lê um IP de cabeçalho, sem zona IPv6 (o tipo inet não aceita) e com
// IPv4 mapeado em IPv6 convertido para IPv4.
func parseIP(s string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.WithZone("").Unmap(), true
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

// ParseTrustedProxies lê a lista de TRUSTED_PROXIES: CIDRs ou IPs soltos (um
// IP vale como /32 ou /128). Itens vazios são ignorados; um item inválido é
// erro, para a API não subir confiando no proxy errado.
func ParseTrustedProxies(items []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range items {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			p, err := netip.ParsePrefix(s)
			if err != nil {
				return nil, fmt.Errorf("TRUSTED_PROXIES: %q não é um CIDR válido (ex.: 10.0.0.0/8)", s)
			}
			out = append(out, p.Masked())
			continue
		}
		ip, ok := parseIP(s)
		if !ok {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q não é um IP nem CIDR válido (ex.: 10.0.0.0/8)", s)
		}
		out = append(out, netip.PrefixFrom(ip, ip.BitLen()))
	}
	return out, nil
}
