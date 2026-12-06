package enginewire

import (
	"bytes"
	"encoding/json"
	"strconv"
)

const (
	MaxGenerationHistoryWitnesses = 4096
	MaxGenerationHistoryRawNodes  = 16384
)

type generationWitness struct {
	generation      uint64
	kind, programID string
	nodes           []runtimeProgramNode
}

type generationHistory struct {
	session, levelID string
	initial, next    uint64
	omitted          *uint64
	entries          []generationWitness
}

// Structural parsing is shared by the packet union and the semantic start /
// result validator. A partial ledger truthfully records an unknown prefix or
// suffix; it is not made complete by restoring a visit.
func parseGenerationHistory(raw json.RawMessage) (*generationHistory, error) {
	if len(raw) > MaxGenerationHistoryBytes {
		return nil, captureError()
	}
	canonical, err := PayloadJSON(raw)
	if err != nil || len(canonical) > MaxGenerationHistoryBytes {
		return nil, captureError()
	}
	f, err := Object(raw, "version session levelId initialNextGeneration nextGeneration complete omittedFromGeneration generations", "version session levelId initialNextGeneration nextGeneration complete generations")
	if err != nil {
		return nil, err
	}
	if version, err := registryInteger(f["version"], 1, 1); err != nil || version != 1 {
		return nil, captureError()
	}
	h := &generationHistory{}
	if h.session, err = registryID(f["session"]); err != nil {
		return nil, err
	}
	if h.levelID, err = registryID(f["levelId"]); err != nil {
		return nil, err
	}
	if h.next, err = registryInteger(f["nextGeneration"], 1, ActorRegistryMaxSafeInteger); err != nil {
		return nil, err
	}
	if h.initial, err = registryInteger(f["initialNextGeneration"], 1, h.next); err != nil {
		return nil, err
	}
	omitted, exists := f["omittedFromGeneration"]
	if !exists {
		return nil, captureError()
	}
	if !bytes.Equal(bytes.TrimSpace(omitted), []byte("null")) {
		value, err := registryInteger(omitted, h.initial, h.next-1)
		if err != nil {
			return nil, err
		}
		h.omitted = &value
	}
	var complete bool
	if json.Unmarshal(f["complete"], &complete) != nil || complete != (h.initial == 1 && h.omitted == nil) {
		return nil, captureError()
	}
	items, err := lifecycleArray(f["generations"], MaxGenerationHistoryWitnesses)
	if err != nil {
		return nil, err
	}
	var last uint64
	rawCount := 0
	for _, rawEntry := range items {
		e, err := Object(rawEntry, "generation kind programId nodes", "generation kind")
		if err != nil {
			return nil, err
		}
		generation, err := registryInteger(e["generation"], h.initial, h.next-1)
		if err != nil || generation <= last || h.omitted != nil && generation >= *h.omitted {
			return nil, captureError()
		}
		last = generation
		entry := generationWitness{generation: generation}
		if json.Unmarshal(e["kind"], &entry.kind) != nil {
			return nil, captureError()
		}
		switch entry.kind {
		case "program":
			if len(e) != 3 || e["programId"] == nil {
				return nil, captureError()
			}
			if entry.programID, err = registryID(e["programId"]); err != nil {
				return nil, err
			}
		case "raw":
			if len(e) != 3 || e["nodes"] == nil {
				return nil, captureError()
			}
			nodes, err := lifecycleArray(e["nodes"], ActorRegistryMaxActors)
			if err != nil || len(nodes) == 0 {
				return nil, captureError()
			}
			rawCount += len(nodes)
			if rawCount > MaxGenerationHistoryRawNodes {
				return nil, captureError()
			}
			for index, rawNode := range nodes {
				required := "prototypeId parentIndex"
				if index == 0 {
					required = "prototypeId"
				}
				n, err := Object(rawNode, required, required)
				if err != nil {
					return nil, err
				}
				prototype, err := registryID(n["prototypeId"])
				if err != nil {
					return nil, err
				}
				parent := -1
				if index > 0 {
					value, err := registryInteger(n["parentIndex"], 0, uint64(len(nodes)-1))
					if err != nil || int(value) == index {
						return nil, captureError()
					}
					parent = int(value)
				}
				entry.nodes = append(entry.nodes, runtimeProgramNode{prototype: prototype, parent: parent})
			}
			for index := range entry.nodes {
				seen, depth := map[int]bool{}, 0
				for node := index; node >= 0; node = entry.nodes[node].parent {
					depth++
					if seen[node] || depth > ActorRegistryMaxDepth {
						return nil, captureError()
					}
					seen[node] = true
				}
			}
		default:
			return nil, captureError()
		}
		h.entries = append(h.entries, entry)
	}
	return h, nil
}

func generationActorID(generation uint64, index int) string {
	return "rt_" + strconv.FormatUint(generation, 36) + "_" + strconv.FormatInt(int64(index), 36)
}

func historySeedCollision(context *ActorRegistryContext, generation uint64, count int) bool {
	for index := 0; index < count; index++ {
		if _, exists := context.seed[generationActorID(generation, index)]; exists {
			return true
		}
	}
	return false
}

// validateGenerationHistory is the only Go semantic history validator. Both a
// restored Start and a capture result supply their already validated registry,
// program catalog and behavior instances. It never mutates any accepted state.
func validateGenerationHistory(raw json.RawMessage, registry *ActorRegistry, programs *runtimeProgramLibrary, instances runtimeInstances) error {
	h, err := parseGenerationHistory(raw)
	if err != nil {
		return err
	}
	if registry == nil || registry.context == nil || h.session != registry.context.session || h.levelID != registry.context.levelID || h.next != registry.snapshot.NextGeneration {
		return captureError()
	}
	known := make(map[uint64]generationWitness, len(h.entries))
	expected := h.initial
	for _, entry := range h.entries {
		if entry.kind == "program" {
			if programs == nil || programs.programs[entry.programID] == nil {
				return captureError()
			}
			entry.nodes = programs.programs[entry.programID].nodes
		}
		for _, node := range entry.nodes {
			if _, exists := registry.context.catalog[node.prototype]; !exists {
				return captureError()
			}
		}
		if historySeedCollision(registry.context, entry.generation, len(entry.nodes)) {
			return captureError()
		}
		// At most one reserved seed is needed per skipped generation. Bound the
		// hostile MAX-sized gap before iterating; never trust deleted seed state.
		if entry.generation < expected || entry.generation-expected > uint64(len(registry.context.seed)) {
			return captureError()
		}
		for generation := expected; generation < entry.generation; generation++ {
			if !historySeedCollision(registry.context, generation, len(entry.nodes)) {
				return captureError()
			}
		}
		expected = entry.generation + 1
		known[entry.generation] = entry
	}
	if h.omitted == nil && expected != h.next {
		return captureError()
	}
	// The first omitted allocation has no retained shape. Do not fabricate its
	// node count or reconstruct the deliberately unknown suffix.
	covered := func(generation uint64) bool {
		return generation >= h.initial && (h.omitted == nil || generation < *h.omitted)
	}
	for _, actor := range registry.actors {
		if actor.Generation == 0 || !covered(actor.Generation) {
			continue
		}
		entry, exists := known[actor.Generation]
		if !exists {
			return captureError()
		}
		index := -1
		for i := range entry.nodes {
			if actor.ID == generationActorID(actor.Generation, i) {
				index = i
				break
			}
		}
		if index < 0 || actor.PrototypeID != entry.nodes[index].prototype || index > 0 && actor.ParentID != generationActorID(actor.Generation, entry.nodes[index].parent) {
			return captureError()
		}
		instance, hasInstance := instances[generationActorID(actor.Generation, 0)]
		if entry.kind == "program" {
			if !hasInstance || instance.programID != entry.programID {
				return captureError()
			}
		} else if hasInstance {
			return captureError()
		}
	}
	for _, instance := range instances {
		if !covered(instance.root.Generation) {
			continue
		}
		entry, exists := known[instance.root.Generation]
		if !exists || entry.kind != "program" || entry.programID != instance.programID {
			return captureError()
		}
	}
	return nil
}
