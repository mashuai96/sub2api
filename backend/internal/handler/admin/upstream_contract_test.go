package admin

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/upstreamcontract"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type contractGroupReader struct{}

type contractSettingRepo struct{ *settingHandlerRepoStub }

func (r *contractSettingRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

func (contractGroupReader) GetByID(_ context.Context, id int64) (*service.Group, error) {
	if id == 7 {
		return &service.Group{ID: 7, Name: "CCmax"}, nil
	}
	return nil, service.ErrGroupNotFound
}

func TestContractAdminSaveAndStrictValidation(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	h.settingService = service.NewSettingService(&contractSettingRepo{repo}, nil)
	h.settingService.ConfigureUpstreamContract(nil)
	h.settingService.SetDefaultSubscriptionGroupReader(contractGroupReader{})
	call := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(r)
		c.Request = httptest.NewRequest("PUT", "/api/v1/admin/settings/upstream-response-policy", strings.NewReader(body))
		h.SaveUpstreamContract(c)
		return r
	}
	valid := `{"enabled":true,"scope":"selected","group_ids":[7],"guidance":true,"monitor":true}`
	r := call(valid)
	require.Equal(t, 200, r.Code, r.Body.String())
	require.Contains(t, repo.values[upstreamcontract.SettingKey], `"group_ids":[7]`)
	for _, bad := range []string{`{"enabled":true,"scope":"selected","group_ids":[]}`, `{"enabled":true,"scope":"selected","group_ids":[8]}`, `{"enabled":true,"scope":"all","unknown":true}`, valid + ` {}`, `{"enabled":true,"scope":"all","group_ids":[7,7]}`} {
		r = call(bad)
		require.Equal(t, 400, r.Code, r.Body.String())
		require.Contains(t, repo.values[upstreamcontract.SettingKey], `"group_ids":[7]`)
	}
	r = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(r)
	c.Request = httptest.NewRequest("GET", "/", nil)
	h.GetUpstreamContract(c)
	require.Equal(t, 200, r.Code)
	require.Contains(t, r.Body.String(), `"group_ids":[7]`)
}
func TestContractAdminEventFilterValidationAndStoreFailure(t *testing.T) {
	h, _ := newStepUpSwitchTestHandler(t, map[string]string{})
	h.settingService.ConfigureUpstreamContract(nil)
	for _, query := range []string{"?group_id=-1", "?group_id=1&group_id=2", "?start=no", "?page=0", "?page_size=200", "?kind=unknown", "?key=secret", "?kind="} {
		r := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(r)
		c.Request = httptest.NewRequest("GET", "/events"+query, nil)
		h.UpstreamContractEvents(c)
		require.Equal(t, 400, r.Code, r.Body.String())
	}
	r := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(r)
	c.Request = httptest.NewRequest("GET", "/events", nil)
	h.UpstreamContractEvents(c)
	require.Equal(t, 503, r.Code)
}

func TestContractAdminCanDisableOrSelectAllWithDeletedSavedGroup(t *testing.T) {
	for _, body := range []string{
		`{"enabled":false,"scope":"selected","group_ids":[8],"guidance":true,"monitor":true}`,
		`{"enabled":true,"scope":"all","group_ids":[8],"guidance":true,"monitor":true}`,
	} {
		t.Run(body, func(t *testing.T) {
			h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
			h.settingService = service.NewSettingService(&contractSettingRepo{repo}, nil)
			h.settingService.ConfigureUpstreamContract(nil)
			h.settingService.SetDefaultSubscriptionGroupReader(contractGroupReader{})
			r := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(r)
			c.Request = httptest.NewRequest("PUT", "/api/v1/admin/settings/upstream-response-policy", strings.NewReader(body))
			h.SaveUpstreamContract(c)
			require.Equal(t, 200, r.Code, r.Body.String())
			require.Contains(t, repo.values[upstreamcontract.SettingKey], `"group_ids":[8]`)
		})
	}
}
