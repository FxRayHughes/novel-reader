# 墨读 Novel Reader

墨读是一个面向 TXT 小说的桌面阅读器，使用 Wails 3、Go、React 19 和 MUI 构建。它优先支持纯本地运行，也可以连接自部署的同步服务，在多个设备之间同步书架、阅读进度、书签和阅读配置。

## 特性

- 支持 UTF-8、UTF-16 LE/BE、GB18030 等常见 TXT 编码。
- Go 后端负责文本读取、编码识别、章节识别和章节持久化。
- 兼容中文“第 N 章”、卷标题、序章、番外、英文 `Chapter`/`Part`、Markdown 标题、数字序号等格式。
- 没有明确章节标题时，按自然段切分，避免整本小说显示成单页。
- 本地 SQLite 书架支持批量导入、最近阅读排序、文件失效提示和书籍公开/私有设置。
- 书集页由桌面端 Go 直接读取 [知轩藏书](https://zxcs.zip/) 的公开书目，支持搜索、分类和分页；点击加入后才通过同步服务下载并解析正文。
- 可选的 PostgreSQL 同步服务支持永久用户密钥、多设备登录、增量同步、书签、管理员配置和用户/设备密钥管理。
- 阅读器支持目录跟随正文、章节切换、左右方向键翻章、字号、行距、版心宽度和阅读纸张设置。

## 架构

```text
桌面端 React UI
        │ Wails binding
桌面端 Go ── 读取网站书目 / 读取本地 SQLite / 解析 TXT
        │ HTTPS（可选）
同步服务 Go ── PostgreSQL + 原始 TXT 存储
```

书集元数据由桌面端直接请求网站，默认页和筛选结果不会因为未连接同步服务而为空。同步服务只负责用户公开书籍、账户鉴权和按需下载；正文不会在用户浏览列表时批量下载。

## 开发环境

项目使用 [`mise`](https://mise.jdx.dev/) 管理 Go、Node.js 和相关 CLI。请先安装并激活项目所需工具，再执行命令。

```bash
mise install
mise exec -- go mod download
mise exec -- corepack pnpm --dir frontend install
mise exec -- wails3 generate bindings -clean=true
```

启动桌面开发模式：

```bash
mise exec -- wails3 dev -config ./build/config.yml -port 9245
```

常用检查：

```bash
mise exec -- go test ./...
mise exec -- npm --prefix frontend run typecheck
```

生产构建和打包由模板 Taskfile 提供。构建前请确认对应平台已经安装 Wails 3、WebView/WebKit 和平台 SDK。

## 同步服务部署

同步服务是可独立部署的 Go HTTP 服务，使用 PostgreSQL 保存用户、书架元数据、章节、阅读进度和书签，原始 TXT 文件保存到持久化目录。

### Docker Compose

```bash
cd deploy/sync-server
cp .env.example .env
# 编辑 .env，至少设置一个随机且足够长的 POSTGRES_PASSWORD
mise exec -- docker compose --env-file .env up -d
```

默认 Compose 配置仅用于本地或内网测试。公网部署建议使用 HTTPS 反向代理，并不要直接发布 API 容器端口。1Panel/OpenResty 示例和固定 Docker 网络配置见 [`deploy/1panel/`](deploy/1panel/)。

主要环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `POSTGRES_DB` | `novel_sync` | PostgreSQL 数据库名 |
| `POSTGRES_USER` | `novel` | PostgreSQL 用户 |
| `POSTGRES_PASSWORD` | 必填 | 数据库密码，仅保存在部署机 `.env` |
| `SYNC_MAX_UPLOAD_MB` | `128` | 单个 TXT 上传上限 |
| `SYNC_ALLOW_REGISTRATION` | `true` | 初始是否允许申请密钥 |
| `SYNC_ALLOWED_ORIGINS` | 空 | CORS 来源，多个值用逗号分隔 |

首次申请的用户自动成为管理员。管理员可以在桌面端调整注册开关、上传上限、同步间隔，并管理其他用户和设备密钥。服务端只保存密钥摘要，永久密钥明文只在签发时返回一次。

### API 概览

服务启动后提供：

- `GET /healthz`：健康检查。
- `GET /v1/config/public`：读取公开运行配置。
- `POST /v1/auth/register`：在允许注册时申请账户和永久密钥。
- `GET /v1/me`：读取当前密钥对应的账户信息。
- `GET /v1/catalog/books`：读取已物化的公开书籍。
- `POST /v1/catalog/books/{ownerID}/{bookKey}/add`：按需加入一本文本并触发解析。
- `GET /v1/books/{bookKey}/chapters` 与 `GET /v1/books/{bookKey}/chapters/{index}`：读取章节目录和单章正文。
- `GET /v1/sync?after={revision}` 与 `PUT /v1/sync`：执行增量同步。

所有需要账户的请求使用：

```http
Authorization: Bearer nrk_...
```

不要把真实密钥、数据库密码、SSH 私钥或生产环境 `.env` 提交到 Git 仓库。

## 项目目录

- `internal/services/book/`：编码识别、文本读取和章节解析。
- `internal/services/library/`：本地 SQLite 书架、公开/私有状态和最近阅读。
- `internal/services/syncclient/`：桌面端同步客户端及网站书集聚合。
- `internal/syncserver/`：独立部署的同步 API、账户、书籍和管理员逻辑。
- `internal/storage/`：SQLite 模型、迁移和本地数据目录。
- `frontend/src/pages/HomePage/`：书架首页、书集、搜索、分类和导入交互。
- `frontend/src/pages/ReaderPage/`：正文、目录、章节导航和阅读设置。
- `deploy/sync-server/`：通用 Docker Compose 部署文件。
- `deploy/1panel/`：1Panel/OpenResty 私有部署示例。

## 数据与隐私

- 不连接同步服务时，书籍、阅读进度和配置只保存在本机。
- 只有用户主动连接并执行同步后，本地 TXT 才会上传到配置的同步服务。
- 书集列表只读取书名、作者、分类和站点 ID 等元数据；点击加入后才下载正文。
- 服务端原始 TXT 和 PostgreSQL 数据必须使用独立持久化卷，并纳入部署方自己的备份策略。
- 公网部署必须启用 HTTPS，并限制 PostgreSQL 仅在 Docker 内部网络可访问。

## 贡献

1. 使用 `mise` 安装项目工具。
2. 修改 Go 或 React 代码时同步更新有意义的注释和文档。
3. 提交前运行 `mise exec -- go test ./...` 与 `mise exec -- npm --prefix frontend run typecheck`。
4. 使用 Conventional Commits，例如 `feat: add catalog pagination`。

## 许可证

当前仓库尚未声明开源许可证。若要公开分发，请先补充合适的 `LICENSE` 文件并确认依赖许可证与内容来源符合你的使用场景。
