#include "viewport.hpp"
#include "runtime_stage.hpp"
#include "game_ui_runtime_view.hpp"
#include "../shared/game_ui_paint.hpp"
#include "../shared/viewport_guides.hpp"
#include "../shared/directional_shadow.hpp"
#include <cstring>
#include <d3d11.h>
#include <d3dcompiler.h>
#include <wrl/client.h>
#include <GL/gl.h>
#include <algorithm>
#include <cmath>
#include <utility>
#include <unordered_map>
#include <unordered_set>

using editorview::Matrix;
using Microsoft::WRL::ComPtr;
using RuntimeTextureViews=std::array<ComPtr<ID3D11ShaderResourceView>,3>;
struct GPUAuthoredLight { std::array<float,4> source{},colorIntensity{},shape{},forward{}; };
struct RuntimePBRConstants { Matrix mvp,model,normal,shadowVP; std::array<float,4> camera{},light{},material{},textureFlags{},alpha{},shadowParams{},authoredLightCount{},environmentSky{},environmentGround{}; std::array<GPUAuthoredLight,8> authoredLights{}; };
struct RuntimeLegacyConstants { Matrix mvp,model,shadowVP;std::array<float,4> camera{},shadowParams{},authoredLightCount{};std::array<GPUAuthoredLight,8> authoredLights{}; };
struct RuntimeShadowConstants { Matrix vp,model;std::array<float,4> alpha{}; };
static void fillLights(std::array<float,4> &count,std::array<GPUAuthoredLight,8> &target,const std::vector<runtimecatalog::ResolvedLight> &lights){
    count[0]=static_cast<float>(std::min<size_t>(lights.size(),target.size()));
    for(size_t i=0;i<std::min<size_t>(lights.size(),target.size());++i){const auto &light=lights[i];auto &slot=target[i];const float kind=light.kind=="directional"?0.f:light.kind=="point"?1.f:2.f;const auto &origin=kind<.5f?light.direction:light.position;
        slot.source={origin[0],origin[1],origin[2],kind};slot.colorIntensity={light.color[0],light.color[1],light.color[2],light.intensity};slot.shape={light.distance,light.angle,light.penumbra,light.decay};slot.forward={light.direction[0],light.direction[1],light.direction[2],light.castShadow?1.f:0.f};}
}
static bool hasBlendAlpha(const std::vector<Part> &parts) {
    return std::any_of(parts.begin(),parts.end(),[](const Part &part){return part.alphaMode==viewportalpha::Mode::Blend;});
}
static const wchar_t *const blendFallbackMessage=L"현재 Windows OpenGL 1.1 대체 경로에서는 BLEND 투명도를 표시할 수 없습니다. 그래픽 API 설정에서 Direct3D 11을 선택하세요.";
static Matrix model(const Pose &pose) {
    if (pose.matrix)
        return *pose.matrix;
    const auto &[x, y, z, w] = pose.q;
    Matrix result{1 - 2 * (y * y + z * z),
            2 * (x * y + w * z),
            2 * (x * z - w * y),
            0,
            2 * (x * y - w * z),
            1 - 2 * (x * x + z * z),
            2 * (y * z + w * x),
            0,
            2 * (x * z + w * y),
            2 * (y * z - w * x),
            1 - 2 * (x * x + y * y),
            0,
            pose.p[0],
            pose.p[1],
            pose.p[2],
            1};
    for (int column = 0; column < 3; ++column)
        for (int row = 0; row < 3; ++row)
            result[column*4+row] *= pose.scale;
    return result;
}
struct Viewport::State {
    explicit State(HWND view,uint32_t quality) : hwnd(view),requestedSamples(vrPlayerGraphicsQualityRequestedSamples(quality)) {
        if(HDC screen=GetDC(view)){
            dpiScale=std::max(1.f,float(GetDeviceCaps(screen,LOGPIXELSX))/96.f);
            ReleaseDC(view,screen);
        }
    }
    float dpiScale=1;
    HWND hwnd;
    std::string api;
    HGLRC gl = nullptr;
    HDC dc = nullptr;
    ComPtr<ID3D11Device> device;
    ComPtr<ID3D11DeviceContext> ctx;
    ComPtr<IDXGISwapChain> swap;
    ComPtr<ID3D11RenderTargetView> target;
    ComPtr<ID3D11RenderTargetView> backbufferTarget;
    ComPtr<ID3D11Texture2D> backbuffer, sceneColor;
    ComPtr<ID3D11DepthStencilView> depth;
    ComPtr<ID3D11VertexShader> vs;
    ComPtr<ID3D11PixelShader> ps;
    ComPtr<ID3D11Buffer> constant;
    ComPtr<ID3D11InputLayout> layout;
    ComPtr<ID3D11VertexShader> pbrVS;
    ComPtr<ID3D11VertexShader> pbrTextureVS;
    ComPtr<ID3D11PixelShader> pbrPS;
    ComPtr<ID3D11Buffer> pbrConstant;
    ComPtr<ID3D11InputLayout> pbrLayout;
    ComPtr<ID3D11InputLayout> pbrTextureLayout;
    ComPtr<ID3D11SamplerState> pbrSampler;
    ComPtr<ID3D11Texture2D> shadowTexture;
    ComPtr<ID3D11DepthStencilView> shadowDepth;
    ComPtr<ID3D11ShaderResourceView> shadowView;
    ComPtr<ID3D11SamplerState> shadowSampler;
    ComPtr<ID3D11VertexShader> shadowVS,shadowMaskVS;
    ComPtr<ID3D11PixelShader> shadowMaskPS;
    ComPtr<ID3D11InputLayout> shadowLayout,shadowMaskLayout;
    ComPtr<ID3D11Buffer> shadowConstant;
    ComPtr<ID3D11RasterizerState> shadowRaster;
    int shadowResolution=0;
    ComPtr<ID3D11RasterizerState> raster, wireRaster;
    ComPtr<ID3D11DepthStencilState> noDepth;
    ComPtr<ID3D11DepthStencilState> transparentDepth;
    ComPtr<ID3D11BlendState> alphaBlend;
    ComPtr<ID3D11Buffer> guides;
    std::vector<editorview::Bounds> bounds;
    std::vector<runtimecatalog::AuthoredLight> authoredLights;
    std::string theme = "grove", legacyTheme = "grove", selected;
    bool wire = false;
    std::vector<ComPtr<ID3D11Buffer>> buffers,indexBuffers;
    std::vector<RuntimeTextureViews> textureViews,pendingTextureViews;
    std::vector<uint32_t> glTextures,pendingGLTextures;
    std::vector<Part> parts;
    runtimecatalog::State runtime;
    runtimecatalog::CatalogPtr runtimeCatalog, pendingCatalog;
    runtimecatalog::FramePtr runtimeDraw;
    nlohmann::json uiPrepareIdentity;
    std::unique_ptr<gameui::RuntimeView> ui;std::function<void(nlohmann::json)> uiSend;std::function<void(const nlohmann::json &)> uiDisplayed;
    std::function<void(bool,const nlohmann::json &)> uiProbe;
    std::vector<Part> pendingParts;
    std::vector<editorview::Bounds> pendingBounds;
    std::string pendingLegacyTheme;
    std::vector<ComPtr<ID3D11Buffer>> pendingBuffers,pendingIndexBuffers;
    ComPtr<ID3D11Query> retiredDraws, recoveryDraws;
    runtimegpu::StageGate stageGate;
    bool gpuFault=false;
    uint64_t stageTicket=0;
    std::function<void(bool,std::wstring)> prepareCompletion;
    void discardPending() {
        KillTimer(hwnd,Viewport::RuntimePollTimer);stageGate.cancel();retiredDraws.Reset();
        releaseGLTextures(pendingGLTextures);
        pendingCatalog.reset();pendingParts.clear();pendingBuffers.clear();pendingIndexBuffers.clear();pendingTextureViews.clear();pendingBounds.clear();prepareCompletion={};
    }
    void releaseGLTextures(std::vector<uint32_t> &textures) {
        if(gl&&!textures.empty()){
            HGLRC previous=wglGetCurrentContext();HDC previousDC=wglGetCurrentDC();
            if(wglMakeCurrent(dc,gl)){
                std::unordered_set<uint32_t> unique(textures.begin(),textures.end());
                for(auto texture:unique)if(texture)glDeleteTextures(1,&texture);
                wglMakeCurrent(previousDC,previous);
            }
        }
        textures.clear();
    }
    void beginGPUStage() {
      try {
        stageTicket=stageGate.begin(GetTickCount64());
        runtimecatalog::require(!gpuFault&&!api.empty(),"runtime GPU unavailable");
        if(device){
            D3D11_QUERY_DESC desc{D3D11_QUERY_EVENT,0};
            runtimecatalog::require(SUCCEEDED(device->CreateQuery(&desc,&retiredDraws)),"runtime GPU completion query");
            ctx->End(retiredDraws.Get());ctx->Flush();
        }
        runtimecatalog::require(SetTimer(hwnd,Viewport::RuntimePollTimer,16,nullptr)!=0,"runtime completion timer");
      } catch (...) { gpuFault=true;throw; }
    }
    void unbindGeometry() {
        if(ctx){ID3D11Buffer *none=nullptr;UINT stride=0,offset=0;ctx->IASetVertexBuffers(0,1,&none,&stride,&offset);}
        if(ctx)ctx->IASetIndexBuffer(nullptr,DXGI_FORMAT_R32_UINT,0);
    }
    std::unordered_map<std::string, Pose> poses;
    unsigned width = 0, height = 0;
    const unsigned requestedSamples;
    unsigned sampleCount = 1;
    editorview::Camera editor;
    bool active = false;
    std::array<float, 3> targetPos{};
    void close() {
        KillTimer(hwnd,Viewport::RuntimeUIPollTimer);ui.reset();
        discardPending();
        recoveryDraws.Reset();
        releaseGLTextures(glTextures);releaseGLTextures(pendingGLTextures);
        if (gl) {
            wglMakeCurrent(nullptr, nullptr);
            wglDeleteContext(gl);
            gl = nullptr;
        }
        if (dc) {
            ReleaseDC(hwnd, dc);
            dc = nullptr;
        }
        if (ctx)
            ctx->ClearState();
        pendingBuffers.clear();
        buffers.clear();indexBuffers.clear();
        pendingIndexBuffers.clear();
        textureViews.clear();pendingTextureViews.clear();pbrSampler.Reset();pbrTextureLayout.Reset();pbrTextureVS.Reset();pbrLayout.Reset();pbrVS.Reset();pbrPS.Reset();pbrConstant.Reset();
        shadowView.Reset();shadowDepth.Reset();shadowTexture.Reset();shadowSampler.Reset();shadowVS.Reset();shadowMaskVS.Reset();shadowMaskPS.Reset();shadowLayout.Reset();shadowMaskLayout.Reset();shadowConstant.Reset();shadowRaster.Reset();shadowResolution=0;
        target.Reset();
        backbufferTarget.Reset();backbuffer.Reset();sceneColor.Reset();
        depth.Reset();
        layout.Reset();
        raster.Reset();
        wireRaster.Reset();
        noDepth.Reset();
        transparentDepth.Reset();
        alphaBlend.Reset();
        guides.Reset();
        vs.Reset();
        ps.Reset();
        constant.Reset();
        ctx.Reset();
        swap.Reset();
        device.Reset();
        width = height = 0;
        api.clear();
    }
    bool openGL() {
        dc = GetDC(hwnd);
        PIXELFORMATDESCRIPTOR p{};
        p.nSize = sizeof(p);
        p.nVersion = 1;
        p.dwFlags = PFD_DRAW_TO_WINDOW | PFD_SUPPORT_OPENGL | PFD_DOUBLEBUFFER;
        p.iPixelType = PFD_TYPE_RGBA;
        p.cColorBits = 32;
        p.cDepthBits = 24;
        p.iLayerType = PFD_MAIN_PLANE;
        const int chosen = ChoosePixelFormat(dc, &p);
        if (!chosen || (!GetPixelFormat(dc) && !SetPixelFormat(dc, chosen, &p)))
            return false;
        gl = wglCreateContext(dc);
        if (!gl || !wglMakeCurrent(dc, gl))
            return false;
        glEnable(GL_DEPTH_TEST);
        glDisable(GL_CULL_FACE);
        glEnableClientState(GL_VERTEX_ARRAY);
        glEnableClientState(GL_COLOR_ARRAY);
        sampleCount=1; // The legacy Windows pixel-format fallback is single-sampled.
        api = "opengl";
        return true;
    }
    bool direct3D() {
        DXGI_SWAP_CHAIN_DESC sd{};
        sd.BufferCount = 2;
        sd.BufferDesc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
        sd.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
        sd.OutputWindow = hwnd;
        sd.SampleDesc.Count = 1;
        sd.Windowed = TRUE;
        sd.SwapEffect = DXGI_SWAP_EFFECT_DISCARD;
        HRESULT hr = D3D11CreateDeviceAndSwapChain(nullptr, D3D_DRIVER_TYPE_HARDWARE, nullptr, 0, nullptr, 0,
                                                   D3D11_SDK_VERSION, &sd, &swap, &device, nullptr, &ctx);
        if (FAILED(hr))
            return false;
        sampleCount=1;
        static const char shader[] =
            "cbuffer Scene:register(b0){column_major float4x4 matrixVP;column_major float4x4 matrixModel;column_major float4x4 shadowMatrix;float4 cameraPosition;float4 shadowParams;float4 authoredLightCount;float4 authoredLights[32];}"
            "Texture2D<float> shadowMap:register(t3);SamplerComparisonState shadowSampler:register(s1);"
            "struct Out{float4 c:COLOR0;float4 p:SV_POSITION;float3 world:TEXCOORD0;};"
            "Out vertexMain(float3 p:POSITION,float3 col:COLOR0){Out o;float4 w=mul(matrixModel,float4(p,1));o.p=mul(matrixVP,float4(p,1));"
            "o.p.z=(o.p.z+o.p.w)*0.5;o.c=float4(col,1);o.world=w.xyz;return o;}"
            "float3 srgbToLinear(float3 c){c=max(c,0);return lerp(c/12.92,pow((c+0.055)/1.055,2.4),step(0.04045,c));}"
            "float spotFalloff(float cone,float angle,float penumbra){float outer=cos(angle),inner=cos(angle*(1-penumbra));if(inner<=outer)return step(outer,cone);float t=saturate((cone-outer)/(inner-outer));return t*t*(3-2*t);}"
            "float shadowVisibility(float3 world,float3 N,float3 L,float caster){if(caster<.5||shadowParams.z<.5)return 1;float3 biased=world+N*(shadowParams.x*(1-saturate(dot(N,L))));float4 clip=mul(shadowMatrix,float4(biased,1));float3 ndc=clip.xyz/clip.w;float2 uv=float2(ndc.x*.5+.5,.5-ndc.y*.5);float depth=ndc.z*.5+.5;if(any(uv<=0)||any(uv>=1)||ndc.z<=-1||ndc.z>=1)return 1;return shadowMap.SampleCmpLevelZero(shadowSampler,uv,depth-shadowParams.y);}"
            "float3 authoredDirect(float3 base,float3 N,float3 world){float3 sum=0;[unroll]for(int i=0;i<8;i++){if(i>=authoredLightCount.x)break;float4 source=authoredLights[i*4],ci=authoredLights[i*4+1],shape=authoredLights[i*4+2],forward=authoredLights[i*4+3];float3 delta=source.xyz-world;float d=length(delta),attenuation=1;float3 L;if(source.w<.5)L=normalize(-forward.xyz);else{L=delta/max(d,.001);if(shape.x>0){float edge=max(1-pow(d/shape.x,4),0);attenuation*=edge*edge;}if(shape.w>0)attenuation/=max(pow(max(d,.01),shape.w),.01);if(source.w>1.5)attenuation*=spotFalloff(dot(normalize(world-source.xyz),normalize(forward.xyz)),shape.y,shape.z);}sum+=base*ci.rgb*(ci.a*max(dot(N,L),0)*attenuation*shadowVisibility(world,N,L,forward.w));}return sum;}"
            "float4 pixelMain(Out v):SV_Target{float3 base=srgbToLinear(v.c.rgb);if(authoredLightCount.x<.5)return float4(base,v.c.a);float3 N=normalize(cross(ddx(v.world),ddy(v.world))),V=normalize(cameraPosition.xyz-v.world);if(dot(N,V)<0)N=-N;float3 c=base*.16+authoredDirect(base,N,v.world);c=c/(1+c);return float4(c,v.c.a);}";
        ComPtr<ID3DBlob> vertex, pixel;
        if (FAILED(D3DCompile(shader, sizeof(shader), nullptr, nullptr, nullptr, "vertexMain", "vs_4_0", 0, 0,
                              &vertex, nullptr)) ||
            FAILED(D3DCompile(shader, sizeof(shader), nullptr, nullptr, nullptr, "pixelMain", "ps_4_0", 0, 0,
                              &pixel, nullptr)))
            return false;
        if (FAILED(device->CreateVertexShader(vertex->GetBufferPointer(), vertex->GetBufferSize(), nullptr,
                                              &vs)) ||
            FAILED(
                device->CreatePixelShader(pixel->GetBufferPointer(), pixel->GetBufferSize(), nullptr, &ps)))
            return false;
        const D3D11_INPUT_ELEMENT_DESC fields[] = {
            {"POSITION", 0, DXGI_FORMAT_R32G32B32_FLOAT, 0, 0, D3D11_INPUT_PER_VERTEX_DATA, 0},
            {"COLOR", 0, DXGI_FORMAT_R32G32B32_FLOAT, 0, 12, D3D11_INPUT_PER_VERTEX_DATA, 0}};
        if (FAILED(device->CreateInputLayout(fields, 2, vertex->GetBufferPointer(), vertex->GetBufferSize(),
                                             &layout)))
            return false;
        D3D11_BUFFER_DESC cbd{};
        cbd.ByteWidth = sizeof(RuntimeLegacyConstants);
        cbd.Usage = D3D11_USAGE_DEFAULT;
        cbd.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
        if (FAILED(device->CreateBuffer(&cbd, nullptr, &constant)))
            return false;
        static const char pbrShader[] =
            "cbuffer PBR:register(b0){column_major float4x4 matrixVP;column_major float4x4 matrixModel;column_major float4x4 matrixNormal;column_major float4x4 shadowMatrix;float4 cameraPosition;float4 lightDirection;float4 material;float4 textureFlags;float4 alpha;float4 shadowParams;float4 authoredLightCount;float4 environmentSky;float4 environmentGround;float4 authoredLights[32];}"
            "Texture2D baseColorMap:register(t0);Texture2D normalMap:register(t1);Texture2D metalRoughnessMap:register(t2);Texture2D<float> shadowMap:register(t3);SamplerState materialSampler:register(s0);SamplerComparisonState shadowSampler:register(s1);"
            "struct Out{float4 p:SV_POSITION;float3 base:COLOR0;float3 normal:TEXCOORD0;float3 world:TEXCOORD1;float2 uv:TEXCOORD2;};"
            "Out transformVertex(float3 p,float3 base,float3 n,float2 uv){Out o;float4 w=mul(matrixModel,float4(p,1));o.p=mul(matrixVP,float4(p,1));o.p.z=(o.p.z+o.p.w)*0.5;o.base=base;o.normal=normalize(mul((float3x3)matrixNormal,n));o.world=w.xyz;o.uv=uv;return o;}"
            "Out vertexMain(float3 p:POSITION,float3 base:COLOR0,float3 n:NORMAL,float2 uv:TEXCOORD1){return transformVertex(p,base,n,uv);}"
            "Out scalarVertex(float3 p:POSITION,float3 base:COLOR0,float3 n:NORMAL){return transformVertex(p,base,n,float2(0,0));}"
            "float3 srgbToLinear(float3 c){c=max(c,0);return lerp(c/12.92,pow((c+0.055)/1.055,2.4),step(0.04045,c));}"
            "float spotFalloff(float cone,float angle,float penumbra){float outer=cos(angle),inner=cos(angle*(1-penumbra));if(inner<=outer)return step(outer,cone);float t=saturate((cone-outer)/(inner-outer));return t*t*(3-2*t);}"
            "float shadowVisibility(float3 world,float3 N,float3 L,float caster){if(caster<.5||shadowParams.z<.5)return 1;float3 biased=world+N*(shadowParams.x*(1-saturate(dot(N,L))));float4 clip=mul(shadowMatrix,float4(biased,1));float3 ndc=clip.xyz/clip.w;float2 uv=float2(ndc.x*.5+.5,.5-ndc.y*.5);float depth=ndc.z*.5+.5;if(any(uv<=0)||any(uv>=1)||ndc.z<=-1||ndc.z>=1)return 1;return shadowMap.SampleCmpLevelZero(shadowSampler,uv,depth-shadowParams.y);}"
            "float3 mappedNormal(Out v){float3 n=normalize(v.normal);float2 du=ddx(v.uv),dv=ddy(v.uv);float det=du.x*dv.y-du.y*dv.x;if(abs(det)<1e-8)return n;float3 dx=ddx(v.world),dy=ddy(v.world),tangentRaw=(dx*dv.y-dy*du.y)/det;tangentRaw-=n*dot(n,tangentRaw);float tangentLength=dot(tangentRaw,tangentRaw);if(tangentLength<1e-12)return n;float3 t=tangentRaw*rsqrt(tangentLength),b=normalize(cross(n,t))*(det<0?-1:1);float3 m=normalMap.Sample(materialSampler,v.uv).xyz*2-1;return normalize(t*m.x+b*m.y+n*m.z);}"
            "float3 authoredDirect(float3 base,float3 N,float3 world){float3 sum=0;[unroll]for(int i=0;i<8;i++){if(i>=authoredLightCount.x)break;float4 source=authoredLights[i*4],ci=authoredLights[i*4+1],shape=authoredLights[i*4+2],forward=authoredLights[i*4+3];float3 delta=source.xyz-world;float d=length(delta),attenuation=1;float3 L;if(source.w<.5)L=normalize(-forward.xyz);else{L=delta/max(d,.001);if(shape.x>0){float edge=max(1-pow(d/shape.x,4),0);attenuation*=edge*edge;}if(shape.w>0)attenuation/=max(pow(max(d,.01),shape.w),.01);if(source.w>1.5)attenuation*=spotFalloff(dot(normalize(world-source.xyz),normalize(forward.xyz)),shape.y,shape.z);}sum+=base*ci.rgb*(ci.a*max(dot(N,L),0)*attenuation);}return sum;}"
            "float3 authoredPBRDirect(float3 base,float3 N,float3 world,float3 V,float rough,float metal){const float PI=3.14159265;float3 sum=0;[unroll]for(int i=0;i<8;i++){if(i>=authoredLightCount.x)break;float4 source=authoredLights[i*4],ci=authoredLights[i*4+1],shape=authoredLights[i*4+2],forward=authoredLights[i*4+3];float3 delta=source.xyz-world;float d=length(delta),attenuation=1;float3 L;if(source.w<.5)L=normalize(-forward.xyz);else{L=delta/max(d,.001);if(shape.x>0){float edge=max(1-pow(d/shape.x,4),0);attenuation*=edge*edge;}if(shape.w>0)attenuation/=max(pow(max(d,.01),shape.w),.01);if(source.w>1.5)attenuation*=spotFalloff(dot(normalize(world-source.xyz),normalize(forward.xyz)),shape.y,shape.z);}float nl=saturate(dot(N,L));if(nl<=0)continue;float3 H=normalize(L+V);float nv=max(.001,saturate(dot(N,V))),nh=saturate(dot(N,H)),vh=saturate(dot(H,V)),r=max(.045,rough),m=saturate(metal),a=r*r,a2=a*a;float D=a2/(PI*pow(max(.001,nh*nh*(a2-1)+1),2)),k=pow(r+1,2)/8,g=(nv/(nv*(1-k)+k))*(nl/(nl*(1-k)+k));float3 f0=lerp(float3(.04,.04,.04),base,m),F=f0+(1-f0)*pow(1-vh,5),spec=D*g*F/max(.001,4*nv*nl),diffuse=(1-F)*(1-m)*base/PI;sum+=(diffuse+spec)*ci.rgb*(ci.a*nl*attenuation*shadowVisibility(world,N,L,forward.w));}return sum;}"
            "float4 pixelMain(Out v):SV_Target{const float PI=3.14159265;float4 baseSample=material.z>0.5?baseColorMap.Sample(materialSampler,v.uv):float4(1,1,1,1);float3 base=v.base*baseSample.rgb;float alphaValue=material.z>0.5?baseSample.a:1;if(alpha.x>0.5&&alpha.x<1.5&&alphaValue<alpha.y)discard;float rough=material.x,metal=material.y;if(textureFlags.y>0.5){float3 mr=metalRoughnessMap.Sample(materialSampler,v.uv).rgb;rough*=mr.g;metal*=mr.b;}float3 N=textureFlags.x>0.5?mappedNormal(v):normalize(v.normal),L=normalize(lightDirection.xyz),V=normalize(cameraPosition.xyz-v.world),H=normalize(L+V);float nl=saturate(dot(N,L)),nv=max(0.001,saturate(dot(N,V))),nh=saturate(dot(N,H)),vh=saturate(dot(H,V));float r=max(0.045,rough),m=saturate(metal),a=r*r,a2=a*a,d=a2/(PI*pow(max(0.001,nh*nh*(a2-1)+1),2));float k=pow(r+1,2)/8;float g=(nv/(nv*(1-k)+k))*(nl/(nl*(1-k)+k));float3 f0=lerp(float3(0.04,0.04,0.04),base,m),F=f0+(1-f0)*pow(1-vh,5);float3 spec=d*g*F/max(0.001,4*nv*nl);float3 diffuse=(1-F)*(1-m)*base/PI;float3 environment=lerp(environmentGround.rgb,environmentSky.rgb,saturate(N.y*.5+.5));float3 environmentFresnel=f0+(1-f0)*pow(1-nv,5);float3 reflectionDirection=reflect(-V,N);float3 reflectedEnvironment=lerp(environmentGround.rgb,environmentSky.rgb,saturate(reflectionDirection.y*.5+.5));float reflectionBlur=saturate(r*r);float3 environmentAverage=(environmentGround.rgb+environmentSky.rgb)*.5;reflectedEnvironment=lerp(reflectedEnvironment,environmentAverage,reflectionBlur);float3 environmentSpecular=reflectedEnvironment*environmentFresnel*.28;float3 ambient=base*(1-m)*(1-environmentFresnel)*environment*.22+environmentSpecular;float3 c=authoredLightCount.x>0.5?ambient+authoredPBRDirect(base,N,v.world,V,r,m):ambient+(diffuse+spec)*nl*2.4;c=c/(1+c);return float4(c,alpha.x>1.5?alphaValue:1);} ";
        ComPtr<ID3DBlob> pbrVertex,pbrScalarVertex,pbrPixel;
        if(FAILED(D3DCompile(pbrShader,sizeof(pbrShader),nullptr,nullptr,nullptr,"vertexMain","vs_4_0",0,0,&pbrVertex,nullptr))||
           FAILED(D3DCompile(pbrShader,sizeof(pbrShader),nullptr,nullptr,nullptr,"scalarVertex","vs_4_0",0,0,&pbrScalarVertex,nullptr))||
           FAILED(D3DCompile(pbrShader,sizeof(pbrShader),nullptr,nullptr,nullptr,"pixelMain","ps_4_0",0,0,&pbrPixel,nullptr))||
           FAILED(device->CreateVertexShader(pbrScalarVertex->GetBufferPointer(),pbrScalarVertex->GetBufferSize(),nullptr,&pbrVS))||
           FAILED(device->CreateVertexShader(pbrVertex->GetBufferPointer(),pbrVertex->GetBufferSize(),nullptr,&pbrTextureVS))||
           FAILED(device->CreatePixelShader(pbrPixel->GetBufferPointer(),pbrPixel->GetBufferSize(),nullptr,&pbrPS)))return false;
        const D3D11_INPUT_ELEMENT_DESC pbrFields[]={{"POSITION",0,DXGI_FORMAT_R32G32B32_FLOAT,0,0,D3D11_INPUT_PER_VERTEX_DATA,0},{"COLOR",0,DXGI_FORMAT_R32G32B32_FLOAT,0,12,D3D11_INPUT_PER_VERTEX_DATA,0},{"NORMAL",0,DXGI_FORMAT_R32G32B32_FLOAT,0,24,D3D11_INPUT_PER_VERTEX_DATA,0}};
        const D3D11_INPUT_ELEMENT_DESC pbrTextureFields[]={{"POSITION",0,DXGI_FORMAT_R32G32B32_FLOAT,0,0,D3D11_INPUT_PER_VERTEX_DATA,0},{"COLOR",0,DXGI_FORMAT_R32G32B32_FLOAT,0,12,D3D11_INPUT_PER_VERTEX_DATA,0},{"NORMAL",0,DXGI_FORMAT_R32G32B32_FLOAT,0,24,D3D11_INPUT_PER_VERTEX_DATA,0},{"TEXCOORD",1,DXGI_FORMAT_R32G32_FLOAT,0,36,D3D11_INPUT_PER_VERTEX_DATA,0}};
        if(FAILED(device->CreateInputLayout(pbrFields,3,pbrScalarVertex->GetBufferPointer(),pbrScalarVertex->GetBufferSize(),&pbrLayout))||
           FAILED(device->CreateInputLayout(pbrTextureFields,4,pbrVertex->GetBufferPointer(),pbrVertex->GetBufferSize(),&pbrTextureLayout)))return false;
        D3D11_SAMPLER_DESC sampler{};sampler.Filter=D3D11_FILTER_MIN_MAG_MIP_LINEAR;sampler.AddressU=sampler.AddressV=sampler.AddressW=D3D11_TEXTURE_ADDRESS_WRAP;sampler.MaxLOD=D3D11_FLOAT32_MAX;
        if(FAILED(device->CreateSamplerState(&sampler,&pbrSampler)))return false;
        D3D11_BUFFER_DESC pbrCBD{};pbrCBD.ByteWidth=sizeof(RuntimePBRConstants);pbrCBD.Usage=D3D11_USAGE_DEFAULT;pbrCBD.BindFlags=D3D11_BIND_CONSTANT_BUFFER;
        if(FAILED(device->CreateBuffer(&pbrCBD,nullptr,&pbrConstant)))return false;
        static const char shadowShader[]=
            "cbuffer Shadow:register(b0){column_major float4x4 matrixVP;column_major float4x4 matrixModel;float4 alpha;}"
            "struct Out{float4 p:SV_POSITION;float2 uv:TEXCOORD0;};"
            "Out depthVS(float3 p:POSITION){Out o;float4 clip=mul(matrixVP,mul(matrixModel,float4(p,1)));o.p.z=(clip.z+clip.w)*0.5;o.p.x=clip.x;o.p.y=clip.y;o.p.w=clip.w;o.uv=0;return o;}"
            "Out maskVS(float3 p:POSITION,float2 uv:TEXCOORD1){Out o;float4 clip=mul(matrixVP,mul(matrixModel,float4(p,1)));o.p.z=(clip.z+clip.w)*0.5;o.p.x=clip.x;o.p.y=clip.y;o.p.w=clip.w;o.uv=uv;return o;}"
            "Texture2D baseColorMap:register(t0);SamplerState materialSampler:register(s0);"
            "void maskPS(Out v){if(baseColorMap.Sample(materialSampler,v.uv).a<alpha.y)discard;}";
        ComPtr<ID3DBlob> shadowVertex,shadowMaskVertex,shadowMaskPixel;
        if(FAILED(D3DCompile(shadowShader,sizeof(shadowShader),nullptr,nullptr,nullptr,"depthVS","vs_4_0",0,0,&shadowVertex,nullptr))||
           FAILED(D3DCompile(shadowShader,sizeof(shadowShader),nullptr,nullptr,nullptr,"maskVS","vs_4_0",0,0,&shadowMaskVertex,nullptr))||
           FAILED(D3DCompile(shadowShader,sizeof(shadowShader),nullptr,nullptr,nullptr,"maskPS","ps_4_0",0,0,&shadowMaskPixel,nullptr))||
           FAILED(device->CreateVertexShader(shadowVertex->GetBufferPointer(),shadowVertex->GetBufferSize(),nullptr,&shadowVS))||
           FAILED(device->CreateVertexShader(shadowMaskVertex->GetBufferPointer(),shadowMaskVertex->GetBufferSize(),nullptr,&shadowMaskVS))||
           FAILED(device->CreatePixelShader(shadowMaskPixel->GetBufferPointer(),shadowMaskPixel->GetBufferSize(),nullptr,&shadowMaskPS)))return false;
        const D3D11_INPUT_ELEMENT_DESC shadowFields[]={{"POSITION",0,DXGI_FORMAT_R32G32B32_FLOAT,0,0,D3D11_INPUT_PER_VERTEX_DATA,0}};
        const D3D11_INPUT_ELEMENT_DESC shadowMaskFields[]={{"POSITION",0,DXGI_FORMAT_R32G32B32_FLOAT,0,0,D3D11_INPUT_PER_VERTEX_DATA,0},{"TEXCOORD",1,DXGI_FORMAT_R32G32_FLOAT,0,36,D3D11_INPUT_PER_VERTEX_DATA,0}};
        if(FAILED(device->CreateInputLayout(shadowFields,1,shadowVertex->GetBufferPointer(),shadowVertex->GetBufferSize(),&shadowLayout))||
           FAILED(device->CreateInputLayout(shadowMaskFields,2,shadowMaskVertex->GetBufferPointer(),shadowMaskVertex->GetBufferSize(),&shadowMaskLayout)))return false;
        D3D11_BUFFER_DESC shadowCBD{};shadowCBD.ByteWidth=sizeof(RuntimeShadowConstants);shadowCBD.Usage=D3D11_USAGE_DEFAULT;shadowCBD.BindFlags=D3D11_BIND_CONSTANT_BUFFER;
        if(FAILED(device->CreateBuffer(&shadowCBD,nullptr,&shadowConstant)))return false;
        D3D11_SAMPLER_DESC shadowSD{};shadowSD.Filter=D3D11_FILTER_COMPARISON_MIN_MAG_LINEAR_MIP_POINT;shadowSD.AddressU=shadowSD.AddressV=shadowSD.AddressW=D3D11_TEXTURE_ADDRESS_BORDER;shadowSD.BorderColor[0]=shadowSD.BorderColor[1]=shadowSD.BorderColor[2]=shadowSD.BorderColor[3]=1;shadowSD.ComparisonFunc=D3D11_COMPARISON_LESS_EQUAL;shadowSD.MinLOD=0;shadowSD.MaxLOD=0;
        if(FAILED(device->CreateSamplerState(&shadowSD,&shadowSampler)))return false;
        D3D11_RASTERIZER_DESC shadowRD{};shadowRD.FillMode=D3D11_FILL_SOLID;shadowRD.CullMode=D3D11_CULL_NONE;shadowRD.DepthClipEnable=TRUE;shadowRD.DepthBias=100;shadowRD.SlopeScaledDepthBias=1.f;
        if(FAILED(device->CreateRasterizerState(&shadowRD,&shadowRaster)))return false;
        D3D11_RASTERIZER_DESC rd{};
        rd.FillMode = D3D11_FILL_SOLID;
        rd.CullMode = D3D11_CULL_NONE;
        rd.DepthClipEnable = TRUE;
        if (FAILED(device->CreateRasterizerState(&rd, &raster)))
            return false;
        rd.FillMode = D3D11_FILL_WIREFRAME;
        if (FAILED(device->CreateRasterizerState(&rd, &wireRaster)))
            return false;
        D3D11_DEPTH_STENCIL_DESC nd{};
        nd.DepthEnable = FALSE;
        nd.DepthWriteMask = D3D11_DEPTH_WRITE_MASK_ZERO;
        nd.DepthFunc = D3D11_COMPARISON_ALWAYS;
        if (FAILED(device->CreateDepthStencilState(&nd, &noDepth)))
            return false;
        D3D11_DEPTH_STENCIL_DESC transparent{};
        transparent.DepthEnable = TRUE;
        transparent.DepthWriteMask = D3D11_DEPTH_WRITE_MASK_ZERO;
        transparent.DepthFunc = D3D11_COMPARISON_LESS_EQUAL;
        if (FAILED(device->CreateDepthStencilState(&transparent, &transparentDepth))) return false;
        D3D11_BLEND_DESC blend{};
        auto &targetBlend = blend.RenderTarget[0];
        targetBlend.BlendEnable = TRUE;
        targetBlend.SrcBlend = D3D11_BLEND_SRC_ALPHA;
        targetBlend.DestBlend = D3D11_BLEND_INV_SRC_ALPHA;
        targetBlend.BlendOp = D3D11_BLEND_OP_ADD;
        targetBlend.SrcBlendAlpha = D3D11_BLEND_ONE;
        targetBlend.DestBlendAlpha = D3D11_BLEND_INV_SRC_ALPHA;
        targetBlend.BlendOpAlpha = D3D11_BLEND_OP_ADD;
        targetBlend.RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_ALL;
        if (FAILED(device->CreateBlendState(&blend, &alphaBlend))) return false;
        D3D11_BUFFER_DESC gd{};
        gd.ByteWidth = 4096;
        gd.Usage = D3D11_USAGE_DYNAMIC;
        gd.BindFlags = D3D11_BIND_VERTEX_BUFFER;
        gd.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
        if (FAILED(device->CreateBuffer(&gd, nullptr, &guides)))
            return false;
        api = "d3d11";
        return true;
    }
    bool ensureShadowMap(int resolution) {
        if(!editorview::supportedShadowResolution(resolution))return false;
        if(shadowResolution==resolution&&shadowTexture&&shadowDepth&&shadowView)return true;
        ID3D11ShaderResourceView *none=nullptr;
        if(ctx)ctx->PSSetShaderResources(3,1,&none);
        shadowView.Reset();shadowDepth.Reset();shadowTexture.Reset();shadowResolution=0;
        D3D11_TEXTURE2D_DESC texture{};texture.Width=texture.Height=static_cast<UINT>(resolution);texture.MipLevels=1;texture.ArraySize=1;texture.Format=DXGI_FORMAT_R32_TYPELESS;texture.SampleDesc.Count=1;texture.Usage=D3D11_USAGE_DEFAULT;texture.BindFlags=D3D11_BIND_DEPTH_STENCIL|D3D11_BIND_SHADER_RESOURCE;
        if(FAILED(device->CreateTexture2D(&texture,nullptr,&shadowTexture)))return false;
        D3D11_DEPTH_STENCIL_VIEW_DESC depth{};depth.Format=DXGI_FORMAT_D32_FLOAT;depth.ViewDimension=D3D11_DSV_DIMENSION_TEXTURE2D;
        if(FAILED(device->CreateDepthStencilView(shadowTexture.Get(),&depth,&shadowDepth)))return false;
        D3D11_SHADER_RESOURCE_VIEW_DESC view{};view.Format=DXGI_FORMAT_R32_FLOAT;view.ViewDimension=D3D11_SRV_DIMENSION_TEXTURE2D;view.Texture2D.MipLevels=1;
        if(FAILED(device->CreateShaderResourceView(shadowTexture.Get(),&view,&shadowView)))return false;
        shadowResolution=resolution;return true;
    }
    bool buildBuffers(const std::vector<Part> &next, std::vector<ComPtr<ID3D11Buffer>> &built,
                      std::vector<ComPtr<ID3D11Buffer>> &builtIndices,
                      std::vector<RuntimeTextureViews> &builtTextures) {
        if (!device)
            return true;
        std::unordered_map<std::string,ComPtr<ID3D11ShaderResourceView>> textureCache;
        uint64_t retainedTextureBytes=0;
        for (auto &part : next) {
            RuntimeTextureViews textureViews{};
            const std::array<std::string,3> textureIDs{part.textureID,part.normalTextureID,part.metalRoughnessTextureID};
            const std::array<std::shared_ptr<const RuntimeTextureData>,3> textures{part.texture,part.normalTexture,part.metalRoughnessTexture};
            for(size_t role=0;role<textures.size();++role){
                if(!textures[role])continue;
                const auto key=std::string(role==0?"base:":"linear:")+textureIDs[role];auto found=textureCache.find(key);
                if(found!=textureCache.end()){textureViews[role]=found->second;continue;}
                auto pixels=gameuipaint::decodeMaterialPNG(textureIDs[role],textures[role]->png,textures[role]->width,textures[role]->height,textures[role]->uvOrigin,retainedTextureBytes);
                retainedTextureBytes+=pixels.rgba.size();
                D3D11_TEXTURE2D_DESC desc{};desc.Width=pixels.width;desc.Height=pixels.height;desc.MipLevels=1;desc.ArraySize=1;desc.Format=role==0?DXGI_FORMAT_R8G8B8A8_UNORM_SRGB:DXGI_FORMAT_R8G8B8A8_UNORM;desc.SampleDesc.Count=1;desc.Usage=D3D11_USAGE_IMMUTABLE;desc.BindFlags=D3D11_BIND_SHADER_RESOURCE;
                D3D11_SUBRESOURCE_DATA data{};data.pSysMem=pixels.rgba.data();data.SysMemPitch=pixels.width*4;
                ComPtr<ID3D11Texture2D> texture;if(FAILED(device->CreateTexture2D(&desc,&data,&texture))||FAILED(device->CreateShaderResourceView(texture.Get(),nullptr,&textureViews[role])))return false;
                textureCache.emplace(key,textureViews[role]);
            }
            builtTextures.emplace_back(std::move(textureViews));
            if (part.vertices.empty()) {
                built.emplace_back();
                builtIndices.emplace_back();
                continue;
            }
            D3D11_BUFFER_DESC desc{};
            desc.ByteWidth = static_cast<UINT>(part.vertices.size() * sizeof(float));
            desc.Usage = D3D11_USAGE_IMMUTABLE;
            desc.BindFlags = D3D11_BIND_VERTEX_BUFFER;
            D3D11_SUBRESOURCE_DATA data{};
            data.pSysMem = part.vertices.data();
            ComPtr<ID3D11Buffer> buf;
            if (FAILED(device->CreateBuffer(&desc, &data, &buf)))
                return false;
            built.emplace_back(std::move(buf));
            if(part.indices.empty())builtIndices.emplace_back();
            else{
                D3D11_BUFFER_DESC indexDesc{};indexDesc.ByteWidth=static_cast<UINT>(part.indices.size()*sizeof(uint32_t));
                indexDesc.Usage=D3D11_USAGE_IMMUTABLE;indexDesc.BindFlags=D3D11_BIND_INDEX_BUFFER;
                D3D11_SUBRESOURCE_DATA indexData{};indexData.pSysMem=part.indices.data();ComPtr<ID3D11Buffer> indexBuffer;
                if(FAILED(device->CreateBuffer(&indexDesc,&indexData,&indexBuffer)))return false;
                builtIndices.emplace_back(std::move(indexBuffer));
            }
        }
        return true;
    }
    bool buildGLTextures(const std::vector<Part> &next,std::vector<uint32_t> &built) {
        if(!gl)return true;
        HGLRC previous=wglGetCurrentContext();HDC previousDC=wglGetCurrentDC();if(!wglMakeCurrent(dc,gl))return false;
        std::unordered_map<std::string,uint32_t> cache;uint64_t retained=0;bool ok=true;
        for(const auto &part:next){
            if(part.normalTexture||part.metalRoughnessTexture){ok=false;break;}
            uint32_t name=0;
            if(part.texture){auto found=cache.find(part.textureID);if(found!=cache.end())name=found->second;else{
                try{auto pixels=gameuipaint::decodeMaterialPNG(part.textureID,part.texture->png,part.texture->width,part.texture->height,part.texture->uvOrigin,retained);retained+=pixels.rgba.size();
                    glGenTextures(1,&name);glBindTexture(GL_TEXTURE_2D,name);glPixelStorei(GL_UNPACK_ALIGNMENT,1);
                    glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_LINEAR);
                    glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_S,GL_REPEAT);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_T,GL_REPEAT);
                    // This fallback requests only an OpenGL 1.1 context, which
                    // may not expose the sRGB texture extension. Keep texture
                    // upload compatible with legacy RGBA; D3D11 uses an sRGB
                    // SRV and the Windows GL path remains a fixed-function
                    // approximation just like its scalar PBR shading.
                    glTexImage2D(GL_TEXTURE_2D,0,GL_RGBA,pixels.width,pixels.height,0,GL_RGBA,GL_UNSIGNED_BYTE,pixels.rgba.data());
                    if(!name||glGetError()!=GL_NO_ERROR){if(name)glDeleteTextures(1,&name);ok=false;break;}cache.emplace(part.textureID,name);
                }catch(...){ok=false;break;}
            }}
            built.push_back(name);
        }
        wglMakeCurrent(previousDC,previous);
        if(!ok)releaseGLTextures(built);
        return ok;
    }
    bool upload(const std::vector<Part> &next) {
        std::vector<ComPtr<ID3D11Buffer>> built,builtIndices;std::vector<RuntimeTextureViews> builtTextures;std::vector<uint32_t> builtGL;
        if (!buildBuffers(next, built, builtIndices,builtTextures)||!buildGLTextures(next,builtGL)) {releaseGLTextures(builtGL);return false;}
        releaseGLTextures(glTextures);buffers.swap(built);indexBuffers.swap(builtIndices);textureViews.swap(builtTextures);glTextures.swap(builtGL);return true;
    }
    bool resize(unsigned w, unsigned h) {
        if (target && depth && backbuffer && w == width && h == height)
            return true;
        ctx->OMSetRenderTargets(0, nullptr, nullptr);
        target.Reset();backbufferTarget.Reset();backbuffer.Reset();sceneColor.Reset();depth.Reset();
        if (FAILED(swap->ResizeBuffers(0, w, h, DXGI_FORMAT_UNKNOWN, 0)))
            return false;
        D3D11_RENDER_TARGET_VIEW_DESC backbufferView{};
        backbufferView.Format=DXGI_FORMAT_R8G8B8A8_UNORM_SRGB;
        backbufferView.ViewDimension=D3D11_RTV_DIMENSION_TEXTURE2D;
        if (FAILED(swap->GetBuffer(0, IID_PPV_ARGS(backbuffer.GetAddressOf()))) ||
            FAILED(device->CreateRenderTargetView(backbuffer.Get(), &backbufferView, &backbufferTarget)))
            return false;
        const unsigned candidates[]={4,2,1};bool created=false;
        for(const unsigned samples:candidates){
            if(samples>requestedSamples)continue;
            UINT levels=0;if(FAILED(device->CheckMultisampleQualityLevels(DXGI_FORMAT_R8G8B8A8_UNORM,samples,&levels))||!levels)continue;
            D3D11_TEXTURE2D_DESC colorDesc{};colorDesc.Width=w;colorDesc.Height=h;colorDesc.MipLevels=1;colorDesc.ArraySize=1;colorDesc.Format=DXGI_FORMAT_R8G8B8A8_TYPELESS;colorDesc.SampleDesc.Count=samples;colorDesc.SampleDesc.Quality=samples>1?levels-1:0;colorDesc.Usage=D3D11_USAGE_DEFAULT;colorDesc.BindFlags=D3D11_BIND_RENDER_TARGET;
            D3D11_TEXTURE2D_DESC depthDesc=colorDesc;depthDesc.Format=DXGI_FORMAT_D24_UNORM_S8_UINT;depthDesc.BindFlags=D3D11_BIND_DEPTH_STENCIL;
            ComPtr<ID3D11Texture2D> color,stencil;ComPtr<ID3D11RenderTargetView> renderTarget;ComPtr<ID3D11DepthStencilView> depthTarget;
            if(samples>1){D3D11_RENDER_TARGET_VIEW_DESC sceneView{};sceneView.Format=DXGI_FORMAT_R8G8B8A8_UNORM_SRGB;sceneView.ViewDimension=D3D11_RTV_DIMENSION_TEXTURE2DMS;
                if(FAILED(device->CreateTexture2D(&colorDesc,nullptr,&color))||FAILED(device->CreateRenderTargetView(color.Get(),&sceneView,&renderTarget)))continue;}
            if(FAILED(device->CreateTexture2D(&depthDesc,nullptr,&stencil))||FAILED(device->CreateDepthStencilView(stencil.Get(),nullptr,&depthTarget)))continue;
            sampleCount=samples;sceneColor=std::move(color);target=samples>1?std::move(renderTarget):backbufferTarget;depth=std::move(depthTarget);created=true;break;
        }
        if(!created)return false;
        width = w;
        height = h;
        return true;
    }
    editorview::Camera camera() const {
        auto camera = editor;
        if (active || runtimeDraw) {
            camera.game = true;
            camera.pivot = targetPos;
        }
        return camera;
    }
    void guide(const editorview::Vertices &v, const Matrix &matrix, bool lines) {
        if (v.empty())
            return;
        if (gl) {
            glLoadMatrixf(matrix.data());
            glVertexPointer(3, GL_FLOAT, sizeof(editorview::Vertex), v[0].p.data());
            glColorPointer(3, GL_FLOAT, sizeof(editorview::Vertex), v[0].color.data());
            glDrawArrays(lines ? GL_LINES : GL_TRIANGLES, 0, static_cast<GLsizei>(v.size()));
        } else {
            const size_t size = v.size() * sizeof(editorview::Vertex);
            if (size > 4096)
                return;
            D3D11_MAPPED_SUBRESOURCE mapped{};
            if (FAILED(ctx->Map(guides.Get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped)))
                return;
            std::memcpy(mapped.pData, v.data(), size);
            ctx->Unmap(guides.Get(), 0);
            UINT stride = sizeof(editorview::Vertex), offset = 0;
            ctx->IASetVertexBuffers(0, 1, guides.GetAddressOf(), &stride, &offset);
            ctx->IASetPrimitiveTopology(lines ? D3D11_PRIMITIVE_TOPOLOGY_LINELIST
                                              : D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
            RuntimeLegacyConstants scene{};scene.mvp=matrix;scene.model=editorview::identity;ctx->UpdateSubresource(constant.Get(), 0, nullptr, &scene, 0, 0);
            ctx->Draw(static_cast<UINT>(v.size()), 0);
        }
    }
    bool pixel(std::array<unsigned char, 3> &rgb) {
        ComPtr<ID3D11Texture2D> source, staging;
        if (FAILED(swap->GetBuffer(0, IID_PPV_ARGS(source.GetAddressOf()))))
            return false;
        D3D11_TEXTURE2D_DESC desc{};
        source->GetDesc(&desc);
        desc.Width = desc.Height = 1;
        desc.Usage = D3D11_USAGE_STAGING;
        desc.BindFlags = 0;
        desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        desc.MiscFlags = 0;
        if (FAILED(device->CreateTexture2D(&desc, nullptr, &staging)))
            return false;
        D3D11_BOX box{width / 2, height / 2, 0, width / 2 + 1, height / 2 + 1, 1};
        ctx->CopySubresourceRegion(staging.Get(), 0, 0, 0, 0, source.Get(), 0, &box);
        D3D11_MAPPED_SUBRESOURCE read{};
        if (FAILED(ctx->Map(staging.Get(), 0, D3D11_MAP_READ, 0, &read)))
            return false;
        std::copy_n(static_cast<unsigned char *>(read.pData), 3, rgb.begin());
        ctx->Unmap(staging.Get(), 0);
        return true;
    }
    bool uiPixel(const gameuismoke::Sample &sample,std::array<uint8_t,4> &rgba) {
        ComPtr<ID3D11Texture2D> source,staging;
        if(FAILED(swap->GetBuffer(0,IID_PPV_ARGS(source.GetAddressOf()))))return false;
        D3D11_TEXTURE2D_DESC desc{};source->GetDesc(&desc);
        if(desc.Format!=DXGI_FORMAT_R8G8B8A8_UNORM||desc.SampleDesc.Count!=1||sample.x>=desc.Width||sample.y>=desc.Height)return false;
        desc.Width=desc.Height=1;desc.Usage=D3D11_USAGE_STAGING;desc.BindFlags=0;desc.CPUAccessFlags=D3D11_CPU_ACCESS_READ;desc.MiscFlags=0;
        if(FAILED(device->CreateTexture2D(&desc,nullptr,&staging)))return false;
        const D3D11_BOX box{sample.x,sample.y,0,sample.x+1,sample.y+1,1};
        ctx->CopySubresourceRegion(staging.Get(),0,0,0,0,source.Get(),0,&box);
        D3D11_MAPPED_SUBRESOURCE read{};if(FAILED(ctx->Map(staging.Get(),0,D3D11_MAP_READ,0,&read)))return false;
        std::copy_n(static_cast<const uint8_t *>(read.pData),4,rgba.begin());ctx->Unmap(staging.Get(),0);return true;
    }
};

Viewport::Viewport(HWND view,uint32_t quality) : s(new State(view,quality)) {}
Viewport::~Viewport() { s->close(); }
bool Viewport::backend(const std::string &requested, std::wstring &error) {
    if (s->active || runtimeBusy()) {
        error = L"실행 자원을 준비하거나 플레이하는 동안에는 그래픽 API를 바꿀 수 없습니다. 먼저 정지하세요.";
        return false;
    }
    const bool containsBlend=hasBlendAlpha(s->parts);
    if(requested=="opengl"&&containsBlend){error=blendFallbackMessage;return false;}
    // Recreating a live device must not allocate a new catalog while its old
    // draw submissions still retain buffers. Poll once per recovery attempt;
    // a removed device has already terminated its outstanding GPU work.
    if(s->device){
        const bool removed=FAILED(s->device->GetDeviceRemovedReason());
        auto completion=runtimegpu::Query::Pending;
        if(!removed&&!s->recoveryDraws){
            D3D11_QUERY_DESC desc{D3D11_QUERY_EVENT,0};
            if(FAILED(s->device->CreateQuery(&desc,&s->recoveryDraws))){
                s->gpuFault=true;error=L"이전 GPU 작업의 종료 확인을 준비하지 못했습니다.";return false;
            }
            s->ctx->End(s->recoveryDraws.Get());s->ctx->Flush();
        }
        if(!removed){
            const HRESULT completed=s->ctx->GetData(s->recoveryDraws.Get(),nullptr,0,D3D11_ASYNC_GETDATA_DONOTFLUSH);
            completion=completed==S_OK?runtimegpu::Query::Complete:completed==S_FALSE?runtimegpu::Query::Pending:runtimegpu::Query::Failed;
        }
        if(!runtimegpu::mayRecreateDevice(removed,completion)){
            if(completion==runtimegpu::Query::Failed)s->recoveryDraws.Reset();
            s->gpuFault=true;error=L"이전 GPU 작업의 종료를 기다리고 있습니다. 잠시 뒤 다시 시도하세요.";return false;
        }
    }
    s->close();
    bool ok = requested == "opengl" ? s->openGL() : s->direct3D();
    if (!ok && requested == "auto") {
        s->close();
        if(containsBlend){error=blendFallbackMessage;return false;}
        ok = s->openGL();
    }
    if (!ok || !s->upload(s->parts)) {
        s->gpuFault=true;
        s->close();
        error = L"그래픽 장치를 열 수 없습니다. 설정에서 다른 그래픽 API를 선택하세요.";
        return false;
    }
    s->gpuFault=false;
    return true;
}
bool Viewport::mesh(std::vector<Part> next, std::wstring &error) {
    // Used only by the initial diagnostic triangle before any drawing. Actual
    // editor/player mesh messages use meshAsync and the completion barrier.
    if(!s->parts.empty() || runtimeBusy()){error=L"장면 교체에는 비동기 GPU 준비가 필요합니다.";return false;}
    if(s->gl&&hasBlendAlpha(next)){error=blendFallbackMessage;return false;}
    // Legacy replacement also occupies the staging slot. Release cancelled
    // runtime staging before allocating; retain the published image on failure.
    stopRuntime();
    std::string theme=s->legacyTheme;
    std::vector<editorview::Bounds> bounds;
    for (const auto &part : next) bounds.emplace_back(part.vertices.data(), part.vertices.size() / part.stride(),part.stride());
    std::vector<ComPtr<ID3D11Buffer>> buffers,indexBuffers;std::vector<RuntimeTextureViews> textureViews;std::vector<uint32_t> glTextures;
    if (!s->buildBuffers(next, buffers,indexBuffers,textureViews)||!s->buildGLTextures(next,glTextures)) {
        s->releaseGLTextures(glTextures);
        error = L"그래픽 메모리에 장면을 올릴 수 없습니다.";
        return false;
    }
    s->runtime.clear(); s->runtimeCatalog.reset(); s->runtimeDraw.reset();
    s->unbindGeometry();
    s->bounds.swap(bounds); s->buffers.swap(buffers);s->indexBuffers.swap(indexBuffers);s->textureViews.swap(textureViews);s->glTextures.swap(glTextures); s->parts.swap(next);s->theme.swap(theme);
    return true;
}
void Viewport::meshAsync(std::vector<Part> next,std::function<void(bool,std::wstring)> completion){
    if(s->gl&&hasBlendAlpha(next)){if(completion)completion(false,blendFallbackMessage);return;}
    if(s->gl&&std::any_of(next.begin(),next.end(),[](const Part &part){return bool(part.normalTexture||part.metalRoughnessTexture);})){if(completion)completion(false,L"OpenGL 1.1 편집 뷰포트는 기본색 맵만 표시합니다. 법선·metal/roughness 맵은 Direct3D 11을 선택하세요.");return;}
    stopRuntime();s->discardPending();
    try{
        s->pendingLegacyTheme=s->legacyTheme;
        for(const auto &part:next)s->pendingBounds.emplace_back(part.vertices.data(),part.vertices.size()/part.stride(),part.stride());
        s->pendingParts.swap(next);s->prepareCompletion=std::move(completion);
        s->beginGPUStage();pollRuntime();
    }catch(const std::exception&){
        if(!completion)completion=std::move(s->prepareCompletion);
        s->discardPending();
        if(completion)completion(false,L"편집 장면의 GPU 준비를 시작하지 못했습니다. 이전 화면을 유지합니다.");
    }
}
void Viewport::runtimePrepare(const nlohmann::json &header, std::vector<Part> next,
                              std::function<void(bool,std::wstring)> completion) {
    if(s->gl&&header.contains("lights")&&header.at("lights").is_array()&&!header.at("lights").empty()){if(completion)completion(false,L"Windows OpenGL 1.1은 제작자 광원을 지원하지 않습니다. Direct3D 11로 바꾸고 다시 실행하세요.");return;}
    if(s->gl&&hasBlendAlpha(next)){if(completion)completion(false,blendFallbackMessage);return;}
    if(s->gl&&std::any_of(next.begin(),next.end(),[](const Part &part){return bool(part.normalTexture||part.metalRoughnessTexture);})){if(completion)completion(false,L"법선·metal/roughness 맵은 Direct3D 11 플레이어에서 사용할 수 있습니다. 현재 OpenGL 1.1 폴백을 바꾸고 다시 실행하세요.");return;}
    runtimecatalog::CatalogPtr candidate;
    try {
        nlohmann::json worldHeader=header;worldHeader.erase("ui");
        std::vector<runtimecatalog::ResourceView> resources;
        for (const auto &part : next) {
            runtimecatalog::require(part.vertices.size() % part.stride() == 0, "runtime vertex stride");
            runtimecatalog::require(part.indices.empty()||part.indices.size()%3==0,"runtime index stride");
            resources.push_back({part.id, part.vertices.data(), part.vertices.size() / part.stride(),
                part.indices.empty()?nullptr:part.indices.data(),part.indices.size(),part.stride(),part.pbr,part.roughness,part.metalness,part.textureID,part.normalTextureID,part.metalRoughnessTextureID,part.alphaMode,part.alphaCutoff});
        }
        candidate = s->runtime.planPrepare(worldHeader, resources, [&](const runtimecatalog::Catalog &catalog) {
            const auto *old = s->pendingCatalog.get() == &catalog ? &s->pendingParts :
                              s->runtimeCatalog.get() == &catalog ? &s->parts : nullptr;
            if (!old || old->size() != next.size()) return false;
            for (size_t i=0;i<next.size();++i) {
                const auto &a=(*old)[i], &b=next[i];
                if(a.id!=b.id || a.vertices.size()!=b.vertices.size() ||
                   (!a.vertices.empty() && std::memcmp(a.vertices.data(),b.vertices.data(),a.vertices.size()*sizeof(float)))||
                   a.indices!=b.indices||a.pbr!=b.pbr||a.roughness!=b.roughness||a.metalness!=b.metalness||a.textureID!=b.textureID||a.normalTextureID!=b.normalTextureID||a.metalRoughnessTextureID!=b.metalRoughnessTextureID||a.alphaMode!=b.alphaMode||a.alphaCutoff!=b.alphaCutoff||
                   (bool(a.texture)!=bool(b.texture))||(a.texture&&(a.texture->width!=b.texture->width||a.texture->height!=b.texture->height||a.texture->uvOrigin!=b.texture->uvOrigin||a.texture->png!=b.texture->png))||
                   (bool(a.normalTexture)!=bool(b.normalTexture))||(a.normalTexture&&(a.normalTexture->width!=b.normalTexture->width||a.normalTexture->height!=b.normalTexture->height||a.normalTexture->uvOrigin!=b.normalTexture->uvOrigin||a.normalTexture->png!=b.normalTexture->png))||
                   (bool(a.metalRoughnessTexture)!=bool(b.metalRoughnessTexture))||(a.metalRoughnessTexture&&(a.metalRoughnessTexture->width!=b.metalRoughnessTexture->width||a.metalRoughnessTexture->height!=b.metalRoughnessTexture->height||a.metalRoughnessTexture->uvOrigin!=b.metalRoughnessTexture->uvOrigin||a.metalRoughnessTexture->png!=b.metalRoughnessTexture->png))) return false;
            }
            return true;
        });
        const nlohmann::json uiIdentity={{"visitEpoch",header.at("visitEpoch")},{"resourceRevision",header.at("resourceRevision")},{"ui",header.contains("ui")?header.at("ui"):nlohmann::json()}};
        if(s->uiPrepareIdentity.is_object()&&s->uiPrepareIdentity.at("visitEpoch")==header.at("visitEpoch")&&s->uiPrepareIdentity.at("resourceRevision")==header.at("resourceRevision"))runtimecatalog::require(s->uiPrepareIdentity==uiIdentity,"Repeated runtime UI catalog or presence changed");
        if(header.contains("ui")){
            if(!s->ui){s->ui=std::make_unique<gameui::RuntimeView>(s->hwnd,GetModuleHandleW(nullptr));s->ui->sender(s->uiSend);s->ui->displayed(s->uiDisplayed);s->ui->probe(s->uiProbe);s->ui->device(s->device.Get(),s->ctx.Get(),s->dc,s->gl);}
            // An exact in-flight duplicate shares the existing UI identity and
            // must not reset native command sequence or CPU ownership.
            const auto token=runtimeToken();const bool duplicate=token.is_object()&&token.at("visitEpoch")==header.at("visitEpoch")&&token.at("resourceRevision")==header.at("resourceRevision")&&s->ui->controller().enabled();
            if(!duplicate){RECT r{};GetClientRect(s->hwnd,&r);s->ui->prepare(header,r.right,r.bottom);}
            else {const auto checked=gameuiruntime::parseCatalog(header.at("ui"));runtimecatalog::require(checked.images==s->ui->controller().catalog().images&&checked.referenceSize==s->ui->controller().catalog().referenceSize,"Repeated UI catalog changed");}
            runtimecatalog::require(SetTimer(s->hwnd,RuntimeUIPollTimer,16,nullptr)!=0,"runtime UI poll timer");
        }else if(s->ui)s->ui->stop();
        s->uiPrepareIdentity=uiIdentity;
        if (!s->runtime.beginPrepare(candidate)) {
            if(!s->runtime.preparing())completion(true,{}); // In-flight duplicate shares the original completion.
            return;
        }
        s->discardPending();s->pendingCatalog=candidate;s->pendingParts.swap(next);
        s->prepareCompletion=std::move(completion);
        // Wait nonblockingly for all earlier draws, including resources that
        // have already been retired by a previous publication.
        s->beginGPUStage();
        pollRuntime();
    } catch (const std::exception &) {
        if(candidate)s->runtime.rejectPrepare(candidate->epoch,candidate->revision);
        if(!completion)completion=std::move(s->prepareCompletion);
        if(!s->runtime.pending()&&!s->runtime.preparing()&&s->pendingCatalog)s->discardPending();
        if(completion)completion(false,L"실행 자원의 형식·예산 또는 GPU 준비를 확인하세요. 이전 화면을 유지하고 실행을 중지합니다.");
    }
}
void Viewport::pollRuntime() {
    if(s->ui){s->ui->poll();s->gpuFault=s->gpuFault||s->ui->needsDeviceRecovery();if(!s->ui->controller().enabled()&&!s->ui->busy())KillTimer(s->hwnd,RuntimeUIPollTimer);}
    if(!s->stageGate.waiting())return;
    auto result=runtimegpu::Query::Complete;
    if(s->device){
        const HRESULT status=FAILED(s->device->GetDeviceRemovedReason()) ? E_FAIL :
            s->ctx->GetData(s->retiredDraws.Get(),nullptr,0,D3D11_ASYNC_GETDATA_DONOTFLUSH);
        result=status==S_OK?runtimegpu::Query::Complete:status==S_FALSE?runtimegpu::Query::Pending:runtimegpu::Query::Failed;
    }
    const auto poll=s->stageGate.poll(s->stageTicket,result,GetTickCount64());
    if(poll==runtimegpu::Poll::Waiting||poll==runtimegpu::Poll::Ignore)return;
    KillTimer(s->hwnd,RuntimePollTimer);s->retiredDraws.Reset();
    auto completion=std::move(s->prepareCompletion);
    std::vector<uint32_t> builtGLTextures;
    try{
        if(poll!=runtimegpu::Poll::Ready)s->gpuFault=true;
        runtimecatalog::require(poll==runtimegpu::Poll::Ready,"runtime GPU completion failed or timed out");
        std::vector<ComPtr<ID3D11Buffer>> built,builtIndices;
        std::vector<RuntimeTextureViews> builtTextures;
        const bool uploaded=s->buildBuffers(s->pendingParts,built,builtIndices,builtTextures)&&s->buildGLTextures(s->pendingParts,builtGLTextures);
        if(!uploaded)s->gpuFault=true;
        runtimecatalog::require(uploaded,"runtime GPU upload failed");
        if(s->pendingCatalog){
            s->runtime.acceptPrepared(s->pendingCatalog);s->pendingBuffers.swap(built);s->pendingIndexBuffers.swap(builtIndices);s->pendingTextureViews.swap(builtTextures);s->pendingGLTextures.swap(builtGLTextures);
        }else{
            s->runtime.clear();s->runtimeCatalog.reset();s->runtimeDraw.reset();s->unbindGeometry();
            s->releaseGLTextures(s->glTextures);s->parts.swap(s->pendingParts);s->buffers.swap(built);s->indexBuffers.swap(builtIndices);s->textureViews.swap(builtTextures);s->glTextures.swap(builtGLTextures);s->bounds.swap(s->pendingBounds);
            s->theme.swap(s->pendingLegacyTheme);s->pendingParts.clear();s->pendingBounds.clear();
        }
        if(completion)completion(true,{});
    }catch(const std::exception&){
        s->releaseGLTextures(builtGLTextures);
        if(s->pendingCatalog)s->runtime.rejectPrepare(s->pendingCatalog->epoch,s->pendingCatalog->revision);
        s->discardPending();
        if(completion)completion(false,L"GPU의 이전 그리기 완료 또는 실행 자원 업로드를 확인할 수 없습니다. 실행을 중지합니다.");
    }
}
bool Viewport::runtimeFrame(const nlohmann::json &frame,bool &applied,std::wstring &error){
    applied=false;
    try{
        if(s->ui&&s->ui->controller().enabled()){
            const auto world=gameuiruntime::stripWorld(frame);if(!s->runtime.planFrame(world))return true;
            applied=s->ui->offer(frame);return true;
        }
        return runtimeWorldFrame(frame,applied,error);
    }catch(const std::exception &){error=L"게임 UI 프레임의 형식·식별자·예산을 확인하세요.";return false;}
}
bool Viewport::runtimeWorldFrame(const nlohmann::json &frame, bool &applied, std::wstring &error) {
    applied=false;
    try {
        auto plan=s->runtime.planFrame(frame); if (!plan) return true;
        const bool publish=plan->catalog==s->pendingCatalog;
        runtimecatalog::require(publish || plan->catalog==s->runtimeCatalog,"runtime GPU catalog unavailable");
        const auto &parts=publish?s->pendingParts:s->parts;
        const auto &buffers=publish?s->pendingBuffers:s->buffers;
        const auto &indexBuffers=publish?s->pendingIndexBuffers:s->indexBuffers;
        const auto &textureViews=publish?s->pendingTextureViews:s->textureViews;
        const auto &glTextures=publish?s->pendingGLTextures:s->glTextures;
        for(const auto &draw:plan->draws) runtimecatalog::require(draw.resource<parts.size() &&
            (!s->device || (draw.resource<buffers.size() && indexBuffers.size()==buffers.size() &&
             textureViews.size()==buffers.size()&&(parts[draw.resource].vertices.empty() || buffers[draw.resource])&&
             (parts[draw.resource].indices.empty()||indexBuffers[draw.resource])&&
            ((!parts[draw.resource].texture||textureViews[draw.resource][0].Get()!=nullptr)&&
             (!parts[draw.resource].normalTexture||textureViews[draw.resource][1].Get()!=nullptr)&&
             (!parts[draw.resource].metalRoughnessTexture||textureViews[draw.resource][2].Get()!=nullptr)))),"runtime GPU resource unavailable");
        for(const auto &draw:plan->draws)runtimecatalog::require(!s->gl||
            (draw.resource<glTextures.size()&&(!parts[draw.resource].texture||glTextures[draw.resource]!=0)&&!parts[draw.resource].normalTexture&&!parts[draw.resource].metalRoughnessTexture),
            "runtime OpenGL texture resources unavailable");
        std::string theme=plan->catalog->theme;
        s->runtime.commitFrame(plan);
        if(publish){
            s->unbindGeometry();
            s->releaseGLTextures(s->glTextures);s->parts.swap(s->pendingParts);s->buffers.swap(s->pendingBuffers);s->indexBuffers.swap(s->pendingIndexBuffers);s->textureViews.swap(s->pendingTextureViews);s->glTextures.swap(s->pendingGLTextures);
            s->pendingParts.clear();s->pendingBuffers.clear();s->pendingIndexBuffers.clear();s->pendingTextureViews.clear();s->pendingGLTextures.clear();s->pendingCatalog.reset();
            s->bounds.clear();s->poses.clear();s->runtimeCatalog=plan->catalog;
        }
        s->theme.swap(theme);s->runtimeDraw=std::move(plan);
        const auto &p=s->runtimeDraw->cameraFocus;
        s->targetPos={p[0]*.78f,.6f+p[1]*.34f,p[2]*.78f};
        applied=true;return true;
    } catch (const std::exception &) {
        error=L"실행 프레임의 액터·카메라·그리기 예산이 맞지 않습니다. 이전 화면을 유지합니다.";
        return false;
    }
}
void Viewport::runtimeCancel(const std::string &epoch,uint64_t revision) {
    if(s->runtime.cancel(epoch,revision)){if(s->pendingCatalog)s->discardPending();if(s->ui)s->ui->stop();}
}
void Viewport::stopRuntime(){s->runtime.stop();if(s->pendingCatalog)s->discardPending();if(s->ui)s->ui->stop();}
nlohmann::json Viewport::runtimeToken()const{
    auto catalog=s->runtime.preparing();if(!catalog)catalog=s->runtime.pending();if(!catalog)catalog=s->runtime.published();
    return catalog?nlohmann::json{{"visitEpoch",catalog->epoch},{"resourceRevision",catalog->revision}}:nlohmann::json();
}
bool Viewport::runtimeDisplay()const{return bool(s->runtimeDraw);}
bool Viewport::runtimeBusy()const{return s->stageGate.waiting()||bool(s->runtime.pending())||bool(s->runtime.preparing())||(s->ui&&s->ui->busy());}
bool Viewport::needsGraphicsRecovery()const{return s->gpuFault||(s->ui&&s->ui->needsDeviceRecovery());}
void Viewport::runtimeUISender(std::function<void(nlohmann::json)> send){s->uiSend=std::move(send);if(s->ui)s->ui->sender(s->uiSend);}
void Viewport::runtimeUIDisplayed(std::function<void(const nlohmann::json &)> callback){s->uiDisplayed=std::move(callback);if(s->ui)s->ui->displayed(s->uiDisplayed);}
void Viewport::runtimeUIProbe(std::function<void(bool,const nlohmann::json &)> callback){s->uiProbe=std::move(callback);if(s->ui)s->ui->probe(s->uiProbe);}
bool Viewport::runtimeUIEnabled()const{return s->ui&&s->ui->controller().enabled();}
bool Viewport::runtimeUIBlocked()const{return runtimeUIEnabled()&&s->ui->controller().blocked();}
bool Viewport::runtimeUISuspended()const{return runtimeUIEnabled()&&!s->ui->controller().ready();}
std::string Viewport::runtimeUIPhase()const{return runtimeUIEnabled()?s->ui->controller().phase():"";}
nlohmann::json Viewport::runtimeUIViewportACK()const{return runtimeUIEnabled()?s->ui->controller().initialViewportACK():nlohmann::json();}
void Viewport::runtimeUIResize(){if(runtimeUIEnabled()){RECT r{};GetClientRect(s->hwnd,&r);s->ui->resize(r.right,r.bottom);}}
void Viewport::runtimeUIAck(const nlohmann::json &packet){if(s->ui)try{s->ui->controller().ack(packet);}catch(const std::exception &e){s->ui->failure(e.what());}}
bool Viewport::runtimeUIPointerDown(double x,double y){return runtimeUIEnabled()&&s->ui->controller().pointerDown(x,y);}
void Viewport::runtimeUIPointerUp(double x,double y){if(runtimeUIEnabled())try{if(auto p=s->ui->controller().pointerUp(x,y))if(s->uiSend)s->uiSend(std::move(*p));}catch(const std::exception &e){s->ui->failure(e.what());}}
void Viewport::runtimeUICancelPointer(){if(s->ui)s->ui->controller().cancelPointer();}
void Viewport::runtimeUIIntent(const std::string &intent){if(runtimeUIEnabled())try{if(auto p=s->ui->controller().intent(intent))if(s->uiSend)s->uiSend(std::move(*p));}catch(const std::exception &e){s->ui->failure(e.what());}}
void Viewport::transform(std::unordered_map<std::string, Pose> values) { s->poses = std::move(values); }
void Viewport::authoredLights(const nlohmann::json &scene) {
    nlohmann::json entries=nlohmann::json::array();
    if(scene.is_object()&&scene.contains("objects")&&scene.at("objects").is_array())for(const auto &object:scene.at("objects")){
        if(!object.is_object()||!object.contains("components")||!object.at("components").is_object()||!object.at("components").contains("light"))continue;
        const auto &light=object.at("components").at("light");if(!light.is_object())continue;
        entries.push_back({{"objectId",object.at("id")},{"kind",light.at("kind")},{"color",light.at("color")},
            {"intensity",light.at("intensity")},{"distance",light.at("distance")},{"angle",light.at("angle")},
            {"penumbra",light.at("penumbra")},{"decay",light.at("decay")},{"castShadow",light.at("castShadow")},
            {"shadowResolution",light.at("shadowResolution")}});
    }
    s->authoredLights=runtimecatalog::parseAuthoredLights(entries,nullptr,true);
}
std::wstring Viewport::authoredLightWarning()const{
    std::wstring warning;
    if(s->api=="opengl"&&!s->authoredLights.empty())warning=L"Windows OpenGL 1.1은 제작자 광원을 표시하지 않습니다. 그래픽 API에서 Direct3D 11을 선택하세요.";
    for(const auto &light:s->authoredLights)if(light.castShadow&&light.kind!="directional"){if(!warning.empty())warning+=L" ";warning+=L"네이티브 실시간 그림자는 방향광만 지원합니다.";break;}
    return warning;
}
void Viewport::setProjectionMode(const std::string &mode) {
    if (!s->active)
        s->editor.mode = editorview::projection(mode);
}
void Viewport::setWireframeEnabled(bool enabled) {
    if (!s->active)
        s->wire = enabled;
}
void Viewport::select(const std::string &id) { s->selected = id; }
void Viewport::setTheme(const std::string &theme) { s->legacyTheme=theme; if (!runtimeDisplay() && !runtimeBusy()) s->theme = theme; }
void Viewport::resetCamera() { s->editor.reset(); }
void Viewport::pan(float dx, float dy) {
    if (s->active)
        return;
    RECT r{};
    GetClientRect(s->hwnd, &r);
    if (r.right > 0 && r.bottom > 0)
        s->editor.pan(dx, dy, float(r.right) / r.bottom, float(r.bottom));
}
void Viewport::orbit(float dx, float dy) {
    if (s->active)
        return;
    if (s->editor.perspective())
        s->editor.orbit(dx, dy);
    else
        pan(dx, dy);
}
void Viewport::zoom(float lines) {
    if (!s->active)
        s->editor.dolly(lines);
}
void Viewport::fit(float extent) { s->editor.extent = std::clamp(extent, 4.f, 120.f); }
void Viewport::playing(bool active) {
    s->active = active;
    if (!runtimeDisplay()) s->targetPos = {};
}
void Viewport::focus(const std::string &id) {
    if (s->active || runtimeDisplay())
        return;
    auto it = s->poses.find(id);
    RECT r{};
    GetClientRect(s->hwnd, &r);
    if (it == s->poses.end() || !r.right || !r.bottom) {
        resetCamera();
        return;
    }
    for (size_t i = 0; i < s->parts.size(); ++i) {
        if (s->parts[i].id != id || !s->bounds[i].valid)
            continue;
        const auto c = s->bounds[i].center();
        const auto m = model(it->second);
        editorview::Vec point{};
        for (int k = 0; k < 3; k++)
            point[k] = m[k] * c[0] + m[4 + k] * c[1] + m[8 + k] * c[2] + m[12 + k];
        s->editor.focus(point, s->bounds[i].transformedRadius(m), float(r.right) / r.bottom);
        break;
    }
}
void Viewport::follow(const std::string &id) {
    if (runtimeDisplay()) return;
    auto it = s->poses.find(id);
    if (it != s->poses.end()) {
        const auto &p = it->second.p;
        s->targetPos = {p[0] * .78f, .6f + p[1] * .34f, p[2] * .78f};
    }
}
std::string Viewport::pick(int x, int y) const {
    if (runtimeDisplay()) return {};
    RECT rc;
    GetClientRect(s->hwnd, &rc);
    if (!rc.right || !rc.bottom)
        return {};
    const auto ray =
        s->editor.ray(float(x) * 2 / rc.right - 1, 1 - float(y) * 2 / rc.bottom, float(rc.right) / rc.bottom);
    std::string nearest;
    float depth = std::numeric_limits<float>::infinity();
    for (size_t i = 0; i < s->parts.size(); ++i) {
        const Part &part = s->parts[i];
        auto it = s->poses.find(part.id);
        if (!part.id.empty() && (it == s->poses.end() || it->second.hidden))
            continue;
        const auto r = it == s->poses.end() ? ray : editorview::inModel(ray, model(it->second));
        if (editorview::intersectMesh(r, s->bounds[i], part.vertices.data(), part.vertices.size() / part.stride(), depth,
                                      part.indices.data(),part.indices.size(),part.stride()))
            nearest = part.id;
    }
    return nearest;
}
const std::string &Viewport::driver() const { return s->api; }
bool Viewport::draw(std::array<unsigned char, 3> *centerPixel) {
  try {
    RECT rc{};
    GetClientRect(s->hwnd, &rc);
    const auto w = rc.right, h = rc.bottom;
    if (s->api.empty())
        return false;
    // A minimized/zero-sized client has no work to present, not a device fault.
    if (!w || !h)
        return true;
    bool uiReadValid=true;
    if(runtimeUIEnabled()){
        s->ui->resize(w,h);s->ui->poll();if(s->ui->failed())return false;
        if(auto candidate=s->ui->candidate()){
            bool applied=false;std::wstring error;if(!runtimeWorldFrame(candidate->world,applied,error)||!applied)return false;
            s->ui->activate();
        }
        if(!s->ui->drawable())return true; // Preserve last complete surface while staging.
    }
    const auto gameCamera=s->camera();
    const auto aspect=static_cast<float>(w)/h;
    const auto view = gameCamera.viewMatrix(aspect);
    const auto projection = gameCamera.projectionMatrix(aspect);
    const auto vp = editorview::product(projection,view);
    const auto eye=editorview::add(gameCamera.pivot,gameCamera.axes().back,gameCamera.distance(aspect));
    const float lightLength=std::sqrt(.9f*.9f+1.75f*1.75f+.65f*.65f);
    const std::array<float,4> lightDirection{-.9f/lightLength,1.75f/lightLength,.65f/lightLength,0};
    std::vector<runtimecatalog::ResolvedLight> renderLights;
    if(s->runtimeDraw)renderLights=s->runtimeDraw->lights;
    else for(const auto &source:s->authoredLights){const auto pose=s->poses.find(source.objectId);if(pose==s->poses.end()||pose->second.hidden)continue;renderLights.push_back(runtimecatalog::resolveLight(source,model(pose->second)));}
    const float sky[] = {viewportalpha::srgbToLinear(.10f), viewportalpha::srgbToLinear(.16f), viewportalpha::srgbToLinear(.20f), 1};
    if (s->gl) {
        if (!wglMakeCurrent(s->dc, s->gl))
            return false;
        glViewport(0, 0, w, h);
        glClearColor(sky[0], sky[1], sky[2], 1);
        glClear(GL_COLOR_BUFFER_BIT | GL_DEPTH_BUFFER_BIT);
        glMatrixMode(GL_MODELVIEW);
        glLoadIdentity();
        glMatrixMode(GL_PROJECTION);
    } else {
        if (!s->resize(w, h))
            return false;
        D3D11_VIEWPORT v{0, 0, static_cast<float>(w), static_cast<float>(h), 0, 1};
        s->ctx->RSSetViewports(1, &v);
        s->ctx->RSSetState(s->raster.Get());
        s->ctx->OMSetRenderTargets(1, s->target.GetAddressOf(), s->depth.Get());
        s->ctx->ClearRenderTargetView(s->target.Get(), sky);
        s->ctx->ClearDepthStencilView(s->depth.Get(), D3D11_CLEAR_DEPTH, 1, 0);
        s->ctx->IASetInputLayout(s->layout.Get());
        s->ctx->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
        s->ctx->VSSetShader(s->vs.Get(), nullptr, 0);
        s->ctx->PSSetShader(s->ps.Get(), nullptr, 0);
        s->ctx->VSSetConstantBuffers(0, 1, s->constant.GetAddressOf());
    }
    if (s->gl) {
        glDisable(GL_DEPTH_TEST);
        glDepthMask(GL_FALSE);
        glPolygonMode(GL_FRONT_AND_BACK, GL_FILL);
    } else
        s->ctx->OMSetDepthStencilState(s->noDepth.Get(), 0);
    s->guide(editorview::sky(s->theme), editorview::identity, false);
    if (s->gl) {
        glEnable(GL_DEPTH_TEST);
        glDepthMask(GL_TRUE);
        glPolygonMode(GL_FRONT_AND_BACK, s->wire && !s->active && !s->runtimeDraw ? GL_LINE : GL_FILL);
    } else {
        s->ctx->OMSetDepthStencilState(nullptr, 0);
        s->ctx->RSSetState(s->wire && !s->active && !s->runtimeDraw ? s->wireRaster.Get() : s->raster.Get());
    }
    Matrix shadowMatrix = editorview::identity;
    std::array<float, 4> shadowParams{};
    auto drawResource = [&](size_t i, const Matrix &world) {
        const auto &part=s->parts[i]; if(part.vertices.empty())return;
        const auto matrix=editorview::product(vp,world);
        if(s->gl){
            glDepthMask(part.alphaMode==viewportalpha::Mode::Blend?GL_FALSE:GL_TRUE);
            // The Win32 OpenGL 1.1 fallback cannot request an sRGB drawable;
            // keep BLEND opaque there instead of compositing encoded RGB.
            if(part.alphaMode==viewportalpha::Mode::Blend){glDisable(GL_ALPHA_TEST);glDisable(GL_BLEND);glDepthMask(GL_TRUE);}
            else {glDisable(GL_BLEND);if(part.alphaMode==viewportalpha::Mode::Mask){glEnable(GL_ALPHA_TEST);glAlphaFunc(GL_GEQUAL,part.alphaCutoff);}else glDisable(GL_ALPHA_TEST);}
            const GLsizei stride=static_cast<GLsizei>(part.stride()*sizeof(float));
            GLfloat previousGlobalAmbient[4]{};
            if(part.pbr){
                glGetFloatv(GL_LIGHT_MODEL_AMBIENT,previousGlobalAmbient);
                const GLfloat noGlobalAmbient[]={0,0,0,1};
                glLightModelfv(GL_LIGHT_MODEL_AMBIENT,noGlobalAmbient);
                glMatrixMode(GL_PROJECTION);glLoadMatrixf(projection.data());
                glMatrixMode(GL_MODELVIEW);glLoadMatrixf(view.data());
                glEnable(GL_LIGHTING);glEnable(GL_LIGHT0);glEnable(GL_NORMALIZE);glEnable(GL_COLOR_MATERIAL);
                glLightfv(GL_LIGHT0,GL_POSITION,lightDirection.data());
                glMultMatrixf(world.data());
            }else{
                glMatrixMode(GL_PROJECTION);glLoadMatrixf(matrix.data());
                glMatrixMode(GL_MODELVIEW);glLoadIdentity();glDisable(GL_NORMALIZE);
                glDisable(GL_LIGHTING);glDisable(GL_COLOR_MATERIAL);glDisableClientState(GL_NORMAL_ARRAY);
            }
            glVertexPointer(3,GL_FLOAT,stride,part.vertices.data());
            glColorPointer(3,GL_FLOAT,stride,part.vertices.data()+3);
            if(part.pbr){const auto environment=editorview::hemisphereEnvironment(s->theme);const auto ambientColor=editorview::hemisphereColor(environment,0.f);GLfloat ambient[]={ambientColor[0]*.22f,ambientColor[1]*.22f,ambientColor[2]*.22f,1},diffuse[]={1,1,1,1},specular[]={.04f+part.metalness*.96f,.04f+part.metalness*.96f,.04f+part.metalness*.96f,1};glColorMaterial(GL_FRONT_AND_BACK,GL_AMBIENT_AND_DIFFUSE);glLightfv(GL_LIGHT0,GL_AMBIENT,ambient);glLightfv(GL_LIGHT0,GL_DIFFUSE,diffuse);glLightfv(GL_LIGHT0,GL_SPECULAR,diffuse);glMaterialfv(GL_FRONT_AND_BACK,GL_SPECULAR,specular);glMaterialf(GL_FRONT_AND_BACK,GL_SHININESS,std::max(1.f,(1-part.roughness)*(1-part.roughness)*128));glEnableClientState(GL_NORMAL_ARRAY);glNormalPointer(GL_FLOAT,stride,part.vertices.data()+6);}
            if(part.texture){glEnable(GL_TEXTURE_2D);glBindTexture(GL_TEXTURE_2D,s->glTextures[i]);glEnableClientState(GL_TEXTURE_COORD_ARRAY);glTexCoordPointer(2,GL_FLOAT,stride,part.vertices.data()+9);}
            else{glDisable(GL_TEXTURE_2D);glBindTexture(GL_TEXTURE_2D,0);glDisableClientState(GL_TEXTURE_COORD_ARRAY);}
            // This viewport uses Windows OpenGL 1.1 client-side arrays.
            if(part.indices.empty())glDrawArrays(GL_TRIANGLES,0,static_cast<GLsizei>(part.vertices.size()/part.stride()));
            else glDrawElements(GL_TRIANGLES,static_cast<GLsizei>(part.indices.size()),GL_UNSIGNED_INT,part.indices.data());
            if(part.pbr)glLightModelfv(GL_LIGHT_MODEL_AMBIENT,previousGlobalAmbient);
        }else{
            if(part.alphaMode==viewportalpha::Mode::Blend){const FLOAT factor[4]={0,0,0,0};s->ctx->OMSetBlendState(s->alphaBlend.Get(),factor,0xffffffff);s->ctx->OMSetDepthStencilState(s->transparentDepth.Get(),0);}
            else {s->ctx->OMSetBlendState(nullptr,nullptr,0xffffffff);s->ctx->OMSetDepthStencilState(nullptr,0);}
            UINT stride=static_cast<UINT>(part.stride()*sizeof(float)),offset=0;s->ctx->IASetVertexBuffers(0,1,s->buffers[i].GetAddressOf(),&stride,&offset);
            if(part.pbr){const bool textured=bool(part.texture||part.normalTexture||part.metalRoughnessTexture);RuntimePBRConstants constants{};constants.mvp=matrix;constants.model=world;constants.normal=editorview::normalMatrix(world);constants.shadowVP=shadowMatrix;constants.shadowParams=shadowParams;constants.camera={eye[0],eye[1],eye[2],1};constants.light=lightDirection;constants.material={part.roughness,part.metalness,part.texture?1.f:0.f,0};constants.textureFlags={part.normalTexture?1.f:0.f,part.metalRoughnessTexture?1.f:0.f,0,0};constants.alpha={part.alphaMode==viewportalpha::Mode::Opaque?0.f:part.alphaMode==viewportalpha::Mode::Mask?1.f:2.f,part.alphaCutoff,0,0};const auto environment=editorview::hemisphereEnvironment(s->theme);constants.environmentSky={environment.sky[0],environment.sky[1],environment.sky[2],1};constants.environmentGround={environment.ground[0],environment.ground[1],environment.ground[2],1};fillLights(constants.authoredLightCount,constants.authoredLights,renderLights);s->ctx->IASetInputLayout(textured?s->pbrTextureLayout.Get():s->pbrLayout.Get());s->ctx->VSSetShader(textured?s->pbrTextureVS.Get():s->pbrVS.Get(),nullptr,0);s->ctx->PSSetShader(s->pbrPS.Get(),nullptr,0);s->ctx->UpdateSubresource(s->pbrConstant.Get(),0,nullptr,&constants,0,0);s->ctx->VSSetConstantBuffers(0,1,s->pbrConstant.GetAddressOf());s->ctx->PSSetConstantBuffers(0,1,s->pbrConstant.GetAddressOf());ID3D11ShaderResourceView *textures[3]={s->textureViews[i][0].Get(),s->textureViews[i][1].Get(),s->textureViews[i][2].Get()};s->ctx->PSSetShaderResources(0,3,textures);s->ctx->PSSetSamplers(0,1,s->pbrSampler.GetAddressOf());}
            else {RuntimeLegacyConstants constants{};constants.mvp=matrix;constants.model=world;constants.shadowVP=shadowMatrix;constants.shadowParams=shadowParams;constants.camera={eye[0],eye[1],eye[2],1};fillLights(constants.authoredLightCount,constants.authoredLights,renderLights);s->ctx->IASetInputLayout(s->layout.Get());s->ctx->VSSetShader(s->vs.Get(),nullptr,0);s->ctx->PSSetShader(s->ps.Get(),nullptr,0);s->ctx->UpdateSubresource(s->constant.Get(),0,nullptr,&constants,0,0);s->ctx->VSSetConstantBuffers(0,1,s->constant.GetAddressOf());s->ctx->PSSetConstantBuffers(0,1,s->constant.GetAddressOf());}
            if(part.indices.empty()){s->ctx->IASetIndexBuffer(nullptr,DXGI_FORMAT_R32_UINT,0);s->ctx->Draw(static_cast<UINT>(part.vertices.size()/part.stride()),0);}
            else{s->ctx->IASetIndexBuffer(s->indexBuffers[i].Get(),DXGI_FORMAT_R32_UINT,0);s->ctx->DrawIndexed(static_cast<UINT>(part.indices.size()),0,0);}
        }
    };
    struct DrawCall { size_t resource; Matrix world; };
    std::vector<DrawCall> drawCalls;
    std::vector<viewportalpha::SortEntry> drawOrder;
    const auto cameraAxes=gameCamera.axes();
    const auto addDraw=[&](size_t resource,const Matrix &world){
        if(resource>=s->parts.size()||s->parts[resource].vertices.empty())return;
        const size_t index=drawCalls.size();drawCalls.push_back({resource,world});
        const auto mode=s->parts[resource].alphaMode;float depth=0;
        if(mode==viewportalpha::Mode::Blend&&!s->gl){
            editorview::Vec center{};
            if(resource<s->bounds.size())center=s->bounds[resource].center();
            else{
                const auto &vertices=s->parts[resource].vertices;const size_t stride=s->parts[resource].stride();
                std::array<float,3> minimum={vertices[0],vertices[1],vertices[2]},maximum=minimum;
                for(size_t offset=stride;offset+2<vertices.size();offset+=stride)for(size_t axis=0;axis<3;++axis){minimum[axis]=std::min(minimum[axis],vertices[offset+axis]);maximum[axis]=std::max(maximum[axis],vertices[offset+axis]);}
                center={(minimum[0]+maximum[0])*.5f,(minimum[1]+maximum[1])*.5f,(minimum[2]+maximum[2])*.5f};
            }
            const editorview::Vec worldCenter={world[0]*center[0]+world[4]*center[1]+world[8]*center[2]+world[12],world[1]*center[0]+world[5]*center[1]+world[9]*center[2]+world[13],world[2]*center[0]+world[6]*center[1]+world[10]*center[2]+world[14]};
            const editorview::Vec relative={worldCenter[0]-eye[0],worldCenter[1]-eye[1],worldCenter[2]-eye[2]};
            depth=-editorview::dot(relative,cameraAxes.back);
        }
        drawOrder.push_back({index,s->gl&&mode==viewportalpha::Mode::Blend?viewportalpha::Mode::Opaque:mode,depth});
    };
    if(s->runtimeDraw){for(const auto &draw:s->runtimeDraw->draws)addDraw(draw.resource,draw.matrix);}
    else for(size_t i=0;i<s->parts.size();++i){const auto &part=s->parts[i];auto it=s->poses.find(part.id);if(!part.id.empty()&&(it==s->poses.end()||it->second.hidden))continue;addDraw(i,it==s->poses.end()?editorview::identity:model(it->second));}
    viewportalpha::sortDraws(drawOrder);
    if(!s->gl){
        const auto caster=std::find_if(renderLights.begin(),renderLights.end(),[](const auto &light){return light.kind=="directional"&&light.castShadow;});
        if(caster!=renderLights.end()){
            std::vector<editorview::ShadowBounds> casterBounds;
            for(const auto &draw:drawCalls){const auto &part=s->parts[draw.resource];if(part.alphaMode==viewportalpha::Mode::Blend||draw.resource>=s->bounds.size())continue;casterBounds.push_back({s->bounds[draw.resource],draw.world});}
            const auto camera=editorview::fitDirectionalShadowCamera(caster->direction,casterBounds,caster->shadowResolution);
            if(camera.valid){
                if(!s->ensureShadowMap(caster->shadowResolution))return false;
                shadowMatrix=camera.viewProjection;shadowParams={camera.texelWorldSize*1.5f,.0008f,1.f,0};
                ID3D11ShaderResourceView *none=nullptr;s->ctx->PSSetShaderResources(3,1,&none);
                s->ctx->OMSetRenderTargets(0,nullptr,s->shadowDepth.Get());
                D3D11_VIEWPORT shadowViewport{0,0,static_cast<float>(caster->shadowResolution),static_cast<float>(caster->shadowResolution),0,1};
                s->ctx->RSSetViewports(1,&shadowViewport);s->ctx->RSSetState(s->shadowRaster.Get());s->ctx->OMSetDepthStencilState(nullptr,0);
                s->ctx->ClearDepthStencilView(s->shadowDepth.Get(),D3D11_CLEAR_DEPTH,1,0);s->ctx->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
                for(const auto &draw:drawCalls){
                    const auto i=draw.resource;const auto &part=s->parts[i];if(part.vertices.empty()||part.alphaMode==viewportalpha::Mode::Blend)continue;
                    const bool masked=part.alphaMode==viewportalpha::Mode::Mask;
                    RuntimeShadowConstants constants{};constants.vp=shadowMatrix;constants.model=draw.world;constants.alpha={masked?1.f:0.f,part.alphaCutoff,0,0};
                    s->ctx->UpdateSubresource(s->shadowConstant.Get(),0,nullptr,&constants,0,0);s->ctx->VSSetConstantBuffers(0,1,s->shadowConstant.GetAddressOf());s->ctx->PSSetConstantBuffers(0,1,s->shadowConstant.GetAddressOf());
                    s->ctx->IASetInputLayout(masked?s->shadowMaskLayout.Get():s->shadowLayout.Get());s->ctx->VSSetShader(masked?s->shadowMaskVS.Get():s->shadowVS.Get(),nullptr,0);s->ctx->PSSetShader(masked?s->shadowMaskPS.Get():nullptr,nullptr,0);
                    if(masked){auto *base=i<s->textureViews.size()?s->textureViews[i][0].Get():nullptr;s->ctx->PSSetShaderResources(0,1,&base);s->ctx->PSSetSamplers(0,1,s->pbrSampler.GetAddressOf());}
                    UINT stride=static_cast<UINT>(part.stride()*sizeof(float)),offset=0;s->ctx->IASetVertexBuffers(0,1,s->buffers[i].GetAddressOf(),&stride,&offset);
                    if(part.indices.empty()){s->ctx->IASetIndexBuffer(nullptr,DXGI_FORMAT_R32_UINT,0);s->ctx->Draw(static_cast<UINT>(part.vertices.size()/part.stride()),0);}
                    else{s->ctx->IASetIndexBuffer(s->indexBuffers[i].Get(),DXGI_FORMAT_R32_UINT,0);s->ctx->DrawIndexed(static_cast<UINT>(part.indices.size()),0,0);}
                }
                ID3D11ShaderResourceView *clearSlots[4]={};s->ctx->PSSetShaderResources(0,4,clearSlots);
                s->ctx->OMSetRenderTargets(1,s->target.GetAddressOf(),s->depth.Get());D3D11_VIEWPORT mainViewport{0,0,static_cast<float>(w),static_cast<float>(h),0,1};s->ctx->RSSetViewports(1,&mainViewport);
                s->ctx->RSSetState(s->wire&&!s->active&&!s->runtimeDraw?s->wireRaster.Get():s->raster.Get());s->ctx->PSSetShaderResources(3,1,s->shadowView.GetAddressOf());s->ctx->PSSetSamplers(1,1,s->shadowSampler.GetAddressOf());
            }
        }
    }
    for(const auto &entry:drawOrder){const auto &draw=drawCalls[entry.index];drawResource(draw.resource,draw.world);}
    if(s->gl){glDisable(GL_LIGHTING);glDisable(GL_LIGHT0);glDisable(GL_COLOR_MATERIAL);glDisable(GL_NORMALIZE);glDisableClientState(GL_NORMAL_ARRAY);glDisableClientState(GL_TEXTURE_COORD_ARRAY);glDisable(GL_TEXTURE_2D);glBindTexture(GL_TEXTURE_2D,0);glMatrixMode(GL_MODELVIEW);glLoadIdentity();glMatrixMode(GL_PROJECTION);}
    if(s->gl){glDisable(GL_BLEND);glDisable(GL_ALPHA_TEST);glDepthMask(GL_TRUE);}else{s->ctx->OMSetBlendState(nullptr,nullptr,0xffffffff);s->ctx->OMSetDepthStencilState(nullptr,0);}
    if (!s->active && !s->runtimeDraw) {
        auto it = s->poses.find(s->selected);
        if (!s->selected.empty() && it != s->poses.end()) {
            for (size_t i = 0; i < s->parts.size(); ++i)
                if (s->parts[i].id == s->selected) {
                    s->guide(editorview::selectionCorners(s->bounds[i]),
                             editorview::product(vp, model(it->second)), true);
                    break;
                }
        }
        const float dpi=s->dpiScale;
        s->guide(editorview::axesGuide(s->editor, w / dpi, h / dpi), editorview::identity, true);
    }
    if(!s->gl&&s->sampleCount>1){
        s->ctx->OMSetRenderTargets(0,nullptr,nullptr);
        s->ctx->ResolveSubresource(s->backbuffer.Get(),0,s->sceneColor.Get(),0,DXGI_FORMAT_R8G8B8A8_UNORM_SRGB);
        s->ctx->OMSetRenderTargets(1,s->backbufferTarget.GetAddressOf(),nullptr);
    }
    if(runtimeUIEnabled()){
        s->ui->draw();std::optional<bool> sampled;
        if(s->uiProbe){sampled=false;if(auto sample=s->ui->smokeSample()){
            std::array<uint8_t,4> rgba{};bool read=false;
            if(s->gl){GLint alignment=0,row=0,skipRows=0,skipPixels=0;glGetIntegerv(GL_PACK_ALIGNMENT,&alignment);glGetIntegerv(GL_PACK_ROW_LENGTH,&row);glGetIntegerv(GL_PACK_SKIP_ROWS,&skipRows);glGetIntegerv(GL_PACK_SKIP_PIXELS,&skipPixels);
                glPixelStorei(GL_PACK_ALIGNMENT,1);glPixelStorei(GL_PACK_ROW_LENGTH,0);glPixelStorei(GL_PACK_SKIP_ROWS,0);glPixelStorei(GL_PACK_SKIP_PIXELS,0);
                glReadPixels(sample->x,h-1-sample->y,1,1,GL_RGBA,GL_UNSIGNED_BYTE,rgba.data());read=glGetError()==GL_NO_ERROR;
                glPixelStorei(GL_PACK_ALIGNMENT,alignment);glPixelStorei(GL_PACK_ROW_LENGTH,row);glPixelStorei(GL_PACK_SKIP_ROWS,skipRows);glPixelStorei(GL_PACK_SKIP_PIXELS,skipPixels);
                const bool restored=glGetError()==GL_NO_ERROR;read=read&&restored;uiReadValid=uiReadValid&&read;
            }else read=s->uiPixel(*sample,rgba);
            sampled=read&&gameuismoke::matches(*sample,rgba);
        }}
        s->ui->sealDraw(sampled);
    }
    if (s->gl) {
        if (centerPixel) {
            glPixelStorei(GL_PACK_ALIGNMENT, 1);
            glReadPixels(w / 2, h / 2, 1, 1, GL_RGB, GL_UNSIGNED_BYTE, centerPixel->data());
        }
        // Driver errors must reach the same failure/stop path as a lost D3D
        // device; successful presentation alone does not validate the draw.
        const bool drawOK=glGetError()==GL_NO_ERROR&&uiReadValid;
        const bool ok=SwapBuffers(s->dc)&&drawOK;if(runtimeUIEnabled())s->ui->presented({ok,ok});return ok;
    }
    if (centerPixel && !s->pixel(*centerPixel))
        return false;
    const auto result=gameui::d3dPresentation(s->swap->Present(0, 0));if(runtimeUIEnabled())s->ui->presented(result);return result.succeeded;
  }catch(const std::exception &){if(s->ui)s->ui->presented({false,false});return false;}
}
