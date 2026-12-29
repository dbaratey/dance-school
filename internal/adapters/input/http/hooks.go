package httpapi

import (
	"net/http"
	"strconv"
	"takt/internal/domain/model/hook"
	"takt/internal/domain/model/shared"
)

func (s Server) saveHook(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v struct {
		Name, URL               string
		Headers                 map[string]string
		Events                  []string
		Enabled                 *bool
		Retries, Delay, Version int
	}
	if e := decode(r, &v); e != nil || v.Enabled == nil || v.Headers == nil {
		return nil, shared.Invalid
	}
	id, e := s.commands.SaveHook(r.Context(), p, hook.Config{ID: r.PathValue("hook"), Business: r.PathValue("biz"), Name: v.Name, URL: v.URL, Headers: v.Headers, Events: v.Events, Enabled: *v.Enabled, Retries: v.Retries, Delay: v.Delay, Version: v.Version})
	return reply{"id": id}, e
}
func (s Server) testHook(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v struct{ Version int }
	if e := decode(r, &v); e != nil {
		return nil, e
	}
	id, e := s.commands.TestHook(r.Context(), p, r.PathValue("biz"), r.PathValue("hook"), v.Version)
	return reply{"id": id}, e
}
func (s Server) retry(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v struct{ Attempts int }
	id, e := strconv.ParseInt(r.PathValue("delivery"), 10, 64)
	if e != nil || id < 1 || decode(r, &v) != nil {
		return nil, shared.Invalid
	}
	return reply{"ok": true}, s.commands.Retry(r.Context(), p, r.PathValue("biz"), id, v.Attempts)
}
func (s Server) attempts(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	id, e := strconv.ParseInt(r.PathValue("delivery"), 10, 64)
	if e != nil || id < 1 {
		return nil, shared.Invalid
	}
	return s.queries.Attempts(r.Context(), p, r.PathValue("biz"), id)
}
