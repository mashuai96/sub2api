package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrationStandbyDefaultAndInvalidConfiguration(t *testing.T) {
	for raw, want := range map[string]bool{"": false, "false": false, "0": false, "true": true, "1": true, " true ": true} {
		got, err := parseMigrationStandby(raw)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	_, err := parseMigrationStandby("tru")
	require.Error(t, err, "invalid operator input must not start the full application")
}

func TestMigrationStandbyBlocksAllBusinessRoutes(t *testing.T) {
	served := 0
	h := migrationStandbyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { served++; w.WriteHeader(200) }))
	for _, method := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT"} {
		for _, route := range []string{"/v1/responses", "/v1/chat/completions", "/responses", "/v1/videos", "/api/v1/admin/users",
			"/api/v1/payments/webhook", "/api/v1/auth/login", "/setup", "/assets/../api/v1/users", "/readyz"} {
			r := httptest.NewRequest(method, route, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			require.Equal(t, 503, w.Code, method+" "+route)
			require.Contains(t, w.Body.String(), "migration_standby")
		}
	}
	require.Zero(t, served)
	for _, route := range []string{"/", "/login", "/index.html", "/assets/app.js", "/favicon.ico", "/logo.svg"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", route, nil))
		require.Equal(t, 200, w.Code)
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", route, nil))
		require.Equal(t, 503, w.Code)
	}
	require.Equal(t, 6, served)
	for _, route := range []string{"/health", "/healthz", "/"} {
		r := httptest.NewRequest("GET", route, nil)
		r.Header.Set("Upgrade", "websocket")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.Equal(t, 503, w.Code)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"business_ready":false`)
	require.Contains(t, w.Body.String(), `"workers_started":false`)
}

func TestMigrationStandbyPrecedesSetupAndApplicationConstruction(t *testing.T) {
	body, err := os.ReadFile("main.go")
	require.NoError(t, err)
	source := string(body)
	gate := strings.Index(source, "if standby {")
	require.Positive(t, gate)
	for _, marker := range []string{"if *setupMode {", "setup.NeedsSetup() {", "runMainServer()"} {
		require.Greater(t, strings.Index(source, marker), gate, marker)
	}
	end := strings.Index(source[gate:], "// CLI setup mode")
	require.Positive(t, end)
	require.Contains(t, source[gate:gate+end], "return")
}
