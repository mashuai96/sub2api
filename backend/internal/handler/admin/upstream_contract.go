package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/upstreamcontract"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) contractManager(c *gin.Context) *upstreamcontract.Manager {
	if h.settingService == nil || h.settingService.UpstreamContract == nil {
		response.Error(c, 503, "Upstream response policy unavailable")
		return nil
	}
	return h.settingService.UpstreamContract
}
func (h *SettingHandler) GetUpstreamContract(c *gin.Context) {
	m := h.contractManager(c)
	if m == nil {
		return
	}
	value, err := m.Get(c.Request.Context())
	if err != nil {
		response.Error(c, 503, "Unable to read upstream response policy")
		return
	}
	response.Success(c, value)
}
func (h *SettingHandler) SaveUpstreamContract(c *gin.Context) {
	m := h.contractManager(c)
	if m == nil {
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32768))
	decoder.DisallowUnknownFields()
	var value upstreamcontract.Settings
	if decoder.Decode(&value) != nil || decoder.Decode(new(any)) != io.EOF {
		response.BadRequest(c, "Invalid upstream response policy")
		return
	}
	if err := h.settingService.ValidateUpstreamContractGroups(c.Request.Context(), value); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	saved, err := m.Save(c.Request.Context(), value)
	if err != nil {
		response.Error(c, 503, "Unable to save upstream response policy")
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"enabled": saved.Enabled, "all_groups": saved.Scope == "all", "group_count": len(saved.GroupIDs)})
	response.Success(c, saved)
}
func (h *SettingHandler) UpstreamContractEvents(c *gin.Context) {
	m := h.contractManager(c)
	if m == nil {
		return
	}
	q, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		response.BadRequest(c, "Invalid filters")
		return
	}
	for key, values := range q {
		if len(values) != 1 || values[0] == "" {
			response.BadRequest(c, "Filters must have one non-empty value")
			return
		}
		switch key {
		case "start", "end", "group_id", "kind", "page", "page_size":
		default:
			response.BadRequest(c, "Unknown event filter")
			return
		}
	}
	end := time.Now().UTC()
	start := end.Add(-24 * time.Hour)
	if q.Get("end") != "" {
		end, err = time.Parse(time.RFC3339, q.Get("end"))
		if err != nil {
			response.BadRequest(c, "Invalid end time")
			return
		}
		start = end.Add(-24 * time.Hour)
	}
	if q.Get("start") != "" {
		start, err = time.Parse(time.RFC3339, q.Get("start"))
		if err != nil {
			response.BadRequest(c, "Invalid start time")
			return
		}
	}
	f := upstreamcontract.Filter{Start: start, End: end, Kind: q.Get("kind"), Page: 1, PageSize: 20}
	if q.Get("group_id") != "" {
		f.GroupID, err = strconv.ParseInt(q.Get("group_id"), 10, 64)
		if err != nil {
			response.BadRequest(c, "Invalid group ID")
			return
		}
	}
	for key, target := range map[string]*int{"page": &f.Page, "page_size": &f.PageSize} {
		if q.Get(key) != "" {
			*target, err = strconv.Atoi(q.Get(key))
			if err != nil {
				response.BadRequest(c, "Invalid pagination")
				return
			}
		}
	}
	if err = f.Validate(); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	data, err := m.List(c.Request.Context(), f)
	if err != nil {
		response.Error(c, 503, "Unable to read upstream response events")
		return
	}
	response.Success(c, data)
}
