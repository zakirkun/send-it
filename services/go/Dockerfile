# Multi-stage static multi-arch Go build for ingest-api and smtp-ingress
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG BIN_NAME=ingest-api
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/sendit-bin ./cmd/${BIN_NAME}

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 sendit
WORKDIR /app
COPY --from=builder /out/sendit-bin /usr/local/bin/sendit-bin
USER sendit
ENTRYPOINT ["/usr/local/bin/sendit-bin"]
