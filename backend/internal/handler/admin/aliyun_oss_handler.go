package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// AliyunOSSHandler 管理全局统一的阿里云 OSS 配置与连通性测试。
type AliyunOSSHandler struct {
	service *service.AliyunOSSService
}

func NewAliyunOSSHandler(ossService *service.AliyunOSSService) *AliyunOSSHandler {
	return &AliyunOSSHandler{service: ossService}
}

func (h *AliyunOSSHandler) GetSettings(c *gin.Context) {
	settings, err := h.service.GetSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *AliyunOSSHandler) UpdateSettings(c *gin.Context) {
	var input service.AliyunOSSConfig
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	settings, err := h.service.UpdateSettings(c.Request.Context(), input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *AliyunOSSHandler) TestSettings(c *gin.Context) {
	var input service.AliyunOSSTestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	result, err := h.service.TestSettings(c.Request.Context(), input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
