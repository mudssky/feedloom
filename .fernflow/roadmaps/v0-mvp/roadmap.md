# FeedLoom v0 MVP 演进路线图

## 目标与范围

打造一个开源（MIT）、自托管、可扩展的**多源信息流与社区内容聚合工作台**：
- **Go 单二进制控制面 + 内嵌 React SPA + PostgreSQL 主库**：统一承载业务存储、加密凭据托管、图片本地缓存（含真实宽高比）、内置 RSS/Atom/JSON Feed 同步与受控解锁护栏；
- **开放多语言 Worker 协议（基于 JobLoom）**：外部 Python / TypeScript / Go / Rust 进程共享 PostgreSQL 任务队列，启动自动上报数据源能力与 `display_hints`，受控限流抓取并回流至 `ingest.entries`；
- **四视图可扩展阅读体验**：高密度列表、图文瀑布流、展开信息流与三栏分屏共享同一套筛选查询态、资源快捷操作与详情抽屉。

- Schema 版本：`v1`
- 命名模式：`version`
- 检查点策略：`milestone`

### 既定核心技术栈

- **后端**：Go + `chi` + `api/openapi.yaml`（契约优先，`oapi-codegen`）+ PostgreSQL（`pgx` + `sqlc` + `goose` + `testcontainers-go`）+ `koanf` + `log/slog` + `cobra` + `jobloom` + `gofeed/v2`
- **前端**：`pnpm` + React + Vite + TypeScript + Tailwind CSS + `shadcn/ui` + TanStack Router / Query / Table / Virtual + `openapi-typescript` + Zustand + React Hook Form + Zod + Biome + Vitest
- **可扩展三层契约与统一插件总线**：
  1. `Canonical Entry + extra_json (JSONB) + Source display_hints`（`ingest.entries` 预留可选 `followups[]` 与增量 patch 语义，支持未来多跳翻页与 Post-Ingest Enricher）；
  2. 前端插件式 `ViewRegistry` + 统一 URL 筛选状态 + 共享原语组件；
  3. **JobLoom 队列 + Go 内部受保护 HTTP 端点作为唯一统一插件总线**（覆盖采集 Source、后置增强 Enricher 与外部交付 Sink，不另建内嵌脚本沙盒）。

## v0-1-core-ingest

**M1 · Go 核心底座、JobLoom 联动、内置 RSS 与极简 Worker SDK**（目标 `v0.1.0`）

- PostgreSQL 业务模型与迁移：`sources`、`accounts`（支持多币种 `balances_json`）、`subscriptions`（支持分组与默认视图偏好）、`entries`（含 `extra_json`、`metrics_json`、`lock_*`、全文检索索引）、`entry_images`、`entry_resources`、`media_blobs`、`unlock_ledger`；
- 加密凭据托管（AES-256-GCM，密钥经环境变量或 `*_FILE` 注入，绝不进入 JobLoom `payload`）与可选单用户管理员门禁；
- `api/openapi.yaml` 契约优先生成 `chi` strict server，内嵌挂载只读 `/_jobloom/` 运维面；
- `jobloom_workers` 自动同步至 `sources`（含 `config_schema` 与 `display_hints`），提供受 Worker Token 保护的内部端点：
  - `POST /internal/v1/credentials/resolve`（凭 `account_id` 实时换取凭据）
  - `POST /internal/v1/media`（受登录/防盗链保护的附件图由 Worker 上传，按 SHA-256 去重并返回 `media_id` + `width/height`）
- `ingest.entries` 统一落库管线 + 公开外链图异步本地缓存（提取真实宽高比）+ 内置 `gofeed/v2` RSS/Atom/JSON Feed 增量早停同步；
- 提前落地极简 `sdk/python/` 辅助包，让外部 Worker 从 M1 末尾即可直接注册与回流真实数据供 M2 调试 UI。

## v0-2-dual-views

**M2 · 四视图可扩展工作台与收件箱筛选体验**（目标 `v0.2.0`）

- 基于 `ViewRegistry` 落地首版 **4 个核心视图**（顶部一键切换，支持订阅源/分组记忆默认视图）：
  1. **高密度列表（List / Table）**：按时间窗（最近 7/14 天、自上次已读以来）、热度指标、锁状态、未读与关键词搜索筛选排序，行尾直出资源一键复制；
  2. **图文瀑布流（Masonry）**：基于本地缓存宽高比零抖动渲染，支持无图信息卡优雅降级；默认态清爽展示封面+轻量状态微标，桌面端 Hover 浮出 1~2 个高频快捷按钮（复制主资源/去解锁/收藏）；
  3. **展开信息流（Stream）**：卡片内直接摊开标题、3~4 行摘要、最多 4~9 图缩略网格与 1~2 条主资源快捷条（解决 80% 判断免跳转），完整正文/大图/评论由右侧抽屉承接；
  4. **三栏分屏（Split Reader）**：左栏源与分组 + 中栏紧凑列表 + 右栏常驻完整详情，支持 `J/K` 切帖标已读、`S` 收藏、`C` 复制主资源；
- 共享右侧详情抽屉（多图画廊灯箱、正文、评论快照、锁状态、全部资源链接与提取码一键复制）与批量「标为已读 / 收件箱清理」工具条。

## v0-3-auth-worker-unlock

**M3 · Web 账号凭据管理、周期签到、受控解锁闭环与公开 Demo Worker**（目标 `v0.3.0`）

- Web 界面完整管理站点账号（录入/更新加密凭据与代理、连通性测试、多币种余额监控、`auth_required` / `verification_required` 状态告警）；
- 通用周期 `checkin` 调度（每日/每 N 小时随机抖动执行，自动刷新多币种余额与下次可执行时间）；
- 不可逆解锁安全闭环（`crawl.<site>.unlock`）：强制 `max_attempts=1`、唯一 `dedup_key`、账号级 `concurrency_key` 串行；支持详情抽屉手动高优先级解锁与关键词白名单/排除词黑名单自动解锁（绑定单帖上限 + `unlock_ledger` 每日账本上限 + 最低保底余额三重防破产闸门）；
- 公开无害 `examples/demo-worker/` 端到端跑通自动发现、内网换凭据、附件上传、签到与受控解锁。

## v0-4-polish-deploy

**M4 · 自托管容器打包、双模态 CLI 与风控通知加固**（目标 `v0.4.0`）

- 多阶段非 root `deploy/Dockerfile`（固定 UID + digest）与 `deploy/compose.example.yaml`（PostgreSQL + FeedLoom + S3 兼容对象存储/本地卷 + 可选外部 Worker 编排示例，不含内网地址或真实凭据）；
- 在 `feedloom` 单二进制内补齐面向人类与 Coding Agent 的**双模态意图级 CLI**（`entries list/get/mark`、`subscriptions list/sync`、`accounts status`、`unlock --dry-run/--yes`，默认紧凑摘要防 Token 膨胀，支持 `--json` 与 Actionable Errors，绝不吐明文凭据）；
- 登录过期 / 风控挑战自动暂停关联订阅并支持 Webhook / ntfy 通知；
- 预留 `DeliverySink` 扩展接口测试桩与全量 QA / 安全 / 漂移 CI 门禁收口。

## 暂缓与非目标

- 首版（v0 MVP）不集成外部磁力/BT 下载器 RPC（qBittorrent / Aria2 / Gopeed / 外部媒体下载服务），仅提供结构化 `resources[]` 展示、提取码一键复制与已处理标记，后续作为 `DeliverySink` 插件演进；
- 配套 CLI-based Agent Skill 与无 Shell 宿主的薄 `feedloom mcp` 子命令延后至 v1.0+ 按需叠加，不阻塞首版核心体验；
- 不自研 BT/磁力下载引擎，不做多节点分布式爬虫集群，不引入独立内嵌脚本沙盒；
- 不编写自动破解验证码的代码，风控挑战显式标记 `verification_required` 交人工处理；
- 本开源主仓严禁包含任何具体私密/灰色站点的适配器、域名、规则或测试夹具。
