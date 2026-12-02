package studioapp

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestProjectPortalValidationAndRepair(t *testing.T) {
	project := singleLevel(sample())
	if err := project.create(sample(), "서리 유적"); err != nil {
		t.Fatal(err)
	}
	src, dst := project.Levels[0].ID, project.Levels[1].ID
	project.Levels[0].Scene.Objects[1].Portal = &Portal{LevelID: dst, ActorID: "exit"}
	for name, breakProject := range map[string]func(*GameProject){
		"duplicate ID":          func(p *GameProject) { p.Levels[1].ID = src },
		"missing start":         func(p *GameProject) { p.StartLevelID = "missing" },
		"unknown destination":   func(p *GameProject) { p.Levels[0].Scene.Objects[1].Portal = &Portal{LevelID: "missing"} },
		"invalid arrival actor": func(p *GameProject) { p.Levels[0].Scene.Objects[1].Portal = &Portal{dst, "player"} },
		"same level":            func(p *GameProject) { p.Levels[0].Scene.Objects[1].Portal = &Portal{LevelID: src} },
		"player as portal":      func(p *GameProject) { p.Levels[0].Scene.Objects[0].Portal = &Portal{LevelID: dst} },
		"nested library":        func(p *GameProject) { p.Levels[1].Scene.addAsset(triangleAsset()) },
	} {
		t.Run(name, func(t *testing.T) {
			broken := project.editable()
			breakProject(&broken)
			raw, err := json.Marshal(broken)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parseProject(raw); err == nil {
				t.Fatal("accepted invalid game")
			}
		})
	}
	edited := project.editable()
	edited.Levels[1].Scene.Objects[1].ID = "replacement"
	edited.repairDestinations()
	if portal := edited.Levels[0].Scene.Objects[1].Portal; portal == nil || portal.LevelID != dst || portal.ActorID != "" {
		t.Fatal("removing only the arrival gate must leave a route to player spawn", portal)
	}
	if _, err := edited.editLevel(desktopInput{Type: "levelDelete", LevelID: dst}); err != nil || edited.Levels[0].Scene.Objects[1].Portal != nil {
		t.Fatal("deleting the destination must reset the source gate", err)
	}
	if err := edited.validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := edited.editLevel(desktopInput{Type: "levelDelete", LevelID: src}); err == nil {
		t.Fatal("the last level cannot be deleted")
	}
	if original := project.Levels[0].Scene.Objects[1].Portal; original == nil || original.ActorID != "exit" {
		t.Fatal("transaction changed the previous document")
	}
}

func TestProjectConsoleLevelCommands(t *testing.T) {
	game := singleLevel(sample())
	if err := game.create(sample(), "서리 유적"); err != nil {
		t.Fatal(err)
	}
	for prompt, kind := range map[string]string{
		"공중 정원 레벨 만들기": "levelCreate", "서리 유적 레벨 열기": "levelSelect",
		"서리 유적을 시작 레벨로 지정": "levelStart", "테스트 섬을 시작 레벨로 지정": "levelStart",
		"서리 유적 레벨로 포탈 연결": "portalSet", "포탈 연결 해제": "portalClear",
	} {
		cmd, matched, err := game.levelCommand(norm.NFD.String(prompt), "exit")
		if err != nil || !matched || cmd.Type != kind {
			t.Fatalf("command %q: %+v, %v", prompt, cmd, err)
		}
	}
	for _, prompt := range []string{"수정 2개 추가", "레벨에 나무 4개 추가", "이 동굴을 더 어둡게", "새 게임 만들어 줘"} {
		if _, matched, _ := game.levelCommand(prompt, ""); matched {
			t.Fatalf("diverted ordinary scene prompt %q", prompt)
		}
	}
	game.Levels[0].Scene.Name = "서리 유적"
	for _, prompt := range []string{"서리 유적 레벨 만들기", "서리 유적 레벨 열기", "서리 유적 레벨로 포탈 연결", "서리 유적을 시작 레벨로 지정"} {
		if _, matched, err := game.levelCommand(prompt, "exit"); !matched || err == nil || !strings.Contains(err.Error(), "겹칩니다") {
			t.Fatalf("ambiguous level name accepted: %q", prompt)
		}
	}
	if _, matched, err := game.levelCommand("없는 세계 레벨 열기", ""); !matched || err == nil {
		t.Fatal("missing destination accepted")
	}
}
