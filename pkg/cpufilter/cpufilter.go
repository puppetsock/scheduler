package cpufilter

import (
"context"
"fmt"
"math"

v1 "k8s.io/api/core/v1"
"k8s.io/apimachinery/pkg/runtime"
"k8s.io/klog/v2"
"k8s.io/kubernetes/pkg/scheduler/framework"

"github.com/puppetsock/scheduler/pkg/config"
)

// Name is the name of the plugin used in the plugin registry and configurations.
const Name = "CPUOvercommitFilter"

// CPUOvercommitFilter is a plugin that filters nodes based on CPU oversubscription limits
type CPUOvercommitFilter struct {
	handle framework.Handle
	args   *config.CPUOvercommitFilterArgs
}

var _ framework.FilterPlugin = &CPUOvercommitFilter{}

// Name returns name of the plugin. It is used in logs, etc.
func (f *CPUOvercommitFilter) Name() string {
	return Name
}

// New initializes a new plugin and returns it.
func New(args runtime.Object, h framework.Handle) (framework.Plugin, error) {
	var filterArgs *config.CPUOvercommitFilterArgs
	
	if args == nil {
		klog.V(2).InfoS("CPUOvercommitFilter received nil args, using defaults")
		filterArgs = config.DefaultCPUOvercommitFilterArgs()
	} else {
		var ok bool
		filterArgs, ok = args.(*config.CPUOvercommitFilterArgs)
		if !ok {
			klog.ErrorS(nil, "CPUOvercommitFilter received unexpected args type, using defaults", "receivedType", fmt.Sprintf("%T", args))
			filterArgs = config.DefaultCPUOvercommitFilterArgs()
		}
	}

	// Validate configuration
	if filterArgs.MaxOversubscriptionRatio < 1.0 {
		return nil, fmt.Errorf("maxOversubscriptionRatio must be >= 1.0, got %f", filterArgs.MaxOversubscriptionRatio)
	}

	klog.V(2).InfoS("Creating CPUOvercommitFilter plugin",
		"maxOversubscriptionRatio", filterArgs.MaxOversubscriptionRatio,
		"enableNUMA", filterArgs.EnableNUMA)

	return &CPUOvercommitFilter{
		handle: h,
		args:   filterArgs,
	}, nil
}

// Filter checks if a node can accommodate the pod without exceeding the CPU oversubscription limit
func (f *CPUOvercommitFilter) Filter(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeInfo *framework.NodeInfo) *framework.Status {
	if nodeInfo.Node() == nil {
		return framework.NewStatus(framework.Error, "node not found")
	}

	node := nodeInfo.Node()
	
	// Get allocatable CPU cores
	allocatableCPU := node.Status.Allocatable[v1.ResourceCPU]
	if allocatableCPU.IsZero() {
		klog.V(3).InfoS("Node has no allocatable CPU, rejecting", "node", node.Name)
		return framework.NewStatus(framework.Unschedulable, "node has no allocatable CPU")
	}

	// Convert CPU resource to cores (CPU resource is in millicores)
	allocatableCores := float64(allocatableCPU.MilliValue()) / 1000.0
	if allocatableCores <= 0 {
		klog.V(3).InfoS("Node has zero or negative allocatable cores", "node", node.Name, "cores", allocatableCores)
		return framework.NewStatus(framework.Unschedulable, "node has zero or negative allocatable cores")
	}

	// Count existing pods on the node (excluding terminated pods)
	existingPods := 0
	for _, podInfo := range nodeInfo.Pods {
		if podInfo.Pod != nil && podInfo.Pod.Status.Phase != v1.PodSucceeded && podInfo.Pod.Status.Phase != v1.PodFailed {
			existingPods++
		}
	}

	// Calculate maximum allowed pods based on oversubscription ratio
	maxAllowedPods := int(math.Floor(allocatableCores * f.args.MaxOversubscriptionRatio))
	
	// Check if adding this pod would exceed the limit
	if existingPods >= maxAllowedPods {
		reason := fmt.Sprintf("node already has %d pods, max allowed is %d (%.1f cores × %.1f ratio)", 
			existingPods, maxAllowedPods, allocatableCores, f.args.MaxOversubscriptionRatio)
		
		klog.V(3).InfoS("Pod rejected due to CPU oversubscription limit", 
			"pod", klog.KObj(pod),
			"node", node.Name,
			"existingPods", existingPods,
			"maxAllowedPods", maxAllowedPods,
			"allocatableCores", allocatableCores,
			"ratio", f.args.MaxOversubscriptionRatio)
		
		return framework.NewStatus(framework.Unschedulable, reason)
	}

	klog.V(4).InfoS("Pod can be scheduled on node",
		"pod", klog.KObj(pod),
		"node", node.Name,
		"existingPods", existingPods,
		"maxAllowedPods", maxAllowedPods,
		"allocatableCores", allocatableCores)

	return nil
}

// EventsToRegister returns the possible events that may make a Pod
// failed by this plugin schedulable.
func (f *CPUOvercommitFilter) EventsToRegister() []framework.ClusterEvent {
	return []framework.ClusterEvent{
		// Pod deletion might make a node schedulable again
		{Resource: framework.Pod, ActionType: framework.Delete},
		// Node updates might change allocatable resources
		{Resource: framework.Node, ActionType: framework.UpdateNodeAllocatable},
	}
}
