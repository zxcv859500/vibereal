#include "game_ui_gpu.hpp"
#include "../shared/game_ui_budget.hpp"
#include <d3d11.h>
#include <d3dcompiler.h>
#include <wrl/client.h>
#include <GL/gl.h>
#include <cstddef>
#include <cstdio>
#include <cstring>
#include <stdexcept>
#include <unordered_map>

namespace gameui {
namespace {
using Microsoft::WRL::ComPtr;
using namespace gameuipaint;
static_assert(sizeof(Vertex)==sizeof(float)*8&&offsetof(Vertex,u)==sizeof(float)*2&&offsetof(Vertex,r)==sizeof(float)*4,"UI vertex layout must match both GPU pipelines");
void require(bool ok,const char *message){if(!ok)throw std::runtime_error(message);}
void check(HRESULT hr,const char *message){require(SUCCEEDED(hr),message);}
constexpr GLenum ClampEdge=0x812F,RGBA8=0x8058,SyncComplete=0x9117,AlreadySignaled=0x911A,TimeoutExpired=0x911B,ConditionSatisfied=0x911C;
using Fence=void*;
using FenceFn=Fence(APIENTRY*)(GLenum,GLbitfield);
using WaitFn=GLenum(APIENTRY*)(Fence,GLbitfield,unsigned long long);
using DeleteFn=void(APIENTRY*)(Fence);
template<class T>T extension(const char *name){auto p=wglGetProcAddress(name);require(p&&p!=reinterpret_cast<PROC>(1)&&p!=reinterpret_cast<PROC>(2)&&p!=reinterpret_cast<PROC>(3)&&p!=reinterpret_cast<PROC>(-1),"OpenGL asynchronous completion is unavailable");return reinterpret_cast<T>(p);}
// A separate canvas must never leave its context current for the world view.
struct GLCurrent {
    HDC previousDC=wglGetCurrentDC();HGLRC previous=wglGetCurrentContext();
    bool restored=false,restoreOK=true;
    GLCurrent(HDC dc,HGLRC gl){require(wglMakeCurrent(dc,gl)!=FALSE,"UI OpenGL context could not be made current");}
    bool restore()noexcept{if(!restored){restored=true;restoreOK=wglMakeCurrent(previousDC,previous)!=FALSE;if(!restoreOK)gameuibudget::processLedger().poison();}return restoreOK;}
    void finish(){require(restore(),"UI OpenGL previous context could not be restored; restart the application");}
    ~GLCurrent(){restore();}
};
}
struct CanvasGPU::State {
    explicit State(HWND w):window(w){}
    HWND window;std::string api;HDC dc=nullptr;HGLRC gl=nullptr;
    FenceFn fenceFn=nullptr;WaitFn waitFn=nullptr;DeleteFn deleteFn=nullptr;Fence fence=nullptr,firstFence=nullptr;
    ComPtr<ID3D11Device> device;ComPtr<ID3D11DeviceContext> context;ComPtr<IDXGISwapChain> swap;
    ComPtr<ID3D11RenderTargetView> target;ComPtr<ID3D11VertexShader> vertex;ComPtr<ID3D11PixelShader> solid,textured;
    ComPtr<ID3D11InputLayout> layout;ComPtr<ID3D11Buffer> vertices;ComPtr<ID3D11SamplerState> sampler;
    ComPtr<ID3D11BlendState> blend;ComPtr<ID3D11RasterizerState> raster;ComPtr<ID3D11DepthStencilState> noDepth;
    ComPtr<ID3D11Query> completion;
    ComPtr<ID3D11Query> firstCompletion;
    std::unordered_map<std::string,ComPtr<ID3D11ShaderResourceView>> d3dTextures;
    std::vector<ComPtr<ID3D11Texture2D>> d3dUploads;
    std::unordered_map<std::string,GLuint> glTextures;
    gameuibudget::GPULease lease;uint64_t generation=0;
    std::vector<Draw> draws;uint32_t width=0,height=0;uint64_t resident=0;bool retiring=false;
    void releaseTextures(){
        if(context){ID3D11ShaderResourceView *none=nullptr;context->PSSetShaderResources(0,1,&none);}
        d3dTextures.clear();
        d3dUploads.clear();
        if(gl&&!glTextures.empty()){GLCurrent current(dc,gl);for(const auto &entry:glTextures)glDeleteTextures(1,&entry.second);require(glGetError()==GL_NO_ERROR,"UI OpenGL texture release failed");current.finish();}
        glTextures.clear();draws.clear();resident=0;lease.complete();
    }
    void openGL(){
        dc=GetDC(window);require(dc!=nullptr,"UI OpenGL device context unavailable");
        PIXELFORMATDESCRIPTOR p{};p.nSize=sizeof(p);p.nVersion=1;p.dwFlags=PFD_DRAW_TO_WINDOW|PFD_SUPPORT_OPENGL|PFD_DOUBLEBUFFER;p.iPixelType=PFD_TYPE_RGBA;p.cColorBits=32;p.iLayerType=PFD_MAIN_PLANE;
        const int chosen=ChoosePixelFormat(dc,&p);require(chosen&& (GetPixelFormat(dc)||SetPixelFormat(dc,chosen,&p)),"UI OpenGL pixel format unavailable");
        gl=wglCreateContext(dc);require(gl!=nullptr,"UI OpenGL context unavailable");
        GLCurrent current(dc,gl);GLint max=0;glGetIntegerv(GL_MAX_TEXTURE_SIZE,&max);require(max>=int(MaxTextureSide),"UI OpenGL requires textures of at least 2048 pixels");
        const char *version=reinterpret_cast<const char*>(glGetString(GL_VERSION));int major=0,minor=0;
        require(version&&std::sscanf(version,"%d.%d",&major,&minor)==2&&(major>1||(major==1&&minor>=2)),"UI OpenGL requires clamp-to-edge support");
        const char *extensions=reinterpret_cast<const char*>(glGetString(GL_EXTENSIONS));
        const std::string capabilities=std::string(" ")+(extensions?extensions:"")+" ";
        require(major>3||(major==3&&minor>=2)||capabilities.find(" GL_ARB_sync ")!=std::string::npos,"UI OpenGL requires GL_ARB_sync completion fences");
        fenceFn=extension<FenceFn>("glFenceSync");waitFn=extension<WaitFn>("glClientWaitSync");deleteFn=extension<DeleteFn>("glDeleteSync");
        require(glGetError()==GL_NO_ERROR,"UI OpenGL initialization failed");current.finish();api="opengl";
    }
    void openD3D(){
        DXGI_SWAP_CHAIN_DESC desc{};desc.BufferCount=2;desc.BufferDesc.Format=DXGI_FORMAT_R8G8B8A8_UNORM;desc.BufferUsage=DXGI_USAGE_RENDER_TARGET_OUTPUT;desc.OutputWindow=window;desc.SampleDesc.Count=1;desc.Windowed=TRUE;desc.SwapEffect=DXGI_SWAP_EFFECT_DISCARD;
        check(D3D11CreateDeviceAndSwapChain(nullptr,D3D_DRIVER_TYPE_HARDWARE,nullptr,0,nullptr,0,D3D11_SDK_VERSION,&desc,&swap,&device,nullptr,&context),"UI Direct3D device unavailable");
        static const char shader[]="struct V{float2 p:POSITION;float2 uv:TEXCOORD0;float4 c:COLOR0;};struct O{float4 p:SV_POSITION;float2 uv:TEXCOORD0;float4 c:COLOR0;};O vs(V v){O o;o.p=float4(v.p,0,1);o.uv=v.uv;o.c=v.c;return o;}Texture2D tex:register(t0);SamplerState sampleState:register(s0);float4 ps(O v):SV_Target{return tex.Sample(sampleState,v.uv)*v.c;}float4 fill(O v):SV_Target{return v.c;}";
        ComPtr<ID3DBlob> vs,ps,fill;
        check(D3DCompile(shader,sizeof(shader),nullptr,nullptr,nullptr,"vs","vs_4_0",0,0,&vs,nullptr),"UI vertex shader compilation failed");
        check(D3DCompile(shader,sizeof(shader),nullptr,nullptr,nullptr,"ps","ps_4_0",0,0,&ps,nullptr),"UI texture shader compilation failed");
        check(D3DCompile(shader,sizeof(shader),nullptr,nullptr,nullptr,"fill","ps_4_0",0,0,&fill,nullptr),"UI solid shader compilation failed");
        check(device->CreateVertexShader(vs->GetBufferPointer(),vs->GetBufferSize(),nullptr,&vertex),"UI vertex shader failed");
        check(device->CreatePixelShader(ps->GetBufferPointer(),ps->GetBufferSize(),nullptr,&textured),"UI texture shader failed");
        check(device->CreatePixelShader(fill->GetBufferPointer(),fill->GetBufferSize(),nullptr,&solid),"UI solid shader failed");
        D3D11_INPUT_ELEMENT_DESC fields[]={{"POSITION",0,DXGI_FORMAT_R32G32_FLOAT,0,0,D3D11_INPUT_PER_VERTEX_DATA,0},{"TEXCOORD",0,DXGI_FORMAT_R32G32_FLOAT,0,8,D3D11_INPUT_PER_VERTEX_DATA,0},{"COLOR",0,DXGI_FORMAT_R32G32B32A32_FLOAT,0,16,D3D11_INPUT_PER_VERTEX_DATA,0}};
        check(device->CreateInputLayout(fields,3,vs->GetBufferPointer(),vs->GetBufferSize(),&layout),"UI vertex layout failed");
        D3D11_BUFFER_DESC buffer{};buffer.ByteWidth=sizeof(Vertex)*6;buffer.Usage=D3D11_USAGE_DYNAMIC;buffer.BindFlags=D3D11_BIND_VERTEX_BUFFER;buffer.CPUAccessFlags=D3D11_CPU_ACCESS_WRITE;
        check(device->CreateBuffer(&buffer,nullptr,&vertices),"UI vertex buffer failed");
        D3D11_SAMPLER_DESC samp{};samp.Filter=D3D11_FILTER_MIN_MAG_MIP_LINEAR;samp.AddressU=samp.AddressV=samp.AddressW=D3D11_TEXTURE_ADDRESS_CLAMP;samp.MaxLOD=0;
        check(device->CreateSamplerState(&samp,&sampler),"UI texture sampler failed");
        D3D11_BLEND_DESC b{};b.RenderTarget[0].BlendEnable=TRUE;b.RenderTarget[0].SrcBlend=D3D11_BLEND_ONE;b.RenderTarget[0].DestBlend=D3D11_BLEND_INV_SRC_ALPHA;b.RenderTarget[0].BlendOp=D3D11_BLEND_OP_ADD;b.RenderTarget[0].SrcBlendAlpha=D3D11_BLEND_ONE;b.RenderTarget[0].DestBlendAlpha=D3D11_BLEND_INV_SRC_ALPHA;b.RenderTarget[0].BlendOpAlpha=D3D11_BLEND_OP_ADD;b.RenderTarget[0].RenderTargetWriteMask=D3D11_COLOR_WRITE_ENABLE_ALL;
        check(device->CreateBlendState(&b,&blend),"UI premultiplied blend failed");
        D3D11_RASTERIZER_DESC r{};r.FillMode=D3D11_FILL_SOLID;r.CullMode=D3D11_CULL_NONE;r.DepthClipEnable=TRUE;
        check(device->CreateRasterizerState(&r,&raster),"UI rasterizer failed");
        D3D11_DEPTH_STENCIL_DESC d{};d.DepthEnable=FALSE;d.DepthWriteMask=D3D11_DEPTH_WRITE_MASK_ZERO;d.DepthFunc=D3D11_COMPARISON_ALWAYS;
        check(device->CreateDepthStencilState(&d,&noDepth),"UI depth state failed");api="d3d11";
    }
    void resize(uint32_t w,uint32_t h){
        if(target&&width==w&&height==h)return;
        context->OMSetRenderTargets(0,nullptr,nullptr);target.Reset();
        check(swap->ResizeBuffers(0,w,h,DXGI_FORMAT_UNKNOWN,0),"UI swapchain resize failed");ComPtr<ID3D11Texture2D> color;
        check(swap->GetBuffer(0,IID_PPV_ARGS(color.GetAddressOf())),"UI swapchain buffer failed");check(device->CreateRenderTargetView(color.Get(),nullptr,&target),"UI render target failed");width=w;height=h;
    }
};
CanvasGPU::CanvasGPU(HWND w):s(new State(w)){}
CanvasGPU::~CanvasGPU(){close();}
void CanvasGPU::close(){
    // On shutdown/device fault, releasing API ownership is safe: the driver
    // retains its submitted references. No replacement allocation follows.
    // A generic close is not a completion proof. Keep any unresolved charge
    // quarantined process-wide, including when the canvas HWND disappears.
    const bool releaseKnown=bool(s->lease)&&(!s->resident||(s->device&&FAILED(s->device->GetDeviceRemovedReason())));
    if(s->lease&&!releaseKnown)s->lease.quarantine();
    if(s->context)s->context->ClearState();
    if(s->gl){try{GLCurrent current(s->dc,s->gl);if(s->fence&&s->deleteFn)s->deleteFn(s->fence);if(s->firstFence&&s->deleteFn)s->deleteFn(s->firstFence);for(const auto &entry:s->glTextures)glDeleteTextures(1,&entry.second);current.finish();}catch(...){gameuibudget::processLedger().poison();}s->fence=s->firstFence=nullptr;
        if(wglGetCurrentContext()==s->gl)wglMakeCurrent(nullptr,nullptr);wglDeleteContext(s->gl);s->gl=nullptr;}
    if(s->dc){ReleaseDC(s->window,s->dc);s->dc=nullptr;}
    s->glTextures.clear();s->d3dTextures.clear();s->d3dUploads.clear();s->draws.clear();s->completion.Reset();s->firstCompletion.Reset();s->vertices.Reset();s->sampler.Reset();s->blend.Reset();s->raster.Reset();s->noDepth.Reset();s->layout.Reset();s->vertex.Reset();s->solid.Reset();s->textured.Reset();s->target.Reset();s->swap.Reset();s->context.Reset();s->device.Reset();s->api.clear();s->resident=0;s->retiring=false;s->width=s->height=0;
    // Refunding admits another owner immediately. Drop all owned references
    // first, even on the confirmed device-removed shutdown path.
    if(releaseKnown)s->lease.complete();
}
void CanvasGPU::open(const std::string &requested){
    require(s->api.empty(),"UI GPU is already open");
    require(requested=="auto"||requested=="d3d11"||requested=="opengl","Unsupported UI graphics backend");
    require(s->generation!=UINT64_MAX,"UI device generation exhausted");++s->generation;
    try {if(requested=="opengl")s->openGL();else s->openD3D();}
    catch(...){close();if(requested!="auto")throw;try{s->openGL();}catch(...){close();throw;}}
}
const std::string &CanvasGPU::backend()const{return s->api;}
uint64_t CanvasGPU::residentBytes()const{return s->resident;}
void CanvasGPU::retire(){
    if(s->retiring)return;s->retiring=true;
    s->firstCompletion.Reset();
    if(s->gl&&s->firstFence){GLCurrent current(s->dc,s->gl);s->deleteFn(s->firstFence);s->firstFence=nullptr;current.finish();}
    if(!s->resident){s->draws.clear();return;}
    if(s->gl){GLCurrent current(s->dc,s->gl);s->fence=s->fenceFn(SyncComplete,0);require(s->fence!=nullptr&&glGetError()==GL_NO_ERROR,"UI OpenGL retirement fence failed");glFlush();current.finish();}
    else {
        if(FAILED(s->device->GetDeviceRemovedReason()))return;
        D3D11_QUERY_DESC desc{D3D11_QUERY_EVENT,0};check(s->device->CreateQuery(&desc,&s->completion),"UI GPU retirement query failed");s->context->End(s->completion.Get());s->context->Flush();
    }
}
CanvasGPU::Retired CanvasGPU::pollRetired(){
    require(s->retiring,"UI GPU retirement was not started");
    if(gameuibudget::processLedger().snapshot().poisoned){s->lease.quarantine();throw std::runtime_error("UI GPU completion is unknown; restart the application");}
    if(s->resident){
        if(s->gl){GLCurrent current(s->dc,s->gl);require(s->fence!=nullptr,"UI OpenGL retirement fence is unavailable");const auto status=s->waitFn(s->fence,0,0);if(status==TimeoutExpired){current.finish();return Retired::Waiting;}require(status==AlreadySignaled||status==ConditionSatisfied,"UI OpenGL retirement failed");s->deleteFn(s->fence);s->fence=nullptr;current.finish();}
        else {
            // A removed device has terminated its submissions. The owner may
            // release textures and recreate the device without an old fence.
            if(SUCCEEDED(s->device->GetDeviceRemovedReason())){
                require(s->completion.Get()!=nullptr,"UI Direct3D retirement query is unavailable");
                const HRESULT hr=s->context->GetData(s->completion.Get(),nullptr,0,D3D11_ASYNC_GETDATA_DONOTFLUSH);if(hr==S_FALSE)return Retired::Waiting;check(hr,"UI GPU retirement failed");
            }
            s->completion.Reset();
        }
    }
    s->releaseTextures();s->retiring=false;return Retired::Complete;
}
void CanvasGPU::upload(const PreparedCanvas &prepared){
    require(!s->retiring&&s->resident==0,"UI GPU still holds previous textures");
    require(!s->api.empty(),"UI graphics device is unavailable");
    std::string error;
    auto lease=gameuibudget::processLedger().reserveGPU(prepared.plan.textureBytes,{uint64_t(reinterpret_cast<uintptr_t>(s.get())),s->generation},error);
    require(bool(lease),error.c_str());
    // Map/vector storage is obtained before a device allocation can succeed.
    s->d3dUploads.reserve(prepared.pixels.size());
    for(const auto &pixels:prepared.pixels){if(s->gl)s->glTextures.emplace(pixels.key,0);else s->d3dTextures.emplace(pixels.key,ComPtr<ID3D11ShaderResourceView>{});}
    s->lease=std::move(lease);s->resident=prepared.plan.textureBytes;
    try {
        for(const auto &pixels:prepared.pixels){
            // Reserve before the API call. Failed uploads can still have
            // submitted work, so their allocation stays in the retirement set.
            s->lease.markSubmitted();
            if(s->gl){GLCurrent current(s->dc,s->gl);auto &name=s->glTextures.at(pixels.key);glGenTextures(1,&name);require(name!=0,"UI texture allocation failed");
                glBindTexture(GL_TEXTURE_2D,name);glPixelStorei(GL_UNPACK_ALIGNMENT,1);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_S,ClampEdge);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_T,ClampEdge);
                glTexImage2D(GL_TEXTURE_2D,0,RGBA8,pixels.width,pixels.height,0,GL_RGBA,GL_UNSIGNED_BYTE,pixels.rgba.data());require(glGetError()==GL_NO_ERROR,"UI OpenGL texture upload failed");current.finish();
            }else {D3D11_TEXTURE2D_DESC desc{};desc.Width=pixels.width;desc.Height=pixels.height;desc.MipLevels=desc.ArraySize=1;desc.Format=DXGI_FORMAT_R8G8B8A8_UNORM;desc.SampleDesc.Count=1;desc.Usage=D3D11_USAGE_IMMUTABLE;desc.BindFlags=D3D11_BIND_SHADER_RESOURCE;
                D3D11_SUBRESOURCE_DATA data{pixels.rgba.data(),pixels.width*4,0};ComPtr<ID3D11Texture2D> texture;ComPtr<ID3D11ShaderResourceView> view;
                check(s->device->CreateTexture2D(&desc,&data,&texture),"UI Direct3D texture upload failed");s->d3dUploads.push_back(texture);check(s->device->CreateShaderResourceView(texture.Get(),nullptr,&view),"UI Direct3D texture view failed");s->d3dTextures.at(pixels.key)=std::move(view);}
        }
        s->draws=prepared.plan.draws;
    }catch(...){s->draws.clear();throw;}
}
void CanvasGPU::draw(bool ready,const std::vector<Draw> &overlays){
    require(!gameuibudget::processLedger().snapshot().poisoned,"UI GPU completion is unknown; restart the application");
    RECT client{};GetClientRect(s->window,&client);const auto w=client.right,h=client.bottom;if(w<=0||h<=0)return;
    require(w<=16384&&h<=16384,"UI canvas exceeds the supported pixel dimensions");
    require(!s->api.empty(),"UI graphics device unavailable");const float clear[]={.055f,.06f,.075f,1};
    require(overlays.size()<=64,"UI editor guide count exceeded");
    for(const auto &guide:overlays)require(guide.texture.empty(),"UI editor guides must be solid quads");
    if(s->gl){GLCurrent current(s->dc,s->gl);glViewport(0,0,w,h);glDisable(GL_DEPTH_TEST);glDepthMask(GL_FALSE);glDisable(GL_CULL_FACE);glDisable(GL_SCISSOR_TEST);glDisable(GL_LIGHTING);glDisable(GL_ALPHA_TEST);glDisable(GL_DITHER);glEnable(GL_BLEND);glBlendFunc(GL_ONE,GL_ONE_MINUS_SRC_ALPHA);glPolygonMode(GL_FRONT_AND_BACK,GL_FILL);
        glClearColor(clear[0],clear[1],clear[2],1);glClear(GL_COLOR_BUFFER_BIT);glMatrixMode(GL_PROJECTION);glLoadIdentity();glMatrixMode(GL_MODELVIEW);glLoadIdentity();glEnableClientState(GL_VERTEX_ARRAY);glEnableClientState(GL_COLOR_ARRAY);glEnableClientState(GL_TEXTURE_COORD_ARRAY);glTexEnvi(GL_TEXTURE_ENV,GL_TEXTURE_ENV_MODE,GL_MODULATE);
        if(ready&&!s->retiring)for(const auto *batch:std::array<const std::vector<Draw>*,2>{&s->draws,&overlays})for(const auto &draw:*batch){if(draw.texture.empty())glDisable(GL_TEXTURE_2D);else{glEnable(GL_TEXTURE_2D);glBindTexture(GL_TEXTURE_2D,s->glTextures.at(draw.texture));}const auto *p=draw.vertices.data();glVertexPointer(2,GL_FLOAT,sizeof(Vertex),&p->x);glTexCoordPointer(2,GL_FLOAT,sizeof(Vertex),&p->u);glColorPointer(4,GL_FLOAT,sizeof(Vertex),&p->r);glDrawArrays(GL_TRIANGLES,0,6);}
        require(glGetError()==GL_NO_ERROR,"UI OpenGL draw failed");require(SwapBuffers(s->dc)!=FALSE,"UI OpenGL presentation failed");current.finish();
    }else {
        s->resize(w,h);D3D11_VIEWPORT view{0,0,float(w),float(h),0,1};s->context->RSSetViewports(1,&view);s->context->RSSetState(s->raster.Get());s->context->OMSetRenderTargets(1,s->target.GetAddressOf(),nullptr);s->context->OMSetDepthStencilState(s->noDepth.Get(),0);s->context->OMSetBlendState(s->blend.Get(),nullptr,UINT_MAX);s->context->ClearRenderTargetView(s->target.Get(),clear);s->context->IASetInputLayout(s->layout.Get());s->context->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);UINT stride=sizeof(Vertex),offset=0;s->context->IASetVertexBuffers(0,1,s->vertices.GetAddressOf(),&stride,&offset);s->context->VSSetShader(s->vertex.Get(),nullptr,0);s->context->PSSetSamplers(0,1,s->sampler.GetAddressOf());
        if(ready&&!s->retiring)for(const auto *batch:std::array<const std::vector<Draw>*,2>{&s->draws,&overlays})for(const auto &draw:*batch){D3D11_MAPPED_SUBRESOURCE mapped{};check(s->context->Map(s->vertices.Get(),0,D3D11_MAP_WRITE_DISCARD,0,&mapped),"UI vertex upload failed");std::memcpy(mapped.pData,draw.vertices.data(),sizeof(Vertex)*6);s->context->Unmap(s->vertices.Get(),0);
            ID3D11ShaderResourceView *texture=draw.texture.empty()?nullptr:s->d3dTextures.at(draw.texture).Get();s->context->PSSetShaderResources(0,1,&texture);s->context->PSSetShader(texture?s->textured.Get():s->solid.Get(),nullptr,0);s->context->Draw(6,0);}
        check(s->swap->Present(0,0),"UI Direct3D presentation failed");
    }
}
void CanvasGPU::firstFrame(){
    require(!s->retiring,"UI frame cannot start during retirement");
    draw(true);
    if(s->gl){GLCurrent current(s->dc,s->gl);s->firstFence=s->fenceFn(SyncComplete,0);require(s->firstFence&&glGetError()==GL_NO_ERROR,"UI first-frame fence failed");glFlush();current.finish();}
    else{D3D11_QUERY_DESC desc{D3D11_QUERY_EVENT,0};check(s->device->CreateQuery(&desc,&s->firstCompletion),"UI first-frame query failed");s->context->End(s->firstCompletion.Get());s->context->Flush();}
}
bool CanvasGPU::pollFirstFrame(){
    require(!gameuibudget::processLedger().snapshot().poisoned,"UI GPU completion is unknown; restart the application");
    if(s->gl){GLCurrent current(s->dc,s->gl);require(s->firstFence!=nullptr,"UI first-frame fence is unavailable");const auto value=s->waitFn(s->firstFence,0,0);if(value==TimeoutExpired){current.finish();return false;}require(value==AlreadySignaled||value==ConditionSatisfied,"UI first-frame completion failed");s->deleteFn(s->firstFence);s->firstFence=nullptr;current.finish();return true;}
    check(s->device->GetDeviceRemovedReason(),"UI Direct3D device was removed before first frame");require(s->firstCompletion.Get()!=nullptr,"UI first-frame query is unavailable");const HRESULT result=s->context->GetData(s->firstCompletion.Get(),nullptr,0,D3D11_ASYNC_GETDATA_DONOTFLUSH);if(result==S_FALSE)return false;check(result,"UI first-frame completion failed");s->firstCompletion.Reset();return true;
}
}
