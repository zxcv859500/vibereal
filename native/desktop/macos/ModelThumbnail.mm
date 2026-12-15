#import "ModelThumbnail.h"
#import "../shared/mesh_thumbnail.hpp"
#include <cstring>
#include <string>
#include <utility>
#include <vector>

namespace {
std::string utf8(NSString *value) {
    const char *bytes = value.UTF8String;
    return bytes ? std::string(bytes) : std::string{};
}

meshthumbnail::Json modelJSON(NSDictionary *mesh) {
    meshthumbnail::Json model = meshthumbnail::Json::object();
    NSArray<NSNumber *> *vertices = [mesh[@"vertices"] isKindOfClass:NSArray.class] ? mesh[@"vertices"] : @[];
    NSArray<NSNumber *> *indices = [mesh[@"indices"] isKindOfClass:NSArray.class] ? mesh[@"indices"] : @[];
    NSArray<NSNumber *> *normals = [mesh[@"normals"] isKindOfClass:NSArray.class] ? mesh[@"normals"] : @[];
    NSArray<NSNumber *> *texcoords = [mesh[@"texcoords"] isKindOfClass:NSArray.class] ? mesh[@"texcoords"] : @[];
    std::vector<double> vertexValues, normalValues, uvValues;
    std::vector<size_t> indexValues;
    vertexValues.reserve(vertices.count); normalValues.reserve(normals.count); indexValues.reserve(indices.count); uvValues.reserve(texcoords.count);
    for (NSNumber *number in vertices) vertexValues.push_back(number.doubleValue);
    for (NSNumber *number in normals) normalValues.push_back(number.doubleValue);
    for (NSNumber *number in indices) indexValues.push_back(number.unsignedLongLongValue);
    for (NSNumber *number in texcoords) uvValues.push_back(number.doubleValue);
    model["vertices"] = std::move(vertexValues);
    model["normals"] = std::move(normalValues);
    model["indices"] = std::move(indexValues);
    model["texcoords"] = std::move(uvValues);
    NSString *name = [mesh[@"name"] isKindOfClass:NSString.class] ? mesh[@"name"] : @"";
    model["name"] = utf8(name);
    return model;
}
} // namespace

NSBitmapImageRep *VRModelThumbnail(NSDictionary *mesh, NSDictionary *material,
                                   BOOL (^cancelled)(void)) {
    constexpr int width = 220, height = 144;
    std::vector<uint8_t> pixels;
    try {
        meshthumbnail::Material pbr;
        pbr.baseColorPNG = utf8([material[@"baseColorPNG"] isKindOfClass:NSString.class] ? material[@"baseColorPNG"] : @"");
        pbr.normalPNG = utf8([material[@"normalPNG"] isKindOfClass:NSString.class] ? material[@"normalPNG"] : @"");
        pbr.metalRoughnessPNG = utf8([material[@"metalRoughnessPNG"] isKindOfClass:NSString.class] ? material[@"metalRoughnessPNG"] : @"");
        pbr.uvOrigin = utf8([material[@"uvOrigin"] isKindOfClass:NSString.class] ? material[@"uvOrigin"] : @"");
        if ([material[@"roughness"] isKindOfClass:NSNumber.class]) pbr.roughness = [material[@"roughness"] doubleValue];
        if ([material[@"metalness"] isKindOfClass:NSNumber.class]) pbr.metalness = [material[@"metalness"] doubleValue];
        pbr.alphaMode = utf8([material[@"alphaMode"] isKindOfClass:NSString.class] ? material[@"alphaMode"] : @"OPAQUE");
        if ([material[@"alphaCutoff"] isKindOfClass:NSNumber.class]) pbr.alphaCutoff = [material[@"alphaCutoff"] doubleValue];
        pixels = meshthumbnail::render(modelJSON(mesh), pbr, width, height,
                                       [&] { return cancelled && cancelled(); });
    } catch (...) {
        return nil;
    }
    if (pixels.size() != size_t(width) * height * 4)
        return nil;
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
    if (!bitmap.bitmapData)
        return nil;
    memcpy(bitmap.bitmapData, pixels.data(), pixels.size());
    return bitmap;
}
