# Changelog

## [0.16.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.15.0...v0.16.0) (2026-12-31)


### 新功能

* **deploy:** support plane split for all topologies ([#426](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/426)) ([b435035](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/b4350359d2aa45ab1bd5e455c5da1b912739f766))

## [0.15.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.14.1...v0.15.0) (2026-12-30)


### 新功能

* **deploy:** 五形态 one-stop 部署即验证与文档 ([#423](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/423)) ([d2678d3](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/d2678d3cca4420b68fb333c9d272d6271a1a9356))

## [0.14.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.14.0...v0.14.1) (2026-12-30)


### 修复

* **ci:** 补齐 release publish-chart 内部 mTLS 参数 ([#417](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/417)) ([#418](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/418)) ([8cb6985](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/8cb69853670627cc86c271fe0f0405ba2dffe4e0))
* **frontend:** 修复 toast 过渡期间对比度不足 ([#420](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/420)) ([#421](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/421)) ([369d8b1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/369d8b1bc2096546581ab38869340b4d5f7c73ee))

## [0.14.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.13.1...v0.14.0) (2026-12-29)


### 新功能

* **deploy:** Helm 形态 E/A/B/C 补齐内部 mTLS 与 API Key 装配 ([#411](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/411)) ([abc45dc](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/abc45dc92ba4ac109882b690a95df2a96ab2d2b6))

## [0.13.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.13.0...v0.13.1) (2026-12-29)


### 修复

* **security:** 控制面内部 mTLS 与数据面 API Key 认证 ([#403](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/403)) ([#404](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/404)) ([bfc4177](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/bfc41771377f85a3bb908d59ef70603bd203aab5))

## [0.13.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.12.0...v0.13.0) (2026-12-28)


### 新功能

* **api:** 控制面幂等跨副本并发互斥与短租约 claim ([#393](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/393)) ([#394](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/394)) ([7118dfe](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/7118dfe2f7044327f0b9abe0acbed50604190372))
* **portal:** 规则治理展示提交人并同步 Task 29 基线文档 ([#384](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/384)) ([#385](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/385)) ([bcc7e9d](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/bcc7e9df3dfd2f83dea4ccf828e0a4aa56e81f30))
* **portal:** 规则治理支持审批意见与审批记录查看 ([#389](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/389)) ([#390](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/390)) ([74a199b](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/74a199bade0df603913743d29dc44ff7818636e6))
* **rule:** 规则发布独立审批记录对象与查询接口 ([#387](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/387)) ([#388](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/388)) ([f5e9b6d](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/f5e9b6d5ebf312242e72444ba971125915913bda))

## [0.12.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.11.2...v0.12.0) (2026-12-28)


### 新功能

* **control-plane:** 新增死信与规则样本抽取 BFF ([#375](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/375)) ([aba3474](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/aba3474e54670e7b94d6e35505c9c4901183e293))
* **portal:** 新增死信重放与规则样本抽取页面 ([#377](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/377)) ([#378](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/378)) ([b92f65d](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/b92f65dbd5aa432c9c3528222ccb9ec44b68ffcb))
* **rule:** 规则发布提交人与审批人分离校验 ([#382](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/382)) ([#383](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/383)) ([7174f23](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/7174f23bdff2f2d022b2a5b9e34449a015acf444))

## [0.11.2](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.11.1...v0.11.2) (2026-12-28)


### 修复

* **portal:** 修复门户 UX P1-P3 问题并补充 Playwright 回归用例 ([#356](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/356)) ([f5b6808](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/f5b68087b57ad45b8f911e56027e0e48ca6c78d1)), refs [#355](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/355)
* **portal:** 重构全局壳层为分组可折叠侧栏与三区顶栏 ([#359](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/359)) ([582f0a6](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/582f0a67df0d8200fb9daab176c133a8d5e9865d)), refs [#358](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/358)

## [0.11.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.11.0...v0.11.1) (2026-12-27)


### 修复

* **ci:** 修复发布工作流非 push 事件下游作业条件 ([#350](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/350)) ([5f9e556](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/5f9e5568dae692600d494a914c52d8950933d004)), refs [#349](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/349)
* **ci:** 修正 vulnerability-sla 读取 Dependabot 告警权限 ([#347](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/347)) ([0643fd5](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/0643fd5decee344d0bd91a3cf8549d0d255331c7)), refs [#346](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/346)

## [0.11.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.10.0...v0.11.0) (2026-12-27)


### 新功能

* 收口设计符合性整改并完成前端设计审查整改（F-01～F-20） ([#344](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/344)) ([6a8d70b](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/6a8d70b102156ec1c8ca80cfd597d840599cf8f9))

## [0.10.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.9.0...v0.10.0) (2026-12-26)


### 新功能

* **auth:** 内置 Keycloak 测试 IdP 并启用真实 OIDC 登录与 E2E ([#340](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/340)) ([#341](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/341)) ([179b667](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/179b667797edcb41e930138beaeef40625bfb63e))

## [0.9.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.8.0...v0.9.0) (2026-12-26)


### 新功能

* **behavior:** 落地 M4-02 行为基线与模型治理 ([#291](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/291)) ([#301](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/301)) ([41fb8c8](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/41fb8c82dd49738b997a9f52bb61407f7f96589c))
* **compliance:** 落地 M4-03 合规标准库 ([#290](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/290)) ([#300](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/300)) ([d7111a8](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/d7111a8c2a4349bad7ba307b3ea62eeb8173cde8))
* **cost:** 落地 M4-06 成本模型与优化清单 ([#294](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/294)) ([#304](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/304)) ([f2f6039](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/f2f60396e049b16045cb037e53f53044a0a61ca2))
* **ingest:** 补齐 M4-09 接入协议与采集增强 ([#298](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/298)) ([1998e54](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/1998e54509f1ea6fad09161c0c7697f76195dc14))
* **m5:** 补齐设计符合性审计缺口并移交外部依赖至 M6 ([#334](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/334)) ([#335](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/335)) ([1e2a080](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/1e2a080c5f5a00b4eafa7de96434d323cea7d3b0))
* **m5:** 补齐逐条符合性缺口并同步文档 ([#326](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/326)) ([481a995](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/481a9951d11962a4bbb87d6db6dd7e3e1cc182a1)), refs [#324](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/324)
* **observability:** 落地 M4-04 SLO 错误预算与灾备演练 ([#292](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/292)) ([#302](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/302)) ([42f550a](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/42f550a43b643646ae2c527bd34c9851374705be))
* **perf:** 落地 M4-01 容量模型与可配置合成负载基线 ([#305](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/305)) ([98acf2f](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/98acf2f6bed7495d5a5c6b838363e5edb46f3324))
* **portal:** 落地 M4-05 门户定制、实时推送与国际化 ([#293](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/293)) ([#303](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/303)) ([8c1fb14](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/8c1fb1458a1cbe3fcaeb57e5bfd63a5cabd9923f))
* **portal:** 补齐业务明细中英双语与 SSE 等价性复核 ([#306](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/306)) ([#323](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/323)) ([9a25724](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/9a25724abd9dfdff0ec5af2463ff1ecaf04e35a2))
* **portal:** 补齐态势总览与模型治理页面 ([#317](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/317)) ([#322](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/322)) ([a892e8a](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/a892e8aca3ab20782c409c8eeeb3fbc5e505adab))

## [0.8.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.7.0...v0.8.0) (2026-12-25)


### 新功能

* **m3:** 补齐 M3 治理运营、自治对账与审计门户能力 ([#260](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/260)) ([d26996b](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/d26996b2ebafd2e8024647f6a2e340cc1c43493d))
* **m3:** 补齐 M3 系统设计开发态功能并统一验收口径 ([#268](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/268)) ([3331c7b](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/3331c7b3e853c0ea003cf8e524a532d7b920c953)), refs [#266](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/266)


### 修复

* **perf:** 为审计链去重查询补充索引 ([#276](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/276)) ([add38cd](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/add38cda9fc1c6d3070652a98d98942771c49eb0)), refs [#275](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/275)
* **perf:** 为设备身份查询补充索引 ([#274](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/274)) ([31369f4](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/31369f4ecf0208cc1d5deca9d5e3a65298f02ba8)), refs [#273](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/273)
* **perf:** 修复 ip:hostname 身份匹配并优化事件入库热路径 ([#278](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/278)) ([a2f4131](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/a2f41314305d7407bfa097231a6b5d39f4f1b224)), refs [#277](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/277)
* **perf:** 收敛 10k 终端长稳态的审计去重与终态核对扫描 ([#280](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/280)) ([073f361](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/073f3619602c5e50734c0a621fd6eb5978491f75)), refs [#279](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/279)
* **perf:** 设备身份查询按主键拆分索引路径并即时写终态审计 ([#282](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/282)) ([2f324b0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/2f324b0cc294c7e08d63d3c11354d2426f833a37)), refs [#281](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/281)
* **perf:** 隔离 M3-09 基线中的非目标后台任务 ([#272](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/272)) ([894c106](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/894c106df82791d27021b88b07606d2244b3e57f)), refs [#253](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/253)

## [0.7.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.6.1...v0.7.0) (2026-12-23)


### 新功能

* **frontend:** 补齐 M3-11 门户审批、告警中心与 OIDC 登录会话 ([#242](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/242)) ([#257](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/257)) ([414dcd4](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/414dcd467832a729f0abcf202258989ee6b8678a))
* **m3:** 落地 M3-01~M3-05 开发态能力与验证基线 ([#259](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/259)) ([396c3ac](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/396c3ac097b46d2806dcd532f9afcceecc57803a))

## [0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.6.0...v0.6.1) (2026-12-23)


### 修复

* **release:** 修复镜像高危门禁与 Chart 打包校验 ([#237](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/237)) ([31170fe](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/31170fef25e8eae0c8b4a4007e45004c4ceda609))

## [0.6.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.5.0...v0.6.0) (2026-12-23)


### 新功能

* **alerting:** 补齐告警生命周期与通知重试闭环 ([#206](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/206)) ([210cc88](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/210cc883be0f63ce7fe4761d7c336d3bf915c4b9))
* **deploy:** 完成 M2-01 staging 复验与 M2-05 备份恢复演练 ([#234](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/234)) ([2b19f1e](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/2b19f1eaf5ad9f09c458cc45e175e37cc04c045b)), refs [#181](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/181) [#185](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/185)
* **deploy:** 实现 K3s 单节点最小生产形态与最小规模生产基线 ([#220](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/220)) ([49a268e](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/49a268e7fcb9264dcc806fcf659599dd6620a4f3))
* **deploy:** 补齐 ServiceMonitor、生产预检与发布脚本回归 ([#216](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/216)) ([efb124f](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/efb124ff81bf4449b552b02ad780a9dd12fb7b85))
* **detection:** 传递动作与审批元数据 ([#200](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/200)) ([1307f2f](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/1307f2f6df2b5d02efe7ab9b7eaa1f9373ecfef1))
* **enforcement:** 补齐高风险动作审批闭环与执行门禁 ([#203](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/203)) ([dae1b0d](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/dae1b0de44003805cd0de9414ef63eb54a2b17b2))
* **ingest:** 补齐采集 TLS 与 mTLS 传输加密 ([#198](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/198)) ([0e13a89](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/0e13a89306a73a819dccabfbca6c64450f263aa1))
* **observability:** 完成 M2-03 本地可观测与告警演练证据 ([#235](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/235)) ([7fcc096](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/7fcc096058eeb727a881eff6dc09e41e63c938d1))
* **release:** 补齐 M2-06 供应链门禁与发布校验回归 ([#236](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/236)) ([d356e7a](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/d356e7a6471094744db55fdff32334dfa157c34a))
* **security:** HMAC 盐改为 KMS 按 KDF(租户主密钥, region_id) 派生 ([#226](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/226)) ([c2ad589](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/c2ad5898a6dfebc8dfca89e727f4ece0d3342594))
* **security:** 实现 break-glass 应急账号双人审批与强制审计 ([#230](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/230)) ([1b78954](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/1b78954c05fad310b7d85053146dd32087b41616))
* **security:** 实现 HMAC 盐轮换双写窗口与索引重建 ([#228](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/228)) ([bb6baf3](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/bb6baf3f438fe3a7f5e9914f8a760709f4a65762))
* **security:** 实现数据面 Vault Transit KMS 适配器与本地契约测试 ([#224](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/224)) ([2737a22](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/2737a22608d35f4f44d154a0ee1f805c74a274b6)), refs [#223](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/223)
* **security:** 生产禁桩认证并增加配置断言 ([#194](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/194)) ([3e3fe0e](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/3e3fe0e87d83d4a883d7678e53133c60977c70ef))
* **security:** 补齐 OIDC 本地技术准备与拒绝用例 ([#209](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/209)) ([9c869ab](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/9c869ab655e3a37b2462a3f3eb99f40acd9d741f))
* 持久化控制面规则审计与数据面命令/DLQ/RLS ([#147](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/147)) ([#156](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/156)) ([72b5d0d](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/72b5d0d5796fdb3336113148c9af70a2b0f3a2ce))


### 修复

* **enforcement:** 已审批动作中断暂停后保留 APPROVED 状态 ([#233](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/233)) ([454b479](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/454b479e97a4627e8601df194c6de761319dcac5))
* **staging:** 修正 K3s staging 实测发现并固化集群 smoke ([#148](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/148)) ([#171](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/171)) ([1787fb2](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/1787fb2691169465b870bbc0251f6bc267f24f6d))

## [0.5.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.4.0...v0.5.0) (2026-12-21)


### 新功能

* **deploy:** 补齐生产部署基线（前端容器化、Helm 与 Argo CD） ([#142](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/142)) ([e550a34](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/e550a3400012b5f04521b757aa6d158b083dc614))
* **enforcement:** 新增华为 VRP 适配器与脱敏夹具 ([#134](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/134)) ([#135](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/135)) ([d9d2034](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/d9d20348634ad45fbca05bbcd8d38df5b0a8ab86))
* **portal:** 打通 M1 Web 全量验收面并接入真实 BFF 数据 ([#140](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/140)) ([866ab6c](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/866ab6c0d984fb6573dcc47311a096aca46bfc3c))

## [0.4.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.3.0...v0.4.0) (2026-12-21)


### 新功能

* **detection:** 补齐区域库持久化与 Kafka/Outbox 投递 ([#102](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/102)) ([650495a](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/650495ab1d62ae5930857352f0eeb789bad65018))


### 修复

* **release:** 修正前端包校验的 pipefail 误判并收口 v0.3.0 记录 ([#88](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/88)) ([#89](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/89)) ([05dcfc4](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/05dcfc42daf5c25e423538fcc78b472cb61016dd))

## [0.3.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.2.4...v0.3.0) (2026-12-18)


### 新功能

* **audit:** 实现审计哈希链最小闭环 ([#53](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/53)) ([#73](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/73)) ([2c05cd2](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/2c05cd24a51a2d0648e4c48c23fa1560e9d0b17a))
* **contracts:** publish v1 contracts and codegen chain ([#45](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/45)) ([#62](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/62)) ([851d832](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/851d83289b59b0cd3b11d6aa8276af6d2357c264))
* **control-plane:** enforce tenant/region isolation and RBAC ([#69](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/69)) ([2a06384](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/2a063849e2f91e437db9c8e05480823e6ebbafe3))
* **data-plane:** add regional database schema migrations ([#46](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/46)) ([#66](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/66)) ([aef9437](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/aef9437d2a3475a35aab4f050c62c5b7de03923a))
* **data-plane:** derive device id and hmac index ([#48](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/48)) ([#68](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/68)) ([70b3b1b](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/70b3b1b35dfa30051704fc6f565ce74a2e9b6b81))
* **data-plane:** implement syslog and http pull ingest pipeline ([#47](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/47)) ([#67](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/67)) ([44aafae](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/44aafae14c278a4664d7ecc79278c003822b1f57))
* **detection:** 实现检测评估与结果事件 ([#50](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/50)) ([#71](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/71)) ([38a98d5](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/38a98d517bf28646929b725d8131b4a56a8f7f88))
* **e2e:** 增加检测到审计的演示旅程与冒烟联动 ([#77](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/77)) ([5c08510](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/5c085101e54b7c31bc5eaef3c842e66c97647398))
* **enforcement:** 实现执行编排幂等、重试与补偿 ([#55](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/55)) ([#75](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/75)) ([c933139](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/c93313966ad07fb370e3e64643f2380c9e51f5a0))
* **enforcement:** 实现模拟设备适配器与回读 ([#54](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/54)) ([#74](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/74)) ([1c8377a](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/1c8377a63cc1134ed794116714d163b6bd651d75))
* **frontend:** 实现前端骨架与区域视图 ([#76](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/76)) ([fa48e05](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/fa48e05d62a1aba96cf43d4dd91f654cfae09a15))
* **frontend:** 新增门户审计查询页与哈希链校验 ([#79](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/79)) ([#84](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/84)) ([4fe5ce2](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/4fe5ce2e7486c8b6bd5eaebe6e588051555f9fe1))
* M1-17 补齐可观测性与安全隔离测试 ([#58](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/58)) ([#78](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/78)) ([794668c](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/794668c370361700bf1be83f848cc43a70ef3f86))
* **observability:** 接入 Prometheus SLO 告警与本地可观测栈 ([#80](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/80)) ([#83](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/83)) ([5757374](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/5757374366fea20420566910cf23749f574769df))
* **rule:** 实现规则 DSL 校验、编译与样例回归 ([#70](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/70)) ([931b5d2](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/931b5d2de63cbb8002377259e98110caed7958cd)), refs [#49](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/49)
* **rule:** 实现规则发布与期望状态下发 ([#52](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/52)) ([#72](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/72)) ([eed8be5](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/eed8be563a92346333f640a2ebbe2b1cc2deaffe))

## [0.2.4](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.2.3...v0.2.4) (2026-12-18)


### 修复

* **release:** set GH_REPO for finalize step ([#39](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/39)) ([697adbd](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/697adbd0fc2725c2ead16b26eac0327b422e217f))

## [0.2.3](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.2.2...v0.2.3) (2026-12-18)


### 修复

* **release:** complete release artifacts and compliance gates ([#37](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/37)) ([4c71bfa](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/4c71bfadb1122419d983f5f1af0544a011e426a7)), refs [#36](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/36)

## [0.2.2](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.2.1...v0.2.2) (2026-12-18)


### 修复

* **deps:** upgrade vite and vitest for critical alerts ([#28](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/28)) ([4e56fdb](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/4e56fdb23543be428b687a229ea81e1739a819ec)), refs [#27](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/27)

## [0.2.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.2.0...v0.2.1) (2026-12-18)


### 修复

* **ci:** support manual release image publish ([#23](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/23)) ([3c6d6bb](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/3c6d6bba6239061db318c2eae6c4799f66658c05)), closes [#20](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/20)

## [0.2.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/compare/v0.1.0...v0.2.0) (2026-12-18)


### 新功能

* publish images with sbom and cosign ([#21](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/21)) ([d7b363a](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/commit/d7b363af26cee19fce33dfad544edd478ab53f63))

## Changelog

本文件由 release-please 自动维护，禁止手写。
