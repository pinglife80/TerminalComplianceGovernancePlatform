FROM ghcr.io/astral-sh/uv:0.14.0-python3.11-trixie-slim

ENV UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    PYTHONPATH=/app/src \
    PATH=/app/.venv/bin:$PATH \
    PORT=8082

# 发布前补齐 Debian 安全更新并移除运行镜像不需要的 pip/setuptools/wheel 及其内置漏洞依赖（M2-06 Trivy 高危门禁）。
RUN apt-get update \
    && apt-get upgrade -y \
    && rm -rf /var/lib/apt/lists/* \
    && rm -rf /usr/local/lib/python3.11/site-packages/pip* \
              /usr/local/lib/python3.11/site-packages/setuptools* \
              /usr/local/lib/python3.11/site-packages/wheel*

WORKDIR /app

COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev --no-install-project

COPY src ./src

RUN useradd --system --uid 10001 --home-dir /app app \
    && mkdir -p /var/lib/tcgp/algorithm/registry \
    && chown -R app:app /app /var/lib/tcgp
USER app

EXPOSE 8082
CMD ["python", "-m", "tcgp_algorithm.service"]
