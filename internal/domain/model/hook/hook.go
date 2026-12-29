// Package hook defines a tenant-owned subscription to booking changes.
package hook

import (
	"maps"
	"net/netip"
	"net/textproto"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"takt/internal/domain/model/booking"
	"takt/internal/domain/model/shared"
)

const TestEvent = "webhook.test"

type Config struct {
	ID, Business, Name, URL string
	Headers                 map[string]string
	Events                  []string
	Enabled                 bool
	Retries, Delay, Version int
}
type Subscription struct{ cfg Config }

func (c Config) copy() Config {
	c.Headers = maps.Clone(c.Headers)
	c.Events = slices.Clone(c.Events)
	return c
}
func (s Subscription) Config() Config { return s.cfg.copy() }

// Empty values preserve existing secrets only at the identical destination.
func New(c Config, old *Config, trusted string) (Subscription, error) {
	var zero Subscription
	if c.ID == "" || c.Business == "" || c.Version < 1 {
		return zero, shared.Invalid
	}
	name, e := shared.Name(c.Name)
	if e != nil {
		return zero, e
	}
	c.Name = name
	c.URL = strings.TrimSpace(c.URL)
	u, err := url.Parse(c.URL)
	if err != nil || len(c.URL) > 2048 || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(c.URL, " \r\n\t#") || (u.Scheme != "https" && !(u.Scheme == "http" && c.URL == trusted)) {
		return zero, shared.Fault("Укажите полный HTTPS-адрес или адрес локального имитатора без логина и пароля")
	}
	if u.Port() != "" {
		p, err := strconv.Atoi(u.Port())
		if err != nil || p < 1 || p > 65535 {
			return zero, shared.Invalid
		}
	}
	if c.URL != trusted {
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		ip, err := netip.ParseAddr(host)
		if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.Contains(host, "%") || (err == nil && !Public(ip)) {
			return zero, shared.Fault("Адрес локальной сети недоступен")
		}
	}
	if c.Delay < 1 || c.Delay > 3600 || c.Retries < 0 || c.Retries > 10 {
		return zero, shared.Fault("Допустимо от 0 до 10 повторов с задержкой от 1 до 3600 секунд")
	}
	if len(c.Events) == 0 {
		return zero, shared.Fault("Выберите хотя бы одно событие")
	}
	for i, v := range c.Events {
		if (v != booking.CreatedEvent && v != booking.UpdatedEvent && v != booking.CancelledEvent) || slices.Contains(c.Events[:i], v) {
			return zero, shared.Invalid
		}
	}
	if len(c.Headers) > 10 {
		return zero, shared.Fault("Можно добавить до 10 заголовков")
	}
	headers := make(map[string]string)
	for raw, value := range c.Headers {
		k := textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(raw))
		if ok, _ := regexp.MatchString("^[A-Za-z][A-Za-z0-9_-]{0,63}$", k); !ok || headers[k] != "" ||
			slices.Contains([]string{"Host", "Connection", "Content-Type", "Content-Length", "Transfer-Encoding", "Idempotency-Key", "Upgrade", "Trailer", "Te", "Expect", "Cookie", "Set-Cookie", "Forwarded", "Accept-Encoding"}, k) ||
			strings.HasPrefix(k, "Proxy-") || strings.HasPrefix(k, "X-Forwarded-") {
			return zero, shared.Fault("Недопустимый или повторяющийся заголовок")
		}
		if value == "" && old != nil && old.URL == c.URL {
			value = old.Headers[k]
		}
		if strings.TrimSpace(value) == "" || len(value) > 4096 || strings.IndexFunc(value, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
			return zero, shared.Fault("Укажите значение заголовка. При смене URL введите секрет заново")
		}
		headers[k] = value
	}
	c.Headers = headers
	return Subscription{c.copy()}, nil
}

// Public is also applied to the IP used by the TCP dialer after DNS resolution.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16"} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	return ip.Is4() || netip.MustParsePrefix("2000::/3").Contains(ip)
}
func RetryDelay(base, attempt int) int { return min(base<<min(10, max(0, attempt-1)), max(512, base)) }
