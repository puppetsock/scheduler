package config

import (
"fmt"

metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
"k8s.io/apimachinery/pkg/runtime"
)

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// SchedulerPluginArgs holds the configuration for both CPU overcommit filter and node age scorer plugins
type SchedulerPluginArgs struct {
	metav1.TypeMeta `json:",inline"`

	// MaxOversubscriptionRatio defines the maximum number of pods per allocatable CPU core.
	// Default is 3, meaning a node with 4 cores can run up to 12 pods.
	// The filter will reject scheduling if (existingPods + 1) > (allocatableCores × ratio)
	MaxOversubscriptionRatio float64 `json:"maxOversubscriptionRatio,omitempty"`

	// AgeScoringStrategy determines how node age is calculated for scoring.
	// Valid values: "creationTimestamp" (default), "annotation"
	AgeScoringStrategy string `json:"ageScoringStrategy,omitempty"`

	// AgeAnnotationKey specifies the node annotation key to use when AgeScoringStrategy is "annotation".
	// The annotation value should be a timestamp in RFC3339 format or epoch time.
	// Nodes without this annotation are treated as oldest.
	AgeAnnotationKey string `json:"ageAnnotationKey,omitempty"`

	// EnableNUMA is reserved for future NUMA-aware scheduling enhancements.
	// Currently not implemented in MVP.
	EnableNUMA bool `json:"enableNUMA,omitempty"`

	// NUMALabelKey is reserved for future NUMA topology labeling.
	// Will be used when EnableNUMA is true to group nodes/resources by NUMA topology.
	NUMALabelKey string `json:"numaLabelKey,omitempty"`
}

// CPUOvercommitFilterArgs holds configuration specific to the CPU overcommit filter
type CPUOvercommitFilterArgs struct {
	metav1.TypeMeta `json:",inline"`

	// MaxOversubscriptionRatio defines the maximum number of pods per allocatable CPU core
	MaxOversubscriptionRatio float64 `json:"maxOversubscriptionRatio,omitempty"`

	// EnableNUMA is reserved for future NUMA-aware scheduling enhancements
	EnableNUMA bool `json:"enableNUMA,omitempty"`

	// NUMALabelKey is reserved for future NUMA topology labeling
	NUMALabelKey string `json:"numaLabelKey,omitempty"`
}

// NodeAgeScorerArgs holds configuration specific to the node age scorer
type NodeAgeScorerArgs struct {
	metav1.TypeMeta `json:",inline"`

	// AgeScoringStrategy determines how node age is calculated for scoring
	AgeScoringStrategy string `json:"ageScoringStrategy,omitempty"`

	// AgeAnnotationKey specifies the node annotation key to use when strategy is "annotation"
	AgeAnnotationKey string `json:"ageAnnotationKey,omitempty"`
}

// DefaultSchedulerPluginArgs returns the default configuration
func DefaultSchedulerPluginArgs() *SchedulerPluginArgs {
	return &SchedulerPluginArgs{
		MaxOversubscriptionRatio: 3.0,
		AgeScoringStrategy:       "creationTimestamp",
		AgeAnnotationKey:         "",
		EnableNUMA:               false,
		NUMALabelKey:             "",
	}
}

// DefaultCPUOvercommitFilterArgs returns the default configuration for CPU filter
func DefaultCPUOvercommitFilterArgs() *CPUOvercommitFilterArgs {
	return &CPUOvercommitFilterArgs{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubescheduler.config.k8s.io/v1beta3",
			Kind:       "CPUOvercommitFilterArgs",
		},
		MaxOversubscriptionRatio: 3.0,
		EnableNUMA:               false,
		NUMALabelKey:             "",
	}
}

// DefaultNodeAgeScorerArgs returns the default configuration for node age scorer
func DefaultNodeAgeScorerArgs() *NodeAgeScorerArgs {
	return &NodeAgeScorerArgs{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubescheduler.config.k8s.io/v1beta3",
			Kind:       "NodeAgeScorerArgs",
		},
		AgeScoringStrategy: "creationTimestamp",
		AgeAnnotationKey:   "",
	}
}

// ValidateSchedulerPluginArgs validates the plugin configuration
func ValidateSchedulerPluginArgs(args *SchedulerPluginArgs) error {
	if args.MaxOversubscriptionRatio < 1.0 {
		return fmt.Errorf("maxOversubscriptionRatio must be >= 1.0, got %f", args.MaxOversubscriptionRatio)
	}

	if args.AgeScoringStrategy != "creationTimestamp" && args.AgeScoringStrategy != "annotation" {
		return fmt.Errorf("ageScoringStrategy must be 'creationTimestamp' or 'annotation', got %s", args.AgeScoringStrategy)
	}

	if args.AgeScoringStrategy == "annotation" && args.AgeAnnotationKey == "" {
		return fmt.Errorf("ageAnnotationKey must be specified when ageScoringStrategy is 'annotation'")
	}

	return nil
}

// DeepCopyInto copies all properties of this object into another object of the same type
func (in *SchedulerPluginArgs) DeepCopyInto(out *SchedulerPluginArgs) {
	*out = *in
	out.TypeMeta = in.TypeMeta
}

// DeepCopy returns a deep copy of the object
func (in *SchedulerPluginArgs) DeepCopy() *SchedulerPluginArgs {
	if in == nil {
		return nil
	}
	out := new(SchedulerPluginArgs)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy of the object as runtime.Object
func (in *SchedulerPluginArgs) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies all properties of this object into another object of the same type
func (in *CPUOvercommitFilterArgs) DeepCopyInto(out *CPUOvercommitFilterArgs) {
	*out = *in
	out.TypeMeta = in.TypeMeta
}

// DeepCopy returns a deep copy of the object
func (in *CPUOvercommitFilterArgs) DeepCopy() *CPUOvercommitFilterArgs {
	if in == nil {
		return nil
	}
	out := new(CPUOvercommitFilterArgs)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy of the object as runtime.Object
func (in *CPUOvercommitFilterArgs) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies all properties of this object into another object of the same type
func (in *NodeAgeScorerArgs) DeepCopyInto(out *NodeAgeScorerArgs) {
	*out = *in
	out.TypeMeta = in.TypeMeta
}

// DeepCopy returns a deep copy of the object
func (in *NodeAgeScorerArgs) DeepCopy() *NodeAgeScorerArgs {
	if in == nil {
		return nil
	}
	out := new(NodeAgeScorerArgs)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy of the object as runtime.Object
func (in *NodeAgeScorerArgs) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}
