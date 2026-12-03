#!/bin/bash
# Build a Linux release binary of twf inside a RHEL 8 (UBI 8) container.
# Usage: scripts/build-in-rhel8.sh <version> <goarch> <output>
# Expects the repository to be the current directory.
set -euo pipefail

version="$1"
goarch="$2"
output="$3"

dnf install -y --setopt=install_weak_deps=False tar gzip >/dev/null

go_version="$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -n1)"
curl -fsSL "https://go.dev/dl/${go_version}.linux-${goarch}.tar.gz" | tar -xz -C /usr/local
export PATH="/usr/local/go/bin:${PATH}"
export GOTOOLCHAIN=local GOFLAGS=-buildvcs=false
go version

CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" \
  go build -trimpath -ldflags "-s -w -X main.version=${version}" -o "${output}" ./cmd/twf

cat /etc/redhat-release
"$(readlink -f "${output}")" -version
