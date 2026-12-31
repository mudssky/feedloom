# FeedLoom 仓库指南 (`AGENTS.md`)

## 仓库定位

**FeedLoom** 是一个开源（MIT）的自托管**多源信息流与社区内容聚合工作台**：
- **Go 单二进制主服务**（内嵌 React SPA 前端）：负责业务数据库（SQLite / PostgreSQL）、调度策略与水位线、账号状态与加密凭据托管、本地图片缓存（记录宽高比）、双视图查询 API 与内嵌 JobLoom 只读运维面；
- **内置标准 RSS / Atom / JSON Feed 适配器**：零配置开箱订阅；
- **开放多语言 Worker 协议**：基于 `github.com/mudssky/jobloom/go`（Spec v1, SQL rev 0002），支持外部 Python / TypeScript / Go / Rust 独立 Worker 进程自动上报数据源能力、受控限流抓取并将结构化条目回流至宿主入库队列。

## 开源与安全红线（强制）

本仓库按 **open-source-ready（MIT）** 维护：
1. **严禁引入任何具体私密/灰色站点的适配器、域名、路径规则或测试夹具**；本仓仅包含标准 RSS/Atom/JSON Feed 及完全公开无害的示例 Demo Worker。具体私有站点适配器归属独立私有仓库（`feedloom-workers`）。
2. **严禁提交任何 secret、Cookie、Token、加密主密钥、内网主机名、私有 IP 或个人本机绝对路径**（含任务文档与测试夹具）。
3. **凭据零入队原则**：账号登录态由 Go 后端加密存储；JobLoom 任务 `payload` 仅传 `account_id`，Worker 经受保护的内部接口按需换取凭据且仅驻留内存，绝不打印到日志或错误信息。
4. **不可逆动作护栏**：第一轮同步（`sync_list` / `fetch_detail`）保持严格只读；消费/解锁类任务（`unlock_entry`）强制 `max_attempts=1`、唯一 `dedup_key`、账号级 `concurrency_key` 串行及预算闸门。
5. **合规边界**：不编写自动破解验证码的代码；遇登录过期或风控挑战时，Worker 返回 `auth_required` / `verification_required` 永久错误码，由宿主自动暂停关联订阅并提示人工接管。

## 技术栈与工程约定

- **后端（Go，纯 Go 零 CGO 优先）**：
  - 模块路径 `github.com/mudssky/feedloom`，入口采用 `cobra` + `koanf`（默认 < TOML < 环境变量 < flag，secret 支持 `*_FILE`）+ `log/slog`（显式依赖注入，拒绝全局可变单例）。
  - HTTP 路由与契约：`chi` + `api/openapi.yaml` 契约优先 + `oapi-codegen`（strict server）；不手改 `*.gen.go`，修改契约后须同步生成并做漂移检查。
  - 数据库：**PostgreSQL 为主力引擎**（`pgx` + `sqlc` + 嵌入式 `goose` 迁移 + `testcontainers-go` 真实容器集成测试）；业务主键统一采用 **UUIDv7**（`github.com/google/uuid`），中日英混合搜索使用 PG 原生 **`pg_trgm`** 索引；不手改 `sqlc` 生成物。
  - 对象与图片缓存存储：**`gocloud.dev/blob`** 统一抽象（`fileblob` 加 `metadata=skip` 作零配置本地默认、`s3blob` + `aws-sdk-go-v2/service/s3` 支持 S3 兼容对象存储如 RustFS / MinIO / R2、`memblob` 供单测使用），对象元数据统一落 `media_blobs`。
  - 队列调度与多语言 Worker 协同：`github.com/mudssky/jobloom/go`（Spec v1, SQL rev 0002），挂载只读 `/_jobloom/` 运维面。
  - 内置标准 Feed 解析：`github.com/mmcdole/gofeed/v2`（配合带显式超时与 `WithMaxDocumentSize` 的自定义 `http.Client`）。
- **前端（`web/`，开源友好零私有依赖）**：
  - `pnpm` + `React` + `Vite` + `TypeScript` + `Tailwind CSS` + `shadcn/ui` + `Lucide` + `Sonner`（构建产物由 Go `//go:embed` 打包进单二进制；不依赖私有组件库 registry）。
  - 路由与数据：`TanStack Router` + `TanStack Query` + `openapi-typescript` / `openapi-fetch` + `Zustand` + `React Hook Form` + `Zod` + `TanStack Table` / `TanStack Virtual`。
  - 工程门禁：`Biome` + `Vitest` + `jsdom` + `MSW`（不写无意义的纯页面结构或 CSS 样式单测）。
- **三层可扩展约定**：
  1. **数据层**：强类型 `Canonical Entry` 核心字段 + `extra_json`（JSONB）+ Worker Manifest `display_hints`（默认视图、主指标、高亮角标），新增上游源无需改动通用表结构与前端骨架。
  2. **视图层**：单一 URL 查询态 + 统一 TanStack Query 数据层 + 插件式 `ViewRegistry`（内置 `list` / `masonry` / `stream` / `split` 四视图，订阅源与分组可记忆默认视图）。
  3. **动作与交付层**：共享 `<ResourceQuickActions>` 与可插拔 `DeliverySink` 接口，后续接入下载器或外部服务时所有视图自动获得新动作。
- **规划与任务**：使用 FernFlow（`.fernflow/`）按路线图与里程碑推进。
