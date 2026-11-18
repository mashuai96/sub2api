package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestExtractionKeyPinUpdateValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, path, body string
		subject          bool
		status           int
	}{
		{"missing actor", "11", `{"generation":1,"minutes":60,"reason":"reviewed"}`, false, 403},
		{"invalid key", "bad", `{"generation":1,"minutes":60,"reason":"reviewed"}`, true, 400},
		{"invalid duration", "11", `{"generation":1,"minutes":43201,"reason":"reviewed"}`, true, 400},
		{"blank reason", "11", `{"generation":1,"minutes":60,"reason":"   "}`, true, 400},
		{"fractional duration", "11", `{"generation":1,"minutes":1.5,"reason":"reviewed"}`, true, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			r := gin.New()
			admin := r.Group("/admin")
			if tc.subject {
				admin.Use(func(c *gin.Context) {
					c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
					c.Next()
				})
			}
			registerExtractionRiskRoutes(admin, &service.SettingService{ExtractionRisk: extractionrisk.New(db, nil)})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/admin/extraction-risk/keys/"+tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestExtractionKeyPinUpdateHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	now := time.Now().UTC()
	action, _ := json.Marshal(extractionrisk.Action{ID: "key:11:1", Kind: "pin", APIKeyID: 11, TargetAccountID: 9, StartedAt: now, ExpiresAt: now.Add(time.Hour)})
	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(int64(11)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .* FROM extraction_risk_keys").WithArgs(int64(11)).WillReturnRows(sqlmock.NewRows([]string{"user_id", "generation", "action", "evidence", "candidate_at", "evaluated_at", "released_until", "updated_at"}).AddRow(2, 1, action, []byte(`{}`), nil, nil, nil, now))
	mock.ExpectExec("UPDATE extraction_risk_keys").WithArgs(int64(11), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO extraction_risk_events").WithArgs(int64(2), int64(1), "pin_extended", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	r := gin.New()
	admin := r.Group("/admin")
	admin.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Next()
	})
	registerExtractionRiskRoutes(admin, &service.SettingService{ExtractionRisk: extractionrisk.New(db, nil)})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/admin/extraction-risk/keys/11", strings.NewReader(`{"generation":1,"minutes":45,"reason":"Reviewed workload"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"updated":true`)
	require.NoError(t, mock.ExpectationsWereMet())
}
