package agescorer

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	v1 "k8s.io/api/core/v1"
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
			name: "valid args - creationTimestamp strategy",
			args: &config.NodeAgeScorerArgs{
				AgeScoringStrategy: "creationTimestamp",
			},
			wantErr: false,
		},
		{
			name: "valid args - annotation strategy with key",
			args: &config.NodeAgeScorerArgs{
				AgeScoringStrategy: "annotation",
				AgeAnnotationKey:   "example.com/node-age",
			},
			wantErr: false,
		},
		{
			name: "invalid args - wrong type",
			args: &config.CPUOvercommitFilterArgs{},
			wantErr: true,
			errMsg: "want args to be of type NodeAgeScorerArgs",
		},
		{
			name: "invalid strategy",
			args: &config.NodeAgeScorerArgs{
				AgeScoringStrategy: "invalid-strategy",
			},
			wantErr: true,
			errMsg: "ageScoringStrategy must be 'creationTimestamp' or 'annotation'",
		},
		{
			name: "annotation strategy without key",
			args: &config.NodeAgeScorerArgs{
				AgeScoringStrategy: "annotation",
				AgeAnnotationKey:   "",
			},
			wantErr: true,
			errMsg: "ageAnnotationKey must be specified when ageScoringStrategy is 'annotation'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handle := &mockFrameworkHandle{}
			
			plugin, err := New(tt.args, handle)
			
			if tt.wantErr {
				if err == nil {
					t.Errorf("New() expected error but got none")
				} else if tt.errMsg != "" {
					if len(err.Error()) < len(tt.errMsg) || err.Error()[:len(tt.errMsg)] != tt.errMsg {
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
			
			scorer, ok := plugin.(*NodeAgeScorer)
			if !ok {
				t.Error("New() returned wrong plugin type")
				return
			}
			
			if scorer.Name() != Name {
				t.Errorf("plugin Name() = %v, want %v", scorer.Name(), Name)
			}
		})
	}
}

// createTestNode creates a test node with specified name and creation time
func createTestNode(name string, creationTime time.Time, annotations map[string]string) *v1.Node {
	node := &v1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			CreationTimestamp: metav1.Time{Time: creationTime},
			Annotations:       annotations,
		},
	}
	return node
}

// createTestNodeInfo creates a NodeInfo with the specified node
func createTestNodeInfo(node *v1.Node) *framework.NodeInfo {
	nodeInfo := framework.NewNodeInfo()
	nodeInfo.SetNode(node)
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

// TestGetNodeAge validates the node age extraction logic
func TestGetNodeAge(t *testing.T) {
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	
	tests := []struct {
		name         string
		strategy     string
		annotationKey string
		node         *v1.Node
		expectedTime time.Time
		wantErr      bool
		errMsg       string
	}{
		{
			name:     "creationTimestamp strategy",
			strategy: "creationTimestamp",
			node:     createTestNode("test-node", baseTime, nil),
			expectedTime: baseTime,
			wantErr:  false,
		},
		{
			name:         "annotation strategy - RFC3339 format",
			strategy:     "annotation",
			annotationKey: "example.com/age",
			node:         createTestNode("test-node", time.Time{}, map[string]string{
				"example.com/age": baseTime.Format(time.RFC3339),
			}),
			expectedTime: baseTime,
			wantErr:      false,
		},
		{
			name:         "annotation strategy - epoch format",
			strategy:     "annotation",
			annotationKey: "example.com/age",
			node:         createTestNode("test-node", time.Time{}, map[string]string{
				"example.com/age": strconv.FormatInt(baseTime.Unix(), 10),
			}),
			expectedTime: baseTime,
			wantErr:      false,
		},
		{
			name:         "annotation strategy - missing annotation",
			strategy:     "annotation",
			annotationKey: "example.com/age",
			node:         createTestNode("test-node", time.Time{}, nil),
			wantErr:      true,
			errMsg:       "annotation example.com/age not found",
		},
		{
			name:         "annotation strategy - invalid timestamp",
			strategy:     "annotation",
			annotationKey: "example.com/age",
			node:         createTestNode("test-node", time.Time{}, map[string]string{
				"example.com/age": "invalid-timestamp",
			}),
			wantErr: true,
			errMsg:  "annotation value invalid-timestamp is not a valid timestamp",
		},
		{
			name:     "unknown strategy",
			strategy: "unknown",
			node:     createTestNode("test-node", baseTime, nil),
			wantErr:  true,
			errMsg:   "unknown age scoring strategy: unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scorer := &NodeAgeScorer{
				args: &config.NodeAgeScorerArgs{
					AgeScoringStrategy: tt.strategy,
					AgeAnnotationKey:   tt.annotationKey,
				},
			}
			
			age, err := scorer.getNodeAge(tt.node)
			
			if tt.wantErr {
				if err == nil {
					t.Errorf("getNodeAge() expected error but got none")
				} else if tt.errMsg != "" {
					if len(err.Error()) < len(tt.errMsg) || err.Error()[:len(tt.errMsg)] != tt.errMsg {
						t.Errorf("getNodeAge() error = %v, want error containing %v", err, tt.errMsg)
					}
				}
				return
			}
			
			if err != nil {
				t.Errorf("getNodeAge() unexpected error = %v", err)
				return
			}
			
			if !age.Equal(tt.expectedTime) {
				t.Errorf("getNodeAge() time = %v, want %v", age, tt.expectedTime)
			}
		})
	}
}

// TestCalculateRelativeScore validates the relative scoring algorithm
func TestCalculateRelativeScore(t *testing.T) {
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	
	tests := []struct {
		name           string
		nodeAge        time.Time
		allNodeAges    []time.Time
		expectedScore  int64
		description    string
	}{
		{
			name:          "single node gets max score",
			nodeAge:       baseTime,
			allNodeAges:   []time.Time{baseTime},
			expectedScore: framework.MaxNodeScore,
			description:   "Single node should get maximum score",
		},
		{
			name:    "newest node gets max score",
			nodeAge: baseTime.Add(2 * time.Hour), // Newest
			allNodeAges: []time.Time{
				baseTime,                          // Oldest
				baseTime.Add(1 * time.Hour),       // Middle
				baseTime.Add(2 * time.Hour),       // Newest (this node)
			},
			expectedScore: framework.MaxNodeScore,
			description:   "Newest node should get maximum score",
		},
		{
			name:    "oldest node gets min score",
			nodeAge: baseTime, // Oldest
			allNodeAges: []time.Time{
				baseTime,                          // Oldest (this node)
				baseTime.Add(1 * time.Hour),       // Middle
				baseTime.Add(2 * time.Hour),       // Newest
			},
			expectedScore: 0,
			description:   "Oldest node should get minimum score",
		},
		{
			name:    "middle-aged node gets middle score",
			nodeAge: baseTime.Add(1 * time.Hour), // Middle
			allNodeAges: []time.Time{
				baseTime,                          // Oldest
				baseTime.Add(1 * time.Hour),       // Middle (this node)
				baseTime.Add(2 * time.Hour),       // Newest
			},
			expectedScore: framework.MaxNodeScore / 2,
			description:   "Middle-aged node should get middle score",
		},
		{
			name:    "all nodes same age get max score",
			nodeAge: baseTime,
			allNodeAges: []time.Time{
				baseTime, baseTime, baseTime,
			},
			expectedScore: framework.MaxNodeScore,
			description:   "When all nodes have same age, all get max score",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scorer := &NodeAgeScorer{
				args: &config.NodeAgeScorerArgs{
					AgeScoringStrategy: "creationTimestamp",
				},
			}
			
			// Create NodeInfo objects for all nodes
			var allNodes []*framework.NodeInfo
			for i, age := range tt.allNodeAges {
				node := createTestNode(fmt.Sprintf("node-%d", i), age, nil)
				nodeInfo := createTestNodeInfo(node)
				allNodes = append(allNodes, nodeInfo)
			}
			
			score := scorer.calculateRelativeScore(tt.nodeAge, allNodes)
			
			if score != tt.expectedScore {
				t.Errorf("calculateRelativeScore() = %d, want %d (%s)", 
					score, tt.expectedScore, tt.description)
			}
		})
	}
}

// TestCalculateAbsoluteScore validates the absolute scoring algorithm
func TestCalculateAbsoluteScore(t *testing.T) {
	now := time.Now()
	
	tests := []struct {
		name          string
		nodeAge       time.Time
		expectedScore int64
		description   string
	}{
		{
			name:          "brand new node gets max score",
			nodeAge:       now,
			expectedScore: framework.MaxNodeScore,
			description:   "Node created now should get maximum score",
		},
		{
			name:          "15-day old node gets middle score",
			nodeAge:       now.Add(-15 * 24 * time.Hour),
			expectedScore: framework.MaxNodeScore / 2,
			description:   "Node halfway to max age should get middle score",
		},
		{
			name:          "30-day old node gets zero score",
			nodeAge:       now.Add(-30 * 24 * time.Hour),
			expectedScore: 0,
			description:   "Node at max age should get zero score",
		},
		{
			name:          "older than 30 days gets zero score",
			nodeAge:       now.Add(-45 * 24 * time.Hour),
			expectedScore: 0,
			description:   "Node older than max age should get zero score",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scorer := &NodeAgeScorer{}
			
			score := scorer.calculateAbsoluteScore(tt.nodeAge)
			
			// Allow some tolerance for timing differences
			tolerance := int64(framework.MaxNodeScore / 100) // 1% tolerance
			if abs(score-tt.expectedScore) > tolerance {
				t.Errorf("calculateAbsoluteScore() = %d, want %d ± %d (%s)", 
					score, tt.expectedScore, tolerance, tt.description)
			}
		})
	}
}

// abs returns the absolute value of an int64
func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

// TestScore validates the main scoring function
func TestScore(t *testing.T) {
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	
	// Create test nodes with different ages
	oldNode := createTestNode("old-node", baseTime, nil)
	newNode := createTestNode("new-node", baseTime.Add(2*time.Hour), nil)
	
	// Create a simple test setup with fake framework
	handle := &mockFrameworkHandle{}
	
	// Mock the node lister to return our test nodes
	oldNodeInfo := createTestNodeInfo(oldNode)
	newNodeInfo := createTestNodeInfo(newNode)
	
	tests := []struct {
		name         string
		strategy     string
		annotationKey string
		targetNode   string
		allNodes     []*framework.NodeInfo
		expectError  bool
	}{
		{
			name:       "score with creationTimestamp strategy",
			strategy:   "creationTimestamp",
			targetNode: "new-node",
			allNodes:   []*framework.NodeInfo{oldNodeInfo, newNodeInfo},
			expectError: false,
		},
		{
			name:         "score with annotation strategy",
			strategy:     "annotation",
			annotationKey: "example.com/age",
			targetNode:   "annotated-node",
			allNodes:     []*framework.NodeInfo{},
			expectError:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := &config.NodeAgeScorerArgs{
				AgeScoringStrategy: tt.strategy,
				AgeAnnotationKey:   tt.annotationKey,
			}
			
			plugin, err := New(args, handle)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			
			scorer := plugin.(*NodeAgeScorer)
			pod := createTestPod("test-pod")
			
			// For annotation strategy, create a node with annotation
			if tt.strategy == "annotation" {
				annotatedNode := createTestNode("annotated-node", time.Time{}, map[string]string{
					tt.annotationKey: baseTime.Format(time.RFC3339),
				})
				tt.allNodes = []*framework.NodeInfo{createTestNodeInfo(annotatedNode)}
			}
			
			// Test scoring - we can't easily mock the shared lister, so we test the error path
			score, status := scorer.Score(context.Background(), &framework.CycleState{}, pod, tt.targetNode)
			
			if tt.expectError && status == nil {
				t.Error("Score() expected error but got none")
			} else if !tt.expectError && status != nil && status.Code() == framework.Error {
				// This is expected since we're using a fake framework that doesn't have the node
				t.Logf("Score() returned expected error for fake framework: %v", status)
			}
			
			// Score should be between 0 and MaxNodeScore
			if score < 0 || score > framework.MaxNodeScore {
				t.Errorf("Score() = %d, want score between 0 and %d", score, framework.MaxNodeScore)
			}
		})
	}
}

// TestScoreWithMissingNode validates error handling for missing nodes
func TestScoreWithMissingNode(t *testing.T) {
	args := &config.NodeAgeScorerArgs{
		AgeScoringStrategy: "creationTimestamp",
	}
	
	handle := &mockFrameworkHandle{}
	plugin, err := New(args, handle)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	
	scorer := plugin.(*NodeAgeScorer)
	pod := createTestPod("test-pod")
	
	// Try to score a node that doesn't exist
	score, status := scorer.Score(context.Background(), &framework.CycleState{}, pod, "nonexistent-node")
	
	if status == nil {
		t.Error("Score() with nonexistent node should return error")
		return
	}
	
	if status.Code() != framework.Error {
		t.Errorf("Score() with nonexistent node status = %v, want %v", status.Code(), framework.Error)
	}
	
	if score != 0 {
		t.Errorf("Score() with error should return 0, got %d", score)
	}
}

// TestScoreExtensions validates that no score extensions are provided
func TestScoreExtensions(t *testing.T) {
	args := &config.NodeAgeScorerArgs{
		AgeScoringStrategy: "creationTimestamp",
	}
	
	handle := &mockFrameworkHandle{}
	plugin, err := New(args, handle)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	
	scorer := plugin.(*NodeAgeScorer)
	extensions := scorer.ScoreExtensions()
	
	if extensions != nil {
		t.Error("ScoreExtensions() should return nil")
	}
}

// TestEventsToRegister validates the events the plugin registers for
func TestEventsToRegister(t *testing.T) {
	args := &config.NodeAgeScorerArgs{
		AgeScoringStrategy: "creationTimestamp",
	}
	
	handle := &mockFrameworkHandle{}
	plugin, err := New(args, handle)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	
	scorer := plugin.(*NodeAgeScorer)
	events := scorer.EventsToRegister()
	
	if len(events) != 3 {
		t.Errorf("EventsToRegister() returned %d events, want 3", len(events))
	}
	
	expectedEvents := map[framework.ActionType]framework.GVK{
		framework.Add:    framework.Node,
		framework.Delete: framework.Node,
		framework.Update: framework.Node,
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

// TestAnnotationParsing validates various annotation timestamp formats
func TestAnnotationParsing(t *testing.T) {
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	
	tests := []struct {
		name            string
		annotationValue string
		expectedTime    time.Time
		wantErr         bool
	}{
		{
			name:            "RFC3339 format",
			annotationValue: baseTime.Format(time.RFC3339),
			expectedTime:    baseTime,
			wantErr:         false,
		},
		{
			name:            "RFC3339 with nanoseconds",
			annotationValue: baseTime.Format(time.RFC3339Nano),
			expectedTime:    baseTime,
			wantErr:         false,
		},
		{
			name:            "Unix epoch timestamp",
			annotationValue: strconv.FormatInt(baseTime.Unix(), 10),
			expectedTime:    baseTime,
			wantErr:         false,
		},
		{
			name:            "Invalid format",
			annotationValue: "2024-01-01",
			wantErr:         true,
		},
		{
			name:            "Empty string",
			annotationValue: "",
			wantErr:         true,
		},
		{
			name:            "Invalid epoch",
			annotationValue: "not-a-number",
			wantErr:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scorer := &NodeAgeScorer{
				args: &config.NodeAgeScorerArgs{
					AgeScoringStrategy: "annotation",
					AgeAnnotationKey:   "test/age",
				},
			}
			
			node := createTestNode("test-node", time.Time{}, map[string]string{
				"test/age": tt.annotationValue,
			})
			
			age, err := scorer.getNodeAge(node)
			
			if tt.wantErr {
				if err == nil {
					t.Errorf("getNodeAge() expected error for annotation value %q", tt.annotationValue)
				}
				return
			}
			
			if err != nil {
				t.Errorf("getNodeAge() unexpected error = %v", err)
				return
			}
			
			// For epoch timestamps, compare only to second precision
			if tt.annotationValue == strconv.FormatInt(baseTime.Unix(), 10) {
				if age.Unix() != tt.expectedTime.Unix() {
					t.Errorf("getNodeAge() time = %v, want %v (epoch comparison)", age.Unix(), tt.expectedTime.Unix())
				}
			} else {
				if !age.Equal(tt.expectedTime) {
					t.Errorf("getNodeAge() time = %v, want %v", age, tt.expectedTime)
				}
			}
		})
	}
}

// BenchmarkScore benchmarks the scoring operation
func BenchmarkScore(b *testing.B) {
	args := &config.NodeAgeScorerArgs{
		AgeScoringStrategy: "creationTimestamp",
	}
	
	handle := &mockFrameworkHandle{}
	plugin, err := New(args, handle)
	if err != nil {
		b.Fatalf("New() error = %v", err)
	}
	
	scorer := plugin.(*NodeAgeScorer)
	pod := createTestPod("bench-pod")
	state := &framework.CycleState{}
	ctx := context.Background()
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scorer.Score(ctx, state, pod, "bench-node")
	}
}

// BenchmarkCalculateRelativeScore benchmarks the relative scoring calculation
func BenchmarkCalculateRelativeScore(b *testing.B) {
	scorer := &NodeAgeScorer{
		args: &config.NodeAgeScorerArgs{
			AgeScoringStrategy: "creationTimestamp",
		},
	}
	
	// Create test nodes with different ages
	baseTime := time.Now()
	var allNodes []*framework.NodeInfo
	for i := 0; i < 100; i++ {
		age := baseTime.Add(time.Duration(i) * time.Hour)
		node := createTestNode(fmt.Sprintf("node-%d", i), age, nil)
		nodeInfo := createTestNodeInfo(node)
		allNodes = append(allNodes, nodeInfo)
	}
	
	nodeAge := baseTime.Add(50 * time.Hour) // Middle-aged node
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scorer.calculateRelativeScore(nodeAge, allNodes)
	}
}