package model

import "time"

// TaskStatus 任务状态枚举
type TaskStatus int

const (
	StatusPending        TaskStatus = 0
	StatusPreparing      TaskStatus = 1
	StatusWaiting        TaskStatus = 2
	StatusRunning        TaskStatus = 3
	StatusPostProcessing TaskStatus = 4
	StatusCompleted      TaskStatus = 5
	StatusFailed         TaskStatus = 6
	StatusStopping       TaskStatus = 7
	StatusStopped        TaskStatus = 8
)

func (s TaskStatus) String() string {
	names := map[TaskStatus]string{
		StatusPending:        "PENDING",
		StatusPreparing:      "PREPARING",
		StatusWaiting:        "WAITING",
		StatusRunning:        "RUNNING",
		StatusPostProcessing: "POST_PROCESSING",
		StatusCompleted:      "COMPLETED",
		StatusFailed:         "FAILED",
		StatusStopping:       "STOPPING",
		StatusStopped:        "STOPPED",
	}
	return names[s]
}

func (s TaskStatus) IsTerminal() bool {
	return s == StatusCompleted || s == StatusFailed || s == StatusStopped
}

// Task 任务实体
type Task struct {
	ID               int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	Identity         string     `json:"identity" gorm:"uniqueIndex;size:255"`
	TypeCode         int        `json:"typeCode"`
	Priority         int        `json:"priority" gorm:"default:100"`
	Status           TaskStatus `json:"status" gorm:"default:0"`
	InputDetail      string     `json:"inputDetail" gorm:"type:text"`
	TransitionDetail string     `json:"transitionDetail" gorm:"type:text"`
	OutputDetail     string     `json:"outputDetail" gorm:"type:text"`
	ExecutorID       string     `json:"executorId" gorm:"size:255"`
	Progress         int        `json:"progress" gorm:"default:0"`
	FailReason       string     `json:"failReason" gorm:"type:text"`
	CallbackURL      string     `json:"callbackUrl" gorm:"size:512"`
	CallbackDone     bool       `json:"callbackDone" gorm:"default:false"`
	CreateBy         string     `json:"createBy" gorm:"size:64"`
	Duration         int64      `json:"duration"`
	CreateTime       *time.Time `json:"createTime"`
	PrepareTime      *time.Time `json:"prepareTime"`
	WaitingTime      *time.Time `json:"waitingTime"`
	StartTime        *time.Time `json:"startTime"`
	PostProcessTime  *time.Time `json:"postProcessTime"`
	FinishTime       *time.Time `json:"finishTime"`
	UpdateTime       *time.Time `json:"updateTime"`
}

func (Task) TableName() string {
	return "task"
}
