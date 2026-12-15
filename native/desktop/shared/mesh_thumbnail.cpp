#include "mesh_thumbnail.hpp"
#include "game_ui_paint.hpp"
#include <algorithm>
#include <array>
#include <cctype>
#include <cmath>
#include <limits>

namespace meshthumbnail {
namespace {
struct Point { double x, y, z; };
Point add(Point a, Point b) { return {a.x + b.x, a.y + b.y, a.z + b.z}; }
Point sub(Point a, Point b) { return {a.x - b.x, a.y - b.y, a.z - b.z}; }
Point mul(Point a, double s) { return {a.x * s, a.y * s, a.z * s}; }
double dot(Point a, Point b) { return a.x * b.x + a.y * b.y + a.z * b.z; }
Point unit(Point a) {
    const double length = std::sqrt(dot(a, a));
    return length > 1.e-12 && std::isfinite(length) ? mul(a, 1. / length) : Point{0, 0, 1};
}
struct Texture {
    uint32_t width = 0, height = 0, stride = 0;
    std::vector<uint8_t> rgba;
};

bool decodeBase64(const std::string &encoded, std::vector<uint8_t> &bytes) {
    if (encoded.empty() || encoded.size() % 4 || encoded.size() > 4 * ((4194304u + 2u) / 3u))
        return false;
    auto digit = [](unsigned char c) -> int {
        if (c >= 'A' && c <= 'Z') return c - 'A';
        if (c >= 'a' && c <= 'z') return c - 'a' + 26;
        if (c >= '0' && c <= '9') return c - '0' + 52;
        if (c == '+') return 62;
        if (c == '/') return 63;
        return -1;
    };
    bytes.clear();
    bytes.reserve(encoded.size() / 4 * 3);
    for (size_t i = 0; i < encoded.size(); i += 4) {
        const bool pad2 = encoded[i + 2] == '=', pad3 = encoded[i + 3] == '=';
        const bool last = i + 4 == encoded.size();
        int a = digit(static_cast<unsigned char>(encoded[i]));
        int b = digit(static_cast<unsigned char>(encoded[i + 1]));
        int c = pad2 ? 0 : digit(static_cast<unsigned char>(encoded[i + 2]));
        int d = pad3 ? 0 : digit(static_cast<unsigned char>(encoded[i + 3]));
        if (a < 0 || b < 0 || c < 0 || d < 0 || (pad2 && !pad3) || ((pad2 || pad3) && !last) ||
            (pad2 && (b & 15)) || (pad3 && !pad2 && (c & 3)))
            return false;
        uint32_t value = (uint32_t(a) << 18) | (uint32_t(b) << 12) | (uint32_t(c) << 6) | uint32_t(d);
        bytes.push_back(uint8_t(value >> 16));
        if (!pad2) bytes.push_back(uint8_t(value >> 8));
        if (!pad3) bytes.push_back(uint8_t(value));
    }
    return bytes.size() <= 4194304;
}

uint32_t read32(const std::vector<uint8_t> &bytes, size_t at) {
    return (uint32_t(bytes.at(at)) << 24) | (uint32_t(bytes.at(at + 1)) << 16) |
           (uint32_t(bytes.at(at + 2)) << 8) | bytes.at(at + 3);
}

Texture loadTexture(const std::string &encoded, uint64_t retainedPixelBytes) {
    Texture texture;
    std::vector<uint8_t> png;
    if (!decodeBase64(encoded, png) || png.size() < 33 || read32(png, 8) != 13 ||
        png[12] != 'I' || png[13] != 'H' || png[14] != 'D' || png[15] != 'R')
        return texture;
    gameuipaint::ImageJob job;
    job.key = "asset-preview";
    job.png = std::move(png);
    job.contentWidth = read32(job.png, 16);
    job.contentHeight = read32(job.png, 20);
    auto padded = [](uint32_t value) {
        if (!value || value > gameuipaint::MaxTextureSide) return uint32_t(0);
        uint32_t result = 1;
        while (result < value) result *= 2;
        return result;
    };
    job.width = padded(job.contentWidth);
    job.height = padded(job.contentHeight);
    if (!job.width || !job.height)
        return texture;
    try {
        auto decoded = gameuipaint::decodeImage(job, retainedPixelBytes, false);
        texture.width = job.contentWidth;
        texture.height = job.contentHeight;
        texture.stride = decoded.width;
        texture.rgba = std::move(decoded.rgba);
    } catch (...) {
        texture = {};
    }
    return texture;
}

uint8_t channel(const Texture &texture, double u, double v, size_t component) {
    // Repeat addressing and bilinear filtering match the browser material.
    auto wrap = [](double value) { return value - std::floor(value); };
    double x = wrap(u) * texture.width - .5;
    double y = wrap(v) * texture.height - .5;
    int x0 = int(std::floor(x)), y0 = int(std::floor(y));
    double fx = x - x0, fy = y - y0;
    auto at = [&](int px, int py) -> double {
        px = (px % int(texture.width) + int(texture.width)) % int(texture.width);
        py = (py % int(texture.height) + int(texture.height)) % int(texture.height);
        return texture.rgba[(size_t(py) * texture.stride + size_t(px)) * 4 + component];
    };
    double top = at(x0, y0) * (1 - fx) + at(x0 + 1, y0) * fx;
    double bottom = at(x0, y0 + 1) * (1 - fx) + at(x0 + 1, y0 + 1) * fx;
    return uint8_t(std::clamp(std::lround(top * (1 - fy) + bottom * fy), 0l, 255l));
}

bool finiteNumber(const Json &value, double &result) {
    if (!value.is_number()) return false;
    result = value.get<double>();
    return std::isfinite(result);
}

bool legacyTopLeftOrigin(const Json &model) {
    if (!model.contains("name") || !model.at("name").is_string()) return false;
    std::string name = model.at("name").get<std::string>();
    std::transform(name.begin(), name.end(), name.begin(), [](unsigned char c) { return char(std::tolower(c)); });
    return (name.size() >= 5 && name.compare(name.size() - 5, 5, ".gltf") == 0) ||
           (name.size() >= 4 && name.compare(name.size() - 4, 4, ".glb") == 0);
}

double srgbToLinear(double value) {
    return value <= .04045 ? value / 12.92 : std::pow((value + .055) / 1.055, 2.4);
}

double linearToSrgb(double value) {
    value = std::max(0., value);
    // A compact Reinhard shoulder keeps point-light highlights in the thumbnail
    // visible without changing the material factors or clipping to white.
    value = value / (1. + value);
    return value <= .0031308 ? 12.92 * value : 1.055 * std::pow(value, 1. / 2.4) - .055;
}

Point shade(Point normal, Point albedo, double roughness, double metalness) {
    const Point n = unit(normal), v{0, 0, 1}, l = unit({-.32, -.72, .61});
    const Point h = unit(add(v, l));
    const double nDotL = std::max(0., dot(n, l));
    const double nDotV = std::max(1.e-4, dot(n, v));
    const double nDotH = std::max(0., dot(n, h));
    const double vDotH = std::max(0., dot(v, h));
    const double r = std::clamp(roughness, .045, 1.);
    const double alpha = r * r, alphaSquared = alpha * alpha;
    const double dDenom = nDotH * nDotH * (alphaSquared - 1.) + 1.;
    const double distribution = alphaSquared / (3.14159265358979323846 * dDenom * dDenom + 1.e-12);
    auto smith = [&](double cosine) {
        return 2. * cosine / (cosine + std::sqrt(alphaSquared + (1. - alphaSquared) * cosine * cosine) + 1.e-12);
    };
    const double geometry = smith(nDotL) * smith(nDotV);
    const double fWeight = std::pow(1. - vDotH, 5.);
    Point f0{.04 * (1. - metalness) + albedo.x * metalness,
             .04 * (1. - metalness) + albedo.y * metalness,
             .04 * (1. - metalness) + albedo.z * metalness};
    Point fresnel{f0.x + (1. - f0.x) * fWeight,
                  f0.y + (1. - f0.y) * fWeight,
                  f0.z + (1. - f0.z) * fWeight};
    const double specularScale = distribution * geometry / std::max(1.e-4, 4. * nDotL * nDotV);
    const double diffuseScale = nDotL * (1. - metalness) / 3.14159265358979323846;
    // The fixed preview environment supplies a soft diffuse fill; directional
    // light and the Cook–Torrance GGX term make roughness/metalness observable.
    return {albedo.x * ((1. - fresnel.x) * diffuseScale + .16 * (1. - metalness)) + fresnel.x * specularScale * nDotL * .72,
            albedo.y * ((1. - fresnel.y) * diffuseScale + .16 * (1. - metalness)) + fresnel.y * specularScale * nDotL * .72,
            albedo.z * ((1. - fresnel.z) * diffuseScale + .16 * (1. - metalness)) + fresnel.z * specularScale * nDotL * .72};
}
} // namespace

std::vector<uint8_t> render(const Json &model, const Material &material,
                            uint32_t width, uint32_t height,
                            const std::function<bool()> &cancelled) {
    if (cancelled && cancelled()) return {};
    if (!width || !height || width > 2048 || height > 2048)
        return {};
    std::vector<uint8_t> output(size_t(width) * height * 4);
    for (size_t i = 0; i < output.size(); i += 4) {
        output[i] = 27; output[i + 1] = 32; output[i + 2] = 38; output[i + 3] = 255;
    }
    if (!model.is_object() || !model.contains("vertices") || !model.contains("indices") ||
        !model.at("vertices").is_array() || !model.at("indices").is_array())
        return output;
    const auto &vertices = model.at("vertices"), &indices = model.at("indices");
    if (vertices.size() < 9 || vertices.size() % 3 || indices.size() < 3 || indices.size() % 3 ||
        vertices.size() > 4096 * 3 || indices.size() > 8192 * 3)
        return output;
    const double roughnessFactor = std::isfinite(material.roughness) && material.roughness >= 0 && material.roughness <= 1
        ? material.roughness : .96;
    const double metalnessFactor = std::isfinite(material.metalness) && material.metalness >= 0 && material.metalness <= 1
        ? material.metalness : 0.;
    const double alphaCutoff = std::isfinite(material.alphaCutoff) && material.alphaCutoff >= 0 && material.alphaCutoff <= 1
        ? material.alphaCutoff : .5;
    const std::string alphaMode = material.alphaMode == "OPAQUE" || material.alphaMode == "MASK" || material.alphaMode == "BLEND"
        ? material.alphaMode : "OPAQUE";
    const auto &texcoords = model.contains("texcoords") && model.at("texcoords").is_array()
        ? model.at("texcoords") : Json::array();
    bool validUVs = texcoords.size() == (vertices.size() / 3) * 2;
    std::vector<std::array<double, 2>> uvs;
    if (validUVs) {
        uvs.reserve(texcoords.size() / 2);
        for (size_t i = 0; i < texcoords.size(); i += 2) {
            double u = 0, v = 0;
            if (!finiteNumber(texcoords[i], u) || !finiteNumber(texcoords[i + 1], v)) {
                validUVs = false;
                uvs.clear();
                break;
            }
            uvs.push_back({u, v});
        }
    }
    Texture texture;
    Texture normalTexture, metalRoughnessTexture;
    if (validUVs && (!material.baseColorPNG.empty() || !material.normalPNG.empty() ||
                     !material.metalRoughnessPNG.empty())) {
        if (cancelled && cancelled()) return {};
        if (!material.baseColorPNG.empty()) texture = loadTexture(material.baseColorPNG, 0);
        if (!material.normalPNG.empty()) normalTexture = loadTexture(material.normalPNG, texture.rgba.size());
        if (!material.metalRoughnessPNG.empty())
            metalRoughnessTexture = loadTexture(material.metalRoughnessPNG, texture.rgba.size() + normalTexture.rgba.size());
        if (cancelled && cancelled()) return {};
    }

    const auto &normalValues = model.contains("normals") && model.at("normals").is_array()
        ? model.at("normals") : Json::array();
    bool validNormals = normalValues.size() == vertices.size();
    std::vector<Point> normals;
    if (validNormals) {
        normals.reserve(normalValues.size() / 3);
        for (size_t i = 0; i < normalValues.size(); i += 3) {
            double x = 0, y = 0, z = 0;
            if (!finiteNumber(normalValues[i], x) || !finiteNumber(normalValues[i + 1], y) ||
                !finiteNumber(normalValues[i + 2], z) || std::abs(x) > 1.001 || std::abs(y) > 1.001 || std::abs(z) > 1.001) {
                validNormals = false;
                normals.clear();
                break;
            }
            // Rotate model normals into the same fixed preview basis as positions.
            Point rotated{.83205 * x - .55470 * z,
                          -.23107 * x + .90972 * y - .34661 * z,
                          .50463 * x + .41523 * y + .75695 * z};
            normals.push_back(dot(rotated, rotated) > 1.e-12 ? unit(rotated) : Point{0, 0, 0});
        }
    }

    std::vector<Point> points;
    points.reserve(vertices.size() / 3);
    double minX = std::numeric_limits<double>::infinity(), maxX = -minX;
    double minY = std::numeric_limits<double>::infinity(), maxY = -minY;
    for (size_t i = 0; i < vertices.size(); i += 3) {
        double x = 0, y = 0, z = 0;
        if (!finiteNumber(vertices[i], x) || !finiteNumber(vertices[i + 1], y) || !finiteNumber(vertices[i + 2], z))
            return output;
        Point p{.83205 * x - .55470 * z, -.23107 * x + .90972 * y - .34661 * z,
                .50463 * x + .41523 * y + .75695 * z};
        minX = std::min(minX, p.x); maxX = std::max(maxX, p.x);
        minY = std::min(minY, p.y); maxY = std::max(maxY, p.y);
        points.push_back(p);
    }
    const double availableWidth = std::max(1., double(width - std::min(width, 16u)));
    const double availableHeight = std::max(1., double(height - std::min(height, 16u)));
    const double scale = std::min(availableWidth / std::max(.00001, maxX - minX),
                                  availableHeight / std::max(.00001, maxY - minY));
    if (!std::isfinite(scale) || scale <= 0) return output;
    for (auto &p : points) {
        p.x = width * .5 + (p.x - (maxX + minX) * .5) * scale;
        p.y = height * .5 - (p.y - (maxY + minY) * .5) * scale;
        p.z *= scale;
    }
    std::vector<double> depths(size_t(width) * height, -std::numeric_limits<double>::infinity());
    const bool topLeftOrigin = material.uvOrigin == "top-left" ||
        (material.uvOrigin.empty() && legacyTopLeftOrigin(model));
    for (size_t i = 0; i < indices.size(); i += 3) {
        if (cancelled && cancelled()) return {};
        size_t ia = 0, ib = 0, ic = 0;
        try {
            if (!indices[i].is_number_unsigned() && !indices[i].is_number_integer()) continue;
            if (!indices[i + 1].is_number_unsigned() && !indices[i + 1].is_number_integer()) continue;
            if (!indices[i + 2].is_number_unsigned() && !indices[i + 2].is_number_integer()) continue;
            auto readIndex = [&](const Json &value, size_t &target) {
                if (value.is_number_unsigned()) target = value.get<uint64_t>();
                else {
                    auto signedValue = value.get<int64_t>();
                    if (signedValue < 0) return false;
                    target = size_t(signedValue);
                }
                return target < points.size();
            };
            if (!readIndex(indices[i], ia) || !readIndex(indices[i + 1], ib) || !readIndex(indices[i + 2], ic)) continue;
        } catch (...) { continue; }
        const Point &a = points[ia], &b = points[ib], &c = points[ic];
        const double dx = b.x - a.x, dy = b.y - a.y, dz = b.z - a.z;
        const double ex = c.x - a.x, ey = c.y - a.y, ez = c.z - a.z;
        const double projectedArea = dx * ey - dy * ex;
        const Point face = unit({dy * ez - dz * ey, dz * ex - dx * ez, projectedArea});
        if (std::abs(projectedArea) < 1.e-8) continue;
        Point tangent{1, 0, 0}, bitangent{0, 1, 0};
        if (validUVs) {
            const double du1 = uvs[ib][0] - uvs[ia][0], dv1 = uvs[ib][1] - uvs[ia][1];
            const double du2 = uvs[ic][0] - uvs[ia][0], dv2 = uvs[ic][1] - uvs[ia][1];
            const double determinant = du1 * dv2 - dv1 * du2;
            if (std::abs(determinant) > 1.e-10) {
                tangent = unit(mul(sub(mul({dx, dy, dz}, dv2), mul({ex, ey, ez}, dv1)), 1. / determinant));
                bitangent = unit(mul(sub(mul({ex, ey, ez}, du1), mul({dx, dy, dz}, du2)), 1. / determinant));
            }
        }
        const int x0 = std::max(0, int(std::floor(std::min({a.x, b.x, c.x}))));
        const int x1 = std::min(int(width) - 1, int(std::ceil(std::max({a.x, b.x, c.x}))));
        const int y0 = std::max(0, int(std::floor(std::min({a.y, b.y, c.y}))));
        const int y1 = std::min(int(height) - 1, int(std::ceil(std::max({a.y, b.y, c.y}))));
        for (int y = y0; y <= y1; ++y) {
            if (cancelled && cancelled()) return {};
            for (int x = x0; x <= x1; ++x) {
                const double px = x + .5 - a.x, py = y + .5 - a.y;
                const double u = (px * ey - py * ex) / projectedArea, v = (dx * py - dy * px) / projectedArea;
                if (u < 0 || v < 0 || u + v > 1.) continue;
                const double depth = a.z + u * dz + v * ez;
                const size_t pixel = size_t(y) * width + size_t(x);
                if (depth <= depths[pixel]) continue;
                double red = 145, green = 201, blue = 231, alpha = 1;
                if (texture.width && validUVs) {
                    const double texU = uvs[ia][0] * (1 - u - v) + uvs[ib][0] * u + uvs[ic][0] * v;
                    double texV = uvs[ia][1] * (1 - u - v) + uvs[ib][1] * u + uvs[ic][1] * v;
                    if (!topLeftOrigin) texV = 1 - texV;
                    red = channel(texture, texU, texV, 0);
                    green = channel(texture, texU, texV, 1);
                    blue = channel(texture, texU, texV, 2);
                    alpha = channel(texture, texU, texV, 3) / 255.;
                }
                if (alphaMode == "MASK" && alpha < alphaCutoff) continue;
                depths[pixel] = depth;
                Point albedo{srgbToLinear(red / 255.), srgbToLinear(green / 255.), srgbToLinear(blue / 255.)};
                Point normal = face;
                if (validNormals) {
                    const Point interpolated = add(mul(normals[ia], 1 - u - v), add(mul(normals[ib], u), mul(normals[ic], v)));
                    normal = dot(interpolated, interpolated) > 1.e-12 ? unit(interpolated) : face;
                    if (dot(normal, face) < 0) normal = mul(normal, -1.);
                }
                if (normal.z < 0) normal = mul(normal, -1.);
                if (normalTexture.width && validUVs) {
                    const double texU = uvs[ia][0] * (1 - u - v) + uvs[ib][0] * u + uvs[ic][0] * v;
                    double texV = uvs[ia][1] * (1 - u - v) + uvs[ib][1] * u + uvs[ic][1] * v;
                    if (!topLeftOrigin) texV = 1 - texV;
                    Point mapped{channel(normalTexture, texU, texV, 0) / 127.5 - 1.,
                                 channel(normalTexture, texU, texV, 1) / 127.5 - 1.,
                                 channel(normalTexture, texU, texV, 2) / 127.5 - 1.};
                    mapped = unit(mapped);
                    Point t = unit(sub(tangent, mul(normal, dot(tangent, normal))));
                    Point b = unit(sub(bitangent, mul(normal, dot(bitangent, normal))));
                    normal = unit(add(add(mul(t, mapped.x), mul(b, mapped.y)), mul(normal, mapped.z)));
                }
                double roughness = roughnessFactor, metalness = metalnessFactor;
                if (metalRoughnessTexture.width && validUVs) {
                    const double texU = uvs[ia][0] * (1 - u - v) + uvs[ib][0] * u + uvs[ic][0] * v;
                    double texV = uvs[ia][1] * (1 - u - v) + uvs[ib][1] * u + uvs[ic][1] * v;
                    if (!topLeftOrigin) texV = 1 - texV;
                    roughness *= channel(metalRoughnessTexture, texU, texV, 1) / 255.;
                    metalness *= channel(metalRoughnessTexture, texU, texV, 2) / 255.;
                }
                Point shaded = shade(normal, albedo, roughness, metalness);
                if (alphaMode == "BLEND") {
                    const Point background{srgbToLinear(27. / 255.), srgbToLinear(32. / 255.), srgbToLinear(38. / 255.)};
                    shaded = add(mul(shaded, alpha), mul(background, 1. - alpha));
                }
                const size_t offset = pixel * 4;
                output[offset] = uint8_t(std::clamp(std::lround(linearToSrgb(shaded.x) * 255), 0l, 255l));
                output[offset + 1] = uint8_t(std::clamp(std::lround(linearToSrgb(shaded.y) * 255), 0l, 255l));
                output[offset + 2] = uint8_t(std::clamp(std::lround(linearToSrgb(shaded.z) * 255), 0l, 255l));
                output[offset + 3] = 255;
            }
        }
    }
    return output;
}
} // namespace meshthumbnail
