# syntax=docker/dockerfile:1.7

FROM golang:1.25-bookworm AS builder
WORKDIR /src

# 1) 先复制依赖清单，利用缓存
COPY logic-grpc-service/go.mod logic-grpc-service/go.sum /src/logic-grpc-service/
WORKDIR /src/logic-grpc-service
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# 2) 再复制源码
COPY logic-grpc-service /src/logic-grpc-service

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/logic-grpc-service .

# 运行阶段：使用 slim，并安装 PDF 提取相关工具（RAG 简历解析依赖）
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    tzdata \
    poppler-utils \
    tesseract-ocr \
    tesseract-ocr-chi-sim \
    tesseract-ocr-eng \
    netcat-openbsd \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app/logic-grpc-service
COPY --from=builder /out/logic-grpc-service /app/logic-grpc-service/logic-grpc-service

EXPOSE 9090
ENTRYPOINT ["/app/logic-grpc-service/logic-grpc-service"]
