# 前端 Dockerfile
FROM node:20-alpine AS builder

# 接收构建参数（需要在构建阶段早期声明）
ARG VITE_SSE_URL

# 设置 Alpine 镜像源为阿里云（加速 apk 包下载）
RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories

# 设置 Yarn 镜像源为淘宝镜像（加速 npm 包下载）
RUN yarn config set registry https://registry.npmmirror.com

# 设置工作目录
WORKDIR /app

# 复制 package 文件
COPY package.json yarn.lock ./

# 安装依赖
RUN yarn install --frozen-lockfile

# 复制源代码
COPY . .

# 将构建参数转换为环境变量
# Vite 在构建时会自动读取以 VITE_ 开头的环境变量
ENV VITE_SSE_URL=${VITE_SSE_URL}

# 构建应用
# Vite 会在构建时读取环境变量并替换到代码中
RUN yarn build

# 运行阶段 - 使用 nginx 提供静态文件服务
# 注意：使用 ALB 做路径路由，nginx 只提供静态文件，不做代理
FROM nginx:alpine

# 复制构建产物到 nginx
COPY --from=builder /app/dist /usr/share/nginx/html

# 使用简化配置（ALB 处理路由，nginx 只提供静态文件）
COPY nginx-static.conf /etc/nginx/conf.d/default.conf

# 创建启动脚本，在启动 nginx 前替换环境变量
RUN echo '#!/bin/sh' > /docker-entrypoint.sh && \
    echo 'set -e' >> /docker-entrypoint.sh && \
    echo '# 替换 index.html 中的占位符为环境变量值' >> /docker-entrypoint.sh && \
    echo 'if [ -n "$VITE_SSE_URL" ]; then' >> /docker-entrypoint.sh && \
    echo '  sed -i "s|__VITE_SSE_URL__|$VITE_SSE_URL|g" /usr/share/nginx/html/index.html' >> /docker-entrypoint.sh && \
    echo 'else' >> /docker-entrypoint.sh && \
    echo '  sed -i "s|__VITE_SSE_URL__||g" /usr/share/nginx/html/index.html' >> /docker-entrypoint.sh && \
    echo 'fi' >> /docker-entrypoint.sh && \
    echo '# 启动 nginx' >> /docker-entrypoint.sh && \
    echo 'exec nginx -g "daemon off;"' >> /docker-entrypoint.sh && \
    chmod +x /docker-entrypoint.sh

# 暴露端口
EXPOSE 80

# 使用自定义启动脚本
CMD ["/docker-entrypoint.sh"]

