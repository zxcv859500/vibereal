#pragma once

#include "../windows/vendor/json.hpp"
#include <cstdint>
#include <functional>
#include <string>
#include <vector>

namespace meshthumbnail {
using Json = nlohmann::json;

// Renders the static asset-library mesh card on the CPU. The returned image is
// top-down, opaque RGBA8. Texture decode failures retain the solid mesh preview.
std::vector<uint8_t> render(const Json &model, const std::string &baseColorPNG,
                            const std::string &uvOrigin, uint32_t width, uint32_t height,
                            const std::function<bool()> &cancelled = {});
} // namespace meshthumbnail
