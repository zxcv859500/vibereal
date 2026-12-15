// Camera and hit testing use the same right-handed, Y-up world on both platforms.
#pragma once

#include <algorithm>
#include <array>
#include <cmath>
#include <cstdint>
#include <cstddef>
#include <limits>
#include <string_view>

namespace editorview {
using Vec = std::array<float, 3>;
using Matrix = std::array<float, 16>;
constexpr float pi = 3.14159265f;
inline float dot(const Vec &a, const Vec &b) { return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]; }
inline Vec add(Vec a, const Vec &b, float scale = 1) {
    for (int k = 0; k < 3; ++k)
        a[k] += b[k] * scale;
    return a;
}
inline Vec cross(const Vec &a, const Vec &b) {
    return {a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]};
}
inline Matrix product(const Matrix &a, const Matrix &b) {
    Matrix out{};
    for (int c = 0; c < 4; ++c)
        for (int r = 0; r < 4; ++r)
            for (int k = 0; k < 4; ++k)
                out[c * 4 + r] += a[k * 4 + r] * b[c * 4 + k];
    return out;
}
constexpr Matrix identity{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1};
inline Matrix normalMatrix(const Matrix &m) {
    const double a=m[0],b=m[4],c=m[8],d=m[1],e=m[5],f=m[9],g=m[2],h=m[6],i=m[10];
    const double determinant=a*(e*i-f*h)-b*(d*i-f*g)+c*(d*h-e*g);
    if(!std::isfinite(determinant)||std::abs(determinant)<1e-12)return identity;
    const double inv=1.0/determinant;
    Matrix n=identity;
    n[0]=static_cast<float>((e*i-f*h)*inv);n[4]=static_cast<float>((f*g-d*i)*inv);n[8]=static_cast<float>((d*h-e*g)*inv);
    n[1]=static_cast<float>((c*h-b*i)*inv);n[5]=static_cast<float>((a*i-c*g)*inv);n[9]=static_cast<float>((b*g-a*h)*inv);
    n[2]=static_cast<float>((b*f-c*e)*inv);n[6]=static_cast<float>((c*d-a*f)*inv);n[10]=static_cast<float>((a*e-b*d)*inv);
    return n;
}

enum class Projection { perspective, top, front, right };
inline Projection projection(std::string_view key) {
    if (key == "top")
        return Projection::top;
    if (key == "front")
        return Projection::front;
    if (key == "right")
        return Projection::right;
    return Projection::perspective;
}
struct Axes {
    Vec right, up, back;
};
struct Ray {
    Vec origin, direction;
    bool valid = true;
};
struct Camera {
    Projection mode = Projection::perspective;
    float yaw = .55f, pitch = .54f, extent = 11.f, zoom = 1.f;
    Vec pivot{0, -1.0f, 0};
    bool game = false;
    static constexpr float halfFovTangent = .345f;

    Axes axes() const {
        if (!game) {
            switch (mode) {
            case Projection::top:
                return {{1, 0, 0}, {0, 0, -1}, {0, 1, 0}};
            case Projection::front:
                return {{1, 0, 0}, {0, 1, 0}, {0, 0, 1}};
            case Projection::right:
                return {{0, 0, -1}, {0, 1, 0}, {1, 0, 0}};
            default:
                break;
            }
        }
        const float y = game ? .34f : yaw, p = game ? .62f : pitch;
        float cy = std::cos(y), sy = std::sin(y), cp = std::cos(p), sp = std::sin(p);
        return {{cy, 0, -sy}, {-sy * sp, cp, -cy * sp}, {sy * cp, sp, cy * cp}};
    }
    bool perspective() const { return !game && mode == Projection::perspective; }
    float halfHeight(float aspect) const {
        return game ? std::max(5.1f, 7.7f / aspect) : extent * std::max(.89f, 1.42f / aspect) / zoom;
    }
    float distance(float aspect) const {
        return perspective() ? halfHeight(aspect) / halfFovTangent
                             : game ? 240.f : std::max(240.f, halfHeight(aspect) * 4.f);
    }
    Matrix viewMatrix(float aspect) const {
        const Axes a = axes();
        Vec eye = add(pivot, a.back, distance(aspect));
        return Matrix{
            a.right[0], a.up[0], a.back[0], 0, a.right[1],         a.up[1],         a.back[1],         0,
            a.right[2], a.up[2], a.back[2], 0, -dot(a.right, eye), -dot(a.up, eye), -dot(a.back, eye), 1};
    }
    Matrix projectionMatrix(float aspect) const {
        Matrix proj{};
        const float nearPlane = std::min(.1f, std::max(1e-7f, distance(aspect) * .01f));
        const float farPlane = std::max(600.f, distance(aspect) + halfHeight(aspect) * 4.f + 100.f);
        if (perspective()) {
            proj[0] = 1 / (aspect * halfFovTangent);
            proj[5] = 1 / halfFovTangent;
            proj[10] = -(farPlane + nearPlane) / (farPlane - nearPlane);
            proj[11] = -1;
            proj[14] = -2 * farPlane * nearPlane / (farPlane - nearPlane);
        } else {
            proj[0] = 1 / (aspect * halfHeight(aspect));
            proj[5] = 1 / halfHeight(aspect);
            proj[10] = -2 / (farPlane - nearPlane);
            proj[14] = -(farPlane + nearPlane) / (farPlane - nearPlane);
            proj[15] = 1;
        }
        return proj;
    }
    Matrix matrix(float aspect) const { return product(projectionMatrix(aspect), viewMatrix(aspect)); }
    Ray ray(float x, float y, float aspect) const {
        const Axes a = axes();
        Vec eye = add(pivot, a.back, distance(aspect)), direction = add({}, a.back, -1);
        if (perspective()) {
            direction = add(add(direction, a.right, x * aspect * halfFovTangent), a.up, y * halfFovTangent);
            const float length = std::sqrt(dot(direction, direction));
            for (float &v : direction)
                v /= length;
        } else {
            eye = add(add(eye, a.right, x * aspect * halfHeight(aspect)), a.up, y * halfHeight(aspect));
        }
        return {eye, direction};
    }
    void orbit(float dx, float dy) {
        if (!perspective())
            return;
        yaw -= dx * .008f;
        pitch = std::clamp(pitch + dy * .006f, -1.52f, 1.52f);
    }
    void pan(float dx, float dy, float aspect, float height) {
        if (game || height <= 0)
            return;
        const float unit = 2 * halfHeight(aspect) / height;
        const Axes a = axes();
        pivot = add(add(pivot, a.right, -dx * unit), a.up, dy * unit);
    }
    void dolly(float steps) {
        if (!game)
            zoom = std::clamp(zoom * std::exp(steps * .14f), 1e-9f, 1e9f);
    }
    void focus(Vec center, float radius, float aspect) {
        pivot = center;
        zoom = 1;
        const float desiredHalfHeight = std::max(.001f, radius * 1.75f) / std::clamp(aspect, .01f, 1.f);
        zoom = std::clamp(halfHeight(aspect) / desiredHalfHeight, 1e-9f, 1e9f);
    }
    void reset() {
        yaw = .55f;
        pitch = .54f;
        zoom = 1;
        pivot = {0, -1.0f, 0};
    }
};

// Apply the full affine inverse, including parent-induced shear. Do not normalize
// the local direction: its parameter must stay the original world-ray distance
// so differently scaled objects can be compared by the picking code.
inline Ray inModel(const Ray &r, const Matrix &m) {
    Ray result{{}, {}, false};
    if (!r.valid || !std::all_of(m.begin(), m.end(), [](float x) { return std::isfinite(x); }))
        return result;
    const double a = m[0], b = m[4], c = m[8], d = m[1], e = m[5], f = m[9],
                 g = m[2], h = m[6], i = m[10];
    const double determinant = a * (e * i - f * h) - b * (d * i - f * g) + c * (d * h - e * g);
    if (!std::isfinite(determinant) || determinant == 0)
        return result;
    const double inverse[3][3] = {{e*i-f*h, c*h-b*i, b*f-c*e},
                                  {f*g-d*i, a*i-c*g, c*d-a*f},
                                  {d*h-e*g, b*g-a*h, a*e-b*d}};
    for (int row = 0; row < 3; ++row) {
        double origin = 0, direction = 0;
        for (int column = 0; column < 3; ++column) {
            const double value = inverse[row][column] / determinant;
            origin += value * (double(r.origin[column]) - m[12 + column]);
            direction += value * r.direction[column];
        }
        result.origin[row] = static_cast<float>(origin);
        result.direction[row] = static_cast<float>(direction);
        if (!std::isfinite(result.origin[row]) || !std::isfinite(result.direction[row]))
            return Ray{{}, {}, false};
    }
    result.valid = true;
    return result;
}
struct Bounds {
    Vec lo{}, hi{};
    bool valid = false;
    size_t stride = 6;
    Bounds() = default;
    Bounds(const float *vertices, size_t count, size_t vertexStride=6) : stride(vertexStride) {
        if (count < 3)
            return;
        valid = true;
        lo = hi = {vertices[0], vertices[1], vertices[2]};
        for (size_t i = 0; i < count; ++i)
            for (int k = 0; k < 3; ++k) {
                lo[k] = std::min(lo[k], vertices[i * stride + k]);
                hi[k] = std::max(hi[k], vertices[i * stride + k]);
            }
    }
    Vec center() const { return {(lo[0] + hi[0]) * .5f, (lo[1] + hi[1]) * .5f, (lo[2] + hi[2]) * .5f}; }
    float radius() const {
        Vec delta = add(hi, lo, -1);
        return std::sqrt(dot(delta, delta)) * .5f;
    }
    float transformedRadius(const Matrix &matrix) const {
        const Vec half = {(hi[0]-lo[0])*.5f, (hi[1]-lo[1])*.5f, (hi[2]-lo[2])*.5f};
        float squared = 0;
        for (int corner = 0; corner < 8; ++corner) {
            Vec offset{};
            for (int row = 0; row < 3; ++row)
                for (int column = 0; column < 3; ++column)
                    offset[row] += matrix[column*4+row] * half[column] * ((corner & (1<<column)) ? 1.f : -1.f);
            squared = std::max(squared, dot(offset, offset));
        }
        return std::sqrt(squared);
    }
    bool hit(const Ray &r, float limit) const {
        if (!valid || !r.valid)
            return false;
        float t0 = 0, t1 = limit;
        for (int k = 0; k < 3; ++k) {
            if (std::abs(r.direction[k]) < 1e-7f) {
                if (r.origin[k] < lo[k] || r.origin[k] > hi[k])
                    return false;
                continue;
            }
            float a = (lo[k] - r.origin[k]) / r.direction[k], b = (hi[k] - r.origin[k]) / r.direction[k];
            if (a > b)
                std::swap(a, b);
            t0 = std::max(t0, a);
            t1 = std::min(t1, b);
            if (t1 < t0)
                return false;
        }
        return true;
    }
};
inline bool intersectMesh(const Ray &r, const Bounds &bounds, const float *vertices, size_t count,
                          float &nearest, const uint32_t *indices=nullptr, size_t indexCount=0,size_t stride=6) {
    if (!bounds.hit(r, nearest))
        return false;
    bool hit = false;
    const size_t elements=indexCount?indexCount:count;
    for (size_t i = 0; i + 2 < elements; i += 3) {
        const size_t ia=indices?indices[i]:i,ib=indices?indices[i+1]:i+1,ic=indices?indices[i+2]:i+2;
        if(ia>=count||ib>=count||ic>=count)continue;
        const float *aVertex=vertices+ia*stride,*bVertex=vertices+ib*stride,*cVertex=vertices+ic*stride;
        Vec a{aVertex[0],aVertex[1],aVertex[2]}, ab{bVertex[0]-aVertex[0],bVertex[1]-aVertex[1],bVertex[2]-aVertex[2]},
            ac{cVertex[0]-aVertex[0],cVertex[1]-aVertex[1],cVertex[2]-aVertex[2]};
        const Vec h = cross(r.direction, ac);
        const float det = dot(ab, h);
        if (std::abs(det) < 1e-8f)
            continue;
        const Vec off = add(r.origin, a, -1);
        const float u = dot(off, h) / det;
        if (u < 0 || u > 1)
            continue;
        const Vec q = cross(off, ab);
        const float v = dot(r.direction, q) / det;
        if (v < 0 || u + v > 1)
            continue;
        const float t = dot(ac, q) / det;
        if (t > .001f && t < nearest) {
            nearest = t;
            hit = true;
        }
    }
    return hit;
}
} // namespace editorview
