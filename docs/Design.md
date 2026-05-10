# voteserver 文档

技术分享会主题投票系统 —— Go + gRPC + Redis + Kubernetes 微服务

## 项目组织结构

```
proto/                  gRPC 接口定义与生成的 Go stubs
internal/grpcserver/    gRPC 业务逻辑服务实现
internal/httpserver/    HTTP 业务逻辑服务实现
cmd/grpcserver/         grpcserver 进程入口
cmd/httpserver/         httpserver 进程入口
web/                    前端静态页面
deploy/k8s/             Redis / grpcserver / httpserver 的 K8s 配置
deploy/kind/            kind 本地集群配置
test/integration/       测试
docs/                   设计文档
scripts/bootstrap.sh    下载 Go/protoc/kind/kubectl 到 .tools/
env.sh                  设置 GOROOT/GOPATH/PATH/KUBECONFIG
Makefile                一些常用命令
```

`internal/` 下划分两个包，避免互相依赖，便于单测。

```
internal/
├── grpcserver/                gRPC 服务实现
│   ├── server.go              设计三个 RPC 和参数校验
│   ├── store.go               封装 Redis 客户端
│   ├── topics.go              允许的 topic 白名单
│   ├── metrics.go             Prometheus 指标
│   ├── lua/vote.lua           原子投票脚本
│   ├── lua/unvote.lua         原子撤销脚本
│   ├── server_test.go         RPC 层单测
│   └── store_test.go          Store 层单测
└── httpserver/                网关实现
    ├── handler.go             三个 handler
    ├── metrics.go             HTTP 指标
    └── handler_test.go        handler 单测
```

`store.go` 只负责 Redis I/O， `server.go` 只做协议层和参数校验。减少耦合，方便后续换存储或换协议。`httpserver` 做协议转换和透传，可以横向扩容。

## 微服务设计

```
            Browser
              │ HTTP /api/vote {topic}, X-User-ID: <id>
              ▼
       ┌──────────────┐  3 副本
       │  httpserver  │  无状态 HTTP 网关和静态前端
       └──────┬───────┘
              │ gRPC（dns:/// + 负载均衡）
              ▼
       ┌──────────────┐  3 副本
       │  grpcserver  │  业务逻辑
       └──────┬───────┘
              │ Redis 协议
              ▼
       ┌──────────────┐  1 副本
       │    Redis     │  持久化存储
       └──────────────┘
```

### httpserver

httpserver 是一个无状态的 HTTP 网关，同时作为前端静态文件服务器，以 3 副本部署，通过 `Service: NodePort` 暴露到宿主机 `:8080`。进程启动时会建立一条到 `dns:///grpcserver.default.svc.cluster.local:50051` 的 gRPC 长连接，并配置负载均衡，请求能落到 3 个 grpcserver Pod。每个进入的 HTTP 请求都使用 `context.WithTimeout(3s)` 处理，防止 grpcserver 响应超时，影响正常 HTTP 连接；同时通过 `MetricsMiddleware` 在 path 维度上记录请求数、耗时和响应状态码。

对外暴露的 API 如下：


| 方法+路径              | 请求体              | 必填 Header       | 返回                                 |
| ------------------ | ---------------- | --------------- | ---------------------------------- |
| `POST /api/vote`   | `{"topic":"go"}` | `X-User-ID: xx` | `{"ok":true,"applied":true/false}` |
| `POST /api/unvote` | `{"topic":"go"}` | `X-User-ID: xx` | `{"ok":true,"applied":true/false}` |
| `GET /api/results` | —                | —               | `{"go":3,"k8s":1,"ebpf":0}`        |
| `GET /healthz`     | —                | —               | `ok`（k8s 探针用）                      |
| `GET /metrics`     | —                | —               | Prometheus 指标                      |
| `GET /`            | —                | —               | 前端静态文件 (`web/`)                    |


返回字段中的 `applied` 表示状态是否真正变更：`true` 是首次投票或撤销成功，`false` 表示空操作。

### grpcserver

grpcserver 是承载业务逻辑的核心服务，同样以 3 副本部署。它的 Service 被声明成 `clusterIP: None`，这样 httpserver 通过 `dns:///` 解析时可以得到全部 Pod IP，从而在客户端做轮询负载均衡。进程内部用 `grpc.UnaryInterceptor` 统计 RPC 指标，并额外使用 `:9090` 的 HTTP 端口暴露 `/metrics` 和 `/healthz`，分别交给 Prometheus 抓取和 k8s liveness 探针使用；同时注册了 `grpc.health.v1.Health` 服务和 `reflection`，方便用 `grpcurl` 调试或被 sidecar 探活。

gRPC 服务定义见 `proto/vote.proto`：

```protobuf
service VoteService {
  rpc Vote       (VoteRequest) returns (VoteReply);
  rpc Unvote     (VoteRequest) returns (VoteReply);
  rpc GetResults (Empty)       returns (ResultsReply);
}
```

`VoteRequest` 携带 `user_id` 和 `topic`，任一为空或 `topic` 不在白名单都会被拒绝并返回 `InvalidArgument`。`VoteReply.applied` 与 HTTP 语义一致。`GetResults` 始终把 `AllowedTopics` 中的全部 topic 都返回给前端，未投过的也以 0 出现，避免前端特殊处理。

## 数据库结构设计


| Key                  | 类型  | 内容                 |
| -------------------- | --- | ------------------ |
| `vote:user:{userID}` | SET | 该用户投过的 topic ID 集合 |
| `vote:count:{topic}` | INT | 该 topic 的当前票数      |


这里把数据拆成两类 key，拆开之后，`GetResults` 只需要一条 `MGET` 把所有 topic 的票数取回，不用搜索全部用户。

记录“某个用户是否投过某个 topic”用 SET 而不是 hash 或 string，是因为 `SISMEMBER` 和 `SADD` 都是 O(1)，支持一个用户投多个 topic，也方便用 `SREM` 反向实现撤销。票数则用独立的 INT 计数器，让 `INCR/DECR` 与 SET 操作在同一个 Lua 脚本里原子执行，计数和成员关系保持一致，不会出现票数对不上的情况。

## 关键技术点

### 处理并发

使用lua脚本实现不漏投，不重投。详细可见 `internal/grpcserver/lua/vote.lua`：

```lua
if redis.call('SISMEMBER', KEYS[1], ARGV[1]) == 1 then
  return 0          -- 已投过，无需操作
end
redis.call('SADD', KEYS[1], ARGV[1])
redis.call('INCR', KEYS[2])
return 1
```

Redis 单线程保证脚本内多个命令原子执行，因此：


| 并发场景                              | 结果                            |
| --------------------------------- | ----------------------------- |
| 同一 user 并发对同 topic 多次点击           | 仅 1 次 +1，其余返回 `applied=false` |
| 不同 user 并发对同 topic 投票             | 每个 user 各 +1，无丢失              |
| httpserver 重试导致 grpcserver 收到重复请求 | 因基于 user+topic 状态判断，幂等        |
| grpcserver 部分实例宕机                 | 客户端重试到健康实例，幂等                 |


使用 Lua 脚本实现并发控制，相比引入分布式锁，开销更低。

正常处理流程为：httpserver 收到请求后同步等待 grpcserver 返回，grpcserver 执行 Lua 脚本写入 Redis 后再逐层返回响应；若中间任一环节失败，httpserver 会直接返回 500，前端重试即可。

### k8s部署过程

`deploy/` 目录组织：

```
deploy/
├── kind/cluster.yaml          本地 kind 集群
├── k8s/redis.yaml             Redis Deployment(1副本) + ConfigMap + Service
├── k8s/grpcserver.yaml        grpcserver Deployment(3副本) + Headless Service
├── k8s/httpserver.yaml        httpserver Deployment(3副本) + NodePort Service
├── k8s/prometheus.yaml        Prometheus + Service
├── k8s/grafana.yaml           Grafana + dashboard
└── grafana/dashboard.json     Grafana 仪表板
```

Redis 部分采用单副本和`strategy: Recreate` 的部署方式，避免滚动更新时两个实例同时访问同一份数据；同时开启 `appendonly yes / appendfsync everysec`，进程异常退出最多丢失 1 秒数据，并通过 `maxmemory-policy noeviction` 防止票数 key 被淘汰。

grpcserver 部署 3 副本，其 Service 被声明为 Headless。这样 httpserver 在使用 `dns:///grpcserver...` 解析时，DNS 会一次返回 3 个 Pod IP，gRPC 客户端可与每个 Pod 建立长连接并按 round-robin 轮询。健康检查方面，`readinessProbe` 使用 `tcpSocket :50051`，gRPC 端口可用即开始接收流量；`livenessProbe` 使用 `:9090/healthz`，在进程不可用时触发重启。

httpserver 同样部署 3 副本，`Service.type: NodePort` 固定 nodePort 为 30080，配合 kind 的 `extraPortMappings` 将宿主机 `:8080` 映射进集群内部。

Prometheus 通过 `kubernetes_sd_configs: pod` 自动发现目标，根据 Pod 上的 `prometheus.io/scrape=true` 与 `prometheus.io/port=...` 注解决定是否抓取，这两个注解已配置在 grpcserver/httpserver 的 Pod 模板中。Grafana 则通过 ConfigMap 注入数据源，启动后即可直接查看监控面板。

完整部署流程封装在 `Makefile` 里：

```bash
make tools          # 下载 go/protoc/kind/kubectl 到 .tools/
make proto          # 生成 proto stubs
make images         # 本地 docker build 两个镜像
make kind-up        # 创建 kind 集群并把镜像 load 进去
make deploy         # kubectl apply -f deploy/k8s/
# 浏览器访问 http://localhost:8080
```

### 单元测试

`internal/grpcserver/store_test.go` 验证 Store 层的正确性，包括单次投票结果、并发同 user 的去重、并发多 user 不丢票，以及撤销后再投的状态切换；`internal/grpcserver/server_test.go` 关注 RPC 协议层，覆盖参数校验、未知 topic 被拒绝以及 `GetResults` 始终返回全部 topic 这几条规则；`test/integration/integration_test.go` 进行端到端测试，直连 grpcserver、grpcserver 对接 miniredis、httpserver 通过 httptest 启动，再发起并发请求验证最终票数与去重的一致性。

实际跑 `go test -cover ./internal/.../` 得到的覆盖率约为 86.6%，单测覆盖率>30%，截图如下：

![](./img/coverage.png)

### 可观测性

两个进程都在 `/metrics` 上以 Prometheus 文本格式暴露指标，由 Prometheus 自动发现抓取，Grafana 仪表板（`deploy/grafana/dashboard.json`）以这些指标作为数据源。

httpserver（`internal/httpserver/metrics.go`）暴露了两条指标：`voteserver_http_requests_total` 是按 `path`、`code` 标记的 Counter，统计 HTTP 请求总量，`path` 使用路由模板，`code` 由 `statusRecorder` 在响应写出时记录状态码；`voteserver_http_duration_seconds` 则是按 `path` 标记的 Histogram，bucket 从 1ms 起按 2 倍指数增长共 12 档，覆盖从亚毫秒到秒级的延迟分布。

grpcserver（`internal/grpcserver/metrics.go`）有三条指标。`voteserver_grpc_requests_total` 是按 `method`、`code` 标记的 Counter，`method` 取 `Vote/Unvote/GetResults` 的短名，`code` 是 gRPC 状态码；`voteserver_grpc_duration_seconds` 是按 `method` 标记的 Histogram，bucket 设计与 HTTP 一致；`voteserver_redis_errors_total` 是按 `op` 标记的 Counter，按 `vote / unvote / mget` 分类记录 Redis 调用失败次数，便于快速定位问题。

Grafana dashboard 围绕这套指标做了几块面板：投票总数（`sum(voteserver_grpc_requests_total{method="Vote",code="OK"})`）、Redis 错误总数、HTTP 与 gRPC 的 QPS（`rate(...[1m])`）、HTTP 非 2xx 错误率（`code!~"2.."`）、以及 HTTP/gRPC 的 p99 延迟（`histogram_quantile(0.99, sum by (le,...) (rate(..._bucket[5m])))`）。整体上覆盖了流量、错误、延迟，以及 Redis 错误指标。

### 扩缩容的处理

如果投票过程中 httpserver 或 grpcserver 发生扩缩容甚至宕机，系统依然能保证不重复投票。这两个服务均为无状态服务，“是否已投”的判断直接查询 Redis，进程内存中不保留会话或计票状态，因此 Pod 被销毁重建也不会丢失数据。此外，`SISMEMBER + SADD + INCR` 被封装在同一段 Lua 脚本中，由 Redis 单线程串行执行，即便多个 grpcserver Pod 同时为同一 user 写同一 topic，请求到达 Redis 后也会按顺序依次执行。首次请求执行 +1，后续请求命中已投分支转为空操作。