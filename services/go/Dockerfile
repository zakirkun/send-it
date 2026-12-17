FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY internal ./internal
COPY cmd ./cmd
ARG SERVICE=ingest-api
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/service ./cmd/${SERVICE}

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=builder /out/service /usr/local/bin/service
ENTRYPOINT ["/usr/local/bin/service"]
