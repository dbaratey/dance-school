package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"takt/internal/domain/model/hook"
	"takt/internal/domain/ports"
	"time"
)

type Publisher struct {
	trusted         string
	private, public *http.Client
}

func New(trusted string) *Publisher {
	makeClient := func(dial func(context.Context, string, string) (net.Conn, error)) *http.Client {
		return &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DialContext: dial, Proxy: nil, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 32768},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	return &Publisher{trusted, makeClient(nil), makeClient(publicDial)}
}

// Resolve once and connect to the validated IP. Do not follow redirects or use a proxy.
func publicDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil {
		return nil, e
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil {
		return nil, e
	}
	var dial net.Dialer
	for _, ip := range ips {
		if !hook.Public(ip) {
			continue
		}
		conn, err := dial.DialContext(ctx, network, net.JoinHostPort(netip.Addr(ip).String(), port))
		if err == nil {
			return conn, nil
		}
		e = err
	}
	if e != nil {
		return nil, e
	}
	return nil, errors.New("no public address")
}
func (p *Publisher) Publish(ctx context.Context, d ports.Delivery) ports.Attempt {
	a := ports.Attempt{URL: d.Target.URL}
	id := d.Business + "-" + strconv.FormatInt(d.ID, 10)
	data, e := json.Marshal(map[string]any{"eventId": id, "type": d.Kind, "data": json.RawMessage(d.Data)})
	if e != nil {
		a.Error = "Некорректный JSON"
		return a
	}
	req, e := http.NewRequestWithContext(ctx, "POST", a.URL, bytes.NewReader(data))
	if e != nil {
		a.Error = "Некорректный URL"
		return a
	}
	client := p.public
	if a.URL == p.trusted {
		client = p.private
	} else if req.URL.Scheme != "https" {
		a.Error = "Требуется HTTPS"
		return a
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", id)
	for k, v := range d.Target.Headers {
		req.Header.Set(k, v)
	}
	res, e := client.Do(req)
	if e != nil {
		a.Error = "Нет соединения с получателем. Проверьте адрес и TLS"
		if errors.Is(e, context.DeadlineExceeded) {
			a.Error = "Тайм-аут ответа (4 с)"
		}
		return a
	}
	defer res.Body.Close()
	a.Code = res.StatusCode
	if res.StatusCode/100 != 2 {
		a.Error = fmt.Sprintf("HTTP %d", res.StatusCode)
	}
	const limit = 8192
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	body := strings.ToValidUTF8(string(raw), "�")
	for _, v := range d.Target.Headers {
		body = strings.ReplaceAll(body, v, "[скрыто]")
		if _, token, ok := strings.Cut(v, " "); ok && len(token) > 0 {
			body = strings.ReplaceAll(body, token, "[скрыто]")
		}
	}
	if len(body) > limit {
		body = strings.ToValidUTF8(body[:limit], "") + "…"
	}
	if err != nil {
		body += " [неполный ответ]"
	}
	a.Response = strings.ReplaceAll(body, "\x00", "�")
	return a
}
