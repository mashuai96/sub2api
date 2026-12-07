package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestChannelControlDisabledByDefault(t *testing.T) {
	t.Setenv("CHANNEL_MANAGER_CONTROL_ENABLED", "")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/channel-manager/commands", nil)
	h := &AccountHandler{}
	_, _, ok := h.channelManager(c, true)
	require.False(t, ok)
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "CHANNEL_CONTROL_DISABLED")
}
