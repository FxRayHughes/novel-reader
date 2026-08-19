# 小说阅读器同步服务

该服务是可独立部署的 Go HTTP 后端，使用 PostgreSQL 保存密钥账户、书架、阅读进度、书签和已经解析好的章节，原始 TXT 保存到持久化卷。同一永久密钥可以连接多个设备，这些设备共享同一个用户、书架和 revision 时间线。

上传 TXT 时，服务会立即完成编码识别和章节切分，并在同一数据库事务中替换书籍元数据与章节。阅读阶段通过章节接口直接读取 PostgreSQL，不会重复扫描或解析整本文件。

## 启动

```bash
cd deploy/sync-server
cp .env.example .env
# 修改 .env 中的 POSTGRES_PASSWORD
docker compose --env-file .env up -d
```

默认监听 `http://127.0.0.1:8080`。公网部署时应在服务前配置 HTTPS 反向代理，不要直接暴露明文认证流量。

## 配置

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `POSTGRES_DB` | `novel_sync` | PostgreSQL 数据库名 |
| `POSTGRES_USER` | `novel` | PostgreSQL 用户 |
| `POSTGRES_PASSWORD` | 无 | 必填；若包含 URL 保留字符，需使用 URL 编码后的值构造连接串 |
| `SYNC_PORT` | `8080` | 宿主机监听端口 |
| `SYNC_MAX_UPLOAD_MB` | `128` | 首次启动时写入数据库的单个 TXT 上传上限 |
| `SYNC_ALLOW_REGISTRATION` | `true` | 首次启动时写入数据库的密钥申请开关 |
| `SYNC_ALLOWED_ORIGINS` | 空 | 允许跨域的来源，多个值用逗号分隔 |

`SYNC_MAX_UPLOAD_MB` 与 `SYNC_ALLOW_REGISTRATION` 只负责首次创建固定配置行。之后管理员可在桌面客户端运行时调整申请开关、上传上限及同步间隔范围，数据库值会跨重启保留。数据库连接、监听地址、文件路径与 CORS 仍属于启动参数，需要重启后生效。

## 密钥与管理员

- 只有管理员开启申请时，匿名公共配置才会令客户端展示“申请密钥”。
- 申请不需要审批；第一个申请用户自动成为管理员，后续申请用户是普通用户。
- 密钥格式为 `nrk_...`，服务端仅保存 SHA-256，明文只在签发时返回一次。
- 管理员可创建、禁用或提升用户，并为用户签发多个设备密钥或撤销旧密钥。
- 最后一个活跃管理员不能被禁用或降级，当前请求使用的管理员密钥不能撤销自身。
- 永久密钥必须通过 HTTPS 传输；公网部署不要直接使用明文 HTTP。

## API 示例

读取公共配置；仅当 `registrationEnabled=true` 时申请并保存响应中的 `userKey`：

```bash
curl http://127.0.0.1:8080/v1/config/public

curl -X POST http://127.0.0.1:8080/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"displayName":"Reader"}'

export USER_KEY='nrk_请替换为响应中只显示一次的密钥'
```

上传时完成章节切片：

```bash
curl -X POST http://127.0.0.1:8080/v1/books \
  -H "Authorization: Bearer $USER_KEY" \
  -F 'bookKey=my-book' \
  -F 'title=我的小说' \
  -F 'author=作者' \
  -F 'file=@/absolute/path/book.txt'
```

获取轻量目录和单章正文：

```bash
curl -H "Authorization: Bearer $USER_KEY" \
  http://127.0.0.1:8080/v1/books/my-book/chapters

curl -H "Authorization: Bearer $USER_KEY" \
  http://127.0.0.1:8080/v1/books/my-book/chapters/0
```

增量同步接口为 `GET /v1/sync?after=<revision>` 和 `PUT /v1/sync`。请求与快照包含 `library`、`progress`、`bookmarks` 和 `settings`；配置仅允许主题、语言、阅读排版及界面偏好白名单，设备路径和永久密钥不会上传。删除书籍使用 `DELETE /v1/books/{bookKey}`，服务会保留同步墓碑，同时删除原始文件和持久化章节。

桌面客户端可在书架首页打开“同步”，输入服务地址与密钥连接；也可以完全不连接服务端继续纯本地使用。连接后选择“上传本地并同步”完成首次迁移，后续可手动执行增量同步或启用 Go 后台周期同步。远端缺失的 TXT 会下载到本地数据库同目录的 `synced-books` 托管目录。

## 数据持久化

- `postgres-data`：账户、同步数据、章节标题与正文。
- `book-data`：原始 TXT 文件，供重新下载或灾备使用。

上传替换采用内容哈希文件名。只有新文件、章节和元数据全部成功后才删除旧文件，因此解析或数据库写入失败不会破坏旧版本。
