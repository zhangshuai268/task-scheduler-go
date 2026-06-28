package worker

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// DockerService Docker 容器管理
type DockerService struct {
	shmSize           string
	network           string
	runningContainers sync.Map // containerName -> taskIdentity
	runningCount      int64
	countMu           sync.Mutex
}

func NewDockerService(shmSize, network string) *DockerService {
	return &DockerService{
		shmSize: shmSize,
		network: network,
	}
}

// Submit 提交并启动任务，返回 containerName 作为 executorId
func (d *DockerService) Submit(payload map[string]interface{}) (string, error) {
	taskIdentity, _ := payload["taskIdentity"].(string)
	image, _ := payload["image"].(string)
	containerName := "task-" + taskIdentity

	d.downloadInputs(payload)

	cmd := d.buildDockerRunCommand(payload, containerName, image)
	log.Printf("[%s] Docker command: %s", taskIdentity, strings.Join(cmd, " "))

	_ = exec.Command("docker", "rm", "-f", containerName).Run()

	process := exec.Command(cmd[0], cmd[1:]...)
	process.Stdout = nil
	process.Stderr = nil

	if err := process.Start(); err != nil {
		return "", fmt.Errorf("failed to start container: %w", err)
	}

	// 等待容器启动
	time.Sleep(2 * time.Second)

	if !d.isRunning(containerName) {
		return "", fmt.Errorf("container failed to start")
	}

	d.runningContainers.Store(containerName, taskIdentity)
	d.countMu.Lock()
	d.runningCount++
	d.countMu.Unlock()

	return containerName, nil
}

// QueryStatus 查询容器状态
func (d *DockerService) QueryStatus(containerName string) map[string]interface{} {
	result := map[string]interface{}{
		"status":   "not_found",
		"exitCode": -1,
	}

	output, err := exec.Command("docker", "inspect", "--format",
		"{{.State.Status}}|{{.State.ExitCode}}", containerName).Output()
	if err != nil {
		return result
	}

	parts := strings.Split(strings.TrimSpace(string(output)), "|")
	if len(parts) < 2 {
		return result
	}

	result["status"] = parts[0]
	exitCode := 0
	fmt.Sscanf(parts[1], "%d", &exitCode)
	result["exitCode"] = exitCode

	// 如果已退出，清理
	if parts[0] == "exited" {
		d.runningContainers.Delete(containerName)
		d.countMu.Lock()
		d.runningCount--
		d.countMu.Unlock()
		_ = exec.Command("docker", "rm", "-f", containerName).Run()
	}

	return result
}

// Stop 停止容器
func (d *DockerService) Stop(containerName string) {
	_ = exec.Command("docker", "stop", containerName).Run()
	_ = exec.Command("docker", "rm", "-f", containerName).Run()
	d.runningContainers.Delete(containerName)
	d.countMu.Lock()
	d.runningCount--
	d.countMu.Unlock()
}

// GetRunningCount 获取运行中的容器数
func (d *DockerService) GetRunningCount() int64 {
	d.countMu.Lock()
	defer d.countMu.Unlock()
	return d.runningCount
}

// isRunning 检查容器是否在运行
func (d *DockerService) isRunning(containerName string) bool {
	output, err := exec.Command("docker", "inspect", "--format",
		"{{.State.Running}}", containerName).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(output)) == "true"
}

// buildDockerRunCommand 构建 docker run 命令
func (d *DockerService) buildDockerRunCommand(payload map[string]interface{}, containerName, image string) []string {
	cmd := []string{"docker", "run", "-d", "--name", containerName}

	// 共享内存
	shmSize := d.shmSize
	if jobConfig, ok := payload["jobConfig"].(string); ok {
		var jc map[string]interface{}
		if json.Unmarshal([]byte(jobConfig), &jc) == nil {
			if s, ok := jc["shmSize"].(string); ok && s != "" {
				shmSize = s
			}
		}
	}
	if shmSize != "" {
		cmd = append(cmd, "--shm-size", shmSize)
	}

	// 网络模式
	network := d.network
	if jobConfig, ok := payload["jobConfig"].(string); ok {
		var jc map[string]interface{}
		if json.Unmarshal([]byte(jobConfig), &jc) == nil {
			if n, ok := jc["network"].(string); ok && n != "" {
				network = n
			}
		}
	}
	if network != "" {
		cmd = append(cmd, "--network", network)
	}

	// GPU 支持
	if resourceConfig, ok := payload["resourceConfig"].(string); ok {
		var rc map[string]interface{}
		if json.Unmarshal([]byte(resourceConfig), &rc) == nil {
			if gpu, ok := rc["Gpu"].(float64); ok && gpu > 0 {
				cmd = append(cmd, "--gpus", "all")
			}
		}
	}

	// 挂载卷
	if jobConfig, ok := payload["jobConfig"].(string); ok {
		var jc map[string]interface{}
		if json.Unmarshal([]byte(jobConfig), &jc) == nil {
			if volumes, ok := jc["volumes"].([]interface{}); ok {
				for _, v := range volumes {
					if vol, ok := v.(string); ok {
						cmd = append(cmd, "-v", vol)
					}
				}
			}
		}
	}

	// 环境变量
	if envConfig, ok := payload["envConfig"].(string); ok {
		var envs []map[string]string
		if json.Unmarshal([]byte(envConfig), &envs) == nil {
			for _, env := range envs {
				name := env["Name"]
				value := env["Value"]
				if name != "" {
					cmd = append(cmd, "-e", fmt.Sprintf("%s=%s", name, value))
				}
			}
		}
	}

	// 镜像
	cmd = append(cmd, image)

	// 启动命令
	if jobConfig, ok := payload["jobConfig"].(string); ok {
		var jc map[string]interface{}
		if json.Unmarshal([]byte(jobConfig), &jc) == nil {
			if command, ok := jc["command"].([]interface{}); ok {
				for _, c := range command {
					if s, ok := c.(string); ok {
						cmd = append(cmd, s)
					}
				}
			}
		}
	}

	return cmd
}

// downloadInputs 下载 S3 输入数据
func (d *DockerService) downloadInputs(payload map[string]interface{}) {
	if ioConfig, ok := payload["ioConfig"].(string); ok && ioConfig != "" {
		var io map[string]interface{}
		if json.Unmarshal([]byte(ioConfig), &io) == nil {
			if inputs, ok := io["inputs"].([]interface{}); ok {
				for _, input := range inputs {
					if inp, ok := input.(map[string]interface{}); ok {
						log.Printf("Would download: %v → %v", inp["s3Path"], inp["localPath"])
					}
				}
			}
		}
	}
}

// asyncReadOutput 异步读取进程输出
func asyncReadOutput(taskIdentity string, process *exec.Cmd) {
	stdout, err := process.StdoutPipe()
	if err != nil {
		return
	}
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			log.Printf("[%s] %s", taskIdentity, scanner.Text())
		}
	}()
}
