#import "GameUIGPU.h"
#import <MetalKit/MetalKit.h>
#import <OpenGL/gl3.h>
#include <map>
#include <cstddef>
#include "../shared/game_ui_budget.hpp"
#include <atomic>

using namespace gameuipaint;
@interface VRGameUIGLView : NSOpenGLView
@property(nonatomic,copy) void (^render)(void);
@end
@implementation VRGameUIGLView
- (void)drawRect:(NSRect)rect { if(self.render)self.render(); }
@end
namespace {
// All UI texture owners share the same process ledger, including retirement.
std::atomic<uint64_t> nextCanvasOwner{1};
// Every GL operation restores the context of the world viewport (or nil).
struct GLCurrent {
    CGLContextObj old=nullptr; bool entered=false,restored=false;
    explicit GLCurrent(NSOpenGLContext *context):old(CGLGetCurrentContext()){
        if(old)CGLRetainContext(old);
        entered=context && CGLSetCurrentContext(context.CGLContextObj)==kCGLNoError;
    }
    bool restore(){if(restored)return true;restored=CGLSetCurrentContext(old)==kCGLNoError;if(!restored)gameuibudget::processLedger().poison();return restored;}
    ~GLCurrent(){restore();if(old)CGLReleaseContext(old);}
};
NSString *const metalSource=@"#include <metal_stdlib>\nusing namespace metal;\n"
"struct V{float2 p;float2 uv;float4 c;};struct O{float4 p[[position]];float2 uv;float4 c;};"
"vertex O vmain(const device V *v[[buffer(0)]],uint i[[vertex_id]]){O o;o.p=float4(v[i].p,0,1);o.uv=v[i].uv;o.c=v[i].c;return o;}"
"fragment float4 solid(O i[[stage_in]]){return i.c;}"
"fragment float4 image(O i[[stage_in]],texture2d<float> t[[texture(0)]]){constexpr sampler s(coord::normalized,address::clamp_to_edge,filter::linear);return t.sample(s,i.uv)*i.c;}";
const char *glVertex="#version 150\nin vec2 p;in vec2 uv;in vec4 c;out vec2 t;out vec4 color;void main(){gl_Position=vec4(p,0,1);t=uv;color=c;}";
const char *glFragment="#version 150\nin vec2 t;in vec4 color;out vec4 outColor;uniform sampler2D image;uniform int textured;void main(){outColor=(textured!=0?texture(image,t):vec4(1))*color;}";
GLuint shader(GLenum kind,const char *source) {
    GLuint value=glCreateShader(kind);glShaderSource(value,1,&source,nullptr);glCompileShader(value);
    GLint ok=0;glGetShaderiv(value,GL_COMPILE_STATUS,&ok);if(!ok){glDeleteShader(value);return 0;}return value;
}
}
@interface VRGameUIGPU () <MTKViewDelegate>
@end
@implementation VRGameUIGPU {
    NSView *_container,*_cover;
    MTKView *_metal;
    VRGameUIGLView *_gl;
    id<MTLCommandQueue> _queue;
    id<MTLRenderPipelineState> _solid,_image;
    id<MTLCommandBuffer> _lastCommand;
    NSMutableDictionary<NSString *,id<MTLTexture>> *_textures;
    GLuint _program,_vao,_vbo;
    GLint _textured;
    std::map<std::string,GLuint> _glTextures;
    GLsync _fence;
    std::shared_ptr<Plan> _plan;
    uint64_t _resident, _budgetOwner;
    gameuibudget::GPULease _budget;
    BOOL _retiring,_closed,_faulted;
    NSTimeInterval _retirementDeadline;
    uint64_t _drawGeneration,_watchedGeneration;
    void (^_retired)(BOOL,NSString *);
    NSString *_retirementIssue;
}
+ (BOOL)availableForUpload:(NSString **)error {
    if(gameuibudget::processLedger().snapshot().poisoned){if(error)*error=@"UI GPU 완료를 확인하지 못했습니다. 초안을 저장하고 앱을 다시 실행하세요.";return NO;}
    return gameuibudget::processLedger().snapshot().gpuBytes<gameuibudget::MaxGPUBytes;
}
- (instancetype)initWithBackend:(NSString *)backend error:(NSString **)error {
    if(!(self=[super init]))return nil;
    _budgetOwner=nextCanvasOwner.fetch_add(1);
    _textures=[NSMutableDictionary dictionary];
    if([backend isEqual:@"metal"]) {
        id<MTLDevice> device=MTLCreateSystemDefaultDevice();NSError *issue=nil;
        if(!device){if(error)*error=@"Metal UI 장치를 만들지 못했습니다.";return nil;}
        _metal=[[MTKView alloc] initWithFrame:NSZeroRect device:device];_metal.colorPixelFormat=MTLPixelFormatBGRA8Unorm;
        _metal.clearColor=MTLClearColorMake(.07,.085,.11,1);_metal.paused=YES;_metal.enableSetNeedsDisplay=YES;_metal.delegate=self;
        id<MTLLibrary> library=[device newLibraryWithSource:metalSource options:nil error:&issue];
        MTLRenderPipelineDescriptor *d=[MTLRenderPipelineDescriptor new];d.vertexFunction=[library newFunctionWithName:@"vmain"];
        d.colorAttachments[0].pixelFormat=_metal.colorPixelFormat;d.colorAttachments[0].blendingEnabled=YES;
        d.colorAttachments[0].sourceRGBBlendFactor=MTLBlendFactorOne;d.colorAttachments[0].destinationRGBBlendFactor=MTLBlendFactorOneMinusSourceAlpha;
        d.colorAttachments[0].sourceAlphaBlendFactor=MTLBlendFactorOne;d.colorAttachments[0].destinationAlphaBlendFactor=MTLBlendFactorOneMinusSourceAlpha;
        if(library){d.fragmentFunction=[library newFunctionWithName:@"solid"];_solid=[device newRenderPipelineStateWithDescriptor:d error:&issue];
            d.fragmentFunction=[library newFunctionWithName:@"image"];_image=[device newRenderPipelineStateWithDescriptor:d error:&issue];}
        _queue=[device newCommandQueue];
        if(!_solid||!_image||!_queue){if(error)*error=issue.localizedDescription?:@"Metal UI pipeline 준비 실패";return nil;}
    } else if([backend isEqual:@"opengl"]) {
        NSOpenGLPixelFormatAttribute attrs[]={NSOpenGLPFAOpenGLProfile,NSOpenGLProfileVersion3_2Core,NSOpenGLPFADoubleBuffer,NSOpenGLPFAColorSize,32,0};
        NSOpenGLPixelFormat *format=[[NSOpenGLPixelFormat alloc] initWithAttributes:attrs];
        _gl=format?[[VRGameUIGLView alloc] initWithFrame:NSZeroRect pixelFormat:format]:nil;
        if(!_gl.openGLContext){if(error)*error=@"OpenGL UI 장치를 만들지 못했습니다.";return nil;}
        _gl.wantsBestResolutionOpenGLSurface=YES;GLCurrent current(_gl.openGLContext);
        if(!current.entered){if(error)*error=@"OpenGL UI context 준비 실패";return nil;}
        GLint max=0;glGetIntegerv(GL_MAX_TEXTURE_SIZE,&max);
        GLuint vertex=shader(GL_VERTEX_SHADER,glVertex),fragment=shader(GL_FRAGMENT_SHADER,glFragment);
        _program=glCreateProgram();if(vertex)glAttachShader(_program,vertex);if(fragment)glAttachShader(_program,fragment);
        glBindAttribLocation(_program,0,"p");glBindAttribLocation(_program,1,"uv");glBindAttribLocation(_program,2,"c");
        glLinkProgram(_program);GLint ok=0;glGetProgramiv(_program,GL_LINK_STATUS,&ok);glDeleteShader(vertex);glDeleteShader(fragment);
        if(!ok||max<MaxTextureSide){if(error)*error=@"OpenGL UI shader 또는 2048 텍스처 지원 부족";return nil;}
        glUseProgram(_program);_textured=glGetUniformLocation(_program,"textured");glUniform1i(glGetUniformLocation(_program,"image"),0);
        glGenVertexArrays(1,&_vao);glBindVertexArray(_vao);glGenBuffers(1,&_vbo);glBindBuffer(GL_ARRAY_BUFFER,_vbo);
        glEnableVertexAttribArray(0);glVertexAttribPointer(0,2,GL_FLOAT,GL_FALSE,sizeof(Vertex),(void *)offsetof(Vertex,x));
        glEnableVertexAttribArray(1);glVertexAttribPointer(1,2,GL_FLOAT,GL_FALSE,sizeof(Vertex),(void *)offsetof(Vertex,u));
        glEnableVertexAttribArray(2);glVertexAttribPointer(2,4,GL_FLOAT,GL_FALSE,sizeof(Vertex),(void *)offsetof(Vertex,r));
        if(glGetError()!=GL_NO_ERROR){if(error)*error=@"OpenGL UI buffer 준비 실패";return nil;}
        __weak VRGameUIGPU *weak=self;_gl.render=^{[weak drawGL];};
    } else {if(error)*error=@"사용 가능한 Metal/OpenGL 장치를 선택하세요.";return nil;}
    if(gameuibudget::processLedger().snapshot().poisoned){if(error)*error=@"UI GPU context를 복원하지 못했습니다. 앱을 다시 실행하세요.";return nil;}
    _container=[[NSView alloc] initWithFrame:NSZeroRect];_container.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;
    NSView *drawing=_metal?:_gl;drawing.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;[_container addSubview:drawing];
    _cover=[[NSView alloc] initWithFrame:NSZeroRect];_cover.wantsLayer=YES;_cover.layer.backgroundColor=[NSColor colorWithSRGBRed:.07 green:.085 blue:.11 alpha:1].CGColor;
    _cover.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;[_container addSubview:_cover positioned:NSWindowAbove relativeTo:drawing];
    return self;
}
- (NSView *)view {return _container;}
- (BOOL)needsRecreation {return _faulted;}
- (void)report:(NSString *)message {if(!_faulted){_cover.hidden=NO;++_drawGeneration;_faulted=YES;_plan.reset();if(self.failed)self.failed(message);}}
- (BOOL)install:(std::shared_ptr<Plan>)plan pixels:(const std::vector<PixelBuffer> &)pixels error:(NSString **)error {
    if(_closed||_faulted||_retiring||_budget||gameuibudget::processLedger().snapshot().poisoned){if(error)*error=@"UI 그래픽 자원이 아직 해제되지 않았습니다.";return NO;}
    // Full pixel validation ran on the worker, before this immutable bundle.
    if(!plan || plan->textureBytes>MaxResidentBytes){if(error)*error=@"UI 텍스처 예산 오류";return NO;}
    std::string budgetError;
    _budget=gameuibudget::processLedger().reserveGPU(plan->textureBytes,{_budgetOwner,1},budgetError);
    if(!_budget){if(error)*error=[NSString stringWithUTF8String:budgetError.c_str()];return NO;}
    _resident=plan->textureBytes;
    if(_metal) {
        for(const auto &p:pixels){MTLTextureDescriptor *d=[MTLTextureDescriptor texture2DDescriptorWithPixelFormat:MTLPixelFormatRGBA8Unorm width:p.width height:p.height mipmapped:NO];
            d.usage=MTLTextureUsageShaderRead;d.storageMode=_metal.device.hasUnifiedMemory?MTLStorageModeShared:MTLStorageModeManaged;
            id<MTLTexture> texture=[_metal.device newTextureWithDescriptor:d];
            if(!texture){if(error)*error=@"Metal UI 텍스처 할당 실패";return NO;}
            [texture replaceRegion:MTLRegionMake2D(0,0,p.width,p.height) mipmapLevel:0 withBytes:p.rgba.data() bytesPerRow:p.width*4];
            _textures[[[NSString alloc] initWithBytes:p.key.data() length:p.key.size() encoding:NSUTF8StringEncoding]]=texture;}
    } else {
        GLCurrent current(_gl.openGLContext);if(!current.entered){if(error)*error=@"OpenGL UI context 연결 실패";return NO;}glActiveTexture(GL_TEXTURE0);glPixelStorei(GL_UNPACK_ALIGNMENT,1);
        _budget.markSubmitted();
        try { for(const auto &p:pixels){
            // Charge submitted uploads before the API call. Even a failed
            // bundle retains its partial allocations until clear's fence.
            auto entry=_glTextures.emplace(p.key,0);GLuint &texture=entry.first->second;glGenTextures(1,&texture);glBindTexture(GL_TEXTURE_2D,texture);
            glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_LINEAR);
            glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_S,GL_CLAMP_TO_EDGE);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_T,GL_CLAMP_TO_EDGE);
            glTexImage2D(GL_TEXTURE_2D,0,GL_RGBA8,p.width,p.height,0,GL_RGBA,GL_UNSIGNED_BYTE,p.rgba.data());
            if(!texture||glGetError()!=GL_NO_ERROR){if(error)*error=@"OpenGL UI 텍스처 할당 실패";return NO;}}}catch(const std::exception &){if(error)*error=@"OpenGL UI 자원 목록 할당 실패";return NO;}
    }
    if(gameuibudget::processLedger().snapshot().poisoned){if(error)*error=@"UI GPU context를 복원하지 못했습니다. 앱을 다시 실행하세요.";return NO;}
    _plan=std::move(plan);_cover.hidden=NO;++_drawGeneration;[self redraw];return YES;
}
- (void)redraw {if(!_closed)[(_metal?:_gl) setNeedsDisplay:YES];}
- (void)reveal {
    if(gameuibudget::processLedger().snapshot().poisoned){[self report:@"UI GPU 완료 또는 context 복원을 확인하지 못했습니다. 앱을 다시 실행하세요."];return;}
    if(_cover.hidden)return;_cover.hidden=YES;if(self.presented)self.presented();
}
- (void)watchFrame:(uint64_t)serial {
    if(!_plan||_retiring||_watchedGeneration==serial)return;_watchedGeneration=serial;
    __weak VRGameUIGPU *weak=self;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,5*NSEC_PER_SEC),dispatch_get_main_queue(),^{VRGameUIGPU *self=weak;
        if(!self||self->_closed||self->_faulted||self->_retiring||!self->_plan||self->_drawGeneration!=serial||self->_cover.hidden)return;
        gameuibudget::processLedger().poison();[self report:@"UI GPU frame 완료 시간이 지났습니다. 초안을 저장하고 앱을 다시 실행하세요."];
    });
}
- (void)drawInMTKView:(MTKView *)view {
    if(_closed||_faulted)return;
    if(gameuibudget::processLedger().snapshot().poisoned){[self report:@"UI GPU 완료를 확인하지 못했습니다. 앱을 다시 실행하세요."];return;}
    MTLRenderPassDescriptor *pass=view.currentRenderPassDescriptor;id<CAMetalDrawable> drawable=view.currentDrawable;
    if(!pass||!drawable)return;
    id<MTLCommandBuffer> command=[_queue commandBuffer];id<MTLRenderCommandEncoder> encoder=[command renderCommandEncoderWithDescriptor:pass];
    if(!command||!encoder){[self report:@"Metal UI frame 준비 실패"];return;}
    if(_plan && !_retiring)_budget.markSubmitted();
    if(_plan && !_retiring)for(const auto &draw:_plan->draws){[encoder setRenderPipelineState:draw.texture.empty()?_solid:_image];
        [encoder setVertexBytes:draw.vertices.data() length:sizeof(draw.vertices) atIndex:0];
        if(!draw.texture.empty()){NSString *key=[[NSString alloc] initWithBytes:draw.texture.data() length:draw.texture.size() encoding:NSUTF8StringEncoding];[encoder setFragmentTexture:_textures[key] atIndex:0];}
        [encoder drawPrimitives:MTLPrimitiveTypeTriangle vertexStart:0 vertexCount:6];}
    [encoder endEncoding];[command presentDrawable:drawable];_lastCommand=command;
    const uint64_t serial=_drawGeneration;__weak VRGameUIGPU *weak=self;
    [command addCompletedHandler:^(id<MTLCommandBuffer> done){NSString *message=done.status==MTLCommandBufferStatusError ? (done.error.localizedDescription?:@"Metal UI 실행 오류"):nil;
        dispatch_async(dispatch_get_main_queue(),^{VRGameUIGPU *self=weak;if(!self)return;if(message){[self report:message];return;}
            if(!self->_closed&&!self->_faulted&&!self->_retiring&&self->_plan&&self->_drawGeneration==serial)[self reveal];});}];
    [command commit];
    [self watchFrame:serial];
}
- (void)mtkView:(MTKView *)view drawableSizeWillChange:(CGSize)size {[self redraw];}
- (void)drawGL {
    if(_closed||_faulted)return;if(gameuibudget::processLedger().snapshot().poisoned){[self report:@"UI GPU 완료를 확인하지 못했습니다. 앱을 다시 실행하세요."];return;}GLCurrent current(_gl.openGLContext);if(!current.entered){gameuibudget::processLedger().poison();[self report:@"OpenGL UI context 연결 실패 · 앱을 다시 실행하세요."];return;}[_gl.openGLContext update];
    NSRect pixels=[_gl convertRectToBacking:_gl.bounds];glViewport(0,0,(GLsizei)pixels.size.width,(GLsizei)pixels.size.height);
    glDisable(GL_DEPTH_TEST);glDisable(GL_CULL_FACE);glDisable(GL_SCISSOR_TEST);glDisable(GL_FRAMEBUFFER_SRGB);
    glEnable(GL_BLEND);glBlendFunc(GL_ONE,GL_ONE_MINUS_SRC_ALPHA);glClearColor(.07,.085,.11,1);glClear(GL_COLOR_BUFFER_BIT);
    glUseProgram(_program);glBindVertexArray(_vao);glBindBuffer(GL_ARRAY_BUFFER,_vbo);glActiveTexture(GL_TEXTURE0);
    if(_plan && !_retiring)for(const auto &draw:_plan->draws){glBufferData(GL_ARRAY_BUFFER,sizeof(draw.vertices),draw.vertices.data(),GL_STREAM_DRAW);
        glUniform1i(_textured,!draw.texture.empty());if(!draw.texture.empty())glBindTexture(GL_TEXTURE_2D,_glTextures.at(draw.texture));glDrawArrays(GL_TRIANGLES,0,6);}
    if(_fence)glDeleteSync(_fence);_fence=glFenceSync(GL_SYNC_GPU_COMMANDS_COMPLETE,0);glFlush();[_gl.openGLContext flushBuffer];
    const BOOL rendered=_fence&&glGetError()==GL_NO_ERROR;
    if(!current.restore()||!rendered)[self report:@"OpenGL UI 실행 또는 context 복원 오류"];
    else {[self watchFrame:_drawGeneration];[self revealGL:_drawGeneration];}
}
- (void)revealGL:(uint64_t)serial {
    if(_closed||_faulted||_retiring||!_plan||serial!=_drawGeneration||!_fence)return;
    GLenum status;{GLCurrent current(_gl.openGLContext);status=current.entered?glClientWaitSync(_fence,0,0):GL_WAIT_FAILED;if(!current.restore())status=GL_WAIT_FAILED;}
    if(status==GL_ALREADY_SIGNALED||status==GL_CONDITION_SATISFIED){[self reveal];return;}
    if(status==GL_WAIT_FAILED){gameuibudget::processLedger().poison();[self report:@"OpenGL UI frame 완료 확인 실패 · 앱을 다시 실행하세요."];return;}
    __weak VRGameUIGPU *weak=self;dispatch_after(dispatch_time(DISPATCH_TIME_NOW,10*NSEC_PER_MSEC),dispatch_get_main_queue(),^{[weak revealGL:serial];});
}
- (void)clear:(void (^)(BOOL,NSString *))completion {
    _cover.hidden=NO;++_drawGeneration;_plan.reset();_retired=[completion copy];
    if(!_retiring){_retiring=YES;_retirementIssue=nil;_retirementDeadline=NSProcessInfo.processInfo.systemUptime+5;
        if(_gl && _resident){GLCurrent current(_gl.openGLContext);if(_fence&&current.entered)glDeleteSync(_fence);
            // The final draw fence may predate a failed upload. Fence every
            // issued upload/draw now, then release only after it completes.
            _fence=current.entered?glFenceSync(GL_SYNC_GPU_COMMANDS_COMPLETE,0):nullptr;if(current.entered)glFlush();
            if(!_fence||glGetError()!=GL_NO_ERROR){gameuibudget::processLedger().poison();_faulted=YES;_retirementIssue=@"OpenGL UI upload 완료 확인 실패 · 앱을 다시 실행하세요.";}}
        [self pollRetirement];
    }[self redraw];
}
- (void)pollRetirement {
    BOOL ready=YES;NSString *issue=_retirementIssue;
    if(_metal && _lastCommand){MTLCommandBufferStatus status=_lastCommand.status;ready=status==MTLCommandBufferStatusCompleted||status==MTLCommandBufferStatusError;if(status==MTLCommandBufferStatusError)issue=@"Metal UI 이전 frame 오류";}
    if(_gl && _fence){GLCurrent current(_gl.openGLContext);GLenum status=current.entered?glClientWaitSync(_fence,0,0):GL_WAIT_FAILED;ready=status==GL_ALREADY_SIGNALED||status==GL_CONDITION_SATISFIED;if(status==GL_WAIT_FAILED){issue=@"OpenGL UI 자원 완료 확인 실패 · 앱을 다시 실행하세요.";ready=YES;_faulted=YES;gameuibudget::processLedger().poison();}}
    if(!ready && NSProcessInfo.processInfo.systemUptime>=_retirementDeadline){ready=YES;gameuibudget::processLedger().poison();_faulted=YES;issue=@"UI GPU 완료 확인 시간이 지났습니다. 초안을 저장하고 앱을 다시 실행하세요.";}
    if(!ready){dispatch_after(dispatch_time(DISPATCH_TIME_NOW,10*NSEC_PER_MSEC),dispatch_get_main_queue(),^{[self pollRetirement];});return;}
    // A failed fence must never allow another upload into this context.
    if(_gl){GLCurrent current(_gl.openGLContext);
        BOOL deleted=current.entered;
        if(current.entered){if(_fence){glDeleteSync(_fence);_fence=nullptr;}for(auto &t:_glTextures)glDeleteTextures(1,&t.second);deleted=glGetError()==GL_NO_ERROR;}
        if(!current.restore()||!deleted){gameuibudget::processLedger().poison();_faulted=YES;issue=@"OpenGL UI 자원 해제를 확인하지 못했습니다. 앱을 다시 실행하세요.";}else _glTextures.clear();
    }
    [_textures removeAllObjects];_lastCommand=nil;
    if(gameuibudget::processLedger().snapshot().poisoned){_budget.quarantine();_faulted=YES;issue=issue?:@"UI GPU 완료 또는 context 복원을 확인하지 못했습니다. 앱을 다시 실행하세요.";}else _budget.complete();
    _resident=0;_retiring=NO;
    void (^done)(BOOL,NSString *)=_retired;_retired=nil;_retirementIssue=nil;if(done)done(!issue,issue);
}
- (void)close {
    if(_closed)return;_closed=YES;_metal.delegate=nil;_gl.render=nil;self.failed=nil;self.presented=nil;
    [self clear:^(BOOL ok,NSString *issue){[self.view removeFromSuperview];}];
}
- (void)dealloc {
    _metal.delegate=nil;
    [_textures removeAllObjects];_lastCommand=nil;_plan.reset();
    if(_gl){GLCurrent current(_gl.openGLContext);BOOL deleted=current.entered;
        if(current.entered){if(_fence)glDeleteSync(_fence);for(auto &t:_glTextures)glDeleteTextures(1,&t.second);if(_vbo)glDeleteBuffers(1,&_vbo);if(_vao)glDeleteVertexArrays(1,&_vao);if(_program)glDeleteProgram(_program);deleted=glGetError()==GL_NO_ERROR;}
        if(!current.restore()||!deleted){if(_budget||!_glTextures.empty()){_budget.quarantine();gameuibudget::processLedger().poison();}}
    }
}
@end
