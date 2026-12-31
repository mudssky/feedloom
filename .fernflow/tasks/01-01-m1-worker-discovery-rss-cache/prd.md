# M1-B：Worker 自动发现、内网凭据/媒体端点、内置 RSS 与极简 Python SDK

## Goal

打通 FeedLoom 的数据采集闭环：自动发现 JobLoom 在线外部 Worker 并同步至 `sources` 目录，提供受 Worker Token 保护的内网凭据拉取与附件图片上传端点，实现 `ingest.entries` 统一入库消费管线、公开外链图异步本地缓存（含真实宽高比）、内置 `gofeed/v2` RSS/Atom/JSON Feed 增量早停同步，以及极简 `sdk/python` 帮助包供外部 Worker 立即接入联调。

## Requirements

1. **Worker 自动发现同步器**：
   - 定时从 JobLoom `jobloom_workers` 读取在线 Worker 的 `metadata_json` 中声明的 `sources[]`（`source_id`、`display_name`、`auth_mode`、`queues`、`job_types`、`config_schema`、`display_hints`、`default_rate_limit`），自动 upsert 到 `sources` 表并同步注册对应的 JobLoom `resource_limits`；
   - 标记离线超时 Worker 关联源的 `worker_status = offline`（保留已有历史订阅与条目）。
2. **受保护的内部 Worker 端点（独立 `X-FeedLoom-Worker-Token` 鉴权）**：
   - `POST /internal/v1/credentials/resolve`：按 `{ account_id }` 解密返回凭据对象，审计记录调用但不打印明文；
   - `POST /internal/v1/media`：接收 Worker 上传的受登录/防盗链保护图片（大小上限 + 魔数 MIME 校验），计算 SHA-256 去重后经 `gocloud.dev/blob`（本地 `fileblob` 或 S3/RustFS `s3blob`）写入对象存储，解析真实 `width` / `height` 并写入 `media_blobs`，返回 `{ media_id, width, height, content_type }`。
3. **统一入库管线（`ingest.entries`）与公开外链图缓存**：
   - 注册 Go 侧 JobLoom Handler 消费 `ingest.entries`（支持列表摘要写入与详情/解锁补全合并，保留人工已读/收藏状态不回退，同步维护 `cover_media_id` / `cover_width` / `cover_height` 与计数冗余字段）；
   - 对只带 `origin_url` 且未绑定 `media_blob_id` 的图片异步入队 `media.fetch`（带显式超时、单文件体积上限与 SSRF 内网地址拦截），经 `gocloud.dev/blob` 去重落库并回填 `width` / `height`；
   - 同步记录解锁结果与账号最新多币种余额快照，遇 `auth_required` / `verification_required` 永久错误自动将对应账号置为 `expired` / `challenge` 并暂停关联订阅。
4. **内置 RSS / Atom / JSON Feed 适配器（`gofeed/v2`）**：
   - 作为内置源 `builtin.rss` 注册，通过 JobLoom Schedule 定时派发增量同步；
   - 支持按 `GUID` / 链接哈希去重与连续命中已存条目的水位线早停（Early Stop），自动提取正文首图与资源链接。
5. **极简开放 Python Worker 辅助包（`sdk/python/`）**：
   - 提供最小封装：构造合规的 `metadata_json`（含 `sources` 与 `display_hints`）、调用 `/internal/v1/credentials/resolve` 与 `/internal/v1/media`、校验并向 `ingest.entries` 回流标准 `FeedEntry`（不绑死依赖版本）。

## Acceptance Criteria

- [ ] Worker 注册到 `jobloom_workers` 后自动出现在 `/api/v1/sources` 并保留 `display_hints` 与 `config_schema`。
- [ ] 无效或缺失 `X-FeedLoom-Worker-Token` 访问 `/internal/v1/*` 均返回 401；有效 Token 可换取凭据与上传去重图片并得到准确宽高比。
- [ ] 内置 `gofeed/v2` 适配器针对本地 `httptest` 模拟 RSS/Atom/JSON Feed 跑通增量同步、早停去重与封面本地缓存。
- [ ] 外部 Python 测试脚本（基于 `sdk/python`）可针对真实 PostgreSQL 完成注册 → 领任务 → 回流 `ingest.entries` → 查询 `/api/v1/entries` 的端到端联调。
- [ ] `go test -race ./...`、`golangci-lint run ./...` 与 `sdk/python` `pytest` 全部通过。
