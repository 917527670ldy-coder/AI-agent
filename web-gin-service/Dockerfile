# syntax=docker/dockerfile:1.7

FROM golang:1.25-bookworm AS builder
WORKDIR /src

# 1) 先复制依赖清单，最大化利用 Docker 层缓存
COPY web-gin-service/go.mod web-gin-service/go.sum /src/web-gin-service/
WORKDIR /src/web-gin-service
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# 2) 再复制源码，避免频繁改代码导致依赖层失效
COPY web-gin-service /src/web-gin-service

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/web-gin-service .

# 运行阶段：使用更小的 distroless 基础镜像
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app/web-gin-service

COPY --from=builder /out/web-gin-service /app/web-gin-service/web-gin-service

# Web 服务要托管静态页面（按你当前 main.go 的相对路径）
COPY login-frontend /app/login-frontend
COPY hr-frontend /app/hr-frontend
COPY user-frontend /app/user-frontend

EXPOSE 8080
ENTRYPOINT ["/app/web-gin-service/web-gin-service"]
