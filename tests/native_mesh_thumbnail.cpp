#include "../native/desktop/shared/mesh_thumbnail.hpp"
#include <cassert>
#include <cstdint>
#include <string>
#include <vector>

int main(int argc, char **argv) {
    assert(argc == 2);
    using meshthumbnail::Json;
    Json mesh = {
        {"name", "legacy.gltf"},
        {"vertices", {-1., -1., 0., 1., -1., 0., 0., 1., 0.}},
        {"indices", {0, 1, 2}},
        {"texcoords", {0., 0., 1., 0., .5, 1.}}
    };
    const auto solid = meshthumbnail::render(mesh, "", "top-left", 96, 96);
    assert(solid.size() == 96 * 96 * 4);
    bool renderedMesh = false;
    for (size_t i = 0; i < solid.size(); i += 4)
        renderedMesh = renderedMesh || solid[i] != 27;
    assert(renderedMesh);

    const std::string png = argv[1];
    const auto topLeft = meshthumbnail::render(mesh, png, "top-left", 96, 96);
    const auto bottomLeft = meshthumbnail::render(mesh, png, "bottom-left", 96, 96);
    assert(topLeft.size() == solid.size());
    assert(bottomLeft.size() == solid.size());
    assert(topLeft != solid);
    assert(bottomLeft != solid);
    assert(topLeft != bottomLeft);
    assert(meshthumbnail::render(mesh, png, "", 96, 96) == topLeft);
    auto legacyOBJ = mesh;
    legacyOBJ["name"] = "legacy.OBJ";
    assert(meshthumbnail::render(legacyOBJ, png, "", 96, 96) == bottomLeft);

    auto centerUV = mesh;
    centerUV["texcoords"] = {.5, .25, .5, .25, .5, .25};
    const auto topSample = meshthumbnail::render(centerUV, png, "top-left", 96, 96);
    const auto bottomSample = meshthumbnail::render(centerUV, png, "bottom-left", 96, 96);
    auto foreground = [](const std::vector<uint8_t> &image) {
        for (size_t i = 0; i < image.size(); i += 4)
            if (image[i] != 27 || image[i + 1] != 32 || image[i + 2] != 38)
                return std::vector<uint8_t>{image[i], image[i + 1], image[i + 2]};
        return std::vector<uint8_t>{};
    };
    const auto topColor = foreground(topSample), bottomColor = foreground(bottomSample);
    assert(topColor.size() == 3 && bottomColor.size() == 3);
    assert(topColor[0] < 20 && bottomColor[0] > 100);

    const auto malformed = meshthumbnail::render(mesh, "not base64", "top-left", 96, 96);
    assert(malformed == solid);
    auto badUVs = mesh;
    badUVs["texcoords"] = {0., 0.};
    assert(meshthumbnail::render(badUVs, png, "top-left", 96, 96) == solid);

    const auto cancelled = meshthumbnail::render(mesh, png, "top-left", 96, 96, [] { return true; });
    assert(cancelled.empty());
    size_t cancellationChecks = 0;
    const auto cancelledDuringRaster = meshthumbnail::render(
        mesh, png, "top-left", 96, 96, [&] { return ++cancellationChecks > 4; });
    assert(cancelledDuringRaster.empty());
}
