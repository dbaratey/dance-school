package commands

import (
	"context"
	"crypto/rand"
	"takt/internal/domain/model/hook"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/ports"
)

func (h *Handler) manage(ctx context.Context, user shared.Phone, biz string, fn func(ports.Writer) error) error {
	if user == "" {
		return shared.Unauthorized
	}
	return h.work.Within(ctx, func(tx ports.Writer) error {
		b, e := tx.Business(ctx, biz)
		if e != nil {
			return e
		}
		if b.Owner != string(user) {
			return shared.Denied
		}
		return fn(tx)
	})
}
func (h *Handler) SaveHook(ctx context.Context, user shared.Phone, c hook.Config) (string, error) {
	e := h.manage(ctx, user, c.Business, func(tx ports.Writer) error {
		var old *hook.Config
		if c.ID == "" {
			c.ID = rand.Text()
			c.Version = 1
		} else {
			current, e := tx.LockHook(ctx, c.Business, c.ID)
			if e != nil {
				return e
			}
			if current.Version != c.Version {
				return shared.Stale
			}
			old = &current
			c.Version++
		}
		sub, e := hook.New(c, old, tx.TrustedURL())
		if e != nil {
			return e
		}
		return tx.SaveHook(ctx, sub)
	})
	return c.ID, e
}
func (h *Handler) TestHook(ctx context.Context, user shared.Phone, biz, id string, version int) (int64, error) {
	var event int64
	e := h.manage(ctx, user, biz, func(tx ports.Writer) error {
		current, e := tx.LockHook(ctx, biz, id)
		if e != nil {
			return e
		}
		if version != current.Version {
			return shared.Stale
		}
		if !current.Enabled {
			return shared.Fault("Сначала включите вебхук")
		}
		event, e = tx.TestHook(ctx, current)
		return e
	})
	return event, e
}
func (h *Handler) Retry(ctx context.Context, user shared.Phone, biz string, id int64, attempts int) error {
	return h.manage(ctx, user, biz, func(tx ports.Writer) error { return tx.Retry(ctx, biz, id, attempts) })
}
