# syntax=docker/dockerfile:1
# IsoMetAtlas server image: Go API + Rust engine + built Vue UI.
# OpenMS is a native sidecar root mounted at /opt/openms at runtime.

FROM node:22-bookworm-slim AS web-build
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build:release

FROM rust:1.88-bookworm AS engine-build
WORKDIR /engine
COPY engine/Cargo.toml engine/Cargo.lock ./
COPY engine/src ./src
RUN cargo build --release

FROM golang:1.24-bookworm AS api-build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/isometatlas-api ./cmd/isometatlas-api

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=api-build /out/isometatlas-api /app/bin/isometatlas-api
COPY --from=engine-build /engine/target/release/imat-engine /app/bin/imat-engine
COPY --from=web-build /web/dist /app/web-dist
COPY configs /app/configs
COPY deploy/entrypoint.sh /app/entrypoint.sh
RUN chmod +x /app/entrypoint.sh /app/bin/imat-engine \
    && mkdir -p /data
ENV ISOMETATLAS_ADDR=0.0.0.0:8080 \
    ISOMETATLAS_DATA_DIR=/data
EXPOSE 8080
ENTRYPOINT ["/app/entrypoint.sh"]
