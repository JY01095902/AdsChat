#!/bin/bash

# 部署脚本
set -e

echo "🚀 开始部署 Ads-Chat 到测试环境..."

# 检查 .env 文件
if [ ! -f .env ]; then
    echo "⚠️  未找到 .env 文件，从 .env.example 创建..."
    cp .env.example .env
    echo "📝 请编辑 .env 文件，填入必要的环境变量"
    exit 1
fi

# 加载环境变量
export $(cat .env | grep -v '^#' | xargs)

# 检查必要的环境变量
if [ -z "$OPENAI_API_KEY" ]; then
    echo "❌ 错误: OPENAI_API_KEY 未设置"
    exit 1
fi

# 停止并删除旧容器
echo "🛑 停止并删除旧容器..."
# 先尝试正常停止
docker compose down --remove-orphans 2>/dev/null || true
# 强制删除可能残留的容器（即使已经停止）
docker rm -f ads-chat-backend ads-chat-frontend 2>/dev/null || true
# 再次确保清理（处理网络等情况）
docker compose down --remove-orphans 2>/dev/null || true

# 检查并设置 buildx（用于跨平台构建）
echo "🔧 检查 Docker buildx 支持..."
if ! docker buildx version > /dev/null 2>&1; then
    echo "⚠️  警告: Docker buildx 不可用，跨平台构建可能无法正常工作"
    echo "   如果本地和服务器的 CPU 架构不同，建议启用 buildx"
fi

# 构建镜像
# 注意：如果使用 platform 参数且 Docker 支持 buildx，会自动进行跨平台构建
# 如果构建失败，可能需要启用 buildx: docker buildx create --use
# 
# 构建选项说明：
# - 默认：使用缓存（依赖文件未变化时不会重新下载）
# - 如需强制重新构建：添加 --no-cache 参数
# - 环境变量 BUILD_NO_CACHE=1 可以控制是否使用缓存
echo "🔨 构建 Docker 镜像（目标平台在 docker-compose.yml 中指定）..."
if [ "${BUILD_NO_CACHE:-}" = "1" ]; then
    echo "⚠️  使用 --no-cache 模式（会重新下载所有依赖，构建时间较长）"
    docker compose build --no-cache
else
    echo "✅ 使用缓存模式（依赖文件未变化时会复用缓存，加快构建速度）"
    docker compose build
fi

# 启动服务（后台模式）
echo "▶️  启动服务（后台运行）..."
docker compose up -d

# 等待服务启动
echo "⏳ 等待服务启动..."
sleep 5

# 检查服务状态
echo "📊 检查服务状态..."
docker compose ps

# 提示如何查看日志
echo ""
echo "✅ 服务已启动！"
echo "💡 查看日志命令: docker compose logs -f [服务名]"
echo "💡 查看所有日志: docker compose logs -f"
echo "💡 查看后端日志: docker compose logs -f backend"
echo "💡 查看前端日志: docker compose logs -f frontend"

