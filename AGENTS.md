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

- **后端**：Go（纯 Go 零 CGO 优先），模块路径 `github.com/mudssky/feedloom`，依赖 `github.com/mudssky/jobloom/go`。
- **接口契约**：`api/openapi.yaml` 为前后端唯一 HTTP 契约来源，修改后须同步生成并校验。
- **前端**：`web/` 为独立 React + Vite + TypeScript SPA，构建产物由 Go `//go:embed` 打包进单二进制；支持小红书式图文瀑布流与可排序筛选列表双视图。
- **规划与任务**：使用 FernFlow（`.fernflow/`）按路线图与里程碑推进。
