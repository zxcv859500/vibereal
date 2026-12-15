#pragma once

#include "viewport_camera.hpp"
#include <algorithm>
#include <array>
#include <cmath>
#include <vector>

namespace editorview {

struct ShadowBounds {
    Bounds bounds;
    Matrix model = identity;
};

struct DirectionalShadowCamera {
    Matrix viewProjection = identity;
    Vec center{};
    float extent = 0;
    float texelWorldSize = 0;
    float nearPlane = 0;
    float farPlane = 0;
    bool valid = false;
};

inline bool supportedShadowResolution(int resolution) {
    return resolution == 256 || resolution == 512 || resolution == 1024 || resolution == 2048;
}

inline Vec transformShadowPoint(const Matrix &model, const Vec &point) {
    return {
        model[0] * point[0] + model[4] * point[1] + model[8] * point[2] + model[12],
        model[1] * point[0] + model[5] * point[1] + model[9] * point[2] + model[13],
        model[2] * point[0] + model[6] * point[1] + model[10] * point[2] + model[14]
    };
}

// Fit one bounded orthographic shadow frustum to the visible world geometry.
// lightDirection is the authored light's local -Y beam direction; the camera
// sits opposite the beam and looks along it toward the scene bounds.
inline DirectionalShadowCamera fitDirectionalShadowCamera(const Vec &lightDirection,
                                                          const std::vector<ShadowBounds> &objects,
                                                          int resolution) {
    DirectionalShadowCamera result;
    if (!supportedShadowResolution(resolution)) return result;

    float lightLength = std::sqrt(dot(lightDirection, lightDirection));
    if (!std::isfinite(lightLength) || lightLength < 1e-6f) return result;
    Vec beam = lightDirection;
    for (float &value : beam) value /= lightLength;
    Vec back = add({}, beam, -1.f);

    bool any = false;
    Vec lo{}, hi{};
    std::vector<Vec> corners;
    corners.reserve(objects.size() * 8);
    for (const auto &object : objects) {
        if (!object.bounds.valid) continue;
        for (int corner = 0; corner < 8; ++corner) {
            Vec local{};
            for (int axis = 0; axis < 3; ++axis)
                local[axis] = (corner & (1 << axis)) ? object.bounds.hi[axis] : object.bounds.lo[axis];
            Vec world = transformShadowPoint(object.model, local);
            bool finitePoint = true;
            for (float value : world) finitePoint = finitePoint && std::isfinite(value);
            if (!finitePoint) return result;
            if (!any) { lo = hi = world; any = true; }
            else for (int axis = 0; axis < 3; ++axis) {
                lo[axis] = std::min(lo[axis], world[axis]);
                hi[axis] = std::max(hi[axis], world[axis]);
            }
            corners.push_back(world);
        }
    }
    if (!any) return result;

    result.center = add(lo, hi, .5f);
    float radius = 0;
    for (const auto &point : corners) {
        const Vec offset = add(point, result.center, -1.f);
        radius = std::max(radius, std::sqrt(dot(offset, offset)));
    }
    if (!std::isfinite(radius)) return result;
    const float padding = std::max(1.f, radius * .08f);
    result.extent = std::max(.5f, radius + padding);
    result.nearPlane = .01f;
    const float lightDistance = radius + padding;
    result.farPlane = lightDistance + radius + padding;
    result.texelWorldSize = (2.f * result.extent) / static_cast<float>(resolution);

    const Vec upCandidate = std::abs(back[1]) > .95f ? Vec{0, 0, 1} : Vec{0, 1, 0};
    Vec right = cross(upCandidate, back);
    const float rightLength = std::sqrt(dot(right, right));
    if (!std::isfinite(rightLength) || rightLength < 1e-6f) return DirectionalShadowCamera{};
    for (float &value : right) value /= rightLength;
    const Vec up = cross(back, right);
    const Vec eye = add(result.center, back, lightDistance);

    const Matrix view{
        right[0], up[0], back[0], 0,
        right[1], up[1], back[1], 0,
        right[2], up[2], back[2], 0,
        -dot(right, eye), -dot(up, eye), -dot(back, eye), 1
    };
    Matrix projection{};
    projection[0] = projection[5] = 1.f / result.extent;
    projection[10] = -2.f / (result.farPlane - result.nearPlane);
    projection[14] = -(result.farPlane + result.nearPlane) / (result.farPlane - result.nearPlane);
    projection[15] = 1;
    result.viewProjection = product(projection, view);
    result.valid = true;
    return result;
}

} // namespace editorview
