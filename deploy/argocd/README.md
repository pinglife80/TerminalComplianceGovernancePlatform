# deploy/argocd

GitOps 应用清单目录。M1 不启用自动同步，只保留占位与约定。

约定：

- 中心与每个区域各一个 Argo CD Application，指向 `deploy/helm/tcgp`。
- 区域通过独立的 values 文件覆盖 `role: data-plane`、`env.REGION_ID`、镜像仓库与资源配额。
- 生产环境开启 `syncPolicy.automated.prune=false`，变更需人工确认。
- 密钥与证书不进入 Git，使用 External Secrets 或 Sealed Secrets。

M1 待补：`application-center.yaml`、`application-region-template.yaml` 与环境 values 目录。
