//go:build unit

package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestResponsesPreforwardTimingPhases(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name   string
		body   string
		status int
	}{
		{"success", `{"model":"gpt-5.4","stream":true,"input":"synthetic request"}`, http.StatusOK},
		{"invalid_json", `{"model":"gpt-5.4","input":`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &codexPageContextUpstream{}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream, service.Account{
				ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true,
				Credentials: map[string]any{"api_key": "synthetic"},
			})
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(tc.body))
			collector := requesttiming.New(time.Now(), int64(len(tc.body)))
			c.Request = c.Request.WithContext(requesttiming.With(c.Request.Context(), collector))
			c.Request.Body = collector.WrapBody(c.Request.Body)
			groupID := int64(3132)
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{
				ID: 99, GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformOpenAI},
				User: &service.User{ID: 100},
			})
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 100})
			h.Responses(c)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			var snapshot requesttiming.Snapshot
			collector.WhenFinished(func(s requesttiming.Snapshot) { snapshot = s })
			collector.Finish(w.Code, false)
			require.Equal(t, int64(len(tc.body)), snapshot.BodyBytes)
			require.True(t, snapshot.BodyComplete)
			byName := make(map[string]requesttiming.Span)
			for _, span := range snapshot.Spans {
				byName[span.Name] = span
				require.GreaterOrEqual(t, span.EndMS, span.StartMS)
			}
			names := []string{"handler_body_read", "handler_parse"}
			if tc.status == http.StatusOK {
				names = append(names, "handler_normalize", "handler_identity_security", "handler_route_validation",
					"handler_user_admission", "handler_billing", "handler_session_pricing", "handler_account_select",
					"handler_account_admission", "handler_rpm_admission", "handler_attempt_rewrite")
				require.NotEmpty(t, upstream.body)
			} else {
				require.Empty(t, upstream.body)
			}
			last := 0.0
			for _, name := range names {
				require.Contains(t, byName, name)
				require.GreaterOrEqual(t, byName[name].StartMS, last, name)
				last = byName[name].EndMS
			}
			if tc.status == http.StatusOK {
				require.LessOrEqual(t, last, byName["forward_admission"].StartMS)
			}
		})
	}
}
