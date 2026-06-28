package engine

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/example/task-scheduler-go/internal/model"
	"gorm.io/gorm"
)

// doCallback 执行任务完成回调
func doCallback(db *gorm.DB, task *model.Task) {
	if task.CallbackURL == "" || task.CallbackDone {
		return
	}

	body := map[string]interface{}{
		"identity":   task.Identity,
		"typeCode":   task.TypeCode,
		"status":     task.Status.String(),
		"progress":   task.Progress,
		"failReason": task.FailReason,
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		log.Printf("[%s] Callback marshal error: %v", task.Identity, err)
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(task.CallbackURL, "application/json", bytes.NewReader(jsonBody))
	if err != nil {
		log.Printf("[%s] Callback failed: %v", task.Identity, err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		now := time.Now()
		db.Model(task).Updates(map[string]interface{}{
			"callback_done": true,
			"update_time":   now,
		})
		log.Printf("[%s] Callback success", task.Identity)
	} else {
		log.Printf("[%s] Callback returned status: %d", task.Identity, resp.StatusCode)
	}
}
