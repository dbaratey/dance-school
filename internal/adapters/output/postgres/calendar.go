package postgres

import (
	"context"
	"sync"
	"time"

	"github.com/lib/pq"
)

// Only the business ID travels through NOTIFY. PostgreSQL publishes on commit,
// so a failed booking cannot cause a refresh or reveal a partial update.
func (r repository) calendarChanged(ctx context.Context, business string) error {
	_, err := r.q.ExecContext(ctx, "SELECT pg_notify('takt_calendar', $1)", business)
	return err
}

type calendarFeed struct {
	mu      sync.Mutex
	clients map[string]map[chan struct{}]struct{}
}

func (f *calendarFeed) Subscribe(business string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	f.mu.Lock()
	if f.clients == nil {
		f.clients = make(map[string]map[chan struct{}]struct{})
	}
	if f.clients[business] == nil {
		f.clients[business] = make(map[chan struct{}]struct{})
	}
	f.clients[business][ch] = struct{}{}
	f.mu.Unlock()
	return ch, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.clients[business], ch)
		if len(f.clients[business]) == 0 {
			delete(f.clients, business)
		}
	}
}

func (f *calendarFeed) broadcast(business string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	send := func(clients map[chan struct{}]struct{}) {
		for ch := range clients {
			select {
			case ch <- struct{}{}:
			default:
			} // A pending refresh already covers this change.
		}
	}
	if business != "" {
		send(f.clients[business])
		return
	}
	// Reconnection may have lost notifications for any company.
	for _, clients := range f.clients {
		send(clients)
	}
}

// ListenCalendar uses one dedicated connection per application instance.
func (s *Store) ListenCalendar(ctx context.Context, dsn string) error {
	l := pq.NewListener(dsn, time.Second, 10*time.Second, nil)
	if err := l.Listen("takt_calendar"); err != nil {
		l.Close()
		return err
	}
	go func() {
		defer l.Close()
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				_ = l.Ping()
			case n, ok := <-l.Notify:
				if !ok {
					return
				}
				if n == nil {
					s.broadcast("")
				} else if n.Extra != "" {
					s.broadcast(n.Extra)
				}
			}
		}
	}()
	return nil
}
