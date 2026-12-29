package postgres

import (
	"context"
	"database/sql"
	"takt/internal/domain/model/hook"
	"takt/internal/domain/ports"
)

const blocked = `EXISTS(SELECT 1 FROM outbox earlier WHERE earlier.hook_id=o.hook_id AND earlier.booking=o.booking AND earlier.id<o.id AND earlier.sent IS NULL)`
const fields = `o.id,o.business,o.kind,o.payload,o.attempts,o.last_error,o.sent IS NOT NULL,o.created,o.hook_id,w.name,w.enabled,o.exhausted,o.manual,o.next_try,` + blocked

func scanDelivery(r interface{ Scan(...any) error }) (ports.Delivery, error) {
	var d ports.Delivery
	err := r.Scan(&d.ID, &d.Business, &d.Kind, &d.Data, &d.Attempts, &d.LastError, &d.Delivered, &d.Created, &d.HookID, &d.HookName, &d.Enabled, &d.Failed, &d.Manual, &d.Next, &d.Blocked)
	return d, err
}
func (s *Store) Log(ctx context.Context, id string, f ports.LogFilter) ([]ports.Delivery, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT "+fields+` FROM outbox o JOIN webhooks w ON w.id=o.hook_id
 WHERE o.business=$1 AND ($2::bigint=0 OR o.id<$2) AND ($3::text='' OR o.hook_id=$3)
 AND (NOT $4 OR (o.sent IS NULL AND o.last_error<>'')) ORDER BY o.id DESC LIMIT 50`, id, f.Before, f.HookID, f.Failed)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var list []ports.Delivery
	for rows.Next() {
		v, e := scanDelivery(rows)
		if e != nil {
			return nil, e
		}
		list = append(list, v)
	}
	return list, rows.Err()
}
func (s *Store) Dispatch(ctx context.Context, p ports.Publisher) (bool, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	d, e := scanDelivery(tx.QueryRowContext(ctx, "SELECT "+fields+` FROM outbox o JOIN webhooks w ON w.id=o.hook_id
 WHERE w.enabled AND NOT o.exhausted AND o.sent IS NULL AND o.next_try<=now() AND NOT `+blocked+`
 ORDER BY o.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED FOR SHARE OF w SKIP LOCKED`))
	if e == sql.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	d.Target, e = s.scanHook(tx.QueryRowContext(ctx, "SELECT "+hookFields+" FROM webhooks WHERE business=$1 AND id=$2", d.Business, d.HookID))
	if e != nil {
		return false, e
	}
	a := p.Publish(ctx, d)
	_, e = tx.ExecContext(ctx, `INSERT INTO delivery_attempts(delivery,attempt,url,code,response,error,manual) VALUES($1,$2,$3,$4,$5,$6,$7)`, d.ID, d.Attempts+1, a.URL, a.Code, a.Response, a.Error, d.Manual)
	if e != nil {
		return false, e
	}
	if a.Error != "" {
		_, e = tx.ExecContext(ctx, `UPDATE outbox SET attempts=attempts+1,last_error=$2,next_try=clock_timestamp()+interval '1 second' * $3::int, exhausted=$4,manual=false WHERE id=$1`,
			d.ID, a.Error, hook.RetryDelay(d.Target.Delay, d.Attempts+1), d.Attempts >= d.Target.Retries)
	} else {
		_, e = tx.ExecContext(ctx, "UPDATE outbox SET attempts=attempts+1,last_error='',sent=clock_timestamp(),manual=false WHERE id=$1", d.ID)
	}
	if e != nil {
		return false, e
	}
	return true, tx.Commit()
}
