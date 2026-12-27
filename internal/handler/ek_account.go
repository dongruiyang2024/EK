package handler

import (
	"strings"

	"github.com/Tencent/WeKnora/internal/ekgateway"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

func (*SystemHandler) EKAccount(c *gin.Context) {
	ctx := c.Request.Context()
	c.Header("Cache-Control", "no-store")
	if _, apiKey := types.TenantAPIKeyScopeFromContext(ctx); apiKey || !types.IsSystemAdminFromContext(ctx) {
		c.AbortWithStatus(403)
		return
	}
	if !types.EKStandardEnabled() {
		c.AbortWithStatus(404)
		return
	}
	data, err := ekgateway.Account(ctx, strings.HasSuffix(c.FullPath(), "/ek/calls"), c.Request.URL.Query())
	if err != nil {
		c.JSON(502, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(200, gin.H{"success": true, "data": data})
}
