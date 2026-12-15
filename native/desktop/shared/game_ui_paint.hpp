#pragma once
#include "../windows/vendor/json.hpp"
#include <array>
#include <cstdint>
#include <string>
#include <vector>

// Immutable, device-independent preparation for the native 2D compositor.
// Source projection coordinates already include layout scale. No tree layout
// is repeated here. UI GPU buffers are top-down premultiplied RGBA8 (UNORM).
namespace gameuipaint {
using Json = nlohmann::json;
constexpr uint64_t MaxResidentBytes = 32u * 1024u * 1024u;
// Includes PNG inflate/unfilter scratch and retained prepared pixel buffers.
// OS font caches and driver-internal copies are not application-owned buffers.
constexpr uint64_t MaxWorkingPixelBytes = 128u * 1024u * 1024u;
constexpr uint32_t MaxTextureSide = 2048;
constexpr uint32_t TextTileSide = 1024;
struct Rect { double x=0, y=0, width=0, height=0; };
struct Vertex {
    // x/y are final NDC: left=-1, right=+1, top=+1, bottom=-1.
    // UV v=0 is the first/top pixel row. Tint is premultiplied RGBA.
    float x=0, y=0, u=0, v=0, r=1, g=1, b=1, a=1;
};
struct Draw {
    // Empty key means a solid quad; no texture allocation is necessary.
    std::string texture;
    std::array<Vertex,6> vertices;
};
struct ImageJob {
    std::string key, imageID;
    uint32_t contentWidth=0, contentHeight=0, width=0, height=0;
    std::vector<uint8_t> png;
};
struct TextJob {
    std::string key, nodeID, text, align;
    bool wrap=false;
    // All lengths below are final physical pixels. Do not multiply by DPI or
    // projection.scale again. Rasterize white coverage into transparent RGBA.
    double fontSize=0, layoutWidth=0, layoutHeight=0;
    // Tile origin relative to the full text layout's top-left, in pixels.
    // Draw the same full layout at (-offsetX,-offsetY) for every tile; never
    // wrap or align against a tile's contentWidth instead of layoutWidth.
    double offsetX=0, offsetY=0;
    uint32_t contentWidth=0, contentHeight=0, width=0, height=0;
};
struct PixelBuffer {
    std::string key;
    uint32_t width=0, height=0;
    // Tightly packed, width*4 stride. width/height include POT padding.
    std::vector<uint8_t> rgba;
};
struct Plan {
    uint32_t pixelWidth=0, pixelHeight=0;
    double width=0, height=0, density=0;
    Rect viewport;
    uint64_t textureBytes=0;
    std::vector<Draw> draws;
    std::vector<ImageJob> images;
    std::vector<TextJob> texts;
};

// images is the immutable state.gameUI.images snapshot captured at the same
// project/draft revision as projection. No cross-generation texture cache.
Plan prepare(const Json &projection, const Json &images,
             uint32_t pixelWidth, uint32_t pixelHeight);
// Runtime stacking order is the input order. Projections use projectScreen's
// unchanged six-field shape and must share logical viewport and scale. Text
// keys include screen identity; shared image IDs are uploaded once. Empty
// screens produce an empty pixel-sized plan. Inputs are never modified.
Plan prepareScreens(const Json &projections, const Json &images,
                    uint32_t pixelWidth, uint32_t pixelHeight);

// Decode/shaping providers return only contentWidth*contentHeight RGBA pixels.
// UI callers validate premultiplication; material-data callers preserve their
// channel values. Both extend the last pixel/row into POT padding.
PixelBuffer pad(const std::string &key, uint32_t contentWidth, uint32_t contentHeight,
                const std::vector<uint8_t> &rgba, bool premultiplied = true);
// Canonical PNG conversion shared by every platform: ignore color profiles
// and use the high byte of 16-bit channels. UI GPU textures premultiply alpha;
// material maps retain unassociated RGB so alpha and PBR data channels remain distinct.
// retainedPixelBytes is the completed buffers still owned by this preparation.
PixelBuffer decodeImage(const ImageJob &, uint64_t retainedPixelBytes = 0, bool premultiplyAlpha = true);
// Native PBR base-color images use the same bounded PNG decoder but retain
// authored rows and unassociated RGBA for sRGB GPU upload. The result's row 0
// is the authored UV origin, so every graphics API samples the same UV data.
PixelBuffer decodeMaterialPNG(const std::string &key, const std::vector<uint8_t> &png,
                              uint32_t expectedWidth, uint32_t expectedHeight,
                              const std::string &uvOrigin, uint64_t retainedPixelBytes = 0);
void validate(const Plan &, const std::vector<PixelBuffer> &);
} // namespace gameuipaint
