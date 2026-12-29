package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Persist a random development key outside the database. Deployments can inject
// a stable 32-byte key as 64 hex characters instead.
func webhookKey() ([]byte, error) {
	if k := os.Getenv("WEBHOOK_KEY"); k != "" {
		raw, err := hex.DecodeString(k)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("WEBHOOK_KEY must be 64 hex characters")
		}
		return raw, nil
	}
	if e := os.MkdirAll(".local", 0700); e != nil {
		return nil, e
	}
	path := ".local/webhook.key"
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(e, os.ErrExist) {
		return os.ReadFile(path)
	}
	if e != nil {
		return nil, e
	}
	raw := make([]byte, 32)
	rand.Read(raw)
	_, e = f.Write(raw)
	if err := f.Close(); err != nil {
		return nil, err
	}
	return raw, e
}

// A platform login is independent of every test phone and of the webhook encryption key.
func platformKey() (string, error) {
	key := strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_KEY"))
	if key == "" {
		if err := os.MkdirAll(".local", 0700); err != nil {
			return "", err
		}
		const path = ".local/platform-admin.key"
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if errors.Is(err, os.ErrExist) {
			raw, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			key = strings.TrimSpace(string(raw))
		} else if err != nil {
			return "", err
		} else {
			key = rand.Text() + rand.Text()
			_, err = f.WriteString(key + "\n")
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return "", err
			}
		}
	}
	if len(key) < 32 {
		return "", errors.New("PLATFORM_ADMIN_KEY must contain at least 32 characters")
	}
	return key, nil
}
