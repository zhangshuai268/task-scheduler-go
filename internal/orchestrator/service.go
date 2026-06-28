package orchestrator

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/example/task-scheduler-go/internal/engine"
	"github.com/example/task-scheduler-go/internal/model"
	"gorm.io/gorm"
)

// TaskService 任务业务逻辑
type TaskService struct {
	db           *gorm.DB
	stateMachine *engine.StateMachine
}

func NewTaskService(db *gorm.DB, sm *engine.StateMachine) *TaskService {
	return &TaskService{db: db, stateMachine: sm}
}

// CreateTask 创建任务
func (s *TaskService) CreateTask(req *model.TaskCreateRequest) (*model.Task, error) {
	// 查询任务类型
	var taskType model.TaskType
	if err := s.db.Where("type_code = ?", req.TypeCode).First(&taskType).Error; err != nil {
		return nil, fmt.Errorf("task type not found: %d", req.TypeCode)
	}
	if taskType.Status != 1 {
		return nil, fmt.Errorf("task type is disabled: %s", taskType.Name)
	}

	// 构建任务
	now := time.Now()
	priority := 100
	if req.Priority != nil {
		priority = *req.Priority
	}

	inputDetail := "{}"
	if req.InputDetail != nil {
		b, err := json.Marshal(req.InputDetail)
		if err != nil {
			return nil, fmt.Errorf("invalid inputDetail: %v", err)
		}
		inputDetail = string(b)
	}

	callbackURL := taskType.CallbackURL
	if req.CallbackURL != "" {
		callbackURL = req.CallbackURL
	}

	task := &model.Task{
		TypeCode:         req.TypeCode,
		Priority:         priority,
		Status:           model.StatusPending,
		InputDetail:      inputDetail,
		TransitionDetail: "{}",
		OutputDetail:     "{}",
		Progress:         0,
		CallbackURL:      callbackURL,
		CallbackDone:     false,
		CreateBy:         req.CreateBy,
		CreateTime:       &now,
		UpdateTime:       &now,
		Identity:         fmt.Sprintf("temp-%d", now.UnixMilli()),
	}

	if err := s.db.Create(task).Error; err != nil {
		return nil, fmt.Errorf("create task failed: %v", err)
	}

	// 生成正式 identity
	prefix := taskType.IdentityPrefix
	if prefix == "" {
		prefix = "job"
	}
	task.Identity = fmt.Sprintf("%s-%d-%d", prefix, task.TypeCode, task.ID)
	s.db.Model(task).Update("identity", task.Identity)

	log.Printf("Task created: identity=%s, typeCode=%d", task.Identity, task.TypeCode)
	return task, nil
}

// GetTask 根据 identity 查询任务
func (s *TaskService) GetTask(identity string) (*model.Task, error) {
	var task model.Task
	if err := s.db.Where("identity = ?", identity).First(&task).Error; err != nil {
		return nil, fmt.Errorf("task not found: %s", identity)
	}
	return &task, nil
}

// ListActiveTasks 查询所有活跃任务
func (s *TaskService) ListActiveTasks() ([]model.Task, error) {
	var tasks []model.Task
	terminalStatuses := s.stateMachine.TerminalStatuses()
	err := s.db.Where("status NOT IN ?", terminalStatuses).
		Order("priority ASC, create_time ASC").
		Find(&tasks).Error
	return tasks, err
}

// StopTask 停止任务
func (s *TaskService) StopTask(identity string) error {
	task, err := s.GetTask(identity)
	if err != nil {
		return err
	}
	if task.Status.IsTerminal() {
		return fmt.Errorf("task already terminal: %s", task.Status.String())
	}

	now := time.Now()
	var newStatus model.TaskStatus
	if s.stateMachine.CanTransition(task.Status, model.StatusStopping) {
		newStatus = model.StatusStopping
	} else {
		newStatus = model.StatusStopped
	}

	updates := map[string]interface{}{
		"status":      newStatus,
		"update_time": now,
	}
	if newStatus == model.StatusStopped {
		updates["fail_reason"] = "Manually stopped"
		updates["finish_time"] = now
	}

	return s.db.Model(task).Updates(updates).Error
}
