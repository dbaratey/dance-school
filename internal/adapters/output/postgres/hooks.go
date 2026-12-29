package postgres

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/lib/pq"
	"takt/internal/domain/model/booking"
	"takt/internal/domain/model/hook"
	"takt/internal/domain/model/shared"
	"takt/internal/domain/ports"
)

//go:embed migrations/002_webhooks.sql
var hooksSchema string

type Options struct {
	Trusted, Token string
	Key            []byte
}

func New(ctx context.Context, db *sql.DB, opt Options) (*Store, error) {
	block, e := aes.NewCipher(opt.Key)
	if e != nil {
		return nil, e
	}
	box, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return nil, e
	}
	s := &Store{repository: repository{db, box, opt.Trusted}, db: db}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(81066744)"); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, schema); e != nil {
		return nil, e
	}
	var first bool
	if e = tx.QueryRowContext(ctx, "SELECT to_regclass('webhooks') IS NULL").Scan(&first); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, hooksSchema); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, profileSchema); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, platformSchema); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, subscriptionSchema); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, bankAccountSchema); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, dailySchema); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, welcomeSchema); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, defaultsSchema); e != nil {
		return nil, e
	}
	if first {
		rows, e := tx.QueryContext(ctx, "SELECT id FROM businesses")
		if e != nil {
			return nil, e
		}
		var ids []string
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return nil, e
			}
			ids = append(ids, id)
		}
		if e = rows.Err(); e != nil {
			return nil, e
		}
		rows.Close()
		repo := repository{tx, box, opt.Trusted}
		for _, biz := range ids {
			c := DefaultHook(biz, opt.Trusted, opt.Token)
			c.ID = rand.Text()
			c.Version = 1
			sub, e := hook.New(c, nil, opt.Trusted)
			if e != nil {
				return nil, e
			}
			if e = repo.SaveHook(ctx, sub); e != nil {
				return nil, e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE outbox SET hook_id=$1 WHERE business=$2", c.ID, biz); e != nil {
				return nil, e
			}
		}
		if _, e = tx.ExecContext(ctx, `ALTER TABLE outbox ALTER COLUMN hook_id SET NOT NULL;
 ALTER TABLE outbox ADD CONSTRAINT hook_owner FOREIGN KEY (business,hook_id) REFERENCES webhooks(business,id)`); e != nil {
			return nil, e
		}
	}
	// Fail before dispatch if the local encryption key does not match the database.
	_, e = s.scanHook(tx.QueryRowContext(ctx, "SELECT "+hookFields+" FROM webhooks LIMIT 1"))
	if e != nil && e != shared.Missing {
		return nil, fmt.Errorf("read webhook key: %w", e)
	}
	return s, tx.Commit()
}
func DefaultHook(biz, address, key string) hook.Config {
	return hook.Config{Business: biz, Name: "CRM", URL: address, Headers: map[string]string{"Authorization": "Bearer " + key}, Events: []string{booking.CreatedEvent, booking.UpdatedEvent, booking.CancelledEvent}, Enabled: true, Retries: 5, Delay: 2}
}
func (r repository) TrustedURL() string { return r.trusted }

const hookFields = "id,business,name,url,headers,events,enabled,retries,delay,version"

func associated(c hook.Config) []byte { return []byte(c.Business + "\x00" + c.ID + "\x00" + c.URL) }
func (r repository) scanHook(row interface{ Scan(...any) error }) (hook.Config, error) {
	var c hook.Config
	var ciphertext []byte
	e := row.Scan(&c.ID, &c.Business, &c.Name, &c.URL, &ciphertext, pq.Array(&c.Events), &c.Enabled, &c.Retries, &c.Delay, &c.Version)
	if e != nil {
		return c, mapError(e)
	}
	raw, e := r.box.Open(nil, nil, ciphertext, associated(c))
	if e != nil {
		return c, e
	}
	e = json.Unmarshal(raw, &c.Headers)
	return c, e
}
func (s *Store) Hooks(ctx context.Context, biz string) ([]hook.Config, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT "+hookFields+" FROM webhooks WHERE business=$1 ORDER BY created", biz)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var list []hook.Config
	for rows.Next() {
		c, e := s.scanHook(rows)
		if e != nil {
			return nil, e
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
func (r repository) LockHook(ctx context.Context, biz, id string) (hook.Config, error) {
	return r.scanHook(r.q.QueryRowContext(ctx, "SELECT "+hookFields+" FROM webhooks WHERE business=$1 AND id=$2 FOR UPDATE", biz, id))
}
func (r repository) SaveHook(ctx context.Context, sub hook.Subscription) error {
	c := sub.Config()
	raw, e := json.Marshal(c.Headers)
	if e != nil {
		return e
	}
	secret := r.box.Seal(nil, nil, raw, associated(c))
	query := "INSERT INTO webhooks(" + hookFields + ") VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)"
	if c.Version > 1 {
		query = "UPDATE webhooks SET name=$3,url=$4,headers=$5,events=$6,enabled=$7,retries=$8,delay=$9,version=$10 WHERE business=$2 AND id=$1"
	}
	_, e = r.q.ExecContext(ctx, query, c.ID, c.Business, c.Name, c.URL, secret, pq.Array(c.Events), c.Enabled, c.Retries, c.Delay, c.Version)
	return e
}
func (r repository) TestHook(ctx context.Context, c hook.Config) (int64, error) {
	var id int64
	e := r.q.QueryRowContext(ctx, `INSERT INTO outbox(business,hook_id,kind,payload) VALUES($1,$2,$3,
 jsonb_build_object('business',$1::text,'test',true)) RETURNING id`, c.Business, c.ID, hook.TestEvent).Scan(&id)
	return id, e
}
func (r repository) Retry(ctx context.Context, biz string, id int64, attempts int) error {
	if attempts < 1 {
		return shared.Invalid
	}
	res, e := r.q.ExecContext(ctx, `UPDATE outbox o SET exhausted=false,manual=true,next_try=clock_timestamp()
 FROM webhooks w WHERE o.hook_id=w.id AND w.enabled AND o.business=$1 AND o.id=$2
 AND o.sent IS NULL AND o.attempts=$3 AND o.last_error<>'' AND NOT o.manual`, biz, id, attempts)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return shared.Stale
	}
	return nil
}
func (s *Store) Attempts(ctx context.Context, biz string, id int64) ([]ports.Attempt, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT a.attempt,a.tried_at,a.url,a.code,a.response,a.error,a.manual
 FROM delivery_attempts a JOIN outbox o ON a.delivery=o.id WHERE o.business=$1 AND o.id=$2 ORDER BY a.attempt DESC`, biz, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []ports.Attempt{}
	for rows.Next() {
		var a ports.Attempt
		if e = rows.Scan(&a.Number, &a.At, &a.URL, &a.Code, &a.Response, &a.Error, &a.Manual); e != nil {
			return nil, e
		}
		list = append(list, a)
	}
	return list, rows.Err()
}
