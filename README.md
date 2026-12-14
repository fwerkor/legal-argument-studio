# 法律论证标注与教学支持系统 · 论证工作台

南京大学《软件工程二》团队课程项目。实现依据：团队 SRS / UC（2026-11-08）与 SDD（2026-12-09）。

## 快速启动

开发环境需要 Go 1.25 或更新版本，首次构建联网下载 go.mod 锁定的依赖。默认 SQLite 无需数据库服务、Node.js 或容器；也支持选择 MySQL 8.0 和 PostgreSQL 16。前端静态资源嵌入可执行文件。详见 [数据库选型与部署](docs/database.md)。

- Windows：PowerShell 执行 `./start.ps1 -Demo`
- Linux / macOS：`sh start.sh -demo`
- 手动：`go run . -demo`

浏览器打开 http://127.0.0.1:8765 。默认数据库为 data/studio.db，启动时自动创建。演示模式仅在空数据库初始化虚构案例，密码 demo1234；真实数据使用独立数据库并在首次启动设置 LEGALSTUDIO_ADMIN_PASSWORD（至少 12 字符），不要使用 -demo。

## 演示角色

| 账号 | 角色 |
| --- | --- |
| admin | 项目负责人（管理员、创建者、标注者、裁定者、教师） |
| annotator / annotator2 | 独立标注者 |
| reviewer | 裁定者 |
| teacher | 教师 |
| student | 学生 |

项目负责人进入「我的标注 → 继续标注」可查看预置命题及嵌套关系。划选原文、补充分类、连接图元、移动布局；进入人工裁定比较两份已提交候选，采用后人工修订并发布。成果中心下载结构化包，或校验再导入到独立任务。教学空间创建标准答案、开放练习、控制反馈公开。

## 模块及验证

- model.go：领域实体、标签/区间/关系校验与对象权限。
- main.go：HTTP 应用服务、会话、事务、状态迁移。
- database.go / store.go：SQLite、MySQL、PostgreSQL 适配，关系型数据表、外键、唯一约束、修订 CAS 及增量事务持久化。
- backup.go：一致性逻辑备份及跨数据库恢复。
- jobs.go：持久化导出队列与执行器；默认应用内执行，也可启动独立进程。
- diagram.go / xlsx.go：图示投影与多格式图形/分表工作簿。
- export.go：文件提取、结构化成果及再导入。
- web/：前端工作台，三栏可调整宽度、图形缩放、深浅主题。
- docs/defense.md：Marp 答辩稿（预览稿，非最终提交文件）。
- docs/defense-preview.pptx 与 docs/defense.html：供审核的 Marp 输出。重新生成：`npm ci && npm run slides`。

运行 `go test ./...` 与 `go vet ./...`。测试说明见 [验收记录](docs/verification.md) 和 [需求追踪](docs/requirements.md)。GitHub Actions 验证三种数据库及 Chromium / Edge。

如需独立导出工作进程，可分别运行 `go run . -demo -external-worker` 与 `go run . -worker`（先启动服务，再启动工作进程，二者使用相同 -db 参数；仅运行一个执行器）。在首次正式部署前修改演示密码，配置反向代理 TLS（默认仅绑定回环），备份数据库，按实际数据规模验收。扫描 PDF 需要人工录入/OCR，系统不会自动作出法律判断或教学评分。

## 提交包约定

审核通过后，仅打包源码、依赖清单、配置及运行说明，不包含 exe、运行数据、依赖缓存或 node_modules；另导出答辩 PPTX。
