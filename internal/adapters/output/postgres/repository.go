package postgres

import (
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"github.com/lib/pq"
	"takt/internal/domain/model/booking"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/model/studio"
	"takt/internal/domain/ports"
)

//go:embed migrations/001_init.sql
var schema string

//go:embed migrations/003_business_profile.sql
var profileSchema string

type executor interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}
type repository struct {
	q       executor
	box     cipher.AEAD
	trusted string
}
type Store struct {
	calendarFeed
	repository
	db *sql.DB
}

func mapError(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return shared.Missing
	}
	var pe *pq.Error
	if errors.As(e, &pe) && pe.Code == "23P01" {
		return shared.Overlap
	}
	return e
}
func (s *Store) Within(ctx context.Context, f func(ports.Writer) error) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = f(repository{tx, s.box, s.trusted}); e != nil {
		return mapError(e)
	}
	return mapError(tx.Commit())
}
func digest(raw string) []byte { h := sha256.Sum256([]byte(raw)); return h[:] }
func (s *Store) Session(ctx context.Context, token string) (shared.Phone, error) {
	var p shared.Phone
	e := s.db.QueryRowContext(ctx, "SELECT phone FROM sessions WHERE token=$1 AND expires>now()", digest(token)).Scan(&p)
	if e == sql.ErrNoRows {
		return "", nil
	}
	return p, e
}
func (s *Store) Login(ctx context.Context, token string, p shared.Phone) error {
	_, e := s.db.ExecContext(ctx, "INSERT INTO sessions VALUES($1,$2,now()+interval '30 days')", digest(token), p)
	return e
}
func (s *Store) Logout(ctx context.Context, token string) error {
	_, e := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token=$1", digest(token))
	return e
}
func (s *Store) CreateBusiness(ctx context.Context, b studio.Business) error {
	// Lock a single version for both the rate and the gift, including concurrent edits.
	var id string
	e := s.db.QueryRowContext(ctx, `WITH settings AS (
 SELECT * FROM platform_defaults WHERE singleton FOR SHARE
), studio AS (
 INSERT INTO businesses(id,name,owner_phone,secret) SELECT $1,$2,$3,$4 FROM settings RETURNING id,created
), granted AS (
 INSERT INTO subscription_gifts(business,first_month,amount)
 SELECT id,date_trunc('month',created AT TIME ZONE 'Europe/Moscow')::date,gift FROM studio CROSS JOIN settings
 RETURNING business,first_month
)
INSERT INTO subscription_rates(business,effective,mode,base,per_room,daily_base,daily_per_room,per_booking)
SELECT business,first_month,mode,monthly_base,monthly_per_room,daily_base,daily_per_room,per_booking
FROM granted CROSS JOIN settings RETURNING business`, b.ID, b.Name, b.Owner, b.Secret).Scan(&id)
	return e
}
func (r repository) Business(ctx context.Context, id string) (studio.Business, error) {
	b := studio.Business{ID: id}
	e := r.q.QueryRowContext(ctx, "SELECT name,owner_phone,secret,address,contact_phone,profile_version,suspended FROM businesses WHERE id=$1", id).Scan(&b.Name, &b.Owner, &b.Secret, &b.Address, &b.ContactPhone, &b.ProfileVersion, &b.Suspended)
	return b, mapError(e)
}
func (r repository) CanReserve(ctx context.Context, biz string) error {
	// Serialize new reservations with a change of subscription status.
	var paused bool
	if err := r.q.QueryRowContext(ctx, "SELECT suspended FROM businesses WHERE id=$1 FOR SHARE", biz).Scan(&paused); err != nil {
		return mapError(err)
	}
	if paused {
		return shared.Suspended
	}
	return nil
}
func (r repository) SaveProfile(ctx context.Context, biz string, p studio.Profile, version int) error {
	res, err := r.q.ExecContext(ctx, `UPDATE businesses SET name=$2,address=$3,contact_phone=$4,profile_version=profile_version+1
 WHERE id=$1 AND profile_version=$5`, biz, p.Name, p.Address, p.ContactPhone, version)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return shared.ProfileChanged
	}
	return r.calendarChanged(ctx, biz)
}
func (s *Store) Owned(ctx context.Context, p shared.Phone) ([]studio.Business, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,name FROM businesses WHERE owner_phone=$1 ORDER BY created", p)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var list []studio.Business
	for rows.Next() {
		var b studio.Business
		if e = rows.Scan(&b.ID, &b.Name); e != nil {
			return nil, e
		}
		list = append(list, b)
	}
	return list, rows.Err()
}
func scanRoom(row interface{ Scan(...any) error }) (studio.Room, error) {
	var id, biz string
	var raw []byte
	var v studio.Settings
	if e := row.Scan(&id, &biz, &raw); e != nil {
		return studio.Room{}, mapError(e)
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return studio.Room{}, e
	}
	return studio.NewRoom(id, biz, v)
}
func (s *Store) Rooms(ctx context.Context, biz string) ([]studio.Room, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,business,settings FROM rooms WHERE business=$1 ORDER BY created", biz)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var list []studio.Room
	for rows.Next() {
		r, e := scanRoom(rows)
		if e != nil {
			return nil, e
		}
		list = append(list, r)
	}
	return list, rows.Err()
}
func (r repository) Room(ctx context.Context, biz, id string) (studio.Room, error) {
	return scanRoom(r.q.QueryRowContext(ctx, "SELECT id,business,settings FROM rooms WHERE business=$1 AND id=$2 FOR SHARE", biz, id))
}
func (r repository) SaveRoom(ctx context.Context, room studio.Room, create bool) error {
	data, e := json.Marshal(room.Settings())
	if e != nil {
		return e
	}
	q := "UPDATE rooms SET settings=$3 WHERE id=$1 AND business=$2"
	if create {
		q = "INSERT INTO rooms(id,business,settings) VALUES($1,$2,$3)"
	}
	res, e := r.q.ExecContext(ctx, q, room.ID(), room.BusinessID(), data)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return shared.Missing
	}
	return r.calendarChanged(ctx, room.BusinessID())
}

const selectBookings = `SELECT b.id,b.business,b.room,b.day::text,b.start_min,b.end_min,b.customer,b.phone,b.amount,b.status,b.version,c.name,r.settings->>'Name' FROM bookings b JOIN businesses c ON b.business=c.id JOIN rooms r ON r.id=b.room WHERE `

func scanListing(row interface{ Scan(...any) error }) (ports.Listing, error) {
	var item ports.Listing
	var day string
	var start, end int
	b := &item.Booking
	e := row.Scan(&b.ID, &b.Business, &b.Room, &day, &start, &end, &b.Name, &b.Phone, &b.Amount, &b.Status, &b.Version, &item.Company, &item.Hall)
	if e != nil {
		return item, mapError(e)
	}
	b.Time, e = shared.NewSlot(day, start, end)
	return item, e
}
func (s *Store) list(ctx context.Context, where string, args ...any) ([]ports.Listing, error) {
	rows, e := s.db.QueryContext(ctx, selectBookings+where, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var list []ports.Listing
	for rows.Next() {
		v, e := scanListing(rows)
		if e != nil {
			return nil, e
		}
		list = append(list, v)
	}
	return list, rows.Err()
}
func (s *Store) Calendar(ctx context.Context, biz, date string, days int) ([]ports.Listing, error) {
	return s.list(ctx, "b.business=$1 AND b.day>=$2::date AND b.day<$2::date+$3::int AND b.status<>'cancelled' ORDER BY day,start_min", biz, date, days)
}
func (s *Store) Mine(ctx context.Context, p shared.Phone) ([]ports.Listing, error) {
	return s.list(ctx, "b.phone=$1 ORDER BY day DESC,start_min DESC", p)
}
func (r repository) LockBooking(ctx context.Context, biz, id string) (booking.Booking, error) {
	item, e := scanListing(r.q.QueryRowContext(ctx, selectBookings+"b.business=$1 AND b.id=$2 FOR UPDATE OF b", biz, id))
	if e != nil {
		return booking.Booking{}, e
	}
	return booking.Restore(item.Booking)
}
func (r repository) Save(ctx context.Context, event booking.Event) error {
	b := event.Booking
	args := []any{b.ID, b.Business, b.Room, b.Time.Date(), b.Time.Start(), b.Time.End(), b.Name, b.Phone, b.Amount, b.Status, b.Version}
	query := "UPDATE bookings SET room=$3,day=$4,start_min=$5,end_min=$6,customer=$7,phone=$8,amount=$9,status=$10,version=$11 WHERE id=$1 AND business=$2"
	if event.Kind == booking.CreatedEvent {
		query = "INSERT INTO bookings(id,business,room,day,start_min,end_min,customer,phone,amount,status,version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)"
	}
	if _, e := r.q.ExecContext(ctx, query, args...); e != nil {
		return e
	}
	data, e := json.Marshal(map[string]any{"bookingId": b.ID, "business": b.Business, "room": b.Room, "date": b.Time.Date(), "start": b.Time.Start(), "end": b.Time.End(), "amount": b.Amount, "status": b.Status, "version": b.Version})
	if e != nil {
		return e
	}
	_, e = r.q.ExecContext(ctx, `INSERT INTO outbox(business,booking,kind,payload,hook_id) SELECT business,$2,$3,$4,id FROM webhooks WHERE business=$1 AND enabled AND $3=ANY(events)`, b.Business, b.ID, event.Kind, data)
	if e != nil {
		return e
	}
	return r.calendarChanged(ctx, b.Business)
}
func (r repository) Accept(ctx context.Context, biz, id, fingerprint string) (bool, error) {
	res, e := r.q.ExecContext(ctx, "INSERT INTO inbox(business,event_id,fingerprint) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", biz, id, fingerprint)
	if e != nil {
		return false, e
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return true, nil
	}
	var old string
	e = r.q.QueryRowContext(ctx, "SELECT fingerprint FROM inbox WHERE business=$1 AND event_id=$2", biz, id).Scan(&old)
	if e != nil {
		return false, e
	}
	if old != fingerprint {
		return false, shared.Stale
	}
	return false, nil
}
