#import "HostBridge.h"
#import "HostBridgeJSON.h"
#import <errno.h>
#import <fcntl.h>
#import <math.h>
#import <poll.h>
#import <time.h>
#import <unistd.h>

static const NSUInteger RequestBytes = 25165824, MessageBytes = 67108864, PendingBytes = 100663296,
                        SendBytes = 67108864, PendingCount = 64;
static const uint64_t MaxInteger = 9007199254740991ULL;
static double now(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return t.tv_sec + t.tv_nsec / 1e9;
}
static NSArray *features(void) {
    return @[ @"scene.v12", @"mesh.v2", @"mesh.indexed.v1", @"mesh.pbr.textureMaps.v1", @"mesh.pbr.alphaMode.v1", @"behavior.v7", @"input.edges.v1", @"heartbeat.v1",@"prefabs.v1",
              @"runtime.registry.v1", @"mesh.catalog.v1", @"runtime.pbr.v1", @"runtime.pbr.baseColorTexture.v1", @"runtime.pbr.normalMap.v1", @"runtime.pbr.metalRoughnessMap.v1", @"game.ui.runtime.v1", @"runtime.debugger.v1" ];
}
static NSDictionary *limits(void) {
    return @{
        @"requestBytes" : @(RequestBytes),
        @"messageBytes" : @(MessageBytes),
        @"pendingMessages" : @64,
        @"pendingBytes" : @(PendingBytes),
        @"sendPendingBytes" : @(SendBytes),
        @"heartbeatMs" : @2000,
        @"timeoutMs" : @10000,
        @"handshakeMs" : @5000,
        @"writeTimeoutMs" : @5000
    };
}
static BOOL integer(id n, uint64_t *v) {
    if (![n isKindOfClass:NSNumber.class] || CFGetTypeID((__bridge CFTypeRef)n) == CFBooleanGetTypeID() ||
        CFNumberIsFloatType((__bridge CFNumberRef)n))
        return NO;
    double d = [n doubleValue];
    if (!isfinite(d) || d < 1 || d > MaxInteger || floor(d) != d)
        return NO;
    *v = (uint64_t)d;
    return YES;
}
static BOOL keys(NSDictionary *d, NSArray *expected) {
    return [d isKindOfClass:NSDictionary.class] &&
           [[NSSet setWithArray:d.allKeys] isEqual:[NSSet setWithArray:expected]];
}
static uint32_t pngRead32(const uint8_t *p) {
    return ((uint32_t)p[0]<<24)|((uint32_t)p[1]<<16)|((uint32_t)p[2]<<8)|p[3];
}
static NSData *encode(id packet) {
    return [NSJSONSerialization dataWithJSONObject:packet
                                           options:NSJSONWritingWithoutEscapingSlashes
                                             error:nil];
}

@implementation HostBridge {
    NSString *_role, *_session;
    NSMutableArray *_outgoing, *_incoming;
    NSUInteger _outBytes, _outCount, _inBytes, _inCount;
    BOOL _started, _failed, _scheduled, _welcomed, _quitting, _terminalScheduled, _finishing;
    NSString *_failureMessage;
    int _wake[2];
    void (^_receive)(NSDictionary *), (^_closed)(void), (^_finish)(void);
    uint64_t _sendSeq, _receiveSeq, _nonce, _lastPingSent, _lastPong;
    BOOL _readingCharged;
}
- (instancetype)init {
    return [self initWithRole:@"editor"];
}
- (instancetype)initWithRole:(NSString *)role {
    if ((self = [super init])) {
        _role = [role copy];
        _outgoing = [NSMutableArray array];
        _incoming = [NSMutableArray array];
        _wake[0] = _wake[1] = -1;
    }
    return self;
}
- (void)wake {
    @synchronized(self) {
        if (_wake[1] >= 0) {
            char b = 0;
            (void)write(_wake[1], &b, 1);
        }
    }
}
- (void)fail:(NSString *)message {
    @synchronized(self) {
        if (!_failed) {
            _failed = YES;
            _failureMessage = [message copy];
            [_outgoing removeAllObjects];
            [_incoming removeAllObjects];
        }
        if (!_started || _terminalScheduled)
            return;
        _terminalScheduled = YES;
    }
    [self wake];
    dispatch_async(dispatch_get_main_queue(), ^{
      if (self->_failureMessage.length)
          self->_receive(@{@"type" : @"connectionError", @"message" : self->_failureMessage});
      self->_closed();
    });
    [self scheduleFinish];
}
- (void)rejectMessage:(NSString *)message {
    [self fail:message.length ? message : @"실행 화면의 수신 자료가 잘못되었습니다."];
}
- (void)runtimePreparedFor:(NSDictionary *)token ok:(BOOL)ok message:(NSString *)message {
    [self runtimePreparedFor:token ok:ok message:message uiViewport:nil];
}
- (void)runtimePreparedFor:(NSDictionary *)token ok:(BOOL)ok message:(NSString *)message uiViewport:(NSDictionary *)viewport {
    if (!token[@"visitEpoch"] || !token[@"resourceRevision"]) { [self rejectMessage:message]; return; }
    NSMutableDictionary *reply = [@{@"type":@"runtimePrepared", @"visitEpoch":token[@"visitEpoch"],
        @"resourceRevision":token[@"resourceRevision"], @"ok":ok ? @YES : @NO} mutableCopy];
    if (!ok) reply[@"message"] = message.length ? message : @"실행 메시를 준비하지 못했습니다.";
    if(ok&&viewport)reply[@"uiViewport"]=viewport;
    [self send:reply];
}
- (void)scheduleFinish {
    // AppKit may enter its termination modal loop from a main-dispatch callback.
    // A run-loop selector can reply there; another main-dispatch block cannot reenter.
    [self performSelectorOnMainThread:@selector(completeFinish)
                           withObject:nil
                        waitUntilDone:NO
                                modes:@[ NSRunLoopCommonModes, @"NSModalPanelRunLoopMode" ]];
}
- (void)completeFinish {
    void (^completion)(void);
    @synchronized(self) {
        completion = _finish;
        _finish = nil;
    }
    if (completion)
        completion();
}
- (void)finish:(void (^)(void))completion {
    BOOL done, sendQuit;
    @synchronized(self) {
        if (_finish)
            return;
        _finish = [completion copy];
        _finishing = YES;
        done = !_started || _failed;
        sendQuit = !_quitting;
    }
    if (done)
        [self scheduleFinish];
    else {
        if (sendQuit)
            [self send:@{@"type" : @"quit"}];
        // EOF acknowledges host cancellation, child reaping and bounded output drain.
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC),
                       dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
                         BOOL pending;
                         @synchronized(self) {
                             pending = self->_finish != nil;
                         }
                         if (pending)
                             [self fail:@"종료 요청을 처리하는 통신이 응답하지 않습니다."];
                       });
    }
}
- (void)send:(NSDictionary *)packet {
    @synchronized(self) {
        if (_failed || (_finishing && ![packet[@"type"] isEqual:@"quit"]))
            return;
    }
    NSUInteger cost = 160; // includes the maximum v1 envelope and newline, before session/seq are known.
    id copy = VRJSONSnapshot(packet, &cost, SendBytes);
    if (![copy isKindOfClass:NSDictionary.class] || ![copy[@"type"] isKindOfClass:NSString.class] ||
        copy[@"ipc"]) {
        [self fail:@"보낼 메시지의 형식이나 크기가 통신 한도를 벗어났습니다."];
        return;
    }
    BOOL overflow = NO;
    @synchronized(self) {
        if (_failed || (_finishing && ![copy[@"type"] isEqual:@"quit"]))
            return;
        overflow = _outCount >= PendingCount || cost > SendBytes - _outBytes;
        if (!overflow) {
            [_outgoing addObject:@{@"packet" : copy, @"cost" : @(cost)}];
            _outBytes += cost;
            _outCount++;
        }
    }
    if (overflow)
        [self fail:@"보낼 메시지가 통신 대기 한도를 넘었습니다. 창을 닫고 다시 실행하세요."];
    else
        [self wake];
}
- (void)deliver {
    // Reservations remain charged while the callback is executing, including a nested AppKit run loop.
    for (NSUInteger i = 0; i < 4; i++) {
        NSDictionary *item;
        @synchronized(self) {
            if (_failed) {
                _scheduled = NO;
                return;
            }
            if (!_incoming.count) {
                _scheduled = NO;
                return;
            }
            item = _incoming.firstObject;
            [_incoming removeObjectAtIndex:0];
        }
        _receive(item[@"packet"]);
        @synchronized(self) {
            _inCount--;
            _inBytes -= [item[@"cost"] unsignedIntegerValue];
        }
    }
    dispatch_async(dispatch_get_main_queue(), ^{
      [self deliver];
    });
}
- (BOOL)queue:(NSDictionary *)packet cost:(NSUInteger)cost {
    BOOL schedule = NO, overflow = NO;
    @synchronized(self) {
        if (_failed)
            return NO;
        NSDictionary *last = _incoming.lastObject;
        if ([packet[@"type"] isEqual:@"frame"] && [last[@"packet"][@"type"] isEqual:@"frame"]) {
            _inBytes -= [last[@"cost"] unsignedIntegerValue];
            _inCount--;
            [_incoming removeLastObject];
        }
        overflow = _inCount > PendingCount || cost > PendingBytes - _inBytes;
        if (!overflow) {
            [_incoming addObject:@{@"packet" : packet, @"cost" : @(cost)}];
            _inBytes += cost;
            _readingCharged = NO;
            if (!_scheduled) {
                _scheduled = YES;
                schedule = YES;
            }
        }
    }
    if (overflow) {
        [self fail:@"받은 메시지가 통신 대기 한도를 넘었습니다. 창을 닫고 다시 실행하세요."];
        return NO;
    }
    if (schedule)
        dispatch_async(dispatch_get_main_queue(), ^{
          [self deliver];
        });
    return YES;
}
- (BOOL)welcome:(NSDictionary *)p {
    if (!keys(p, @[ @"type", @"protocol", @"version", @"role", @"session", @"features", @"limits" ]) ||
        ![p[@"protocol"] isEqual:@"vibereal.desktop"] || ![p[@"role"] isEqual:_role])
        return NO;
    uint64_t version;
    if (!integer(p[@"version"], &version) || version != 1)
        return NO;
    NSString *session = p[@"session"];
    if (![session isKindOfClass:NSString.class] || session.length != 26)
        return NO;
    for (NSUInteger i = 0; i < session.length; i++) {
        unichar ch = [session characterAtIndex:i];
        if (!((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')))
            return NO;
    }
    NSArray *fs = p[@"features"];
    if (![fs isKindOfClass:NSArray.class] || fs.count > 32)
        return NO;
    NSMutableSet *set = [NSMutableSet set];
    for (id f in fs) {
        if (![f isKindOfClass:NSString.class] || ![f length] || [f length] > 64 ||
            ![f canBeConvertedToEncoding:NSASCIIStringEncoding] || [set containsObject:f])
            return NO;
        for (NSUInteger i = 0; i < [f length]; i++) {
            unichar c = [f characterAtIndex:i];
            if (c < 33 || c > 126)
                return NO;
        }
        [set addObject:f];
    }
    if (![[NSSet setWithArray:features()] isSubsetOfSet:set])
        return NO;
    NSDictionary *ls = p[@"limits"];
    if (!keys(ls, limits().allKeys))
        return NO;
    for (NSString *key in limits()) {
        uint64_t n;
        if (!integer(ls[key], &n) || n != [limits()[key] unsignedLongLongValue])
            return NO;
    }
    _session = session;
    _welcomed = YES;
    return YES;
}
- (BOOL)accept:(NSData *)data {
    if (!VRUniqueJSONKeys(data)) {
        [self fail:@"호스트의 JSON 메시지가 잘못되었거나 중복 키가 있습니다."];
        return NO;
    }
    id raw = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
    if (![raw isKindOfClass:NSDictionary.class] || ![raw[@"type"] isKindOfClass:NSString.class]) {
        [self fail:@"호스트의 메시지 형식이 잘못되었습니다."];
        return NO;
    }
    NSMutableDictionary *p = [raw mutableCopy];
    NSString *type = p[@"type"];
    for (NSString *key in p)
        if ((![key isEqual:@"type"] && [key caseInsensitiveCompare:@"type"] == NSOrderedSame) ||
            (![key isEqual:@"ipc"] && [key caseInsensitiveCompare:@"ipc"] == NSOrderedSame)) {
            [self fail:@"통신 필드의 대소문자가 잘못되었습니다."];
            return NO;
        }
    if (!_welcomed) {
        if ([type isEqual:@"connectionError"] && keys(p, @[ @"type", @"message" ]) &&
            [p[@"message"] isKindOfClass:NSString.class] && [p[@"message"] length] &&
            [p[@"message"] lengthOfBytesUsingEncoding:NSUTF8StringEncoding] <= 4096) {
            [self fail:p[@"message"]];
            return NO;
        }
        if (![type isEqual:@"welcome"] || ![self welcome:p]) {
            [self
                fail:
                    @"호스트와 앱의 통신 버전·기능·한도가 호환되지 않습니다. 같은 배포본을 다시 실행하세요."];
            return NO;
        }
        return YES;
    }
    NSDictionary *ipc = p[@"ipc"];
    uint64_t seq;
    if (!keys(ipc, @[ @"session", @"seq" ]) || ![ipc[@"session"] isEqual:_session] ||
        !integer(ipc[@"seq"], &seq) || seq <= _receiveSeq || [type isEqual:@"hello"] ||
        [type isEqual:@"welcome"]) {
        [self fail:@"호스트 메시지의 연결 식별자나 순서가 잘못되었습니다."];
        return NO;
    }
    _receiveSeq = seq;
    [p removeObjectForKey:@"ipc"];
    if ([type isEqual:@"pong"]) {
        uint64_t nonce;
        if (!keys(p, @[ @"type", @"nonce" ]) || !integer(p[@"nonce"], &nonce) || nonce > _lastPingSent ||
            nonce <= _lastPong) {
            [self fail:@"호스트의 연결 확인 응답이 잘못되었습니다."];
            return NO;
        }
        _lastPong = nonce;
        return YES;
    }
    if ([type isEqual:@"connectionError"]) {
        NSString *message = p[@"message"];
        [self fail:[message isKindOfClass:NSString.class] && message.length &&
                           [message lengthOfBytesUsingEncoding:NSUTF8StringEncoding] <= 4096
                       ? message
                       : @"호스트 연결이 실패했습니다."];
        return NO;
    }
    if (![@[ @"state", @"mesh", @"runtimePrepare", @"runtimeCancel", @"frame", @"notice", @"document", @"prefabPrompt",
             @"gameUIPreview", @"gameUIImage", @"runtimeUIAck" ] containsObject:type]) {
        [self fail:@"알 수 없는 호스트 메시지 종류입니다."];
        return NO;
    }
    NSUInteger cost = data.length + 1;
    BOOL runtimeCatalog = [type isEqual:@"runtimePrepare"];
    BOOL editorPBR = [type isEqual:@"mesh"];
    BOOL textureCatalog = runtimeCatalog || editorPBR;
    if (runtimeCatalog || [type isEqual:@"runtimeCancel"]) {
        NSString *epoch = p[@"visitEpoch"];
        uint64_t revision;
        BOOL token = [epoch isKindOfClass:NSString.class] && epoch.length > 0 && epoch.length <= 64 &&
                     integer(p[@"resourceRevision"], &revision);
        if (token) for (NSUInteger i = 0; i < epoch.length; ++i) {
            const unichar c = [epoch characterAtIndex:i];
            if (!((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-')) token = NO;
        }
        if (!token) { [self fail:@"실행 메시의 방문 식별자나 자원 번호가 잘못되었습니다."]; return NO; }
    }
    if ([type isEqual:@"mesh"] || runtimeCatalog) {
        if (![p[@"parts"] isKindOfClass:NSArray.class] || [p[@"parts"] count] > (runtimeCatalog ? 4353 : 257)) {
            [self fail:@"메시 데이터 형식이 잘못되었습니다."];
            return NO;
        }
        NSMutableDictionary<NSString *, NSDictionary *> *texturesByID = [NSMutableDictionary dictionary];
        NSUInteger texturePNGBytes = 0; uint64_t textureRGBABytes = 0;
        if (textureCatalog && p[@"textures"] != nil) {
            NSArray *textures = p[@"textures"];
            if (![textures isKindOfClass:NSArray.class] || textures.count > 128) {
                [self fail:@"실행 기본색 텍스처 카탈로그 형식이 잘못되었습니다."]; return NO;
            }
            for (id texture in textures) {
                if (![texture isKindOfClass:NSDictionary.class] || !keys(texture, @[@"id", @"width", @"height", @"png", @"uvOrigin"]) ||
                    ![texture[@"id"] isKindOfClass:NSString.class] || ![texture[@"png"] isKindOfClass:NSString.class] ||
                    ![texture[@"uvOrigin"] isKindOfClass:NSString.class]) {
                    [self fail:@"실행 기본색 텍스처 항목 형식이 잘못되었습니다."]; return NO;
                }
                NSString *textureID = texture[@"id"], *encoded = texture[@"png"], *origin = texture[@"uvOrigin"];
                uint64_t width = 0, height = 0;
                BOOL validID = textureID.length > 0 && textureID.length <= 64;
                for (NSUInteger i = 0; validID && i < textureID.length; ++i) {
                    unichar c = [textureID characterAtIndex:i];
                    if (!((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-')) validID = NO;
                }
                if (!validID || texturesByID[textureID] || !integer(texture[@"width"], &width) || !integer(texture[@"height"], &height) ||
                    width > 2048 || height > 2048 || !encoded.length || encoded.length > 5592408 || encoded.length % 4 ||
                    !([origin isEqual:@"top-left"] || [origin isEqual:@"bottom-left"])) {
                    [self fail:@"실행 기본색 텍스처의 ID·크기·UV 원점이 잘못되었습니다."]; return NO;
                }
                NSData *png = [[NSData alloc] initWithBase64EncodedString:encoded options:0];
                if (!png || png.length < 33 || png.length > 4194304 ||
                    ![[png base64EncodedStringWithOptions:0] isEqualToString:encoded] ||
                    memcmp(png.bytes, "\x89PNG\r\n\x1a\n", 8) || pngRead32((const uint8_t *)png.bytes + 8) != 13 ||
                    pngRead32((const uint8_t *)png.bytes + 16) != width || pngRead32((const uint8_t *)png.bytes + 20) != height) {
                    [self fail:@"실행 기본색 이미지가 크기와 일치하는 정규 PNG가 아닙니다."]; return NO;
                }
                texturePNGBytes += encoded.length; textureRGBABytes += width * height * 4;
                if (texturePNGBytes > (16u << 20) || textureRGBABytes > (32u << 20) || png.length > PendingBytes - cost) {
                    [self fail:@"실행 기본색 텍스처가 메모리 예산을 넘었습니다."]; return NO;
                }
                cost += png.length;
                texturesByID[textureID] = @{ @"bytes":png, @"width":@(width), @"height":@(height), @"uvOrigin":origin };
            }
        }
        NSMutableArray *parts = [NSMutableArray array];
        NSUInteger geometryBytes = 0, indexBytesTotal = 0, totalVertices = 0, totalDrawElements = 0;
        for (id part in p[@"parts"]) {
            BOOL indexed = [part isKindOfClass:NSDictionary.class] && part[@"indices"] != nil;
            BOOL hasPBR = (runtimeCatalog || editorPBR) && [part isKindOfClass:NSDictionary.class] && part[@"pbr"] != nil;
            NSDictionary *pbr = hasPBR && [part[@"pbr"] isKindOfClass:NSDictionary.class] ? part[@"pbr"] : nil;
            BOOL hasBaseColorTexture = pbr[@"baseColorTextureId"] != nil;
            BOOL hasNormalTexture = pbr[@"normalTextureId"] != nil;
            BOOL hasMetalRoughnessTexture = pbr[@"metalRoughnessTextureId"] != nil;
            BOOL hasAlphaMode = pbr[@"alphaMode"] != nil;
            BOOL hasAlphaCutoff = pbr[@"alphaCutoff"] != nil;
            NSString *alphaMode = hasAlphaMode && [pbr[@"alphaMode"] isKindOfClass:NSString.class] ? pbr[@"alphaMode"] : @"OPAQUE";
            double alphaCutoff = hasAlphaCutoff && [pbr[@"alphaCutoff"] isKindOfClass:NSNumber.class] ? [pbr[@"alphaCutoff"] doubleValue] : .5;
            BOOL hasTexture = hasBaseColorTexture || hasNormalTexture || hasMetalRoughnessTexture;
            NSUInteger vertexStride = hasTexture ? 44 : hasPBR ? 36 : 24;
            NSMutableArray *allowedPartKeys = [@[@"id", @"vertices"] mutableCopy];
            if (indexed) [allowedPartKeys addObject:@"indices"];
            if (hasPBR) [allowedPartKeys addObject:@"pbr"];
            if (![part isKindOfClass:NSDictionary.class] || ![part[@"id"] isKindOfClass:NSString.class] ||
                ![part[@"vertices"] isKindOfClass:NSString.class] ||
                (indexed && ![part[@"indices"] isKindOfClass:NSString.class]) ||
                ((runtimeCatalog || editorPBR) && !keys(part, allowedPartKeys))) {
                [self fail:@"메시 데이터 형식이 잘못되었습니다."];
                return NO;
            }
            double roughness = [pbr[@"roughness"] doubleValue], metalness = [pbr[@"metalness"] doubleValue];
            NSString *textureID = hasBaseColorTexture && [pbr[@"baseColorTextureId"] isKindOfClass:NSString.class] ? pbr[@"baseColorTextureId"] : nil;
            NSString *normalTextureID = hasNormalTexture && [pbr[@"normalTextureId"] isKindOfClass:NSString.class] ? pbr[@"normalTextureId"] : nil;
            NSString *metalRoughnessTextureID = hasMetalRoughnessTexture && [pbr[@"metalRoughnessTextureId"] isKindOfClass:NSString.class] ? pbr[@"metalRoughnessTextureId"] : nil;
            NSMutableArray *pbrKeys = [@[@"roughness", @"metalness"] mutableCopy];
            if (hasBaseColorTexture) [pbrKeys addObject:@"baseColorTextureId"];
            if (hasNormalTexture) [pbrKeys addObject:@"normalTextureId"];
            if (hasMetalRoughnessTexture) [pbrKeys addObject:@"metalRoughnessTextureId"];
            if (hasAlphaMode) [pbrKeys addObject:@"alphaMode"];
            if (hasAlphaCutoff) [pbrKeys addObject:@"alphaCutoff"];
            if (hasPBR && (!pbr || !keys(pbr, pbrKeys) ||
                ![pbr[@"roughness"] isKindOfClass:NSNumber.class] || ![pbr[@"metalness"] isKindOfClass:NSNumber.class] ||
                !isfinite(roughness) || roughness < 0 || roughness > 1 || !isfinite(metalness) || metalness < 0 || metalness > 1 ||
                (hasAlphaMode && ![pbr[@"alphaMode"] isKindOfClass:NSString.class]) ||
                (hasAlphaCutoff && ![pbr[@"alphaCutoff"] isKindOfClass:NSNumber.class]) ||
                !([alphaMode isEqual:@"OPAQUE"] || [alphaMode isEqual:@"MASK"] || [alphaMode isEqual:@"BLEND"]) ||
                (!editorPBR && ![alphaMode isEqual:@"OPAQUE"]) ||
                (![alphaMode isEqual:@"OPAQUE"] && !hasBaseColorTexture) ||
                (hasAlphaCutoff && (![alphaMode isEqual:@"MASK"] || !isfinite(alphaCutoff) || alphaCutoff < 0 || alphaCutoff > 1)) ||
                (hasBaseColorTexture && (!textureID || !texturesByID[textureID])) ||
                (hasNormalTexture && (!normalTextureID || !texturesByID[normalTextureID])) ||
                (hasMetalRoughnessTexture && (!metalRoughnessTextureID || !texturesByID[metalRoughnessTextureID])))) {
                [self fail:@"실행 PBR 재질의 roughness·metalness 범위가 잘못되었습니다."];
                return NO;
            }
            NSString *text = part[@"vertices"];
            NSUInteger bound = (text.length / 4) * 3;
            // Runtime geometry has six legacy floats, nine scalar-PBR floats,
            // or eleven PBR-plus-UV floats.
            // Check before allocation as well as the exact decoded byte count.
            if ((runtimeCatalog || editorPBR) && bound > 600000 * 44 - geometryBytes + 2) {
                [self fail:@"실행 메시 카탈로그가 600,000개 정점 한도를 넘었습니다."];
                return NO;
            }
            @synchronized(self) {
                if (bound > PendingBytes - cost || cost + bound > PendingBytes - _inBytes) {
                    [self fail:@"디코딩한 메시가 통신 메모리 한도를 넘었습니다."];
                    return NO;
                }
            }
            NSData *bytes = [[NSData alloc] initWithBase64EncodedString:text options:0];
            if (!bytes) {
                [self fail:@"메시의 Base64 데이터가 잘못되었습니다."];
                return NO;
            }
            if (bytes.length % vertexStride || (!indexed && bytes.length % (vertexStride * 3))) {
                [self fail:@"메시 삼각형 데이터의 크기가 잘못되었습니다."];
                return NO;
            }
            // Triangle resources decode to a multiple of three bytes, so their
            // canonical Base64 never has padding or ignored extra characters.
            if ((runtimeCatalog || (editorPBR && hasPBR)) && (!bytes.length || text.length != bytes.length / 3 * 4)) {
                [self fail:@"실행 메시의 Base64 자료가 비어 있거나 정규 형식이 아닙니다."];
                return NO;
            }
            if ((runtimeCatalog || editorPBR) && bytes.length > 600000 * 44 - geometryBytes) {
                [self fail:@"실행 메시 카탈로그가 600,000개 정점 한도를 넘었습니다."];
                return NO;
            }
            geometryBytes += bytes.length;
            NSUInteger vertexCount = bytes.length / vertexStride, drawCount = vertexCount;
            NSMutableDictionary *decodedPart = [@{@"id" : part[@"id"], @"bytes" : bytes} mutableCopy];
            if (hasPBR) decodedPart[@"pbr"] = pbr;
            for (NSArray *mapping in @[
                @[@"baseColor", textureID ?: @"", @(hasBaseColorTexture)],
                @[@"normal", normalTextureID ?: @"", @(hasNormalTexture)],
                @[@"metalRoughness", metalRoughnessTextureID ?: @"", @(hasMetalRoughnessTexture)]]) {
                if (![mapping[2] boolValue]) continue;
                NSDictionary *texture = texturesByID[mapping[1]];
                NSString *prefix = mapping[0];
                decodedPart[[prefix stringByAppendingString:@"PNG"]] = texture[@"bytes"];
                decodedPart[[prefix stringByAppendingString:@"Width"]] = texture[@"width"];
                decodedPart[[prefix stringByAppendingString:@"Height"]] = texture[@"height"];
                decodedPart[[prefix stringByAppendingString:@"UVOrigin"]] = texture[@"uvOrigin"];
            }
            NSData *indexData = nil;
            if (indexed) {
                NSString *indexText = part[@"indices"];
                NSUInteger indexBound = (indexText.length / 4) * 3;
                if (!indexText.length || indexText.length % 4 || indexBound > 600000 * 4 - indexBytesTotal + 2) {
                    [self fail:@"메시 인덱스 데이터가 통신 메모리 한도를 넘었습니다."];
                    return NO;
                }
                @synchronized(self) {
                    if (indexBound > PendingBytes - cost || cost + indexBound > PendingBytes - _inBytes) {
                        [self fail:@"메시 인덱스 데이터가 통신 메모리 한도를 넘었습니다."];
                        return NO;
                    }
                }
                indexData = [[NSData alloc] initWithBase64EncodedString:indexText options:0];
                if (!indexData || !indexData.length || indexData.length % 12 || indexText.length != indexData.length / 3 * 4 ||
                    indexData.length > 600000 * 4 - indexBytesTotal) {
                    [self fail:@"메시 인덱스 자료의 Base64 형식이나 한도가 잘못되었습니다."];
                    return NO;
                }
                drawCount = indexData.length / sizeof(uint32_t);
                for (NSUInteger i = 0; i < indexData.length; i += sizeof(uint32_t)) {
                    uint32_t index; memcpy(&index, (const char *)indexData.bytes + i, sizeof(index));
                    if (index >= vertexCount) {
                        [self fail:@"메시 인덱스가 정점 범위를 벗어났습니다."];
                        return NO;
                    }
                }
                indexBytesTotal += indexData.length;
                decodedPart[@"indexBytes"] = indexData;
                cost += indexData.length;
            }
            if ((runtimeCatalog || editorPBR) && ((totalVertices += vertexCount) > 600000 || (totalDrawElements += drawCount) > 600000)) {
                [self fail:@"실행 메시 카탈로그가 정점·그리기 한도를 넘었습니다."];
                return NO;
            }
            for (NSUInteger i = 0; i < bytes.length; i += sizeof(float)) {
                float number;
                memcpy(&number, (const char *)bytes.bytes + i, sizeof(float));
                if (!isfinite(number)) {
                    [self fail:@"메시 좌표에 유효하지 않은 수가 있습니다."];
                    return NO;
                }
            }
            cost += bytes.length;
            if (!bytes.length && !runtimeCatalog)
                continue;
            [parts addObject:decodedPart];
        }
        p[@"parts"] = parts;
    }
    return [self queue:p cost:cost];
}
- (void)start:(void (^)(NSDictionary *))receive closed:(void (^)(void))closed {
    @synchronized(self) {
        if (_started)
            return;
        _started = YES;
        _receive = [receive copy];
        _closed = [closed copy];
    }
    @synchronized(self) {
        if (_failed) {
            [self fail:_failureMessage];
            return;
        }
    }
    if (pipe(_wake) != 0) {
        [self fail:@"통신 알림 파이프를 만들지 못했습니다."];
        return;
    }
    for (int i = 0; i < 2; i++)
        fcntl(_wake[i], F_SETFL, fcntl(_wake[i], F_GETFL) | O_NONBLOCK);
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
      [self run];
    });
}
- (void)closeWake {
    @synchronized(self) {
        if (_wake[0] >= 0)
            close(_wake[0]);
        if (_wake[1] >= 0)
            close(_wake[1]);
        _wake[0] = _wake[1] = -1;
    }
}
- (void)run {
    @autoreleasepool {
        int input = STDIN_FILENO, output = STDOUT_FILENO;
        if (fcntl(input, F_SETFL, fcntl(input, F_GETFL) | O_NONBLOCK) < 0 ||
            fcntl(output, F_SETFL, fcntl(output, F_GETFL) | O_NONBLOCK) < 0) {
            [self fail:@"통신 파이프를 비차단 모드로 열지 못했습니다."];
            [self closeWake];
            return;
        }
        NSMutableData *line = [NSMutableData data];
        NSDictionary *hello = @{
            @"type" : @"hello",
            @"protocol" : @"vibereal.desktop",
            @"minVersion" : @1,
            @"maxVersion" : @1,
            @"role" : _role,
            @"features" : features()
        };
        NSMutableData *writing = [encode(hello) mutableCopy];
        [writing appendBytes:"\n" length:1];
        NSUInteger offset = 0, reserved = writing.length;
        @synchronized(self) {
            if (_outCount >= PendingCount || reserved > SendBytes - _outBytes) {
                [self fail:@"연결 대기 메시지가 한도를 넘었습니다."];
                [self closeWake];
                return;
            }
            _outCount++;
            _outBytes += reserved;
        }
        NSString *sendingType = @"hello";
        NSNumber *sendingNonce;
        double started = now(), lastValid = started, lastRead = started, lastWrite = started,
               nextPing = started + 2;
        for (;;)
            @autoreleasepool {
                @synchronized(self) {
                    if (_failed)
                        break;
                }
                double time = now();
                if (!_welcomed && time - started >= 5) {
                    [self fail:@"호스트가 5초 안에 연결을 확인하지 않았습니다. 앱을 다시 실행하세요."];
                    break;
                }
                if (_welcomed && time - lastValid >= 10) {
                    [self fail:@"호스트가 10초 동안 응답하지 않았습니다. 창을 닫고 다시 실행하세요."];
                    break;
                }
                if (line.length && time - lastRead >= 5) {
                    [self fail:@"호스트 메시지를 받는 동안 5초간 진행이 없었습니다."];
                    break;
                }
                if (writing && time - lastWrite >= 5) {
                    [self fail:@"호스트로 보내는 통신이 5초 동안 막혔습니다."];
                    break;
                }
                if (_welcomed && !_quitting && time >= nextPing) {
                    if (_nonce == MaxInteger) {
                        [self fail:@"연결 확인 번호를 모두 사용했습니다. 다시 실행하세요."];
                        break;
                    }
                    [self send:@{@"type" : @"ping", @"nonce" : @(++_nonce)}];
                    nextPing = time + 2;
                }
                if (!writing && _welcomed) {
                    NSDictionary *item;
                    @synchronized(self) {
                        if (_outgoing.count) {
                            item = _outgoing.firstObject;
                            [_outgoing removeObjectAtIndex:0];
                        }
                    }
                    if (item) {
                        if (_sendSeq == MaxInteger) {
                            [self fail:@"통신 순서 번호를 모두 사용했습니다. 다시 실행하세요."];
                            break;
                        }
                        NSMutableDictionary *p = [item[@"packet"] mutableCopy];
                        p[@"ipc"] = @{@"session" : _session, @"seq" : @(++_sendSeq)};
                        NSData *data = encode(p);
                        if (!data || data.length > RequestBytes) {
                            [self fail:@"보낼 메시지가 24 MiB 통신 한도를 넘었습니다."];
                            break;
                        }
                        writing = [data mutableCopy];
                        [writing appendBytes:"\n" length:1];
                        offset = 0;
                        reserved = [item[@"cost"] unsignedIntegerValue];
                        sendingType = p[@"type"];
                        sendingNonce = p[@"nonce"];
                        lastWrite = time;
                    }
                }
                struct pollfd fds[3] = {
                    {input, POLLIN, 0}, {output, writing ? POLLOUT : 0, 0}, {_wake[0], POLLIN, 0}};
                int result = poll(fds, 3, 50);
                if (result < 0) {
                    if (errno == EINTR)
                        continue;
                    [self fail:@"통신 파이프 상태를 확인할 수 없습니다."];
                    break;
                }
                if (fds[2].revents & POLLIN) {
                    char wake[128];
                    while (read(_wake[0], wake, sizeof(wake)) > 0) {
                    }
                }
                if (writing && (fds[1].revents & (POLLOUT | POLLERR | POLLHUP))) {
                    ssize_t n = write(output, (const char *)writing.bytes + offset,
                                      MIN(writing.length - offset, 65536));
                    if (n > 0) {
                        offset += n;
                        lastWrite = now();
                        if (offset == writing.length) {
                            if ([sendingType isEqual:@"ping"])
                                _lastPingSent = [sendingNonce unsignedLongLongValue];
                            if ([sendingType isEqual:@"quit"]) {
                                @synchronized(self) {
                                    _quitting = YES;
                                }
                            }
                            if (reserved) {
                                @synchronized(self) {
                                    _outCount--;
                                    _outBytes -= reserved;
                                }
                            }
                            writing = nil;
                            reserved = 0;
                        }
                    } else if (n < 0 && errno != EAGAIN && errno != EWOULDBLOCK && errno != EINTR) {
                        [self fail:@"호스트로 메시지를 보낼 수 없습니다. 연결이 끊겼습니다."];
                        break;
                    }
                }
                if (fds[0].revents & (POLLIN | POLLHUP | POLLERR)) {
                    unsigned char buffer[16384];
                    ssize_t n = read(input, buffer, sizeof(buffer));
                    if (n == 0) {
                        [self fail:_quitting && !line.length ? nil
                                   : line.length
                                       ? @"호스트 메시지를 다 받기 전에 연결이 끊겼습니다."
                                       : @"호스트 연결이 종료되었습니다. 창을 닫고 다시 실행하세요."];
                        break;
                    }
                    if (n < 0) {
                        if (errno == EAGAIN || errno == EWOULDBLOCK || errno == EINTR)
                            continue;
                        [self fail:@"호스트 메시지를 읽을 수 없습니다."];
                        break;
                    }
                    lastRead = now();
                    NSUInteger start = 0;
                    for (NSUInteger i = 0; i < (NSUInteger)n; i++) {
                        if (!_readingCharged) {
                            BOOL full;
                            @synchronized(self) {
                                full = _inCount >= PendingCount;
                                if (!full) {
                                    _inCount++;
                                    _readingCharged = YES;
                                }
                            }
                            if (full) {
                                [self fail:@"받는 중인 메시지가 통신 대기 개수 한도를 넘었습니다."];
                                break;
                            }
                        }
                        if (buffer[i] != '\n')
                            continue;
                        NSUInteger add = i - start;
                        BOOL overflow = line.length + add > MessageBytes;
                        @synchronized(self) {
                            overflow |= line.length + add + 1 > PendingBytes - _inBytes;
                        }
                        if (overflow) {
                            [self fail:@"받은 메시지가 통신 크기 한도를 넘었습니다."];
                            break;
                        }
                        [line appendBytes:buffer + start length:add];
                        if (![self accept:line])
                            break;
                        lastValid = now();
                        [line setLength:0];
                        start = i + 1;
                        if (_readingCharged) {
                            @synchronized(self) {
                                _inCount--;
                                _readingCharged = NO;
                            }
                        }
                    }
                    @synchronized(self) {
                        if (_failed)
                            break;
                    }
                    NSUInteger rest = n - start;
                    BOOL overflow = line.length + rest > MessageBytes;
                    @synchronized(self) {
                        overflow |= line.length + rest + 1 > PendingBytes - _inBytes;
                    }
                    if (overflow) {
                        [self fail:@"받는 중인 메시지가 통신 크기 한도를 넘었습니다."];
                        break;
                    }
                    [line appendBytes:buffer + start length:rest];
                }
            }
        [self closeWake];
    }
}
@end
