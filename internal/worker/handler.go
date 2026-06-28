package worker

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler Worker HTTP 请求处理器
type Handler struct {
	dockerService *DockerService
}

func NewHandler(dockerService *DockerService) *Handler {
	return &Handler{dockerService: dockerService}
}

// RegisterRoutes 注册路由
func (h *Handler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1/worker")
	{
		api.POST("/submit", h.Submit)
		api.GET("/status", h.Status)
		api.POST("/stop", h.Stop)
		api.GET("/health", h.Health)
	}
}

// Submit 提交任务：下载数据 + 启动容器
func (h *Handler) Submit(c *gin.Context) {
	var payload map[string]interface{}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "Invalid payload: " + err.Error()})
		return
	}

	executorID, err := h.dockerService.Submit(payload)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 1, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    gin.H{"executorId": executorID},
	})
}

// Status 查询任务状态
func (h *Handler) Status(c *gin.Context) {
	executorID := c.Query("executorId")
	if executorID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "executorId required"})
		return
	}

	statusData := h.dockerService.QueryStatus(executorID)
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    statusData,
	})
}

// Stop 停止任务
func (h *Handler) Stop(c *gin.Context) {
	var body map[string]string
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "Invalid body"})
		return
	}

	executorID := body["executorId"]
	if executorID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "executorId required"})
		return
	}

	h.dockerService.Stop(executorID)
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success"})
}

// Health 健康检查
func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":       "UP",
		"runningTasks": h.dockerService.GetRunningCount(),
	})
}
