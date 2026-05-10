# voteserver

技术分享会主题投票系统 —— Go + gRPC + Redis + Kubernetes 微服务。

## 环境准备

所有工具链装进 `.tools/`，删除项目目录即可清理。

```bash
bash scripts/bootstrap.sh   # 一次性
source env.sh               # 每个 shell 都要 source
```

唯一系统依赖：Docker

## 构建与测试

```bash
make build       # 编译两个 server
make test        # 单元测试 + 集成测试
make cover       # 覆盖率
```

## 部署到本地 K8s（kind）

```bash
make kind-up     # 创建 kind 集群（含端口映射 :8080）
make deploy      # 构建镜像 + 加载到 kind + apply 全部 manifest
# 浏览器打开 http://localhost:8080
```

预期效果：

- `kubectl get pods` 看到 redis × 1，grpcserver × 3，httpserver × 3
- 前端可投票/撤票，多窗口并发投票计数正确

## 一键清理

```bash
make undeploy && make kind-down
docker rmi voteserver/httpserver:dev voteserver/grpcserver:dev
rm -rf <projectDir>                        # 项目+全部工具链清空
```

## API

| 方法   | 路径             | 描述                                             |
| ---- | -------------- | ---------------------------------------------- |
| POST | `/api/vote`    | body `{"topic":"go"}`，header `X-User-ID: <id>` |
| POST | `/api/unvote`  | 同上，撤销                                          |
| GET  | `/api/results` | `{"go":42,"k8s":17,"ebpf":9}`                  |
| GET  | `/healthz`     | 存活检查                                           |
| GET  | `/metrics`     | Prometheus 指标                                  |

返回 `{"ok":true,"applied":<bool>}`，`applied=false` 表示幂等命中。