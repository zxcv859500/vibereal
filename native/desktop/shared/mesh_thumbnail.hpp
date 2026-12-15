#pragma once

#include "../windows/vendor/json.hpp"
#include <cstdint>
#include <functional>
#include <string>
#include <vector>

namespace meshthumbnail {
using Json = nlohmann::json;

struct Material {
    std::string baseColorPNG;
    std::string normalPNG;
    std::string metalRoughnessPNG;
    std::string uvOrigin;
    double roughness = 0.96;
    double metalness = 0.0;
    std::string alphaMode = "OPAQUE";
    double alphaCutoff = 0.5;
};

// Renders the static asset-library mesh card on the CPU. The returned image is
// top-down, opaque RGBA8. Invalid optional maps retain the solid mesh preview.
std::vector<uint8_t> render(const Json &model, const Material &material,
                            uint32_t width, uint32_t height,
                            const std::function<bool()> &cancelled = {});
} // namespace meshthumbnail
