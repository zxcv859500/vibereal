#import "ModelThumbnail.h"
#include <algorithm>
#include <array>
#include <cmath>
#include <limits>
#include <vector>

// Render a two-sided studio preview from the OBJ triangles. This runs on the
// asset browser's background queue and never changes the level camera.
NSBitmapImageRep *VRModelThumbnail(NSDictionary *mesh) {
    NSArray<NSNumber *> *xyz = mesh[@"vertices"], *indices = mesh[@"indices"];
    if (xyz.count < 9 || xyz.count % 3 || indices.count < 3 || indices.count % 3)
        return nil;
    using Point = std::array<float, 3>;
    constexpr int width = 220, height = 144;
    std::vector<Point> points;
    points.reserve(xyz.count / 3);
    float minX = INFINITY, maxX = -INFINITY, minY = INFINITY, maxY = -INFINITY;
    for (NSUInteger i = 0; i < xyz.count; i += 3) {
        float x = xyz[i].floatValue, y = xyz[i + 1].floatValue, z = xyz[i + 2].floatValue;
        float side = .849f * x - .528f * z, forward = .528f * x + .849f * z;
        float up = .943f * y - .334f * forward, depth = .334f * y + .943f * forward;
        minX = std::min(minX, side);
        maxX = std::max(maxX, side);
        minY = std::min(minY, up);
        maxY = std::max(maxY, up);
        points.push_back({side, up, depth});
    }
    float scale =
        std::min(width * .85f / std::max(.0001f, maxX - minX), height * .87f / std::max(.0001f, maxY - minY));
    for (Point &p : points) {
        p[0] = width * .5f + (p[0] - (minX + maxX) * .5f) * scale;
        p[1] = height * .5f - (p[1] - (minY + maxY) * .5f) * scale;
        p[2] *= scale;
    }
    NSBitmapImageRep *bitmap = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL
                                                                       pixelsWide:width
                                                                       pixelsHigh:height
                                                                    bitsPerSample:8
                                                                  samplesPerPixel:4
                                                                         hasAlpha:YES
                                                                         isPlanar:NO
                                                                   colorSpaceName:NSDeviceRGBColorSpace
                                                                      bytesPerRow:width * 4
                                                                     bitsPerPixel:32];
    uint8_t *pixels = bitmap.bitmapData;
    if (!pixels)
        return nil;
    memset(pixels, 0, width * height * 4);
    std::vector<float> zbuffer(width * height, -std::numeric_limits<float>::infinity());
    for (NSUInteger i = 0; i < indices.count; i += 3) {
        NSUInteger ia = indices[i].unsignedIntegerValue, ib = indices[i + 1].unsignedIntegerValue,
                   ic = indices[i + 2].unsignedIntegerValue;
        if (std::max({ia, ib, ic}) >= points.size())
            continue;
        const Point &a = points[ia], &b = points[ib], &c = points[ic];
        float dx = b[0] - a[0], dy = b[1] - a[1], dz = b[2] - a[2], ex = c[0] - a[0], ey = c[1] - a[1],
              ez = c[2] - a[2];
        float nx = dy * ez - dz * ey, ny = dz * ex - dx * ez, nz = dx * ey - dy * ex;
        if (std::abs(nz) < 1.e-6f)
            continue;
        float inv = 1.f / nz, sign = nz < 0 ? -1.f : 1.f;
        float light = std::max(0.f, sign * (-.50f * nx - .68f * ny + .535f * nz) /
                                        std::sqrt(nx * nx + ny * ny + nz * nz));
        float shade = .44f + .56f * light;
        int loX = std::max(0, (int)std::floor(std::min({a[0], b[0], c[0]})));
        int hiX = std::min(width - 1, (int)std::ceil(std::max({a[0], b[0], c[0]})));
        int loY = std::max(0, (int)std::floor(std::min({a[1], b[1], c[1]})));
        int hiY = std::min(height - 1, (int)std::ceil(std::max({a[1], b[1], c[1]})));
        for (int py = loY; py <= hiY; ++py)
            for (int px = loX; px <= hiX; ++px) {
                float sx = px + .5f - a[0], sy = py + .5f - a[1];
                float u = (sx * ey - sy * ex) * inv, v = (dx * sy - dy * sx) * inv;
                if (u < 0 || v < 0 || u + v > 1)
                    continue;
                float z = a[2] + u * dz + v * ez;
                int k = py * width + px;
                if (z <= zbuffer[k])
                    continue;
                zbuffer[k] = z;
                pixels[4 * k] = 188 * shade;
                pixels[4 * k + 1] = 210 * shade;
                pixels[4 * k + 2] = 229 * shade;
                pixels[4 * k + 3] = 255;
            }
    }
    return bitmap;
}
