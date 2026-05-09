#!/usr/bin/env bash
# 将所有工具链下载到 ./.tools/，无需 root，不污染系统环境
set -euo pipefail

cd "$(dirname "$0")/.."
ROOT="$(pwd)"
TOOLS="$ROOT/.tools"
DL="$TOOLS/dl"
mkdir -p "$TOOLS" "$DL" "$TOOLS/bin"

GO_VERSION="${GO_VERSION:-1.22.5}"
PROTOC_VERSION="${PROTOC_VERSION:-25.3}"
KIND_VERSION="${KIND_VERSION:-v0.23.0}"
KUBECTL_VERSION="${KUBECTL_VERSION:-v1.30.0}"

# 镜像源
GO_URL="https://golang.google.cn/dl/go${GO_VERSION}.linux-amd64.tar.gz"
PROTOC_URL="https://github.com/protocolbuffers/protobuf/releases/download/v${PROTOC_VERSION}/protoc-${PROTOC_VERSION}-linux-x86_64.zip"
KIND_URL="https://github.com/kubernetes-sigs/kind/releases/download/${KIND_VERSION}/kind-linux-amd64"
KUBECTL_URL="https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/amd64/kubectl"

fetch() {
  local url="$1" out="$2"
  if [[ -f "$out" ]]; then
    echo "[skip] $out already exists"
    return
  fi
  echo "[download] $url"
  curl -fL --retry 3 --connect-timeout 10 -o "$out.tmp" "$url"
  mv "$out.tmp" "$out"
}

# 1. Go 编译器
if [[ ! -x "$TOOLS/go/bin/go" ]]; then
  fetch "$GO_URL" "$DL/go.tar.gz"
  rm -rf "$TOOLS/go"
  tar -C "$TOOLS" -xzf "$DL/go.tar.gz"
fi
echo "[ok] go: $($TOOLS/go/bin/go version)"

# 2. protoc
if [[ ! -x "$TOOLS/protoc/bin/protoc" ]]; then
  fetch "$PROTOC_URL" "$DL/protoc.zip"
  rm -rf "$TOOLS/protoc"
  mkdir -p "$TOOLS/protoc"
  unzip -q "$DL/protoc.zip" -d "$TOOLS/protoc"
fi
echo "[ok] protoc: $($TOOLS/protoc/bin/protoc --version)"

# 3. kind
if [[ ! -x "$TOOLS/bin/kind" ]]; then
  fetch "$KIND_URL" "$TOOLS/bin/kind"
  chmod +x "$TOOLS/bin/kind"
fi
echo "[ok] kind: $($TOOLS/bin/kind --version)"

# 4. kubectl
if [[ ! -x "$TOOLS/bin/kubectl" ]]; then
  fetch "$KUBECTL_URL" "$TOOLS/bin/kubectl"
  chmod +x "$TOOLS/bin/kubectl"
fi
echo "[ok] kubectl: $($TOOLS/bin/kubectl version --client=true 2>&1 | head -1)"

# 5. protoc-gen-go + protoc-gen-go-grpc
source "$ROOT/env.sh"
echo "[install] protoc-gen-go"
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.2
echo "[install] protoc-gen-go-grpc"
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

echo
echo "All tools installed under .tools/. Run: source env.sh"
