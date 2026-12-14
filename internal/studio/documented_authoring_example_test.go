package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

func documentedJSONSnippet(t *testing.T, document, name string, target any) {
	t.Helper()
	pattern := regexp.MustCompile(`(?s)<!-- snippet: ` + regexp.QuoteMeta(name) + `:start -->\s*\x60\x60\x60json\s*(.*?)\s*\x60\x60\x60\s*<!-- snippet: ` + regexp.QuoteMeta(name) + `:end -->`)
	match := pattern.FindStringSubmatch(document)
	if len(match) != 2 {
		t.Fatalf("documented %s JSON snippet was not found", name)
	}
	if err := json.Unmarshal([]byte(match[1]), target); err != nil {
		t.Fatalf("decode documented %s JSON snippet: %v", name, err)
	}
}

func TestDocumentedAuthoringExampleAppliesOfflineAIValuePatchAndRoundTrips(t *testing.T) {
	projectJSON, err := os.ReadFile("../../examples/Authoring-Contracts.vibereal.json")
	if err != nil {
		t.Fatal("read documented project fixture:", err)
	}
	project, err := parseProject(projectJSON)
	if err != nil {
		t.Fatal("parse documented project fixture:", err)
	}
	documentBytes, err := os.ReadFile("../../docs/AUTHORING-EXAMPLES.ko.md")
	if err != nil {
		t.Fatal("read authoring guide:", err)
	}
	document := string(documentBytes)
	var patch Patch
	documentedJSONSnippet(t, document, "ai-patch", &patch)
	if len(patch.ComponentEdits) != 1 || patch.ComponentEdits[0].ID != "hero" {
		t.Fatalf("documented AI patch target changed: %#v", patch.ComponentEdits)
	}
	definitionsBefore, err := json.Marshal(project.ComponentTypes)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := applyPatchAuthoring(project.Levels[0].Scene, patch, project.ProjectFunctions, project.authoringContext())
	if err != nil {
		t.Fatal("apply the documented offline AI patch:", err)
	}
	hero := findObject(plan.Scene.Objects, "hero")
	if hero == nil || hero.Components == nil {
		t.Fatal("documented custom component disappeared")
	}
	var got struct {
		Health int      `json:"health"`
		Tags   []string `json:"tags"`
	}
	if err := json.Unmarshal(hero.Components.Custom["vitals"], &got); err != nil {
		t.Fatal("decode updated custom data:", err)
	}
	if got.Health != 75 || !bytes.Equal(documentedMustJSON(t, got.Tags), []byte(`["field","potion"]`)) {
		t.Fatalf("documented values were not applied: %#v", got)
	}
	definitionsAfter, err := json.Marshal(project.ComponentTypes)
	if err != nil || !bytes.Equal(definitionsBefore, definitionsAfter) {
		t.Fatalf("AI value patch changed the component type contract: %s != %s (%v)", definitionsBefore, definitionsAfter, err)
	}

	candidate := project.editable()
	candidate.Levels[0].Scene = plan.Scene
	if err := candidate.validate(); err != nil {
		t.Fatal("validate complete edited project:", err)
	}
	encoded, err := json.Marshal(candidate)
	if err != nil {
		t.Fatal("save edited project:", err)
	}
	reopened, err := parseProject(encoded)
	if err != nil {
		t.Fatal("reopen edited project:", err)
	}
	reopenedHero := findObject(reopened.Levels[0].Scene.Objects, "hero")
	if reopenedHero == nil || reopenedHero.Components == nil {
		t.Fatal("custom component did not survive project reopen")
	}
	var reopenedValue struct {
		Health int      `json:"health"`
		Tags   []string `json:"tags"`
	}
	if err := json.Unmarshal(reopenedHero.Components.Custom["vitals"], &reopenedValue); err != nil || reopenedValue.Health != 75 || !bytes.Equal(documentedMustJSON(t, reopenedValue.Tags), []byte(`["field","potion"]`)) {
		t.Fatalf("custom data did not survive project reopen: %#v", reopenedHero.Components)
	}

	patch.ComponentEdits[0].Components[0] = json.RawMessage(`{"type":"custom","values":{"undeclared":{"health":1,"tags":[]}}}`)
	if _, err := applyPatchAuthoring(project.Levels[0].Scene, patch, project.ProjectFunctions, project.authoringContext()); err == nil {
		t.Fatal("AI patch accepted a type that is absent from the project registry")
	}
}

func findObject(objects []Object, id string) *Object {
	for i := range objects {
		if objects[i].ID == id {
			return &objects[i]
		}
	}
	return nil
}

func documentedMustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
