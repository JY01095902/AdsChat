// 获取基础 URL
// 注意：生产环境使用相对路径，通过 ALB 路径路由到后端
// 支持运行时配置（通过 window.__APP_CONFIG__）和构建时配置（通过 import.meta.env）
export const getBaseUrl = () => {
  // 开发环境：不使用 window.__APP_CONFIG__，直接使用 import.meta.env 或默认值
  // 生产环境：优先使用运行时配置（从 window.__APP_CONFIG__ 读取，由 nginx 在运行时注入）
  const buildTimeConfig = import.meta.env.VITE_SSE_URL
  let sseUrl = buildTimeConfig || null

  // 只在生产环境使用运行时配置
  if (!import.meta.env.DEV) {
    const runtimeConfig = window.__APP_CONFIG__?.VITE_SSE_URL
    // 过滤掉占位符字符串
    if (runtimeConfig && !runtimeConfig.startsWith('__')) {
      sseUrl = runtimeConfig
    }
  }

  const hasCustomUrl = sseUrl && sseUrl.trim() !== ''
  const isLocalhost = hasCustomUrl && (
    sseUrl.includes('localhost') ||
    sseUrl.includes('127.0.0.1')
  )

  if (hasCustomUrl && !isLocalhost) {
    // 如果设置了非 localhost 的自定义 URL，使用配置的值（用于特殊场景）
    return sseUrl
  } else if (import.meta.env.DEV) {
    // 开发环境：直接连接后端
    return 'http://localhost:8010'
  } else {
    // 生产环境：使用相对路径，ALB 会根据路径路由到后端
    return window.location.origin
  }
}

// 构建 SSE API URL
export const getSSEUrl = (sessionId = null) => {
  const baseUrl = getBaseUrl()
  const params = new URLSearchParams()
  if (sessionId) {
    params.append('session_id', sessionId)
  }
  return `${baseUrl}/sse${params.toString() ? '?' + params.toString() : ''}`
}

