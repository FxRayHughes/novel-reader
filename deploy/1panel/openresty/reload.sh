#!/bin/sh
set -eu

# 证书续期后先校验全量 1Panel OpenResty 配置，避免单站错误影响其他网站的热加载。
container_name=$(docker ps --filter ancestor=1panel/openresty:1.27.1.2-5-1-focal --format '{{.Names}}' | head -n 1)
test -n "$container_name"
docker exec "$container_name" openresty -t
docker exec "$container_name" openresty -s reload
