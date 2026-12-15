#include "game_ui_render_pass.hpp"
#include <d3d11.h>
#include <d3dcompiler.h>
#include <wrl/client.h>
#include <GL/gl.h>
#include <algorithm>
#include <cmath>
#include <cstdio>
#include <cstring>
#include <stdexcept>
#include <unordered_map>

namespace gameui {
namespace {
using Microsoft::WRL::ComPtr;
using namespace gameuipaint;
void require(bool ok,const char *message){if(!ok)throw std::runtime_error(message);}
void check(HRESULT result,const char *message){require(SUCCEEDED(result),message);}
constexpr GLenum ClampEdge=0x812F,RGBA8=0x8058;
struct GLCurrent {
    HDC dc=wglGetCurrentDC();HGLRC context=wglGetCurrentContext();
    bool restored=false,restoreOK=true;
    GLCurrent(HDC nextDC,HGLRC next){require(wglMakeCurrent(nextDC,next)!=FALSE,"Borrowed UI OpenGL context unavailable");}
    bool restore()noexcept{if(!restored){restored=true;restoreOK=wglMakeCurrent(dc,context)!=FALSE;if(!restoreOK)gameuibudget::processLedger().poison();}return restoreOK;}
    void finish(){require(restore(),"Borrowed UI OpenGL previous context could not be restored");}
    ~GLCurrent(){restore();}
};
// Compatibility GL is also used by Viewport. Preserve both server/client
// state and matrices so neither upload nor UI drawing changes the world pass.
struct GLState {
    GLint mode=GL_MODELVIEW;bool attributes=false,clients=false,projection=false,model=false;
    GLState(){
        require(glGetError()==GL_NO_ERROR,"OpenGL error before UI pass");glGetIntegerv(GL_MATRIX_MODE,&mode);
        try {
            glPushAttrib(GL_ALL_ATTRIB_BITS);require(glGetError()==GL_NO_ERROR,"UI GL state stack unavailable");attributes=true;
            glPushClientAttrib(GL_CLIENT_ALL_ATTRIB_BITS);require(glGetError()==GL_NO_ERROR,"UI GL client state stack unavailable");clients=true;
            glMatrixMode(GL_PROJECTION);glPushMatrix();require(glGetError()==GL_NO_ERROR,"UI GL projection stack unavailable");projection=true;
            glMatrixMode(GL_MODELVIEW);glPushMatrix();require(glGetError()==GL_NO_ERROR,"UI GL model stack unavailable");model=true;
        }catch(...){restore();throw;}
    }
    void restore()noexcept{
        if(model){glMatrixMode(GL_MODELVIEW);glPopMatrix();model=false;}
        if(projection){glMatrixMode(GL_PROJECTION);glPopMatrix();projection=false;}
        glMatrixMode(mode);if(clients){glPopClientAttrib();clients=false;}if(attributes){glPopAttrib();attributes=false;}
    }
    ~GLState(){restore();}
};
struct D3DState {
    ID3D11DeviceContext *context;
    ComPtr<ID3D11InputLayout> layout;ComPtr<ID3D11Buffer> vertices;UINT stride=0,offset=0;
    D3D11_PRIMITIVE_TOPOLOGY topology{};ComPtr<ID3D11VertexShader> vertex;ComPtr<ID3D11PixelShader> pixel;
    ID3D11ClassInstance *vertexInstances[256]{},*pixelInstances[256]{};UINT vertexCount=256,pixelCount=256;
    ComPtr<ID3D11SamplerState> sampler;ComPtr<ID3D11ShaderResourceView> texture;
    ComPtr<ID3D11BlendState> blend;FLOAT factors[4]{};UINT sampleMask=0;
    ComPtr<ID3D11DepthStencilState> depth;UINT stencil=0;ComPtr<ID3D11RasterizerState> raster;
    explicit D3DState(ID3D11DeviceContext *c):context(c){
        c->IAGetInputLayout(&layout);c->IAGetVertexBuffers(0,1,&vertices,&stride,&offset);c->IAGetPrimitiveTopology(&topology);
        c->VSGetShader(&vertex,vertexInstances,&vertexCount);c->PSGetShader(&pixel,pixelInstances,&pixelCount);
        c->PSGetSamplers(0,1,&sampler);c->PSGetShaderResources(0,1,&texture);
        c->OMGetBlendState(&blend,factors,&sampleMask);c->OMGetDepthStencilState(&depth,&stencil);c->RSGetState(&raster);
    }
    ~D3DState(){
        context->IASetInputLayout(layout.Get());context->IASetVertexBuffers(0,1,vertices.GetAddressOf(),&stride,&offset);context->IASetPrimitiveTopology(topology);
        context->VSSetShader(vertex.Get(),vertexInstances,vertexCount);context->PSSetShader(pixel.Get(),pixelInstances,pixelCount);
        context->PSSetSamplers(0,1,sampler.GetAddressOf());context->PSSetShaderResources(0,1,texture.GetAddressOf());
        context->OMSetBlendState(blend.Get(),factors,sampleMask);context->OMSetDepthStencilState(depth.Get(),stencil);context->RSSetState(raster.Get());
        for(UINT i=0;i<vertexCount;++i)if(vertexInstances[i])vertexInstances[i]->Release();
        for(UINT i=0;i<pixelCount;++i)if(pixelInstances[i])pixelInstances[i]->Release();
    }
};
}
struct RenderPass::Set {
    struct Texture {GLuint gl=0;ComPtr<ID3D11Texture2D> d3d;ComPtr<ID3D11ShaderResourceView> view;};
    std::unordered_map<std::string,Texture> textures;
    gameuibudget::GPULease lease;RenderLifetime::Use use;bool available=false;
    // Quarantine transfers accounting into the ledger but does not dispose
    // the retained set. Keep its owned charge visible to the lifetime owner.
    uint64_t resident=0;
};
struct RenderPass::State {
    gameuibudget::Owner owner;RenderLifetime lifetime;HDC dc=nullptr;HGLRC gl=nullptr;
    ComPtr<ID3D11Device> device;ComPtr<ID3D11DeviceContext> context;
    ComPtr<ID3D11VertexShader> vertex;ComPtr<ID3D11PixelShader> solid,textured;
    ComPtr<ID3D11InputLayout> layout;ComPtr<ID3D11Buffer> vertices;ComPtr<ID3D11SamplerState> sampler;
    ComPtr<ID3D11BlendState> blend;ComPtr<ID3D11RasterizerState> raster;ComPtr<ID3D11DepthStencilState> noDepth;
    std::vector<std::shared_ptr<Set>> sets;
    explicit State(gameuibudget::Owner o):owner(o),lifetime(o.generation){require(o.id!=0,"UI resource owner is missing");}
    void openGL(){
        GLCurrent current(dc,gl);require(glGetError()==GL_NO_ERROR,"OpenGL error before UI initialization");
        GLint max=0;glGetIntegerv(GL_MAX_TEXTURE_SIZE,&max);require(max>=int(MaxTextureSide),"UI OpenGL requires textures of at least 2048 pixels");
        const char *version=reinterpret_cast<const char*>(glGetString(GL_VERSION));int major=0,minor=0;
        require(version&&std::sscanf(version,"%d.%d",&major,&minor)==2&&(major>1||(major==1&&minor>=2)),"UI OpenGL requires clamp-to-edge support");
        const char *extensions=reinterpret_cast<const char*>(glGetString(GL_EXTENSIONS));const std::string caps=std::string(" ")+(extensions?extensions:"")+" ";
        require(major>3||(major==3&&minor>=2)||caps.find(" GL_ARB_sync ")!=std::string::npos,"UI OpenGL requires completion fences");
        for(const char *name:{"glFenceSync","glClientWaitSync","glDeleteSync"}){
            const auto proc=wglGetProcAddress(name);require(proc&&proc!=reinterpret_cast<PROC>(1)&&proc!=reinterpret_cast<PROC>(2)&&proc!=reinterpret_cast<PROC>(3)&&proc!=reinterpret_cast<PROC>(-1),"UI OpenGL completion functions unavailable");
        }
        require(glGetError()==GL_NO_ERROR,"UI OpenGL capability check failed");
        current.finish();
    }
    void openD3D(){
        static const char shader[]="struct V{float2 p:POSITION;float2 uv:TEXCOORD0;float4 c:COLOR0;};struct O{float4 p:SV_POSITION;float2 uv:TEXCOORD0;float4 c:COLOR0;};O vs(V v){O o;o.p=float4(v.p,0,1);o.uv=v.uv;o.c=v.c;return o;}Texture2D tex:register(t0);SamplerState sampleState:register(s0);float3 srgbToLinear(float3 c){c=max(c,0);return lerp(c/12.92,pow((c+0.055)/1.055,2.4),step(0.04045,c));}float4 linearPremul(float4 c){float3 straight=c.a>1e-6?c.rgb/c.a:0;return float4(srgbToLinear(straight)*c.a,c.a);}float4 sampleLinear(float2 uv){uint width,height;tex.GetDimensions(width,height);float2 p=saturate(uv)*float2(width,height)-0.5;int2 base=(int2)floor(p),limit=int2(width-1,height-1);float2 f=frac(p);int2 a=clamp(base,int2(0,0),limit),b=clamp(base+int2(1,0),int2(0,0),limit),c=clamp(base+int2(0,1),int2(0,0),limit),d=clamp(base+int2(1,1),int2(0,0),limit);float4 top=lerp(linearPremul(tex.Load(int3(a,0))),linearPremul(tex.Load(int3(b,0))),f.x);float4 bottom=lerp(linearPremul(tex.Load(int3(c,0))),linearPremul(tex.Load(int3(d,0))),f.x);return lerp(top,bottom,f.y);}float4 ps(O v):SV_Target{return sampleLinear(v.uv)*linearPremul(v.c);}float4 fill(O v):SV_Target{return linearPremul(v.c);} ";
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
        check(device->CreateSamplerState(&samp,&sampler),"UI sampler failed");
        D3D11_BLEND_DESC b{};auto &rt=b.RenderTarget[0];rt.BlendEnable=TRUE;rt.SrcBlend=rt.SrcBlendAlpha=D3D11_BLEND_ONE;rt.DestBlend=rt.DestBlendAlpha=D3D11_BLEND_INV_SRC_ALPHA;rt.BlendOp=rt.BlendOpAlpha=D3D11_BLEND_OP_ADD;rt.RenderTargetWriteMask=D3D11_COLOR_WRITE_ENABLE_ALL;
        check(device->CreateBlendState(&b,&blend),"UI blend failed");
        D3D11_RASTERIZER_DESC r{};r.FillMode=D3D11_FILL_SOLID;r.CullMode=D3D11_CULL_NONE;r.DepthClipEnable=TRUE;
        check(device->CreateRasterizerState(&r,&raster),"UI rasterizer failed");
        D3D11_DEPTH_STENCIL_DESC d{};d.DepthEnable=FALSE;d.DepthWriteMask=D3D11_DEPTH_WRITE_MASK_ZERO;d.DepthFunc=D3D11_COMPARISON_ALWAYS;
        check(device->CreateDepthStencilState(&d,&noDepth),"UI depth state failed");
    }
    std::shared_ptr<Set> owned(const Textures &value){
        require(value!=nullptr,"UI texture set missing");const auto i=std::find(sets.begin(),sets.end(),value);
        require(i!=sets.end(),"UI texture set belongs to another device or was retired");return *i;
    }
    void release(Set &set,bool complete){
        if(gl&&!set.textures.empty()){
            GLCurrent current(dc,gl);
            for(auto &item:set.textures)if(item.second.gl)glDeleteTextures(1,&item.second.gl);
            require(glGetError()==GL_NO_ERROR,"UI OpenGL texture release failed");
            current.finish();
        }
        set.textures.clear();set.available=false;
        if(complete){set.lease.complete();set.resident=0;}else set.lease.quarantine();
    }
    void collect(){
        for(auto i=sets.begin();i!=sets.end();){if(lifetime.releasable((*i)->use)){release(**i,true);i=sets.erase(i);}else ++i;}
    }
};
RenderPass::RenderPass(ID3D11Device *device,ID3D11DeviceContext *context,gameuibudget::Owner owner):s(new State(owner)){
    require(device&&context,"Borrowed Direct3D device/context missing");ComPtr<ID3D11Device> actual;context->GetDevice(&actual);require(actual.Get()==device,"UI Direct3D context/device mismatch");
    require(context->GetType()==D3D11_DEVICE_CONTEXT_IMMEDIATE,"UI pass requires the Viewport immediate context");s->device=device;s->context=context;s->openD3D();
}
RenderPass::RenderPass(HDC dc,HGLRC gl,gameuibudget::Owner owner):s(new State(owner)){
    require(dc&&gl,"Borrowed OpenGL context missing");s->dc=dc;s->gl=gl;s->openGL();
}
RenderPass::~RenderPass(){
    for(auto &set:s->sets){s->lifetime.retire(set->use);try{s->release(*set,s->lifetime.releasable(set->use)||!set->use.submitted);}catch(...){set->lease.quarantine();}}
}
RenderPass::Textures RenderPass::upload(const PreparedCanvas &prepared){
    require(!s->lifetime.lost(),"UI completion is unknown");
    require(prepared.plan.textureBytes<=MaxResidentBytes&&prepared.pixels.size()<=4096,"UI upload budget/count exceeded");
    auto set=std::make_shared<Set>();uint64_t bytes=0;
    // Allocate all map storage before any GPU submission, including failed sets.
    for(const auto &pixels:prepared.pixels){
        require(pixels.width&&pixels.width<=MaxTextureSide&&pixels.height&&pixels.height<=MaxTextureSide,"UI upload dimensions");
        const auto size=uint64_t(pixels.width)*pixels.height*4;
        require(pixels.rgba.size()==size&&bytes<=MaxResidentBytes-size,"UI upload pixel bytes");bytes+=size;
        require(set->textures.emplace(pixels.key,Set::Texture{}).second,"UI upload duplicate key");
    }
    require(bytes==prepared.plan.textureBytes,"UI upload byte accounting mismatch");
    std::string error;set->lease=gameuibudget::processLedger().reserveGPU(bytes,s->owner,error);require(bool(set->lease),error.c_str());
    set->resident=bytes;
    s->sets.push_back(set);
    try {
        for(const auto &pixels:prepared.pixels){
            s->lifetime.touch(set->use);set->lease.markSubmitted();auto &texture=set->textures.at(pixels.key);
            if(s->gl){GLCurrent current(s->dc,s->gl);{GLState saved;
                glGenTextures(1,&texture.gl);require(texture.gl!=0,"UI texture allocation failed");
                glBindTexture(GL_TEXTURE_2D,texture.gl);glPixelStorei(GL_UNPACK_ALIGNMENT,1);
                glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_S,ClampEdge);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_T,ClampEdge);
                glTexImage2D(GL_TEXTURE_2D,0,RGBA8,pixels.width,pixels.height,0,GL_RGBA,GL_UNSIGNED_BYTE,pixels.rgba.data());require(glGetError()==GL_NO_ERROR,"UI texture upload failed");}
                require(glGetError()==GL_NO_ERROR,"UI OpenGL upload state restoration failed");current.finish();
            }else{D3D11_TEXTURE2D_DESC desc{};desc.Width=pixels.width;desc.Height=pixels.height;desc.MipLevels=desc.ArraySize=1;desc.Format=DXGI_FORMAT_R8G8B8A8_UNORM;desc.SampleDesc.Count=1;desc.Usage=D3D11_USAGE_IMMUTABLE;desc.BindFlags=D3D11_BIND_SHADER_RESOURCE;
                D3D11_SUBRESOURCE_DATA data{pixels.rgba.data(),pixels.width*4,0};
                check(s->device->CreateTexture2D(&desc,&data,&texture.d3d),"UI texture upload failed");
                check(s->device->CreateShaderResourceView(texture.d3d.Get(),nullptr,&texture.view),"UI texture view failed");}
        }
        set->available=true;return set;
    }catch(...){s->lifetime.retire(set->use);throw;}
}
void RenderPass::draw(const Textures &value,const std::vector<Draw> &draws){
    auto set=s->owned(value);require(set->available&&!set->use.retired&&!s->lifetime.lost()&&!gameuibudget::processLedger().snapshot().poisoned,"UI texture set is not drawable");
    require(draws.size()<=8192,"UI draw count exceeded");
    for(const auto &draw:draws){require(draw.texture.empty()||set->textures.count(draw.texture),"UI draw texture missing");for(const auto &v:draw.vertices){
        require(std::isfinite(v.x)&&std::isfinite(v.y)&&v.x>=-1.000001f&&v.x<=1.000001f&&v.y>=-1.000001f&&v.y<=1.000001f,"UI draw vertex bounds");
        require(std::isfinite(v.u)&&std::isfinite(v.v)&&v.u>=0&&v.u<=1.000001f&&v.v>=0&&v.v<=1.000001f,"UI draw UV bounds");
        require(std::isfinite(v.a)&&v.a>=0&&v.a<=1&&v.r>=0&&v.r<=v.a&&v.g>=0&&v.g<=v.a&&v.b>=0&&v.b<=v.a,"UI draw tint");}}
    if(draws.empty())return;
    s->lifetime.touch(set->use);set->lease.markSubmitted();
    if(s->gl){GLCurrent current(s->dc,s->gl);{GLState saved;
        glDisable(GL_DEPTH_TEST);glDepthMask(GL_FALSE);glDisable(GL_CULL_FACE);glDisable(GL_SCISSOR_TEST);glDisable(GL_LIGHTING);glDisable(GL_ALPHA_TEST);glDisable(GL_DITHER);glEnable(GL_BLEND);glBlendFunc(GL_ONE,GL_ONE_MINUS_SRC_ALPHA);glPolygonMode(GL_FRONT_AND_BACK,GL_FILL);
        glMatrixMode(GL_PROJECTION);glLoadIdentity();glMatrixMode(GL_MODELVIEW);glLoadIdentity();
        glEnableClientState(GL_VERTEX_ARRAY);glEnableClientState(GL_COLOR_ARRAY);glEnableClientState(GL_TEXTURE_COORD_ARRAY);glTexEnvi(GL_TEXTURE_ENV,GL_TEXTURE_ENV_MODE,GL_MODULATE);
        for(const auto &draw:draws){if(draw.texture.empty())glDisable(GL_TEXTURE_2D);else{glEnable(GL_TEXTURE_2D);glBindTexture(GL_TEXTURE_2D,set->textures.at(draw.texture).gl);}const auto *p=draw.vertices.data();glVertexPointer(2,GL_FLOAT,sizeof(Vertex),&p->x);glTexCoordPointer(2,GL_FLOAT,sizeof(Vertex),&p->u);glColorPointer(4,GL_FLOAT,sizeof(Vertex),&p->r);glDrawArrays(GL_TRIANGLES,0,6);}
        require(glGetError()==GL_NO_ERROR,"UI OpenGL draw failed");}
        require(glGetError()==GL_NO_ERROR,"UI OpenGL draw state restoration failed");current.finish();
    }else{D3DState saved(s->context.Get());
        s->context->RSSetState(s->raster.Get());s->context->OMSetDepthStencilState(s->noDepth.Get(),0);s->context->OMSetBlendState(s->blend.Get(),nullptr,UINT_MAX);
        s->context->IASetInputLayout(s->layout.Get());s->context->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);UINT stride=sizeof(Vertex),offset=0;s->context->IASetVertexBuffers(0,1,s->vertices.GetAddressOf(),&stride,&offset);
        s->context->VSSetShader(s->vertex.Get(),nullptr,0);s->context->PSSetSamplers(0,1,s->sampler.GetAddressOf());
        for(const auto &draw:draws){D3D11_MAPPED_SUBRESOURCE mapped{};check(s->context->Map(s->vertices.Get(),0,D3D11_MAP_WRITE_DISCARD,0,&mapped),"UI vertex upload failed");std::memcpy(mapped.pData,draw.vertices.data(),sizeof(Vertex)*6);s->context->Unmap(s->vertices.Get(),0);
            auto *texture=draw.texture.empty()?nullptr:set->textures.at(draw.texture).view.Get();s->context->PSSetShaderResources(0,1,&texture);s->context->PSSetShader(texture?s->textured.Get():s->solid.Get(),nullptr,0);s->context->Draw(6,0);}
        check(s->device->GetDeviceRemovedReason(),"UI Direct3D device removed during draw");
    }
}
void RenderPass::retire(const Textures &set){s->lifetime.retire(s->owned(set)->use);try{s->collect();}catch(...){unknownCompletion();throw;}}
void RenderPass::seal(RenderFrameToken token){
    if(gameuibudget::processLedger().snapshot().poisoned){unknownCompletion();throw std::runtime_error("UI GPU completion is unknown");}
    s->lifetime.sealed(token);for(auto &set:s->sets)s->lifetime.sealUse(set->use,token);
}
void RenderPass::complete(RenderFrameToken token){
    if(gameuibudget::processLedger().snapshot().poisoned){unknownCompletion();throw std::runtime_error("UI GPU completion is unknown");}
    s->lifetime.complete(token);try{s->collect();}catch(...){unknownCompletion();throw;}
}
void RenderPass::unknownCompletion()noexcept{s->lifetime.lose();gameuibudget::processLedger().poison();for(auto &set:s->sets)set->lease.quarantine();}
bool RenderPass::completeRemovedDevice()noexcept{
    if(!s->device||SUCCEEDED(s->device->GetDeviceRemovedReason()))return false;
    for(auto &set:s->sets){set->textures.clear();set->available=false;set->lease.complete();}s->sets.clear();s->lifetime.lose();return true;
}
uint64_t RenderPass::residentBytes()const noexcept{uint64_t bytes=0;for(const auto &set:s->sets)bytes+=set->resident;return bytes;}
}
