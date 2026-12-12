package servicebus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
)

type pendingEvent struct {
	ID           int64
	Kind         string
	AggregateKey string
	Payload      []byte
	Attempts     int
}

type Destination struct {
	URL   string
	Token string
}

// Start runs one delivery loop per destination, so a failing receiver does not
// delay work for another destination. Each event is safe to deliver repeatedly.
func Start(ctx context.Context, db *gorm.DB, destinations map[string]Destination) {
	client := deliveryClient()
	for name, destination := range destinations {
		go deliver(ctx, db, client, name, destination.URL, destination.Token)
	}
}

func deliveryClient() *http.Client {
	return &http.Client{
		Timeout: 2 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func deliver(ctx context.Context, db *gorm.DB, client *http.Client, destination, address, token string) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		processed, err := deliverNext(ctx, db, client, destination, address, token)
		if err != nil && ctx.Err() == nil {
			log.Printf("outbox poll failed destination=%s: %v", destination, err)
		}
		if err == nil && processed {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func deliverNext(ctx context.Context, db *gorm.DB, client *http.Client, destination, address, token string) (bool, error) {
	processed := false
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pending pendingEvent
		result := tx.Raw(`
			SELECT id, kind, aggregate_key, payload, attempts FROM service_outbox
			WHERE destination = ? AND delivered_at IS NULL AND next_attempt_at <= now()
			ORDER BY next_attempt_at, id LIMIT 1 FOR UPDATE SKIP LOCKED
		`, destination).Scan(&pending)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		processed = true
		event := Event{ID: pending.ID, Kind: pending.Kind, AggregateKey: pending.AggregateKey, Payload: pending.Payload}
		if err := transmit(ctx, client, address, token, event); err != nil {
			attempts := pending.Attempts + 1
			delay := min(1<<min(attempts-1, 6), 60)
			if attempts == 1 || attempts%10 == 0 {
				log.Printf("outbox delivery failed destination=%s kind=%s id=%d attempt=%d: %v", destination, event.Kind, event.ID, attempts, err)
			}
			return tx.Exec(`
				UPDATE service_outbox SET attempts = ?, next_attempt_at = now() + ? * interval '1 second' WHERE id = ?
			`, attempts, delay, event.ID).Error
		}
		return tx.Exec("UPDATE service_outbox SET delivered_at = now() WHERE id = ?", event.ID).Error
	})
	return processed, err
}

func transmit(ctx context.Context, client *http.Client, address, token string, event Event) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(address, "/")+eventPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("receiver returned HTTP %d", response.StatusCode)
	}
	return nil
}
