# Ads-Chat 运维交接文档

## 1. 项目概述

AI 广告创意对话系统，基于 Go + React 构建，通过 SSE（Server-Sent Events）实现流式对话交互。部署在 AWS ECS 上，使用 Docker 容器化。

**技术栈：**

| 类别 | 技术 |
|------|------|
| 后端语言 | Go 1.25 |
| Web 框架 | Fiber v3（基于 fasthttp） |
| LLM 框架 | Cloudwego Eino + OpenAI |
| 前端框架 | React 19 + Ant Design 6 |
| 构建工具 | Vite 7 |
| 容器化 | Docker（多阶段构建） |
| 编排 | Docker Compose / AWS ECS |
| 镜像仓库 | AWS ECR |
| 数据库 | AWS DocumentDB（可选） |
| 负载均衡 | AWS ALB |

---

## 2. 环境要求

- **Docker**: 已安装并运行，支持 buildx（跨平台构建）
- **AWS CLI**: 已安装并配置，具有 ECR 推送权限
- **Go 1.25+**: 本地开发需要
- **Node.js 20+ / Yarn**: 前端本地开发需要

---

## 3. 环境配置

### 3.1 环境文件

| 文件 | 用途 |
|------|------|
| `.env` | 应用配置（API Key、数据库等） |
| `.env.proxy` | 本地网络代理配置（Docker 构建加速，可选） |
| `env.example` | `.env` 模板 |

### 3.2 环境变量说明

| 变量名 | 必填 | 说明 |
|--------|------|------|
| `OPENAI_API_KEY` | 是 | OpenAI API 密钥 |
| `ALLOW_ORIGINS` | 否 | CORS 允许域名，逗号分隔（默认 `*`） |
| `DOCUMENT_DB_URI` | 否 | MongoDB/DocumentDB 连接字符串（不设置则不持久化消息） |
| `DOCUMENT_DB_NAME` | 否 | 数据库名称（默认 `ads_chat`） |

### 3.3 DocumentDB 证书

连接 AWS DocumentDB 需要 TLS 证书：
- 本地证书位置：`/Users/shiyanxun/Documents/minusai/global-bundle.pem`
- `build-and-push.sh` 构建时会自动拷贝证书到项目根目录
- Docker 镜像内证书路径：`/root/global-bundle.pem` 和 `/home/ubuntu/docdb/global-bundle.pem`

---

## 4. 项目架构

```
                    AWS ALB
                   /       \
                  /         \
    /sse, /health       其他路径
         |                  |
    ┌────────────┐   ┌────────────┐
    │  Backend   │   │  Frontend  │
    │  Go/Fiber  │   │  Nginx     │
    │  Port 8010 │   │  Port 80   │
    └────────────┘   └────────────┘
         |
    ┌────────────┐
    │ DocumentDB │ (可选)
    └────────────┘
```

- **ALB** 负责路径路由，将 `/sse`、`/health` 分发到后端，其余到前端
- **Nginx** 仅做静态文件托管和 SPA fallback，不做 API 代理

---

## 5. 本地开发

### 5.1 后端

```bash
# 加载环境变量
source load-env.sh

# 运行（热重载使用 air）
go run main.go

# 或使用 air 热重载（需安装 air）
air
```

后端监听端口：`8010`（硬编码）

### 5.2 前端

```bash
cd ui
yarn install
yarn dev
```

前端开发服务器：`http://localhost:5173`

### 5.3 Docker Compose 本地部署

```bash
# 一键部署（会检查 .env、构建镜像、启动容器）
./deploy.sh

# 或手动
docker compose up -d --build

# 查看日志
docker compose logs -f
docker compose logs -f backend
docker compose logs -f frontend
```

| 容器 | 主机端口 | 容器端口 |
|------|---------|---------|
| `ads-chat-backend` | 8010 | 8010 |
| `ads-chat-frontend` | 8020 | 80 |

---

## 6. 部署（AWS ECS）

### 6.1 部署步骤

**第一步：构建镜像并推送到 ECR**

```bash
# 构建前后端镜像并推送（默认不使用缓存）
bash build-and-push.sh

# 只构建后端
bash build-and-push.sh --backend

# 只构建前端
bash build-and-push.sh --frontend

# 使用缓存加速构建
bash build-and-push.sh --use-cache

# 查看帮助
bash build-and-push.sh --help
```

**第二步：在 ECS 中发布新版本**

镜像推送到 ECR 后，进入 AWS 控制台 ECS 服务，强制发布新部署：
1. 打开 AWS Console → ECS → 对应集群
2. 选择对应的 Service
3. 点击「更新服务」（Update Service）
4. 勾选「强制新部署」（Force new deployment）
5. 点击更新，ECS 会自动拉取最新的 `latest` 镜像并滚动更新

或使用 CLI：
```bash
aws ecs update-service \
  --cluster <cluster-name> \
  --service <service-name> \
  --force-new-deployment \
  --region ap-southeast-1
```

### 6.2 build-and-push.sh 执行流程

1. 加载 `.env.proxy` 代理配置（如有）
2. 检查 AWS CLI 和 Docker 是否可用
3. 登录 AWS ECR
4. 拷贝 DocumentDB CA 证书到项目根目录
5. 使用 `docker buildx` 构建 `linux/arm64` 镜像
6. 推送镜像到 ECR（buildx 模式下构建和推送一步完成）
7. 清理临时证书文件

### 6.3 ECR 镜像信息

| 镜像 | ECR 地址 |
|------|---------|
| 后端 | `376129842073.dkr.ecr.ap-southeast-1.amazonaws.com/agents4ads/ads-chat-api:latest` |
| 前端 | `376129842073.dkr.ecr.ap-southeast-1.amazonaws.com/agents4ads/ads-chat-ui:latest` |

| 配置项 | 值 |
|--------|-----|
| AWS 区域 | `ap-southeast-1` |
| 目标平台 | `linux/arm64` |
| 构建工具 | Docker buildx（支持跨平台） |

### 6.4 前置条件

- AWS CLI 已配置有效凭证
- IAM 用户/角色具有 ECR 推送权限
- Docker 已安装且运行，支持 buildx
- DocumentDB CA 证书存在于 `/Users/shiyanxun/Documents/minusai/global-bundle.pem`（无证书时脚本会创建空文件）

---

## 7. Docker 镜像说明

### 7.1 后端（`Dockerfile.backend`）

**构建阶段**（`golang:1.25-alpine`）：
- 使用阿里云镜像源加速
- Go 代理：`goproxy.cn`
- 编译参数：`CGO_ENABLED=0 GOOS=linux GOARCH=arm64`
- 优化标志：`-trimpath -ldflags="-s -w"`（去除调试信息，减小体积）

**运行阶段**（`alpine:latest`）：
- 仅包含编译后的二进制文件和 CA 证书
- 暴露端口：8010

### 7.2 前端（`ui/Dockerfile`）

**构建阶段**（`node:20-alpine`）：
- Yarn 镜像源：`registry.npmmirror.com`
- 支持构建参数 `VITE_SSE_URL` 注入后端地址
- 生产构建自动移除 `console` 和 `debugger`

**运行阶段**（`nginx:alpine`）：
- 自定义 entrypoint 支持运行时环境变量注入
- SPA 路由 fallback + Gzip 压缩 + 静态资源长缓存
- 暴露端口：80

---

## 8. 端口使用

| 端口 | 用途 | 环境 |
|------|------|------|
| 8010 | Go 后端（Fiber） | 所有环境 |
| 8020 | 前端（Docker Compose 映射到 Nginx 80） | Docker 本地部署 |
| 80 | 前端（Nginx，容器内部端口） | Docker / ECS |
| 5173 | 前端开发服务器（Vite） | 本地开发 |

---

## 9. 健康检查

后端提供健康检查端点：

```
GET /health → 200 "OK"
```

Docker Compose 中配置了自动健康检查：每 30 秒检查一次，超时 10 秒，3 次失败后标记为不健康。

---

## 10. 常见运维操作

### 10.1 日常更新部署

```bash
# 1. 拉取最新代码
git pull

# 2. 构建并推送镜像到 ECR
bash build-and-push.sh

# 3. 在 ECS 控制台中强制新部署
#    或使用 CLI:
aws ecs update-service \
  --cluster <cluster-name> \
  --service <service-name> \
  --force-new-deployment \
  --region ap-southeast-1
```

### 10.2 只更新后端/前端

```bash
# 只更新后端
bash build-and-push.sh --backend

# 只更新前端
bash build-and-push.sh --frontend

# 然后在 ECS 强制新部署
```

### 10.3 Docker Compose 本地运维

```bash
# 查看容器状态
docker compose ps

# 查看日志
docker compose logs -f backend
docker compose logs -f frontend

# 重启
docker compose restart

# 停止并清理
docker compose down --remove-orphans
```

### 10.4 检查 ECR 镜像

```bash
# 查看后端镜像
aws ecr describe-images \
  --repository-name agents4ads/ads-chat-api \
  --region ap-southeast-1

# 查看前端镜像
aws ecr describe-images \
  --repository-name agents4ads/ads-chat-ui \
  --region ap-southeast-1
```

---

## 11. 故障排查

| 问题 | 可能原因 | 解决方法 |
|------|---------|---------|
| `build-and-push.sh` ECR 登录失败 | AWS 凭证过期 | `aws configure` 重新配置或刷新临时凭证 |
| Docker buildx 构建失败 | buildx builder 未创建 | `docker buildx create --use --name multiarch-builder` |
| 镜像推送失败 | 无 ECR 推送权限 | 检查 IAM 策略是否包含 `ecr:PutImage` 等权限 |
| ECS 部署后服务不可用 | 健康检查失败 | 查看 ECS 任务日志，确认 `/health` 端点正常 |
| 后端启动报 MongoDB 错误 | DocumentDB 连接失败 | 检查 `DOCUMENT_DB_URI` 和 TLS 证书；不影响服务运行（消息不持久化） |
| 前端页面空白 | SPA 路由未正确配置 | 检查 Nginx `try_files` 配置 |
| CORS 错误 | `ALLOW_ORIGINS` 未正确配置 | 在 ECS 任务定义中检查环境变量 |
| 构建慢 | 网络问题或未使用缓存 | 配置 `.env.proxy` 代理；使用 `--use-cache` 参数 |

---

## 12. 项目目录结构

```
Ads-Chat/
├── main.go                    # 应用入口
├── formulas.go                # 创意公式数据
├── go.mod / go.sum            # Go 依赖
├── sse/                       # SSE 核心服务
│   ├── server.go              # 请求处理 & AI 编排
│   ├── session.go             # 会话管理
│   ├── system_prompt.go       # AI 系统提示词
│   ├── formula_overview.go    # 创意公式
│   ├── style.go               # 风格选项
│   └── json_repair.go         # 流式 JSON 修复
├── repos/                     # 数据持久层
│   ├── mongodb.go             # MongoDB 连接
│   └── message_repo.go        # 消息 CRUD
├── tools/                     # AI 工具
│   ├── userinput.go           # 用户输入工具
│   └── duckduckgo_search.go   # 搜索工具
├── ui/                        # React 前端
│   ├── src/
│   │   ├── AppSSE.jsx         # 主对话组件
│   │   └── main.jsx           # 入口
│   ├── package.json
│   ├── vite.config.js
│   ├── Dockerfile             # 前端 Docker 构建
│   └── nginx-static.conf      # Nginx 配置
├── Dockerfile.backend         # 后端 Docker 构建
├── docker-compose.yml         # 本地编排
├── build-and-push.sh          # ECR 构建推送脚本
├── deploy.sh                  # 本地 Docker 部署脚本
├── load-env.sh                # 环境变量加载
├── .env                       # 环境变量（不应提交到 Git）
├── .env.proxy                 # 代理配置（可选）
├── env.example                # 环境变量模板
├── global-bundle.pem          # DocumentDB CA 证书（构建时临时拷贝）
└── .air.toml                  # Go 热重载配置
```
