package main

import (
	"crypto/rand"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

const requestIDHeader = "X-Request-ID"

func main() {
	gateway := newGateway(
		upstream("IDENTITY_BASE_URL"), upstream("COMMUNITY_BASE_URL"), upstream("TIMELINE_BASE_URL"),
		os.Getenv("CORS_ALLOWED_ORIGINS"),
	)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           gateway,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("gateway listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func upstream(name string) *url.URL {
	address, err := url.Parse(os.Getenv(name))
	if err != nil || address.Hostname() == "" || (address.Scheme != "http" && address.Scheme != "https") ||
		address.User != nil || address.RawQuery != "" || address.ForceQuery || address.Fragment != "" ||
		(address.Path != "" && address.Path != "/") {
		log.Fatalf("%s must be an HTTP(S) origin", name)
	}
	if os.Getenv("ENV") == "production" && address.Scheme != "https" {
		log.Fatalf("%s must use HTTPS in production", name)
	}
	return address
}

func reverseProxy(target *url.URL, transport http.RoundTripper, allowedOrigins []string) http.Handler {
	return &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			p.SetXForwarded()
			p.Out.Header.Set(requestIDHeader, p.In.Header.Get(requestIDHeader))
		},
		ModifyResponse: func(response *http.Response) error {
			response.Header.Del(requestIDHeader)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			requestID := r.Header.Get(requestIDHeader)
			log.Printf("gateway upstream error: request_id=%q target=%q: %v", requestID, target.Host, err)
			w.Header().Add("Vary", "Origin")
			origin := r.Header.Get("Origin")
			if origin != "" && (slices.Contains(allowedOrigins, origin) || slices.Contains(allowedOrigins, "*")) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]map[string]string{
				"error": {
					"code":       "UPSTREAM_UNAVAILABLE",
					"message":    "Service temporarily unavailable",
					"request_id": requestID,
					"timestamp":  time.Now().UTC().Format(time.RFC3339),
				},
			})
		},
	}
}

func newGateway(identity, community, timeline *url.URL, corsOrigins string) http.Handler {
	type route struct {
		segments []string
		proxy    http.Handler
	}
	literals := make(map[string]http.Handler)
	patterns := make(map[string][]route)
	allowedOrigins := strings.Split(corsOrigins, ",")
	for i, origin := range allowedOrigins {
		allowedOrigins[i] = strings.TrimSpace(origin)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	register := func(target *url.URL, paths ...string) {
		proxy := reverseProxy(target, transport, allowedOrigins)
		for _, endpoint := range paths {
			if !strings.Contains(endpoint, "{") {
				literals[endpoint] = proxy
				continue
			}
			segments := strings.Split(strings.TrimPrefix(endpoint, "/"), "/")
			patterns[segments[0]] = append(patterns[segments[0]], route{segments, proxy})
		}
	}

	// Match only public API paths. The owner enforces allowed methods and handles CORS.
	register(identity,
		"/auth/register", "/auth/login", "/auth/refresh", "/auth/forgot-password", "/auth/reset-password",
		"/auth/verify-email", "/auth/resend-verification-email", "/auth/resend-verification", "/auth/logout", "/auth/me",
		"/assets", "/users", "/users/search", "/users/{id}", "/users/{id}/stats", "/users/{id}/followers",
		"/users/{id}/following", "/users/{id}/follow", "/users/me", "/users/me/stats", "/users/me/followers",
		"/users/me/following", "/users/me/avatar", "/users/me/skills", "/users/me/skills/{id}",
		"/profile", "/profile/interests", "/topics", "/topics/suggestions", "/expertise", "/expertise/search",
		"/skills/search", "/skills", "/skills/users/{id}", "/institutions", "/institutions/search",
		"/organizations", "/organizations/search", "/companies", "/companies/search", "/locations/search",
		"/locations/provinces", "/locations/cities", "/industries", "/industries/search", "/knowledge", "/knowledge/search",
	)
	register(community,
		"/users/me/projects", "/users/me/partners", "/users/suggestions",
		"/discussions", "/discussions/{id}", "/discussions/{id}/replies", "/discussions/{id}/replies/{replyId}",
		"/discussions/{id}/collaboration", "/discussions/{id}/collaboration-requests", "/discussions/{id}/votes", "/discussions/{id}/upvote",
		"/projects", "/projects/{id}", "/projects/{id}/members", "/projects/{id}/applications", "/projects/{id}/applications/{applicationId}",
		"/projects/{id}/milestones", "/projects/{id}/milestones/{milestoneId}",
		"/collaborations", "/collaborations/from-discussion", "/collaborations/invite", "/collaborations/{id}/members",
		"/collaborations/requests", "/collaborations/requests/{id}", "/collaborations/requests/{id}/approve", "/collaborations/requests/{id}/reject",
		"/collaboration-requests/{id}/approve", "/collaboration-requests/{id}/reject", "/connections", "/partners", "/connections/{id}",
		"/connections/requests", "/connections/requests/{id}", "/connections/requests/{id}/accept", "/connections/requests/{id}/reject",
		"/conversations", "/conversations/direct", "/conversations/{id}", "/conversations/{id}/messages",
		"/conversations/{id}/attachments", "/conversations/{id}/read", "/conversations/messages/{id}",
		"/chat/contacts", "/chat/contacts/{id}/read", "/chat/{id}/read", "/chat/start", "/chat/contacts/{id}/messages",
		"/chat/contacts/{id}/attachments", "/chat/messages/{id}", "/chats/groups", "/chats/groups/{id}",
		"/chats/groups/{id}/messages", "/chats/groups/{id}/attachments", "/chats/groups/{id}/members",
		"/chats/groups/{id}/members/{memberId}", "/chats/groups/{id}/members/{memberId}/role", "/chats/groups/{id}/leave", "/chats/messages/{id}",
		"/notifications", "/notifications/{id}", "/notifications/{id}/read", "/notifications/read-all", "/notifications/unread-count",
		"/dashboard", "/dashboard/summary", "/dashboard/ongoing-projects", "/dashboard/notifications",
	)
	register(timeline,
		"/feed", "/publications/feed", "/publications/{id}", "/publications/{id}/save",
		"/homepage/hero", "/homepage/sections", "/homepage/testimonials",
	)

	health := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"gateway"}`))
	})
	local := map[string]http.Handler{
		"/":        legacyStatus("Nalakarsa Backend API Server"),
		"/health":  legacyStatus("Server is healthy"),
		"/healthz": health,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get(requestIDHeader)
		if requestID == "" {
			requestID = "req_" + rand.Text()
			r.Header.Set(requestIDHeader, requestID)
		}
		w.Header().Set(requestIDHeader, requestID)

		// Pass legacy trailing-slash redirects through to the owner. Reject ambiguous paths at the edge.
		matchPath := strings.TrimSuffix(r.URL.Path, "/")
		if matchPath == "" {
			matchPath = "/"
		}
		if path.Clean(matchPath) != matchPath || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") {
			http.NotFound(w, r)
			return
		}
		if handler := local[r.URL.Path]; handler != nil && r.Method == http.MethodGet {
			handler.ServeHTTP(w, r)
			return
		}
		endpoint, ok := strings.CutPrefix(matchPath, "/api/v1/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		if handler := literals["/"+endpoint]; handler != nil {
			handler.ServeHTTP(w, r)
			return
		}
		segments := strings.Split(endpoint, "/")
		for _, candidate := range patterns[segments[0]] {
			if matches(candidate.segments, segments) {
				candidate.proxy.ServeHTTP(w, r)
				return
			}
		}
		http.NotFound(w, r)
	})
}

func matches(pattern, segments []string) bool {
	if len(pattern) != len(segments) {
		return false
	}
	for i, segment := range pattern {
		if segment[0] != '{' && segment != segments[i] {
			return false
		}
	}
	return true
}

func legacyStatus(message string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]string{
				"status":  "healthy",
				"service": "Nalakarsa Backend API Server",
				"version": "1.0.0",
			},
			"message":    message,
			"timestamp":  time.Now().UTC().Format(time.RFC3339),
			"request_id": r.Header.Get(requestIDHeader),
		})
	}
}
