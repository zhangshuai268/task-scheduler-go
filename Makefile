.PHONY: build build-orchestrator build-worker clean run-orchestrator run-worker

# 构建所有
build: build-orchestrator build-worker

# 构建编排层
build-orchestrator:
	go build -o bin/orchestrator ./cmd/orchestrator

# 构建执行层
build-worker:
	go build -o bin/worker ./cmd/worker

# 交叉编译 Linux 版本
build-linux:
	GOOS=linux GOARCH=amd64 go build -o bin/orchestrator-linux ./cmd/orchestrator
	GOOS=linux GOARCH=amd64 go build -o bin/worker-linux ./cmd/worker

# 运行编排层
run-orchestrator:
	go run ./cmd/orchestrator

# 运行执行层
run-worker:
	go run ./cmd/worker

# 清理
clean:
	rm -rf bin/

# 下载依赖
deps:
	go mod tidy
