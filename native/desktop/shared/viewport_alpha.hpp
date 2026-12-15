#pragma once

#include <algorithm>
#include <cmath>
#include <cstddef>
#include <string_view>
#include <vector>

namespace viewportalpha {

enum class Mode : unsigned char { Opaque, Mask, Blend };

inline bool parse(std::string_view value, Mode &mode) {
    if (value == "OPAQUE") mode = Mode::Opaque;
    else if (value == "MASK") mode = Mode::Mask;
    else if (value == "BLEND") mode = Mode::Blend;
    else return false;
    return true;
}

inline float cutoff(float value) {
    return std::isfinite(value) && value >= 0.f && value <= 1.f ? value : .5f;
}

struct SortEntry {
    size_t index = 0;
    Mode mode = Mode::Opaque;
    // Positive camera-space distance. Larger values are farther away.
    float depth = 0;
};

inline void sortDraws(std::vector<SortEntry> &draws) {
    if (std::none_of(draws.begin(), draws.end(), [](const SortEntry &entry) {
            return entry.mode == Mode::Blend;
        })) return;
    std::stable_sort(draws.begin(), draws.end(), [](const SortEntry &a, const SortEntry &b) {
        const bool aBlend = a.mode == Mode::Blend, bBlend = b.mode == Mode::Blend;
        if (aBlend != bBlend) return !aBlend;
        if (!aBlend) return false;
        const float aDepth = std::isfinite(a.depth) ? a.depth : 0.f;
        const float bDepth = std::isfinite(b.depth) ? b.depth : 0.f;
        return aDepth > bDepth;
    });
}

} // namespace viewportalpha
