package postgres

import (
	"context"
	"database/sql"
	_ "embed"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/subscription"
)

//go:embed migrations/009_platform_defaults.sql
var defaultsSchema string

func (s *Store) Defaults(ctx context.Context) (subscription.Defaults, error) {
	var d subscription.Defaults
	err := s.db.QueryRowContext(ctx, `SELECT version,mode,monthly_base,monthly_per_room,daily_base,daily_per_room,per_booking,gift
 FROM platform_defaults WHERE singleton`).Scan(&d.Version, &d.Mode, &d.MonthlyBase, &d.MonthlyPerRoom, &d.DailyBase, &d.DailyPerRoom, &d.PerBooking, &d.Gift)
	return d, err
}

func (s *Store) SaveDefaults(ctx context.Context, d subscription.Defaults) (subscription.Defaults, error) {
	err := s.db.QueryRowContext(ctx, `UPDATE platform_defaults SET version=version+1,mode=$2,monthly_base=$3,monthly_per_room=$4,
 daily_base=$5,daily_per_room=$6,per_booking=$7,gift=$8 WHERE singleton AND version=$1 RETURNING version`,
		d.Version, d.Mode, d.MonthlyBase, d.MonthlyPerRoom, d.DailyBase, d.DailyPerRoom, d.PerBooking, d.Gift).Scan(&d.Version)
	if err == sql.ErrNoRows {
		return subscription.Defaults{}, shared.SubscriptionChanged
	}
	return d, err
}
