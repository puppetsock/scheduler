# Kubernetes Custom Scheduler with CPU Oversubscription & Node Age Bias

[![Build Status](https://dev.azure.com/puppetsock/scheduler/_apis/build/status/puppetsock.scheduler?branchName=main)](https://dev.azure.com/puppetsock/scheduler/_build/latest?definitionId=1&branchName=main)
[![Go Report Card](https://goreportcard.com/badge/github.com/puppetsock/scheduler)](https://goreportcard.com/report/github.com/puppetsock/scheduler)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat&logo=go)](https://golang.org/)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-1.30+-326CE5?style=flat&logo=kubernetes)](https://kubernetes.io/)
[![Container Registry](https://img.shields.io/badge/Registry-Azure%20ACR-0078D4?style=flat&logo=microsoft-azure)](https://azure.microsoft.com/en-us/services/container-registry/)

A production-ready Kubernetes scheduler plugin that implements two key scheduling policies:

1. **Bounded CPU Oversubscription** - Limits pods per CPU core to prevent excessive overcommit
2. **Node Age Bias** - Favors newer nodes during pod placement

## Features

- ✅ **CPU Overcommit Filter**: Enforces hard limits on pod density per physical core (default: max 3 pods per core)
- ✅ **Node Age Scoring**: Prefers scheduling pods on younger nodes to utilize new capacity
- ✅ **Configurable Policies**: Flexible configuration via standard Kubernetes scheduler config
- ✅ **Production Ready**: Comprehensive testing, CI/CD, and deployment automation
- ✅ **NUMA Aware Foundation**: Future-ready architecture for NUMA-aware scheduling
- ✅ **Kind Testable**: Full local testing environment with Kind (Kubernetes-in-Docker)

## Quick Start

### Prerequisites

- Kubernetes 1.30+
- Docker
- kubectl
- Kind (for local testing)

### Local Testing with Kind

```bash
# Clone the repository
git clone https://github.com/puppetsock/scheduler.git
cd scheduler

# Create Kind cluster
kind create cluster --config hack/kind-config.yaml

# Build and load scheduler image
docker build -t custom-scheduler:latest .
kind load docker-image custom-scheduler:latest --name scheduler-test

# Deploy the custom scheduler
kubectl apply -f manifests/scheduler-config.yaml
kubectl apply -f manifests/scheduler-deployment.yaml

# Wait for scheduler to be ready
kubectl wait --for=condition=available --timeout=300s deployment/custom-scheduler -n kube-system

# Run integration tests
chmod +x hack/run-integration-tests.sh
./hack/run-integration-tests.sh
```

### Production Deployment

```bash
# Deploy the scheduler configuration
kubectl apply -f manifests/scheduler-config.yaml

# Update the image in deployment manifest and deploy
sed 's|custom-scheduler:latest|your-registry/custom-scheduler:v1.0.0|' manifests/scheduler-deployment.yaml | kubectl apply -f -

# Verify deployment
kubectl get pods -n kube-system -l app=custom-scheduler
```

### Using the Custom Scheduler

To schedule a pod with the custom scheduler, specify the `schedulerName` in your pod spec:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: my-app
spec:
  schedulerName: custom-scheduler
  containers:
  - name: app
    image: nginx
    resources:
      requests:
        cpu: 100m
        memory: 128Mi
```

## Configuration

### CPU Overcommit Filter

Controls the maximum number of pods per CPU core:

```yaml
pluginConfig:
- name: CPUOvercommitFilter
  args:
    maxOversubscriptionRatio: 3  # Max 3 pods per core
    enableNUMA: false            # Future NUMA support
```

**Examples:**
- `maxOversubscriptionRatio: 1` - No overcommit (1 pod per core)
- `maxOversubscriptionRatio: 3` - Default (3 pods per core ≈ 333m CPU each)
- `maxOversubscriptionRatio: 5` - Higher density (5 pods per core)

### Node Age Scoring

Controls how node age affects scheduling decisions:

```yaml
pluginConfig:
- name: NodeAgeScorer
  args:
    ageScoringStrategy: "creationTimestamp"  # or "annotation"
    ageAnnotationKey: "custom/node-age"      # when using annotation strategy
```

**Strategies:**
- `creationTimestamp` - Uses node's creation timestamp (default)
- `annotation` - Uses custom node annotation for age determination

**Annotation Example:**
```bash
# Mark nodes with custom ages
kubectl annotate node worker-1 custom/node-age="2025-01-01T00:00:00Z"
kubectl annotate node worker-2 custom/node-age="2025-08-01T00:00:00Z"
```

## Architecture

```
┌─────────────────────────────────────────────────┐
│                kube-scheduler                   │
├─────────────────────────────────────────────────┤
│  Scheduling Framework                           │
│  ┌─────────────────┐ ┌─────────────────────────┐ │
│  │  Filter Phase   │ │     Score Phase         │ │
│  │                 │ │                         │ │
│  │ • NodeUnschedul-│ │ • NodeResourcesFit      │ │
│  │   able          │ │ • NodeAffinity          │ │
│  │ • NodeName      │ │ • PodTopologySpread     │ │
│  │ • TaintTolera-  │ │ • InterPodAffinity      │ │
│  │   tion          │ │ • NodeAgeScorer ⭐      │ │
│  │ • NodeAffinity  │ │                         │ │
│  │ • NodePorts     │ │                         │ │
│  │ • NodeResources-│ │                         │ │
│  │   Fit           │ │                         │ │
│  │ • CPUOvercommit-│ │                         │ │
│  │   Filter ⭐     │ │                         │ │
│  └─────────────────┘ └─────────────────────────┘ │
└─────────────────────────────────────────────────┘
```

### Plugin Details

**CPUOvercommitFilter** (Filter Plugin):
- **Purpose**: Prevents CPU oversubscription beyond configured limits
- **Logic**: Rejects nodes where `(existing_pods + 1) > (allocatable_cores × ratio)`
- **Performance**: O(1) per node evaluation
- **Events**: Responds to pod deletions and node resource updates

**NodeAgeScorer** (Score Plugin):
- **Purpose**: Biases scheduling toward newer nodes
- **Logic**: Assigns 0-100 scores based on relative node age
- **Strategies**: Creation timestamp or custom annotations
- **Performance**: O(N) where N = number of candidate nodes

## Development

### Building

```bash
# Build binary
go build -o scheduler ./cmd/scheduler

# Build Docker image
docker build -t custom-scheduler:dev .

# Run tests
go test ./...

# Run linting
golangci-lint run
```

### Project Structure

```
.
├── cmd/scheduler/          # Main scheduler application
├── pkg/
│   ├── config/            # Configuration types and validation
│   ├── cpufilter/         # CPU overcommit filter plugin
│   └── agescorer/         # Node age scoring plugin
├── manifests/             # Kubernetes deployment manifests
├── hack/                  # Development and testing scripts
├── docs/                  # Additional documentation
└── azure-pipelines.yml   # CI/CD configuration
```

### Adding New Plugins

1. Create new package under `pkg/`
2. Implement required scheduler framework interfaces
3. Register plugin in `cmd/scheduler/main.go`
4. Add configuration to `pkg/config/types.go`
5. Update scheduler config in `manifests/`

## Testing

### Unit Tests

```bash
go test ./... -v -race -coverprofile=coverage.out
```

### Integration Tests

```bash
# Start Kind cluster
kind create cluster --config hack/kind-config.yaml

# Run integration tests
./hack/run-integration-tests.sh
```

### CI/CD Pipeline

The project uses Azure DevOps for comprehensive CI/CD automation. See [`docs/CICD.md`](docs/CICD.md) for detailed documentation.

**Pipeline Stages:**
- **Build & Test**: Code quality, unit tests, security scanning, artifact creation
- **Integration Tests**: Kind cluster deployment and end-to-end validation
- **Deploy**: Container registry publishing and GitHub releases (main branch only)

**Key Features:**
- ✅ Automated testing with coverage reporting
- ✅ Container security scanning with Trivy
- ✅ Multi-stage Docker builds with caching
- ✅ Git-based versioning and tagging
- ✅ Integration testing with real Kubernetes clusters
- ✅ Automated releases with detailed changelogs

**Pipeline Triggers:**
- Pull requests to `main` branch
- Commits to `main` and `develop` branches
- Manual runs for testing and deployment

**Quick Commands:**
```bash
# Test pipeline steps locally
make verify        # Format, lint, test (matches CI)
make test-e2e      # Full end-to-end testing
make release-check # Validate release readiness

# View pipeline status
az pipelines show --name "Custom Scheduler CI/CD" --org <org> --project <project>
```

## Troubleshooting

### Scheduler Not Starting

```bash
# Check scheduler logs
kubectl logs -l app=custom-scheduler -n kube-system

# Check configuration
kubectl get configmap custom-scheduler-config -n kube-system -o yaml

# Verify RBAC permissions
kubectl auth can-i create pods/binding --as=system:serviceaccount:kube-system:custom-scheduler
```

### Pods Not Being Scheduled

```bash
# Check pod events
kubectl describe pod <pod-name>

# Check scheduler events
kubectl get events --sort-by='.lastTimestamp' | grep custom-scheduler

# Verify scheduler name in pod spec
kubectl get pod <pod-name> -o jsonpath='{.spec.schedulerName}'
```

### CPU Filter Not Working

```bash
# Check node allocatable resources
kubectl get nodes -o jsonpath='{.items[*].status.allocatable.cpu}'

# Count existing pods on node
kubectl get pods --all-namespaces --field-selector spec.nodeName=<node-name>

# Check filter configuration
kubectl get configmap custom-scheduler-config -n kube-system -o jsonpath='{.data.config\.yaml}' | grep -A 5 CPUOvercommitFilter
```

## Roadmap

### Phase 1 (Current)
- ✅ CPU overcommit filter
- ✅ Node age scoring
- ✅ Basic configuration
- ✅ Kind testing
- ✅ CI/CD pipeline

### Phase 2 (Future)
- ⏳ NUMA-aware scheduling
- ⏳ Memory overcommit controls
- ⏳ Advanced node selection strategies
- ⏳ Metrics and monitoring integration
- ⏳ Multi-cluster scheduling support

### Phase 3 (Future)
- ⏳ Machine learning-based predictions
- ⏳ Workload-aware scheduling
- ⏳ Integration with cluster autoscaler
- ⏳ Advanced resource topology management

## Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

### Development Guidelines

- Follow Go best practices and [Effective Go](https://golang.org/doc/effective_go.html)
- Add unit tests for all new functionality
- Update integration tests for behavior changes
- Update documentation for user-facing changes
- Ensure CI pipeline passes

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Acknowledgments

- [Kubernetes Scheduling Framework](https://kubernetes.io/docs/concepts/scheduling-eviction/scheduling-framework/)
- [SIG Scheduling](https://github.com/kubernetes/community/tree/master/sig-scheduling)
- [Scheduler Plugins Repository](https://github.com/kubernetes-sigs/scheduler-plugins)
- [Kind Project](https://kind.sigs.k8s.io/) for local testing capabilities

## Documentation

- 📖 [CI/CD Pipeline Guide](docs/CICD.md) - Comprehensive pipeline documentation
- 🔧 [Development Setup](docs/DEVELOPMENT.md) - Local development environment
- 🚀 [Deployment Guide](docs/DEPLOYMENT.md) - Production deployment instructions
- 🧪 [Testing Guide](docs/TESTING.md) - Testing strategies and examples

## Support

- 📖 [Documentation](docs/)
- 🐛 [Issue Tracker](https://github.com/puppetsock/scheduler/issues)
- 💬 [Discussions](https://github.com/puppetsock/scheduler/discussions)
- 📧 Email: support@puppetsock.dev
- 🚀 [Pipeline Status](https://dev.azure.com/puppetsock/scheduler/_build/latest?definitionId=1&branchName=main)

---

**Built with ❤️ for the Kubernetes community**
