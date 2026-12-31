# M1-B：Worker 自动发现、内网凭据端点、内置 RSS 与封面宽高比缓存

## Goal

自动同步 jobloom_workers 到 sources 目录、提供受保护的内网 Worker 凭据拉取与 ingest.entries 消费管线、实现内置 RSS/Atom/JSON Feed 增量早停同步与本地图片缓存（记录 width/height）
