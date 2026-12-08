# Releasing RAMServer-Core

Steps for cutting a release with binaries built in Docker. Run every command from the **repository root**, because the build context needs `proto/`, `buf.yaml`, and `server/`. Each step shows Bash, PowerShell, and cmd versions.

## 1. Before you start

- [ ] `main` is up to date and CI is green.
- [ ] `LICENSE` is present and has a real copyright line (or a `NOTICE` file exists).
- [ ] The protocol version matches everywhere: `ProtocolVersion` in `server/internal/transport/codec.go`, `docs/protocol.md`, `docs/writing-a-client.md`, and `server/cmd/loadtest/main.go`.
- [ ] The top of `server/Dockerfile` pins both base images to the build platform, so cross builds run natively and `--platform windows/amd64` works (no Windows variant of the Go or buf images exists):

  ```dockerfile
  FROM --platform=$BUILDPLATFORM bufbuild/buf:1.73.0 AS buf
  FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS build
  COPY --from=buf /usr/local/bin/buf /usr/local/bin/buf
  ```

  The `TARGETOS` and `TARGETARCH` arguments still choose the output platform.
- [ ] If the release should ship `leanclient` or `ramadmin`, add them to the build and `binary` stages of `server/Dockerfile` (currently only `./cmd/ramserver` is built).

## 2. Set the version

Bash:

```bash
VERSION=v1.0.0
```

PowerShell:

```powershell
$VERSION = "v1.0.0"
```

cmd (use `%VERSION%` wherever the other shells use `$VERSION`):

```bat
set VERSION=v1.0.0
```

## 3. Build the binaries

The `binary` stage of `server/Dockerfile` is a `FROM scratch` image containing only the server. It runs `buf generate` and builds with `CGO_ENABLED=0`. The output file is always named `ramserver`, so the Windows build needs an `.exe` rename.

Bash:

```bash
rm -rf dist
for p in linux/amd64 linux/arm64 windows/amd64; do
  docker buildx build -f server/Dockerfile --target binary \
    --platform $p --output type=local,dest=dist/${p//\//-} .
done
mv dist/windows-amd64/ramserver dist/windows-amd64/ramserver.exe
```

PowerShell:

```powershell
Remove-Item -Recurse -Force dist -ErrorAction SilentlyContinue
foreach ($p in "linux/amd64", "linux/arm64", "windows/amd64") {
    $out = "dist/" + $p.Replace("/", "-")
    docker buildx build -f server/Dockerfile --target binary --platform $p --output "type=local,dest=$out" .
}
Rename-Item dist/windows-amd64/ramserver ramserver.exe
```

cmd:

```bat
rmdir /s /q dist
docker buildx build -f server/Dockerfile --target binary --platform linux/amd64 --output type=local,dest=dist/linux-amd64 .
docker buildx build -f server/Dockerfile --target binary --platform linux/arm64 --output type=local,dest=dist/linux-arm64 .
docker buildx build -f server/Dockerfile --target binary --platform windows/amd64 --output type=local,dest=dist/windows-amd64 .
ren dist\windows-amd64\ramserver ramserver.exe
```

A single host-platform build (any shell): `docker build -f server/Dockerfile --target binary --output type=local,dest=dist .`

## 4. Smoke test

Start the binary, then connect with `go run ./cmd/leanclient` from `server/`, or run `go test -race ./...` from `server/`.

Bash:

```bash
./dist/linux-amd64/ramserver
```

PowerShell:

```powershell
.\dist\windows-amd64\ramserver.exe
```

cmd:

```bat
dist\windows-amd64\ramserver.exe
```

## 5. Package

Windows 10 and later include `tar.exe`, so the cmd version uses it for both archive types.

Bash:

```bash
mkdir -p dist/release
for d in linux-amd64 linux-arm64; do
  tar -C dist/$d -czf dist/release/ramserver-$VERSION-$d.tar.gz ramserver
done
(cd dist/windows-amd64 && zip ../release/ramserver-$VERSION-windows-amd64.zip ramserver.exe)
(cd dist/release && sha256sum * > SHA256SUMS)
```

PowerShell:

```powershell
New-Item -ItemType Directory -Force dist/release | Out-Null
foreach ($d in "linux-amd64", "linux-arm64") {
    tar -C "dist/$d" -czf "dist/release/ramserver-$VERSION-$d.tar.gz" ramserver
}
Compress-Archive -Path dist/windows-amd64/ramserver.exe -DestinationPath "dist/release/ramserver-$VERSION-windows-amd64.zip"
(Get-ChildItem dist/release -File | ForEach-Object {
    (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower() + "  " + $_.Name
}) | Set-Content -Encoding ascii dist/release/SHA256SUMS
```

cmd:

```bat
mkdir dist\release
tar -C dist\linux-amd64 -czf dist\release\ramserver-%VERSION%-linux-amd64.tar.gz ramserver
tar -C dist\linux-arm64 -czf dist\release\ramserver-%VERSION%-linux-arm64.tar.gz ramserver
tar -a -c -f dist\release\ramserver-%VERSION%-windows-amd64.zip -C dist\windows-amd64 ramserver.exe
powershell -NoProfile -Command "(Get-ChildItem dist/release -File | ForEach-Object { (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower() + '  ' + $_.Name }) | Set-Content -Encoding ascii dist/release/SHA256SUMS"
```

## 6. Tag and publish

Bash:

```bash
git tag -a $VERSION -m "RAMServer-Core $VERSION"
git push origin $VERSION
gh release create $VERSION dist/release/* --title "$VERSION" --generate-notes
```

PowerShell (PowerShell does not expand `*` for native commands, so list the files):

```powershell
git tag -a $VERSION -m "RAMServer-Core $VERSION"
git push origin $VERSION
gh release create $VERSION (Get-ChildItem dist/release -File).FullName --title $VERSION --generate-notes
```

cmd (create the release, then upload each file):

```bat
git tag -a %VERSION% -m "RAMServer-Core %VERSION%"
git push origin %VERSION%
gh release create %VERSION% --title "%VERSION%" --generate-notes
for %f in (dist\release\*) do gh release upload %VERSION% "%f"
```

In a `.bat` script, write `%%f` instead of `%f`.

## 7. Optional: container image and hosted deploy

Any shell (use `%VERSION%` in cmd):

```bash
docker build -f server/Dockerfile -t ramserver-core:$VERSION .
```

The hosted Cloud Run service deploys through `cloudbuild.yaml`; see `docs/ADMIN-TOOLS.md` for the staging and production commands.

## 8. After release

- [ ] Confirm the GitHub release page lists all archives and `SHA256SUMS`.
- [ ] Download one archive, verify its checksum, and run it.
- [ ] Note any follow-up work in an issue.