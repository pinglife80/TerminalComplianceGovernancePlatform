import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: "http://localhost:8080",
        changeOrigin: true,
      },
    },
  },
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          // 稳定第三方依赖的缓存边界，避免业务改动导致 vendor hash 频繁失效。
          groups: [
            {
              name: "vendor-react",
              priority: 3,
              test: /node_modules[\\/](react|react-dom|react-is|react-router|react-router-dom|scheduler|@ant-design[\\/]v5-patch-for-react-19)[\\/]/,
            },
            {
              name: "vendor-antd",
              priority: 2,
              test: /node_modules[\\/](antd|@ant-design)[\\/]/,
              // 避免 antd 递归吞并 rc-*，确保 rc 依赖独立成块。
              includeDependenciesRecursively: false,
            },
            {
              name: "vendor-rc",
              priority: 2,
              test: /node_modules[\\/](@rc-component|rc-[^\\/]+)[\\/]/,
            },
            {
              name: "vendor-query",
              priority: 2,
              test: /node_modules[\\/]@tanstack[\\/]/,
            },
            {
              name: "vendor",
              priority: 1,
              test: /node_modules[\\/]/,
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
  },
});
