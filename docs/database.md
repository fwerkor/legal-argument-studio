# 数据库选型与部署

默认 SQLite 无需安装数据库服务；MySQL 8.0 与 PostgreSQL 16 可通过参数或环境变量切换。三种后端使用相同业务规则、分配、关系模型、事务与导出执行器；首次启动自动创建表和约束。不要将数据库口令提交到仓库。

| 环境变量 | 参数 | 默认 |
| --- | --- | --- |
| LEGALSTUDIO_DB_DRIVER | -db-driver | sqlite |
| LEGALSTUDIO_DB | -db | data/studio.db |
| LEGALSTUDIO_DSN | -dsn | 空（非 SQLite 必填） |
| LEGALSTUDIO_ADMIN_PASSWORD | — | 正式首次启动需至少12字符 |

## 本地运行

SQLite：`go run . -demo`

MySQL：预先创建空数据库和有该库建表权限的账户；设置
`LEGALSTUDIO_DB_DRIVER=mysql`，`LEGALSTUDIO_DSN=user:password@tcp(127.0.0.1:3306)/legalstudio?charset=utf8mb4`，再运行 `go run . -demo`。

PostgreSQL：预先创建空数据库和对应账户；设置
`LEGALSTUDIO_DB_DRIVER=postgresql`，`LEGALSTUDIO_DSN=postgres://user:password@127.0.0.1:5432/legalstudio?sslmode=disable`，再运行 `go run . -demo`。
连接远程数据库时使用 TLS（PostgreSQL 建议 sslmode=verify-full；MySQL 配置受信任的 TLS），避免明文传输。

Windows 可使用 PowerShell 的 `$env:变量名="值"`；`./start.ps1 -Demo -DatabaseDriver mysql`。
Linux / macOS 使用 `export 变量名=值` 或 `sh start.sh -demo -db-driver mysql`。
建议用环境变量提供 DSN，不把口令写入命令行历史。

## Docker Compose

为正式模式设置 LEGALSTUDIO_ADMIN_PASSWORD（至少 12 字符）；MySQL 另设 MYSQL_PASSWORD、MYSQL_ROOT_PASSWORD；PostgreSQL 另设 POSTGRES_PASSWORD。Compose 的 PostgreSQL URL 形式要求密码中的 URL 保留字符正确编码，建议使用足够长的随机字母数字密码。一次只启动一个 profile：

- `docker compose --profile sqlite up -d --build`
- `docker compose --profile mysql up -d --build`
- `docker compose --profile postgresql up -d --build`

预览入口均为 http://127.0.0.1:8765，数据库端口不暴露。单应用进程负责工作区状态；导出可以在独立 worker 运行。横向扩展多个应用实例需要进一步将会话及所有业务聚合迁出进程内缓存，本课程部署不承诺该模式。

## 一致性备份与跨后端恢复

停掉应用和导出 worker（防止备份过程中写入），使用与原服务相同的数据库配置：
`go run . -backup backups/studio.backup.zip`。
备份包含业务数据、原始文件、认证哈希、审计和导出成果；以 SHA-256 校验，须妥善保护，禁止上传到公开位置。

创建空数据库，切换数据库配置，执行
`go run . -restore backups/studio.backup.zip`。
恢复拒绝非空数据库；不包含明文密码、数据库 DSN 或运行时会话。重新登录即可继续使用。源数据库保持原状。SQLite、MySQL、PostgreSQL 也可使用各自的原生备份工具（需停服并按数据库文档恢复）。

## 数据库约束与兼容

复合外键保证关系参与项引用同一图；事务内保存图版本、图元和参与项；修订号比较并交换；唯一键约束单文书最终版。MySQL 用生成的可空键表达最终版唯一性；SQLite/PostgreSQL 使用部分唯一索引。导出作业通过事务、租约、心跳与最多三次超时重试恢复。测试 CI 使用全新数据库及同一套核心工作流。

