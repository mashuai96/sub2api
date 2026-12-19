package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestJointOpsInvalidWindow(t *testing.T) {
	h := &OpsHandler{opsService: &service.OpsService{}}
	for _, value := range []string{"0", "168", "1.2", "bad"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/admin/ops/dashboard/gateway-health?hours="+value, nil)
		h.GetGatewayHealth(c)
		require.Equal(t, 400, w.Code)
	}
}
