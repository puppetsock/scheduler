package agescorer

import (
"context"
"fmt"
"strconv"
"time"

v1 "k8s.io/api/core/v1"
"k8s.io/apimachinery/pkg/runtime"
"k8s.io/klog/v2"
"k8s.io/kubernetes/pkg/scheduler/framework"

"github.com/puppetsock/scheduler/pkg/config"
)

// Name is the name of the plugin used in the plugin registry and configurations.
const Name = "NodeAgeScorer"

// NodeAgeScorer is a plugin that scores nodes based on their age, favoring newer nodes
type NodeAgeScorer struct {
handle framework.Handle
args   *config.NodeAgeScorerArgs
}

var _ framework.ScorePlugin = &NodeAgeScorer{}

// Name returns name of the plugin. It is used in logs, etc.
func (s *NodeAgeScorer) Name() string {
return Name
}

// New initializes a new plugin and returns it.
func New(args runtime.Object, h framework.Handle) (framework.Plugin, error) {
	var scorerArgs *config.NodeAgeScorerArgs
	
	if args == nil {
		klog.V(2).InfoS("NodeAgeScorer received nil args, using defaults")
		scorerArgs = config.DefaultNodeAgeScorerArgs()
	} else {
		var ok bool
		scorerArgs, ok = args.(*config.NodeAgeScorerArgs)
		if !ok {
			klog.ErrorS(nil, "NodeAgeScorer received unexpected args type, using defaults", "receivedType", fmt.Sprintf("%T", args))
			scorerArgs = config.DefaultNodeAgeScorerArgs()
		}
	}

	// Validate configuration
	if scorerArgs.AgeScoringStrategy != "creationTimestamp" && scorerArgs.AgeScoringStrategy != "annotation" {
		return nil, fmt.Errorf("ageScoringStrategy must be 'creationTimestamp' or 'annotation', got %s", scorerArgs.AgeScoringStrategy)
	}

	if scorerArgs.AgeScoringStrategy == "annotation" && scorerArgs.AgeAnnotationKey == "" {
		return nil, fmt.Errorf("ageAnnotationKey must be specified when ageScoringStrategy is 'annotation'")
	}

	klog.V(2).InfoS("Creating NodeAgeScorer plugin",
		"ageScoringStrategy", scorerArgs.AgeScoringStrategy,
		"ageAnnotationKey", scorerArgs.AgeAnnotationKey)

	return &NodeAgeScorer{
		handle: h,
		args:   scorerArgs,
	}, nil
}

// nodeAgeInfo holds age information for nodes
type nodeAgeInfo struct {
name string
age  time.Time
}

// Score calculates a score for a node based on its age.
// Newer nodes get higher scores (0-100 scale).
func (s *NodeAgeScorer) Score(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeName string) (int64, *framework.Status) {
	nodeInfo, err := s.handle.SnapshotSharedLister().NodeInfos().Get(nodeName)
	if err != nil {
		return 0, framework.NewStatus(framework.Error, fmt.Sprintf("getting node %q from Snapshot: %v", nodeName, err))
	}

	node := nodeInfo.Node()
	if node == nil {
		return 0, framework.NewStatus(framework.Error, fmt.Sprintf("node %q not found", nodeName))
	}

// Get node age based on strategy
nodeAge, err := s.getNodeAge(node)
if err != nil {
klog.V(3).InfoS("Failed to get node age, treating as oldest", "node", nodeName, "error", err)
// Return minimum score for nodes where age cannot be determined
return 0, nil
}

// Get all nodes to calculate relative scoring
allNodes, err := s.handle.SnapshotSharedLister().NodeInfos().List()
if err != nil {
klog.V(3).InfoS("Failed to list all nodes for relative scoring", "error", err)
// Fallback to absolute scoring if we can't get all nodes
return s.calculateAbsoluteScore(nodeAge), nil
}

// Calculate relative score among all nodes
return s.calculateRelativeScore(nodeAge, allNodes), nil
}

// ScoreExtensions returns a ScoreExtensions interface if it implements one, or nil if it does not.
func (s *NodeAgeScorer) ScoreExtensions() framework.ScoreExtensions {
	return nil
}

// getNodeAge extracts the age of a node based on the configured strategy
func (s *NodeAgeScorer) getNodeAge(node *v1.Node) (time.Time, error) {
switch s.args.AgeScoringStrategy {
case "creationTimestamp":
return node.CreationTimestamp.Time, nil
	
case "annotation":
annotationValue, exists := node.Annotations[s.args.AgeAnnotationKey]
if !exists {
return time.Time{}, fmt.Errorf("annotation %s not found on node %s", s.args.AgeAnnotationKey, node.Name)
}

// Try parsing as RFC3339 timestamp first
if parsedTime, err := time.Parse(time.RFC3339, annotationValue); err == nil {
return parsedTime, nil
}

// Try parsing as epoch timestamp
if epochTime, err := strconv.ParseInt(annotationValue, 10, 64); err == nil {
return time.Unix(epochTime, 0), nil
}

return time.Time{}, fmt.Errorf("annotation value %s is not a valid timestamp", annotationValue)

default:
return time.Time{}, fmt.Errorf("unknown age scoring strategy: %s", s.args.AgeScoringStrategy)
}
}

// calculateRelativeScore calculates score relative to all nodes in the cluster
func (s *NodeAgeScorer) calculateRelativeScore(nodeAge time.Time, allNodes []*framework.NodeInfo) int64 {
	if len(allNodes) <= 1 {
		// Only one node, give it full score
		return framework.MaxNodeScore
	}

var nodeAges []nodeAgeInfo
for _, nodeInfo := range allNodes {
if nodeInfo.Node() == nil {
continue
}
age, err := s.getNodeAge(nodeInfo.Node())
if err != nil {
// Treat nodes with unknown age as very old
age = time.Unix(0, 0)
}
nodeAges = append(nodeAges, nodeAgeInfo{
name: nodeInfo.Node().Name,
age:  age,
})
}

if len(nodeAges) <= 1 {
	return framework.MaxNodeScore
}

// Find min and max ages
var minAge, maxAge time.Time
for i, info := range nodeAges {
if i == 0 {
minAge = info.age
maxAge = info.age
continue
}
if info.age.Before(minAge) {
minAge = info.age
}
if info.age.After(maxAge) {
maxAge = info.age
}
}

// If all nodes have the same age, give them all the same score
if maxAge.Equal(minAge) {
	return framework.MaxNodeScore
}

// Calculate score: newer nodes get higher scores
// Score = 100 * (thisNodeAge - minAge) / (maxAge - minAge)
ageDuration := maxAge.Sub(minAge).Seconds()
thisNodeDuration := nodeAge.Sub(minAge).Seconds()

score := int64((thisNodeDuration / ageDuration) * float64(framework.MaxNodeScore))

// Ensure score is within bounds
if score < 0 {
	score = 0
} else if score > framework.MaxNodeScore {
	score = framework.MaxNodeScore
}

klog.V(4).InfoS("Calculated relative node age score",
"node", nodeAge,
"minAge", minAge,
"maxAge", maxAge,
"score", score)

return score
}

// calculateAbsoluteScore calculates an absolute score based on node age
// This is a fallback when we can't get information about all nodes
func (s *NodeAgeScorer) calculateAbsoluteScore(nodeAge time.Time) int64 {
now := time.Now()

// Nodes older than 30 days get score 0, newer ones get proportionally higher scores
maxAgeDays := 30.0
ageInDays := now.Sub(nodeAge).Hours() / 24.0

if ageInDays >= maxAgeDays {
return 0
}

score := int64((1.0 - (ageInDays / maxAgeDays)) * float64(framework.MaxNodeScore))

if score < 0 {
	score = 0
} else if score > framework.MaxNodeScore {
	score = framework.MaxNodeScore
}

klog.V(4).InfoS("Calculated absolute node age score",
"node", nodeAge,
"ageInDays", ageInDays,
"score", score)

return score
}

// EventsToRegister returns the possible events that may change the score calculated by this plugin.
func (s *NodeAgeScorer) EventsToRegister() []framework.ClusterEvent {
	return []framework.ClusterEvent{
		// Node additions/deletions can change relative scoring
		{Resource: framework.Node, ActionType: framework.Add},
		{Resource: framework.Node, ActionType: framework.Delete},
		// Node updates might change annotations used for age calculation
		{Resource: framework.Node, ActionType: framework.Update},
	}
}
