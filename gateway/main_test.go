package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGatewayRoutesPublicRequestsAndRejectsPrivatePaths(t *testing.T) {
	backend := func(name string) *url.URL {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("X-Request-ID", r.Header.Get("X-Request-ID"))
			w.WriteHeader(http.StatusAccepted)
			_, _ = fmt.Fprintf(w, "%s %s %s %s", name, r.Method, r.URL.RequestURI(), body)
		}))
		t.Cleanup(server.Close)
		address, err := url.Parse(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		return address
	}
	handler := newGateway(backend("identity"), backend("community"), backend("timeline"), "")

	for _, tc := range []struct {
		method string
		path   string
		owner  string
	}{
		{"PATCH", "/api/v1/users/me", "identity"},
		{"POST", "/api/v1/assets", "identity"},
		{"GET", "/api/v1/users/me/stats", "identity"},
		{"GET", "/api/v1/users/some-id/stats", "identity"},
		{"GET", "/api/v1/users/suggestions", "community"},
		{"GET", "/api/v1/users/me/projects?limit=2", "community"},
		{"GET", "/api/v1/users/me/partners", "community"},
		{"POST", "/api/v1/discussions/example/collaboration-requests", "community"},
		{"GET", "/api/v1/dashboard/notifications", "community"},
		{"OPTIONS", "/api/v1/chats/groups/example/members", "community"},
		{"GET", "/api/v1/homepage/sections", "timeline"},
		{"GET", "/api/v1/feed", "timeline"},
		{"GET", "/internal/v1/users/example", ""},
		{"GET", "/api/v1/users/me/unknown", ""},
		{"GET", "/api/v1/projects/../unknown", ""},
		{"GET", "/api/v1/unknown", ""},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("payload"))
			req.Header.Set("X-Request-ID", "client-request-123")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)

			ids := response.Header().Values("X-Request-ID")
			if len(ids) != 1 || ids[0] != "client-request-123" {
				t.Fatalf("X-Request-ID = %v", ids)
			}
			if tc.owner == "" {
				if response.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want 404", response.Code)
				}
				return
			}
			want := fmt.Sprintf("%s %s %s payload", tc.owner, tc.method, tc.path)
			if response.Code != http.StatusAccepted || response.Body.String() != want {
				t.Fatalf("response = %d %q, want 202 %q", response.Code, response.Body.String(), want)
			}
		})
	}
}

func TestGatewayHealthWorksWithUnavailableUpstreams(t *testing.T) {
	unavailable := &url.URL{Scheme: "http", Host: "127.0.0.1:1"}
	handler := newGateway(unavailable, unavailable, unavailable, "")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK || response.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response = %d, request ID = %q", response.Code, response.Header().Get("X-Request-ID"))
	}
}

func TestGatewayUpstreamFailureProvidesScopedCORS(t *testing.T) {
	unavailable := &url.URL{Scheme: "http", Host: "127.0.0.1:1"}
	handler := newGateway(unavailable, unavailable, unavailable, "https://frontend.example")
	for _, origin := range []string{"https://frontend.example", "https://unlisted.example"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/feed", nil)
		req.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		var body struct {
			Error struct {
				Code      string `json:"code"`
				RequestID string `json:"request_id"`
			} `json:"error"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusBadGateway || body.Error.Code != "UPSTREAM_UNAVAILABLE" ||
			body.Error.RequestID == "" || body.Error.RequestID != response.Header().Get("X-Request-ID") {
			t.Fatalf("status = %d, error = %+v", response.Code, body.Error)
		}
		allowed := response.Header().Get("Access-Control-Allow-Origin")
		if (origin == "https://frontend.example" && allowed != origin) || (origin == "https://unlisted.example" && allowed != "") {
			t.Fatalf("Access-Control-Allow-Origin = %q for %s", allowed, origin)
		}
	}
}
