# Source this file: `source env.sh`
# All toolchain is project-local; `rm -rf` the project dir wipes it cleanly.
PROJECT_ROOT="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
export PROJECT_ROOT

export GOROOT="$PROJECT_ROOT/.tools/go"
export GOPATH="$PROJECT_ROOT/.gopath"
export GOCACHE="$PROJECT_ROOT/.gocache"
export GOMODCACHE="$PROJECT_ROOT/.gomodcache"
export GOPROXY="https://goproxy.cn,direct"
# unset GOPROXY
# unset HTTPS_PROXY
# unset HTTP_PROXY

export GOSUMDB="sum.golang.google.cn"
export GOBIN="$PROJECT_ROOT/.tools/bin"

export PATH="$GOROOT/bin:$GOBIN:$PROJECT_ROOT/.tools/protoc/bin:$PATH"

export KUBECONFIG="$PROJECT_ROOT/.kube/config"
mkdir -p "$(dirname "$KUBECONFIG")" "$GOBIN" "$GOPATH" "$GOCACHE" "$GOMODCACHE"
