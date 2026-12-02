"""Exercise a game project, shared assets and live portal travel with the desktop host."""
import argparse
import json
import math
import tempfile
from pathlib import Path

from native_pipe import Studio


def state(ui, op, **fields):
    ui.send(op, **fields)
    return ui.expect("state")


def actor(i, kind, x=0, z=0):
    return {"id": i, "type": kind, "name": i, "x": x, "y": 0, "z": z, "scale": 1}


def check(binary, base):
    data = base / "author"
    data.mkdir()
    project = base / "journey.vibereal.json"
    old = base / "old.json"
    old_scene = {"version": 1, "name": "마을", "theme": "grove", "goal": 1, "speed": 6,
                 "objects": [actor("player", "player"), actor("gem", "crystal"), actor("door", "gate")]}
    old.write_text(json.dumps(old_scene))
    model = base / "garden.obj"
    model.write_text("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n")
    ui = Studio(binary, data)
    try:
        state(ui, "ready")
        initial = state(ui, "open", path=str(old))
        village = initial["activeLevelId"]
        assert initial["scene"] == old_scene and initial["projectName"] == old_scene["name"]
        state(ui, "projectRename", name="관문 여행")
        cave = state(ui, "levelDuplicate", levelId=village)["activeLevelId"]
        state(ui, "levelRename", levelId=cave, name="동굴")
        temp = state(ui, "levelCreate", template="dusk", name="임시 레벨")
        assert len(temp["levels"]) == 3 and temp["scene"]["theme"] == "dusk"
        state(ui, "levelDelete", levelId=temp["activeLevelId"])
        authored = state(ui, "plan", prompt="서리 유적 레벨 만들기")
        ruins = authored["activeLevelId"]
        assert authored["scene"]["name"] == "서리 유적" and authored["scene"]["theme"] == "grove"
        ui.send("plan", prompt="서리 유적 레벨 만들기")
        ui.expect("notice", lambda n: "겹칩니다" in n["message"])
        assert state(ui, "plan", prompt="서리 유적을 시작 레벨로 지정")["startLevelId"] == ruins
        assert state(ui, "plan", prompt="마을 레벨 열기")["activeLevelId"] == village
        linked = state(ui, "plan", prompt="서리 유적 레벨로 포탈 연결", selection="door")
        assert linked["scene"]["objects"][2]["portal"]["levelId"] == ruins
        cleared = state(ui, "plan", prompt="포탈 연결 해제", selection="door")
        assert "portal" not in cleared["scene"]["objects"][2]
        state(ui, "levelDelete", levelId=ruins)
        state(ui, "levelSelect", levelId=village)
        shared = state(ui, "assetImport", path=str(model))["scene"]["assets"][0]
        placed1 = state(ui, "assetPlace", assetId=shared["id"])["scene"]["objects"][-1]
        state(ui, "update", object=dict(placed1, x=-4))
        state(ui, "portalSet", selection="door", targetLevelId=cave, targetActorId="door")
        active = state(ui, "levelSelect", levelId=cave)
        assert active["scene"]["assets"] == [shared]
        placed2 = state(ui, "assetPlace", assetId=shared["id"])["scene"]["objects"][-1]
        state(ui, "update", object=dict(placed2, x=-5))
        state(ui, "update", object=actor("door", "gate", x=3))
        state(ui, "portalSet", selection="door", targetLevelId=village)
        active = state(ui, "assetRename", assetId=shared["id"], name="공용 의자")
        assert active["assetUsage"][shared["id"]] == 2
        model.write_text(model.read_text()+"v 0 0 1\nf 1 2 4\n")
        state(ui, "assetReimport", assetId=shared["id"], path=str(model))
        state(ui, "assetDelete", assetId=shared["id"])
        at_village = state(ui, "levelSelect", levelId=village)
        assert not at_village["scene"].get("assets")
        assert at_village["scene"]["objects"][-1]["model"]["indices"] == [0, 1, 2, 0, 1, 3]
        restored = state(ui, "undo")
        assert restored["assetUsage"][shared["id"]] == 2
        gone = state(ui, "levelDelete", levelId=cave)
        assert not next(o for o in gone["scene"]["objects"] if o["id"]=="door").get("portal")
        state(ui, "undo")
        state(ui, "levelSelect", levelId=cave)
        selected = state(ui, "levelStart", levelId=village)
        assert selected["startLevelId"] == village and selected["editLevelId"] == cave
        ui.send("save", path=str(project))
        ui.expect("notice", lambda n: "저장" in n["message"])
        doc = json.loads(project.read_text())
        assert doc["version"] == 3 and len(doc["assets"]) == 1 and len(doc["levels"]) == 2
        assert all("assets" not in l["scene"] for l in doc["levels"])
        assert doc["name"] == "관문 여행" and doc["assets"][0]["name"] == "공용 의자"
    finally:
        ui.close()

    other = base / "fresh"
    other.mkdir()
    model.unlink()
    ui = Studio(binary, other)
    try:
        state(ui,"ready")
        restored = state(ui,"open",path=str(project))
        assert restored["editLevelId"] == cave and restored["projectName"]=="관문 여행"
        # Enter the game from its configured start while the author is editing the second level.
        ui.send("playGame")
        ui.expect("state", lambda s:s["playing"] and s["activeLevelId"]==village)
        ui.expect("state", lambda s:s["playing"] and s["activeLevelId"]==cave,timeout=20)
        for _ in range(5):
            frame=ui.expect("frame")["frame"]
            assert frame["status"]["mode"]=="play"
            x, _, z = next(p["p"] for p in frame["poses"] if p["id"]=="player")
            assert abs(x-3)<.02 and abs(z)<.02, (x,z)
        ui.send("input", keys=["KeyD"],jump=0)
        def outside(f):
            x,_,z=next(p["p"] for p in f["frame"]["poses"] if p["id"]=="player")
            return math.hypot(x-3,z)>1.5
        ui.expect("frame",outside)
        ui.send("input", keys=["KeyA"],jump=0)
        returned=ui.expect("state",lambda s:s["playing"] and s["activeLevelId"]==village,timeout=20)
        assert returned["editLevelId"] == cave
        ui.send("input",keys=[],jump=0)
        first=ui.expect("frame")["frame"]
        assert "gem" in first["hidden"] and first["status"]["collected"]==1
        # Saving while visiting must always persist authored transforms, links and editing level.
        during=base/'playing.json'
        ui.send("save",path=str(during)); ui.expect("notice",lambda n:"저장" in n["message"])
        assert json.loads(during.read_text())==doc
        after=state(ui,"stop")
        assert not after["playing"] and after["activeLevelId"]==cave
        assert after["scene"]["objects"][0]["x"]==0
        # Ordinary Play previews the active editor level, independent of game start.
        ui.send("play"); ui.expect("state",lambda s:s["playing"] and s["activeLevelId"]==cave)
        assert next(p["p"] for p in ui.expect("frame")["frame"]["poses"] if p["id"]=="player")==[0,0,0]
        state(ui,"stop")
        html=base/"game.html";ui.send("export",path=str(html));ui.expect("notice",lambda n:"내보" in n["message"])
        assert all(value in html.read_text() for value in [village,cave,'공용 의자','관문 여행'])
    finally:
        ui.close()


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary",type=Path)
    args=parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="vibereal-level-game-") as tmp:
        check(args.binary.resolve(strict=True),Path(tmp))
    print("PASS project hierarchy, shared assets, delete/undo, portable save, two-way portal travel, no arrival bounce, progress and editor restoration")
