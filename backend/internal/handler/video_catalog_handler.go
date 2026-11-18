package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *ModelPlazaHandler) VideoNavigation(c *gin.Context) {
	v,err:=h.settingService.GetVideoPortal(c.Request.Context());if err!=nil{response.ErrorFrom(c,err);return}
	c.Header("Cache-Control","private, no-store");response.Success(c,v)
}

func (h *ModelPlazaHandler) VideoDocs(c *gin.Context) {
	v,err:=h.settingService.GetVideoPortal(c.Request.Context());if err!=nil{response.ErrorFrom(c,err);return}
	if !v.DocsEnabled{response.NotFound(c,"Video documentation is disabled");return}
	h.Get(c)
}
