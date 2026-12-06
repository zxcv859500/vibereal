(() => {
  "use strict";

  const maxChanges = 40;
  const themeNames = {grove: "숲", dusk: "황혼", frost: "설원"};
  const modeNames = {collect: "수집", race: "시간제 레이스", survive: "생존", custom: "사용자 정의"};
  const objectNames = {player: "플레이어", crystal: "수정", tree: "나무", rock: "바위", gate: "관문", platform: "발판", hazard: "위험 지대", lamp: "등불", entity: "엔티티"};
  const same = (a, b) => {
    if (a === b) return true;
    if (a == null || b == null || typeof a !== "object" || typeof b !== "object") return false;
    if (Array.isArray(a) !== Array.isArray(b)) return false;
    if (Array.isArray(a)) return a.length === b.length && a.every((value, index) => same(value, b[index]));
    const keys = Object.keys(a);
    return keys.length === Object.keys(b).length && keys.every((key) => Object.hasOwn(b, key) && same(a[key], b[key]));
  };
  const label = (value, map = null) => {
    if (value == null || value === "") return "없음";
    return map?.[value] || String(value);
  };
  const brief = (value) => {
    if (value == null || value === "") return "없음";
    if (typeof value === "string") return value.length > 140 ? value.slice(0, 137) + "…" : value;
    if (typeof value === "number" || typeof value === "boolean") return String(value);
    const encoded = JSON.stringify(value);
    return encoded.length > 140 ? encoded.slice(0, 137) + "…" : encoded;
  };
  const displayName = (object) => brief(object?.name || object?.id || "이름 없는 오브젝트");
  const position = (object) => [object?.x ?? 0, object?.y ?? 0, object?.z ?? 0].map(brief).join(", ");
  const modelSummary = (model) => {
    if (!model) return "없음";
    const vertices = Array.isArray(model.vertices) ? Math.floor(model.vertices.length / 3) : 0;
    const faces = Array.isArray(model.indices) ? Math.floor(model.indices.length / 3) : 0;
    return `${brief(model.name || "이름 없는 모델")} · 정점 ${vertices}개 · 면 ${faces}개`;
  };
  const logicCounts = (logic) => {
    if (!logic) return "행동 없음";
    const count = (key) => Array.isArray(logic[key]) ? logic[key].length : 0;
    return `변수 ${count("variables")} · 규칙 ${count("rules")} · 함수 ${count("functions")} · 신호 ${count("signals")}`;
  };

  function diff(before, after) {
    const changes = [];
    let omitted = 0;
    const add = (group, name, oldValue, newValue) => {
      if (changes.length < maxChanges) changes.push({group, name, before: oldValue, after: newValue});
      else omitted++;
    };
    const scalar = (key, name, format = brief) => {
      if (!same(before?.[key], after?.[key])) add("장면", name, format(before?.[key]), format(after?.[key]));
    };

    scalar("name", "장면 이름");
    scalar("theme", "테마", (value) => label(value, themeNames));
    scalar("goal", "수집 목표", (value) => value == null ? "없음" : `${value}개`);
    scalar("speed", "이동 속도");
    if (!same(before?.rules?.mode, after?.rules?.mode)) add("장면", "게임 규칙", label(before?.rules?.mode, modeNames), label(after?.rules?.mode, modeNames));
    if (!same(before?.rules?.seconds, after?.rules?.seconds)) add("장면", "제한 시간", before?.rules?.seconds == null ? "없음" : `${before.rules.seconds}초`, after?.rules?.seconds == null ? "없음" : `${after.rules.seconds}초`);
    if (!same(before?.physics?.gravity, after?.physics?.gravity)) add("장면", "중력", brief(before?.physics?.gravity), brief(after?.physics?.gravity));

    const oldObjects = new Map((before?.objects || []).map((object) => [object.id, object]));
    const newObjects = new Map((after?.objects || []).map((object) => [object.id, object]));
    for (const object of after?.objects || []) {
      const old = oldObjects.get(object.id);
      if (!old) {
        const kind = label(object.type, objectNames);
        add("오브젝트", `추가 · ${displayName(object)} (${object.id})`, "없음", `${kind} · 위치 ${position(object)}`);
        continue;
      }
      const name = displayName(object);
      if (old.name !== object.name) add("오브젝트", `${name} · 이름`, label(old.name), label(object.name));
      if (old.type !== object.type) add("오브젝트", `${name} · 종류`, label(old.type, objectNames), label(object.type, objectNames));
      if (position(old) !== position(object)) add("오브젝트", `${name} · 위치`, position(old), position(object));
      if ((old.scale ?? 1) !== (object.scale ?? 1)) add("오브젝트", `${name} · 크기`, brief(old.scale ?? 1), brief(object.scale ?? 1));
      if (!same(old.rotation, object.rotation) || !same(old.scale3, object.scale3) || old.parentId !== object.parentId) {
        const transform = (item) => `회전 ${brief(item.rotation || [0, 0, 0])} · 축 배율 ${brief(item.scale3 || [1, 1, 1])} · 부모 ${label(item.parentId)}`;
        add("오브젝트", `${name} · 변환`, transform(old), transform(object));
      }
      if (old.color !== object.color) add("오브젝트", `${name} · 색상`, label(old.color), label(object.color));
      if (old.assetId !== object.assetId || old.model?.name !== object.model?.name) {
        add("오브젝트", `${name} · 모델 참조`, label(old.assetId || old.model?.name), label(object.assetId || object.model?.name));
      }
      if (!same(old.model, object.model)) add("오브젝트", `${name} · 모델 메시`, modelSummary(old.model), modelSummary(object.model));
      if (!same(old.components, object.components)) diffValues("오브젝트", `${name} · 구성`, old.components, object.components, add);
      if (!same(old.body, object.body)) diffValues("오브젝트", `${name} · 강체`, old.body, object.body, add);
      if (!same(old.portal, object.portal)) diffValues("오브젝트", `${name} · 포탈 연결`, old.portal, object.portal, add);
    }
    for (const object of before?.objects || []) {
      if (!newObjects.has(object.id)) add("오브젝트", `삭제 · ${displayName(object)} (${object.id})`, `${label(object.type, objectNames)} · 위치 ${position(object)}`, "없음");
    }

    if (!same(before?.assets, after?.assets)) {
      const oldAssets = new Map((before?.assets || []).map((asset) => [asset.id, asset]));
      const newAssets = new Map((after?.assets || []).map((asset) => [asset.id, asset]));
      for (const asset of after?.assets || []) {
        const old = oldAssets.get(asset.id);
        if (!old) add("에셋", `추가 · ${displayName(asset)} (${brief(asset.id)})`, "없음", `${label(asset.name)} · ${modelSummary(asset.model)}`);
        else if (old.name !== asset.name || !same(old.model, asset.model)) add("에셋", `${displayName(asset)} · 이름/모델`, `${label(old.name)} · ${modelSummary(old.model)}`, `${label(asset.name)} · ${modelSummary(asset.model)}`);
      }
      for (const asset of before?.assets || []) if (!newAssets.has(asset.id)) add("에셋", `삭제 · ${displayName(asset)} (${brief(asset.id)})`, `${label(asset.name)} · ${modelSummary(asset.model)}`, "없음");
    }

    if (!same(before?.logic, after?.logic)) {
      add("행동", "변수·규칙·함수 구성", logicCounts(before?.logic), logicCounts(after?.logic));
      diffLogic(before?.logic, after?.logic, "행동", add);
    }

    if (omitted) changes.push({group: "기타", name: "나머지 변경", before: "", after: `${omitted}개 변경은 이 미리보기에서 접었습니다.`});
    return changes;
  }

  function diffValues(group, prefix, before, after, add) {
    const walk = (path, a, b, depth) => {
      if (same(a, b)) return;
      if (a == null && b && typeof b === "object" && !Array.isArray(b)) {
        for (const key of Object.keys(b)) walk(path ? `${path}.${key}` : key, undefined, b[key], depth + 1);
        return;
      }
      if (b == null && a && typeof a === "object" && !Array.isArray(a)) {
        for (const key of Object.keys(a)) walk(path ? `${path}.${key}` : key, a[key], undefined, depth + 1);
        return;
      }
      if (a == null && Array.isArray(b)) a = [];
      if (b == null && Array.isArray(a)) b = [];
      if (depth >= 7 || a == null || b == null || typeof a !== "object" || typeof b !== "object") {
        add(group, path.replaceAll(".", " · "), brief(a), brief(b));
        return;
      }
      if (Array.isArray(a) && Array.isArray(b)) {
        const keyed = [...a, ...b].every((item) => item && typeof item === "object" && typeof item.id === "string");
        if (keyed) {
          const old = new Map(a.map((item) => [item.id, item]));
          const next = new Map(b.map((item) => [item.id, item]));
          for (const item of b) {
            const previous = old.get(item.id);
            if (previous) walk(`${path}[${item.id}]`, previous, item, depth + 1);
            else add(group, `${path}[${brief(item.id)}]`, "없음", brief(item));
          }
          for (const item of a) if (!next.has(item.id)) add(group, `${path}[${item.id}]`, brief(item), "삭제");
          const oldCommon = a.filter((item) => next.has(item.id)).map((item) => item.id);
          const newCommon = b.filter((item) => old.has(item.id)).map((item) => item.id);
          if (!same(oldCommon, newCommon)) add(group, `${path} · 순서`, oldCommon.join(", ") || "없음", newCommon.join(", ") || "없음");
          return;
        }
        if (a.length !== b.length) add(group, `${path} · 개수`, `${a.length}개`, `${b.length}개`);
        for (let i = 0; i < Math.min(a.length, b.length); i++) walk(`${path}[${i}]`, a[i], b[i], depth + 1);
        return;
      }
      if (Array.isArray(a) || Array.isArray(b)) {
        add(group, path.replaceAll(".", " · "), brief(a), brief(b));
        return;
      }
      const keys = new Set([...Object.keys(a), ...Object.keys(b)]);
      for (const key of keys) walk(path ? `${path}.${key}` : key, a[key], b[key], depth + 1);
    };
    walk(prefix, before, after, 0);
  }

  function diffLogic(before, after, group, add) {
    diffValues(group, "행동", before, after, add);
  }

  window.VibeAIPlanPreview = Object.freeze({diff});
})();
