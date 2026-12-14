#!/bin/sh
set -eu
cd "$(dirname "$0")"
command -v go >/dev/null || { echo 'Install Go 1.25+ from https://go.dev/dl/'; exit 1; }
go mod download
exec go run . "$@"
