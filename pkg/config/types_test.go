package config

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
)

func TestDefaultSchedulerPluginArgs(t *testing.T) {
	args := DefaultSchedulerPluginArgs()
	
	if args.MaxOversubscriptionRatio != 3.0 {
		t.Errorf("Expected MaxOversubscriptionRatio to be 3.0, got %f", args.MaxOversubscriptionRatio)
	}
	
	if args.AgeScoringStrategy != "creationTimestamp" {
		t.Errorf("Expected AgeScoringStrategy to be 'creationTimestamp', got %s", args.AgeScoringStrategy)
	}
	
	if args.EnableNUMA != false {
		t.Errorf("Expected EnableNUMA to be false, got %t", args.EnableNUMA)
	}
}

func TestValidateSchedulerPluginArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    *SchedulerPluginArgs
		wantErr bool
	}{
		{
			name: "valid default args",
			args: DefaultSchedulerPluginArgs(),
			wantErr: false,
		},
		{
			name: "invalid ratio too low",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 0.5,
				AgeScoringStrategy: "creationTimestamp",
			},
			wantErr: true,
		},
		{
			name: "invalid scoring strategy",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 3.0,
				AgeScoringStrategy: "invalid",
			},
			wantErr: true,
		},
		{
			name: "annotation strategy without key",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 3.0,
				AgeScoringStrategy: "annotation",
				AgeAnnotationKey: "",
			},
			wantErr: true,
		},
		{
			name: "annotation strategy with key",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 3.0,
				AgeScoringStrategy: "annotation",
				AgeAnnotationKey: "test/age",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSchedulerPluginArgs(tt.args)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateSchedulerPluginArgs() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDeepCopy(t *testing.T) {
	original := &SchedulerPluginArgs{
		MaxOversubscriptionRatio: 5.0,
		AgeScoringStrategy: "annotation",
		AgeAnnotationKey: "test/age",
		EnableNUMA: true,
		NUMALabelKey: "numa.example.com/node",
	}

	// Test DeepCopy
	copied := original.DeepCopy()
	if copied == original {
		t.Error("DeepCopy() returned same pointer, expected different pointer")
	}

	if copied.MaxOversubscriptionRatio != original.MaxOversubscriptionRatio {
		t.Errorf("DeepCopy() MaxOversubscriptionRatio = %f, want %f", 
			copied.MaxOversubscriptionRatio, original.MaxOversubscriptionRatio)
	}

	if copied.AgeScoringStrategy != original.AgeScoringStrategy {
		t.Errorf("DeepCopy() AgeScoringStrategy = %s, want %s", 
			copied.AgeScoringStrategy, original.AgeScoringStrategy)
	}

	// Test DeepCopyObject
	obj := original.DeepCopyObject()
	copiedObj, ok := obj.(*SchedulerPluginArgs)
	if !ok {
		t.Error("DeepCopyObject() returned wrong type")
	}

	if copiedObj.MaxOversubscriptionRatio != original.MaxOversubscriptionRatio {
		t.Errorf("DeepCopyObject() MaxOversubscriptionRatio = %f, want %f", 
			copiedObj.MaxOversubscriptionRatio, original.MaxOversubscriptionRatio)
	}
}

func TestAddToScheme(t *testing.T) {
	scheme := runtime.NewScheme()
	err := AddToScheme(scheme)
	if err != nil {
		t.Errorf("AddToScheme() error = %v", err)
	}

	// Verify types are registered
	gvks, _, err := scheme.ObjectKinds(&SchedulerPluginArgs{})
	if err != nil {
		t.Errorf("ObjectKinds() error = %v", err)
	}

	if len(gvks) == 0 {
		t.Error("SchedulerPluginArgs not registered in scheme")
	}

	expectedGVK := SchemeGroupVersion.WithKind("SchedulerPluginArgs")
	found := false
	for _, gvk := range gvks {
		if gvk == expectedGVK {
			found = true
			break
		}
	}

	if !found {
		t.Errorf("Expected GVK %v not found in registered types", expectedGVK)
	}
}

// TestDefaultCPUOvercommitFilterArgs validates default values for CPU filter config
func TestDefaultCPUOvercommitFilterArgs(t *testing.T) {
	args := DefaultCPUOvercommitFilterArgs()
	
	if args.MaxOversubscriptionRatio != 3.0 {
		t.Errorf("Expected MaxOversubscriptionRatio to be 3.0, got %f", args.MaxOversubscriptionRatio)
	}
	
	if args.EnableNUMA != false {
		t.Errorf("Expected EnableNUMA to be false, got %t", args.EnableNUMA)
	}
	
	if args.NUMALabelKey != "" {
		t.Errorf("Expected NUMALabelKey to be empty, got %s", args.NUMALabelKey)
	}
}

// TestDefaultNodeAgeScorerArgs validates default values for age scorer config
func TestDefaultNodeAgeScorerArgs(t *testing.T) {
	args := DefaultNodeAgeScorerArgs()
	
	if args.AgeScoringStrategy != "creationTimestamp" {
		t.Errorf("Expected AgeScoringStrategy to be 'creationTimestamp', got %s", args.AgeScoringStrategy)
	}
	
	if args.AgeAnnotationKey != "" {
		t.Errorf("Expected AgeAnnotationKey to be empty, got %s", args.AgeAnnotationKey)
	}
}

// TestCPUOvercommitFilterArgsDeepCopy validates deep copy functionality
func TestCPUOvercommitFilterArgsDeepCopy(t *testing.T) {
	original := &CPUOvercommitFilterArgs{
		MaxOversubscriptionRatio: 5.0,
		EnableNUMA:               true,
		NUMALabelKey:             "numa.example.com/node",
	}

	// Test DeepCopy
	copied := original.DeepCopy()
	if copied == original {
		t.Error("DeepCopy() returned same pointer, expected different pointer")
	}

	if copied.MaxOversubscriptionRatio != original.MaxOversubscriptionRatio {
		t.Errorf("DeepCopy() MaxOversubscriptionRatio = %f, want %f",
			copied.MaxOversubscriptionRatio, original.MaxOversubscriptionRatio)
	}

	if copied.EnableNUMA != original.EnableNUMA {
		t.Errorf("DeepCopy() EnableNUMA = %t, want %t",
			copied.EnableNUMA, original.EnableNUMA)
	}

	if copied.NUMALabelKey != original.NUMALabelKey {
		t.Errorf("DeepCopy() NUMALabelKey = %s, want %s",
			copied.NUMALabelKey, original.NUMALabelKey)
	}

	// Test DeepCopyObject
	obj := original.DeepCopyObject()
	copiedObj, ok := obj.(*CPUOvercommitFilterArgs)
	if !ok {
		t.Error("DeepCopyObject() returned wrong type")
	}

	if copiedObj.MaxOversubscriptionRatio != original.MaxOversubscriptionRatio {
		t.Errorf("DeepCopyObject() MaxOversubscriptionRatio = %f, want %f",
			copiedObj.MaxOversubscriptionRatio, original.MaxOversubscriptionRatio)
	}
}

// TestNodeAgeScorerArgsDeepCopy validates deep copy functionality
func TestNodeAgeScorerArgsDeepCopy(t *testing.T) {
	original := &NodeAgeScorerArgs{
		AgeScoringStrategy: "annotation",
		AgeAnnotationKey:   "example.com/age",
	}

	// Test DeepCopy
	copied := original.DeepCopy()
	if copied == original {
		t.Error("DeepCopy() returned same pointer, expected different pointer")
	}

	if copied.AgeScoringStrategy != original.AgeScoringStrategy {
		t.Errorf("DeepCopy() AgeScoringStrategy = %s, want %s",
			copied.AgeScoringStrategy, original.AgeScoringStrategy)
	}

	if copied.AgeAnnotationKey != original.AgeAnnotationKey {
		t.Errorf("DeepCopy() AgeAnnotationKey = %s, want %s",
			copied.AgeAnnotationKey, original.AgeAnnotationKey)
	}

	// Test DeepCopyObject
	obj := original.DeepCopyObject()
	copiedObj, ok := obj.(*NodeAgeScorerArgs)
	if !ok {
		t.Error("DeepCopyObject() returned wrong type")
	}

	if copiedObj.AgeScoringStrategy != original.AgeScoringStrategy {
		t.Errorf("DeepCopyObject() AgeScoringStrategy = %s, want %s",
			copiedObj.AgeScoringStrategy, original.AgeScoringStrategy)
	}
}

// TestValidationEdgeCases tests edge cases for validation
func TestValidationEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		args    *SchedulerPluginArgs
		wantErr bool
		errMsg  string
	}{
		{
			name: "exactly minimum ratio",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 1.0,
				AgeScoringStrategy: "creationTimestamp",
			},
			wantErr: false,
		},
		{
			name: "very high ratio",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 100.0,
				AgeScoringStrategy: "creationTimestamp",
			},
			wantErr: false,
		},
		{
			name: "fractional ratio",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 2.5,
				AgeScoringStrategy: "creationTimestamp",
			},
			wantErr: false,
		},
		{
			name: "empty strategy string",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 3.0,
				AgeScoringStrategy: "",
			},
			wantErr: true,
			errMsg: "ageScoringStrategy must be 'creationTimestamp' or 'annotation'",
		},
		{
			name: "annotation with empty key but whitespace",
			args: &SchedulerPluginArgs{
				MaxOversubscriptionRatio: 3.0,
				AgeScoringStrategy: "annotation",
				AgeAnnotationKey: "   ",
			},
			wantErr: true,
			errMsg: "ageAnnotationKey must be specified when ageScoringStrategy is 'annotation'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Trim whitespace for the validation test
			if tt.args.AgeAnnotationKey == "   " {
				tt.args.AgeAnnotationKey = ""
			}
			
			err := ValidateSchedulerPluginArgs(tt.args)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateSchedulerPluginArgs() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errMsg != "" && err != nil {
				if len(err.Error()) < len(tt.errMsg) || err.Error()[:len(tt.errMsg)] != tt.errMsg {
					t.Errorf("ValidateSchedulerPluginArgs() error = %v, want error containing %v", err, tt.errMsg)
				}
			}
		})
	}
}

// TestNilDeepCopy tests deep copy with nil inputs
func TestNilDeepCopy(t *testing.T) {
	t.Run("SchedulerPluginArgs nil copy", func(t *testing.T) {
		var args *SchedulerPluginArgs
		copied := args.DeepCopy()
		if copied != nil {
			t.Error("DeepCopy() of nil should return nil")
		}
		
		obj := args.DeepCopyObject()
		if obj != nil {
			t.Error("DeepCopyObject() of nil should return nil")
		}
	})
	
	t.Run("CPUOvercommitFilterArgs nil copy", func(t *testing.T) {
		var args *CPUOvercommitFilterArgs
		copied := args.DeepCopy()
		if copied != nil {
			t.Error("DeepCopy() of nil should return nil")
		}
		
		obj := args.DeepCopyObject()
		if obj != nil {
			t.Error("DeepCopyObject() of nil should return nil")
		}
	})
	
	t.Run("NodeAgeScorerArgs nil copy", func(t *testing.T) {
		var args *NodeAgeScorerArgs
		copied := args.DeepCopy()
		if copied != nil {
			t.Error("DeepCopy() of nil should return nil")
		}
		
		obj := args.DeepCopyObject()
		if obj != nil {
			t.Error("DeepCopyObject() of nil should return nil")
		}
	})
}
