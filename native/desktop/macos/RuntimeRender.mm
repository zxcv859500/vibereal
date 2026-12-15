#import "RuntimeRender.h"
#include "../windows/vendor/json.hpp"
#include "../shared/runtime_catalog.hpp"

using runtimecatalog::Json;
using runtimecatalog::State;
using runtimecatalog::Catalog;
using runtimecatalog::CatalogPtr;
using runtimecatalog::ResourceView;
using runtimecatalog::require;
using runtimecatalog::fields;
using runtimecatalog::integer;
static Json jsonObject(id value) {
    // Re-encoding with NSJSONSerialization can turn NSNumber(double 1.0) into
    // JSON integer 1. Preserve wire numeric categories for the strict validator.
    if (value == NSNull.null) return nullptr;
    if ([value isKindOfClass:NSString.class]) {
        NSData *bytes = [value dataUsingEncoding:NSUTF8StringEncoding];
        require(bytes != nil, "runtime UTF-8 string");
        return std::string(static_cast<const char *>(bytes.bytes), bytes.length);
    }
    if ([value isKindOfClass:NSNumber.class]) {
        if (CFGetTypeID((__bridge CFTypeRef)value) == CFBooleanGetTypeID()) return bool([value boolValue]);
        if (CFNumberIsFloatType((__bridge CFNumberRef)value)) return [value doubleValue];
        const char *type = [value objCType];
        if (*type == 'Q' || *type == 'L' || *type == 'I' || *type == 'S' || *type == 'C') return uint64_t([value unsignedLongLongValue]);
        return int64_t([value longLongValue]);
    }
    if ([value isKindOfClass:NSArray.class]) {
        Json result = Json::array();
        for (id item in value) result.push_back(jsonObject(item));
        return result;
    }
    if ([value isKindOfClass:NSDictionary.class]) {
        Json result = Json::object();
        for (id key in value) {
            require([key isKindOfClass:NSString.class], "runtime object key");
            result[jsonObject(key).get<std::string>()] = jsonObject(value[key]);
        }
        return result;
    }
    throw std::runtime_error("runtime JSON value required");
}
static NSString *message(const std::exception &error) {
    return [NSString stringWithUTF8String:error.what()] ?: @"실행 화면 자료를 준비하지 못했습니다.";
}

@implementation VRRuntimeRender {
    State _state;
    CatalogPtr _awaiting, _pending, _published;
    NSArray *_awaitingParts, *_pendingParts, *_publishedParts;
    id _pendingResources, _publishedResources;
    NSArray<NSDictionary *> *_draws;
    NSArray<NSDictionary *> *_lights;
    NSArray<NSNumber *> *_cameraFocus;
    NSString *_theme;
    NSUInteger _serial;
    NSUInteger _legacySerial;
    NSArray *_legacyParts;
    void (^_completion)(BOOL, NSString *);
    id (^_upload)(NSArray *, NSString **);
    void (^_release)(id);
    void (^_wait)(void (^)(BOOL, NSString *));
    void (^_publish)(void);
}
- (instancetype)initWithUpload:(id (^)(NSArray *, NSString **))upload
                       release:(void (^)(id))release
                          wait:(void (^)(void (^)(BOOL, NSString *)))wait
                       publish:(void (^)(void))publish {
    if ((self = [super init])) {
        _upload = [upload copy]; _release = [release copy];
        _wait = [wait copy]; _publish = [publish copy];
    }
    return self;
}
- (BOOL)hasCatalog { return bool(_awaiting) || bool(_pending) || bool(_published) || _legacyParts != nil; }
- (BOOL)hasPublishedFrame { return bool(_published); }
- (id)resources { return _publishedResources; }
- (NSArray *)draws { return _draws; }
- (NSArray *)lights { return _lights; }
- (NSArray *)cameraFocus { return _cameraFocus; }
- (NSString *)theme { return _theme; }
- (NSDictionary *)currentToken {
    const auto catalog = _awaiting ? _awaiting : _pending ? _pending : _published;
    return catalog ? @{@"visitEpoch":[NSString stringWithUTF8String:catalog->epoch.c_str()],
                       @"resourceRevision":@(catalog->revision)} : nil;
}
- (void)dropPending {
    if (_pendingResources) _release(_pendingResources);
    _pendingResources = nil; _pendingParts = nil; _pending.reset();
}
- (void)dropAwaiting {
    ++_serial; _awaiting.reset(); _awaitingParts = nil; _completion = nil;
}
- (BOOL)bytes:(NSArray *)parts match:(const Catalog &)catalog {
    NSArray *existing = _awaiting.get() == &catalog ? _awaitingParts :
        _pending.get() == &catalog ? _pendingParts : _published.get() == &catalog ? _publishedParts : nil;
    if (!existing || existing.count != parts.count) return NO;
    for (NSUInteger i = 0; i < parts.count; ++i)
        if (![existing[i][@"id"] isEqual:parts[i][@"id"]] ||
            ![existing[i][@"bytes"] isEqualToData:parts[i][@"bytes"]] ||
            !((existing[i][@"pbr"] || parts[i][@"pbr"]) ? [existing[i][@"pbr"] isEqual:parts[i][@"pbr"]] : YES) ||
            !((existing[i][@"baseColorPNG"] || parts[i][@"baseColorPNG"]) ? [existing[i][@"baseColorPNG"] isEqualToData:parts[i][@"baseColorPNG"]] : YES) ||
            !((existing[i][@"baseColorWidth"] || parts[i][@"baseColorWidth"]) ? [existing[i][@"baseColorWidth"] isEqual:parts[i][@"baseColorWidth"]] : YES) ||
            !((existing[i][@"baseColorHeight"] || parts[i][@"baseColorHeight"]) ? [existing[i][@"baseColorHeight"] isEqual:parts[i][@"baseColorHeight"]] : YES) ||
            !((existing[i][@"baseColorUVOrigin"] || parts[i][@"baseColorUVOrigin"]) ? [existing[i][@"baseColorUVOrigin"] isEqual:parts[i][@"baseColorUVOrigin"]] : YES) ||
            !((existing[i][@"normalPNG"] || parts[i][@"normalPNG"]) ? [existing[i][@"normalPNG"] isEqualToData:parts[i][@"normalPNG"]] : YES) ||
            !((existing[i][@"normalWidth"] || parts[i][@"normalWidth"]) ? [existing[i][@"normalWidth"] isEqual:parts[i][@"normalWidth"]] : YES) ||
            !((existing[i][@"normalHeight"] || parts[i][@"normalHeight"]) ? [existing[i][@"normalHeight"] isEqual:parts[i][@"normalHeight"]] : YES) ||
            !((existing[i][@"normalUVOrigin"] || parts[i][@"normalUVOrigin"]) ? [existing[i][@"normalUVOrigin"] isEqual:parts[i][@"normalUVOrigin"]] : YES) ||
            !((existing[i][@"metalRoughnessPNG"] || parts[i][@"metalRoughnessPNG"]) ? [existing[i][@"metalRoughnessPNG"] isEqualToData:parts[i][@"metalRoughnessPNG"]] : YES) ||
            !((existing[i][@"metalRoughnessWidth"] || parts[i][@"metalRoughnessWidth"]) ? [existing[i][@"metalRoughnessWidth"] isEqual:parts[i][@"metalRoughnessWidth"]] : YES) ||
            !((existing[i][@"metalRoughnessHeight"] || parts[i][@"metalRoughnessHeight"]) ? [existing[i][@"metalRoughnessHeight"] isEqual:parts[i][@"metalRoughnessHeight"]] : YES) ||
            !((existing[i][@"metalRoughnessUVOrigin"] || parts[i][@"metalRoughnessUVOrigin"]) ? [existing[i][@"metalRoughnessUVOrigin"] isEqual:parts[i][@"metalRoughnessUVOrigin"]] : YES) ||
            ((existing[i][@"indexBytes"] || parts[i][@"indexBytes"]) &&
             ![existing[i][@"indexBytes"] isEqualToData:parts[i][@"indexBytes"]])) return NO;
    return YES;
}
- (void)uploadAwaiting:(NSUInteger)serial {
    if (serial != _serial || !_awaiting) return;
    const auto catalog = _awaiting;
    NSArray *parts = _awaitingParts;
    void (^completion)(BOOL, NSString *) = _completion;
    id bundle = nil;
    try {
        NSString *error = nil;
        bundle = _upload(parts, &error);
        if (!bundle) {
            _state.rejectPrepare(catalog->epoch, catalog->revision);
            [self dropAwaiting];
            if (completion) completion(NO, error ?: @"GPU 메시 자원을 준비하지 못했습니다.");
            return;
        }
        _state.acceptPrepared(catalog);
        _pending = catalog; _pendingParts = parts; _pendingResources = bundle;
        [self dropAwaiting];
        if (completion) completion(YES, nil);
    } catch (const std::exception &error) {
        if (bundle) _release(bundle);
        _state.rejectPrepare(catalog->epoch, catalog->revision);
        [self dropAwaiting];
        if (completion) completion(NO, message(error));
    }
}
- (void)prepare:(NSDictionary *)packet completion:(void (^)(BOOL, NSString *))completion {
    NSAssert(NSThread.isMainThread, @"Runtime prepare on main thread");
    ++_legacySerial; _legacyParts = nil;
    try {
        NSArray *parts = packet[@"parts"];
        require([parts isKindOfClass:NSArray.class], "runtime decoded parts required");
        std::vector<ResourceView> views;
        views.reserve(parts.count);
        for (NSDictionary *part in parts) {
            require([part isKindOfClass:NSDictionary.class] && [part[@"id"] isKindOfClass:NSString.class] &&
                    [part[@"bytes"] isKindOfClass:NSData.class], "runtime decoded resource required");
            NSData *bytes = part[@"bytes"];
            NSDictionary *pbr = [part[@"pbr"] isKindOfClass:NSDictionary.class] ? part[@"pbr"] : nil;
            const bool baseTextured=pbr&&[pbr[@"baseColorTextureId"] isKindOfClass:NSString.class];
            const bool normalTextured=pbr&&[pbr[@"normalTextureId"] isKindOfClass:NSString.class];
            const bool metalRoughnessTextured=pbr&&[pbr[@"metalRoughnessTextureId"] isKindOfClass:NSString.class];
            viewportalpha::Mode alphaMode=viewportalpha::Mode::Opaque;
            if(pbr&&[pbr[@"alphaMode"] isKindOfClass:NSString.class])require(viewportalpha::parse([[pbr[@"alphaMode"] description] UTF8String],alphaMode),"runtime alpha mode");
            const float alphaCutoff=pbr&&[pbr[@"alphaCutoff"] isKindOfClass:NSNumber.class]?[pbr[@"alphaCutoff"] floatValue]:.5f;
            const bool textured=baseTextured||normalTextured||metalRoughnessTextured;
            const size_t stride = textured ? 11 : pbr ? 9 : 6;
            require(bytes.length % (stride * sizeof(float)) == 0, "runtime vertex byte size");
            NSData *indices = part[@"indexBytes"];
            require(!indices || ([indices isKindOfClass:NSData.class] && indices.length % 12 == 0), "runtime index byte size");
            views.push_back({[part[@"id"] UTF8String], static_cast<const float *>(bytes.bytes), bytes.length / (stride * sizeof(float)),
                indices ? static_cast<const uint32_t *>(indices.bytes) : nullptr, indices.length / 4, stride, bool(pbr),
                pbr ? [pbr[@"roughness"] floatValue] : .96f, pbr ? [pbr[@"metalness"] floatValue] : 0.f,
                baseTextured ? [pbr[@"baseColorTextureId"] UTF8String] : "",
                normalTextured ? [pbr[@"normalTextureId"] UTF8String] : "",
                metalRoughnessTextured ? [pbr[@"metalRoughnessTextureId"] UTF8String] : "",alphaMode,alphaCutoff});
        }
        NSMutableDictionary *header = [packet mutableCopy]; [header removeObjectForKey:@"parts"];
        const auto catalog = _state.planPrepare(jsonObject(header), views, [&](const Catalog &existing) {
            return bool([self bytes:parts match:existing]);
        });
        if (!_state.beginPrepare(catalog)) {
            // A duplicate during asynchronous upload shares the original ACK;
            // already GPU-ready/published duplicates can acknowledge immediately.
            if (_awaiting != catalog && completion) completion(YES, nil);
            return;
        }
        [self dropAwaiting]; [self dropPending];
        _awaiting = catalog; _awaitingParts = parts; _completion = [completion copy];
        const NSUInteger serial = _serial;
        __weak VRRuntimeRender *weak = self;
        _wait(^(BOOL ok, NSString *failure) {
            VRRuntimeRender *renderer = weak;
            if (!renderer || renderer->_serial != serial || !renderer->_awaiting) return;
            if (ok) [renderer uploadAwaiting:serial];
            else {
                const auto pending = renderer->_awaiting;
                void (^done)(BOOL, NSString *) = renderer->_completion;
                renderer->_state.rejectPrepare(pending->epoch, pending->revision);
                [renderer dropAwaiting];
                if (done) done(NO, failure ?: @"이전 GPU 작업을 완료하지 못했습니다.");
            }
        });
    } catch (const std::exception &error) {
        // planPrepare consumes a valid failed token and invalidates its stage.
        // Malformed data rejected before that call still consumes valid tokens.
        try { _state.rejectPrepare(runtimecatalog::id(jsonObject(packet[@"visitEpoch"] ?: NSNull.null)),
                                   integer(jsonObject(packet[@"resourceRevision"] ?: NSNull.null), 1)); }
        catch (...) {}
        if (!_state.pending()) [self dropPending];
        if (!_state.preparing()) [self dropAwaiting];
        if (completion) completion(NO, message(error));
    }
}
- (NSInteger)validateFrame:(NSDictionary *)frame error:(NSString **)error {
    try {return _state.planFrame(jsonObject(frame))?1:0;}
    catch(const std::exception &failure){if(error)*error=message(failure);return -1;}
}
- (NSInteger)applyFrame:(NSDictionary *)frame error:(NSString **)error {
    NSAssert(NSThread.isMainThread, @"Runtime frame on main thread");
    try {
        const auto plan = _state.planFrame(jsonObject(frame));
        if (!plan) return 0;
        const BOOL replace = plan->catalog != _published;
        id resources = plan->catalog == _pending ? _pendingResources :
                       plan->catalog == _published ? _publishedResources : nil;
        require(resources != nil, "runtime frame GPU catalog missing");
        NSMutableArray *draws = [NSMutableArray arrayWithCapacity:plan->draws.size()];
        for (const auto &draw : plan->draws)
            [draws addObject:@{@"resource":@(draw.resource), @"actorId":[NSString stringWithUTF8String:draw.actorId.c_str()],
                @"generation":@(draw.generation), @"matrix":[NSData dataWithBytes:draw.matrix.data() length:64]}];
        NSMutableArray *lights = [NSMutableArray arrayWithCapacity:plan->lights.size()];
        for(const auto &light:plan->lights){
            NSMutableArray *position=[NSMutableArray arrayWithCapacity:3],*direction=[NSMutableArray arrayWithCapacity:3],*color=[NSMutableArray arrayWithCapacity:3];
            for(size_t i=0;i<3;++i){[position addObject:@(light.position[i])];[direction addObject:@(light.direction[i])];[color addObject:@(light.color[i])];}
            [lights addObject:@{@"objectId":[NSString stringWithUTF8String:light.objectId.c_str()],@"kind":[NSString stringWithUTF8String:light.kind.c_str()],@"position":position,@"direction":direction,@"color":color,@"intensity":@(light.intensity),@"distance":@(light.distance),@"angle":@(light.angle),@"penumbra":@(light.penumbra),@"decay":@(light.decay),@"castShadow":@(light.castShadow),@"shadowResolution":@(light.shadowResolution)}];
        }
        NSArray *focus = @[@(plan->cameraFocus[0]), @(plan->cameraFocus[1]), @(plan->cameraFocus[2])];
        NSString *theme = [NSString stringWithUTF8String:plan->catalog->theme.c_str()];
        _state.commitFrame(plan);
        // Everything that can reject or allocate is complete. The publication
        // hook only records the previous Metal command before the pointer swap.
        if (replace) _publish();
        id previous = _publishedResources;
        _publishedResources = resources; _published = plan->catalog;
        if (replace) {
            _publishedParts = _pendingParts;
            _pendingResources = nil; _pendingParts = nil; _pending.reset();
        }
        _draws = draws; _lights=lights; _cameraFocus = focus; _theme = theme;
        if (replace && previous) _release(previous);
        return 1;
    } catch (const std::exception &failure) {
        if (error) *error = message(failure);
        return -1;
    }
}
- (BOOL)cancel:(NSDictionary *)packet error:(NSString **)error {
    try {
        const auto value = jsonObject(packet);
        fields(value, {"type", "visitEpoch", "resourceRevision"}, {"type", "visitEpoch", "resourceRevision"});
        require(value.at("type") == "runtimeCancel", "runtime cancel type");
        if (_state.cancel(runtimecatalog::id(value.at("visitEpoch")), integer(value.at("resourceRevision"), 1))) {
            [self dropAwaiting]; [self dropPending];
        }
        return YES;
    } catch (const std::exception &failure) {
        if (error) *error = message(failure);
        return NO;
    }
}
- (void)invalidate {
    const auto catalog = _awaiting ? _awaiting : _pending ? _pending : _published;
    if (catalog) _state.cancel(catalog->epoch, catalog->revision);
    [self dropAwaiting]; [self dropPending];
}
- (void)invalidateAll { [self invalidate]; ++_legacySerial; _legacyParts = nil; }
- (void)clearPublished {
    _state.clear();
    if (_publishedResources) _release(_publishedResources);
    _publishedResources = nil; _publishedParts = nil; _published.reset();
    _draws = nil; _lights=nil; _cameraFocus = nil; _theme = nil;
}
- (void)clear { [self invalidateAll]; [self clearPublished]; }
- (void)installLegacyParts:(NSArray *)parts completion:(void (^)(id, NSString *))completion {
    // A later state(false)/runtimeCancel must not discard this pending editor
    // restoration. Only another geometry request or connection shutdown replaces it.
    [self invalidate];
    const NSUInteger serial = ++_legacySerial;
    _legacyParts = parts;
    __weak VRRuntimeRender *weak = self;
    _wait(^(BOOL ok, NSString *failure) {
        VRRuntimeRender *renderer = weak;
        if (!renderer || renderer->_legacySerial != serial || !renderer->_legacyParts) return;
        NSArray *input = renderer->_legacyParts;
        renderer->_legacyParts = nil;
        if (!ok) { if (completion) completion(nil, failure ?: @"이전 GPU 작업을 완료하지 못했습니다."); return; }
        NSString *error = nil;
        id resources = renderer->_upload(input, &error);
        if (!resources) { if (completion) completion(nil, error); return; }
        renderer->_publish();
        [renderer clearPublished];
        if (completion) completion(resources, nil);
        else renderer->_release(resources);
    });
}
@end
