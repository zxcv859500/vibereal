(() => {
  "use strict";

  const validId = value => typeof value === "string" && /^[A-Za-z0-9_-]{1,64}$/.test(value);
  const clone = value => JSON.parse(JSON.stringify(value));

  function selectionRoots(objects, selectedIds) {
    const byId = new Map(objects.map(object => [object.id, object]));
    const selected = new Set((selectedIds || []).filter(id => byId.has(id)));
    return objects.filter(object => {
      if (!selected.has(object.id)) return false;
      const visited = new Set([object.id]);
      let parentId = object.parentId;
      while (parentId && !visited.has(parentId)) {
        if (selected.has(parentId)) return false;
        visited.add(parentId);
        parentId = byId.get(parentId)?.parentId;
      }
      return true;
    });
  }

  function cloneSelection(scene, selectedIds, idFactory, activeId = selectedIds?.at(-1)) {
    if (!scene || !Array.isArray(scene.objects) || typeof idFactory !== "function")
      throw new Error("복제할 장면 또는 ID 생성기가 올바르지 않습니다.");
    const source = scene.objects;
    const byId = new Map(source.map(object => [object.id, object]));
    const roots = selectionRoots(source, selectedIds);
    if (!roots.length) throw new Error("복사하거나 복제할 오브젝트를 선택하세요.");

    const rootIds = new Set(roots.map(object => object.id));
    const included = source.filter(object => {
      let current = object;
      const visited = new Set();
      while (current && !visited.has(current.id)) {
        if (rootIds.has(current.id)) return true;
        visited.add(current.id);
        current = current.parentId ? byId.get(current.parentId) : null;
      }
      return false;
    });
    const idMap = new Map();
    const actorIds = new Set(byId.keys());
    for (const object of included) {
      const id = idFactory("actor", object.id, actorIds);
      if (!validId(id) || actorIds.has(id)) throw new Error("새 오브젝트 ID를 만들지 못했습니다.");
      actorIds.add(id);
      idMap.set(object.id, id);
    }

    const suffix = " (복사본)";
    const clonedObjects = included.map(object => {
      const next = clone(object);
      next.id = idMap.get(object.id);
      next.name = [...String(object.name)].slice(0, 80 - [...suffix].length).join("") + suffix;
      if (object.parentId && idMap.has(object.parentId)) {
        next.parentId = idMap.get(object.parentId);
      } else if (object.parentId && !byId.has(object.parentId)) {
        delete next.parentId;
      }
      if (rootIds.has(object.id)) next.x = object.x <= 63 ? object.x + 1 : object.x - 1;
      return next;
    });

    let clonedLogic;
    if (scene.logic) {
      const rules = scene.logic.rules || [];
      const ruleIds = new Set(rules.map(rule => rule.id));
      const copies = new Map();
      for (const rule of rules) {
        if (!idMap.has(rule.event?.source)) continue;
        const id = idFactory("rule", rule.id, ruleIds);
        if (!validId(id) || ruleIds.has(id)) throw new Error("새 행동 규칙 ID를 만들지 못했습니다.");
        ruleIds.add(id);
        const next = clone(rule);
        next.id = id;
        next.name = [...String(rule.name)].slice(0, 80 - [...suffix].length).join("") + suffix;
        next.event.source = idMap.get(rule.event.source);
        copies.set(rule.id, next);
      }
      const remapActorOperands = value => {
        if (!value || typeof value !== "object") return;
        if (value.kind === "actor" && typeof value.actor === "string" && idMap.has(value.actor))
          value.actor = idMap.get(value.actor);
        for (const child of Object.values(value)) remapActorOperands(child);
      };
      for (const rule of copies.values()) remapActorOperands(rule);
      if (copies.size)
        clonedLogic = {...clone(scene.logic), rules: rules.flatMap(rule => [rule, ...(copies.has(rule.id) ? [copies.get(rule.id)] : [])])};
    }

    return {
      objects: clonedObjects,
      selectedIds: included.map(object => idMap.get(object.id)),
      activeId: idMap.get(activeId) || idMap.get(roots.at(-1).id),
      idMap,
      ...(clonedLogic ? {logic: clonedLogic} : {}),
    };
  }

  globalThis.VibeClipboard = {selectionRoots, cloneSelection};
})();
