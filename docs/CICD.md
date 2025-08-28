# CI/CD Pipeline Documentation

## Overview

The Kubernetes Custom Scheduler project uses Azure DevOps for continuous integration and deployment. The pipeline automatically builds, tests, and deploys the scheduler on every commit to the main branch and pull requests.

## Pipeline Architecture

```mermaid
graph LR
    A[Source Code] --> B[Build & Test]
    B --> C[Integration Tests]
    C --> D[Security Scan]
    D --> E[Deploy to Registry]
    E --> F[GitHub Release]
```

## Pipeline Stages

### 1. Build and Test Stage

**Purpose**: Validate code quality, run unit tests, and build artifacts.

**Steps**:
- **Go Setup**: Install Go 1.22 and configure caching
- **Dependencies**: Download and verify Go modules
- **Code Quality**: Format checking, linting, and static analysis
- **Unit Tests**: Execute all unit tests with race detection and coverage
- **Binary Build**: Compile the scheduler binary for Linux/amd64
- **Container Build**: Create Docker image with proper tagging
- **Security Scan**: Trivy vulnerability scanning (configurable)
- **Artifact Publishing**: Store binaries, images, and manifests

**Key Features**:
- Makefile integration for consistency with local development
- Comprehensive caching strategy for Go modules and build cache
- JUnit XML test reporting for Azure DevOps integration
- Cobertura coverage reporting for visualization
- Multi-format artifact publishing

### 2. Integration Test Stage

**Purpose**: Validate the scheduler in a real Kubernetes environment.

**Steps**:
- **Kind Cluster**: Create local Kubernetes cluster using Kind
- **Image Loading**: Load built container image into cluster
- **Scheduler Deployment**: Deploy custom scheduler alongside default
- **Functional Testing**: Execute comprehensive integration tests
- **Log Collection**: Gather debugging information on failure

**Test Coverage**:
- **CPU Overcommit Filter**: Validates pod-per-core limiting
- **Node Age Scorer**: Tests node preference based on age
- **Scheduler Health**: Ensures proper deployment and readiness

### 3. Deploy Stage

**Purpose**: Publish container images and create releases (main branch only).

**Steps**:
- **Registry Login**: Authenticate with Azure Container Registry
- **Multi-tag Push**: Publish images with commit hash, short hash, and latest tags
- **GitHub Release**: Create tagged releases with assets and release notes

**Deployment Strategy**:
- Only deploys from main branch
- Requires successful completion of all previous stages
- Uses git-based versioning for traceability

## Configuration

### Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `GOVERSION` | Go version for build | `1.22` |
| `IMAGE_NAME` | Container image name | `custom-scheduler` |
| `IMAGE_TAG` | Image tag (git commit) | `$(Build.SourceVersion)` |
| `REGISTRY_NAME` | Container registry | `customscheduler.azurecr.io` |
| `ENABLE_SECURITY_SCAN` | Enable Trivy scanning | `true` |

### Triggers

```yaml
# Automatic triggers
trigger:
  branches:
    include: [main, develop]
  paths:
    exclude: [README.md, docs/*, '*.md']

# Pull request validation
pr:
  branches:
    include: [main]
  paths:
    exclude: [README.md, docs/*, '*.md']
```

### Required Service Connections

1. **CustomSchedulerRegistry**: Azure Container Registry connection
2. **GitHub**: GitHub service connection for releases (optional)

## Local Development Integration

The pipeline leverages the project's Makefile for consistency:

```bash
# Commands used in pipeline (also available locally)
make fmt          # Format code
make vet          # Static analysis
make lint         # Linting with golangci-lint
make test         # Unit tests with coverage
make build        # Binary compilation
make docker-build # Container image build
make test-e2e     # End-to-end testing with Kind
```

## Monitoring and Debugging

### Pipeline Status

Check pipeline status at: [Azure DevOps Project URL]

### Common Issues

1. **Test Failures**
   - Check unit test output in pipeline logs
   - Verify test coverage requirements are met
   - Ensure no race conditions in concurrent tests

2. **Integration Test Failures**
   - Review Kind cluster creation logs
   - Check scheduler deployment status
   - Examine integration test script output

3. **Build Failures**
   - Verify Go version compatibility
   - Check for dependency issues
   - Review linting and formatting errors

### Log Collection

The pipeline automatically collects:
- Unit test results (JUnit XML)
- Coverage reports (Cobertura XML + HTML)
- Container scan results
- Integration test logs
- Kubernetes events and pod logs

## Security

### Container Scanning

- **Tool**: Trivy security scanner
- **Scope**: HIGH and CRITICAL vulnerabilities
- **Action**: Reports issues but doesn't fail build (configurable)

### Secret Management

- Uses Azure DevOps service connections for registry access
- No secrets stored in pipeline YAML
- GitHub token managed through service connection

### Access Control

- Pipeline triggers restricted to main and develop branches
- Deploy stage requires main branch
- Production environment requires manual approval

## Release Process

### Automatic Releases

1. Push to main branch triggers full pipeline
2. Successful pipeline publishes container images
3. Images tagged with: commit hash, short hash, latest

### Tagged Releases

1. Create git tag: `git tag v1.0.0 && git push origin v1.0.0`
2. Pipeline creates GitHub release with:
   - Release notes
   - Container image references
   - Build artifacts
   - Installation instructions

### Versioning Strategy

- **Development**: commit-based tags (`abc123ef`, `latest`)
- **Releases**: semantic versioning (`v1.0.0`, `v1.0.1`)
- **Branches**: branch-specific tags (`develop-abc123ef`)

## Maintenance

### Pipeline Updates

1. Test changes in feature branch
2. Validate with pull request
3. Merge to main after approval

### Dependency Updates

- Go version updates require testing across all environments
- Tool version updates (Kind, kubectl, Trivy) should be validated
- Azure DevOps task updates may require syntax changes

### Performance Optimization

- **Caching**: Go modules and build cache reduce build time by ~60%
- **Parallel Execution**: Stages run in parallel where possible
- **Artifact Reuse**: Images built once and reused across stages

## Troubleshooting

### Pipeline Debugging

```bash
# Check pipeline status
az pipelines show --name "Custom Scheduler CI/CD" --org <org> --project <project>

# View recent runs
az pipelines runs list --pipeline-name "Custom Scheduler CI/CD" --org <org> --project <project>

# Get specific run details
az pipelines runs show --id <run-id> --org <org> --project <project>
```

### Local Testing

```bash
# Test pipeline steps locally
make verify        # Runs fmt, vet, lint, test-ci
make test-e2e      # Full end-to-end test with Kind
make release-check # Validate release readiness
```

### Common Solutions

1. **Flaky Tests**: Add retry logic or increase timeouts
2. **Resource Constraints**: Increase agent VM size or optimize resource usage
3. **Network Issues**: Add retry mechanisms for external dependencies
4. **Cache Corruption**: Clear pipeline caches and rebuild

## Metrics and Analytics

The pipeline tracks:
- Build success rate
- Test coverage percentage
- Build duration trends
- Integration test reliability
- Security scan results

These metrics are available in Azure DevOps analytics and can be exported for further analysis.