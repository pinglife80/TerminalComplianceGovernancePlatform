# 构建上下文为仓库根目录：前端类型生成依赖 contracts/openapi。
# 本地构建：docker build -f frontend/Dockerfile -t tcgp-frontend:local .
FROM node:22-alpine AS build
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
