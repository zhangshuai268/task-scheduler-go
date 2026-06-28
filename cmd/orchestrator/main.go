package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/example/task-scheduler-go/internal/engine"
	"github.com/example/task-scheduler-go/internal/orchestrator"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	// 读取配置（环境变量，带默认值）
	port := getEnv("PORT", "18200")
	dsn := getEnv("DB_DSN", "root:your_password@tcp(localhost:3306)/task_scheduler?charset=utf8mb4&parseTime=True&loc=Local")
	pollRateMs := getEnvInt("SCHEDULER_POLL_RATE_MS", 5000)
	maxConcurrent := getEnvInt("SCHEDULER_MAX_CONCURRENT", 20)

	// 连接数据库
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect database: %v", err)
	}
	log.Println("Database connected")

	// 初始化组件
	stateMachine := engine.NewStateMachine()
	workerClient := orchestrator.NewHTTPWorkerClient()
	taskEngine := engine.NewTaskEngine(db, stateMachine, workerClient)
	taskService := orchestrator.NewTaskService(db, stateMachine)
	handler := orchestrator.NewHandler(taskService)

	// 启动调度器
	scheduler := engine.NewScheduler(db, taskEngine, stateMachine, maxConcurrent, time.Duration(pollRateMs)*time.Millisecond)
	scheduler.Start()

	// 启动 HTTP 服务
	r := gin.Default()
	handler.RegisterRoutes(r)

	log.Printf("Orchestrator starting on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

func init() {
	// 避免 import 报错
	_ = fmt.Sprintf
}
