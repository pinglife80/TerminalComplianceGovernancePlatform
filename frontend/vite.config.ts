import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: {
    host: "0.0.0.0",
    port: 5173,
    proxy: {
      "/api": {
        target: process.env.BFF_PROXY_TARGET ?? "http://localhost:18080",
        changeOrigin: true,
      },
    },
  },
  build: {
    // 生产构建不公开发布 source map；如需排障由 CI 内部产物上传（不进入前端制品）。
    sourcemap: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          // 稳定第三方依赖的缓存边界，避免业务改动导致 vendor hash 频繁失效。
          groups: [
            {
              name: "vendor-react",
              priority: 3,
              test: /node_modules[\\/](react|react-dom|react-is|react-router|react-router-dom|scheduler)[\\/]/,
            },
            {
              name: "vendor-query",
              priority: 2,
              test: /node_modules[\\/]@tanstack[\\/]/,
            },
          ],
        },
      },
    },
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/setupTests.ts"],
    css: false,
    // 并行 worker 下懒加载路由与异步查询存在调度抖动，放宽单测超时避免误报。
    testTimeout: 15000,
    hookTimeout: 15000,
  },
});
