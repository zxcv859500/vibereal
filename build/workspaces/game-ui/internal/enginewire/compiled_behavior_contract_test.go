package enginewire

import "testing"

func TestCompiledBehaviorCapabilityMatchesWireAdmission(t *testing.T) {
	if CompiledBehaviorVersion != 3 {
		t.Fatal("UI behavior capability changed without a contract decision")
	}
	for _, version := range []int{1, 2, 3, 4} {
		t.Run(string(rune('0'+version)), func(t *testing.T) {
			start := programTestStart(t)
			if version >= 3 {
				start = wireUIStart(t)
			}
			context := lifecycleTestMap(t, start.Lifecycle)
			behavior := context["behavior"].(map[string]any)
			behavior["version"] = version
			if version == 1 {
				delete(behavior, "programs")
			}
			start.Lifecycle = registryJSON(t, context)
			_, err := ValidateStart(registryJSON(t, start))
			if (err == nil) != (version <= CompiledBehaviorVersion) {
				t.Fatalf("behavior %d admission: %v", version, err)
			}
		})
	}
	for _, fault := range []string{"missing UI action table", "missing UI payload", "UI payload with compiled2"} {
		t.Run(fault, func(t *testing.T) {
			start := wireUIStart(t)
			context := lifecycleTestMap(t, start.Lifecycle)
			behavior := context["behavior"].(map[string]any)
			switch fault {
			case "missing UI action table":
				delete(behavior, "uiActions")
			case "missing UI payload":
				start.UI = nil
			case "UI payload with compiled2":
				behavior["version"] = 2
				delete(behavior, "uiActions")
			}
			start.Lifecycle = registryJSON(t, context)
			if _, err := ValidateStart(registryJSON(t, start)); err == nil {
				t.Fatal("UI pairing accepted malformed behavior capability")
			}
		})
	}
}
