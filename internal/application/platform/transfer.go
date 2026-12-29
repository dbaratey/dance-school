package platform

import (
	"context"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/subscription"
	"takt/internal/domain/ports"
)

func (s *Service) SetBankAccount(ctx context.Context, token, biz string, version int64, a *subscription.BankAccount) error {
	if err := s.authorize(ctx, token); err != nil {
		return err
	}
	if a != nil {
		if err := a.Validate(); err != nil {
			return err
		}
	}
	return s.store.UpdateSubscription(ctx, biz, version, func(w ports.SubscriptionWriter) error {
		return w.SetBankAccount(ctx, a)
	})
}

type Statement struct {
	subscription.DayUnits
	Month    string             `json:"month"`
	Rates    subscription.Rates `json:"rates"`
	Rooms    int64              `json:"rooms"`
	Bookings int64              `json:"bookings"`
	subscription.Balance
	Transfer *subscription.Transfer `json:"transfer,omitempty"`
}

func transferFor(studio ports.StudioSummary, month string) *subscription.Transfer {
	if studio.BankAccount == nil {
		return nil
	}
	return studio.BankAccount.Transfer("Оплата подписки Такт за "+month+", студия "+studio.ID, studio.Due)
}
func (s *Service) Statement(ctx context.Context, owner shared.Phone, biz, month string) (Statement, error) {
	if owner == "" {
		return Statement{}, shared.Unauthorized
	}
	period, err := subscription.Period(month)
	if err != nil {
		return Statement{}, err
	}
	studio, err := s.store.OwnedSubscription(ctx, period, biz, string(owner))
	if err != nil {
		return Statement{}, err
	}
	result := Statement{DayUnits: studio.DayUnits, Month: month, Rates: studio.Rates, Rooms: studio.Rooms, Bookings: studio.Bookings, Balance: studio.Balance}
	result.Transfer = transferFor(studio, month)
	return result, nil
}
