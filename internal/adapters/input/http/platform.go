package httpapi

import (
	"net/http"
	"strings"
	"takt/internal/application/platform"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/subscription"
	"time"
)

const platformCookie = "takt_platform"

func platformToken(r *http.Request) string {
	c, err := r.Cookie(platformCookie)
	if err != nil {
		return ""
	}
	return c.Value
}
func setPlatformCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: platformCookie, Value: value, Path: "/api/platform", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: maxAge})
}
func (s Server) platformLogin(w http.ResponseWriter, r *http.Request) (any, error) {
	var v struct{ Key string }
	if err := decode(r, &v); err != nil {
		return nil, shared.Invalid
	}
	t, err := s.platform.Login(r.Context(), strings.TrimSpace(v.Key))
	if err != nil {
		return nil, err
	}
	setPlatformCookie(w, r, t, int(platform.SessionLife.Seconds()))
	return reply{"role": platform.Role}, nil
}
func (s Server) platformLogout(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.platform.Logout(r.Context(), platformToken(r)); err != nil {
		return nil, err
	}
	setPlatformCookie(w, r, "", -1)
	return reply{"ok": true}, nil
}
func (s Server) directory(_ http.ResponseWriter, r *http.Request) (any, error) {
	month := r.URL.Query().Get("month")
	if month == "" {
		month = time.Now().UTC().Add(3 * time.Hour).Format("2006-01")
	}
	list, err := s.platform.Directory(r.Context(), platformToken(r), month)
	return reply{"role": platform.Role, "businesses": list, "month": month}, err
}

func (s Server) platformMe(_ http.ResponseWriter, r *http.Request) (any, error) {
	role, err := s.platform.CurrentRole(r.Context(), platformToken(r))
	return reply{"role": role}, err
}
func (s Server) defaults(_ http.ResponseWriter, r *http.Request) (any, error) {
	if r.Method == http.MethodGet {
		return s.platform.Defaults(r.Context(), platformToken(r))
	}
	var v struct {
		Version                                                                int64
		Mode                                                                   subscription.Mode
		MonthlyBase, MonthlyPerRoom, DailyBase, DailyPerRoom, PerBooking, Gift *int64
	}
	if err := decode(r, &v); err != nil || v.MonthlyBase == nil || v.MonthlyPerRoom == nil || v.DailyBase == nil || v.DailyPerRoom == nil || v.PerBooking == nil || v.Gift == nil {
		return nil, shared.Invalid
	}
	return s.platform.SaveDefaults(r.Context(), platformToken(r), subscription.Defaults{
		Version: v.Version, Mode: v.Mode, MonthlyBase: *v.MonthlyBase, MonthlyPerRoom: *v.MonthlyPerRoom,
		DailyBase: *v.DailyBase, DailyPerRoom: *v.DailyPerRoom, PerBooking: *v.PerBooking, Gift: *v.Gift,
	})
}
func (s Server) onboard(_ http.ResponseWriter, r *http.Request) (any, error) {
	var v struct{ Name, Phone string }
	if err := decode(r, &v); err != nil {
		return nil, err
	}
	id, err := s.platform.Onboard(r.Context(), platformToken(r), v.Name, v.Phone)
	return reply{"id": id}, err
}
func (s Server) connection(_ http.ResponseWriter, r *http.Request) (any, error) {
	var v struct {
		Version   int64
		Suspended *bool
	}
	if err := decode(r, &v); err != nil || v.Suspended == nil {
		return nil, shared.Invalid
	}
	return reply{"ok": true}, s.platform.Connection(r.Context(), platformToken(r), r.PathValue("biz"), v.Version, *v.Suspended)
}
func (s Server) subscriptionRates(_ http.ResponseWriter, r *http.Request) (any, error) {
	var v struct {
		Version                   int64
		Month                     string
		Mode                      subscription.Mode
		Base, PerRoom, PerBooking *int64
	}
	if err := decode(r, &v); err != nil || v.Base == nil || v.PerRoom == nil || v.PerBooking == nil {
		return nil, shared.Invalid
	}
	rates := subscription.Rates{Mode: v.Mode, Base: *v.Base, PerRoom: *v.PerRoom, PerBooking: *v.PerBooking}
	return reply{"ok": true}, s.platform.SetRates(r.Context(), platformToken(r), r.PathValue("biz"), v.Month, v.Version, rates)
}
func (s Server) payments(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.platform.Payments(r.Context(), platformToken(r), r.PathValue("biz"), r.URL.Query().Get("month"))
}
func (s Server) recordPayment(_ http.ResponseWriter, r *http.Request) (any, error) {
	var v struct {
		Version, Amount int64
		Month, Note     string
	}
	if err := decode(r, &v); err != nil {
		return nil, err
	}
	return reply{"ok": true}, s.platform.RecordPayment(r.Context(), platformToken(r), r.PathValue("biz"), v.Month, v.Version, v.Amount, v.Note)
}
func (s Server) voidPayment(_ http.ResponseWriter, r *http.Request) (any, error) {
	var v struct {
		Version int64
		Month   string
	}
	if err := decode(r, &v); err != nil {
		return nil, err
	}
	return reply{"ok": true}, s.platform.VoidPayment(r.Context(), platformToken(r), r.PathValue("biz"), v.Month, r.PathValue("payment"), v.Version)
}

func (s Server) bankAccount(_ http.ResponseWriter, r *http.Request) (any, error) {
	var v struct {
		Version     int64
		Remove      bool
		BankAccount *subscription.BankAccount
	}
	if err := decode(r, &v); err != nil || v.Remove != (v.BankAccount == nil) {
		return nil, shared.Invalid
	}
	return reply{"ok": true}, s.platform.SetBankAccount(r.Context(), platformToken(r), r.PathValue("biz"), v.Version, v.BankAccount)
}

func (s Server) statement(_ http.ResponseWriter, r *http.Request, p shared.Phone) (any, error) {
	return s.platform.Statement(r.Context(), p, r.PathValue("biz"), r.URL.Query().Get("month"))
}
