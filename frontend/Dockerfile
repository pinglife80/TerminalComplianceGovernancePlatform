# 构建上下文为仓库根目录：前端类型生成依赖 contracts/openapi。
# 生产构建默认不启用本地测试身份选择器；仅本地 Compose 开发构建显式传入
# VITE_AUTH_MODE=dev-headers（release 发布流水线与生产镜像不得传入）。
# 本地构建：docker build -f frontend/Dockerfile -t tcgp-frontend:local .
FROM node:22-alpine AS build
ARG VITE_AUTH_MODE=
ENV VITE_AUTH_MODE=${VITE_AUTH_MODE}
ENV PNPM_HOME="/pnpm"
ENV PATH="$PNPM_HOME:$PATH"
RUN apk add --no-cache bash \
    && corepack enable \
    && corepack prepare pnpm@9.15.9 --activate
WORKDIR /workspace
COPY contracts/openapi ./contracts/openapi
COPY frontend/package.json frontend/pnpm-lock.yaml ./frontend/
RUN cd frontend && pnpm install --frozen-lockfile
COPY frontend ./frontend
RUN cd frontend && pnpm gen:api && pnpm build

FROM nginxinc/nginx-unprivileged:1.31.7-alpine3.24
# 发布前补齐 Alpine 安全更新（M2-06 Trivy 高危门禁），再恢复非特权运行用户。
USER root
RUN apk upgrade --no-cache
USER 101
ENV CONTROL_PLANE_URL=http://control-plane:8080
COPY --from=build /workspace/frontend/dist /usr/share/nginx/html
COPY frontend/nginx/default.conf.template /etc/nginx/templates/default.conf.template
EXPOSE 8080
