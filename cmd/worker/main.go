package main

import (
	"log"
	"os"

	"github.com/example/task-scheduler-go/internal/worker"
	"github.com/gin-gonic/gin"
)

func main() {
	// 读取配置
	port := getEnv("PORT", "18201")
	shmSize := getEnv("DOCKER_SHM_SIZE", "8g")
	network := getEnv("DOCKER_NETWORK", "host")

	// 初始化组件
	dockerService := worker.NewDockerService(shmSize, network)
	handler := worker.NewHandler(dockerService)

	// 启动 HTTP 服务
	r := gin.Default()
	handler.RegisterRoutes(r)

	log.Printf("Worker starting on port %s (shmSize=%s, network=%s)", port, shmSize, network)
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
