package postgres

import (
	"context"
	_ "embed"
	"encoding/json"
	"time"

	"database/sql"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/subscription"
	"takt/internal/domain/ports"
)

//go:embed migrations/004_platform_sessions.sql
var platformSchema string

func (s *Store) StartPlatformSession(ctx context.Context, id []byte, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `WITH expired AS (DELETE FROM platform_sessions WHERE expires<=now())
 INSERT INTO platform_sessions(token_hash,expires) VALUES($1,$2)`, id, expires)
	return err
}
func (s *Store) EndPlatformSession(ctx context.Context, id []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM platform_sessions WHERE token_hash=$1", id)
	return err
}
func (s *Store) HasPlatformSession(ctx context.Context, id []byte) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM platform_sessions WHERE token_hash=$1 AND expires>now())", id).Scan(&ok)
	return ok, err
}

//go:embed migrations/005_subscriptions.sql
var subscriptionSchema string

//go:embed migrations/006_bank_accounts.sql
var bankAccountSchema string

//go:embed migrations/007_daily_rates.sql
var dailySchema string

//go:embed migrations/008_welcome.sql
var welcomeSchema string

func (s *Store) Directory(ctx context.Context, start time.Time) ([]ports.StudioSummary, error) {
	return s.summaries(ctx, start, "", "")
}
func (s *Store) OwnedSubscription(ctx context.Context, start time.Time, biz, owner string) (ports.StudioSummary, error) {
	if biz == "" || owner == "" {
		return ports.StudioSummary{}, shared.Denied
	}
	list, err := s.summaries(ctx, start, biz, owner)
	if err != nil {
		return ports.StudioSummary{}, err
	}
	if len(list) != 1 {
		return ports.StudioSummary{}, shared.Missing
	}
	return list[0], nil
}

// Aggregate separately so a join between rooms, bookings and payments cannot
// multiply usage. A room counts once if created before the end of the month.
func (s *Store) summaries(ctx context.Context, start time.Time, biz, owner string) ([]ports.StudioSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
 WITH period AS (SELECT $1::date AS lo, ($1::date+interval '1 month')::date AS hi),
 halls AS (SELECT business,count(*) n FROM rooms,period WHERE ($2::text='' OR business=$2) AND created < (hi::timestamp AT TIME ZONE 'Europe/Moscow') GROUP BY business),
 usage AS (SELECT business,count(*) FILTER(WHERE status<>'cancelled') n,
 count(*) FILTER(WHERE status='cancelled') cancelled,
 sum(end_min-start_min) FILTER(WHERE status<>'cancelled') minutes,
 count(DISTINCT phone) FILTER(WHERE status<>'cancelled') clients
 FROM bookings,period WHERE ($2='' OR business=$2) AND day>=lo AND day<hi GROUP BY business),
 paid AS (SELECT business,sum(amount) amount FROM subscription_payments WHERE ($2='' OR business=$2) AND period=$1 AND voided IS NULL GROUP BY business)
 SELECT b.id,b.name,b.address,b.contact_phone,b.created,b.suspended,b.subscription_version,
 coalesce(h.n,0),coalesce(u.n,0),coalesce(u.cancelled,0),coalesce(u.minutes,0),coalesce(u.clients,0),
 coalesce(to_char(r.effective,'YYYY-MM'),''),coalesce(r.base,0),coalesce(r.per_room,0),coalesce(r.per_booking,0),coalesce(p.amount,0),ba.details,
 coalesce(r.mode,'monthly'),coalesce(r.daily_base,0),coalesce(r.daily_per_room,0),
 days.active,days.paused,days.room_days,
 coalesce(g.amount,0), greatest(0,g.amount-coalesce(prior.fees,0))
 FROM businesses b CROSS JOIN period
 LEFT JOIN subscription_bank_accounts ba ON ba.business=b.id
 LEFT JOIN halls h ON b.id=h.business LEFT JOIN usage u ON b.id=u.business LEFT JOIN paid p ON b.id=p.business
 LEFT JOIN LATERAL (SELECT * FROM subscription_rates WHERE business=b.id AND effective<=lo ORDER BY effective DESC LIMIT 1) r ON true
 LEFT JOIN subscription_gifts g ON g.business=b.id AND g.first_month<=lo
 -- Recalculate usage by rental month so cancellations and moves release the gift.
 LEFT JOIN LATERAL (
   SELECT sum(m.n * price.per_booking) fees
   FROM (
     SELECT date_trunc('month',day::timestamp)::date AS month, count(*) n
     FROM bookings
     WHERE business=g.business AND day>=g.first_month AND day<lo AND status<>'cancelled'
     GROUP BY 1
   ) m
   JOIN LATERAL (
     SELECT per_booking FROM subscription_rates WHERE business=g.business AND effective<=m.month
     ORDER BY effective DESC LIMIT 1
   ) price ON true
 ) prior ON true
 CROSS JOIN LATERAL (
   SELECT count(*) FILTER(WHERE NOT paused) active, count(*) FILTER(WHERE paused) paused,
     coalesce(sum((SELECT count(*) FROM rooms h2 WHERE h2.business=b.id
         AND h2.created < ((d+1)::timestamp AT TIME ZONE 'Europe/Moscow'))) FILTER(WHERE NOT paused),0) room_days
   FROM (
     SELECT lo+n d, coalesce((SELECT s.suspended FROM subscription_connection_days s
       WHERE s.business=b.id AND s.day<=lo+n ORDER BY s.day DESC LIMIT 1),false) paused
     FROM generate_series(greatest(0,(b.created AT TIME ZONE 'Europe/Moscow')::date-lo),
          least(hi-1,(now() AT TIME ZONE 'Europe/Moscow')::date)-lo) n
   ) calendar
 ) days
 WHERE ($2='' OR (b.id=$2 AND b.owner_phone=$3)) AND b.created < (hi::timestamp AT TIME ZONE 'Europe/Moscow')
 ORDER BY b.created DESC,b.id`, start.Format("2006-01-02"), biz, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ports.StudioSummary{}
	for rows.Next() {
		var item ports.StudioSummary
		var paid, gift, remaining int64
		var raw []byte
		if err = rows.Scan(&item.ID, &item.Name, &item.Address, &item.ContactPhone, &item.Created, &item.Suspended, &item.Version,
			&item.Rooms, &item.Bookings, &item.Cancelled, &item.Minutes, &item.Clients, &item.Effective,
			&item.Rates.Base, &item.Rates.PerRoom, &item.Rates.PerBooking, &paid, &raw, &item.Rates.Mode, &item.OtherRates.Base, &item.OtherRates.PerRoom,
			&item.ActiveDays, &item.PausedDays, &item.RoomDays, &gift, &remaining); err != nil {
			return nil, err
		}
		if raw != nil {
			if err = json.Unmarshal(raw, &item.BankAccount); err != nil {
				return nil, err
			}
		}
		item.OtherRates.PerBooking = item.Rates.PerBooking
		item.OtherRates.Mode = subscription.Daily
		if item.Rates.Mode == subscription.Daily {
			item.Rates.Mode = subscription.Monthly
			item.Rates, item.OtherRates = item.OtherRates, item.Rates
		}
		item.Balance = item.Rates.BillWithGift(item.Units, paid, gift, remaining)
		list = append(list, item)
	}
	return list, rows.Err()
}
func (s *Store) Payments(ctx context.Context, biz string, period time.Time) ([]ports.Payment, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,amount,note,recorded,voided FROM subscription_payments WHERE business=$1 AND period=$2 ORDER BY recorded DESC", biz, period.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ports.Payment{}
	for rows.Next() {
		var item ports.Payment
		if err := rows.Scan(&item.ID, &item.Amount, &item.Note, &item.Recorded, &item.Voided); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

type subscriptionWriter struct {
	tx      *sql.Tx
	biz     string
	created time.Time
}

func (s *Store) UpdateSubscription(ctx context.Context, biz string, version int64, f func(ports.SubscriptionWriter) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	w := subscriptionWriter{tx: tx, biz: biz}
	var current int64
	if err = tx.QueryRowContext(ctx, "SELECT subscription_version,created FROM businesses WHERE id=$1 FOR UPDATE", biz).Scan(&current, &w.created); err != nil {
		return mapError(err)
	}
	if current != version {
		return shared.SubscriptionChanged
	}
	if err = f(w); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE businesses SET subscription_version=subscription_version+1 WHERE id=$1", biz); err != nil {
		return err
	}
	return tx.Commit()
}
func (w subscriptionWriter) SetSuspended(ctx context.Context, value bool) error {
	if _, err := w.tx.ExecContext(ctx, "UPDATE businesses SET suspended=$2 WHERE id=$1", w.biz, value); err != nil {
		return err
	}
	if _, err := w.tx.ExecContext(ctx, `INSERT INTO subscription_connection_days(business,day,suspended)
 VALUES ($1,(clock_timestamp() AT TIME ZONE 'Europe/Moscow')::date,$2)
 ON CONFLICT(business,day) DO UPDATE SET suspended=excluded.suspended`, w.biz, value); err != nil {
		return err
	}
	return (repository{q: w.tx}).calendarChanged(ctx, w.biz)
}
func (w subscriptionWriter) SetRates(ctx context.Context, period time.Time, r subscription.Rates) error {
	if w.created.UTC().Add(3*time.Hour).Format("2006-01") > period.Format("2006-01") {
		return shared.Invalid
	}
	if r.Mode == "" {
		r.Mode = subscription.Monthly
	}
	// Keep the other mode's most recent prices when switching within or across months.
	_, err := w.tx.ExecContext(ctx, `INSERT INTO subscription_rates(business,effective,mode,base,per_room,per_booking,daily_base,daily_per_room)
 SELECT $1,$2::date,$3,
 CASE WHEN $3='monthly' THEN $4 ELSE coalesce(prev.base,0) END,
 CASE WHEN $3='monthly' THEN $5 ELSE coalesce(prev.per_room,0) END,$6,
 CASE WHEN $3='daily' THEN $4 ELSE coalesce(prev.daily_base,0) END,
 CASE WHEN $3='daily' THEN $5 ELSE coalesce(prev.daily_per_room,0) END
 FROM (SELECT 1) seed LEFT JOIN LATERAL
 (SELECT * FROM subscription_rates WHERE business=$1 AND effective<=$2::date ORDER BY effective DESC LIMIT 1) prev ON true
 ON CONFLICT(business,effective) DO UPDATE SET mode=excluded.mode,base=excluded.base,per_room=excluded.per_room,
 per_booking=excluded.per_booking,daily_base=excluded.daily_base,daily_per_room=excluded.daily_per_room`,
		w.biz, period.Format("2006-01-02"), r.Mode, r.Base, r.PerRoom, r.PerBooking)
	return err
}
func (w subscriptionWriter) RecordPayment(ctx context.Context, period time.Time, p ports.Payment) error {
	if w.created.UTC().Add(3*time.Hour).Format("2006-01") > period.Format("2006-01") {
		return shared.Invalid
	}
	_, err := w.tx.ExecContext(ctx, "INSERT INTO subscription_payments(id,business,period,amount,note) VALUES($1,$2,$3,$4,$5)", p.ID, w.biz, period.Format("2006-01-02"), p.Amount, p.Note)
	return err
}
func (w subscriptionWriter) VoidPayment(ctx context.Context, period time.Time, id string) error {
	res, err := w.tx.ExecContext(ctx, "UPDATE subscription_payments SET voided=clock_timestamp() WHERE business=$1 AND period=$2 AND id=$3 AND voided IS NULL", w.biz, period.Format("2006-01-02"), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return shared.Missing
	}
	return nil
}

func (w subscriptionWriter) SetBankAccount(ctx context.Context, a *subscription.BankAccount) error {
	if a == nil {
		_, err := w.tx.ExecContext(ctx, "DELETE FROM subscription_bank_accounts WHERE business=$1", w.biz)
		return err
	}
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = w.tx.ExecContext(ctx, `INSERT INTO subscription_bank_accounts(business,details) VALUES($1,$2)
 ON CONFLICT(business) DO UPDATE SET details=EXCLUDED.details`, w.biz, string(data))
	return err
}
