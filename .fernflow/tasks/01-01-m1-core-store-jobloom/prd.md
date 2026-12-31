# M1-A：FeedLoom 核心数据模型、OpenAPI 契约与 JobLoom 接入

## Goal

搭建 `apps/feedloom` 的 Go 后端工程底座：基于 PostgreSQL（`pgx` + `sqlc` + 嵌入式 `goose`）完成核心业务表迁移与类型安全数据访问、AES-256-GCM 加密凭据托管、可选单管理员登录门禁、`api/openapi.yaml` 契约优先服务端骨架，以及 JobLoom PostgreSQL 队列引擎与 `/_jobloom/` 只读控制台挂载。

## Requirements

1. **配置与启动底座**：
   - 使用 `cobra`（`serve` / `migrate` 子命令）、`koanf`（默认 < TOML < 环境变量 < flag，未知键报错，secret 支持 `*_FILE`）与 `log/slog`（入口构造、显式依赖注入）。
   - 必填/关键配置：`DATABASE_URL`（或 `DATABASE_URL_FILE`）、`VAULT_MASTER_KEY`（32 字节密钥或 `*_FILE`）、`WORKER_API_TOKEN`（或 `*_FILE`）、`MEDIA_DIR`、`AUTH_PASSWORD`（可选，开启单管理员 Web 门禁）。
2. **PostgreSQL 核心 Schema（嵌入式 `goose` 迁移 + `sqlc` 查询）**：
   - `sources`：`id`、`kind`（`builtin_rss` / `worker`）、`display_name`、`auth_mode`（`none|optional|required`）、`capabilities_json`、`config_schema_json`、`display_hints_json`、`worker_status`、`last_seen_at`；
   - `accounts`：`id`、`source_id`、`label`、`status`（`valid|expired|challenge|disabled`）、`encrypted_secret`（AES-256-GCM 密文）、`balances_json`（多币种 JSONB）、`checkin_enabled`、`checkin_schedule`、`last_checkin_at`、`next_checkin_at`；
   - `subscriptions`：`id`、`source_id`、`account_id`（可空）、`group_name`、`title`、`config_json`、`schedule_cron`、`default_view`（`list|masonry|stream|split`）、`watermark_json`、`paused`、`pause_reason`；
   - `entries`：`id`、`source_id`、`subscription_id`、`external_id`（唯一约束 `(source_id, external_id)`）、`url`、`title`、`author`、`summary`、`body_html`、`body_text`、`published_at`、`last_reply_at`、`fetched_at`、`metrics_json`、`tags`（`TEXT[]`）、`extra_json`（`JSONB`）、`lock_kind`、`lock_unlocked`、`lock_cost`、`lock_currency`、`lock_currency_label`、`is_read`、`is_starred`、`is_ignored`、`search_tsv`（全文检索生成列或触发索引）；
   - `entry_images`：`id`、`entry_id`、`media_blob_id`（可空）、`origin_url`、`position`、`is_cover`、`width`、`height`、`fetch_status`；
   - `entry_resources`：`id`、`entry_id`、`kind`（`magnet|torrent|pan|direct_media|link`）、`label`、`url`、`access_code`、`source_location`（`post|comment`）、`extra_json`、`handled`；
   - `media_blobs`：`id`、`sha256`（唯一）、`content_type`、`size_bytes`、`width`、`height`、`storage_path`、`created_at`；
   - `unlock_ledger`：`id`、`account_id`、`entry_id`、`currency`、`cost`、`trigger_kind`（`manual|rule`）、`status`、`job_id`、`created_at`。
3. **加密凭据托管与安全护栏**：
   - 实现 `internal/vault`（AES-256-GCM 随机 nonce 封装），密钥绝不写入日志或错误堆栈；
   - 可选单管理员认证中间件（cookie session / bearer token，未配置密码时仅面向本地开发开放并打告警日志）。
4. **OpenAPI 契约与 JobLoom 集成**：
   - 在 `api/openapi.yaml` 定义首阶段核心端点（`/healthz`、`/api/v1/sources`、`/api/v1/subscriptions`、`/api/v1/accounts`、`/api/v1/entries` 列表/详情/状态更新、`/api/v1/media/{id}`），通过 `oapi-codegen` 生成 `chi` strict server 并在 `scripts/gen.sh --check` 检查漂移；
   - 接入 `github.com/mudssky/jobloom/go` PostgreSQL 后端并自动执行 JobLoom schema 迁移，挂载只读 `/_jobloom/` Ops UI（不暴露 Worker `metadata_json` 中敏感信息）。

## Acceptance Criteria

- [ ] `scripts/gen.sh --check` 通过（`oapi-codegen` 与 `sqlc` 零漂移）。
- [ ] `testcontainers-go` 针对真实 PostgreSQL 容器跑通 `goose` 迁移 + `sqlc` CRUD/去重/全文检索 + JobLoom 同库初始化。
- [ ] `internal/vault` 加解密、篡改拒绝与缺失密钥失败行为单测通过。
- [ ] HTTP 契约测试覆盖 `/healthz`、`/api/v1/sources`、`/api/v1/subscriptions`、`/api/v1/entries` 及 `/_jobloom/` 只读挂载。
- [ ] `golangci-lint run ./...` 与 `go test -race ./...` 全绿，且不含任何私有站点信息或凭据泄漏。
