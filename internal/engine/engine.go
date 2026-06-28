package engine

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/example/task-scheduler-go/internal/model"
	"gorm.io/gorm"
)

// WorkerClient 接口 — 与执行层通信
type WorkerClient interface {
	SubmitTask(workerURL string, payload map[string]interface{}) (string, error)
	QueryStatus(workerURL string, executorID string) (map[string]interface{}, error)
	StopTask(workerURL string, executorID string) error
}

// ResolvedConfig 解析后的任务配置
type ResolvedConfig struct {
	Image          string
	IoConfig       string
	EnvConfig      string
	ResourceConfig string
	JobConfig      string
	StartCmdConfig string
	WorkerURL      string
}

// TaskEngine 任务引擎 — 根据状态分派处理逻辑
type TaskEngine struct {
	db           *gorm.DB
	stateMachine *StateMachine
	workerClient WorkerClient
}

func NewTaskEngine(db *gorm.DB, sm *StateMachine, wc WorkerClient) *TaskEngine {
	return &TaskEngine{
		db:           db,
		stateMachine: sm,
		workerClient: wc,
	}
}

// Process 处理单个任务
func (e *TaskEngine) Process(task *model.Task, config *ResolvedConfig) {
	if task.Status.IsTerminal() {
		return
	}

	var err error
	switch task.Status {
	case model.StatusPending:
		err = e.handlePrepare(task, config)
	case model.StatusWaiting:
		err = e.handleStartup(task, config)
	case model.StatusRunning:
		err = e.handleQueryStatus(task, config)
	case model.StatusPostProcessing:
		err = e.handlePostProcess(task)
	case model.StatusStopping:
		err = e.handleStop(task, config)
	}

	if err != nil {
		log.Printf("[%s] Engine error at %s: %v", task.Identity, task.Status.String(), err)
		e.updateStatus(task, model.StatusFailed, err.Error())
	}
}

// PENDING → WAITING
func (e *TaskEngine) handlePrepare(task *model.Task, config *ResolvedConfig) error {
	log.Printf("[%s] Preparing", task.Identity)

	if config.Image == "" {
		e.updateStatus(task, model.StatusFailed, "Missing image in task type config")
		return nil
	}
	if config.WorkerURL == "" {
		e.updateStatus(task, model.StatusFailed, "Missing workerUrl in task type jobConfig")
		return nil
	}

	e.updateStatus(task, model.StatusWaiting, "")
	return nil
}

// WAITING → RUNNING
func (e *TaskEngine) handleStartup(task *model.Task, config *ResolvedConfig) error {
	log.Printf("[%s] Submitting to worker: %s", task.Identity, config.WorkerURL)

	payload := map[string]interface{}{
		"taskIdentity":   task.Identity,
		"image":          config.Image,
		"ioConfig":       config.IoConfig,
		"envConfig":      config.EnvConfig,
		"resourceConfig": config.ResourceConfig,
		"jobConfig":      config.JobConfig,
		"inputDetail":    task.InputDetail,
	}

	executorID, err := e.workerClient.SubmitTask(config.WorkerURL, payload)
	if err != nil {
		return fmt.Errorf("worker submit failed: %w", err)
	}

	now := time.Now()
	e.db.Model(task).Updates(map[string]interface{}{
		"status":      model.StatusRunning,
		"executor_id": executorID,
		"start_time":  now,
		"update_time": now,
	})

	log.Printf("[%s] Started, executorId=%s", task.Identity, executorID)
	return nil
}

// RUNNING → POST_PROCESSING / FAILED
func (e *TaskEngine) handleQueryStatus(task *model.Task, config *ResolvedConfig) error {
	if task.ExecutorID == "" {
		e.updateStatus(task, model.StatusFailed, "Missing executorId")
		return nil
	}

	statusResp, err := e.workerClient.QueryStatus(config.WorkerURL, task.ExecutorID)
	if err != nil {
		return fmt.Errorf("query status failed: %w", err)
	}

	workerStatus, _ := statusResp["status"].(string)
	exitCode := -1
	if ec, ok := statusResp["exitCode"].(float64); ok {
		exitCode = int(ec)
	}

	switch workerStatus {
	case "running":
		// 更新进度
		if progress, ok := statusResp["progress"].(float64); ok {
			now := time.Now()
			e.db.Model(task).Updates(map[string]interface{}{
				"progress":    int(progress),
				"update_time": now,
			})
		}
	case "exited":
		if exitCode == 0 {
			e.updateStatus(task, model.StatusPostProcessing, "")
		} else {
			e.updateStatus(task, model.StatusFailed, fmt.Sprintf("Container exited with code: %d", exitCode))
		}
	default:
		log.Printf("[%s] Worker status: %s", task.Identity, workerStatus)
	}

	return nil
}

// POST_PROCESSING → COMPLETED
func (e *TaskEngine) handlePostProcess(task *model.Task) error {
	log.Printf("[%s] Post-processing complete", task.Identity)
	e.updateStatus(task, model.StatusCompleted, "")
	return nil
}

// STOPPING → STOPPED
func (e *TaskEngine) handleStop(task *model.Task, config *ResolvedConfig) error {
	if task.ExecutorID != "" && config.WorkerURL != "" {
		_ = e.workerClient.StopTask(config.WorkerURL, task.ExecutorID)
	}
	e.updateStatus(task, model.StatusStopped, "Stopped")
	return nil
}

// updateStatus 更新任务状态
func (e *TaskEngine) updateStatus(task *model.Task, target model.TaskStatus, failReason string) {
	// 重新查询最新状态
	var fresh model.Task
	if err := e.db.First(&fresh, task.ID).Error; err != nil {
		return
	}
	if fresh.Status.IsTerminal() {
		return
	}
	if !e.stateMachine.CanTransition(fresh.Status, target) {
		log.Printf("[%s] Invalid transition: %s → %s", fresh.Identity, fresh.Status.String(), target.String())
		return
	}

	oldStatus := fresh.Status
	now := time.Now()
	updates := map[string]interface{}{
		"status":      target,
		"update_time": now,
	}

	if failReason != "" {
		updates["fail_reason"] = failReason
	}

	// 更新对应时间戳
	switch target {
	case model.StatusPreparing:
		updates["prepare_time"] = now
	case model.StatusWaiting:
		updates["waiting_time"] = now
	case model.StatusRunning:
		updates["start_time"] = now
	case model.StatusPostProcessing:
		updates["post_process_time"] = now
	case model.StatusCompleted, model.StatusFailed, model.StatusStopped:
		updates["finish_time"] = now
	}

	// 计算时长
	if fresh.CreateTime != nil {
		updates["duration"] = int64(time.Since(*fresh.CreateTime).Minutes())
	}

	e.db.Model(&fresh).Updates(updates)
	log.Printf("[%s] Status: %s → %s", fresh.Identity, oldStatus.String(), target.String())
}

// ExtractWorkerURL 从 jobConfig JSON 中提取 workerUrl
func ExtractWorkerURL(jobConfig string) string {
	var config map[string]interface{}
	if err := json.Unmarshal([]byte(jobConfig), &config); err != nil {
		return ""
	}
	if url, ok := config["workerUrl"].(string); ok {
		return url
	}
	return ""
}
