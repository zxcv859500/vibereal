#include "../native/desktop/shared/scene_hierarchy.hpp"
#include <cassert>
#include <string>
#include <vector>

int main() {
    using scenehierarchy::Json;
    {
        const Json objects = Json::array({
            {{"id", "child"}, {"parentId", "root"}},
            {{"id", "root"}},
            {{"id", "sibling"}, {"parentId", "root"}},
            {{"id", "loose"}},
            {{"id", "grandchild"}, {"parentId", "child"}},
        });
        const auto tree = scenehierarchy::build(objects);
        assert((tree.roots == std::vector<size_t>{1, 3}));
        assert((tree.children[1] == std::vector<size_t>{0, 2}));
        assert((tree.children[0] == std::vector<size_t>{4}));
    }
    {
        const Json objects = Json::array({
            {{"id", "tail"}, {"parentId", "a"}},
            {{"id", "a"}, {"parentId", "b"}},
            {{"id", "b"}, {"parentId", "a"}},
            {{"id", "orphan"}, {"parentId", "deleted"}},
            {{"id", "self"}, {"parentId", "self"}},
        });
        const auto tree = scenehierarchy::build(objects);
        assert((tree.roots == std::vector<size_t>{2, 3, 4}));
        assert((tree.children[1] == std::vector<size_t>{0}));
        assert((tree.children[2] == std::vector<size_t>{1}));
    }
    assert(scenehierarchy::build(Json::object()).roots.empty());
    return 0;
}
