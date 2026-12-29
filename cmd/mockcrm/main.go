// Local stand-in for an HTTP consumer. Remembers delivery IDs for this process.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

func main() {
	key := os.Getenv("CRM_KEY")
	if key == "" {
		key = "local-demo"
	}
	addr := os.Getenv("CRM_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8098"
	}
	var seen sync.Map
	http.HandleFunc("POST /events", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			return
		}
		var v struct {
			EventID, Type string
			Data          json.RawMessage
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&v) != nil || v.EventID == "" || v.EventID != r.Header.Get("Idempotency-Key") {
			w.WriteHeader(400)
			return
		}
		if _, exists := seen.LoadOrStore(v.EventID, true); !exists {
			log.Printf("%s %s %s", v.EventID, v.Type, v.Data)
		}
		if v.Type == "webhook.test" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "message": "Тестовое событие принято", "eventId": v.EventID})
			return
		}
		w.WriteHeader(204)
	})
	log.Fatal((&http.Server{Addr: addr, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
}
