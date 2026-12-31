# M1-A：FeedLoom 核心数据模型、OpenAPI 契约与 JobLoom 接入

## Goal

搭建 `apps/feedloom` 的 Go 后端工程底座：基于 PostgreSQL（`pgx` + `sqlc` + 嵌入式 `goose`）完成核心业务表迁移与类型安全数据访问、AES-256-GCM 加密凭据托管、可选单管理员登录门禁、`api/openapi.yaml` 契约优先服务端骨架，以及 JobLoom PostgreSQL 队列引擎与 `/_jobloom/` 只读控制台挂载。

## Requirements

1. **配置与启动底座**：
   - 使用 `cobra`（`serve` / `migrate` 子命令）、`koanf`（默认 < TOML < 环境变量 < flag，未知键报错，secret 支持 `*_FILE`）与 `log/slog`（入口构造、显式依赖注入）。
   - 必填/关键配置：`DATABASE_URL`（或 `*_FILE`）、`VAULT_MASTER_KEY`（32 字节密钥或 `*_FILE`）、`WORKER_API_TOKEN`（或 `*_FILE`）、`STORAGE_DRIVER`（`file` \| `s3`，以及对应本地目录或 S3 `ENDPOINT` / `BUCKET` / `REGION` / `ACCESS_KEY_ID` / `SECRET_ACCESS_KEY_FILE` / `USE_PATH_STYLE`）、`AUTH_PASSWORD`（可选，开启单管理员 Web 门禁）。
2. **PostgreSQL 核心 Schema（嵌入式 `goose` 迁移 + `sqlc` 查询）**：
   - 除语义主键 `sources.id`（`TEXT`）外，其余业务表主键统一使用 PostgreSQL `UUID`（Go 侧由 `github.com/google/uuid` 生成 **UUIDv7**，兼具时间序局部性与全局唯一性）；启用 PG 标准扩展 `pg_trgm`。
   - `sources`：`id`（`TEXT PK`）、`kind`（`builtin_rss|worker`）、`display_name`、`auth_mode`（`none|optional|required`）、`capabilities_json`、`config_schema_json`、`display_hints_json`、`worker_status`、`last_seen_at`；
   - `accounts`：`id`（`UUID PK`）、`source_id`、`label`、`status`（`valid|expired|challenge|disabled`）、`encrypted_secret`（AES-256-GCM `BYTEA`）、`balances_json`（多币种 JSONB）、`checkin_enabled`、`checkin_cron`、`last_checkin_at`、`next_checkin_at`、`status_message`；
   - `subscriptions`：`id`（`UUID PK`）、`source_id`、`account_id`（可空）、`group_name`、`title`、`config_json`、`schedule_cron`、`default_view`（`list|masonry|stream|split`）、`fetch_detail_mode`（`auto|on_demand|none`）、`unlock_policy_json`、`watermark_json`、`paused`、`pause_reason`、`last_synced_at`；
   - `entries`：`id`（`UUID PK`）、`source_id`、`subscription_id`、`external_id`（唯一约束 `(source_id, external_id)`）、`url`、`title`、`author`、`summary`、`body_html`、`body_text`、`comments_json`（首页热评只读快照，未来可无痛迁移至独立子表）、`cover_media_id`、`cover_width`、`cover_height`、`image_count`、`resource_count`、`comment_count`、`published_at`、`last_reply_at`、`fetched_at`、`heat_score`（跨源归一化热度分）、`metrics_json`、`detail_state`（`list_only|fetched|failed`）、`tags`（`TEXT[]` + GIN）、`extra_json`（`JSONB`）、`lock_kind`、`lock_unlocked`、`lock_cost`、`lock_currency`、`lock_currency_label`、`is_read`、`read_at`、`is_starred`、`is_ignored`；在 `title` / `author` 建立 `pg_trgm` GIN 索引支撑中日英任意子串搜索；
   - `media_blobs`：`id`（`UUID PK`）、`sha256`（唯一）、`object_key`（内容寻址键如 `blobs/ab/cd/<sha256>`，跨 `fileblob` 与 `s3blob` 统一）、`content_type`、`size_bytes`、`width`、`height`、`created_at`；
   - `entry_images`：`id`（`UUID PK`）、`entry_id`、`media_blob_id`（可空）、`origin_url`、`position`、`is_cover`、`width`、`height`、`fetch_status`（`pending|ready|failed`）；
   - `entry_resources`：`id`（`UUID PK`）、`entry_id`、`kind`（`magnet|torrent|pan|direct_media|link`）、`label`、`url`（唯一约束 `(entry_id, url)`）、`access_code`、`size_bytes`、`source_location`（`post|comment|unlocked`）、`handled`、`extra_json`；
   - `unlock_ledger`：`id`（`UUID PK`）、`account_id`、`entry_id`、`currency`、`cost`、`trigger_kind`（`manual|rule`）、`status`（`pending|succeeded|failed`）、`job_id`、`created_at`。
3. **统一 Blob 存储抽象、加密凭据托管与安全护栏**：
   - 基于 `gocloud.dev/blob` 封装 `internal/storage`：支持 `fileblob`（`metadata=skip`）、`s3blob`（`aws-sdk-go-v2/service/s3`，兼容 RustFS / MinIO / R2，`BaseEndpoint` + `UsePathStyle`）与 `memblob`（单元测试）；
   - 实现 `internal/vault`（AES-256-GCM 随机 nonce 封装），密钥绝不写入日志或错误堆栈；
   - 可选单管理员认证中间件（cookie session / bearer token，未配置密码时仅面向本地开发开放并打告警日志）。
4. **OpenAPI 契约与 JobLoom 集成**：
   - 在 `api/openapi.yaml` 定义首阶段核心端点（`/healthz`、`/api/v1/sources`、`/api/v1/subscriptions`、`/api/v1/accounts`、`/api/v1/entries` 列表/详情/状态更新、`/api/v1/media/{id}`），通过 `oapi-codegen` 生成 `chi` strict server 并在 `scripts/gen.sh --check` 检查漂移；
   - 接入 `github.com/mudssky/jobloom/go` PostgreSQL 后端并自动执行 JobLoom schema 迁移，挂载只读 `/_jobloom/` Ops UI（不暴露 Worker `metadata_json` 中敏感信息）。

## Acceptance Criteria

- [x] `scripts/gen.sh --check` 通过（`oapi-codegen` 与 `sqlc` 零漂移）。
- [x] `testcontainers-go` 针对真实 PostgreSQL 容器跑通 `goose` 迁移 + `sqlc` CRUD/去重/全文检索 + JobLoom 同库初始化。
- [x] `internal/vault` 加解密、篡改拒绝与缺失密钥失败行为单测通过。
- [x] HTTP 契约测试覆盖 `/healthz`、`/api/v1/sources`、`/api/v1/subscriptions`、`/api/v1/entries` 及 `/_jobloom/` 只读挂载。
- [x] `golangci-lint run ./...` 与 `go test -race ./...` 全绿，且不含任何私有站点信息或凭据泄漏。
