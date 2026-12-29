package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"

	"takt/internal/domain/model/shared"
)

func (s Server) changes(w http.ResponseWriter, r *http.Request) {
	changes, stop, err := s.queries.WatchCalendar(r.Context(), r.PathValue("biz"))
	if err != nil {
		if errors.Is(err, shared.Missing) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "Calendar unavailable", http.StatusServiceUnavailable)
		}
		return
	}
	defer stop()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	ctrl := http.NewResponseController(w)
	write := func(message string) bool {
		if ctrl.SetWriteDeadline(time.Now().Add(20*time.Second)) != nil {
			return false
		}
		if _, err := io.WriteString(w, message); err != nil {
			return false
		}
		return ctrl.Flush() == nil
	}
	// Closing the gap between fetching the first snapshot and subscribing also
	// recovers any changes missed during a network interruption.
	const refresh = "data: refresh\n\n"
	if !write("retry: 2000\n" + refresh) {
		return
	}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if !write(": keepalive\n\n") {
				return
			}
		case <-changes:
			if !write(refresh) {
				return
			}
		}
	}
}
