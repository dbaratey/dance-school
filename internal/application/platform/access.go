package platform

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"strings"
	"takt/internal/application/commands"
	"takt/internal/domain/model/subscription"
	"time"
	"unicode/utf8"

	"takt/internal/domain/model/shared"
	"takt/internal/domain/ports"
)

const SessionLife = 8 * time.Hour
const Role = "platform_admin"
const LoginRequired shared.Fault = "Войдите как администратор платформы"
const InvalidKey shared.Fault = "Неверный ключ платформы"

type Service struct {
	store      ports.Platform
	businesses *commands.Handler
	key        string
}

func New(store ports.Platform, key string, businesses *commands.Handler) *Service {
	return &Service{store: store, key: key, businesses: businesses}
}

// Rotating the platform credential also invalidates existing platform sessions.
func (s *Service) sessionID(token string) []byte {
	mac := hmac.New(sha256.New, []byte(s.key))
	mac.Write([]byte(token))
	return mac.Sum(nil)
}
func (s *Service) Login(ctx context.Context, key string) (string, error) {
	if len(s.key) < 32 || !hmac.Equal([]byte(s.key), []byte(key)) {
		return "", InvalidKey
	}
	token := rand.Text() + rand.Text()
	if err := s.store.StartPlatformSession(ctx, s.sessionID(token), time.Now().Add(SessionLife)); err != nil {
		return "", err
	}
	return token, nil
}
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.EndPlatformSession(ctx, s.sessionID(token))
}
func (s *Service) authorize(ctx context.Context, token string) error {
	if token == "" || len(s.key) < 32 {
		return LoginRequired
	}
	ok, err := s.store.HasPlatformSession(ctx, s.sessionID(token))
	if err != nil {
		return err
	}
	if !ok {
		return LoginRequired
	}
	return nil
}
func (s *Service) Directory(ctx context.Context, token, month string) ([]ports.StudioSummary, error) {
	if err := s.authorize(ctx, token); err != nil {
		return nil, err
	}
	period, err := subscription.Period(month)
	if err != nil {
		return nil, err
	}
	list, err := s.store.Directory(ctx, period)
	if err != nil {
		return nil, err
	}
	for i, studio := range list {
		if t := transferFor(studio, month); t != nil {
			list[i].QR = t.Payload
		}
	}
	return list, nil
}

func (s *Service) CurrentRole(ctx context.Context, token string) (string, error) {
	err := s.authorize(ctx, token)
	if err == LoginRequired {
		return "guest", nil
	}
	if err != nil {
		return "", err
	}
	return Role, nil
}

func (s *Service) Defaults(ctx context.Context, token string) (subscription.Defaults, error) {
	if err := s.authorize(ctx, token); err != nil {
		return subscription.Defaults{}, err
	}
	return s.store.Defaults(ctx)
}
func (s *Service) SaveDefaults(ctx context.Context, token string, d subscription.Defaults) (subscription.Defaults, error) {
	if err := s.authorize(ctx, token); err != nil {
		return subscription.Defaults{}, err
	}
	if !d.Valid() {
		return subscription.Defaults{}, shared.Invalid
	}
	return s.store.SaveDefaults(ctx, d)
}
func (s *Service) Onboard(ctx context.Context, token, name, phone string) (string, error) {
	if err := s.authorize(ctx, token); err != nil {
		return "", err
	}
	owner, err := shared.NewPhone(phone)
	if err != nil {
		return "", err
	}
	return s.businesses.CreateBusiness(ctx, owner, name)
}
func (s *Service) Payments(ctx context.Context, token, biz, month string) ([]ports.Payment, error) {
	if err := s.authorize(ctx, token); err != nil {
		return nil, err
	}
	period, err := subscription.Period(month)
	if err != nil {
		return nil, err
	}
	return s.store.Payments(ctx, biz, period)
}
func (s *Service) Connection(ctx context.Context, token, biz string, version int64, suspended bool) error {
	if err := s.authorize(ctx, token); err != nil {
		return err
	}
	return s.store.UpdateSubscription(ctx, biz, version, func(w ports.SubscriptionWriter) error {
		return w.SetSuspended(ctx, suspended)
	})
}
func (s *Service) SetRates(ctx context.Context, token, biz, month string, version int64, r subscription.Rates) error {
	if err := s.authorize(ctx, token); err != nil {
		return err
	}
	period, err := subscription.Period(month)
	if err != nil || !r.Valid() {
		return shared.Invalid
	}
	return s.store.UpdateSubscription(ctx, biz, version, func(w ports.SubscriptionWriter) error {
		return w.SetRates(ctx, period, r)
	})
}
func (s *Service) RecordPayment(ctx context.Context, token, biz, month string, version, amount int64, note string) error {
	if err := s.authorize(ctx, token); err != nil {
		return err
	}
	period, err := subscription.Period(month)
	note = strings.Join(strings.Fields(note), " ")
	if err != nil || amount <= 0 || amount > 100_000_000_000 || utf8.RuneCountInString(note) > 200 || strings.ContainsRune(note, 0) {
		return shared.Invalid
	}
	return s.store.UpdateSubscription(ctx, biz, version, func(w ports.SubscriptionWriter) error {
		return w.RecordPayment(ctx, period, ports.Payment{ID: rand.Text(), Amount: amount, Note: note})
	})
}
func (s *Service) VoidPayment(ctx context.Context, token, biz, month, id string, version int64) error {
	if err := s.authorize(ctx, token); err != nil {
		return err
	}
	period, err := subscription.Period(month)
	if err != nil {
		return err
	}
	return s.store.UpdateSubscription(ctx, biz, version, func(w ports.SubscriptionWriter) error {
		return w.VoidPayment(ctx, period, id)
	})
}
