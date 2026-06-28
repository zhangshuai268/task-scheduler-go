package model

// TaskCreateRequest 创建任务请求
type TaskCreateRequest struct {
	TypeCode    int                    `json:"typeCode" binding:"required"`
	InputDetail map[string]interface{} `json:"inputDetail"`
	CallbackURL string                 `json:"callbackUrl"`
	CreateBy    string                 `json:"createBy"`
	Priority    *int                   `json:"priority"`
}

// TaskResponse 任务响应
type TaskResponse struct {
	ID           int64      `json:"id"`
	Identity     string     `json:"identity"`
	TypeCode     int        `json:"typeCode"`
	Status       string     `json:"status"`
	StatusCode   TaskStatus `json:"statusCode"`
	Progress     int        `json:"progress"`
	FailReason   string     `json:"failReason,omitempty"`
	ExecutorID   string     `json:"executorId,omitempty"`
	CallbackURL  string     `json:"callbackUrl,omitempty"`
	CallbackDone bool       `json:"callbackDone"`
	Duration     int64      `json:"duration"`
	CreateBy     string     `json:"createBy,omitempty"`
	CreateTime   string     `json:"createTime,omitempty"`
	StartTime    string     `json:"startTime,omitempty"`
	FinishTime   string     `json:"finishTime,omitempty"`
}

// TaskFromEntity 从实体转换为响应
func TaskFromEntity(t *Task) *TaskResponse {
	resp := &TaskResponse{
		ID:           t.ID,
		Identity:     t.Identity,
		TypeCode:     t.TypeCode,
		Status:       t.Status.String(),
		StatusCode:   t.Status,
		Progress:     t.Progress,
		FailReason:   t.FailReason,
		ExecutorID:   t.ExecutorID,
		CallbackURL:  t.CallbackURL,
		CallbackDone: t.CallbackDone,
		Duration:     t.Duration,
		CreateBy:     t.CreateBy,
	}
	if t.CreateTime != nil {
		resp.CreateTime = t.CreateTime.Format("2006-01-02 15:04:05")
	}
	if t.StartTime != nil {
		resp.StartTime = t.StartTime.Format("2006-01-02 15:04:05")
	}
	if t.FinishTime != nil {
		resp.FinishTime = t.FinishTime.Format("2006-01-02 15:04:05")
	}
	return resp
}

// ApiResult 统一响应
type ApiResult struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func OK(data interface{}) ApiResult {
	return ApiResult{Code: 0, Message: "success", Data: data}
}

func Fail(msg string) ApiResult {
	return ApiResult{Code: 1, Message: msg}
}
