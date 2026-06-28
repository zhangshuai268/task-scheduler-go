package engine

import (
	"log"
	"sync"
	"time"

	"github.com/example/task-scheduler-go/internal/model"
	"gorm.io/gorm"
)

// Scheduler 定时调度器 — 轮询活跃任务并分发处理
type Scheduler struct {
	db               *gorm.DB
	engine           *TaskEngine
	stateMachine     *StateMachine
	maxConcurrent    int
	pollInterval     time.Duration
	processingIDs    sync.Map // 正在处理的任务ID集合
	processingCount  int
	countMu          sync.Mutex
}

func NewScheduler(db *gorm.DB, engine *TaskEngine, sm *StateMachine, maxConcurrent int, pollInterval time.Duration) *Scheduler {
	return &Scheduler{
		db:            db,
		engine:        engine,
		stateMachine:  sm,
		maxConcurrent: maxConcurrent,
		pollInterval:  pollInterval,
	}
}

// Start 启动调度循环
func (s *Scheduler) Start() {
	go s.pollAndProcess()
	go s.pollAndCallback()
	log.Printf("Scheduler started: maxConcurrent=%d, pollInterval=%v", s.maxConcurrent, s.pollInterval)
}

// pollAndProcess 轮询活跃任务并处理
func (s *Scheduler) pollAndProcess() {
	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()

	for range ticker.C {
		s.doProcess()
	}
}

func (s *Scheduler) doProcess() {
	// 查询所有非终态任务
	var tasks []model.Task
	terminalStatuses := s.stateMachine.TerminalStatuses()
	s.db.Where("status NOT IN ?", terminalStatuses).
		Order("priority ASC, create_time ASC").
		Find(&tasks)

	for _, task := range tasks {
		// 并发数已满
		s.countMu.Lock()
		if s.processingCount >= s.maxConcurrent {
			s.countMu.Unlock()
			break
		}
		s.countMu.Unlock()

		// 该任务已在处理中
		if _, loaded := s.processingIDs.LoadOrStore(task.ID, true); loaded {
			continue
		}

		s.countMu.Lock()
		s.processingCount++
		s.countMu.Unlock()

		go func(t model.Task) {
			defer func() {
				s.processingIDs.Delete(t.ID)
				s.countMu.Lock()
				s.processingCount--
				s.countMu.Unlock()
			}()

			config := s.resolveConfig(&t)
			if config == nil {
				return
			}
			s.engine.Process(&t, config)
		}(task)
	}
}

// resolveConfig 解析任务配置
func (s *Scheduler) resolveConfig(task *model.Task) *ResolvedConfig {
	var taskType model.TaskType
	if err := s.db.Where("type_code = ?", task.TypeCode).First(&taskType).Error; err != nil {
		log.Printf("[%s] Task type not found: %d", task.Identity, task.TypeCode)
		return nil
	}

	config := &ResolvedConfig{
		Image:          extractImageURL(taskType.ImageConfig),
		IoConfig:       RenderTemplate(taskType.IoConfig, buildVars(task)),
		EnvConfig:      RenderTemplate(taskType.EnvConfig, buildVars(task)),
		ResourceConfig: taskType.ResourceConfig,
		JobConfig:      taskType.JobConfig,
		StartCmdConfig: taskType.StartCmdConfig,
		WorkerURL:      ExtractWorkerURL(taskType.JobConfig),
	}
	return config
}

// pollAndCallback 轮询已完成但未回调的任务
func (s *Scheduler) pollAndCallback() {
	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()

	for range ticker.C {
		s.doCallback()
	}
}

func (s *Scheduler) doCallback() {
	var tasks []model.Task
	terminalStatuses := s.stateMachine.TerminalStatuses()
	s.db.Where("status IN ? AND callback_done = ? AND callback_url != '' AND callback_url IS NOT NULL",
		terminalStatuses, false).
		Find(&tasks)

	for _, task := range tasks {
		doCallback(s.db, &task)
	}
}
