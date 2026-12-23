//go:build integration

package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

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
}
