# Makefile for Kubernetes Custom Scheduler

# Build variables
BINARY_NAME := scheduler
IMAGE_NAME := custom-scheduler
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "v1.0.0-dev")
BUILD_DATE := $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')
GIT_COMMIT := $(shell git rev-parse HEAD 2>/dev/null || echo "unknown")

# Go build variables
GOVERSION := 1.22
GOOS := linux
GOARCH := amd64
CGO_ENABLED := 0

# Container variables
REGISTRY ?= localhost:5000
KIND_CLUSTER_NAME := scheduler-test

# Build flags
LDFLAGS := -w -s \
	-X main.version=$(VERSION) \
	-X main.buildDate=$(BUILD_DATE) \
	-X main.gitCommit=$(GIT_COMMIT)

.PHONY: help
help: ## Display this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: build
build: ## Build the scheduler binary
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS) GOARCH=$(GOARCH) go build \
		-a -installsuffix cgo \
		-ldflags '$(LDFLAGS)' \
		-o $(BINARY_NAME) \
		./cmd/scheduler

.PHONY: test
test: ## Run unit tests
	go test -v -race -coverprofile=coverage.out -covermode=atomic ./...

.PHONY: test-short
test-short: ## Run unit tests without race detector (faster)
	go test -short ./...

.PHONY: test-coverage
test-coverage: test ## Run tests and show coverage
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

.PHONY: test-coverage-func
test-coverage-func: test ## Show test coverage by function
	go tool cover -func=coverage.out

.PHONY: test-config
test-config: ## Run tests for config package only
	go test -v -race ./pkg/config/...

.PHONY: test-cpufilter
test-cpufilter: ## Run tests for cpufilter package only
	go test -v -race ./pkg/cpufilter/...

.PHONY: test-agescorer
test-agescorer: ## Run tests for agescorer package only
	go test -v -race ./pkg/agescorer/...

.PHONY: test-plugins
test-plugins: test-config test-cpufilter test-agescorer ## Run tests for all plugin packages

.PHONY: test-benchmark
test-benchmark: ## Run benchmark tests
	go test -bench=. -benchmem ./...

.PHONY: test-verbose
test-verbose: ## Run tests with verbose output and coverage
	go test -v -race -coverprofile=coverage.out -covermode=atomic -coverpkg=./... ./...
	go tool cover -func=coverage.out | tail -1

.PHONY: test-ci
test-ci: fmt vet test-verbose ## Run all tests suitable for CI
	@echo "✅ All CI tests passed"

.PHONY: lint
lint: ## Run linting
	@which golangci-lint > /dev/null || (echo "Installing golangci-lint..." && go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)
	golangci-lint run --timeout=5m

.PHONY: fmt
fmt: ## Format Go code
	go fmt ./...
	@echo "Code formatted"

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: tidy
tidy: ## Tidy Go modules
	go mod tidy

.PHONY: verify
verify: fmt vet lint test-ci ## Run all verification steps

##@ Docker

.PHONY: docker-build
docker-build: ## Build Docker image
	docker build -t $(IMAGE_NAME):$(VERSION) -t $(IMAGE_NAME):latest .

.PHONY: docker-push
docker-push: ## Push Docker image
	docker tag $(IMAGE_NAME):$(VERSION) $(REGISTRY)/$(IMAGE_NAME):$(VERSION)
	docker tag $(IMAGE_NAME):latest $(REGISTRY)/$(IMAGE_NAME):latest
	docker push $(REGISTRY)/$(IMAGE_NAME):$(VERSION)
	docker push $(REGISTRY)/$(IMAGE_NAME):latest

##@ Kind Testing

.PHONY: kind-create
kind-create: ## Create Kind cluster
	@if kind get clusters | grep -q $(KIND_CLUSTER_NAME); then \
		echo "Kind cluster $(KIND_CLUSTER_NAME) already exists"; \
	else \
		kind create cluster --config hack/kind-config.yaml --name $(KIND_CLUSTER_NAME) --wait 300s; \
	fi

.PHONY: kind-delete
kind-delete: ## Delete Kind cluster
	kind delete cluster --name $(KIND_CLUSTER_NAME)

.PHONY: kind-load-image
kind-load-image: docker-build ## Load Docker image into Kind cluster
	kind load docker-image $(IMAGE_NAME):latest --name $(KIND_CLUSTER_NAME)

.PHONY: kind-deploy
kind-deploy: kind-load-image ## Deploy scheduler to Kind cluster
	kubectl apply -f manifests/scheduler-config.yaml
	kubectl apply -f manifests/scheduler-deployment.yaml
	kubectl wait --for=condition=available --timeout=300s deployment/custom-scheduler -n kube-system

.PHONY: kind-test
kind-test: kind-deploy ## Run integration tests on Kind cluster
	chmod +x hack/run-integration-tests.sh
	./hack/run-integration-tests.sh

.PHONY: kind-logs
kind-logs: ## Show scheduler logs from Kind cluster
	kubectl logs -l app=custom-scheduler -n kube-system --tail=100

.PHONY: kind-status
kind-status: ## Show scheduler status in Kind cluster
	@echo "=== Scheduler Deployment ==="
	kubectl get deployment custom-scheduler -n kube-system -o wide
	@echo "\n=== Scheduler Pods ==="
	kubectl get pods -l app=custom-scheduler -n kube-system -o wide
	@echo "\n=== Scheduler Events ==="
	kubectl get events -n kube-system --sort-by='.lastTimestamp' | grep custom-scheduler | tail -5

##@ Full Testing Workflow

.PHONY: test-e2e
test-e2e: kind-create kind-test ## Run full end-to-end tests
	@echo "✅ End-to-end tests completed successfully"

.PHONY: test-local
test-local: verify docker-build ## Run local tests without Kind
	@echo "✅ Local tests completed successfully"

##@ Cleanup

.PHONY: clean
clean: ## Clean build artifacts
	rm -f $(BINARY_NAME)
	rm -f coverage.out coverage.html
	docker rmi $(IMAGE_NAME):$(VERSION) $(IMAGE_NAME):latest 2>/dev/null || true

.PHONY: clean-all
clean-all: clean kind-delete ## Clean everything including Kind cluster

##@ Release

.PHONY: release-build
release-build: verify docker-build ## Build release artifacts
	@echo "Built release version: $(VERSION)"

.PHONY: release-check
release-check: ## Check if ready for release
	@echo "Checking release readiness..."
	@git status --porcelain | grep -q . && echo "❌ Working directory is dirty" && exit 1 || echo "✅ Working directory is clean"
	@git tag --list | grep -q "^$(VERSION)$$" && echo "❌ Tag $(VERSION) already exists" && exit 1 || echo "✅ Tag $(VERSION) is available"
	@$(MAKE) test-e2e
	@echo "✅ Ready for release $(VERSION)"

##@ Development Environment

.PHONY: dev-setup
dev-setup: ## Set up development environment
	@echo "Setting up development environment..."
	@which go > /dev/null || (echo "❌ Go not installed" && exit 1)
	@which docker > /dev/null || (echo "❌ Docker not installed" && exit 1)
	@which kubectl > /dev/null || (echo "❌ kubectl not installed" && exit 1)
	@which kind > /dev/null || (echo "Installing Kind..." && go install sigs.k8s.io/kind@latest)
	@which golangci-lint > /dev/null || (echo "Installing golangci-lint..." && go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)
	$(MAKE) tidy
	@echo "✅ Development environment ready"

.PHONY: dev-run
dev-run: kind-create kind-deploy ## Set up development environment with running scheduler
	@echo "✅ Development environment running with custom scheduler"
	@echo "Use 'make kind-logs' to view logs"
	@echo "Use 'make kind-test' to run tests"
	@echo "Use 'make kind-delete' to clean up"

##@ Information

.PHONY: info
info: ## Show build information
	@echo "Build Information:"
	@echo "  Binary Name: $(BINARY_NAME)"
	@echo "  Image Name:  $(IMAGE_NAME)"
	@echo "  Version:     $(VERSION)"
	@echo "  Build Date:  $(BUILD_DATE)"
	@echo "  Git Commit:  $(GIT_COMMIT)"
	@echo "  Go Version:  $(GOVERSION)"
	@echo "  Target OS:   $(GOOS)"
	@echo "  Target Arch: $(GOARCH)"
	@echo "  Registry:    $(REGISTRY)"

.DEFAULT_GOAL := help
