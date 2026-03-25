# Ads-Chat 项目交接文档

---

## 2. 技术架构

### 2.1 技术栈

| 层级 | 技术 | 版本 |
|------|------|------|
| 后端语言 | Go | 1.25.4 |
| Web 框架 | Fiber v3 (基于 fasthttp) | v3.0 |
| AI/LLM | Cloudwego Eino + OpenAI | GPT-5 |
| 数据库 | MongoDB / AWS DocumentDB | mongo-driver v1.13 |
| 前端框架 | React | 19.2.0 |
| UI 组件库 | Ant Design | 6.1.0 |
| 构建工具 | Vite | 7.2.4 |
| 容器化 | Docker + Docker Compose | - |
| Web 服务器 | Nginx (前端静态资源) | Alpine |

### 2.2 系统架构

```
┌─────────────────────────────────────────────────────────┐
│                      用户浏览器                          │
│                  React + Ant Design                      │
└──────────────┬──────────────────────┬───────────────────┘
               │ POST /sse            │ SSE Stream
               ▼                      │
┌──────────────────────────────────────────────────────────┐
│                    Nginx (端口 8020)                      │
│               静态资源服务 + SPA 路由                      │
└──────────────────────────────────────────────────────────┘
               │
               ▼ (ALB / 直连)
┌──────────────────────────────────────────────────────────┐
│                 Go Backend (端口 8010)                     │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐               │
│  │ Fiber v3 │  │ SSE 处理  │  │ 会话管理  │               │
│  │ HTTP 路由 │→│ 流式输出   │  │ sync.Map │               │
│  └──────────┘  └────┬─────┘  └──────────┘               │
│                     │                                     │
│  ┌──────────────────▼──────────────────────┐             │
│  │          Cloudwego Eino (LLM 编排)       │             │
│  │  ┌─────────┐  ┌──────────┐  ┌────────┐ │             │
│  │  │ OpenAI  │  │ Tool     │  │ 消息   │  │             │
│  │  │ GPT-5   │  │ Calling  │  │ 历史   │  │             │
│  │  └─────────┘  └─────┬────┘  └────────┘ │             │
│  └──────────────────────┼──────────────────┘             │
│                         │                                 │
│  ┌──────────────────────▼──────────────────┐             │
│  │              工具层 (tools/)              │             │
│  │  ┌────────────┐  ┌───────────────────┐  │             │
│  │  │ SaveUser   │  │ DuckDuckGo Search │  │             │
│  │  │ Input      │  │ (网络搜索)         │  │             │
│  │  └────────────┘  └───────────────────┘  │             │
│  └─────────────────────────────────────────┘             │
└──────────────────────────┬───────────────────────────────┘
                           │
                           ▼
┌──────────────────────────────────────────────────────────┐
│            MongoDB / AWS DocumentDB (可选)                │
│                Collection: ai-messages                    │
└──────────────────────────────────────────────────────────┘
```

### 2.3 请求处理流程

```
1. 用户发送消息 → POST /sse (带 session_id 查询参数)
2. Fiber 接收请求 → CORS 中间件处理
3. 解析请求体 → 恢复/创建会话
4. 用户消息存入会话历史 + 持久化到 MongoDB
5. 调用 OpenAI GPT-5 (启用 Tool Calling)
6. 流式输出 → SSE 事件推送到前端
7. 若触发 Tool Call → 执行工具 → 结果加入历史 → 再次调用 AI
8. 循环直到无 Tool Call → 发送 done 事件 → 关闭连接
```

### 2.4 关键设计决策

| 决策 | 选择 | 原因 |
|------|------|------|
| 实时通信协议 | SSE (非 WebSocket) | 单向流式足够，实现简单，HTTP 兼容性好 |
| 会话存储 | 内存 (sync.Map) + MongoDB | 内存保证性能，MongoDB 保证持久化和会话恢复 |
| AI 框架 | Cloudwego Eino | 支持 Tool Calling、流式输出，Go 生态原生 |
| 数据库可选 | MongoDB 非必需 | 应用可在无数据库时运行，降低部署门槛 |
| 流式协议 | 混合流式 Block | TextBlock 逐 token 流式，其他 Block 完整输出 |

---

## 3. 代码仓库与分支管理

### 3.1 仓库信息

- **仓库地址**: GitHub（minus-ai-org 组织下）
- **主分支**: `main` (生产环境)
- **开发分支**: `dev` (日常开发)

### 3.2 分支策略

```
main ────────────────────────────────── 生产环境
  │
  └── dev ───────────────────────────── 日常开发
        │
        └── dev-xxx (feature/fix) ───── 功能分支
```

- 功能开发从 `dev` 拉取分支，完成后 PR 合并回 `dev`
- `dev` 验证通过后 PR 合并到 `main`

### 3.3 代码规范

- **后端**: Go 标准规范，日志使用中文前缀标识模块（如 `[AI处理]`、`[流式输出]`、`[数据库保存]`）
- **前端**: React 函数组件 + Hooks，ESLint 检查
- **提交信息**: 中文描述，简要说明变更内容

---

## 4. 环境与部署

### 4.1 环境变量（完整清单）

项目涉及的全部环境变量分为以下几类：

#### 4.1.1 后端应用环境变量（`.env` 文件配置）

| 变量名 | 说明 | 必需 | 默认值 | 代码引用 |
|--------|------|------|--------|----------|
| `OPENAI_API_KEY` | OpenAI API 密钥，用于 AI 对话 | **是** | 无 | `sse/server.go:120` |
| `ALLOW_ORIGINS` | CORS 允许的来源域名，支持逗号分隔多个域名 | 否 | `*`（允许所有来源） | `main.go:27` |
| `DOCUMENT_DB_URI` | MongoDB / AWS DocumentDB 连接字符串 | 否 | 空（不连接数据库，消息仅存内存） | `repos/mongodb.go:26` |
| `DOCUMENT_DB_NAME` | 数据库名称 | 否 | `ads_chat` | `repos/mongodb.go:31` |

> 以上 4 个是 Go 代码中通过 `os.Getenv()` 读取的全部环境变量。

#### 4.1.2 Docker Compose 容器级环境变量

| 变量名 | 说明 | 必需 | 默认值 | 配置位置 |
|--------|------|------|--------|----------|
| `GOMAXPROCS` | Go 运行时最大并行线程数 | 否 | `0`（使用全部 CPU） | `docker-compose.yml:16` |
| `GOGC` | Go GC 触发百分比，增大可减少 GC 频率但增加内存 | 否 | `100` | `docker-compose.yml:17` |

#### 4.1.3 前端环境变量

| 变量名 | 说明 | 必需 | 默认值 | 注入方式 |
|--------|------|------|--------|----------|
| `VITE_SSE_URL` | 后端 SSE 接口的完整 URL | 否 | 空（开发环境自动使用 `http://localhost:8010`，生产环境使用 `window.location.origin` 相对路径） | 构建时通过 `--build-arg` 注入，或运行时通过 Nginx 替换 `window.__APP_CONFIG__` 注入 |

> 前端 URL 解析逻辑见 `ui/src/utils/url.js`：开发环境固定连接 `localhost:8010`；生产环境优先使用 `VITE_SSE_URL`，若未配置则通过 ALB 相对路径路由到后端。

#### 4.1.4 构建脚本环境变量（`build-and-push.sh`）

| 变量名 | 说明 | 必需 | 默认值 |
|--------|------|------|--------|
| `USE_BUILDX` | 是否使用 Docker buildx 进行跨平台构建 | 否 | `true` |
| `PLATFORM` | Docker 构建目标平台 | 否 | `linux/arm64` |
| `BUILD_NO_CACHE` | 设为 `1` 时强制不使用缓存构建（用于 `deploy.sh`） | 否 | 空（使用缓存） |

#### 4.1.5 网络代理环境变量（`.env.proxy` 文件，仅本地构建加速用）

| 变量名 | 说明 |
|--------|------|
| `http_proxy` | HTTP 代理地址 |
| `https_proxy` | HTTPS 代理地址 |
| `all_proxy` | SOCKS5 代理地址 |
| `HTTP_PROXY` | HTTP 代理地址（大写形式） |
| `HTTPS_PROXY` | HTTPS 代理地址（大写形式） |

> `.env.proxy` 仅在本地构建 Docker 镜像时使用，用于加速网络下载。服务器部署不需要配置。

#### 4.1.6 配置步骤

```bash
# 1. 复制环境变量模板
cp env.example .env

# 2. 编辑 .env，填入实际值（至少配置 OPENAI_API_KEY）
vim .env

# 3. 如果需要代理加速构建（可选）
cp .env.proxy.example .env.proxy
vim .env.proxy
```

**`.env` 文件示例：**
```bash
# [必填] OpenAI API 密钥
OPENAI_API_KEY=sk-xxxxxxxxxxxxxxxxxxxxxxxx

# [选填] CORS 允许的来源（多个域名用逗号分隔，默认允许所有）
ALLOW_ORIGINS=*

# [选填] MongoDB/DocumentDB 配置（不配置则消息不持久化）
# 本地 MongoDB：
DOCUMENT_DB_URI=mongodb://localhost:27017
DOCUMENT_DB_NAME=ads_chat

# AWS DocumentDB（需要 TLS）：
# DOCUMENT_DB_URI=mongodb://user:pass@cluster.docdb.amazonaws.com:27017/?tls=true&tlsCAFile=/root/global-bundle.pem&readPreference=secondaryPreferred&retryWrites=false
# DOCUMENT_DB_NAME=ads_chat
```

### 4.2 如何启动（本地开发）

#### 前置要求

| 工具 | 版本要求 | 用途 |
|------|----------|------|
| Go | >= 1.25 | 后端编译运行 |
| Node.js | >= 20 | 前端构建 |
| Yarn | >= 1.22 | 前端包管理 |
| Air | 最新版 | Go 热重载（可选） |

#### 后端启动

```bash
# 方式 1：直接运行
source load-env.sh && go run main.go

# 方式 2：热重载（推荐，代码保存后自动重启）
air
# air 会自动通过 .air.toml 中配置的 load-env.sh 加载环境变量
```

- 启动端口：**8010**（写死在 `main.go:81`，不可通过环境变量修改）
- 健康检查：`GET http://localhost:8010/health` → 返回 `OK`
- SSE 端点：`POST http://localhost:8010/sse`

> `load-env.sh` 会按顺序加载 `.env.proxy`（如果存在）和 `.env`，并将变量导出到当前 shell。

#### 前端启动

```bash
cd ui
yarn install    # 首次或依赖变更时
yarn dev        # 启动开发服务器
```

- 启动端口：**5173**（Vite 默认）
- 开发环境自动连接后端 `http://localhost:8010`（见 `ui/src/utils/url.js:30`）

#### 前后端联调

本地开发时，前端（5173）和后端（8010）分别启动，前端通过 `url.js` 中的逻辑自动将请求发送到 `http://localhost:8010`，无需额外配置代理。

### 4.3 如何部署

#### 方式 1：Docker Compose 本地/服务器部署

```bash
# 1. 配置环境变量
cp env.example .env && vim .env

# 2. 构建并启动
docker compose up -d --build

# 3. 验证服务
curl http://localhost:8010/health   # 应返回 OK
open http://localhost:8020           # 前端页面
```

服务端口：
- 后端 API：`http://localhost:8010`
- 前端页面：`http://localhost:8020`

#### 方式 2：使用 deploy.sh 一键部署

```bash
chmod +x deploy.sh
./deploy.sh
```

该脚本执行流程：
1. 检查 `.env` 文件是否存在（不存在则从 `env.example` 复制并退出）
2. 检查 `OPENAI_API_KEY` 是否已配置
3. 停止并删除旧容器（`docker compose down` + 强制清理残留）
4. 构建 Docker 镜像（默认使用缓存，设置 `BUILD_NO_CACHE=1` 可强制重建）
5. 启动服务（后台模式）
6. 等待 5 秒后显示服务状态

#### 方式 3：构建镜像推送 ECR → 部署到 AWS ECS（生产环境）

生产环境部署在 **AWS ECS (Elastic Container Service)** 上，流程为：本地构建镜像 → 推送 ECR → ECS 拉取新镜像运行。

**Step 1：构建并推送镜像到 ECR**

```bash
# 前置：确保 AWS CLI 已配置且有 ECR 权限
aws configure

# 构建并推送（前后端一起）
./build-and-push.sh

# 仅构建后端
./build-and-push.sh --backend

# 仅构建前端
./build-and-push.sh --frontend

# 使用缓存加速（默认不使用缓存）
./build-and-push.sh --use-cache
```

ECR 镜像地址：
- 后端：`376129842073.dkr.ecr.ap-southeast-1.amazonaws.com/agents4ads/ads-chat-api:latest`
- 前端：`376129842073.dkr.ecr.ap-southeast-1.amazonaws.com/agents4ads/ads-chat-ui:latest`

**Step 2：在 ECS 上更新服务**

镜像推送到 ECR 后，需要在 ECS 上触发新部署以拉取最新镜像：

```bash
# 强制 ECS 服务重新部署（拉取最新 latest 镜像）
aws ecs update-service \
  --cluster <cluster-name> \
  --service <service-name> \
  --force-new-deployment \
  --region ap-southeast-1
```

或在 AWS Console 操作：**ECS → Clusters → 选择集群 → Services → 选择服务 → Update → 勾选 "Force new deployment" → 确认**。

> **注意**：
> - ECS 任务定义 (Task Definition) 和服务 (Service) 通过 **AWS Console** 管理，代码仓库中不包含这些配置文件。
> - 生产环境的环境变量（`OPENAI_API_KEY`、`DOCUMENT_DB_URI` 等）在 ECS 任务定义中配置，而非通过 `.env` 文件注入。
> - ECS 使用 ALB 做负载均衡和路径路由，将请求分发到前后端容器。

#### DocumentDB TLS 证书处理

使用 AWS DocumentDB 时需要 TLS 证书：

```bash
# 下载证书（如果不存在）
wget -O /Users/shiyanxun/Documents/minusai/global-bundle.pem \
  https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem
```

- `build-and-push.sh` 会自动从上述路径复制证书到项目根目录，构建完成后自动清理
- 证书在容器内的路径：`/root/global-bundle.pem` 和 `/home/ubuntu/docdb/global-bundle.pem`
- 如果不使用 DocumentDB，可以创建空文件：`touch global-bundle.pem`

### 4.4 Docker 构建细节

**后端 (`Dockerfile.backend`)：**
- 多阶段构建：`golang:1.25-alpine`（编译） → `alpine:latest`（运行）
- 目标架构：`linux/arm64`（默认，需在 `Dockerfile.backend:39` 修改 `GOARCH` 切换为 `amd64`）
- 使用阿里云镜像加速：Alpine APK（`mirrors.aliyun.com`）+ Go 模块（`goproxy.cn`）
- 编译选项：`CGO_ENABLED=0`（静态链接）、`-trimpath -ldflags="-s -w"`（减小二进制体积）

**前端 (`ui/Dockerfile`)：**
- 多阶段构建：`node:20-alpine`（构建） → `nginx:alpine`（静态服务）
- 支持运行时环境变量注入：通过 `docker-entrypoint.sh` 脚本在 Nginx 启动前将 `VITE_SSE_URL` 替换到 `index.html` 的 `window.__APP_CONFIG__` 中
- Nginx 配置 (`nginx-static.conf`)：SPA 路由兜底、Gzip 压缩、静态资源长期缓存

### 4.5 服务器/云资源

| 资源 | 说明 | 区域 |
|------|------|------|
| AWS ECS | 容器编排服务，运行前后端容器（生产环境） | ap-southeast-1 |
| AWS ECR | Docker 镜像仓库，存储前后端镜像 | ap-southeast-1 |
| AWS ALB | 应用负载均衡，路径路由到 ECS 中的前后端容器 | ap-southeast-1 |
| AWS DocumentDB | 数据库（兼容 MongoDB，TLS 加密） | ap-southeast-1 |
| TLS 证书 | DocumentDB 连接证书 | 本地路径：`/Users/shiyanxun/Documents/minusai/global-bundle.pem` |

> ECS 任务定义和服务配置通过 AWS Console 管理，环境变量在任务定义中设置。

---

## 5. 核心模块说明

### 5.1 项目目录结构

```
Ads-Chat/
├── main.go                          # 应用入口：初始化 MongoDB、HTTP Server、SSE Handler
├── formulas.go                      # 创意公式定义（硬编码 JSON 数据）
├── go.mod / go.sum                  # Go 依赖管理
│
├── sse/                             # SSE 服务核心
│   ├── server.go                    # 核心处理逻辑（~1375 行）
│   ├── session.go                   # 会话管理（ChatSession / SessionManager）
│   ├── system_prompt.go             # AI 系统提示词（5 阶段工作流）
│   ├── formula_overview.go          # 创意公式详情与 Demo 视频
│   ├── style.go                     # 风格选项与示例图片
│   ├── json_repair.go              # 流式 JSON 修复工具
│   └── json_repair_test.go         # JSON 修复单元测试
│
├── repos/                           # 数据持久化层
│   ├── mongodb.go                   # MongoDB 连接、TLS 配置、连接池
│   └── message_repo.go             # 消息 CRUD 操作
│
├── tools/                           # AI 工具集成
│   ├── userinput.go                # 用户输入保存/读取工具
│   └── duckduckgo_search.go        # DuckDuckGo 搜索工具
│
├── ui/                              # React 前端
│   ├── src/
│   │   ├── AppSSE.jsx              # 主聊天组件（核心 UI）
│   │   ├── main.jsx                # React 入口
│   │   ├── streamingBlockParser.js # 流式 JSON 解析器
│   │   ├── formatOptions.js        # 下拉选项数据
│   │   ├── utils/
│   │   │   ├── contentBlockRenderer.js  # ContentBlock 渲染器
│   │   │   ├── url.js                   # URL/环境配置
│   │   │   ├── upload.js                # 文件上传
│   │   │   └── fileValidation.js        # 文件校验
│   │   └── hooks/
│   │       └── useImageUpload.js        # 图片上传 Hook
│   ├── package.json / yarn.lock
│   ├── vite.config.js
│   ├── nginx-static.conf           # Nginx 配置
│   └── Dockerfile                   # 前端 Docker 构建
│
├── docker-compose.yml               # 多服务编排
├── Dockerfile.backend               # 后端 Docker 构建
├── deploy.sh                        # 一键部署脚本
├── build-and-push.sh                # ECR 构建推送脚本
├── load-env.sh                      # 环境变量加载脚本
├── .env / env.example               # 环境变量配置
└── .air.toml                        # Go 热重载配置
```

### 5.2 核心模块详解

#### `sse/server.go` — SSE 核心处理

项目中最核心的文件，负责：
- 接收 HTTP POST 请求，建立 SSE 连接
- 管理 AI 对话循环（消息 → AI 调用 → Tool Calling → 再次调用）
- 流式输出 ContentBlock JSON 到前端
- 流式 JSON 修复（处理 AI 输出的不完整 JSON）
- 消息持久化（异步保存到 MongoDB）
- 会话恢复（从 MongoDB 加载历史消息）

核心方法：
- `HandleSSE()` — 请求入口
- `collectStreamMessage()` — 收集 AI 流式输出并实时推送 SSE
- `invokeTools()` — 执行 AI 调用的工具
- `convertSchemaMessageToFrontendFormat()` — 消息格式转换

#### `sse/session.go` — 会话管理

- `ChatSession` — 单个会话，维护消息历史（最多 500 条）
- `SessionManager` — 线程安全的会话池（基于 `sync.Map`）
- 自动清理过期会话：30 分钟不活跃则删除，每 5 分钟检查一次

#### `sse/system_prompt.go` — AI 系统提示词

定义 AI 的 5 阶段对话工作流：
1. **选择模式** — 快速体验 vs 深度流程
2. **MVP 信息** — 品牌、产品、目标类型
3. **产品理解** — 受众、场景、功能、卖点
4. **视频创意** — 概念、故事、角色、氛围
5. **设置** — 语言、画面比例、风格、创意公式

#### `repos/` — 数据持久化

- `mongodb.go` — MongoDB 连接初始化，支持 TLS（AWS DocumentDB）
- `message_repo.go` — 消息的增删改查，按 `request_started_time` + `created_time` 排序

#### `tools/` — AI 工具

- `SaveUserInput` — 将用户表单数据（品牌、产品、图片等）存入会话内存
- `GetUserInput` — 读取已保存的用户数据
- `DuckDuckGoSearch` — 联网搜索，最多返回 10 条结果

#### `ui/src/AppSSE.jsx` — 前端主组件

核心功能：
- SSE 事件接收与解析
- 消息列表渲染（支持多种 ContentBlock 类型）
- 用户输入表单（品牌、产品、卖点等）
- 图片上传
- ChoiceBlock 交互（Radio/Checkbox）
- 会话恢复（localStorage 存储 session_id）

#### `ui/src/streamingBlockParser.js` — 流式解析器

负责增量解析后端推送的 JSON 片段，从不完整的 JSON 中提取文本内容，实现"打字机"效果。

---

## 6. 数据库

### 6.1 数据库类型

- **主要**: MongoDB / AWS DocumentDB (兼容 MongoDB 协议)
- **可选性**: 数据库为可选组件，不配置时应用仍可正常运行（消息仅存内存，不持久化）
- **连接方式**: mongo-driver v1.13，支持连接池

### 6.2 TLS 连接 (AWS DocumentDB)

DocumentDB 需要 TLS 连接，证书路径：
- 本地：`/Users/shiyanxun/Documents/minusai/global-bundle.pem`
- 容器内：`/root/global-bundle.pem`

连接字符串示例：
```
mongodb://user:pass@cluster.docdb.amazonaws.com:27017/?tls=true&tlsCAFile=/root/global-bundle.pem&readPreference=secondaryPreferred&retryWrites=false
```

### 6.3 数据模型

**Collection: `ai-messages`**

```
Message {
  _id: ObjectID                     // MongoDB 自动生成
  user_id: string                   // 用户标识
  session_id: string                // 会话 ID (UUID)
  request_id: string                // 请求 ID（用于关联同一轮对话的多条消息）
  role: string                      // "user" | "assistant" | "tool" | "system"
  content: ContentBlock[]           // 富文本内容块数组
  tool_calls: ToolCall[]            // AI 工具调用信息
  tool_call_id: string              // 工具调用 ID（tool 类型消息）
  tool_name: string                 // 工具名称（tool 类型消息）
  is_final: bool                    // 是否为最终输出
  created_time: timestamp           // 创建时间
  updated_time: timestamp           // 更新时间
  request_started_time: timestamp   // 请求开始时间（用于排序）
  status: string                    // "streaming" | "completed" | "aborted"
  model: string                     // 使用的模型（如 "gpt-5"）
  provider: string                  // 服务商（如 "openai"）
  metadata: object                  // 可扩展元数据
}
```

**ContentBlock 类型：**

| 类型 | 字段 | 说明 |
|------|------|------|
| `text` | `text` | 文本内容（支持 Markdown） |
| `image` | `image_url`, `thumbnail_url`, `alt` | 图片 |
| `video` | `video_url`, `poster`, `aria_label` | 视频 |
| `audio` | `audio_url`, `title` | 音频 |
| `action` | `label`, `action`, `value` | 交互按钮（open_url/submit/copy） |
| `choice` | `title`, `options[]`, `multiple`, `selected[]` | 选择题 |
| `collapse` | `summary`, `content[]` | 折叠面板（可嵌套） |
| `trigger` | `action` | 触发动作（如 start_production） |
| `thinking` | `text` | 思考中状态（最终会被移除） |

### 6.4 数据库操作

| 操作 | 方法 | 说明 |
|------|------|------|
| 创建 | `SaveMessage()` | 保存新消息 |
| 按会话查询 | `FindBySessionID()` | 按 session_id 查询，排序：request_started_time → created_time |
| 按 ID 查询 | `FindByID()` | 单条消息查找 |
| 更新 | `UpdateMessageByID()` | 流式过程中更新消息内容和状态 |

### 6.5 数据迁移

当前无数据库迁移机制。Collection 和索引在首次写入时自动创建（MongoDB 默认行为）。如需手动创建索引，建议对 `session_id` 和 `created_time` 建立复合索引以优化查询性能。

---

## 7. 第三方服务与依赖

### 7.1 核心外部服务

| 服务 | 用途 | 配置方式 |
|------|------|----------|
| **OpenAI API** | AI 对话、Tool Calling（使用 GPT-5 模型） | 环境变量 `OPENAI_API_KEY` |
| **DuckDuckGo** | AI 联网搜索能力 | 无需 API Key，通过 Eino 扩展集成 |
| **AWS DocumentDB** | 消息持久化存储 | 环境变量 `DOCUMENT_DB_URI` |
| **AWS ECR** | Docker 镜像仓库 | AWS CLI 认证 |
| **AWS ALB** | 负载均衡与路径路由 | AWS 控制台配置 |

### 7.2 Go 依赖库

| 库 | 用途 |
|----|------|
| `github.com/gofiber/fiber/v3` | HTTP Web 框架 |
| `github.com/cloudwego/eino` | LLM 编排框架（Tool Calling、模型抽象） |
| `github.com/cloudwego/eino-ext` | Eino 扩展（OpenAI 集成、DuckDuckGo 搜索） |
| `go.mongodb.org/mongo-driver` | MongoDB 驱动 |
| `github.com/google/uuid` | UUID 生成（会话 ID） |
| `github.com/valyala/fasthttp` | 高性能 HTTP 底层（Fiber 依赖） |

### 7.3 前端依赖库

| 库 | 用途 |
|----|------|
| `react` / `react-dom` | UI 框架 |
| `antd` | Ant Design 组件库 |
| `vite` | 构建工具 |
| `eslint` | 代码检查 |

### 7.4 密钥管理

- **OpenAI API Key**: 存放在 `.env` 文件中，通过环境变量注入容器
- **DocumentDB 凭证**: 嵌入在连接字符串 `DOCUMENT_DB_URI` 中
- **TLS 证书**: 本地路径 `/Users/shiyanxun/Documents/minusai/global-bundle.pem`，构建时复制到镜像内
- **AWS 凭证**: 通过 `aws configure` 本地配置，用于 ECR 推送

> **注意**: `.env` 文件已在 `.gitignore` 中，不会提交到仓库。

---

## 8. 已知问题与待办

### 8.1 已知技术限制

| 问题 | 说明 | 影响 |
|------|------|------|
| 无认证机制 | 无 JWT/OAuth 等用户认证，user_id 由客户端传入 | 安全风险，不适用于公开访问 |
| 无限流控制 | AI 调用循环最多 10 次迭代，但无请求级别限流 | 高并发时可能导致 API 费用过高 |
| 会话内存限制 | 每个会话最多 500 条消息，超出后截断历史 | 长对话可能丢失早期上下文 |
| 平台架构绑定 | Docker 构建默认 ARM64，需手动改为 AMD64 | 部署到 x86 服务器需修改 Dockerfile |
| TLS 证书路径硬编码 | DocumentDB 证书路径固定 | 更换证书位置需修改构建脚本 |

### 8.2 代码层面注意点

- `sse/server.go` 约 1375 行，职责较重，包含了请求处理、AI 调用、流式输出、消息持久化等多种逻辑
- Tool Call 消息若 content 为空，传回 AI 时可能引发错误（代码中有相关注释）
- 流式 JSON 修复逻辑（`json_repair.go`）处理 AI 输出的不完整 JSON，属于脆弱逻辑

### 8.3 技术债务

- 前端 `AppSSE.jsx` 体积过大（76KB+），建议拆分为多个子组件
- 无单元测试覆盖（仅 `json_repair_test.go` 有测试）
- 无 API 文档（Swagger/OpenAPI）
- 无日志聚合和结构化日志（当前为控制台输出）
- 创意公式和风格数据硬编码在 Go 代码中，修改需重新编译部署

---

## 9. 运维与监控

### 9.1 健康检查

- **端点**: `GET /health` → 返回 `"OK"`
- **Docker 健康检查**: 每 30 秒检测一次，超时 10 秒，连续 3 次失败标记为不健康
```yaml
healthcheck:
  test: ["CMD", "wget", "-q", "--spider", "http://localhost:8010/health"]
  interval: 30s
  timeout: 10s
  retries: 3
```

### 9.2 日志查看

```bash
# 查看所有服务日志
docker compose logs -f

# 仅查看后端日志
docker compose logs -f backend

# 仅查看前端日志
docker compose logs -f frontend
```

后端日志使用中文前缀标识模块，便于过滤：
- `[AI处理]` — AI 调用相关
- `[流式输出]` — SSE 流式推送相关
- `[数据库保存]` — MongoDB 持久化相关
- `[会话恢复]` — 会话加载相关

### 9.3 常见故障排查

| 现象 | 可能原因 | 排查方式 |
|------|----------|----------|
| 前端无法连接后端 | CORS 配置错误 | 检查 `ALLOW_ORIGINS` 环境变量 |
| AI 无响应 | OpenAI API Key 无效或额度不足 | 检查 `OPENAI_API_KEY`，查看后端日志 |
| 消息不持久化 | MongoDB 连接失败 | 检查 `DOCUMENT_DB_URI`，TLS 证书是否正确 |
| 会话无法恢复 | MongoDB 未配置或连接断开 | 确认 DB 配置，检查 `[数据库保存]` 日志 |
| 流式输出卡住 | Nginx 缓冲未关闭 | 确认响应头包含 `X-Accel-Buffering: no` |
| 容器启动失败 | 端口冲突或镜像构建失败 | `docker compose ps` 查看状态，检查构建日志 |
| AI 回复格式异常 | JSON 解析失败 | 检查 `json_repair.go` 日志输出 |

### 9.4 常用运维命令

```bash
# 重启服务
docker compose restart

# 停止并清理
docker compose down

# 重新构建并启动
docker compose up -d --build

# 进入后端容器
docker compose exec backend sh

# 查看容器状态
docker compose ps

# 查看资源使用
docker stats
```

### 9.5 监控建议（当前未实现）

目前项目无专用监控系统，建议后续接入：
- **APM**: 接入 Datadog / CloudWatch 监控请求延迟和错误率
- **日志**: 使用 ELK 或 CloudWatch Logs 聚合结构化日志
- **告警**: 对健康检查失败、AI API 错误率设置告警
- **指标**: 追踪会话数、消息量、AI 调用次数与耗时
