package servicebus

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTransmitSendsEventAndServiceToken(t *testing.T) {
	event := Event{ID: 9, Kind: "profile.changed.v1", AggregateKey: "alice", Payload: json.RawMessage(`{"id":"alice"}`)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/internal/v1/events" {
			t.Errorf("got %s %s", req.Method, req.URL.Path)
		}
		if req.Header.Get("Authorization") != "Bearer service-token" {
			t.Error("missing service credential")
		}
		var got Event
		if err := json.NewDecoder(req.Body).Decode(&got); err != nil || got.ID != event.ID || got.Kind != event.Kind || got.AggregateKey != event.AggregateKey {
			t.Errorf("event round trip failed: %v %v", got, err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	if err := transmit(context.Background(), deliveryClient(), server.URL, "service-token", event); err != nil {
		t.Fatal(err)
	}
}

func TestTransmitDoesNotFollowRedirect(t *testing.T) {
	var targetCalled atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetCalled.Store(true)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	err := transmit(context.Background(), deliveryClient(), redirect.URL, "service-token", Event{ID: 1})
	if err == nil || targetCalled.Load() {
		t.Fatal("redirect must be treated as delivery failure")
	}
}
