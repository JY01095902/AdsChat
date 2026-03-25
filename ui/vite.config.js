import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    host: '0.0.0.0',
    port: 5173,
    // HMR 默认会基于当前页面 host 自动连接（避免写死 localhost 导致跨主机/反代访问失败）
    // 文件监听配置
    watch: {
      usePolling: false, // 如果文件变化检测不到，可以设置为 true
      interval: 100, // 轮询间隔（仅在 usePolling 为 true 时有效）
    },
  },
  // 定义环境变量前缀
  envPrefix: 'VITE_',
  // 构建优化配置
  build: {
    // 代码分割
    rollupOptions: {
      output: {
        manualChunks: {
          'react-vendor': ['react', 'react-dom'],
          'antd-vendor': ['antd'],
        },
      },
    },
    // 压缩配置（使用默认的 esbuild，更快）
    minify: 'esbuild',
    // 启用 gzip 压缩报告
    reportCompressedSize: true,
    // chunk 大小警告阈值（KB）
    chunkSizeWarningLimit: 1000,
    // 移除 console 和 debugger（通过 esbuild 配置）
    esbuild: {
      drop: ['console', 'debugger'],
    },
  },
})
