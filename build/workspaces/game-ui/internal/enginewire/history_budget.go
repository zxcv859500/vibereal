package enginewire

import (
	"encoding/json"
)

// ValidateLifecycleInputBudget must run before a host canonicalizes a caller's
// raw lifecycle context. Otherwise whitespace removed by PayloadJSON could let
// an oversized base context borrow the independent history allowance.
func ValidateLifecycleInputBudget(raw json.RawMessage) error {
	if len(raw) > MaxLifecycleBytes+MaxGenerationHistoryBytes+GenerationHistoryFieldBytes {
		return captureError()
	}
	fields, err := Object(raw, "config prototypes visit behavior renderBudget generationHistory", "config prototypes")
	if err != nil {
		return err
	}
	base, err := lifecycleBase(raw, fields)
	if err != nil {
		return err
	}
	canonical, err := PayloadJSON(base)
	if err != nil || len(canonical) > MaxLifecycleBytes {
		return captureError()
	}
	return nil
}

// lifecycleBase keeps the original 4 MiB authored/context allowance separate
// from the optional history sidecar. Raw spelling and canonical JSON are both
// bounded: whitespace or escaped keys cannot borrow another field's allowance.
func lifecycleBase(raw json.RawMessage, fields map[string]json.RawMessage) (json.RawMessage, error) {
	history, exists := fields["generationHistory"]
	if !exists {
		if len(raw) > MaxLifecycleBytes {
			return nil, captureError()
		}
		return raw, nil
	}
	if len(history) > MaxGenerationHistoryBytes || len(raw)-len(history)-GenerationHistoryFieldBytes > MaxLifecycleBytes {
		return nil, captureError()
	}
	historyJSON, err := PayloadJSON(history)
	if err != nil || len(historyJSON) > MaxGenerationHistoryBytes {
		return nil, captureError()
	}
	base := make(map[string]json.RawMessage, len(fields)-1)
	for key, value := range fields {
		if key != "generationHistory" {
			base[key] = value
		}
	}
	return PayloadJSON(base)
}

func startBudgetBase(raw []byte, fields map[string]json.RawMessage) ([]byte, map[string]json.RawMessage, error) {
	lifecycle, exists := fields["lifecycle"]
	var context map[string]json.RawMessage
	var history json.RawMessage
	if exists {
		var err error
		context, err = Object(lifecycle, "", "")
		if err != nil {
			return nil, nil, err
		}
		history = context["generationHistory"]
	}
	restore, hasRestore := fields["restoreCandidate"]
	hasHistory := len(history) > 0
	if !hasHistory && !hasRestore {
		return raw, fields, nil
	}
	// Only the bounded sidecars and their compact field insertions are
	// discounted. Extra whitespace/escape spelling stays in the old budget.
	rawBaseBytes := len(raw)
	if hasHistory {
		rawBaseBytes -= len(history) + GenerationHistoryFieldBytes
	}
	if hasRestore {
		rawBaseBytes -= len(restore) + RestoreCandidateFieldBytes
	}
	if rawBaseBytes > MaxStartBytes {
		return nil, nil, captureError()
	}
	if ui, exists := fields["ui"]; exists {
		if rawBaseBytes-len(ui) > MaxWorldStartBytes+6 {
			return nil, nil, captureError()
		}
	} else if rawBaseBytes > MaxWorldStartBytes {
		return nil, nil, captureError()
	}
	baseLifecycle := lifecycle
	var err error
	if hasHistory {
		baseLifecycle, err = lifecycleBase(lifecycle, context)
		if err != nil {
			return nil, nil, err
		}
	}
	base := make(map[string]json.RawMessage, len(fields))
	for key, value := range fields {
		if key != "restoreCandidate" {
			base[key] = value
		}
	}
	if exists {
		base["lifecycle"] = baseLifecycle
	}
	baseJSON, err := PayloadJSON(base)
	if err != nil {
		return nil, nil, err
	}
	canonicalFields, err := Object(baseJSON, "", "")
	return baseJSON, canonicalFields, err
}
