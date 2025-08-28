package cpufilter

import (
	"context"
	"fmt"
	"testing"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/events"
	"k8s.io/klog/v2"
	"k8s.io/kubernetes/pkg/scheduler/framework"

	"github.com/puppetsock/scheduler/pkg/config"
)

// mockFrameworkHandle provides a minimal implementation for testing
type mockFrameworkHandle struct{}

func (m *mockFrameworkHandle) SnapshotSharedLister() framework.SharedLister { return nil }
func (m *mockFrameworkHandle) IterateOverWaitingPods(callback func(framework.WaitingPod)) {}
func (m *mockFrameworkHandle) GetWaitingPod(uid types.UID) framework.WaitingPod { return nil }
func (m *mockFrameworkHandle) RejectWaitingPod(uid string) bool { return false }
func (m *mockFrameworkHandle) ClientSet() kubernetes.Interface { return nil }
func (m *mockFrameworkHandle) KubeConfig() *rest.Config { return nil }
func (m *mockFrameworkHandle) EventRecorder() events.EventRecorder { return nil }
func (m *mockFrameworkHandle) SharedInformerFactory() interface{} { return nil }
func (m *mockFrameworkHandle) RunFilterPluginsWithNominatedPods(ctx context.Context, state *framework.CycleState, pod *v1.Pod, info *framework.NodeInfo) *framework.Status { return nil }
func (m *mockFrameworkHandle) Extenders() []framework.Extender { return nil }
func (m *mockFrameworkHandle) Parallelizer() interface{} { return nil }
func (m *mockFrameworkHandle) AddNominatedPod(logger klog.Logger, pod *framework.PodInfo, nominatingInfo *framework.NominatingInfo) {}
func (m *mockFrameworkHandle) DeleteNominatedPodIfExists(pod *v1.Pod) {}
func (m *mockFrameworkHandle) UpdateNominatedPod(logger interface{}, oldPod *v1.Pod, newPodInfo *framework.PodInfo) {}
func (m *mockFrameworkHandle) NominatedPodsForNode(nodeName string) []*framework.PodInfo { return nil }

// TestNew validates plugin initialization with various configurations
func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		args    runtime.Object
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid args with default ratio",
			args: &config.CPUOvercommitFilterArgs{
				MaxOversubscriptionRatio: 3.0,
			},
			wantErr: false,
		},
		{
			name: "valid args with custom ratio",
			args: &config.CPUOvercommitFilterArgs{
				MaxOversubscriptionRatio: 5.5,
			},
			wantErr: false,
		},
		{
			name: "invalid args - wrong type",
			args: &config.NodeAgeScorerArgs{},
			wantErr: true,
			errMsg: "want args to be of type CPUOvercommitFilterArgs",
		},
		{
			name: "invalid args - ratio too low",
			args: &config.CPUOvercommitFilterArgs{
				MaxOversubscriptionRatio: 0.5,
			},
			wantErr: true,
			errMsg: "maxOversubscriptionRatio must be >= 1.0",
		},
		{
			name: "edge case - ratio exactly 1.0",
			args: &config.CPUOvercommitFilterArgs{
				MaxOversubscriptionRatio: 1.0,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handle := &mockFrameworkHandle{}
			
			plugin, err := New(tt.args, handle)
			
			if tt.wantErr {
				if err == nil {
					t.Errorf("New() expected error but got none")
				} else if tt.errMsg != "" && len(tt.errMsg) > 0 {
					if len(err.Error()) == 0 || err.Error()[:len(tt.errMsg)] != tt.errMsg {
						t.Errorf("New() error = %v, want error containing %v", err, tt.errMsg)
					}
				}
				return
			}
			
			if err != nil {
				t.Errorf("New() unexpected error = %v", err)
				return
			}
			
			if plugin == nil {
				t.Error("New() returned nil plugin")
				return
			}
			
			filter, ok := plugin.(*CPUOvercommitFilter)
			if !ok {
				t.Error("New() returned wrong plugin type")
				return
			}
			
			if filter.Name() != Name {
				t.Errorf("plugin Name() = %v, want %v", filter.Name(), Name)
			}
		})
	}
}

// createTestNodeInfo creates a NodeInfo for testing with specified CPU and pods
func createTestNodeInfo(nodeName string, allocatableCPUCores float64, existingPods int) *framework.NodeInfo {
	node := &v1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name: nodeName,
		},
		Status: v1.NodeStatus{
			Allocatable: v1.ResourceList{
				v1.ResourceCPU: *resource.NewMilliQuantity(int64(allocatableCPUCores*1000), resource.DecimalSI),
			},
		},
	}

	nodeInfo := framework.NewNodeInfo()
	nodeInfo.SetNode(node)

	// Add existing pods
	for i := 0; i < existingPods; i++ {
		pod := &v1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      fmt.Sprintf("pod-%d", i),
				Namespace: "default",
			},
			Status: v1.PodStatus{
				Phase: v1.PodRunning,
			},
		}
		nodeInfo.AddPod(pod)
	}

	return nodeInfo
}

// createTestPod creates a simple test pod
func createTestPod(name string) *v1.Pod {
	return &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
		},
	}
}

// TestFilter validates the core filtering logic
func TestFilter(t *testing.T) {
	tests := []struct {
		name                     string
		maxOversubscriptionRatio float64
		allocatableCPUCores      float64
		existingPods             int
		expectedStatus           framework.Code
		expectedReason           string
	}{
		{
			name:                     "allow pod - well under limit",
			maxOversubscriptionRatio: 3.0,
			allocatableCPUCores:      4.0,
			existingPods:             6, // max = 4 * 3 = 12, existing = 6, can add 1
			expectedStatus:           framework.Success,
		},
		{
			name:                     "allow pod - exactly at limit after adding",
			maxOversubscriptionRatio: 3.0,
			allocatableCPUCores:      4.0,
			existingPods:             11, // max = 12, existing = 11, can add 1 to reach 12
			expectedStatus:           framework.Success,
		},
		{
			name:                     "reject pod - at limit",
			maxOversubscriptionRatio: 3.0,
			allocatableCPUCores:      4.0,
			existingPods:             12, // max = 12, existing = 12, cannot add more
			expectedStatus:           framework.Unschedulable,
			expectedReason:           "node already has 12 pods, max allowed is 12",
		},
		{
			name:                     "reject pod - over limit",
			maxOversubscriptionRatio: 3.0,
			allocatableCPUCores:      4.0,
			existingPods:             15, // max = 12, existing = 15, way over
			expectedStatus:           framework.Unschedulable,
			expectedReason:           "node already has 15 pods, max allowed is 12",
		},
		{
			name:                     "allow pod - single core node",
			maxOversubscriptionRatio: 3.0,
			allocatableCPUCores:      1.0,
			existingPods:             2, // max = 3, existing = 2, can add 1
			expectedStatus:           framework.Success,
		},
		{
			name:                     "reject pod - single core node at limit",
			maxOversubscriptionRatio: 3.0,
			allocatableCPUCores:      1.0,
			existingPods:             3, // max = 3, existing = 3, cannot add more
			expectedStatus:           framework.Unschedulable,
			expectedReason:           "node already has 3 pods, max allowed is 3",
		},
		{
			name:                     "allow pod - fractional cores",
			maxOversubscriptionRatio: 2.5,
			allocatableCPUCores:      2.5,
			existingPods:             5, // max = floor(2.5 * 2.5) = floor(6.25) = 6, existing = 5
			expectedStatus:           framework.Success,
		},
		{
			name:                     "reject pod - fractional cores at limit",
			maxOversubscriptionRatio: 2.5,
			allocatableCPUCores:      2.5,
			existingPods:             6, // max = floor(2.5 * 2.5) = 6, existing = 6
			expectedStatus:           framework.Unschedulable,
			expectedReason:           "node already has 6 pods, max allowed is 6",
		},
		{
			name:                     "allow pod - high ratio",
			maxOversubscriptionRatio: 10.0,
			allocatableCPUCores:      2.0,
			existingPods:             19, // max = 20, existing = 19, can add 1
			expectedStatus:           framework.Success,
		},
		{
			name:                     "allow pod - ratio 1.0 means 1 pod per core",
			maxOversubscriptionRatio: 1.0,
			allocatableCPUCores:      4.0,
			existingPods:             3, // max = 4, existing = 3, can add 1
			expectedStatus:           framework.Success,
		},
		{
			name:                     "reject pod - ratio 1.0 at limit",
			maxOversubscriptionRatio: 1.0,
			allocatableCPUCores:      4.0,
			existingPods:             4, // max = 4, existing = 4, cannot add more
			expectedStatus:           framework.Unschedulable,
			expectedReason:           "node already has 4 pods, max allowed is 4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := &config.CPUOvercommitFilterArgs{
				MaxOversubscriptionRatio: tt.maxOversubscriptionRatio,
			}
			
			handle := &mockFrameworkHandle{}
			plugin, err := New(args, handle)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			
			filter := plugin.(*CPUOvercommitFilter)
			
			nodeInfo := createTestNodeInfo("test-node", tt.allocatableCPUCores, tt.existingPods)
			pod := createTestPod("test-pod")
			
			status := filter.Filter(context.Background(), &framework.CycleState{}, pod, nodeInfo)
			
			if status == nil && tt.expectedStatus == framework.Success {
				// Success case
				return
			}
			
			if status == nil && tt.expectedStatus != framework.Success {
				t.Errorf("Filter() returned nil (success) but expected status %v", tt.expectedStatus)
				return
			}
			
			if status.Code() != tt.expectedStatus {
				t.Errorf("Filter() status = %v, want %v", status.Code(), tt.expectedStatus)
			}
			
			if tt.expectedReason != "" && status.Message() != "" {
				if len(status.Message()) < len(tt.expectedReason) || 
					status.Message()[:len(tt.expectedReason)] != tt.expectedReason {
					t.Errorf("Filter() message = %v, want message containing %v", 
						status.Message(), tt.expectedReason)
				}
			}
		})
	}
}

// TestFilterEdgeCases tests edge cases and error conditions
func TestFilterEdgeCases(t *testing.T) {
	args := &config.CPUOvercommitFilterArgs{
		MaxOversubscriptionRatio: 3.0,
	}
	
	handle := &mockFrameworkHandle{}
	plugin, err := New(args, handle)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	
	filter := plugin.(*CPUOvercommitFilter)
	pod := createTestPod("test-pod")

	t.Run("nil node", func(t *testing.T) {
		nodeInfo := framework.NewNodeInfo()
		// Don't set a node, leaving it nil
		
		status := filter.Filter(context.Background(), &framework.CycleState{}, pod, nodeInfo)
		
		if status == nil {
			t.Error("Filter() with nil node should return error")
			return
		}
		
		if status.Code() != framework.Error {
			t.Errorf("Filter() with nil node status = %v, want %v", status.Code(), framework.Error)
		}
		
		if status.Message() != "node not found" {
			t.Errorf("Filter() with nil node message = %v, want 'node not found'", status.Message())
		}
	})

	t.Run("zero allocatable CPU", func(t *testing.T) {
		node := &v1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "zero-cpu-node"},
			Status: v1.NodeStatus{
				Allocatable: v1.ResourceList{
					v1.ResourceCPU: *resource.NewQuantity(0, resource.DecimalSI),
				},
			},
		}
		
		nodeInfo := framework.NewNodeInfo()
		nodeInfo.SetNode(node)
		
		status := filter.Filter(context.Background(), &framework.CycleState{}, pod, nodeInfo)
		
		if status == nil {
			t.Error("Filter() with zero CPU should return unschedulable")
			return
		}
		
		if status.Code() != framework.Unschedulable {
			t.Errorf("Filter() with zero CPU status = %v, want %v", status.Code(), framework.Unschedulable)
		}
		
		expectedMsg := "node has no allocatable CPU"
		if status.Message() != expectedMsg {
			t.Errorf("Filter() with zero CPU message = %v, want %v", status.Message(), expectedMsg)
		}
	})

	t.Run("negative allocatable CPU", func(t *testing.T) {
		node := &v1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "negative-cpu-node"},
			Status: v1.NodeStatus{
				Allocatable: v1.ResourceList{
					v1.ResourceCPU: *resource.NewQuantity(-1000, resource.DecimalSI),
				},
			},
		}
		
		nodeInfo := framework.NewNodeInfo()
		nodeInfo.SetNode(node)
		
		status := filter.Filter(context.Background(), &framework.CycleState{}, pod, nodeInfo)
		
		if status == nil {
			t.Error("Filter() with negative CPU should return unschedulable")
			return
		}
		
		if status.Code() != framework.Unschedulable {
			t.Errorf("Filter() with negative CPU status = %v, want %v", status.Code(), framework.Unschedulable)
		}
		
		expectedMsg := "node has zero or negative allocatable cores"
		if status.Message() != expectedMsg {
			t.Errorf("Filter() with negative CPU message = %v, want %v", status.Message(), expectedMsg)
		}
	})

	t.Run("pods with different phases", func(t *testing.T) {
		node := &v1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "test-node"},
			Status: v1.NodeStatus{
				Allocatable: v1.ResourceList{
					v1.ResourceCPU: *resource.NewMilliQuantity(1000, resource.DecimalSI), // 1 core
				},
			},
		}
		
		nodeInfo := framework.NewNodeInfo()
		nodeInfo.SetNode(node)
		
		// Add pods with different phases - only running/pending should count
		runningPod := &v1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "running-pod", Namespace: "default"},
			Status:     v1.PodStatus{Phase: v1.PodRunning},
		}
		pendingPod := &v1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "pending-pod", Namespace: "default"},
			Status:     v1.PodStatus{Phase: v1.PodPending},
		}
		succeededPod := &v1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "succeeded-pod", Namespace: "default"},
			Status:     v1.PodStatus{Phase: v1.PodSucceeded},
		}
		failedPod := &v1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "failed-pod", Namespace: "default"},
			Status:     v1.PodStatus{Phase: v1.PodFailed},
		}
		
		nodeInfo.AddPod(runningPod)
		nodeInfo.AddPod(pendingPod)
		nodeInfo.AddPod(succeededPod)  // Should be ignored
		nodeInfo.AddPod(failedPod)     // Should be ignored
		
		// With 1 core and ratio 3.0, max = 3 pods
		// We have 2 non-terminated pods (running + pending), so we can add 1 more
		status := filter.Filter(context.Background(), &framework.CycleState{}, pod, nodeInfo)
		
		if status != nil {
			t.Errorf("Filter() with terminated pods should succeed, got status: %v", status)
		}
		
		// Add one more non-terminated pod to reach the limit
		anotherRunningPod := &v1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "another-running-pod", Namespace: "default"},
			Status:     v1.PodStatus{Phase: v1.PodRunning},
		}
		nodeInfo.AddPod(anotherRunningPod)
		
		// Now we have 3 non-terminated pods, should reject the new one
		status = filter.Filter(context.Background(), &framework.CycleState{}, pod, nodeInfo)
		
		if status == nil {
			t.Error("Filter() should reject pod when at limit")
			return
		}
		
		if status.Code() != framework.Unschedulable {
			t.Errorf("Filter() at limit status = %v, want %v", status.Code(), framework.Unschedulable)
		}
	})
}

// TestEventsToRegister validates the events the plugin registers for
func TestEventsToRegister(t *testing.T) {
	args := &config.CPUOvercommitFilterArgs{
		MaxOversubscriptionRatio: 3.0,
	}
	
	handle := &mockFrameworkHandle{}
	plugin, err := New(args, handle)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	
	filter := plugin.(*CPUOvercommitFilter)
	events := filter.EventsToRegister()
	
	if len(events) != 2 {
		t.Errorf("EventsToRegister() returned %d events, want 2", len(events))
	}
	
	expectedEvents := map[framework.ActionType]framework.GVK{
		framework.Delete:                framework.Pod,
		framework.UpdateNodeAllocatable: framework.Node,
	}
	
	for _, event := range events {
		expectedResource, exists := expectedEvents[event.ActionType]
		if !exists {
			t.Errorf("EventsToRegister() unexpected action type: %v", event.ActionType)
			continue
		}
		
		if event.Resource != expectedResource {
			t.Errorf("EventsToRegister() action %v has resource %v, want %v", 
				event.ActionType, event.Resource, expectedResource)
		}
		
		// Remove from map to track that we found it
		delete(expectedEvents, event.ActionType)
	}
	
	// Check that we found all expected events
	for actionType := range expectedEvents {
		t.Errorf("EventsToRegister() missing expected action type: %v", actionType)
	}
}

// BenchmarkFilter benchmarks the filter operation
func BenchmarkFilter(b *testing.B) {
	args := &config.CPUOvercommitFilterArgs{
		MaxOversubscriptionRatio: 3.0,
	}
	
	handle := &mockFrameworkHandle{}
	plugin, err := New(args, handle)
	if err != nil {
		b.Fatalf("New() error = %v", err)
	}
	
	filter := plugin.(*CPUOvercommitFilter)
	nodeInfo := createTestNodeInfo("bench-node", 4.0, 6) // Well under limit
	pod := createTestPod("bench-pod")
	state := &framework.CycleState{}
	ctx := context.Background()
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		filter.Filter(ctx, state, pod, nodeInfo)
	}
}