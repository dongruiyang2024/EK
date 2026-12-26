package handler

import (
	"errors"
	"net/http"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/application/repository"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/gin-gonic/gin"
)

func (h *KnowledgeBaseHandler) GetKBPolicy(c *gin.Context) {
	policy, err := h.policies.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		policyError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"success": true, "data": policy})
}

func (h *KnowledgeBaseHandler) UpdateKBPolicy(c *gin.Context) {
	var change repository.KBPolicyUpdate
	if err := c.ShouldBindJSON(&change); err != nil {
		c.Error(apperrors.NewBadRequestError("权限参数无效"))
		return
	}
	if err := h.policies.Update(c.Request.Context(), c.Param("id"), change); err != nil {
		policyError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func policyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, access.ErrForbidden):
		c.Error(apperrors.NewForbiddenError("无权管理该知识库"))
	case errors.Is(err, access.ErrInvalidRule):
		c.Error(apperrors.NewBadRequestError("权限组合无效"))
	case errors.Is(err, access.ErrStaleRule):
		c.Error(apperrors.NewConflictError("权限已变更，请重新加载"))
	default:
		logger.Errorf(c.Request.Context(), "KB permission operation failed: %v", err)
		c.Error(apperrors.NewInternalServerError("知识库权限操作失败"))
	}
}
