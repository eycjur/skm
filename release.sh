#!/bin/sh
set -eu
mkdir -p dist
for os in linux darwin; do
  for arch in arm64 amd64; do
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w" -o dist/skm .
    tar -czf "dist/skm-$os-$arch.tar.gz" LICENSE THIRD_PARTY_NOTICES -C dist skm
  done
done
cd dist
shasum -a 256 skm-*.tar.gz > checksums.txt
