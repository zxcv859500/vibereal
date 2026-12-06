package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func TestRuntimeSeedPreservesPlaybackMetadataOutsideStrictAuthoringScene(t *testing.T) {
	scene := sample()
	scene.Version = 4
	raw, _ := json.Marshal(scene)
	var source map[string]json.RawMessage
	_ = json.Unmarshal(raw, &source)
	state := json.RawMessage(`{"registry":{"session":"game","levelId":"room","revision":0,"nextGeneration":1,"actors":[{"id":"player","prototypeId":"prototype_0","generation":0,"active":true},{"id":"exit","prototypeId":"prototype_1","generation":0,"active":true}]},"placements":[{"id":"player","position":[0,0,0],"rotation":[0,0,0],"scale":1,"scale3":[1,1,1]},{"id":"exit","position":[0,0,-3],"rotation":[0,0,0],"scale":1,"scale3":[1,1,1]}],"camera":{"controller":{"session":"game","levelId":"room","actorId":"player","generation":0},"focus":[0,0,0]},"collected":0}`)
	source["arrivalGateId"] = json.RawMessage(`"exit"`)
	source["gameState"] = json.RawMessage(`{}`)
	source["visit"], _ = json.Marshal(fields{"hidden": []string{}, "remaining": nil, "lifecycle": state})
	input, _ := json.Marshal(source)
	before := bytes.Clone(input)
	v, err := seedRuntimeVisit(input, json.RawMessage(`[]`), "game", "room")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(input, before) || !bytes.Equal(v.restored, state) {
		t.Fatal("source or saved lifecycle changed")
	}
	var playback map[string]json.RawMessage
	_ = json.Unmarshal(v.scene, &playback)
	if string(playback["arrivalGateId"]) != `"exit"` || string(playback["gameState"]) != `{}` {
		t.Fatal("host metadata dropped")
	}
	if bytes.Contains(playback["visit"], []byte(`"lifecycle"`)) {
		t.Fatal("lifecycle leaked into authoring visit validation")
	}
	if err := validatePlaybackContext(v.scene, v.library); err != nil {
		t.Fatal(err)
	}
	// Synthetic triangle data checks catalog ownership and Start binding only;
	// real worker geometry is covered by native_runtime_render.py.
	key := "shared"
	triangle := base64.StdEncoding.EncodeToString(make([]byte, 72))
	mesh := runtimeMeshResult{EnvironmentMeshKey: "env", Parts: []enginewire.RuntimePart{{ID: "env", Vertices: triangle}, {ID: key, Vertices: triangle}}, PrototypeMeshes: []enginewire.RuntimePrototypeMesh{{PrototypeID: "prototype_0", MeshKey: &key}, {PrototypeID: "prototype_1", MeshKey: &key}}}
	prepare, err := v.installMesh(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	if prepare.VisitEpoch != v.epoch || len(v.context) == 0 {
		t.Fatal("catalog not bound to start")
	}
	committed := bytes.Clone(v.context)
	mesh.PrototypeMeshes[0].PrototypeID = "missing"
	if _, err := v.installMesh(&mesh); err == nil || !bytes.Equal(committed, v.context) {
		t.Fatal("failed prepare overwrote accepted Start")
	}
	source["futureAuthoringField"] = json.RawMessage(`true`)
	unknown, _ := json.Marshal(source)
	if _, err := seedRuntimeVisit(unknown, json.RawMessage(`[]`), "game", "room"); err == nil {
		t.Fatal("unknown authored field bypassed strict Scene validation")
	}
}

func TestRuntimeACKRejectsPublishedFailureAndIgnoresObsoleteOrDuplicateSuccess(t *testing.T) {
	for _, pending := range []bool{false, true} {
		d := desktop{runtimeVisit: &desktopRuntimeVisit{epoch: "current", revision: 7}}
		if pending {
			d.runtimeVisit.ackDeadline = time.Now().Add(time.Second)
		}
		if err := d.runtimePrepared(desktopInput{VisitEpoch: "old", ResourceRevision: 99, OK: false}); err != nil {
			t.Fatal("obsolete epoch affected current visit")
		}
		if err := d.runtimePrepared(desktopInput{VisitEpoch: "current", ResourceRevision: 6, OK: false}); err != nil {
			t.Fatal("obsolete catalog affected current visit")
		}
		if err := d.runtimePrepared(desktopInput{VisitEpoch: "current", ResourceRevision: 7, OK: false, Message: "GPU failed"}); err == nil {
			t.Fatal("matching GPU failure ignored")
		}
		if !pending {
			if err := d.runtimePrepared(desktopInput{VisitEpoch: "current", ResourceRevision: 7, OK: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
}
