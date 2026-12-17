FROM rust:1.86-slim-bookworm AS builder
WORKDIR /app
COPY Cargo.toml ./
COPY src ./src
RUN cargo build --release

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=builder /app/target/release/guard-engine /usr/local/bin/guard-engine
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/guard-engine"]
