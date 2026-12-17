#pragma once

#include "../windows/vendor/json.hpp"
#include <algorithm>
#include <cstddef>
#include <string>
#include <unordered_map>
#include <vector>

namespace scenehierarchy {
using Json = nlohmann::json;

struct Topology {
    std::vector<int> parent;
    std::vector<std::vector<size_t>> children;
    std::vector<size_t> roots;
};

// Projects reject malformed parent graphs. Keep the native outliner defensive
// so an orphan or an in-memory cycle still has a visible row.
inline Topology build(const Json &objects) {
    Topology result;
    if (!objects.is_array()) return result;
    result.parent.assign(objects.size(), -1);
    result.children.resize(objects.size());
    std::unordered_map<std::string, size_t> indexes;
    for (size_t index = 0; index < objects.size(); ++index) {
        if (!objects[index].is_object() || !objects[index].contains("id") || !objects[index]["id"].is_string()) continue;
        indexes.emplace(objects[index]["id"].get<std::string>(), index);
    }
    for (size_t index = 0; index < objects.size(); ++index) {
        if (!objects[index].is_object() || !objects[index].contains("parentId") || !objects[index]["parentId"].is_string()) continue;
        const auto found = indexes.find(objects[index]["parentId"].get<std::string>());
        if (found != indexes.end() && found->second != index) result.parent[index] = static_cast<int>(found->second);
    }
    for (size_t index = 0; index < objects.size(); ++index) {
        std::vector<int> path{static_cast<int>(index)};
        int node = static_cast<int>(index);
        int parent = result.parent[index];
        while (parent >= 0) {
            if (std::find(path.begin(), path.end(), parent) != path.end()) {
                result.parent[static_cast<size_t>(node)] = -1;
                break;
            }
            path.push_back(parent);
            node = parent;
            parent = result.parent[static_cast<size_t>(parent)];
        }
    }
    for (size_t index = 0; index < objects.size(); ++index) {
        if (result.parent[index] < 0) result.roots.push_back(index);
        else result.children[static_cast<size_t>(result.parent[index])].push_back(index);
    }
    return result;
}
} // namespace scenehierarchy
