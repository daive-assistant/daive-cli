#!/bin/sh
# Builds what a release holds in dist/: `scripts/build.sh v0.1.0`.
# An archive is named after what `uname -s` and `uname -m` say, so that the install command of the
# README finds its own.
set -eu
cd "$(dirname "$0")/.."

version=$1
rm -rf dist
mkdir dist

build() {
  folder=$(mktemp -d)
  CGO_ENABLED=0 GOOS=$2 GOARCH=$3 go build -trimpath -ldflags "-s -w -X main.release=$version" -o "$folder/daive" ./cmd/daive
  cp LICENSE "$folder/"
  tar -czf "dist/daive_$1.tar.gz" -C "$folder" daive LICENSE
  rm -r "$folder"
}

build Darwin_arm64 darwin arm64
build Darwin_x86_64 darwin amd64
build Linux_x86_64 linux amd64
build Linux_aarch64 linux arm64

cd dist
shasum -a 256 *.tar.gz >checksums.txt
