(() => {
  "use strict";

  function build(objects, query = "", typeNames = {}) {
    const normalized = String(query).trim().toLocaleLowerCase();
    const nodes = objects.map((object) => ({object, children: [], parent: null}));
    const byId = new Map(nodes.map((node) => [node.object.id, node]));
    for (const node of nodes) {
      const parent = byId.get(node.object.parentId);
      if (parent && parent !== node) node.parent = parent;
    }

    // Valid scenes reject cycles before rendering. Break one bad edge defensively so
    // a malformed in-memory scene cannot make the editor lose every tree root.
    for (const node of nodes) {
      const path = new Set([node]);
      let parent = node.parent;
      while (parent && !path.has(parent)) {
        path.add(parent);
        parent = parent.parent;
      }
      if (parent && path.has(parent)) node.parent = null;
    }

    const roots = [];
    for (const node of nodes) {
      if (node.parent) node.parent.children.push(node);
      else roots.push(node);
    }

    function filter(node) {
      const children = node.children.map(filter).filter(Boolean);
      const object = node.object;
      const label = typeNames[object.type] || object.type || "";
      const matches = !normalized || (String(object.name || "") + " " + label).toLocaleLowerCase().includes(normalized);
      if (!matches && !children.length) return null;
      return {object, children};
    }

    return roots.map(filter).filter(Boolean);
  }

  function isLogicalEntity(object) {
    return object?.type === "entity" && !object.components?.render;
  }

  function parentChoices(objects, selectedId, typeNames = {}) {
    const excluded = new Set([selectedId]);
    let changed = true;
    while (changed) {
      changed = false;
      for (const object of objects) {
        if (!excluded.has(object.id) && excluded.has(object.parentId)) {
          excluded.add(object.id);
          changed = true;
        }
      }
    }

    const nameCounts = new Map();
    for (const object of objects) {
      const name = String(object.name ?? "").toLowerCase();
      nameCounts.set(name, (nameCounts.get(name) || 0) + 1);
    }
    const entries = [["", "없음"]];
    for (const object of objects) {
      if (excluded.has(object.id)) continue;
      const type = typeNames[object.type] || object.type || "오브젝트";
      const name = String(object.name ?? "").toLowerCase();
      const suffix = nameCounts.get(name) > 1 ? ` (${object.id})` : "";
      entries.push([object.id, `${object.name} · ${type}${suffix}`]);
    }
    return Object.fromEntries(entries);
  }

  function choiceKey(choices, label) {
    const entries = Object.entries(choices || {});
    const query = String(label).trim();
    const normalized = query.toLowerCase();
    const matches = entries.filter(([, value]) => String(value).trim().toLowerCase() === normalized);
    if (matches.length === 1) return matches[0][0];
    if (matches.length > 1) return null;
    return entries.some(([id]) => id === query) ? query : null;
  }

  function canSetParent(objects, selectedId, parentId) {
    if (parentId == null || parentId === "") return true;
    return Object.prototype.hasOwnProperty.call(parentChoices(objects, selectedId), parentId);
  }

  function canReorderSiblings(objects, draggedId, targetId) {
    if (draggedId === targetId) return false;
    const dragged = objects.find(object => object.id === draggedId);
    const target = objects.find(object => object.id === targetId);
    return Boolean(dragged && target && (dragged.parentId || "") === (target.parentId || ""));
  }

  function reorderSiblings(objects, draggedId, targetId, position, filterQuery = "") {
    if (String(filterQuery).trim() || !canReorderSiblings(objects, draggedId, targetId) || !["before", "after"].includes(position)) return null;
    const target = objects.find(object => object.id === targetId);
    const parentId = target.parentId || "";
    const indices = [];
    const siblings = [];
    objects.forEach((object, index) => {
      if ((object.parentId || "") === parentId) {
        indices.push(index);
        siblings.push(object);
      }
    });
    const draggedIndex = siblings.findIndex(object => object.id === draggedId);
    const [dragged] = siblings.splice(draggedIndex, 1);
    const targetIndex = siblings.findIndex(object => object.id === targetId);
    siblings.splice(targetIndex + (position === "after" ? 1 : 0), 0, dragged);
    if (siblings.every((object, index) => object === objects[indices[index]])) return null;

    // Descendants can sit between siblings in the flat scene array. Replace only
    // the direct-sibling slots so reordering one row leaves every subtree intact.
    const reordered = objects.slice();
    siblings.forEach((object, index) => { reordered[indices[index]] = object; });
    return reordered;
  }

  function adjacentSibling(objects, objectId, direction) {
    if (direction !== -1 && direction !== 1) return null;
    const object = objects.find(item => item.id === objectId);
    if (!object) return null;
    const parentId = object.parentId || "";
    const siblings = objects.filter(item => (item.parentId || "") === parentId);
    const index = siblings.findIndex(item => item.id === objectId);
    return siblings[index + direction]?.id || null;
  }

  const api = {build, isLogicalEntity, parentChoices, choiceKey, canSetParent, canReorderSiblings, reorderSiblings, adjacentSibling};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  if (typeof window !== "undefined") window.VibeHierarchy = api;
})();
