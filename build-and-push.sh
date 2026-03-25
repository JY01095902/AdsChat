#!/bin/bash

# 构建并推送 Docker 镜像到 ECR
set -e

# 解析命令行参数
BUILD_BACKEND=false
BUILD_FRONTEND=false
NO_CACHE=true  # 默认不使用缓存，确保代码最新

# 如果没有参数，默认构建两者
if [ $# -eq 0 ]; then
    BUILD_BACKEND=true
    BUILD_FRONTEND=true
else
    while [[ $# -gt 0 ]]; do
        case $1 in
            --backend|-b)
                BUILD_BACKEND=true
                shift
                ;;
            --frontend|-f)
                BUILD_FRONTEND=true
                shift
                ;;
            --no-cache)
                NO_CACHE=true
                shift
                ;;
            --use-cache)
                NO_CACHE=false
                shift
                ;;
            --help|-h)
                echo "用法: $0 [选项]"
                echo ""
                echo "选项:"
                echo "  --backend, -b    只构建和推送后端镜像"
                echo "  --frontend, -f  只构建和推送前端镜像"
                echo "  --use-cache     使用缓存构建（默认不使用缓存，确保代码最新）"
                echo "  无参数          构建和推送前后端镜像（默认不使用缓存）"
                echo ""
                echo "示例:"
                echo "  $0                # 构建前后端（不使用缓存）"
                echo "  $0 --backend     # 只构建后端（不使用缓存）"
                echo "  $0 --frontend    # 只构建前端（不使用缓存）"
                echo "  $0 -b -f         # 构建前后端（显式指定，不使用缓存）"
                echo "  $0 --use-cache   # 使用缓存构建（加快构建速度）"
                exit 0
                ;;
            *)
                echo "未知参数: $1"
                echo "使用 --help 查看帮助信息"
                exit 1
                ;;
        esac
    done
fi

# 获取脚本所在目录
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# 加载代理环境变量（仅用于加速 Docker 构建）
# 使用 source 方式加载，确保正确处理包含空格和特殊字符的值
if [ -f .env.proxy ]; then
    echo "📋 正在加载代理配置 (.env.proxy)..."
    set -a  # 自动导出所有变量
    source .env.proxy
    set +a  # 关闭自动导出
    echo "✅ 代理配置已加载"
    echo ""
fi

# ECR 配置
AWS_REGION="ap-southeast-1"
AWS_ACCOUNT_ID="376129842073"
ECR_BACKEND_REPO="376129842073.dkr.ecr.ap-southeast-1.amazonaws.com/agents4ads/ads-chat-api"
ECR_FRONTEND_REPO="376129842073.dkr.ecr.ap-southeast-1.amazonaws.com/agents4ads/ads-chat-ui"

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}🚀 开始构建并推送 Docker 镜像...${NC}"

# 检查 AWS CLI 是否安装
if ! command -v aws &> /dev/null; then
    echo -e "${RED}❌ 错误: AWS CLI 未安装，请先安装 AWS CLI${NC}"
    exit 1
fi

# 检查 Docker 是否安装
if ! command -v docker &> /dev/null; then
    echo -e "${RED}❌ 错误: Docker 未安装${NC}"
    exit 1
fi

# 登录 ECR
echo -e "${YELLOW}📋 登录 ECR...${NC}"
aws ecr get-login-password --region $AWS_REGION | docker login --username AWS --password-stdin ${AWS_ACCOUNT_ID}.dkr.ecr.${AWS_REGION}.amazonaws.com

# 复制 DocumentDB CA 证书文件（如果存在）
SOURCE_CERT="/Users/shiyanxun/Documents/minusai/global-bundle.pem"
TARGET_CERT="$SCRIPT_DIR/global-bundle.pem"
CERT_COPIED=false

if [ -f "$SOURCE_CERT" ]; then
    echo -e "${YELLOW}📋 复制 DocumentDB CA 证书...${NC}"
    cp "$SOURCE_CERT" "$TARGET_CERT"
    CERT_COPIED=true
    echo -e "${GREEN}✅ 证书复制完成${NC}"
elif [ ! -f "$TARGET_CERT" ]; then
    echo -e "${YELLOW}⚠️  警告: CA 证书文件不存在，创建空文件以确保构建成功${NC}"
    echo -e "${YELLOW}   如果需要连接 DocumentDB，请确保证书文件存在于: $SOURCE_CERT${NC}"
    touch "$TARGET_CERT"
    CERT_COPIED=true
fi

# 清理函数：在脚本退出时删除复制的证书文件
cleanup() {
    if [ "$CERT_COPIED" = true ] && [ -f "$TARGET_CERT" ]; then
        echo -e "${YELLOW}🧹 清理临时证书文件...${NC}"
        rm -f "$TARGET_CERT"
        echo -e "${GREEN}✅ 证书文件已删除${NC}"
    fi
}

# 注册退出时的清理函数
trap cleanup EXIT

# 检查是否使用 buildx（跨平台构建）
USE_BUILDX=${USE_BUILDX:-true}  # 默认使用 buildx（支持跨平台构建）
PLATFORM=${PLATFORM:-linux/arm64}  # 默认使用 ARM64，可以设置为 linux/amd64

if [ "$USE_BUILDX" = "true" ]; then
  # 创建 buildx builder（如果不存在）
  docker buildx create --use --name multiarch-builder 2>/dev/null || true
  BUILD_CMD="docker buildx build --platform ${PLATFORM} --push"
  if [ "$NO_CACHE" = "true" ]; then
    BUILD_CMD="$BUILD_CMD --no-cache"
  fi
else
  BUILD_CMD="docker build"
  if [ "$NO_CACHE" = "true" ]; then
    BUILD_CMD="$BUILD_CMD --no-cache"
  fi
fi

# 构建并推送后端镜像的函数
build_backend() {
    echo -e "${GREEN}🔨 构建后端镜像 (${PLATFORM})...${NC}"
    if [ "$NO_CACHE" = "true" ]; then
        echo -e "${YELLOW}⚠️  使用 --no-cache，将强制重新构建所有层（确保代码最新）${NC}"
    fi
    if [ "$USE_BUILDX" = "true" ]; then
      $BUILD_CMD -f Dockerfile.backend -t ${ECR_BACKEND_REPO}:latest .
    else
      if [ "$NO_CACHE" = "true" ]; then
        docker build --no-cache -f Dockerfile.backend -t ads-chat-api:latest .
      else
        docker build -f Dockerfile.backend -t ads-chat-api:latest .
      fi
      docker tag ads-chat-api:latest ${ECR_BACKEND_REPO}:latest
      echo -e "${GREEN}📤 推送后端镜像到 ECR...${NC}"
      docker push ${ECR_BACKEND_REPO}:latest
    fi
    echo -e "${GREEN}✅ 后端镜像推送完成: ${ECR_BACKEND_REPO}:latest${NC}"
}

# 构建并推送前端镜像的函数
build_frontend() {
    # 从环境变量或参数获取配置（如果设置了）
    VITE_SSE_URL=${VITE_SSE_URL:-""}
    VITE_WS_URL=${VITE_WS_URL:-""}

    echo -e "${GREEN}🔨 构建前端镜像 (${PLATFORM})...${NC}"
    if [ "$NO_CACHE" = "true" ]; then
        echo -e "${YELLOW}⚠️  使用 --no-cache，将强制重新构建所有层（确保代码最新）${NC}"
    fi
    if [ "$USE_BUILDX" = "true" ]; then
      # 构建命令，如果设置了环境变量则传入构建参数
      if [ -n "$VITE_SSE_URL" ]; then
        echo -e "${YELLOW}📝 使用 VITE_SSE_URL=${VITE_SSE_URL}${NC}"
      fi
      if [ -n "$VITE_WS_URL" ]; then
        echo -e "${YELLOW}📝 使用 VITE_WS_URL=${VITE_WS_URL}${NC}"
      fi
      
      # 构建完整的 buildx 命令
      BUILDX_CMD="docker buildx build --platform ${PLATFORM} --push"
      if [ "$NO_CACHE" = "true" ]; then
        BUILDX_CMD="$BUILDX_CMD --no-cache"
      fi
      if [ -n "$VITE_SSE_URL" ]; then
        BUILDX_CMD="$BUILDX_CMD --build-arg VITE_SSE_URL=${VITE_SSE_URL}"
      fi
      if [ -n "$VITE_WS_URL" ]; then
        BUILDX_CMD="$BUILDX_CMD --build-arg VITE_WS_URL=${VITE_WS_URL}"
      fi
      BUILDX_CMD="$BUILDX_CMD -f ui/Dockerfile -t ${ECR_FRONTEND_REPO}:latest ./ui"
      eval "$BUILDX_CMD"
    else
      # 构建命令，如果设置了环境变量则传入构建参数
      if [ -n "$VITE_SSE_URL" ]; then
        echo -e "${YELLOW}📝 使用 VITE_SSE_URL=${VITE_SSE_URL}${NC}"
      fi
      if [ -n "$VITE_WS_URL" ]; then
        echo -e "${YELLOW}📝 使用 VITE_WS_URL=${VITE_WS_URL}${NC}"
      fi
      
      # 构建 docker build 命令
      DOCKER_BUILD_CMD="docker build"
      if [ "$NO_CACHE" = "true" ]; then
        DOCKER_BUILD_CMD="$DOCKER_BUILD_CMD --no-cache"
      fi
      if [ -n "$VITE_SSE_URL" ]; then
        DOCKER_BUILD_CMD="$DOCKER_BUILD_CMD --build-arg VITE_SSE_URL=${VITE_SSE_URL}"
      fi
      if [ -n "$VITE_WS_URL" ]; then
        DOCKER_BUILD_CMD="$DOCKER_BUILD_CMD --build-arg VITE_WS_URL=${VITE_WS_URL}"
      fi
      DOCKER_BUILD_CMD="$DOCKER_BUILD_CMD -f ui/Dockerfile -t ads-chat-ui:latest ./ui"
      eval "$DOCKER_BUILD_CMD"
      docker tag ads-chat-ui:latest ${ECR_FRONTEND_REPO}:latest
      echo -e "${GREEN}📤 推送前端镜像到 ECR...${NC}"
      docker push ${ECR_FRONTEND_REPO}:latest
    fi
    echo -e "${GREEN}✅ 前端镜像推送完成: ${ECR_FRONTEND_REPO}:latest${NC}"
}

# 根据参数执行构建
if [ "$BUILD_BACKEND" = true ]; then
    build_backend
fi

if [ "$BUILD_FRONTEND" = true ]; then
    build_frontend
fi

# 输出总结
echo ""
if [ "$BUILD_BACKEND" = true ] && [ "$BUILD_FRONTEND" = true ]; then
    echo -e "${GREEN}✅ 所有镜像构建和推送完成！${NC}"
    echo -e "${GREEN}💡 后端镜像: ${ECR_BACKEND_REPO}:latest${NC}"
    echo -e "${GREEN}💡 前端镜像: ${ECR_FRONTEND_REPO}:latest${NC}"
elif [ "$BUILD_BACKEND" = true ]; then
    echo -e "${GREEN}✅ 后端镜像构建和推送完成！${NC}"
    echo -e "${GREEN}💡 后端镜像: ${ECR_BACKEND_REPO}:latest${NC}"
elif [ "$BUILD_FRONTEND" = true ]; then
    echo -e "${GREEN}✅ 前端镜像构建和推送完成！${NC}"
    echo -e "${GREEN}💡 前端镜像: ${ECR_FRONTEND_REPO}:latest${NC}"
fi

