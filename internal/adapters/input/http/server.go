package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"takt/internal/application/commands"
	"takt/internal/application/platform"
	"takt/internal/application/queries"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/ports"
	"time"
)

type Server struct {
	platform *platform.Service
	commands *commands.Handler
	queries  *queries.Handler
	demo     bool
}
type reply = map[string]any
type endpoint func(http.ResponseWriter, *http.Request, shared.Phone) (any, error)

func New(c *commands.Handler, q *queries.Handler, control *platform.Service, web string, demo bool) http.Handler {
	s := Server{control, c, q, demo}
	m := http.NewServeMux()
	for route, h := range map[string]endpoint{
		"GET /api/me": s.me, "POST /api/login": s.login, "POST /api/logout": s.logout,
		"POST /api/businesses": s.create, "GET /api/mine": s.mine,
		"PUT /api/businesses/{biz}": s.updateProfile,
		"GET /api/businesses/{biz}": s.calendar, "POST /api/businesses/{biz}/rooms": s.room,
		"PUT /api/businesses/{biz}/rooms/{room}":    s.room,
		"POST /api/businesses/{biz}/bookings":       s.reserve,
		"POST /api/businesses/{biz}/guest-bookings": s.reserveGuest,
		"PATCH /api/businesses/{biz}/bookings/{id}": s.change,
		"POST /api/businesses/{biz}/quote":          s.quote, "GET /api/businesses/{biz}/integration": s.integration,
		"POST /api/webhooks/{biz}":                                 s.external,
		"POST /api/businesses/{biz}/hooks":                         s.saveHook,
		"PUT /api/businesses/{biz}/hooks/{hook}":                   s.saveHook,
		"POST /api/businesses/{biz}/hooks/{hook}/test":             s.testHook,
		"GET /api/businesses/{biz}/deliveries/{delivery}/attempts": s.attempts,
		"POST /api/businesses/{biz}/deliveries/{delivery}/retry":   s.retry,
	} {
		m.Handle(route, s.wrap(h))
	}
	if control != nil {
		m.Handle("PUT /api/platform/businesses/{biz}/bank-account", jsonHandler(s.bankAccount))
		m.Handle("GET /api/businesses/{biz}/subscription", s.wrap(s.statement))
		m.Handle("GET /api/platform/me", jsonHandler(s.platformMe))
		m.Handle("GET /api/platform/defaults", jsonHandler(s.defaults))
		m.Handle("PUT /api/platform/defaults", jsonHandler(s.defaults))
		m.Handle("POST /api/platform/login", jsonHandler(s.platformLogin))
		m.Handle("POST /api/platform/logout", jsonHandler(s.platformLogout))
		m.Handle("GET /api/platform/businesses", jsonHandler(s.directory))
		m.Handle("POST /api/platform/businesses", jsonHandler(s.onboard))
		m.Handle("PUT /api/platform/businesses/{biz}/connection", jsonHandler(s.connection))
		m.Handle("PUT /api/platform/businesses/{biz}/rates", jsonHandler(s.subscriptionRates))
		m.Handle("GET /api/platform/businesses/{biz}/payments", jsonHandler(s.payments))
		m.Handle("POST /api/platform/businesses/{biz}/payments", jsonHandler(s.recordPayment))
		m.Handle("POST /api/platform/businesses/{biz}/payments/{payment}/void", jsonHandler(s.voidPayment))
	}
	m.HandleFunc("GET /api/businesses/{biz}/changes", s.changes)
	m.HandleFunc("GET /api/", http.NotFound)
	m.Handle("GET /assets/", http.FileServer(http.Dir(web)))
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, filepath.Join(web, "index.html")) })
	return m
}
func token(r *http.Request) string {
	c, e := r.Cookie("takt_session")
	if e != nil {
		return ""
	}
	return c.Value
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		return shared.Invalid
	}
	return nil
}
func (s Server) wrap(h endpoint) http.HandlerFunc {
	return jsonHandler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		p, err := s.queries.Session(r.Context(), token(r))
		if err != nil {
			return nil, err
		}
		return h(w, r, p)
	})
}
func jsonHandler(h func(http.ResponseWriter, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
		var data any
		var e error
		bodylessLogout := r.Pattern == "POST /api/logout" && r.ContentLength == 0
		if r.Method != "GET" && !bodylessLogout && strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
			e = shared.Invalid
		} else {
			data, e = h(w, r)
		}
		if e != nil {
			var f shared.Fault
			status := 400
			if !errors.As(e, &f) {
				log.Print(e)
				f = "Ошибка сервера. Попробуйте ещё раз"
				status = 500
			}
			switch f {
			case shared.Denied, shared.Suspended:
				status = 403
			case shared.Missing:
				status = 404
			case shared.Unauthorized, platform.LoginRequired, platform.InvalidKey:
				status = 401
			case shared.SubscriptionChanged, shared.ProfileChanged, shared.Stale, shared.Overlap, shared.Cancelled:
				status = 409
			}
			w.WriteHeader(status)
			data = reply{"error": f}
		}
		json.NewEncoder(w).Encode(data)
	}
}
func (s Server) me(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	bs, e := s.queries.Owned(r.Context(), p)
	role := "guest"
	if p != "" {
		role = "client"
	}
	if len(bs) > 0 {
		role = "business_admin"
	}
	return reply{"role": role, "phone": p, "businesses": bs, "demo": s.demo, "now": time.Now().UTC()}, e
}
func cookie(w http.ResponseWriter, r *http.Request, t string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "takt_session", Value: t, HttpOnly: true, Path: "/", SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, MaxAge: age})
}
func (s Server) login(w http.ResponseWriter, r *http.Request, _ shared.Phone) (any, error) {
	var v struct{ Phone, Code string }
	if e := decode(r, &v); e != nil {
		return nil, e
	}
	t := rand.Text() + rand.Text()
	if e := s.commands.Login(r.Context(), v.Phone, v.Code, t); e != nil {
		return nil, e
	}
	cookie(w, r, t, 30*86400)
	return reply{"ok": true}, nil
}
func (s Server) logout(w http.ResponseWriter, r *http.Request, _ shared.Phone) (any, error) {
	cookie(w, r, "", -1)
	return reply{"ok": true}, s.commands.Logout(r.Context(), token(r))
}
func (s Server) mine(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	return s.queries.Mine(r.Context(), p)
}
func (s Server) create(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v struct{ Name string }
	if e := decode(r, &v); e != nil {
		return nil, e
	}
	id, e := s.commands.CreateBusiness(r.Context(), p, v.Name)
	return reply{"id": id}, e
}
func (s Server) updateProfile(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v struct {
		Name                  string
		Address, ContactPhone *string
		ProfileVersion        int
	}
	if e := decode(r, &v); e != nil || v.Address == nil || v.ContactPhone == nil {
		return nil, shared.Invalid
	}
	err := s.commands.UpdateProfile(r.Context(), p, r.PathValue("biz"), v.Name, *v.Address, *v.ContactPhone, v.ProfileVersion)
	return reply{"ok": true}, err
}
func (s Server) calendar(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	q := r.URL.Query()
	days, _ := strconv.Atoi(q.Get("days"))
	if !q.Has("days") {
		days = 1
	}
	if q.Get("view") == "public" {
		p = ""
	}
	duration, err := strconv.Atoi(q.Get("duration"))
	if q.Has("duration") && err != nil {
		return nil, shared.Invalid
	}
	return s.queries.Calendar(r.Context(), p, r.PathValue("biz"), q.Get("date"), days, duration)
}
func (s Server) room(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v queries.Room
	if e := decode(r, &v); e != nil {
		return nil, e
	}
	id, e := s.commands.SaveRoom(r.Context(), p, r.PathValue("biz"), r.PathValue("room"), v.Settings())
	return reply{"id": id}, e
}

// Keep an explicitly selected midnight distinct from a missing JSON field.
type slotInput struct {
	Room, Date string
	Start, End *int
}

func (v slotInput) complete() bool {
	return v.Room != "" && v.Date != "" && v.Start != nil && v.End != nil
}

func (s Server) reserve(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v struct {
		slotInput
		Name, Phone    string
		Admin          bool
		ExpectedAmount int64
	}
	if err := decode(r, &v); err != nil || !v.complete() {
		return nil, shared.Invalid
	}
	cmd := commands.ReserveCommand{Business: r.PathValue("biz"), Room: v.Room, Date: v.Date,
		Start: *v.Start, End: *v.End, Name: v.Name, Phone: v.Phone, Admin: v.Admin, ExpectedAmount: v.ExpectedAmount}
	id, e := s.commands.Reserve(r.Context(), p, cmd)
	return reply{"id": id}, e
}

func (s Server) reserveGuest(_ http.ResponseWriter, r *http.Request, _ shared.Phone) (any, error) {
	var v struct {
		slotInput
		Name, Phone    string
		ExpectedAmount int64
	}
	if err := decode(r, &v); err != nil || !v.complete() {
		return nil, shared.Invalid
	}
	_, err := s.commands.ReserveGuest(r.Context(), commands.ReserveCommand{
		Business: r.PathValue("biz"), Room: v.Room, Date: v.Date,
		Start: *v.Start, End: *v.End, Name: v.Name, Phone: v.Phone, ExpectedAmount: v.ExpectedAmount,
	})
	return reply{"ok": true}, err
}

func (s Server) change(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	var v struct {
		slotInput
		Status         *string
		Version        int
		ExpectedAmount int64
	}
	if err := decode(r, &v); err != nil {
		return nil, err
	}
	cmd := commands.ChangeCommand{Business: r.PathValue("biz"), ID: r.PathValue("id"),
		Version: v.Version, ExpectedAmount: v.ExpectedAmount}
	if v.Status != nil {
		if *v.Status == "" || v.slotInput != (slotInput{}) {
			return nil, shared.Invalid
		}
		cmd.Status = *v.Status
	} else {
		if !v.complete() {
			return nil, shared.Invalid
		}
		cmd.Room, cmd.Date, cmd.Start, cmd.End = v.Room, v.Date, *v.Start, *v.End
	}
	return reply{"ok": true}, s.commands.Change(r.Context(), p, cmd, nil)
}

func (s Server) quote(_ http.ResponseWriter, r *http.Request, _ shared.Phone) (any, error) {
	var v slotInput
	if err := decode(r, &v); err != nil || !v.complete() {
		return nil, shared.Invalid
	}
	amount, e := s.queries.Quote(r.Context(), r.PathValue("biz"), v.Room, v.Date, *v.Start, *v.End)
	return reply{"amount": amount}, e
}
func (s Server) integration(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	q := r.URL.Query()
	before, err := strconv.ParseInt(q.Get("before"), 10, 64)
	if before < 0 || q.Has("before") && err != nil {
		return nil, shared.Invalid
	}
	return s.queries.Journal(r.Context(), p, r.PathValue("biz"), ports.LogFilter{Before: before, HookID: q.Get("hook"), Failed: q.Get("failed") == "true"})
}
func (s Server) external(_ http.ResponseWriter, r *http.Request, _ shared.Phone) (any, error) {
	var v struct {
		BookingID, Status, EventID string
		Version                    int
	}
	if e := decode(r, &v); e != nil {
		return nil, e
	}
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return nil, shared.Denied
	}
	raw, _ := json.Marshal(v)
	hook := commands.Webhook{Key: key, EventID: v.EventID, Fingerprint: fmt.Sprintf("%x", sha256.Sum256(raw))}
	c := commands.ChangeCommand{Business: r.PathValue("biz"), ID: v.BookingID, Status: v.Status, Version: v.Version}
	return reply{"ok": true}, s.commands.Change(r.Context(), "", c, &hook)
}
