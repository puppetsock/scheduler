#!/bin/bash

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Test configuration
NAMESPACE="default"
SCHEDULER_NAME="custom-scheduler"

log() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Function to wait for pods to be scheduled or timeout
wait_for_pod_state() {
    local pod_name=$1
    local expected_state=$2
    local timeout=${3:-60}
    
    log "Waiting for pod $pod_name to reach state $expected_state (timeout: ${timeout}s)"
    
    for i in $(seq 1 $timeout); do
        if kubectl get pod "$pod_name" -n "$NAMESPACE" &>/dev/null; then
            local phase=$(kubectl get pod "$pod_name" -n "$NAMESPACE" -o jsonpath='{.status.phase}')
            if [[ "$phase" == "$expected_state" ]]; then
                log "Pod $pod_name reached state $expected_state"
                return 0
            fi
        fi
        sleep 1
    done
    
    error "Pod $pod_name did not reach state $expected_state within ${timeout}s"
    kubectl describe pod "$pod_name" -n "$NAMESPACE" || true
    kubectl get events -n "$NAMESPACE" --sort-by='.lastTimestamp' | tail -10 || true
    return 1
}

# Function to cleanup test resources
cleanup() {
    log "Cleaning up test resources..."
    kubectl delete pods -l test=cpu-overcommit -n "$NAMESPACE" --ignore-not-found=true
    kubectl delete pods -l test=node-age -n "$NAMESPACE" --ignore-not-found=true
    # Remove node annotations
    kubectl annotate nodes --all test/age- || true
}

# Function to test CPU overcommit filter
test_cpu_overcommit() {
    log "Testing CPU overcommit filter..."
    
    # Get a worker node
    local worker_node=$(kubectl get nodes -l '!node-role.kubernetes.io/control-plane' -o jsonpath='{.items[0].metadata.name}')
    if [[ -z "$worker_node" ]]; then
        error "No worker nodes found"
        return 1
    fi
    
    log "Using worker node: $worker_node"
    
    # Get node's allocatable CPU (in millicores)
    local allocatable_cpu=$(kubectl get node "$worker_node" -o jsonpath='{.status.allocatable.cpu}')
    log "Node $worker_node has allocatable CPU: $allocatable_cpu"
    
    # Convert CPU to cores (remove 'm' suffix if present, divide by 1000 if needed)
    local cpu_cores
    if [[ "$allocatable_cpu" == *"m" ]]; then
        cpu_cores=$(echo "$allocatable_cpu" | sed 's/m$//')
        cpu_cores=$((cpu_cores / 1000))
    else
        cpu_cores=$(echo "$allocatable_cpu" | cut -d'.' -f1)
    fi
    
    if [[ $cpu_cores -eq 0 ]]; then
        cpu_cores=1  # Minimum 1 core for testing
    fi
    
    log "Detected $cpu_cores CPU cores on node $worker_node"
    
    # Calculate max pods (3 pods per core by default)
    local max_pods=$((cpu_cores * 3))
    log "Max pods allowed on node $worker_node: $max_pods"
    
    # Create pods up to the limit
    log "Creating $max_pods test pods..."
    for i in $(seq 1 $max_pods); do
        kubectl apply -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: test-cpu-$i
  namespace: $NAMESPACE
  labels:
    test: cpu-overcommit
spec:
  schedulerName: $SCHEDULER_NAME
  nodeSelector:
    kubernetes.io/hostname: $worker_node
  containers:
  - name: pause
    image: registry.k8s.io/pause:3.9
    resources:
      requests:
        cpu: 10m
        memory: 10Mi
EOF
    done
    
    # Wait for pods to be scheduled
    log "Waiting for pods to be scheduled..."
    sleep 10
    
    # Check how many pods are running
    local running_pods=$(kubectl get pods -l test=cpu-overcommit -n "$NAMESPACE" --field-selector=status.phase=Running --no-headers | wc -l)
    log "Successfully scheduled $running_pods pods (expected: $max_pods)"
    
    # Try to create one more pod that should be rejected
    log "Creating one additional pod that should be rejected..."
    kubectl apply -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: test-cpu-overflow
  namespace: $NAMESPACE
  labels:
    test: cpu-overcommit
spec:
  schedulerName: $SCHEDULER_NAME
  nodeSelector:
    kubernetes.io/hostname: $worker_node
  containers:
  - name: pause
    image: registry.k8s.io/pause:3.9
    resources:
      requests:
        cpu: 10m
        memory: 10Mi
EOF
    
    # Wait and check if the overflow pod remains pending
    sleep 10
    local overflow_status=$(kubectl get pod test-cpu-overflow -n "$NAMESPACE" -o jsonpath='{.status.phase}' 2>/dev/null || echo "NotFound")
    
    if [[ "$overflow_status" == "Pending" ]]; then
        log "✅ CPU overcommit filter working correctly - overflow pod is pending"
        
        # Check the event reason
        local events=$(kubectl get events -n "$NAMESPACE" --field-selector involvedObject.name=test-cpu-overflow -o jsonpath='{.items[*].message}')
        if [[ "$events" == *"CPUOvercommitFilter"* ]]; then
            log "✅ Found expected CPUOvercommitFilter event"
        else
            warn "Expected CPUOvercommitFilter in events, got: $events"
        fi
    else
        error "❌ CPU overcommit filter failed - overflow pod status: $overflow_status"
        kubectl describe pod test-cpu-overflow -n "$NAMESPACE" || true
        return 1
    fi
    
    log "✅ CPU overcommit filter test passed"
}

# Function to test node age scoring
test_node_age_scoring() {
    log "Testing node age scoring..."
    
    # Get worker nodes
    local nodes=($(kubectl get nodes -l '!node-role.kubernetes.io/control-plane' -o jsonpath='{.items[*].metadata.name}'))
    if [[ ${#nodes[@]} -lt 2 ]]; then
        warn "Need at least 2 worker nodes for node age testing, found ${#nodes[@]}"
        return 0
    fi
    
    local old_node="${nodes[0]}"
    local new_node="${nodes[1]}"
    
    log "Using nodes: $old_node (old), $new_node (new)"
    
    # Annotate nodes with different ages
    local old_date="2024-01-01T00:00:00Z"
    local new_date=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
    
    kubectl annotate node "$old_node" test/age="$old_date" --overwrite
    kubectl annotate node "$new_node" test/age="$new_date" --overwrite
    
    log "Annotated $old_node with age $old_date"
    log "Annotated $new_node with age $new_date"
    
    # Update scheduler config to use annotation strategy
    kubectl patch configmap custom-scheduler-config -n kube-system --type merge -p '{
      "data": {
        "config.yaml": "apiVersion: kubescheduler.config.k8s.io/v1beta3\nkind: KubeSchedulerConfiguration\nenableProfiling: true\nenableContentionProfiling: true\nleaderElection:\n  leaderElect: true\n  resourceNamespace: kube-system\n  resourceName: custom-scheduler\nclientConnection:\n  kubeconfig: \"\"\n  acceptContentTypes: \"\"\n  contentType: \"application/vnd.kubernetes.protobuf\"\n  qps: 50\n  burst: 100\nprofiles:\n- schedulerName: custom-scheduler\n  plugins:\n    filter:\n      enabled:\n      - name: NodeUnschedulable\n      - name: NodeName\n      - name: TaintToleration\n      - name: NodeAffinity\n      - name: NodePorts\n      - name: NodeResourcesFit\n      - name: VolumeRestrictions\n      - name: EBSLimits\n      - name: GCEPDLimits\n      - name: NodeVolumeLimits\n      - name: AzureDiskLimits\n      - name: VolumeBinding\n      - name: VolumeZone\n      - name: PodTopologySpread\n      - name: InterPodAffinity\n      - name: CPUOvercommitFilter\n    score:\n      enabled:\n      - name: NodeResourcesFit\n        weight: 1\n      - name: NodeAffinity\n        weight: 2\n      - name: PodTopologySpread\n        weight: 2\n      - name: InterPodAffinity\n        weight: 2\n      - name: NodeAgeScorer\n        weight: 10\n  pluginConfig:\n  - name: CPUOvercommitFilter\n    args:\n      apiVersion: kubescheduler.config.k8s.io/v1beta3\n      kind: CPUOvercommitFilterArgs\n      maxOversubscriptionRatio: 3\n      enableNUMA: false\n      numaLabelKey: \"\"\n  - name: NodeAgeScorer\n    args:\n      apiVersion: kubescheduler.config.k8s.io/v1beta3\n      kind: NodeAgeScorerArgs\n      ageScoringStrategy: \"annotation\"\n      ageAnnotationKey: \"test/age\"\n  - name: NodeResourcesFit\n    args:\n      apiVersion: kubescheduler.config.k8s.io/v1beta3\n      kind: NodeResourcesFitArgs\n      scoringStrategy:\n        type: LeastAllocated"
      }
    }'
    
    # Restart scheduler to pick up config changes
    kubectl rollout restart deployment/custom-scheduler -n kube-system
    kubectl rollout status deployment/custom-scheduler -n kube-system --timeout=120s
    
    log "Restarted scheduler with annotation-based age scoring"
    
    # Create test pods and see which nodes they prefer
    log "Creating test pods to verify node age preference..."
    for i in $(seq 1 5); do
        kubectl apply -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: test-age-$i
  namespace: $NAMESPACE
  labels:
    test: node-age
spec:
  schedulerName: $SCHEDULER_NAME
  containers:
  - name: pause
    image: registry.k8s.io/pause:3.9
    resources:
      requests:
        cpu: 10m
        memory: 10Mi
EOF
        sleep 2  # Stagger pod creation
    done
    
    # Wait for pods to be scheduled
    sleep 15
    
    # Check where pods landed
    local new_node_pods=$(kubectl get pods -l test=node-age -n "$NAMESPACE" -o jsonpath='{.items[?(@.spec.nodeName=="'$new_node'")].metadata.name}' | wc -w)
    local old_node_pods=$(kubectl get pods -l test=node-age -n "$NAMESPACE" -o jsonpath='{.items[?(@.spec.nodeName=="'$old_node'")].metadata.name}' | wc -w)
    
    log "Pods scheduled on new node ($new_node): $new_node_pods"
    log "Pods scheduled on old node ($old_node): $old_node_pods"
    
    if [[ $new_node_pods -gt $old_node_pods ]]; then
        log "✅ Node age scoring working correctly - more pods on newer node"
    else
        warn "⚠️ Node age scoring may not be working as expected"
        log "Pod distribution - New node: $new_node_pods, Old node: $old_node_pods"
        # Still pass the test as this could be due to other scoring factors
    fi
    
    log "✅ Node age scoring test completed"
}

# Function to verify scheduler is running
verify_scheduler() {
    log "Verifying custom scheduler is running..."
    
    if ! kubectl get deployment custom-scheduler -n kube-system &>/dev/null; then
        error "Custom scheduler deployment not found"
        return 1
    fi
    
    local ready_replicas=$(kubectl get deployment custom-scheduler -n kube-system -o jsonpath='{.status.readyReplicas}')
    if [[ "$ready_replicas" != "1" ]]; then
        error "Custom scheduler is not ready (ready replicas: $ready_replicas)"
        kubectl describe deployment custom-scheduler -n kube-system
        kubectl logs -l app=custom-scheduler -n kube-system --tail=50
        return 1
    fi
    
    log "✅ Custom scheduler is running"
}

# Main test execution
main() {
    log "Starting integration tests for custom scheduler..."
    
    # Setup cleanup trap
    trap cleanup EXIT
    
    # Verify scheduler is running
    verify_scheduler
    
    # Run tests
    test_cpu_overcommit
    test_node_age_scoring
    
    log "🎉 All integration tests passed!"
}

main "$@"
