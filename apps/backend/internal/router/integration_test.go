//go:build integration

package router_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/harmansingh16/mrs/internal/handler"
	"github.com/harmansingh16/mrs/internal/router"
	"github.com/harmansingh16/mrs/internal/service"
	fixture "github.com/harmansingh16/mrs/internal/testing"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestPostgres(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	check(t, db, true)

	specFile, err := os.ReadFile("../../static/openapi.json")
	require.NoError(t, err)
	var spec struct {
		Paths map[string]map[string]struct {
			Responses map[string]json.RawMessage
		}
	}
	require.NoError(t, json.Unmarshal(specFile, &spec))
	log := zerolog.Nop()
	s := fixture.CreateTestServer(&log, db)
	s.Ready.Store(true)
	s.Config.Integration.RazorpayWebhookSecret = "webhook-test-fixture"
	services, err := service.NewServices(s, nil)
	require.NoError(t, err)
	r := router.NewRouter(s, handler.NewHandlers(s, services), services)
	for _, test := range []struct {
		url, specPath, statusKey string
		status                   int
	}{
		{"/api/v1/movies?title=%25_", "/api/v1/movies", "200", 200},
		{"/api/v1/cinemas", "/api/v1/cinemas", "200", 200},
		{"/api/v1/shows?limit=1&offset=2&min_seats=0&max_price=0", "/api/v1/shows", "200", 200},
		{"/api/v1/shows?limit=101", "/api/v1/shows", "422", 422},
		{"/api/v1/shows?date=2026-02-30", "/api/v1/shows", "422", 422},
		{"/api/v1/shows?sort=unknown", "/api/v1/shows", "422", 422},
		{"/api/v1/shows/1/seats", "/api/v1/shows/{id}/seats", "404", 404},
		{"/api/v1/shows/0/seats", "/api/v1/shows/{id}/seats", "422", 422},
	} {
		t.Run(test.url, func(t *testing.T) {
			require.Contains(t, spec.Paths[test.specPath]["get"].Responses, test.statusKey)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, test.url, nil))
			require.Equal(t, test.status, w.Code, w.Body.String())
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			if test.status == http.StatusOK {
				require.Equal(t, []any{}, body["items"])
				page, ok := body["pagination"].(map[string]any)
				require.True(t, ok)
				require.Contains(t, page, "limit")
				require.Contains(t, page, "offset")
				require.Equal(t, false, page["has_more"])
			} else {
				require.EqualValues(t, float64(test.status), body["status"])
				require.NotEmpty(t, body["code"])
				require.NotEmpty(t, body["request_id"])
				require.NotEmpty(t, body["message"])
			}
		})
	}
	t.Run("upcoming tickets authorization and policy", func(t *testing.T) {
		const path = "/api/v1/bookings/upcoming"
		responses := spec.Paths[path]["get"].Responses
		for _, status := range []string{"200", "401", "422", "503"} {
			require.Contains(t, responses, status)
		}
		request := func(router http.Handler, subject, query string, status int) map[string]any {
			t.Helper()
			req := httptest.NewRequest(http.MethodGet, path+query, nil)
			req.RemoteAddr = "192.0.2.100:1000"
			if subject != "" {
				req = req.WithContext(clerk.ContextWithSessionClaims(req.Context(), &clerk.SessionClaims{
					RegisteredClaims: clerk.RegisteredClaims{Subject: subject},
				}))
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Equal(t, status, w.Code, w.Body.String())
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			return body
		}
		unauthorized := request(r, "", "", http.StatusUnauthorized)
		require.Equal(t, float64(401), unauthorized["status"])
		require.NotEmpty(t, unauthorized["request_id"])
		require.Equal(t, "ADMISSION_UNAVAILABLE", request(r, "preview", "", http.StatusServiceUnavailable)["code"])
		_, err := db.Pool.Exec(context.Background(), "INSERT INTO users(clerk_id,display_name,profile_time) VALUES('preview','Preview',1)")
		require.NoError(t, err)
		s.Config.Integration.AdmissionBeforeMinutes = 30
		s.Config.Integration.AdmissionAfterMinutes = 15
		configured, err := service.NewServices(s, nil)
		require.NoError(t, err)
		configuredRouter := router.NewRouter(s, handler.NewHandlers(s, configured), configured)
		body := request(configuredRouter, "preview", "?limit=2", http.StatusOK)
		require.Equal(t, []any{}, body["items"])
		require.NotEmpty(t, body["server_time"])
		require.Equal(t, float64(422), request(configuredRouter, "preview", "?limit=101", http.StatusUnprocessableEntity)["status"])
	})

	t.Run("signed Razorpay inbox", func(t *testing.T) {
		const path = "/api/v1/webhooks/razorpay"
		require.Contains(t, spec.Paths[path]["post"].Responses, "200")
		raw := []byte(` {"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_fixture","order_id":"order_fixture","amount":90000,"currency":"INR","status":"captured","captured":true,"email":"private@fixture.invalid"}}}} `)
		mac := hmac.New(sha256.New, []byte(s.Config.Integration.RazorpayWebhookSecret))
		_, err := mac.Write(raw)
		require.NoError(t, err)
		signed := hex.EncodeToString(mac.Sum(nil))
		ctx := context.Background()
		var eventCount, jobCount int
		for _, signature := range []string{"00", signed, signed} {
			req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
			req.Header.Set("X-Razorpay-Event-Id", "event_fixture")
			req.Header.Set("X-Razorpay-Signature", signature)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			expected := http.StatusOK
			if signature == "00" {
				expected = http.StatusUnauthorized
			}
			require.Equal(t, expected, w.Code, w.Body.String())
			require.NoError(t, db.Pool.QueryRow(ctx, `SELECT count(*) FROM webhook_events WHERE provider='razorpay'`).Scan(&eventCount))
			if expected == http.StatusUnauthorized {
				require.Zero(t, eventCount)
			} else {
				require.Equal(t, 1, eventCount)
			}
		}
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT count(*) FROM background_jobs j JOIN webhook_events w
   ON w.id=(j.reference->>'id')::bigint WHERE j.kind='payment_webhook' AND w.event_id='event_fixture'
   AND w.processed_at IS NULL AND w.payload::text NOT LIKE '%private@fixture.invalid%'`).Scan(&jobCount))
		require.Equal(t, 1, jobCount)
	})

	t.Run("protected routes require a Clerk session", func(t *testing.T) {
		for i, route := range []struct {
			method   string
			path     string
			contract string
		}{
			{http.MethodPost, "/api/v1/reservations", "/api/v1/reservations"},
			{http.MethodGet, "/api/v1/reservations?show_id=1", "/api/v1/reservations"},
			{http.MethodPost, "/api/v1/reservations/1/payments", "/api/v1/reservations/{id}/payments"},
			{http.MethodGet, "/api/v1/reservations/1/status", "/api/v1/reservations/{id}/status"},
			{http.MethodGet, "/api/v1/bookings", "/api/v1/bookings"},
			{http.MethodGet, "/api/v1/bookings/1/ticket", "/api/v1/bookings/{id}/ticket"},
			{http.MethodPost, "/api/v1/bookings/1/cancel", "/api/v1/bookings/{id}/cancel"},
			{http.MethodPost, "/api/v1/tickets/redeem", "/api/v1/tickets/redeem"},
			{http.MethodPost, "/api/v1/shows/1/cancel", "/api/v1/shows/{id}/cancel"},
			{http.MethodGet, "/api/v1/shows/1/cancellation-status", "/api/v1/shows/{id}/cancellation-status"},
			{http.MethodGet, "/api/v1/admin/movies/tmdb/1", "/api/v1/admin/movies/tmdb/{id}"},
			{http.MethodPost, "/api/v1/admin/movies/import", "/api/v1/admin/movies/import"},
			{http.MethodGet, "/api/v1/admin/owners", "/api/v1/admin/owners"},
			{http.MethodGet, "/api/v1/account/owner-application", "/api/v1/account/owner-application"},
			{http.MethodPost, "/api/v1/account/owner-application", "/api/v1/account/owner-application"},
			{http.MethodGet, "/api/v1/admin/owner-applications", "/api/v1/admin/owner-applications"},
			{http.MethodPost, "/api/v1/admin/owner-applications/1/review", "/api/v1/admin/owner-applications/{id}/review"},
			{http.MethodPost, "/api/v1/admin/cinemas", "/api/v1/admin/cinemas"},
			{http.MethodGet, "/api/v1/owner/cinemas", "/api/v1/owner/cinemas"},
			{http.MethodPost, "/api/v1/owner/cinemas/1/screens", "/api/v1/owner/cinemas/{id}/screens"},
			{http.MethodPost, "/api/v1/owner/screens/1/layouts", "/api/v1/owner/screens/{id}/layouts"},
			{http.MethodPost, "/api/v1/owner/screens/1/shows", "/api/v1/owner/screens/{id}/shows"},
		} {
			require.Contains(t, spec.Paths[route.contract][strings.ToLower(route.method)].Responses, "401")
			req := httptest.NewRequest(route.method, route.path, nil)
			req.RemoteAddr = fmt.Sprintf("192.0.2.%d:1000", i+1)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusUnauthorized, w.Code, "%s %s: %s", route.method, route.path, w.Body)
		}
	})
}
