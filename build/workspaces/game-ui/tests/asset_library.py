"""Exercise the portable project asset library through a built editor and real engine jobs."""

import argparse
import json
import subprocess
import tempfile
import unicodedata
from pathlib import Path

from native_pipe import Studio


def change(studio, command, **fields):
    studio.send(command, **fields)
    return studio.expect("state")["scene"]


def baked_collider(binary, scene, object_id):
    job = subprocess.run([str(binary), "--engine-job"], input=json.dumps({"version": 3, "type": "job", "id": "asset-mesh", "request": {"kind": "mesh", "scene": scene}}),
                         text=True, capture_output=True, timeout=40, check=True)
    response = json.loads(job.stdout)
    header = {key: response.get(key) for key in ("version", "type", "id", "error")}
    assert header["version"] == 3 and header["type"] == "jobResult" and header["id"] == "asset-mesh", header
    assert "error" not in response, response
    return next(c for c in response["result"]["colliders"] if c["id"] == object_id)


def asset_project(binary, base):
    work = base / "author"
    work.mkdir()
    path = base / unicodedata.normalize("NFD", "다리.obj")
    tri = "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
    project = base / "섬.vibereal.json"
    studio = Studio(binary, work)
    try:
        original = change(studio, "ready")
        assert original["version"] == 1
        path.write_text("v 0 0 0\nf 1 2 3\n")
        studio.send("assetImport", path=str(path))
        studio.expect("notice", lambda e: "OBJ" in e["message"] or "정점" in e["message"])
        assert change(studio, "ready") == original
        path.write_text(tri)
        first = change(studio, "assetImport", path=str(path))
        assert first["version"] == 2
        assert first["objects"] == original["objects"]
        a = first["assets"][0]
        assert a["name"] == "다리" and a["model"]["indices"] == [0, 1, 2]
        aid = a["id"]
        # A second import of the same filename is independently manageable.
        path.write_text(tri + "v 0 0 1\nf 1 2 4\n")
        second = change(studio, "assetImport", path=str(path))
        b = second["assets"][1]
        assert b["id"] != aid and b["name"] == "다리 2"
        change(studio, "assetPlace", assetId=aid)
        placed = change(studio, "assetPlace", assetId=aid)
        one, two = placed["objects"][-2:]
        assert one["id"] != two["id"] and (one["x"], one["z"]) != (two["x"], two["z"])
        assert all(o["assetId"] == aid and "model" not in o for o in (one, two))
        def triangles(m):
            parts = {p["id"]: len(p["vertices"]) for p in m["parts"]}
            return parts.get(one["id"]) == 96 and parts.get(two["id"]) == 96
        studio.expect("mesh", triangles, timeout=45)
        studio.send("assetRename", assetId=aid, name=" ")
        studio.expect("notice", lambda e: "이름" in e["message"])
        renamed = change(studio, "assetRename", assetId=aid, name=unicodedata.normalize("NFD", "서쪽 다리"))
        assert renamed["objects"] == placed["objects"] and renamed["assets"][0]["name"] == "서쪽 다리"
        planned = change(studio, "plan", prompt="서쪽 다리 2개 배치해 줘")
        assert len(planned["objects"]) == len(renamed["objects"]) + 2
        assert all(o["assetId"] == aid for o in planned["objects"][-2:])
        assert change(studio, "undo") == renamed
        body = {"kind": "dynamic", "shape": "box", "mass": 1, "friction": 0.3, "bounce": 0.2}
        body_scene = change(studio, "update", object=dict(one, body=body))
        collider_before = baked_collider(binary, body_scene, one["id"])
        replacement = base / "새 모델.obj"
        replacement.write_text("v 0 0 0\nf 1 2 3\n")
        studio.send("assetReimport", assetId=aid, path=str(replacement))
        studio.expect("notice", lambda e: "OBJ" in e["message"] or "정점" in e["message"])
        assert change(studio, "ready") == body_scene
        replacement.write_text(tri + "v 0 0 1\nf 1 2 4\n")
        revised = change(studio, "assetReimport", assetId=aid, path=str(replacement))
        assert revised["objects"] == body_scene["objects"] and revised["assets"][1] == b
        asset = revised["assets"][0]
        assert asset["id"] == aid and asset["name"] == "서쪽 다리" and asset["model"]["name"] == "새 모델.obj"
        def revised_mesh(m):
            parts = {p["id"]: len(p["vertices"]) for p in m["parts"]}
            return parts.get(one["id"]) == 192 and parts.get(two["id"]) == 192
        studio.expect("mesh", revised_mesh, timeout=45)
        collider_after = baked_collider(binary, revised, one["id"])
        assert collider_after["half"][2] > collider_before["half"][2]
        assert change(studio, "undo") == body_scene
        studio.expect("mesh", triangles, timeout=45)
        assert change(studio, "undo") == renamed
        edited = dict(one)
        edited.pop("assetId")
        edited["y"] = 2
        updated = change(studio, "update", object=edited)
        assert updated["objects"][-2]["assetId"] == aid
        detached = change(studio, "assetDelete", assetId=aid)
        assert detached["assets"] == [b]
        assert all("assetId" not in o and o["model"] == a["model"] for o in detached["objects"][-2:])
        assert change(studio, "undo") == updated
        assert change(studio, "redo") == detached
        assert change(studio, "undo") == updated
        reset = change(studio, "resetModel", selection=one["id"])
        assert "assetId" not in reset["objects"][-2] and "model" not in reset["objects"][-2]
        assert change(studio, "undo") == updated
        replaced = change(studio, "obj", selection=one["id"], path=str(path))
        assert replaced["objects"][-2]["model"] == b["model"] and "assetId" not in replaced["objects"][-2]
        assert replaced["objects"][-1]["assetId"] == aid
        replacement.write_text(tri + "v 0 0 1\nf 1 2 4\nf 1 3 4\n")
        reread = change(studio, "assetReimport", assetId=aid, path=str(replacement))
        assert reread["objects"] == replaced["objects"]
        def detached_mesh(m):
            parts = {p["id"]: len(p["vertices"]) for p in m["parts"]}
            return parts.get(one["id"]) == 192 and parts.get(two["id"]) == 288
        studio.expect("mesh", detached_mesh, timeout=45)
        assert change(studio, "undo") == replaced
        assert change(studio, "undo") == updated
        studio.send("save", path=str(project))
        studio.expect("notice", lambda e: "저장" in e["message"])
        assert json.loads(project.read_text()) == updated
        path.unlink()
    finally:
        studio.close()

    restored = Studio(binary, work)
    try:
        assert change(restored, "ready") == updated
    finally:
        restored.close()

    portable_dir = base / "other computer"
    portable_dir.mkdir()
    portable = Studio(binary, portable_dir)
    try:
        change(portable, "ready")
        assert change(portable, "open", path=str(project)) == updated
        # Accept an asset project written by an interim v1 build and upgrade its
        # portable representation, so an older editor cannot discard the library.
        interim = base / "interim.json"
        interim.write_text(json.dumps(dict(updated, version=1)))
        assert change(portable, "open", path=str(interim)) == updated
        interim.write_text(json.dumps(dict(updated, version=45)))
        portable.send("open", path=str(interim))
        portable.expect("notice", lambda e: "형식" in e["message"] or "버전" in e["message"])
        assert change(portable, "ready") == updated
        portable.expect("mesh", triangles, timeout=45)
        portable.send("play")
        portable.expect("frame", timeout=20)
        portable.send("assetDelete", assetId=aid)
        portable.expect("notice", lambda e: "플레이" in e["message"])
        assert change(portable, "stop") == updated
        exported = base / "섬.html"
        portable.send("export", path=str(exported))
        portable.expect("notice", lambda e: "내보" in e["message"])
        payload = exported.read_text().rsplit("<script>\nconst scene=", 1)[1]
        game, _ = json.JSONDecoder().raw_decode(payload)
        assert game["assets"] == [updated["assets"][0]] and game["objects"] == updated["objects"]
    finally:
        portable.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="vibereal-project-assets-") as tmp:
        asset_project(args.binary.resolve(strict=True), Path(tmp))
    print("PASS project asset import, placement, geometry, library management, undo, portable reopen, play and export")
