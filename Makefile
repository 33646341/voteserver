# 需要先自行执行 `source env.sh`

CLUSTER     ?= voteserver
HTTP_IMAGE  ?= voteserver/httpserver:dev
GRPC_IMAGE  ?= voteserver/grpcserver:dev

.PHONY: help proto build test cover docker kind-up kind-down deploy undeploy logs e2e clean tools

help:
	@echo "Targets:"
	@echo "  proto       regenerate Go stubs from proto/vote.proto"
	@echo "  build       go build ./..."
	@echo "  test        go test ./... (unit + integration)"
	@echo "  cover       coverage report (HTML)"
	@echo "  docker      build both images locally"
	@echo "  kind-up     create kind cluster '$(CLUSTER)'"
	@echo "  kind-down   delete kind cluster"
	@echo "  deploy      load images into kind + apply k8s manifests"
	@echo "  undeploy    delete k8s resources"
	@echo "  logs        tail httpserver+grpcserver logs"
	@echo "  e2e         run full E2E suite (in-process; no cluster needed)"
	@echo "  clean       remove build artifacts (does NOT touch .tools/)"

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
	       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
	       proto/vote.proto

build:
	go build ./...

test:
	go test ./... -count=1

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "open coverage.html"

docker:
	docker build -f Dockerfile.grpcserver -t $(GRPC_IMAGE) .
	docker build -f Dockerfile.httpserver -t $(HTTP_IMAGE) .

kind-up:
	kind create cluster --name $(CLUSTER) --config deploy/kind/cluster.yaml

kind-down:
	kind delete cluster --name $(CLUSTER)

deploy: docker
	kind load docker-image $(GRPC_IMAGE) --name $(CLUSTER)
	kind load docker-image $(HTTP_IMAGE) --name $(CLUSTER)
	# `kind load` can fail on multi-arch manifests pulled from docker.io; fall back to
	# direct `ctr` import which lets us pin the platform and avoid the digest mismatch.
	docker pull --platform=linux/amd64 redis:7.4-alpine
	docker save redis:7.4-alpine | docker exec -i $(CLUSTER)-control-plane ctr -n k8s.io images import --platform linux/amd64 -
	kubectl apply -f deploy/k8s/redis.yaml
	kubectl apply -f deploy/k8s/grpcserver.yaml
	kubectl apply -f deploy/k8s/httpserver.yaml
	kubectl apply -f deploy/k8s/prometheus.yaml
	kubectl create configmap grafana-dashboards \
		--from-file=voteserver.json=deploy/grafana/dashboard.json \
		--dry-run=client -o yaml | kubectl apply -f -
	kubectl apply -f deploy/k8s/grafana.yaml
	kubectl rollout status deploy/redis      --timeout=60s
	kubectl rollout status deploy/grpcserver --timeout=120s
	kubectl rollout status deploy/httpserver --timeout=120s
	kubectl rollout status deploy/prometheus --timeout=120s
	kubectl rollout status deploy/grafana    --timeout=120s
	@echo
	@echo "Open:"
	@echo "  app:        http://localhost:8080"
	@echo "  prometheus: kubectl port-forward --address 0.0.0.0 svc/prometheus 9090:9090"
	@echo "  grafana:    kubectl port-forward --address 0.0.0.0 svc/grafana   3000:3000  (admin/admin)"

undeploy:
	-kubectl delete -f deploy/k8s/grafana.yaml
	-kubectl delete configmap grafana-dashboards
	-kubectl delete -f deploy/k8s/prometheus.yaml
	-kubectl delete -f deploy/k8s/httpserver.yaml
	-kubectl delete -f deploy/k8s/grpcserver.yaml
	-kubectl delete -f deploy/k8s/redis.yaml

logs:
	kubectl logs -l app=httpserver --tail=50 -f &
	kubectl logs -l app=grpcserver --tail=50 -f

e2e:
	go test ./test/integration/... -count=1 -v

clean:
	rm -f coverage.out coverage.html
	go clean ./...
