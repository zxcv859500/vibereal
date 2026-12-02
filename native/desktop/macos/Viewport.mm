#import "Viewport.h"
#import <MetalKit/MetalKit.h>
#import <OpenGL/gl3.h>
#import <simd/simd.h>
#include <cmath>
#include <cstdint>
#include <cstring>
#include "../shared/viewport_guides.hpp"

using V3 = simd_float3;
using V4 = simd_float4;
using Mat = simd_float4x4;
static Mat translate(V3 p) {
    Mat m = matrix_identity_float4x4;
    m.columns[3] = (V4){p.x, p.y, p.z, 1};
    return m;
}
static Mat nativeMatrix(const editorview::Matrix &values) {
    Mat result;
    std::memcpy(&result, values.data(), sizeof(result));
    return result;
}
static editorview::Matrix sharedMatrix(Mat value) {
    editorview::Matrix result;
    std::memcpy(result.data(), &value, sizeof(value));
    return result;
}
static V3 pos(NSDictionary *o) {
    return (V3){[o[@"x"] floatValue], [o[@"y"] floatValue], [o[@"z"] floatValue]};
}
static V3 xyz(NSArray *p) { return (V3){[p[0] floatValue], [p[1] floatValue], [p[2] floatValue]}; }
static BOOL readMatrix(id values, Mat *result) {
    if (![values isKindOfClass:NSArray.class] || [values count] != 16) return NO;
    editorview::Matrix matrix{};
    for (NSUInteger i = 0; i < 16; ++i) {
        id value = values[i];
        if (![value isKindOfClass:NSNumber.class] || !std::isfinite([value floatValue])) return NO;
        matrix[i] = [value floatValue];
    }
    *result = nativeMatrix(matrix);
    return YES;
}
static Mat objectScale(NSDictionary *object) {
    Mat result = matrix_identity_float4x4;
    float uniform = object[@"scale"] ? [object[@"scale"] floatValue] : 1;
    NSArray *axis = object[@"scale3"];
    for (NSUInteger i = 0; i < 3; ++i)
        result.columns[i][i] = uniform * (axis.count == 3 ? [axis[i] floatValue] : 1);
    return result;
}
struct Uniform {
    Mat mvp;
    float selected;
};
static NSString *metalShader = @R"shader(
#include <metal_stdlib>
using namespace metal;
struct V {packed_float3 p,c;}; struct U {float4x4 mvp; float selected;};
struct Out {float4 p [[position]]; float3 c;};
vertex Out vs(const device V* mesh [[buffer(0)]], constant U& u [[buffer(1)]], uint i [[vertex_id]]) {
  Out o; o.p=u.mvp*float4(float3(mesh[i].p),1.0); o.p.z=(o.p.z+o.p.w)*0.5;
  o.c=mix(float3(mesh[i].c),float3(1.0,0.83,0.42),u.selected*0.26); return o;
}
fragment float4 fs(Out v [[stage_in]]) { return float4(v.c,1); }
)shader";
static const char *glVertex = R"(#version 150
in vec3 pos; in vec3 color; uniform mat4 mvp; uniform float selected; out vec3 pigment;
void main(){gl_Position=mvp*vec4(pos,1.0);pigment=mix(color,vec3(1.0,0.83,0.42),selected*0.26);})";
static const char *glFragment = R"(#version 150
in vec3 pigment;out vec4 fragColor;void main(){fragColor=vec4(pigment,1.0);})";

@interface GLCanvas : NSOpenGLView
@property(nonatomic, copy) void (^render)(void);
@end
@implementation GLCanvas
- (void)drawRect:(NSRect)dirty {
    if (self.render)
        self.render();
}
@end

@interface DrawPart : NSObject {
  @public
    editorview::Bounds bounds;
}
@property(nonatomic, strong) NSData *bytes;
@property(nonatomic, copy) NSString *key;
@property(nonatomic, strong) id<MTLBuffer> metal;
@property(nonatomic) GLuint gl;
@property(nonatomic) NSInteger count;
@end
@implementation DrawPart
@end

@interface VRViewport () <MTKViewDelegate>
@end
@implementation VRViewport {
    MTKView *_metal;
    GLCanvas *_gl;
    id<MTLRenderPipelineState> _pipeline;
    id<MTLDepthStencilState> _depth;
    id<MTLCommandQueue> _queue;
    GLuint _program, _vao, _guideBuffer;
    GLint _mvp, _tint;
    NSString *_backend, *_selected, *_actor;
    NSDictionary *_scene, *_objects, *_poses, *_transforms;
    NSSet *_hidden;
    NSArray<DrawPart *> *_draws;
    NSArray *_parts;
    NSMutableSet *_keys;
    int _jumps;
    BOOL _playing, _dragged;
    NSPoint _mouse;
    editorview::Camera _editCamera;
    NSString *_projectionMode;
    BOOL _wireframeEnabled;
}
- (instancetype)initWithFrame:(NSRect)frame {
    if ((self = [super initWithFrame:frame])) {
        _keys = [NSMutableSet set];
        _projectionMode = @"perspective";
        [self resetCamera];
    }
    return self;
}
- (NSString *)backend {
    return _backend;
}
- (BOOL)acceptsFirstResponder {
    return YES;
}
- (NSView *)hitTest:(NSPoint)point {
    return [super hitTest:point] ? self : nil;
}
- (NSString *)projectionMode {
    return _projectionMode;
}
- (void)setProjectionMode:(NSString *)mode {
    if (_playing)
        return;
    _editCamera.mode = editorview::projection(mode.UTF8String ?: "");
    _projectionMode = [mode copy];
    [self redraw];
}
- (BOOL)wireframeEnabled {
    return _wireframeEnabled;
}
- (void)setWireframeEnabled:(BOOL)enabled {
    if (_playing)
        return;
    _wireframeEnabled = enabled;
    [self redraw];
}
- (CGFloat)aspect {
    return fmax(1, self.bounds.size.width) / fmax(1, self.bounds.size.height);
}
- (void)focusSelection {
    if (_playing)
        return;
    for (DrawPart *part in _draws) {
        if (!_selected.length || ![part.key isEqual:_selected] || !part->bounds.valid)
            continue;
        auto c = part->bounds.center();
        V4 world = simd_mul([self model : part.key], (V4) { c[0], c[1], c[2], 1 });
        _editCamera.focus({world.x, world.y, world.z},
                          part->bounds.transformedRadius(sharedMatrix([self model:part.key])), self.aspect);
        [self redraw];
        return;
    }
    [self resetCamera];
}
- (void)resetCamera {
    _editCamera.reset();
    [self redraw];
}
- (void)redraw {
    if (_gl)
        [_gl setNeedsDisplay:YES];
    if (_metal)
        [_metal setNeedsDisplay:YES];
}
- (void)destroyGL {
    if (!_gl)
        return;
    [_gl.openGLContext makeCurrentContext];
    for (DrawPart *p in _draws)
        if (p.gl) {
            GLuint name = p.gl;
            glDeleteBuffers(1, &name);
        }
    if (_guideBuffer)
        glDeleteBuffers(1, &_guideBuffer);
    _guideBuffer = 0;
    if (_program)
        glDeleteProgram(_program);
    if (_vao)
        glDeleteVertexArrays(1, &_vao);
    _program = _vao = 0;
    [_gl removeFromSuperview];
    _gl = nil;
}
- (BOOL)useBackend:(NSString *)requested error:(NSString **)error {
    NSString *name = [requested.lowercaseString isEqual:@"opengl"] ? @"opengl" : @"metal";
    if ([name isEqual:_backend])
        return YES;
    NSString *old = _backend;
    [self destroyGL];
    [_metal removeFromSuperview];
    _metal = nil;
    _draws = nil;
    _backend = nil;
    _pipeline = nil;
    _queue = nil;
    _depth = nil;
    if ([name isEqual:@"metal"]) {
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        NSError *err = nil;
        if (device) {
            _metal = [[MTKView alloc] initWithFrame:self.bounds device:device];
            _metal.colorPixelFormat = MTLPixelFormatBGRA8Unorm;
            _metal.depthStencilPixelFormat = MTLPixelFormatDepth32Float;
            _metal.clearColor = MTLClearColorMake(.40, .54, .57, 1);
            _metal.framebufferOnly = NO;
            id<MTLLibrary> lib = [device newLibraryWithSource:metalShader options:nil error:&err];
            MTLRenderPipelineDescriptor *d = [MTLRenderPipelineDescriptor new];
            d.vertexFunction = [lib newFunctionWithName:@"vs"];
            d.fragmentFunction = [lib newFunctionWithName:@"fs"];
            d.colorAttachments[0].pixelFormat = _metal.colorPixelFormat;
            d.depthAttachmentPixelFormat = _metal.depthStencilPixelFormat;
            if (lib)
                _pipeline = [device newRenderPipelineStateWithDescriptor:d error:&err];
            _queue = [device newCommandQueue];
            MTLDepthStencilDescriptor *z = [MTLDepthStencilDescriptor new];
            z.depthCompareFunction = MTLCompareFunctionLessEqual;
            z.depthWriteEnabled = YES;
            _depth = [device newDepthStencilStateWithDescriptor:z];
        }
        if (_metal && _pipeline && _queue) {
            _backend = name;
            _metal.delegate = self;
            _metal.paused = YES;
            _metal.enableSetNeedsDisplay = YES;
            _metal.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
            [self addSubview:_metal];
        } else if ([requested.lowercaseString isEqual:@"auto"] || [requested length] == 0) {
            _metal = nil;
            return [self useBackend:@"opengl" error:error];
        } else if (error)
            *error = err.localizedDescription ?: @"Metal 장치를 사용할 수 없습니다.";
    } else {
        NSOpenGLPixelFormatAttribute attrs[] = {NSOpenGLPFAOpenGLProfile,
                                                NSOpenGLProfileVersion3_2Core,
                                                NSOpenGLPFADoubleBuffer,
                                                NSOpenGLPFAColorSize,
                                                24,
                                                NSOpenGLPFADepthSize,
                                                24,
                                                0};
        NSOpenGLPixelFormat *format = [[NSOpenGLPixelFormat alloc] initWithAttributes:attrs];
        if (format) {
            _gl = [[GLCanvas alloc] initWithFrame:self.bounds pixelFormat:format];
            __weak VRViewport *weak = self;
            _gl.render = ^{
              [weak drawGL];
            };
            _gl.wantsBestResolutionOpenGLSurface = YES;
            _gl.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
            [self addSubview:_gl];
            [_gl.openGLContext makeCurrentContext];
            _program = glCreateProgram();
            for (int i = 0; i < 2; i++) {
                GLuint shader = glCreateShader(i == 0 ? GL_VERTEX_SHADER : GL_FRAGMENT_SHADER);
                const char *source = i == 0 ? glVertex : glFragment;
                glShaderSource(shader, 1, &source, NULL);
                glCompileShader(shader);
                glAttachShader(_program, shader);
                glDeleteShader(shader);
            }
            glBindAttribLocation(_program, 0, "pos");
            glBindAttribLocation(_program, 1, "color");
            glLinkProgram(_program);
            GLint ok = 0;
            glGetProgramiv(_program, GL_LINK_STATUS, &ok);
            if (ok) {
                glGenVertexArrays(1, &_vao);
                glGenBuffers(1, &_guideBuffer);
                _mvp = glGetUniformLocation(_program, "mvp");
                _tint = glGetUniformLocation(_program, "selected");
                _backend = name;
            }
        }
        if (!_backend && error)
            *error = @"OpenGL 3.2 컨텍스트를 만들 수 없습니다.";
    }
    if (!_backend) {
        [self destroyGL];
        _metal = nil;
        _pipeline = nil;
        if (old)
            [self useBackend:old error:nil];
        return NO;
    }
    [self setParts:_parts ?: @[]];
    return YES;
}
- (void)setScene:(NSDictionary *)scene playing:(BOOL)playing {
    _scene = scene;
    NSMutableDictionary *entries = [NSMutableDictionary dictionary];
    NSMutableDictionary *transforms = [NSMutableDictionary dictionary];
    for (NSDictionary *pose in scene[@"transforms"]) {
        Mat matrix;
        if (pose[@"id"] && readMatrix(pose[@"matrix"], &matrix)) transforms[pose[@"id"]] = pose;
    }
    _transforms = transforms;
    float reach = 10;
    for (NSDictionary *o in scene[@"objects"]) {
        NSString *key = o[@"id"];
        if (!key)
            continue;
        entries[key] = o;
        if ([o[@"type"] isEqual:@"player"] || o[@"components"][@"controller"])
            _actor = key;
        Mat model;
        V3 p = readMatrix(transforms[key][@"matrix"], &model) ? model.columns[3].xyz : pos(o);
        reach = fmax(reach, fmax(fabs(p.x), fabs(p.z)) + 2.5f);
    }
    _editCamera.extent = reach;
    _objects = entries;
    if (_playing != playing) {
        _playing = playing;
        _poses = @{};
        _hidden = [NSSet set];
        _jumps = 0;
        [_keys removeAllObjects];
        if (playing)
            [self.window makeFirstResponder:self];
    }
    [self redraw];
}
- (void)setParts:(NSArray *)parts {
    _parts = parts;
    if (_gl) {
        [_gl.openGLContext makeCurrentContext];
        for (DrawPart *d in _draws)
            if (d.gl) {
                GLuint n = d.gl;
                glDeleteBuffers(1, &n);
            }
    }
    NSMutableArray *draws = [NSMutableArray array];
    for (NSDictionary *entry in parts) {
        NSData *data = entry[@"bytes"];
        if (!data.length || data.length % (6 * sizeof(float)))
            continue;
        DrawPart *d = [DrawPart new];
        d.key = entry[@"id"] ?: @"";
        d.count = data.length / (6 * sizeof(float));
        d.bytes = data;
        d->bounds = editorview::Bounds((const float *)data.bytes, d.count);
        if (_metal)
            d.metal = [_metal.device newBufferWithBytes:data.bytes
                                                 length:data.length
                                                options:MTLResourceStorageModeShared];
        if (_gl) {
            GLuint n;
            glGenBuffers(1, &n);
            glBindBuffer(GL_ARRAY_BUFFER, n);
            glBufferData(GL_ARRAY_BUFFER, data.length, data.bytes, GL_STATIC_DRAW);
            d.gl = n;
        }
        [draws addObject:d];
    }
    _draws = draws;
    [self redraw];
}
- (void)applyFrame:(NSDictionary *)frame {
    NSMutableDictionary *poses = [NSMutableDictionary dictionary];
    for (NSDictionary *pose in frame[@"poses"]) {
        Mat matrix;
        if (pose[@"id"] && (readMatrix(pose[@"matrix"], &matrix) ||
            ([pose[@"p"] count] == 3 && [pose[@"q"] count] == 4)))
            poses[pose[@"id"]] = pose;
    }
    _poses = poses;
    _hidden = [NSSet setWithArray:frame[@"hidden"] ?: @[]];
    [self redraw];
}
- (void)selectObject:(NSString *)identifier {
    _selected = identifier;
    [self redraw];
}
- (editorview::Camera)currentCamera {
    auto camera = _editCamera;
    if (_playing) {
        camera.game = true;
        V3 p = [self model:_actor].columns[3].xyz;
        camera.pivot = {p.x * .78f, .6f + p.y * .34f, p.z * .78f};
    }
    return camera;
}
- (Mat)camera {
    return nativeMatrix([self currentCamera].matrix(self.aspect));
}
- (std::string_view)theme {
    return [_scene[@"theme"] UTF8String] ?: "grove";
}
- (Mat)model:(NSString *)key {
    if (!key.length)
        return matrix_identity_float4x4;
    NSDictionary *p = _poses[key];
    Mat matrix;
    if (readMatrix(p[@"matrix"], &matrix)) return matrix;
    if (p) {
        NSArray *q = p[@"q"];
        simd_quatf rot =
            simd_quaternion([q[0] floatValue], [q[1] floatValue], [q[2] floatValue], [q[3] floatValue]);
        return simd_mul(simd_mul(translate(xyz(p[@"p"])), simd_matrix4x4(rot)), objectScale(_objects[key]));
    }
    if (readMatrix(_transforms[key][@"matrix"], &matrix)) return matrix;
    NSDictionary *obj = _objects[key];
    Mat model = translate(pos(obj));
    NSArray *rotation = obj[@"rotation"];
    if (rotation.count == 3) {
        const float degrees = editorview::pi / 180.f;
        for (NSUInteger i = 0; i < 3; ++i) {
            V3 axis = {0,0,0}; axis[i] = 1;
            model = simd_mul(model, simd_matrix4x4(simd_quaternion([rotation[i] floatValue] * degrees, axis)));
        }
    } else if ([obj[@"type"] isEqual:@"player"])
        model = simd_mul(model, simd_matrix4x4(simd_quaternion(.65f, (V3){0, 1, 0})));
    return simd_mul(model, objectScale(obj));
}
- (BOOL)visible:(DrawPart *)p {
    return !p.key.length || (_objects[p.key] && ![_hidden containsObject:p.key]);
}
- (void)mtkView:(MTKView *)view drawableSizeWillChange:(CGSize)size {
}
- (void)drawGuide:(const editorview::Vertices &)vertices
            metal:(id<MTLRenderCommandEncoder>)encoder
        primitive:(MTLPrimitiveType)primitive
           matrix:(Mat)transform {
    if (vertices.empty())
        return;
    Uniform u = {transform, 0};
    [encoder setVertexBytes:vertices.data() length:vertices.size() * sizeof(editorview::Vertex) atIndex:0];
    [encoder setVertexBytes:&u length:sizeof(u) atIndex:1];
    [encoder drawPrimitives:primitive vertexStart:0 vertexCount:vertices.size()];
}
- (void)drawGuide:(const editorview::Vertices &)vertices gl:(GLenum)primitive matrix:(Mat)transform {
    if (vertices.empty())
        return;
    glUniformMatrix4fv(_mvp, 1, GL_FALSE, (float *)&transform);
    glUniform1f(_tint, 0);
    glBindBuffer(GL_ARRAY_BUFFER, _guideBuffer);
    glBufferData(GL_ARRAY_BUFFER, vertices.size() * sizeof(editorview::Vertex), vertices.data(),
                 GL_STREAM_DRAW);
    glEnableVertexAttribArray(0);
    glEnableVertexAttribArray(1);
    glVertexAttribPointer(0, 3, GL_FLOAT, GL_FALSE, 24, (void *)0);
    glVertexAttribPointer(1, 3, GL_FLOAT, GL_FALSE, 24, (void *)12);
    glDrawArrays(primitive, 0, (GLsizei)vertices.size());
}
- (DrawPart *)selectedPart {
    if (_playing || !_selected.length)
        return nil;
    for (DrawPart *p in _draws)
        if ([p.key isEqual:_selected])
            return p;
    return nil;
}
- (void)drawInMTKView:(MTKView *)view {
    MTLRenderPassDescriptor *pass = view.currentRenderPassDescriptor;
    id<CAMetalDrawable> drawable = view.currentDrawable;
    if (!pass || !drawable)
        return;
    id<MTLCommandBuffer> cmd = [_queue commandBuffer];
    id<MTLRenderCommandEncoder> enc = [cmd renderCommandEncoderWithDescriptor:pass];
    [enc setRenderPipelineState:_pipeline];
    [enc setDepthStencilState:nil];
    Mat camera = [self camera];
    [self drawGuide:editorview::sky([self theme])
              metal:enc
          primitive:MTLPrimitiveTypeTriangle
             matrix:matrix_identity_float4x4];
    [enc setDepthStencilState:_depth];
    if (_wireframeEnabled && !_playing)
        [enc setTriangleFillMode:MTLTriangleFillModeLines];
    for (DrawPart *p in _draws)
        if (p.metal && [self visible:p]) {
            Uniform u = {simd_mul(camera, [self model:p.key]), float(!_playing && [p.key isEqual:_selected])};
            [enc setVertexBuffer:p.metal offset:0 atIndex:0];
            [enc setVertexBytes:&u length:sizeof(u) atIndex:1];
            [enc drawPrimitives:MTLPrimitiveTypeTriangle vertexStart:0 vertexCount:p.count];
        }
    if (!_playing) {
        DrawPart *p = [self selectedPart];
        if (p)
            [self drawGuide:editorview::selectionCorners(p->bounds)
                      metal:enc
                  primitive:MTLPrimitiveTypeLine
                     matrix:simd_mul(camera, [self model:p.key])];
        [self drawGuide:editorview::axesGuide(_editCamera, self.bounds.size.width, self.bounds.size.height)
                  metal:enc
              primitive:MTLPrimitiveTypeLine
                 matrix:matrix_identity_float4x4];
    }
    [enc endEncoding];
    void (^probe)(BOOL) = self.probe;
    if (probe && _draws.count) {
        self.probe = nil;
        BOOL sceneProbe = self.probeScene;
        auto bg = editorview::horizonColor([self theme]);
        id<MTLBuffer> pixel = [view.device newBufferWithLength:256 options:MTLResourceStorageModeShared];
        id<MTLBlitCommandEncoder> copy = [cmd blitCommandEncoder];
        [copy copyFromTexture:drawable.texture
                         sourceSlice:0
                         sourceLevel:0
                        sourceOrigin:MTLOriginMake(drawable.texture.width / 2, drawable.texture.height / 2, 0)
                          sourceSize:MTLSizeMake(1, 1, 1)
                            toBuffer:pixel
                   destinationOffset:0
              destinationBytesPerRow:256
            destinationBytesPerImage:256];
        [copy endEncoding];
        [cmd addCompletedHandler:^(id<MTLCommandBuffer> cb) {
          uint8_t *bgra = (uint8_t *)pixel.contents;
          BOOL passed = cb.status == MTLCommandBufferStatusCompleted &&
                        (sceneProbe ? (fabs(bgra[2] - 255 * bg[0]) + fabs(bgra[1] - 255 * bg[1]) +
                                           fabs(bgra[0] - 255 * bg[2]) >
                                       12)
                                    : (bgra[2] > 210 && bgra[1] < 65));
          dispatch_async(dispatch_get_main_queue(), ^{
            probe(passed);
          });
        }];
    }
    [cmd presentDrawable:drawable];
    [cmd commit];
}
- (void)drawGL {
    if (!_gl.window || !_program)
        return;
    if (_gl.openGLContext.view != _gl)
        [_gl.openGLContext setView:_gl];
    [_gl.openGLContext makeCurrentContext];
    [_gl.openGLContext update];
    NSRect bounds = [_gl convertRectToBacking:_gl.bounds];
    glViewport(0, 0, bounds.size.width, bounds.size.height);
    glEnable(GL_DEPTH_TEST);
    glClearColor(.40, .54, .57, 1);
    glClear(GL_COLOR_BUFFER_BIT | GL_DEPTH_BUFFER_BIT);
    glUseProgram(_program);
    glBindVertexArray(_vao);
    Mat camera = [self camera];
    glPolygonMode(GL_FRONT_AND_BACK, GL_FILL);
    glDisable(GL_DEPTH_TEST);
    glDepthMask(GL_FALSE);
    [self drawGuide:editorview::sky([self theme]) gl:GL_TRIANGLES matrix:matrix_identity_float4x4];
    glEnable(GL_DEPTH_TEST);
    glDepthMask(GL_TRUE);
    if (_wireframeEnabled && !_playing)
        glPolygonMode(GL_FRONT_AND_BACK, GL_LINE);
    for (DrawPart *p in _draws)
        if (p.gl && [self visible:p]) {
            Mat transform = simd_mul(camera, [self model:p.key]);
            glUniformMatrix4fv(_mvp, 1, GL_FALSE, (float *)&transform);
            glUniform1f(_tint, !_playing && [p.key isEqual:_selected]);
            glBindBuffer(GL_ARRAY_BUFFER, p.gl);
            glEnableVertexAttribArray(0);
            glVertexAttribPointer(0, 3, GL_FLOAT, GL_FALSE, 24, (void *)0);
            glEnableVertexAttribArray(1);
            glVertexAttribPointer(1, 3, GL_FLOAT, GL_FALSE, 24, (void *)12);
            glDrawArrays(GL_TRIANGLES, 0, (GLsizei)p.count);
        }
    glPolygonMode(GL_FRONT_AND_BACK, GL_FILL);
    if (!_playing) {
        DrawPart *p = [self selectedPart];
        if (p)
            [self drawGuide:editorview::selectionCorners(p->bounds)
                         gl:GL_LINES
                     matrix:simd_mul(camera, [self model:p.key])];
        [self drawGuide:editorview::axesGuide(_editCamera, self.bounds.size.width, self.bounds.size.height)
                     gl:GL_LINES
                 matrix:matrix_identity_float4x4];
    }
    if (self.probe && _draws.count) {
        unsigned char rgba[4] = {};
        glReadPixels(bounds.size.width / 2, bounds.size.height / 2, 1, 1, GL_RGBA, GL_UNSIGNED_BYTE, rgba);
        BOOL sceneProbe = self.probeScene;
        auto bg = editorview::horizonColor([self theme]);
        BOOL different =
            fabs(rgba[0] - 255 * bg[0]) + fabs(rgba[1] - 255 * bg[1]) + fabs(rgba[2] - 255 * bg[2]) > 12;
        BOOL passed =
            (glGetError() == GL_NO_ERROR) && (sceneProbe ? different : (rgba[0] > 210 && rgba[1] < 65));
        void (^probe)(BOOL) = self.probe;
        self.probe = nil;
        dispatch_async(dispatch_get_main_queue(), ^{
          probe(passed);
        });
    }
    [_gl.openGLContext flushBuffer];
}
- (void)resizeSubviewsWithOldSize:(NSSize)old {
    [super resizeSubviewsWithOldSize:old];
    [self redraw];
}
- (void)mouseDown:(NSEvent *)e {
    [self.window makeFirstResponder:self];
    _mouse = e.locationInWindow;
    _dragged = NO;
}
- (void)mouseDragged:(NSEvent *)e {
    if (_playing)
        return;
    NSPoint next = e.locationInWindow;
    _dragged |= hypot(next.x - _mouse.x, next.y - _mouse.y) > 1;
    float dx = next.x - _mouse.x, dy = _mouse.y - next.y;
    if (_editCamera.perspective())
        _editCamera.orbit(dx, dy);
    else
        _editCamera.pan(dx, dy, self.aspect, self.bounds.size.height);
    _mouse = next;
    [self redraw];
}
- (void)mouseUp:(NSEvent *)e {
    if (_dragged || _playing || !self.pick)
        return;
    NSPoint point = [self convertPoint:e.locationInWindow fromView:nil];
    const auto ray = _editCamera.ray(2 * point.x / self.bounds.size.width - 1,
                                     2 * point.y / self.bounds.size.height - 1, self.aspect);
    float depth = std::numeric_limits<float>::infinity();
    NSString *selected = @"";
    for (DrawPart *part in _draws) {
        if (![self visible:part])
            continue;
        const auto local = editorview::inModel(ray, sharedMatrix([self model:part.key]));
        if (editorview::intersectMesh(local, part->bounds, (const float *)part.bytes.bytes, part.count,
                                      depth))
            selected = part.key;
    }
    self.pick(selected);
}
- (void)otherMouseDown:(NSEvent *)e {
    if (e.buttonNumber != 2) {
        [super otherMouseDown:e];
        return;
    }
    [self.window makeFirstResponder:self];
    _mouse = e.locationInWindow;
}
- (void)otherMouseDragged:(NSEvent *)e {
    if (e.buttonNumber != 2 || _playing)
        return;
    NSPoint next = e.locationInWindow;
    _editCamera.pan(next.x - _mouse.x, _mouse.y - next.y, self.aspect, self.bounds.size.height);
    _mouse = next;
    [self redraw];
}
- (void)scrollWheel:(NSEvent *)e {
    if (!_playing) {
        _editCamera.dolly(e.scrollingDeltaY * (e.hasPreciseScrollingDeltas ? .11f : 1.f));
        [self redraw];
    }
}
- (NSString *)key:(NSEvent *)e {
    switch (e.keyCode) {
    case 0:
        return @"KeyA";
    case 1:
        return @"KeyS";
    case 2:
        return @"KeyD";
    case 13:
        return @"KeyW";
    case 14:
        return @"KeyE";
    case 123:
        return @"ArrowLeft";
    case 124:
        return @"ArrowRight";
    case 125:
        return @"ArrowDown";
    case 126:
        return @"ArrowUp";
    default:
        return nil;
    }
}
- (void)keyDown:(NSEvent *)e {
    if (!_playing && e.keyCode == 3 &&
        !(e.modifierFlags &
          (NSEventModifierFlagCommand | NSEventModifierFlagControl | NSEventModifierFlagOption))) {
        if (!e.isARepeat)
            [self focusSelection];
        return;
    }
    if (!_playing || (e.modifierFlags & (NSEventModifierFlagCommand | NSEventModifierFlagControl))) {
        [super keyDown:e];
        return;
    }
    if (e.keyCode == 53) {
        if (!e.isARepeat && self.stop)
            self.stop();
        return;
    }
    if (e.keyCode == 15) {
        if (!e.isARepeat && self.replay)
            self.replay();
        return;
    }
    if (e.keyCode == 49) {
        if (e.isARepeat)
            return;
        _jumps++;
    } else {
        NSString *code = [self key:e];
        if (!code) {
            [super keyDown:e];
            return;
        }
        if ([_keys containsObject:code])
            return;
        [_keys addObject:code];
    }
    if (self.inputChanged)
        self.inputChanged(_keys.allObjects, _jumps, NO);
}
- (void)keyUp:(NSEvent *)e {
    NSString *code = [self key:e];
    if (code && [_keys containsObject:code]) {
        [_keys removeObject:code];
        if (self.inputChanged)
            self.inputChanged(_keys.allObjects, _jumps, NO);
    } else
        [super keyUp:e];
}
- (void)clearKeys:(BOOL)paused {
    [_keys removeAllObjects];
    if (_playing && self.inputChanged)
        self.inputChanged(@[], _jumps, paused);
}
- (BOOL)resignFirstResponder {
    [self clearKeys:!self.window.isKeyWindow || self.window.miniaturized || self.window.attachedSheet != nil];
    return [super resignFirstResponder];
}
@end
