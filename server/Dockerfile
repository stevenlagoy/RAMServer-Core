# syntax=docker/dockerfile:1

# Build the documentation site.
FROM python:3.12-slim AS docs
WORKDIR /src
COPY scripts/requirements-docs.txt ./scripts/requirements-docs.txt
RUN pip install --no-cache-dir -r scripts/requirements-docs.txt
COPY zensical.toml ./
COPY docs/ docs/
RUN zensical build --strict

FROM --platform=$BUILDPLATFORM bufbuild/buf:1.73.0 AS buf
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS build
COPY --from=buf /usr/local/bin/buf /usr/local/bin/buf
WORKDIR /src

# Copy go files and download modules
COPY server/go.mod server/go.sum ./server/
RUN cd server && go mod download

# Generated protobuf code is gitignored, so generate it from the schema here
COPY buf.yaml buf.gen.yaml ./
COPY proto/ proto/
RUN buf generate

# Copy the rest of the server code
COPY server/ server/
# Overlay the generated documentation onto the embedded-site package.
COPY --from=docs /src/site/ ./server/internal/site/static/
WORKDIR /src/server
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -o /out/ramserver ./cmd/ramserver && chmod 755 /out/ramserver

# Export with --target binary --output type=local,dest=dist
FROM scratch AS binary
COPY --from=build /out/ramserver /ramserver

FROM alpine:3.20
WORKDIR /src/server
RUN adduser -D -u 10001 ramserver
WORKDIR /app
COPY --from=build /out/ramserver /app/ramserver
# A fresh named volume at /app/data can inherit this writable directory's
# ownership. Pre-existing volumes may still need an ownership adjustment.
RUN mkdir -p /app/data && chown ramserver:ramserver /app/data
USER ramserver
EXPOSE 8080
ENTRYPOINT ["/app/ramserver"]
