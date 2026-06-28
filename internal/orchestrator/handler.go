package orchestrator

import (
	"net/http"

	"github.com/example/task-scheduler-go/internal/model"
	"github.com/gin-gonic/gin"
)

// Handler HTTP 请求处理器
type Handler struct {
	service *TaskService
}

func NewHandler(service *TaskService) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes 注册路由
func (h *Handler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1/tasks")
	{
		api.POST("", h.CreateTask)
		api.GET("/:identity", h.GetTask)
		api.GET("", h.ListTasks)
		api.POST("/:identity/stop", h.StopTask)
	}
}

// CreateTask 创建任务
func (h *Handler) CreateTask(c *gin.Context) {
	var req model.TaskCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.Fail("Invalid request: "+err.Error()))
		return
	}

	task, err := h.service.CreateTask(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, model.Fail(err.Error()))
		return
	}

	c.JSON(http.StatusOK, model.OK(model.TaskFromEntity(task)))
}

// GetTask 查询任务
func (h *Handler) GetTask(c *gin.Context) {
	identity := c.Param("identity")
	task, err := h.service.GetTask(identity)
	if err != nil {
		c.JSON(http.StatusNotFound, model.Fail(err.Error()))
		return
	}
	c.JSON(http.StatusOK, model.OK(model.TaskFromEntity(task)))
}

// ListTasks 查询活跃任务列表
func (h *Handler) ListTasks(c *gin.Context) {
	tasks, err := h.service.ListActiveTasks()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.Fail(err.Error()))
		return
	}

	var responses []*model.TaskResponse
	for _, t := range tasks {
		responses = append(responses, model.TaskFromEntity(&t))
	}
	c.JSON(http.StatusOK, model.OK(responses))
}

// StopTask 停止任务
func (h *Handler) StopTask(c *gin.Context) {
	identity := c.Param("identity")
	if err := h.service.StopTask(identity); err != nil {
		c.JSON(http.StatusBadRequest, model.Fail(err.Error()))
		return
	}
	c.JSON(http.StatusOK, model.OK(nil))
}
