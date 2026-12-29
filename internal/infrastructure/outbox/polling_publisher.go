package outbox

import (
	"context"
	"log"
	"takt/internal/domain/ports"
	"time"
)

func Run(ctx context.Context, q ports.Outbox, p ports.Publisher) {
	for ctx.Err() == nil {
		ok, e := q.Dispatch(ctx, p)
		if e != nil {
			log.Print(e)
		}
		if e != nil || !ok {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}
