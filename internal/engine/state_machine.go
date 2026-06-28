package engine

import "github.com/example/task-scheduler-go/internal/model"

// StateMachine 状态机 — 定义合法的状态转换
type StateMachine struct {
	transitions map[model.TaskStatus]map[model.TaskStatus]bool
}

func NewStateMachine() *StateMachine {
	sm := &StateMachine{
		transitions: map[model.TaskStatus]map[model.TaskStatus]bool{
			model.StatusPending: {
				model.StatusWaiting: true,
				model.StatusFailed:  true,
			},
			model.StatusWaiting: {
				model.StatusRunning: true,
				model.StatusFailed:  true,
			},
			model.StatusRunning: {
				model.StatusPostProcessing: true,
				model.StatusStopping:       true,
				model.StatusFailed:         true,
			},
			model.StatusPostProcessing: {
				model.StatusCompleted: true,
				model.StatusFailed:    true,
			},
			model.StatusStopping: {
				model.StatusStopped: true,
				model.StatusFailed:  true,
			},
		},
	}
	return sm
}

// CanTransition 检查状态转换是否合法
func (sm *StateMachine) CanTransition(from, to model.TaskStatus) bool {
	if targets, ok := sm.transitions[from]; ok {
		return targets[to]
	}
	return false
}

// TerminalStatuses 返回所有终态
func (sm *StateMachine) TerminalStatuses() []model.TaskStatus {
	return []model.TaskStatus{
		model.StatusCompleted,
		model.StatusFailed,
		model.StatusStopped,
	}
}
