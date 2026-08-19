# syntax=docker/dockerfile:1
FROM golang:1.25-alpine AS builder

WORKDIR /src
# 构建代理可通过 --build-arg 覆盖；默认值适配当前私有服务器访问 Go 模块的网络条件。
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/sync-server ./cmd/sync-server

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S -g 10001 novel \
    && adduser -S -D -H -u 10001 -G novel novel \
    && mkdir -p /data/books \
    && chown -R novel:novel /data

COPY --from=builder /out/sync-server /usr/local/bin/sync-server
USER novel
EXPOSE 8080
VOLUME ["/data/books"]
ENTRYPOINT ["/usr/local/bin/sync-server"]
