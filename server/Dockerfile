# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS build
COPY --from=bufbuild/buf:1.73.0 /usr/local/bin/buf /usr/local/bin/buf
WORKDIR /src

# Debug
RUN echo "=== BUILD CONTEXT ===" && ls -la / && \
    echo "=== SERVER DIRECTORY ===" && ls -la /server || true && \
    echo "=== ROOT DIRECTORY ===" && ls -la /src

# Copy go files and download modules
COPY server/go.mod server/go.sum ./server/
RUN cd server && go mod download

# Generated protobuf code is gitignored, so generate it from the schema here
COPY buf.yaml buf.gen.yaml ./
COPY proto/ proto/
RUN buf generate

# Copy the rest of the server code
COPY server/ server/
WORKDIR /src/server
RUN CGO_ENABLED=0 go build -o /out/ramserver ./cmd/ramserver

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
