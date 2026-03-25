# Ads-Chat

广告系统的对话部分，基于 Go + React 的 SSE 流式聊天系统。

## 快速开始

### 前置要求

- Docker 和 Docker Compose 已安装
- 已获取 OPENAI_API_KEY
- MongoDB/DocumentDB 连接信息（可选，如果不需要保存消息）

### 部署步骤

#### 1. 配置环境变量

```bash
cp env.example .env
```

编辑 `.env` 文件，填入必要的环境变量：

```bash
OPENAI_API_KEY=your_openai_api_key
# 注意：端口已写死为 8010
ALLOW_ORIGINS=*

# MongoDB/DocumentDB 配置（可选）
DOCUMENT_DB_URI=mongodb://localhost:27017
DOCUMENT_DB_NAME=ads_chat
```

**如果使用 AWS DocumentDB**，需要额外配置 TLS 证书：

```bash
# 证书文件会从以下路径自动复制（构建脚本会处理）：
# /Users/shiyanxun/Documents/minusai/global-bundle.pem

# 如果该路径不存在，可以下载证书到该位置：
# wget -O /Users/shiyanxun/Documents/minusai/global-bundle.pem https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem

# 配置 DocumentDB URI（注意 tlsCAFile 路径为容器内路径）
DOCUMENT_DB_URI=mongodb://username:password@cluster.docdb.amazonaws.com:27017/?tls=true&tlsCAFile=/root/global-bundle.pem&readPreference=secondaryPreferred&retryWrites=false
DOCUMENT_DB_NAME=ads_chat
```

**注意**：
- 构建脚本会自动从 `/Users/shiyanxun/Documents/minusai/global-bundle.pem` 复制证书
- 如果该路径不存在，会创建空文件以确保构建成功
- 构建完成后会自动删除临时证书文件

#### 2. 启动服务

```bash
# 使用 Docker Compose
docker compose up -d --build

# 或使用部署脚本
chmod +x deploy.sh
./deploy.sh
```

#### 3. 访问应用

- 前端: http://localhost:8020
- 后端 API: http://localhost:8010
- 健康检查: http://localhost:8010/health

## 项目结构

```
Ads-Chat/
├── main.go                 # 主入口
├── sse/                    # SSE 服务器实现
│   ├── server.go          # SSE 处理逻辑
│   ├── session.go         # 会话管理
│   └── system_prompt.go   # 系统提示词
├── repos/                  # 数据仓库
│   ├── message_repo.go    # 消息仓库
│   └── mongodb.go         # MongoDB 连接
├── tools/                  # 工具函数
├── ui/                     # 前端 React 应用
└── docker-compose.yml      # Docker Compose 配置
```

## 常用命令

```bash
# 查看日志
docker compose logs -f

# 停止服务
docker compose down

# 重启服务
docker compose restart

# 进入容器
docker compose exec backend sh
```

## 环境变量说明

| 变量名 | 说明 | 必需 |
|--------|------|------|
| `OPENAI_API_KEY` | OpenAI API 密钥 | ✅ |
| `ALLOW_ORIGINS` | CORS 允许的来源 | ❌ (默认: *) |
| `DOCUMENT_DB_URI` | MongoDB/DocumentDB 连接字符串 | ❌ |
| `DOCUMENT_DB_NAME` | 数据库名称 | ❌ (默认: ads_chat) |

## 开发

### 本地开发

```bash
# 后端
go run main.go

# 前端
cd ui
yarn dev
```

## 更多信息

- 消息仓库使用说明：`repos/README.md`
- 系统提示词：`system_prompt.md`
