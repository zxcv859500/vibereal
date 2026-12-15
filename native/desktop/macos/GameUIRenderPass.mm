#import "GameUIRenderPass.h"
#import <OpenGL/gl3.h>
#include <map>
#include <stdexcept>
#include <cstddef>
#include <cstring>

using namespace gameuipaint;
VRGameUIRenderResources::VRGameUIRenderResources(Plan p,std::vector<PixelBuffer> &&v,
        gameuibudget::CPUAdmission &&a)
    :plan(std::make_shared<const Plan>(std::move(p))),pixels(std::move(v)) {
    if(!a)throw std::invalid_argument("UI CPU preparation admission is required");
    validate(*plan,pixels);
    // Until this final noexcept transfer, the caller retains admission even
    // if plan allocation or pixel validation throws during construction.
    admission_=std::move(a);
}
VRGameUIRenderResources::VRGameUIRenderResources(Plan p,std::vector<PixelBuffer> &&v,gameuischeduler::Lease &&a)
    :plan(std::make_shared<const Plan>(std::move(p))),pixels(std::move(v)) {
    if(!a||a.cancelled())throw std::invalid_argument("UI scheduled preparation admission is required");
    validate(*plan,pixels);scheduled_=std::move(a);
}
namespace {
NSString *text(const std::string &s){return [[NSString alloc] initWithBytes:s.data() length:s.size() encoding:NSUTF8StringEncoding];}
BOOL fail(NSString **e,NSString *s){if(e)*e=s;return NO;}
NSString *const source=@"#include <metal_stdlib>\nusing namespace metal;\n"
"struct V{float2 p;float2 uv;float4 c;};struct O{float4 p[[position]];float2 uv;float4 c;};"
"vertex O vmain(const device V*v[[buffer(0)]],uint i[[vertex_id]]){O o;o.p=float4(v[i].p,0,1);o.uv=v[i].uv;o.c=v[i].c;return o;}"
"float3 srgbToLinear(float3 c){c=max(c,0.0);return select(c/12.92,pow((c+0.055)/1.055,float3(2.4)),c>0.04045);}"
"float4 linearPremul(float4 c){float3 straight=c.a>1e-6?c.rgb/c.a:float3(0);return float4(srgbToLinear(straight)*c.a,c.a);}"
"float4 linearSample(texture2d<float>t,float2 uv){uint2 size=uint2(t.get_width(),t.get_height());float2 p=clamp(uv,float2(0),float2(1))*float2(size)-0.5;int2 base=int2(floor(p)),limit=int2(size)-1;float2 f=fract(p);int2 a=clamp(base,int2(0),limit),b=clamp(base+int2(1,0),int2(0),limit),c=clamp(base+int2(0,1),int2(0),limit),d=clamp(base+int2(1,1),int2(0),limit);float4 top=mix(linearPremul(t.read(uint2(a))),linearPremul(t.read(uint2(b))),f.x);float4 bottom=mix(linearPremul(t.read(uint2(c))),linearPremul(t.read(uint2(d))),f.x);return mix(top,bottom,f.y);}"
"fragment float4 solid(O i[[stage_in]]){return linearPremul(i.c);}"
"fragment float4 image(O i[[stage_in]],texture2d<float>t[[texture(0)]]){return linearSample(t,i.uv)*linearPremul(i.c);}";
const char *vs="#version 150\nin vec2 p;in vec2 uv;in vec4 c;out vec2 t;out vec4 color;void main(){gl_Position=vec4(p,0,1);t=uv;color=c;}";
const char *fs="#version 150\nin vec2 t;in vec4 color;out vec4 outColor;uniform sampler2D image;uniform int textured;vec3 srgbToLinear(vec3 c){c=max(c,vec3(0));return mix(c/12.92,pow((c+0.055)/1.055,vec3(2.4)),step(vec3(0.04045),c));}vec4 linearPremul(vec4 c){vec3 straight=c.a>1e-6?c.rgb/c.a:vec3(0);return vec4(srgbToLinear(straight)*c.a,c.a);}vec4 linearSample(vec2 uv){ivec2 size=textureSize(image,0);vec2 p=clamp(uv,vec2(0),vec2(1))*vec2(size)-vec2(0.5);ivec2 base=ivec2(floor(p)),limit=size-ivec2(1);vec2 f=fract(p);ivec2 a=clamp(base,ivec2(0),limit),b=clamp(base+ivec2(1,0),ivec2(0),limit),c=clamp(base+ivec2(0,1),ivec2(0),limit),d=clamp(base+ivec2(1,1),ivec2(0),limit);vec4 top=mix(linearPremul(texelFetch(image,a,0)),linearPremul(texelFetch(image,b,0)),f.x);vec4 bottom=mix(linearPremul(texelFetch(image,c,0)),linearPremul(texelFetch(image,d,0)),f.x);return mix(top,bottom,f.y);}void main(){outColor=textured!=0?linearSample(t)*linearPremul(color):linearPremul(color);} ";
GLuint shader(GLenum type,const char *code){GLuint s=glCreateShader(type);glShaderSource(s,1,&code,nullptr);glCompileShader(s);GLint ok=0;glGetShaderiv(s,GL_COMPILE_STATUS,&ok);if(!ok){glDeleteShader(s);return 0;}return s;}
bool samplerObjects(){GLint major=0,minor=0;glGetIntegerv(GL_MAJOR_VERSION,&major);glGetIntegerv(GL_MINOR_VERSION,&minor);if(major>3||(major==3&&minor>=3))return true;GLint count=0;glGetIntegerv(GL_NUM_EXTENSIONS,&count);for(GLint i=0;i<count;i++){const char *e=(const char *)glGetStringi(GL_EXTENSIONS,i);if(e&&std::strcmp(e,"GL_ARB_sampler_objects")==0)return true;}return false;}
// Do not leak world rendering state, including unpack PBO state during upload.
struct GLState {
    GLint program,vao,buffer,active,texture,sampler,unpack,unpackBuffer,row,skipRows,skipPixels;
    GLint viewport[4],scissor[4],srcRGB,dstRGB,srcAlpha,dstAlpha,eqRGB,eqAlpha;
    GLboolean depth,cull,clip,srgb,blend,stencil,discard,depthMask,colorMask[4]; GLint polygon[2];bool samplers;
    explicit GLState(bool supported):samplers(supported){glGetIntegerv(GL_CURRENT_PROGRAM,&program);glGetIntegerv(GL_VERTEX_ARRAY_BINDING,&vao);glGetIntegerv(GL_ARRAY_BUFFER_BINDING,&buffer);
        glGetIntegerv(GL_ACTIVE_TEXTURE,&active);glActiveTexture(GL_TEXTURE0);glGetIntegerv(GL_TEXTURE_BINDING_2D,&texture);if(samplers)glGetIntegerv(GL_SAMPLER_BINDING,&sampler);
        glGetIntegerv(GL_UNPACK_ALIGNMENT,&unpack);glGetIntegerv(GL_PIXEL_UNPACK_BUFFER_BINDING,&unpackBuffer);glGetIntegerv(GL_UNPACK_ROW_LENGTH,&row);glGetIntegerv(GL_UNPACK_SKIP_ROWS,&skipRows);glGetIntegerv(GL_UNPACK_SKIP_PIXELS,&skipPixels);
        glGetIntegerv(GL_VIEWPORT,viewport);glGetIntegerv(GL_SCISSOR_BOX,scissor);glGetIntegerv(GL_BLEND_SRC_RGB,&srcRGB);glGetIntegerv(GL_BLEND_DST_RGB,&dstRGB);glGetIntegerv(GL_BLEND_SRC_ALPHA,&srcAlpha);glGetIntegerv(GL_BLEND_DST_ALPHA,&dstAlpha);glGetIntegerv(GL_BLEND_EQUATION_RGB,&eqRGB);glGetIntegerv(GL_BLEND_EQUATION_ALPHA,&eqAlpha);
        glGetIntegerv(GL_POLYGON_MODE,polygon);stencil=glIsEnabled(GL_STENCIL_TEST);discard=glIsEnabled(GL_RASTERIZER_DISCARD);depth=glIsEnabled(GL_DEPTH_TEST);cull=glIsEnabled(GL_CULL_FACE);clip=glIsEnabled(GL_SCISSOR_TEST);srgb=glIsEnabled(GL_FRAMEBUFFER_SRGB);blend=glIsEnabled(GL_BLEND);glGetBooleanv(GL_DEPTH_WRITEMASK,&depthMask);glGetBooleanv(GL_COLOR_WRITEMASK,colorMask);}
    static void enable(GLenum x,GLboolean b){if(b)glEnable(x);else glDisable(x);}
    ~GLState(){glUseProgram(program);glBindVertexArray(vao);glBindBuffer(GL_ARRAY_BUFFER,buffer);glActiveTexture(GL_TEXTURE0);glBindTexture(GL_TEXTURE_2D,texture);if(samplers)glBindSampler(0,sampler);glActiveTexture(active);
        glBindBuffer(GL_PIXEL_UNPACK_BUFFER,unpackBuffer);glPixelStorei(GL_UNPACK_ALIGNMENT,unpack);glPixelStorei(GL_UNPACK_ROW_LENGTH,row);glPixelStorei(GL_UNPACK_SKIP_ROWS,skipRows);glPixelStorei(GL_UNPACK_SKIP_PIXELS,skipPixels);
        glViewport(viewport[0],viewport[1],viewport[2],viewport[3]);glScissor(scissor[0],scissor[1],scissor[2],scissor[3]);glBlendFuncSeparate(srcRGB,dstRGB,srcAlpha,dstAlpha);glBlendEquationSeparate(eqRGB,eqAlpha);
        glPolygonMode(GL_FRONT_AND_BACK,polygon[0]);enable(GL_STENCIL_TEST,stencil);enable(GL_RASTERIZER_DISCARD,discard);enable(GL_DEPTH_TEST,depth);enable(GL_CULL_FACE,cull);enable(GL_SCISSOR_TEST,clip);enable(GL_FRAMEBUFFER_SRGB,srgb);enable(GL_BLEND,blend);glDepthMask(depthMask);glColorMask(colorMask[0],colorMask[1],colorMask[2],colorMask[3]);}
};
}
@implementation VRGameUIRenderPass {
    id<MTLDevice> _device;
    id<MTLRenderPipelineState> _solid,_image;
    id<MTLDepthStencilState> _depthOff;
    NSMutableDictionary<NSString *,id<MTLTexture>> *_textures;
    CGLContextObj _context;
    GLuint _program,_vao,_vbo;
    GLint _textured;
    std::map<std::string,GLuint> _glTextures;
    gameuibudget::Owner _owner;
    gameuibudget::GPULease _lease;
    std::shared_ptr<const Plan> _plan;
    uint64_t _lastUse,_completed,_quarantinedBytes;
    BOOL _attempted,_ready,_retiring,_retired,_unknown;bool _samplers;
}
- (uint64_t)lastSubmittedSerial{return _lastUse;}
- (instancetype)initWithMetalDevice:(id<MTLDevice>)device colorFormat:(MTLPixelFormat)color depthFormat:(MTLPixelFormat)depth sampleCount:(NSUInteger)samples owner:(gameuibudget::Owner)owner error:(NSString **)error {
    if(!(self=[super init]))return nil;
    if(!device||!owner.id||!owner.generation||!samples||(color!=MTLPixelFormatBGRA8Unorm&&color!=MTLPixelFormatRGBA8Unorm&&color!=MTLPixelFormatBGRA8Unorm_sRGB&&color!=MTLPixelFormatRGBA8Unorm_sRGB)||(depth!=MTLPixelFormatInvalid&&depth!=MTLPixelFormatDepth32Float)){fail(error,@"Metal UI pass 장치/세대 오류");return nil;}
    _owner=owner;_device=device;_textures=[NSMutableDictionary dictionary];NSError *issue=nil;
    id<MTLLibrary> library=[device newLibraryWithSource:source options:nil error:&issue];
    MTLRenderPipelineDescriptor *d=[MTLRenderPipelineDescriptor new];d.vertexFunction=[library newFunctionWithName:@"vmain"];
    d.colorAttachments[0].pixelFormat=color;d.depthAttachmentPixelFormat=depth;d.rasterSampleCount=samples;d.colorAttachments[0].blendingEnabled=YES;
    d.colorAttachments[0].sourceRGBBlendFactor=MTLBlendFactorOne;d.colorAttachments[0].destinationRGBBlendFactor=MTLBlendFactorOneMinusSourceAlpha;d.colorAttachments[0].sourceAlphaBlendFactor=MTLBlendFactorOne;d.colorAttachments[0].destinationAlphaBlendFactor=MTLBlendFactorOneMinusSourceAlpha;
    if(library){d.fragmentFunction=[library newFunctionWithName:@"solid"];_solid=[device newRenderPipelineStateWithDescriptor:d error:&issue];d.fragmentFunction=[library newFunctionWithName:@"image"];_image=[device newRenderPipelineStateWithDescriptor:d error:&issue];}
    MTLDepthStencilDescriptor *dd=[MTLDepthStencilDescriptor new];dd.depthCompareFunction=MTLCompareFunctionAlways;dd.depthWriteEnabled=NO;_depthOff=[device newDepthStencilStateWithDescriptor:dd];
    if(!_solid||!_image||!_depthOff){fail(error,issue.localizedDescription?:@"Metal UI pass pipeline 오류");return nil;}
    return self;
}
- (instancetype)initWithGLContext:(CGLContextObj)context owner:(gameuibudget::Owner)owner error:(NSString **)error {
    if(!(self=[super init]))return nil;
    if(!context||CGLGetCurrentContext()!=context||!owner.id||!owner.generation){fail(error,@"OpenGL UI pass 현재 context/세대 오류");return nil;}
    _context=CGLRetainContext(context);_owner=owner;_samplers=samplerObjects();GLState restore(_samplers);
    GLint max=0;glGetIntegerv(GL_MAX_TEXTURE_SIZE,&max);GLuint v=shader(GL_VERTEX_SHADER,vs),f=shader(GL_FRAGMENT_SHADER,fs);
    _program=glCreateProgram();if(v)glAttachShader(_program,v);if(f)glAttachShader(_program,f);glBindAttribLocation(_program,0,"p");glBindAttribLocation(_program,1,"uv");glBindAttribLocation(_program,2,"c");glLinkProgram(_program);
    GLint ok=0;glGetProgramiv(_program,GL_LINK_STATUS,&ok);glDeleteShader(v);glDeleteShader(f);
    if(!ok||max<GLint(MaxTextureSide)){fail(error,@"OpenGL UI pass shader/텍스처 지원 오류");return nil;}
    glUseProgram(_program);_textured=glGetUniformLocation(_program,"textured");glUniform1i(glGetUniformLocation(_program,"image"),0);
    glGenVertexArrays(1,&_vao);glBindVertexArray(_vao);glGenBuffers(1,&_vbo);glBindBuffer(GL_ARRAY_BUFFER,_vbo);
    glEnableVertexAttribArray(0);glVertexAttribPointer(0,2,GL_FLOAT,GL_FALSE,sizeof(Vertex),(void *)offsetof(Vertex,x));glEnableVertexAttribArray(1);glVertexAttribPointer(1,2,GL_FLOAT,GL_FALSE,sizeof(Vertex),(void *)offsetof(Vertex,u));glEnableVertexAttribArray(2);glVertexAttribPointer(2,4,GL_FLOAT,GL_FALSE,sizeof(Vertex),(void *)offsetof(Vertex,r));
    if(glGetError()!=GL_NO_ERROR){fail(error,@"OpenGL UI pass buffer 오류");return nil;}return self;
}
- (BOOL)check:(uint64_t)generation error:(NSString **)error {
    if(generation!=_owner.generation||_retired||_unknown||gameuibudget::processLedger().snapshot().poisoned)return fail(error,@"UI pass 세대가 바뀌었거나 GPU 완료를 확인하지 못했습니다.");
    if(_context&&CGLGetCurrentContext()!=_context)return fail(error,@"UI pass는 대여한 현재 OpenGL context에서만 사용할 수 있습니다.");
    return YES;
}
- (BOOL)use:(uint64_t)serial error:(NSString **)error {
    if(!serial||serial<_lastUse||serial<=_completed)return fail(error,@"UI pass 제출 순서 오류");
    _lastUse=serial;_lease.markSubmitted();return YES;
}
- (BOOL)upload:(std::unique_ptr<VRGameUIRenderResources>)resources generation:(uint64_t)generation uploadSerial:(uint64_t)serial error:(NSString **)error {
    if(![self check:generation error:error])return NO;
    if(_attempted||_retiring||!resources||!resources->admitted())return fail(error,@"UI pass 준비 묶음이 없거나 이미 사용되었습니다.");
    if((_context&&!serial)||(_device&&serial))return fail(error,@"UI pass upload 완료 serial 오류");
    if(resources->owner().id!=_owner.id||resources->owner().generation!=generation)return fail(error,@"UI pass CPU 준비 소유자가 일치하지 않습니다.");
    _attempted=YES;std::string issue;_lease=gameuibudget::processLedger().reserveGPU(resources->plan->textureBytes,_owner,issue);
    if(!_lease)return fail(error,text(issue));
    _plan=resources->plan;
    if(_device){for(const auto &p:resources->pixels){MTLTextureDescriptor *d=[MTLTextureDescriptor texture2DDescriptorWithPixelFormat:MTLPixelFormatRGBA8Unorm width:p.width height:p.height mipmapped:NO];d.usage=MTLTextureUsageShaderRead;d.storageMode=_device.hasUnifiedMemory?MTLStorageModeShared:MTLStorageModeManaged;
        id<MTLTexture> t=[_device newTextureWithDescriptor:d];if(!t)return fail(error,@"Metal UI pass 텍스처 할당 실패");[t replaceRegion:MTLRegionMake2D(0,0,p.width,p.height) mipmapLevel:0 withBytes:p.rgba.data() bytesPerRow:p.width*4];_textures[text(p.key)]=t;}}
    else {GLState restore(_samplers);if(![self use:serial error:error])return NO;glActiveTexture(GL_TEXTURE0);if(_samplers)glBindSampler(0,0);glBindBuffer(GL_PIXEL_UNPACK_BUFFER,0);glPixelStorei(GL_UNPACK_ALIGNMENT,1);glPixelStorei(GL_UNPACK_ROW_LENGTH,0);glPixelStorei(GL_UNPACK_SKIP_ROWS,0);glPixelStorei(GL_UNPACK_SKIP_PIXELS,0);
        try { for(const auto &p:resources->pixels){auto entry=_glTextures.emplace(p.key,0);GLuint &t=entry.first->second;glGenTextures(1,&t);glBindTexture(GL_TEXTURE_2D,t);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_S,GL_CLAMP_TO_EDGE);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_T,GL_CLAMP_TO_EDGE);glTexImage2D(GL_TEXTURE_2D,0,GL_RGBA8,p.width,p.height,0,GL_RGBA,GL_UNSIGNED_BYTE,p.rgba.data());if(!t||glGetError()!=GL_NO_ERROR)return fail(error,@"OpenGL UI pass 텍스처 할당 실패");}}catch(const std::exception &){return fail(error,@"OpenGL UI pass 자원 목록 할당 실패");}}
    _ready=YES;return YES;
}
- (BOOL)encodeMetal:(id<MTLRenderCommandEncoder>)encoder generation:(uint64_t)generation serial:(uint64_t)serial error:(NSString **)error {
    if(![self check:generation error:error])return NO;
    if(!_device||!encoder||encoder.device!=_device||!_ready||_retiring)return fail(error,@"Metal UI pass 장치/준비 상태 오류");
    if(![self use:serial error:error])return NO;
    [encoder setDepthStencilState:_depthOff];[encoder setCullMode:MTLCullModeNone];[encoder setTriangleFillMode:MTLTriangleFillModeFill];[encoder setViewport:(MTLViewport){0,0,double(_plan->pixelWidth),double(_plan->pixelHeight),0,1}];[encoder setScissorRect:(MTLScissorRect){0,0,_plan->pixelWidth,_plan->pixelHeight}];
    for(const auto &d:_plan->draws){[encoder setRenderPipelineState:d.texture.empty()?_solid:_image];[encoder setVertexBytes:d.vertices.data() length:sizeof(d.vertices) atIndex:0];if(!d.texture.empty())[encoder setFragmentTexture:_textures[text(d.texture)] atIndex:0];[encoder drawPrimitives:MTLPrimitiveTypeTriangle vertexStart:0 vertexCount:6];}return YES;
}
- (BOOL)drawGLGeneration:(uint64_t)generation serial:(uint64_t)serial error:(NSString **)error {
    if(![self check:generation error:error])return NO;
    if(!_context||!_ready||_retiring)return fail(error,@"OpenGL UI pass 준비 상태 오류");if(![self use:serial error:error])return NO;
    GLState restore(_samplers);glPolygonMode(GL_FRONT_AND_BACK,GL_FILL);glDisable(GL_STENCIL_TEST);glDisable(GL_RASTERIZER_DISCARD);glViewport(0,0,_plan->pixelWidth,_plan->pixelHeight);glDisable(GL_DEPTH_TEST);glDepthMask(GL_FALSE);glDisable(GL_CULL_FACE);glDisable(GL_SCISSOR_TEST);glEnable(GL_FRAMEBUFFER_SRGB);glEnable(GL_BLEND);glBlendFunc(GL_ONE,GL_ONE_MINUS_SRC_ALPHA);glBlendEquation(GL_FUNC_ADD);glColorMask(GL_TRUE,GL_TRUE,GL_TRUE,GL_TRUE);glUseProgram(_program);glBindVertexArray(_vao);glBindBuffer(GL_ARRAY_BUFFER,_vbo);glActiveTexture(GL_TEXTURE0);if(_samplers)glBindSampler(0,0);
    for(const auto &d:_plan->draws){glBufferData(GL_ARRAY_BUFFER,sizeof(d.vertices),d.vertices.data(),GL_STREAM_DRAW);glUniform1i(_textured,!d.texture.empty());if(!d.texture.empty())glBindTexture(GL_TEXTURE_2D,_glTextures.at(d.texture));glDrawArrays(GL_TRIANGLES,0,6);}
    return glGetError()==GL_NO_ERROR?YES:fail(error,@"OpenGL UI pass 그리기 오류");
}
- (BOOL)completedThrough:(uint64_t)serial generation:(uint64_t)generation known:(BOOL)known error:(NSString **)error {
    if(generation!=_owner.generation||!serial||serial>_lastUse||serial<_completed)return fail(error,@"UI pass 완료 세대/순서 오류");
    if(!known){_unknown=YES;_ready=NO;_quarantinedBytes+=_lease.bytes();_lease.quarantine();gameuibudget::processLedger().poison();return fail(error,@"UI GPU 완료를 확인하지 못했습니다. 앱을 다시 실행하세요.");}
    if(_unknown)return fail(error,@"UI GPU 완료 상태가 격리되었습니다.");
    _completed=serial;if(_retiring)[self releaseIfComplete];return YES;
}
- (void)quarantine {
    _unknown=YES;_ready=NO;
    if(_lease||_quarantinedBytes||_lastUse){_quarantinedBytes+=_lease.bytes();_lease.quarantine();gameuibudget::processLedger().poison();}
}
- (BOOL)deleteGLTextures {
    CGLContextObj old=CGLGetCurrentContext();
    if(CGLSetCurrentContext(_context)!=kCGLNoError){[self quarantine];return NO;}
    for(auto &t:_glTextures)glDeleteTextures(1,&t.second);
    BOOL deleted=glGetError()==GL_NO_ERROR;
    BOOL restored=CGLSetCurrentContext(old)==kCGLNoError;
    if(!deleted||!restored){[self quarantine];return NO;}
    _glTextures.clear();return YES;
}
- (void)releaseIfComplete {
    if(_retired||_unknown||_completed<_lastUse)return;
    if(_context&&![self deleteGLTextures])return;
    [_textures removeAllObjects];_plan.reset();_lease.complete();_retired=YES;
}
- (void)retire {_retiring=YES;_ready=NO;[self releaseIfComplete];}
- (BOOL)retired {return _retired;}
- (uint64_t)residentBytes {return _lease.bytes()+_quarantinedBytes;}
- (void)dealloc {
    if(_context){
        [self deleteGLTextures];
        CGLContextObj old=CGLGetCurrentContext();
        if(CGLSetCurrentContext(_context)==kCGLNoError){
            if(_vbo)glDeleteBuffers(1,&_vbo);if(_vao)glDeleteVertexArrays(1,&_vao);if(_program)glDeleteProgram(_program);
            const BOOL deleted=glGetError()==GL_NO_ERROR;
            if(CGLSetCurrentContext(old)!=kCGLNoError||!deleted)[self quarantine];
        }else [self quarantine];
        CGLReleaseContext(_context);
    }
    [_textures removeAllObjects];_plan.reset();
    if(!_unknown&&_completed>=_lastUse)_lease.complete();
    // Otherwise the move-only lease destructor quarantines submitted work.
}
@end
