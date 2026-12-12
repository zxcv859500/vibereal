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

Texture loadTexture(const std::string &encoded) {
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
        auto decoded = gameuipaint::decodeImage(job);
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
} // namespace

std::vector<uint8_t> render(const Json &model, const std::string &baseColorPNG,
                            const std::string &uvOrigin, uint32_t width, uint32_t height,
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
    if (validUVs && !baseColorPNG.empty()) {
        if (cancelled && cancelled()) return {};
        texture = loadTexture(baseColorPNG);
        if (cancelled && cancelled()) return {};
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
    const bool topLeftOrigin = uvOrigin == "top-left" || (uvOrigin.empty() && legacyTopLeftOrigin(model));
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
        const double nx = dy * ez - dz * ey, ny = dz * ex - dx * ez, nz = dx * ey - dy * ex;
        if (std::abs(nz) < 1.e-8) continue;
        const double norm = std::sqrt(nx * nx + ny * ny + nz * nz);
        if (!norm) continue;
        const double light = .47 + .49 * std::max(0., (-.32 * nx - .72 * ny + .61 * nz) * (nz < 0 ? -1. : 1.) / norm);
        const int x0 = std::max(0, int(std::floor(std::min({a.x, b.x, c.x}))));
        const int x1 = std::min(int(width) - 1, int(std::ceil(std::max({a.x, b.x, c.x}))));
        const int y0 = std::max(0, int(std::floor(std::min({a.y, b.y, c.y}))));
        const int y1 = std::min(int(height) - 1, int(std::ceil(std::max({a.y, b.y, c.y}))));
        for (int y = y0; y <= y1; ++y) {
            if (cancelled && cancelled()) return {};
            for (int x = x0; x <= x1; ++x) {
                const double px = x + .5 - a.x, py = y + .5 - a.y;
                const double u = (px * ey - py * ex) / nz, v = (dx * py - dy * px) / nz;
                if (u < 0 || v < 0 || u + v > 1.) continue;
                const double depth = a.z + u * dz + v * ez;
                const size_t pixel = size_t(y) * width + size_t(x);
                if (depth <= depths[pixel]) continue;
                depths[pixel] = depth;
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
                const size_t offset = pixel * 4;
                output[offset] = uint8_t(std::clamp(std::lround(red * light + 27 * (1 - alpha)), 0l, 255l));
                output[offset + 1] = uint8_t(std::clamp(std::lround(green * light + 32 * (1 - alpha)), 0l, 255l));
                output[offset + 2] = uint8_t(std::clamp(std::lround(blue * light + 38 * (1 - alpha)), 0l, 255l));
                output[offset + 3] = 255;
            }
        }
    }
    return output;
}
} // namespace meshthumbnail
