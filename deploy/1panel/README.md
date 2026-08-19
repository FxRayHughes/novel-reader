# 1Panel 私有部署

该目录用于把小说同步服务部署到 `/opt/1panel/service/novel-reader`。PostgreSQL 与 API 都不映射宿主机端口；API 同时加入 `novel-reader-internal` 与 `1panel-network`，固定使用内部地址 `172.18.255.10:18473`，供 host 网络模式的 OpenResty 反向代理。

OpenResty 配置位于 `openresty/`，部署到 1Panel 后由 `sync.maplex.top` 提供 HTTPS 入口。HTTP 强制跳转 HTTPS，上传请求采用流式反向代理，单请求上限为 132 MB；Let’s Encrypt 证书续期后通过 `reload.sh` 校验并热加载全量配置。

持久化目录：

- `data/postgres`：PostgreSQL 数据文件。
- `data/books`：用户上传的原始 TXT 文件。
- `source`：构建同步 API 镜像所需的 Go 源码。

API 容器以 UID/GID `10001:10001` 运行，因此部署前必须把 `data/books` 所有权设置为该用户。PostgreSQL 官方镜像负责初始化其数据目录权限。
