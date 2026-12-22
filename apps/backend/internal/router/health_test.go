package router_test

import (
	"encoding/json"
	"fmt"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog"
	"github.com/sriniously/go-boilerplate/internal/config"
	"github.com/sriniously/go-boilerplate/internal/handler"
	"github.com/sriniously/go-boilerplate/internal/router"
	fixture "github.com/sriniously/go-boilerplate/internal/testing"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

func check(t *testing.T, db *fixture.TestDB, ready bool) {
	log := zerolog.Nop()
	s := fixture.CreateTestServer(&log, db)
	s.Ready.Store(ready)
	r := router.NewRouter(s, handler.NewHandlers(s, nil), nil)
	raw, err := os.ReadFile("../../static/openapi.json")
	require.NoError(t, err)
	var spec struct {
		Paths map[string]map[string]struct{ Responses map[string]json.RawMessage }
	}
	require.NoError(t, json.Unmarshal(raw, &spec))
	for _, path := range []string{"/health/live", "/health/ready", "/status"} {
		for range 25 {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			status := "healthy"
			code := 200
			if !ready && path != "/health/live" {
				status = "unhealthy"
				code = 503
			}
			require.Equal(t, code, w.Code)
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, status, body["status"])
			require.NotContains(t, w.Body.String(), "error")
			if path == "/health/live" {
				require.Len(t, body, 1)
			} else {
				require.Len(t, body, 4)
				require.Contains(t, body, "checks")
			}
			require.Contains(t, spec.Paths[path]["get"].Responses, fmt.Sprint(code))
		}
	}
}
func TestStartup(t *testing.T) { check(t, &fixture.TestDB{Config: &config.Config{}}, false) }

func TestProbeCapacity(t *testing.T) {
	log := zerolog.Nop()
	s := fixture.CreateTestServer(&log, &fixture.TestDB{Config: &config.Config{}})
	s.Ready.Store(true)
	r := router.NewRouter(s, handler.NewHandlers(s, nil), nil)
	started := make(chan struct{}, 500)
	release := make(chan struct{})
	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(release)
	r.GET("/slow", func(c echo.Context) error { started <- struct{}{}; <-release; return c.NoContent(204) })
	for i := range 500 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "/slow", nil)
			req.RemoteAddr = fmt.Sprintf("10.0.%d.%d:80", i/250, i%250+1)
			r.ServeHTTP(httptest.NewRecorder(), req)
		}()
	}
	for range 500 {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("failed to fill admission")
		}
	}
	for path, code := range map[string]int{"/slow": 503, "/health/live": 200} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, code, w.Code)
	}
}
