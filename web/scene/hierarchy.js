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

  const api = {build};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  if (typeof window !== "undefined") window.VibeHierarchy = api;
})();
