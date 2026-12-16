# 多阶段极简 Go 容器镜像构建（支持 docker / podman 多架构构建）
FROM golang:1.24-alpine AS builder
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod ./
RUN go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/wecom-plugin ./cmd/wecom-plugin

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai PORT=8080
WORKDIR /app
COPY --from=builder /out/wecom-plugin /app/wecom-plugin
EXPOSE 8080
ENTRYPOINT ["/app/wecom-plugin"]
