# Multi-stage static Go build for ingest-api and smtp-ingress (S5-04)
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG BIN_NAME=ingest-api
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/sendit-bin ./cmd/${BIN_NAME}

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 sendit
WORKDIR /app
COPY --from=builder /out/sendit-bin /usr/local/bin/sendit-bin
USER sendit
ENTRYPOINT ["/usr/local/bin/sendit-bin"]
