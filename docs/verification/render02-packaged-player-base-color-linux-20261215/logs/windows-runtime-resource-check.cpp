#include <cstddef>
#include <vector>
struct Buffer { explicit operator bool() const { return true; } };
struct Texture { void *Get() const { return nullptr; } };
struct Part { std::vector<int> vertices, indices; bool texture=false; };
struct Draw { std::size_t resource=0; };
struct Plan { std::vector<Draw> draws; };
struct State { void *device=nullptr; void *gl=nullptr; };
namespace runtimecatalog { inline void require(bool ok, const char *message) { (void)ok; (void)message; } }
void check(State *s, const Plan *plan, const std::vector<Part> &parts,
           const std::vector<Buffer> &buffers, const std::vector<Buffer> &indexBuffers,
           const std::vector<Texture> &textureViews) {
    for(const auto &draw:plan->draws) runtimecatalog::require(draw.resource<parts.size() &&
        (!s->device || (draw.resource<buffers.size() && indexBuffers.size()==buffers.size() &&
         textureViews.size()==buffers.size()&&(parts[draw.resource].vertices.empty() || buffers[draw.resource])&&
         (parts[draw.resource].indices.empty()||indexBuffers[draw.resource])&&
         (!parts[draw.resource].texture||textureViews[draw.resource].Get()!=nullptr))),"runtime GPU resource unavailable");
}
