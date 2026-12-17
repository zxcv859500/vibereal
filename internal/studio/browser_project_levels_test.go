package studioapp

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestBrowserProjectLevelRouteMutationsAndPortalRepair(t *testing.T) {
	_, request := newBrowserRecoveryTestServer(t)
	project := singleLevel(sample())
	if err := project.create(sample(), "서리 유적"); err != nil {
		t.Fatal(err)
	}
	sourceID, targetID := project.Levels[0].ID, project.Levels[1].ID
	project.Levels[0].Scene.Objects[1].Portal = &Portal{LevelID: targetID, ActorID: "exit"}
	project.StartLevelID = targetID
	project.ActiveLevelID = sourceID

	mutate := func(game GameProject, kind, levelID, name string) (GameProject, int, string) {
		t.Helper()
		response := request(http.MethodPost, "/api/project/levels", map[string]any{
			"game": game, "type": kind, "levelId": levelID, "name": name,
		})
		if response.Code != http.StatusOK {
			return GameProject{}, response.Code, response.Body.String()
		}
		var result struct {
			Game GameProject `json:"game"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode %s response: %v (%s)", kind, err, response.Body.String())
		}
		return result.Game, response.Code, ""
	}

	duplicated, status, body := mutate(project, "levelDuplicate", sourceID, "공중 정원")
	if status != http.StatusOK {
		t.Fatalf("duplicate level: %d %s", status, body)
	}
	if len(duplicated.Levels) != 3 || duplicated.ActiveLevelID == sourceID || duplicated.level(duplicated.ActiveLevelID).Scene.Name != "공중 정원" {
		t.Fatalf("duplicate did not create and activate the named level: %+v", duplicated)
	}
	duplicateID := duplicated.ActiveLevelID

	renamed, status, body := mutate(duplicated, "levelRename", duplicateID, "  바람 정원  ")
	if status != http.StatusOK || renamed.level(duplicateID).Scene.Name != "바람 정원" {
		t.Fatalf("rename level: %d %s; got %+v", status, body, renamed.level(duplicateID))
	}
	started, status, body := mutate(renamed, "levelStart", duplicateID, "")
	if status != http.StatusOK || started.StartLevelID != duplicateID {
		t.Fatalf("set starting level: %d %s; got %q", status, body, started.StartLevelID)
	}
	deletedTarget, status, body := mutate(started, "levelDelete", targetID, "")
	if status != http.StatusOK || len(deletedTarget.Levels) != 2 || deletedTarget.level(targetID) != nil {
		t.Fatalf("delete level: %d %s; levels=%d", status, body, len(deletedTarget.Levels))
	}
	if deletedTarget.StartLevelID != duplicateID || deletedTarget.ActiveLevelID != duplicateID || deletedTarget.Levels[0].Scene.Objects[1].Portal != nil {
		t.Fatalf("deletion did not preserve valid start/edit state and clear the incoming gate: %+v", deletedTarget)
	}
	if project.level(targetID) == nil || project.Levels[0].Scene.Objects[1].Portal == nil {
		t.Fatal("level mutation changed the caller's original project")
	}
	lastLevel, status, body := mutate(singleLevel(sample()), "levelDelete", "level-1", "")
	if status != http.StatusBadRequest || len(lastLevel.Levels) != 0 || body == "" {
		t.Fatalf("deleting the final level should fail transactionally: %d %s", status, body)
	}
	if _, status, body := mutate(project, "unsupported", sourceID, ""); status != http.StatusBadRequest || body == "" {
		t.Fatalf("unsupported level operation was accepted: %d %s", status, body)
	}
}
