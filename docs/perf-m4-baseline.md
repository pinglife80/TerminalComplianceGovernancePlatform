# M4-01 开发态可配置合成负载与瓶颈验证（10 万终端/50,000 EPS 容量模型配套）

| 项 | 内容 |
|---|---|
| 对应规范 | NFR-PERF-01/02/03/04/05；系统设计 §10.1–§10.3、§14.1；STD-QA-001 |
| 容量模型 | [capacity-model-m4.md](capacity-model-m4.md)（100,000 终端/区域、50,000 EPS 目标、分区/存储/连接池/资源余量/瓶颈/灵敏度） |
| 负载脚本 | `tests/e2e/m3_load.py`（新增 `--rate-eps`）、`scripts/release/perf-m3-baseline.sh`（`M3_DEVICES`/`M3_RATE_EPS`/`M3_STEADY_MS`/`M3_BURST_MS`/`M3_BURST_MULTIPLIER`/`M3_SOAK_CYCLES`） |
| 结论边界 | 本文仅为本地开发态短时合成负载结果与瓶颈定位输入，不代表 100,000 终端/50,000 EPS 已在目标环境验证，不用于硬件采购承诺；目标环境容量与 50,000 EPS 验收归 M6-05 |

## 1. 开发态基线结果

（待干净代码基线运行后填写）

## 2. 可配置参数与复现命令

```bash
# 通过环境变量控制终端规模、稳态速率、突发与长稳阶段；默认保持 M3-09 10,000 终端/600s/3× 突发口径
M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m4-baseline" \
M3_DEVICES=1000 M3_RATE_EPS=20 M3_STEADY_MS=60000 M3_BURST_MS=10000 M3_BURST_MULTIPLIER=2 \
bash scripts/release/perf-m3-baseline.sh
```

## 3. 瓶颈定位与移交

（待干净代码基线运行后填写；模型瓶颈见 [capacity-model-m4.md](capacity-model-m4.md) §6）
