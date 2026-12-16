#pragma once
#include "viewport_camera.hpp"
#include <vector>

namespace editorview {
struct Vertex {
    Vec p, color;
};
static_assert(sizeof(Vertex) == 6 * sizeof(float), "Native vertex layout must match mesh buffers");
using Vertices = std::vector<Vertex>;

struct HemisphereEnvironment {
    Vec sky;
    Vec ground;
};
inline Vec linearSRGB(uint32_t rgb) {
    Vec result{};
    for (int channel = 0; channel < 3; ++channel) {
        const unsigned shift = static_cast<unsigned>((2 - channel) * 8);
        const float encoded = static_cast<float>((rgb >> shift) & 0xffu) / 255.f;
        result[channel] = encoded <= .04045f ? encoded / 12.92f : std::pow((encoded + .055f) / 1.055f, 2.4f);
    }
    return result;
}
// Match the browser HemisphereLight palette while keeping shader inputs linear.
inline HemisphereEnvironment hemisphereEnvironment(std::string_view theme) {
    if (theme == "dusk")
        return {linearSRGB(0xf5d8d4), linearSRGB(0xdfbeb0)};
    if (theme == "frost")
        return {linearSRGB(0xe2eeff), linearSRGB(0xd3e3e8)};
    return {linearSRGB(0xdcebe2), linearSRGB(0xd2dfcf)};
}
inline Vec hemisphereColor(const HemisphereEnvironment &environment, float normalY) {
    const float skyWeight = std::clamp(normalY * .5f + .5f, 0.f, 1.f);
    Vec result{};
    for (int channel = 0; channel < 3; ++channel)
        result[channel] = environment.ground[channel] * (1.f - skyWeight) + environment.sky[channel] * skyWeight;
    return result;
}
// CPU reference for deterministic tests; GPU viewport shaders mirror these reflection weights.
inline Vec hemisphereReflectionColor(const HemisphereEnvironment &environment, float reflectedY, float roughness) {
    const Vec sharp = hemisphereColor(environment, reflectedY);
    const Vec average = hemisphereColor(environment, 0.f);
    const float blur = std::clamp(roughness * roughness, 0.f, 1.f);
    Vec result{};
    for (int channel = 0; channel < 3; ++channel)
        result[channel] = sharp[channel] * (1.f - blur) + average[channel] * blur;
    return result;
}
inline Vec hemisphereSpecular(const HemisphereEnvironment &environment, float reflectedY, float roughness,
                              const Vec &f0, float normalViewCosine) {
    const float nDotV = std::clamp(normalViewCosine, 0.f, 1.f);
    const float fresnelWeight = std::pow(1.f - nDotV, 5.f);
    const auto radiance = hemisphereReflectionColor(environment, reflectedY, roughness);
    Vec result{};
    for (int channel = 0; channel < 3; ++channel) {
        const float fresnel = f0[channel] + (1.f - f0[channel]) * fresnelWeight;
        result[channel] = radiance[channel] * fresnel * .28f;
    }
    return result;
}

inline Vec horizonColor(std::string_view theme) {
    if (theme == "dusk")
        return {.81f, .67f, .64f};
    if (theme == "frost")
        return {.80f, .86f, .90f};
    return {.72f, .81f, .80f};
}
inline Vertices sky(std::string_view theme) {
    const Vec middle = horizonColor(theme);
    const Vec top = theme == "dusk"    ? Vec{.40f, .39f, .55f}
                    : theme == "frost" ? Vec{.49f, .66f, .76f}
                                       : Vec{.44f, .62f, .68f};
    const Vec bottom = theme == "dusk"    ? Vec{.55f, .49f, .57f}
                       : theme == "frost" ? Vec{.57f, .69f, .75f}
                                          : Vec{.53f, .68f, .69f};
    Vertices result;
    for (int i = 0; i < 2; i++) {
        const float y = float(i) - 1;
        const Vec a = i == 0 ? bottom : middle, b = i == 0 ? middle : top;
        const Vertex tl{{-1, y + 1, 1}, b}, tr{{1, y + 1, 1}, b}, bl{{-1, y, 1}, a}, br{{1, y, 1}, a};
        result.insert(result.end(), {bl, br, tr, bl, tr, tl});
    }
    return result;
}
inline Vertices selectionCorners(const Bounds &b) {
    Vertices lines;
    if (!b.valid)
        return lines;
    const Vec color{1.f, .70f, .20f};
    for (int i = 0; i < 8; i++) {
        Vec p{};
        for (int k = 0; k < 3; k++)
            p[k] = (i & (1 << k)) ? b.hi[k] + .045f : b.lo[k] - .045f;
        for (int k = 0; k < 3; k++) {
            Vec q = p;
            const float segment = std::clamp((b.hi[k] - b.lo[k]) * .23f, .06f, .6f);
            q[k] += (i & (1 << k)) ? -segment : segment;
            lines.push_back({p, color});
            lines.push_back({q, color});
        }
    }
    return lines;
}
// Axis letters and ticks are screen-space native GPU lines. They remain readable
// in orthographic views, independent of the active scene's units and zoom.
inline Vertices axesGuide(const Camera &cam, float width, float height) {
    Vertices lines;
    if (width < 140 || height < 100)
        return lines;
    const Axes a = cam.axes();
    const Vec colors[] = {{1, .46f, .43f}, {.52f, .89f, .46f}, {.43f, .70f, 1}};
    auto line = [&](float x, float y, float x2, float y2, Vec col) {
        lines.push_back({{2 * x / width - 1, 2 * y / height - 1, -.99f}, col});
        lines.push_back({{2 * x2 / width - 1, 2 * y2 / height - 1, -.99f}, col});
    };
    // Paint the farthest axis first when two projected directions coincide.
    int order[] = {0, 1, 2};
    std::sort(order, order + 3, [&](int lhs, int rhs) { return a.back[lhs] < a.back[rhs]; });
    for (int k : order) {
        float dx = a.right[k], dy = a.up[k];
        if (dx * dx + dy * dy < .02f)
            continue;
        float x = 38 + dx * 24, y = 37 + dy * 24;
        line(38, 37, x, y, colors[k]);
        x += dx * 6;
        y += dy * 6;
        if (k == 0) {
            line(x - 2, y - 3, x + 2, y + 3, colors[k]);
            line(x + 2, y - 3, x - 2, y + 3, colors[k]);
        }
        if (k == 1) {
            line(x - 2, y + 3, x, y, colors[k]);
            line(x + 2, y + 3, x, y, colors[k]);
            line(x, y, x, y - 3, colors[k]);
        }
        if (k == 2) {
            line(x - 2, y + 3, x + 2, y + 3, colors[k]);
            line(x + 2, y + 3, x - 2, y - 3, colors[k]);
            line(x - 2, y - 3, x + 2, y - 3, colors[k]);
        }
    }
    return lines;
}
} // namespace editorview
