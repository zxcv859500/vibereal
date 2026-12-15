#include "../native/desktop/shared/mesh_thumbnail.hpp"
#include <cassert>
#include <cstdint>
#include <string>
#include <vector>

int main(int argc, char **argv) {
    assert(argc == 3);
    using meshthumbnail::Json;
    Json mesh = {
        {"name", "legacy.gltf"},
        {"vertices", {-1., -1., 0., 1., -1., 0., 0., 1., 0.}},
        {"normals", {0., 0., 1., 0., 0., 1., 0., 0., 1.}},
        {"indices", {0, 1, 2}},
        {"texcoords", {0., 0., 1., 0., .5, 1.}}
    };
    meshthumbnail::Material plain;
    plain.uvOrigin = "top-left";
    const auto solid = meshthumbnail::render(mesh, plain, 96, 96);
    assert(solid.size() == 96 * 96 * 4);
    bool renderedMesh = false;
    for (size_t i = 0; i < solid.size(); i += 4)
        renderedMesh = renderedMesh || solid[i] != 27;
    assert(renderedMesh);

    const std::string png = argv[1];
    meshthumbnail::Material topLeftMaterial = plain;
    topLeftMaterial.baseColorPNG = png;
    const auto topLeft = meshthumbnail::render(mesh, topLeftMaterial, 96, 96);
    meshthumbnail::Material bottomLeftMaterial = topLeftMaterial;
    bottomLeftMaterial.uvOrigin = "bottom-left";
    const auto bottomLeft = meshthumbnail::render(mesh, bottomLeftMaterial, 96, 96);
    assert(topLeft.size() == solid.size());
    assert(bottomLeft.size() == solid.size());
    assert(topLeft != solid);
    assert(bottomLeft != solid);
    assert(topLeft != bottomLeft);
    topLeftMaterial.uvOrigin = "";
    assert(meshthumbnail::render(mesh, topLeftMaterial, 96, 96) == topLeft);
    auto legacyOBJ = mesh;
    legacyOBJ["name"] = "legacy.OBJ";
    meshthumbnail::Material legacyMaterial = topLeftMaterial;
    legacyMaterial.uvOrigin = "";
    assert(meshthumbnail::render(legacyOBJ, legacyMaterial, 96, 96) == bottomLeft);

    auto centerUV = mesh;
    centerUV["texcoords"] = {.5, .25, .5, .25, .5, .25};
    const auto topSample = meshthumbnail::render(centerUV, topLeftMaterial, 96, 96);
    const auto bottomSample = meshthumbnail::render(centerUV, bottomLeftMaterial, 96, 96);
    auto foreground = [](const std::vector<uint8_t> &image) {
        for (size_t i = 0; i < image.size(); i += 4)
            if (image[i] != 27 || image[i + 1] != 32 || image[i + 2] != 38)
                return std::vector<uint8_t>{image[i], image[i + 1], image[i + 2]};
        return std::vector<uint8_t>{};
    };
    const auto topColor = foreground(topSample), bottomColor = foreground(bottomSample);
    assert(topColor.size() == 3 && bottomColor.size() == 3);
    assert(topColor[0] < 20 && bottomColor[0] > 100);

    meshthumbnail::Material malformedMaterial = plain;
    malformedMaterial.baseColorPNG = "not base64";
    const auto malformed = meshthumbnail::render(mesh, malformedMaterial, 96, 96);
    assert(malformed == solid);
    auto badUVs = mesh;
    badUVs["texcoords"] = {0., 0.};
    assert(meshthumbnail::render(badUVs, topLeftMaterial, 96, 96) == solid);

    auto matte = topLeftMaterial;
    matte.roughness = 1;
    matte.metalness = 0;
    const auto mattePixels = meshthumbnail::render(mesh, matte, 96, 96);
    auto polished = matte;
    polished.roughness = .08;
    const auto polishedPixels = meshthumbnail::render(mesh, polished, 96, 96);
    assert(mattePixels != polishedPixels);
    auto metallic = matte;
    metallic.metalness = 1;
    const auto metallicPixels = meshthumbnail::render(mesh, metallic, 96, 96);
    assert(mattePixels != metallicPixels);
    auto mapped = matte;
    mapped.metalRoughnessPNG = png;
    assert(meshthumbnail::render(mesh, mapped, 96, 96) != mattePixels);
    auto perturbed = matte;
    perturbed.normalPNG = png;
    assert(meshthumbnail::render(mesh, perturbed, 96, 96) != mattePixels);
    auto invalidMaterial = matte;
    invalidMaterial.roughness = 1.1;
    auto defaultMaterial = topLeftMaterial;
    assert(meshthumbnail::render(mesh, invalidMaterial, 96, 96) ==
           meshthumbnail::render(mesh, defaultMaterial, 96, 96));

    meshthumbnail::Json emptyMesh = mesh;
    emptyMesh["indices"] = meshthumbnail::Json::array();
    const auto backgroundOnly = meshthumbnail::render(emptyMesh, plain, 96, 96);
    meshthumbnail::Material alpha = plain;
    alpha.baseColorPNG = argv[2];
    const auto opaqueAlpha = meshthumbnail::render(mesh, alpha, 96, 96);
    alpha.alphaMode = "MASK";
    alpha.alphaCutoff = .75;
    const auto maskedAlpha = meshthumbnail::render(mesh, alpha, 96, 96);
    alpha.alphaMode = "BLEND";
    const auto blendedAlpha = meshthumbnail::render(mesh, alpha, 96, 96);
    assert(opaqueAlpha != backgroundOnly && maskedAlpha == backgroundOnly && blendedAlpha != backgroundOnly && blendedAlpha != opaqueAlpha);

    const auto cancelled = meshthumbnail::render(mesh, topLeftMaterial, 96, 96, [] { return true; });
    assert(cancelled.empty());
    size_t cancellationChecks = 0;
    const auto cancelledDuringRaster = meshthumbnail::render(
        mesh, topLeftMaterial, 96, 96, [&] { return ++cancellationChecks > 4; });
    assert(cancelledDuringRaster.empty());
}
