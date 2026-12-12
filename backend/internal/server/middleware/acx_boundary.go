package middleware

import (
	"github.com/gin-gonic/gin"
	"strings"
)

// Client input must not choose an internal deadline or checkpoint namespace.
func StripExternalACXHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		for k := range c.Request.Header {
			if strings.HasPrefix(strings.ToLower(k), "x-acx-") {
				delete(c.Request.Header, k)
			}
		}
		c.Next()
	}
}
