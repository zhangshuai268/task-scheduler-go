# task-scheduler-go — 通用任务驱动的容器化计算调度框架

## 概述

一个轻量级的任务调度框架，采用**编排/执行分离架构**，通过状态机驱动任务全生命周期。编排层（orchestrator）负责任务管理和调度决策，执行层（worker）负责在目标机器上启动 Docker 容器执行实际计算。

适用场景：AI 模型训练、数据标注、爬虫、ETL 等需要容器化执行的批处理任务。

## 架构

```
+---------------------------------------------------------------+
|                    orchestrator (编排层)                       |
|                      端口: 18200                               |
|                                                                |
|  +-----------+   +-----------+   +----------------------+      |
|  |  Handler  |-->|TaskService|-->|      Scheduler       |      |
|  | (REST API)|   | (业务逻辑) |   | (每5秒轮询活跃任务)   |      |
|  +-----------+   +-----------+   +----------+-----------+      |
|                                             |                  |
|                                    +--------v---------+        |
|                                    |    TaskEngine    |        |
|  +-------------+                   | (状态机驱动流转)  |        |
|  |  Callback   |<------------------|                  |        |
|  | (完成后回调) |                   +--------+---------+        |
|  +-------------+                            |                  |
|                                    +--------v---------+        |
|                                    | HTTPWorkerClient |        |
|                                    | (HTTP调用执行层)  |        |
|                                    +--------+---------+        |
+---------------------------------------------+------------------+
                                              | HTTP
                                              v
+---------------------------------------------------------------+
|                      worker (执行层)                           |
|                      端口: 18201                               |
|                                                                |
|  +-----------+   +--------------+   +-------------------+      |
|  |  Handler  |-->| DockerService|-->|    Docker CLI     |      |
|  | (REST API)|   | (容器生命周期)|   | (run/inspect/stop)|      |
|  +-----------+   +--------------+   +-------------------+      |
+----------------------------------------------------------------+
```

## 模块说明

### orchestrator（编排层）
- **接收任务请求**：通过 REST API 接收外部创建/查询/停止任务的请求
- **配置解析**：根据 typeCode 查询 task_type 表，合并模板配置与业务参数，渲染占位符
- **调度分发**：定时轮询活跃任务，按优先级排序，控制并发上限
- **状态驱动**：通过状态机引擎驱动任务在各状态间流转
- **Worker 通信**：通过 HTTP 调用执行层的 submit/status/stop 接口
- **完成回调**：任务到达终态后，向业务方的 callbackUrl 发送通知

核心组件：

| 组件 | 职责 |
|------|------|
| Handler | REST API 入口，提供任务 CRUD 接口 |
| TaskService | 业务逻辑层，负责任务创建、配置解析、状态查询 |
| Scheduler | 定时调度器，每 5 秒轮询活跃任务并异步分发给 Engine 处理 |
| TaskEngine | 状态机引擎，根据任务当前状态执行对应动作（校验/提交/查询/停止） |
| StateMachine | 状态转换规则定义，校验状态流转合法性 |
| HTTPWorkerClient | HTTP 客户端，封装对执行层 REST API 的调用 |
| Callback | 回调服务，任务完成后通知业务方 |
| TemplateRenderer | 模板渲染器，将 `{placeholder}` 替换为实际值 |

### worker（执行层）
- **接收任务提交**：接收编排层发来的任务 payload（镜像、环境变量、挂载卷等）
- **数据准备**：从 S3/MinIO 下载任务所需的输入数据到本地
- **容器管理**：构建 docker run 命令，启动容器，支持 GPU、自定义网络、共享内存等
- **状态查询**：通过 docker inspect 查询容器运行状态和退出码
- **容器停止**：接收停止指令，执行 docker stop + docker rm
- **健康检查**：提供 health 接口，报告当前运行中容器数量

核心组件：

| 组件 | 职责 |
|------|------|
| Handler | REST API，提供 submit/status/stop/health 接口供编排层调用 |
| DockerService | Docker 容器生命周期管理，构建命令、启动、查询、停止、清理 |

### 两者的关系

```
编排层（1 个实例）  --HTTP-->  执行层（N 个实例，部署在不同机器上）
```

- 编排层通过 `task_type.jobConfig.workerUrl` 决定任务发往哪个执行层节点
- 不同任务类型可以配置不同的 workerUrl，实现任务与服务器的绑定（如 GPU 任务发 GPU 机器）
- 执行层可以部署多个实例在不同机器上，每个实例独立管理本机的 Docker 容器

## 状态流转

```
PENDING --> WAITING --> RUNNING --> POST_PROCESSING --> COMPLETED
                          |
                       STOPPING --> STOPPED
任何非终态 --> FAILED (异常时)
```

| 状态 | 含义 | Engine 动作 |
|------|------|------------|
| PENDING | 已提交，待处理 | 校验 image 和 workerUrl 配置是否完整 |
| WAITING | 配置校验通过，等待提交 | 组装 payload，调用 Worker 的 submit 接口 |
| RUNNING | 容器已启动，运行中 | 轮询 Worker 的 status 接口，更新进度 |
| POST_PROCESSING | 容器正常退出，后处理 | 标记完成 |
| COMPLETED | 已完成（终态） | 触发回调 |
| FAILED | 失败（终态） | 触发回调 |
| STOPPING | 停止中 | 调用 Worker 的 stop 接口 |
| STOPPED | 已停止（终态） | 触发回调 |

## 快速开始

### 1. 环境要求

- Go 1.22+
- MySQL 8.0+
- Docker（执行层机器需要安装）

### 2. 构建

```bash
make build
```

构建产物：
- `bin/orchestrator` — 编排层二进制
- `bin/worker` — 执行层二进制

交叉编译 Linux 版本：

```bash
make build-linux
```

### 3. 初始化数据库

创建 `task_scheduler` 数据库，并初始化 `task` 和 `task_type` 表。程序启动时 GORM 会根据模型自动建表，也可手动执行 SQL。

### 4. 启动编排层

```bash
# 使用默认配置启动
make run-orchestrator

# 或使用环境变量自定义配置
PORT=18200 \
DB_DSN="root:password@tcp(localhost:3306)/task_scheduler?charset=utf8mb4&parseTime=True&loc=Local" \
SCHEDULER_POLL_RATE_MS=5000 \
SCHEDULER_MAX_CONCURRENT=20 \
./bin/orchestrator
```

编排层默认监听 18200 端口，连接本地 MySQL 的 task_scheduler 数据库。

### 5. 启动执行层

在目标机器上启动（需要有 Docker 环境）：

```bash
# 使用默认配置启动
make run-worker

# 或使用环境变量自定义配置
PORT=18201 \
DOCKER_SHM_SIZE=8g \
DOCKER_NETWORK=host \
./bin/worker
```

执行层默认监听 18201 端口。可以在多台机器上分别启动。

### 6. 创建任务

```bash
# AI训练任务 (typeCode=1，配置已在 task_type 表中预定义)
curl -X POST http://localhost:18200/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{
    "typeCode": 1,
    "inputDetail": {
      "tenant": "demo-dev",
      "project": "my-project",
      "engineeringId": "eng-001",
      "dataS3Path": "s3://demo-dev-data/datasets/train/"
    },
    "callbackUrl": "http://my-service:8080/api/callback"
  }'
```

### 7. 查询和管理任务

```bash
# 查询单个任务
curl http://localhost:18200/api/v1/tasks/detect-anno-1-1

# 查询活跃任务列表
curl http://localhost:18200/api/v1/tasks

# 停止任务
curl -X POST http://localhost:18200/api/v1/tasks/detect-anno-1-1/stop
```

## 任务类型配置（task_type 表）

任务类型是预定义的任务模板，存储在数据库 task_type 表中。创建任务时只需指定 typeCode，系统自动从模板中获取完整配置。

### 核心字段

| 字段 | 说明 | 示例 |
|------|------|------|
| type_code | 类型编码（唯一） | `1` |
| name | 类型名称 | `目标检测AI标注` |
| identity_prefix | 任务标识前缀 | `detect-anno` |
| image_config | 镜像配置 (JSON) | `{"ImageUrl": "your-registry/ultralytics:v1"}` |
| io_config | IO 路径配置，支持 `{placeholder}` | 见下方示例 |
| env_config | 环境变量 (JSON 数组) | `[{"Name": "ENTRY", "Value": "/app/run.sh"}]` |
| resource_config | 资源需求 (JSON) | `{"Cpu": 4000, "Gpu": 100, "Memory": 32768}` |
| job_config | 执行行为配置 (JSON) | 见下方 jobConfig 说明 |
| callback_url | 默认回调地址 | `http://your-platform:8080/api/callback` |

### jobConfig 配置说明

`jobConfig` 是控制任务执行行为的核心配置：

```json
{
  "workerUrl": "http://gpu-worker-01:18201",
  "volumes": ["/opt/scripts/bootstrap.py:/opt/ml/boot/bootstrap.py:ro"],
  "command": ["python", "/opt/ml/boot/bootstrap.py"],
  "shmSize": "16g",
  "network": "host"
}
```

| 字段 | 说明 | 必填 |
|------|------|------|
| workerUrl | 执行层地址，决定任务发往哪台机器 | 是 |
| volumes | Docker 挂载卷列表 | 否 |
| command | 容器启动命令（覆盖镜像 ENTRYPOINT） | 否 |
| shmSize | 共享内存大小（覆盖全局默认值） | 否 |
| network | 网络模式（覆盖全局默认值） | 否 |

### 模板渲染

io_config 和 env_config 支持 `{placeholder}` 语法，运行时会用任务的 inputDetail 中的字段值替换：

```json
// task_type.io_config 模板
{
  "inputs": [{"s3Path": "{dataS3Path}", "localPath": "/app/inputs/"}],
  "outputs": [{"s3Path": "s3://{tenant}/{project}/job/{jobIdentity}/outputs/", "localPath": "/app/outputs/"}]
}

// 创建任务时传入的 inputDetail
{
  "tenant": "demo-dev",
  "project": "my-project",
  "dataS3Path": "s3://demo-dev-data/datasets/train/"
}

// 渲染后的实际配置
{
  "inputs": [{"s3Path": "s3://demo-dev-data/datasets/train/", "localPath": "/app/inputs/"}],
  "outputs": [{"s3Path": "s3://demo-dev/my-project/job/detect-anno-1-42/outputs/", "localPath": "/app/outputs/"}]
}
```

内置变量：`{jobIdentity}` 会自动替换为任务的 identity 值。

## 配置说明

所有配置通过环境变量注入，带有合理的默认值。

### orchestrator 配置

| 环境变量 | 默认值 | 说明 |
|----------|--------|------|
| PORT | 18200 | 编排层端口 |
| DB_DSN | root:your_password@tcp(localhost:3306)/task_scheduler?... | MySQL 连接字符串 |
| SCHEDULER_POLL_RATE_MS | 5000 | 调度轮询间隔 (毫秒) |
| SCHEDULER_MAX_CONCURRENT | 20 | 最大并发处理任务数 |

### worker 配置

| 环境变量 | 默认值 | 说明 |
|----------|--------|------|
| PORT | 18201 | 执行层端口 |
| DOCKER_SHM_SIZE | 8g | Docker 默认共享内存大小 |
| DOCKER_NETWORK | host | Docker 默认网络模式 |

## 项目结构

```
task-scheduler-go/
├── cmd/
│   ├── orchestrator/
│   │   └── main.go                  # 编排层入口，初始化数据库/引擎/路由
│   └── worker/
│       └── main.go                  # 执行层入口，初始化 Docker 服务/路由
│
├── internal/
│   ├── engine/                      # 调度引擎
│   │   ├── callback.go              #   完成回调逻辑
│   │   ├── engine.go                #   状态分派引擎 (TaskEngine)
│   │   ├── scheduler.go             #   定时轮询调度器 (Scheduler)
│   │   ├── state_machine.go         #   状态转换规则 (StateMachine)
│   │   └── template.go             #   模板渲染器 ({placeholder} 替换)
│   │
│   ├── model/                       # 数据模型
│   │   ├── dto.go                   #   请求/响应 DTO 及统一响应
│   │   ├── task.go                  #   任务实体 + 状态枚举
│   │   └── task_type.go             #   任务类型模板实体
│   │
│   ├── orchestrator/                # 编排层业务
│   │   ├── handler.go               #   HTTP 请求处理 (Gin)
│   │   ├── service.go               #   任务业务逻辑 (创建/查询/停止)
│   │   └── worker_client.go         #   Worker HTTP 客户端
│   │
│   └── worker/                      # 执行层业务
│       ├── docker_service.go        #   Docker 容器生命周期管理
│       └── handler.go               #   HTTP 请求处理 (submit/status/stop/health)
│
├── bin/                             # 构建产物目录
├── go.mod                           # Go 模块定义
├── go.sum                           # 依赖校验
└── Makefile                         # 构建/运行快捷命令
```

## 技术栈

| 技术 | 版本 | 用途 |
|------|------|------|
| Go | 1.22 | 运行时 |
| Gin | 1.10 | HTTP 框架 |
| GORM | 1.25 | ORM / 数据访问 |
| MySQL | 8.0+ | 任务持久化存储 |
| Docker | - | 容器化执行 |

## 部署架构示例

```
                    +--------------------+
                    |   orchestrator     |
                    |  (编排层, 1台)      |
                    |  端口: 18200       |
                    +--------+----------+
                             |
            +----------------+----------------+
            |                |                |
   +--------v-------+ +------v-------+ +------v-------+
   | GPU Worker 01  | | CPU Worker 01| | CPU Worker 02|
   | worker         | | worker       | | worker       |
   | 端口: 18201    | | 端口: 18201   | | 端口: 18201  |
   |                | |              | |              |
   | AI训练/标注任务 | | 爬虫任务      | | ETL任务      |
   +----------------+ +--------------+ +--------------+
```

不同任务类型通过 `jobConfig.workerUrl` 路由到对应的 Worker 节点。
