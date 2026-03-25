#!/bin/bash

# 加载环境变量文件
# 先加载 .env.proxy（代理配置），再加载 .env（业务配置）
# Usage: source load-env.sh 或 . load-env.sh

# 获取脚本所在目录
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# 加载代理配置（.env.proxy）
if [ -f .env.proxy ]; then
    echo "📋 正在加载代理配置 (.env.proxy)..."
    export $(cat .env.proxy | grep -v '^#' | grep -v '^$' | xargs)
    echo "✅ 代理配置已加载"
    echo ""
fi

# 加载业务配置（.env）
if [ ! -f .env ]; then
    echo "⚠️  警告: 未找到 .env 文件，跳过业务环境变量加载"
    return 0 2>/dev/null || exit 0
fi

# 加载 .env 文件中的环境变量（排除注释行和空行）
echo "📋 正在加载业务配置 (.env)..."
export $(cat .env | grep -v '^#' | grep -v '^$' | xargs)

# 显示已加载的环境变量（隐藏敏感信息）
echo "✅ 已加载以下环境变量:"
# 注意：value 里可能包含 '='（如 URI query），所以只按第一个 '=' 分割做脱敏
cat .env | grep -v '^#' | grep -v '^$' | sed 's/^\([^=]*\)=.*/\1=***/' | head -5
if [ $(cat .env | grep -v '^#' | grep -v '^$' | wc -l) -gt 5 ]; then
    echo "   ... (还有更多环境变量)"
fi
echo ""

