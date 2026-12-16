#import "Viewport.h"
#import "RuntimeRender.h"
#import "GameUIRuntime.h"
#import "GameUIRenderPass.h"
#import "GameUIRaster.h"
#import "GraphicsRecovery.h"
#import <MetalKit/MetalKit.h>
#import <OpenGL/gl3.h>
#import <simd/simd.h>
#include <array>
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <set>
#include <unordered_map>
#include "../shared/viewport_guides.hpp"
#include "../shared/viewport_alpha.hpp"
#include "../shared/game_ui_smoke.hpp"
#include "../shared/game_ui_paint.hpp"
#include "../shared/interaction_key.hpp"
#include "../shared/player_graphics_quality.hpp"
#include "../shared/directional_shadow.hpp"
#include "../shared/runtime_catalog.hpp"

static NSString *interactionBinding(NSString *value) {
    NSString *candidate = value.length ? value : @"KeyE";
    const char *code = candidate.UTF8String;
    return code && interactionkey::valid(code) ? candidate : @"KeyE";
}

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
struct alignas(16) Uniform {
    Mat mvp; float selected,pbr,roughness,metalness;
    float hasTexture,hasNormalMap,hasMetalRoughnessMap,padding;
    Mat model,normal,shadowMatrix;
    float camera[4],light[4],alpha[4],shadowParams[4],authoredLightCount[4],environmentSky[4],environmentGround[4],authoredLights[8][16];
};
static_assert(sizeof(Uniform)==912,"Metal constant buffer layout must match U");
static void fillAuthoredLights(Uniform &u,const std::vector<runtimecatalog::ResolvedLight> &lights){
    u.authoredLightCount[0]=static_cast<float>(std::min<size_t>(lights.size(),8));
    for(size_t i=0;i<std::min<size_t>(lights.size(),8);++i){const auto &light=lights[i];float *slot=u.authoredLights[i];
        const float kind=light.kind=="directional"?0.f:light.kind=="point"?1.f:2.f;
        const auto &origin=kind<.5f?light.direction:light.position;
        slot[0]=origin[0];slot[1]=origin[1];slot[2]=origin[2];slot[3]=kind;
        slot[4]=light.color[0];slot[5]=light.color[1];slot[6]=light.color[2];slot[7]=light.intensity;
        slot[8]=light.distance;slot[9]=light.angle;slot[10]=light.penumbra;slot[11]=light.decay;
        slot[12]=light.direction[0];slot[13]=light.direction[1];slot[14]=light.direction[2];slot[15]=light.castShadow?1.f:0.f;
    }
}
static std::array<float,3> lightVector(NSArray *values){std::array<float,3> result{};if(values.count==3)for(size_t i=0;i<3;++i)result[i]=[values[i] floatValue];return result;}
static runtimecatalog::ResolvedLight resolvedLightDictionary(NSDictionary *entry){
    runtimecatalog::ResolvedLight light;light.objectId=[entry[@"objectId"] UTF8String]?:"";light.kind=[entry[@"kind"] UTF8String]?:"";
    light.position=lightVector(entry[@"position"]);light.direction=lightVector(entry[@"direction"]);light.color=lightVector(entry[@"color"]);
    light.intensity=[entry[@"intensity"] floatValue];light.distance=[entry[@"distance"] floatValue];light.angle=[entry[@"angle"] floatValue];light.penumbra=[entry[@"penumbra"] floatValue];light.decay=[entry[@"decay"] floatValue];light.castShadow=[entry[@"castShadow"] boolValue];light.shadowResolution=[entry[@"shadowResolution"] intValue];return light;
}
static NSString *metalShader = @R"shader(
#include <metal_stdlib>
using namespace metal;
struct U {float4x4 mvp;float selected;float pbr;float roughness;float metalness;float hasTexture;float hasNormalMap;float hasMetalRoughnessMap;float padding;float4x4 model;float4x4 normal;float4x4 shadowMatrix;float4 camera;float4 light;float4 alpha;float4 shadowParams;float4 authoredLightCount;float4 environmentSky;float4 environmentGround;float4 authoredLights[32];};
struct Out {float4 p [[position]];float3 c;float3 n;float3 world;float2 uv;};
struct ShadowOut {float4 p [[position]];float2 uv;};
vertex Out vs(const device float* mesh [[buffer(0)]], constant U& u [[buffer(1)]], uint i [[vertex_id]]) {
  uint stride=u.pbr>0.5?((u.hasTexture+u.hasNormalMap+u.hasMetalRoughnessMap)>0.5?11:9):6;float3 p=float3(mesh[i*stride],mesh[i*stride+1],mesh[i*stride+2]);
  Out o;o.p=u.mvp*float4(p,1.0);o.p.z=(o.p.z+o.p.w)*0.5;
  o.c=mix(float3(mesh[i*stride+3],mesh[i*stride+4],mesh[i*stride+5]),float3(1.0,0.83,0.42),u.selected*0.26);
  o.n=u.pbr>0.5?normalize((u.normal*float4(mesh[i*stride+6],mesh[i*stride+7],mesh[i*stride+8],0)).xyz):float3(0,1,0);
  o.world=(u.model*float4(p,1)).xyz;o.uv=(u.hasTexture+u.hasNormalMap+u.hasMetalRoughnessMap)>0.5?float2(mesh[i*stride+9],mesh[i*stride+10]):float2(0);return o;
}
float3 srgbToLinear(float3 c){c=max(c,0.0);float3 low=c/12.92,high=pow((c+0.055)/1.055,float3(2.4));return mix(low,high,step(float3(0.04045),c));}
float spotFalloff(float cone,float angle,float penumbra){float outer=cos(angle),inner=cos(angle*(1.0-penumbra));if(inner<=outer)return step(outer,cone);float t=clamp((cone-outer)/(inner-outer),0.0,1.0);return t*t*(3.0-2.0*t);}
float shadowVisibility(float3 world,float3 N,float3 L,float caster,constant U& u,depth2d<float> shadowMap,sampler shadowSampler){if(caster<0.5||u.shadowParams.z<0.5)return 1.0;float3 biased=world+N*(u.shadowParams.x*(1.0-clamp(dot(N,L),0.0,1.0)));float4 clip=u.shadowMatrix*float4(biased,1.0);float3 ndc=clip.xyz/clip.w;float2 uv=float2(ndc.x*0.5+0.5,0.5-ndc.y*0.5);float depth=ndc.z*0.5+0.5;if(any(uv<=0.0)||any(uv>=1.0)||ndc.z<=-1.0||ndc.z>=1.0)return 1.0;return shadowMap.sample_compare(shadowSampler,uv,depth-u.shadowParams.y);}
float3 authoredDirect(float3 base,float3 N,float3 world,constant U& u,depth2d<float> shadowMap,sampler shadowSampler){float3 sum=float3(0);for(uint i=0;i<uint(u.authoredLightCount.x);++i){float4 source=u.authoredLights[i*4],colorIntensity=u.authoredLights[i*4+1],shape=u.authoredLights[i*4+2],forward=u.authoredLights[i*4+3];float kind=source.w;float3 L;float attenuation=1;float3 delta=source.xyz-world;float distanceToLight=length(delta);if(kind<0.5)L=normalize(-forward.xyz);else{L=delta/max(distanceToLight,0.001);if(shape.x>0.0){float edge=max(1.0-pow(distanceToLight/shape.x,4.0),0.0);attenuation*=edge*edge;}if(shape.w>0.0)attenuation/=max(pow(max(distanceToLight,0.01),shape.w),0.01);if(kind>1.5){float cone=dot(normalize(world-source.xyz),normalize(forward.xyz));attenuation*=spotFalloff(cone,shape.y,shape.z);}}sum+=base*colorIntensity.rgb*(colorIntensity.w*max(dot(N,L),0.0)*attenuation*shadowVisibility(world,N,L,forward.w,u,shadowMap,shadowSampler));}return sum;}
float3 authoredPBRDirect(float3 base,float3 N,float3 world,float3 V,float rough,float metal,constant U& u,depth2d<float> shadowMap,sampler shadowSampler){const float PI=3.14159265;float3 sum=float3(0);for(uint i=0;i<uint(u.authoredLightCount.x);++i){float4 source=u.authoredLights[i*4],ci=u.authoredLights[i*4+1],shape=u.authoredLights[i*4+2],forward=u.authoredLights[i*4+3];float3 delta=source.xyz-world;float d=length(delta),attenuation=1;float3 L;if(source.w<0.5)L=normalize(-forward.xyz);else{L=delta/max(d,0.001);if(shape.x>0.0){float edge=max(1.0-pow(d/shape.x,4.0),0.0);attenuation*=edge*edge;}if(shape.w>0.0)attenuation/=max(pow(max(d,0.01),shape.w),0.01);if(source.w>1.5)attenuation*=spotFalloff(dot(normalize(world-source.xyz),normalize(forward.xyz)),shape.y,shape.z);}float nl=max(0.0,dot(N,L));if(nl<=0.0)continue;float nv=max(0.001,dot(N,V)),nh=max(0.0,dot(N,normalize(L+V))),vh=max(0.0,dot(normalize(L+V),V)),r=max(0.045,rough),m=clamp(metal,0.0,1.0),a=r*r,a2=a*a;float D=a2/(PI*pow(max(0.001,nh*nh*(a2-1.0)+1.0),2.0)),k=pow(r+1.0,2.0)/8.0,G=(nv/(nv*(1.0-k)+k))*(nl/(nl*(1.0-k)+k));float3 f0=mix(float3(0.04),base,m),F=f0+(1.0-f0)*pow(1.0-vh,5.0),spec=D*G*F/max(0.001,4.0*nv*nl),diffuse=(1.0-F)*(1.0-m)*base/PI;sum+=(diffuse+spec)*ci.rgb*(ci.w*nl*attenuation*shadowVisibility(world,N,L,forward.w,u,shadowMap,shadowSampler));}return sum;}
vertex ShadowOut shadowVS(const device float* mesh [[buffer(0)]],constant U& u [[buffer(1)]],uint i [[vertex_id]]){uint stride=u.pbr>0.5?((u.hasTexture+u.hasNormalMap+u.hasMetalRoughnessMap)>0.5?11:9):6;float3 p=float3(mesh[i*stride],mesh[i*stride+1],mesh[i*stride+2]);ShadowOut o;o.p=u.shadowMatrix*float4(p,1.0);o.p.z=(o.p.z+o.p.w)*0.5;o.uv=(u.hasTexture+u.hasNormalMap+u.hasMetalRoughnessMap)>0.5?float2(mesh[i*stride+9],mesh[i*stride+10]):float2(0);return o;}
fragment void shadowMaskFS(ShadowOut v [[stage_in]],constant U& u [[buffer(1)]],texture2d<float> baseColorMap [[texture(0)]],sampler materialSampler [[sampler(0)]]){if(baseColorMap.sample(materialSampler,v.uv).a<u.alpha.y)discard_fragment();}
fragment float4 fs(Out v [[stage_in]],constant U& u [[buffer(1)]],texture2d<float> baseColorMap [[texture(0)]],texture2d<float> normalMap [[texture(1)]],texture2d<float> metalRoughnessMap [[texture(2)]],sampler materialSampler [[sampler(0)]],depth2d<float> shadowMap [[texture(3)]],sampler shadowSampler [[sampler(1)]]) {
  if(u.pbr<0.5&&u.authoredLightCount.x<0.5)return float4(srgbToLinear(v.c),1);
  float4 baseSample=u.hasTexture>0.5?baseColorMap.sample(materialSampler,v.uv):float4(1.0);
  float3 base=v.c*baseSample.rgb;float alphaValue=u.hasTexture>0.5?baseSample.a:1.0;
  if(u.alpha.x>0.5&&u.alpha.x<1.5&&alphaValue<u.alpha.y)discard_fragment();
  float rough=u.roughness,metal=u.metalness;
  if(u.hasMetalRoughnessMap>0.5){float3 packed=metalRoughnessMap.sample(materialSampler,v.uv).rgb;rough*=packed.g;metal*=packed.b;}
  float3 N=u.pbr>0.5?normalize(v.n):normalize(cross(dfdx(v.world),dfdy(v.world)));float3 viewDirection=normalize(u.camera.xyz-v.world);if(dot(N,viewDirection)<0.0)N=-N;
  if(u.hasNormalMap>0.5){float2 du=dfdx(v.uv),dv=dfdy(v.uv);float det=du.x*dv.y-du.y*dv.x;if(abs(det)>1e-8){float3 dx=dfdx(v.world),dy=dfdy(v.world),tangentRaw=(dx*dv.y-dy*du.y)/det;tangentRaw-=N*dot(N,tangentRaw);float tangentLength=dot(tangentRaw,tangentRaw);if(tangentLength>1e-12){float3 t=tangentRaw*rsqrt(tangentLength),b=normalize(cross(N,t))*(det<0?-1.0:1.0),map=normalMap.sample(materialSampler,v.uv).xyz*2.0-1.0;N=normalize(t*map.x+b*map.y+N*map.z);}}}
  const float PI=3.14159265;float3 L=normalize(u.light.xyz),V=normalize(u.camera.xyz-v.world),H=normalize(L+V);
  float nl=max(0.0,dot(N,L)),nv=max(0.001,dot(N,V)),nh=max(0.0,dot(N,H)),vh=max(0.0,dot(H,V));float r=max(0.045,rough),m=clamp(metal,0.0,1.0),a=r*r,a2=a*a;
  float D=a2/(PI*pow(max(0.001,nh*nh*(a2-1.0)+1.0),2.0)),k=pow(r+1.0,2.0)/8.0,G=(nv/(nv*(1.0-k)+k))*(nl/(nl*(1.0-k)+k));
  float3 f0=mix(float3(0.04),base,m),F=f0+(1.0-f0)*pow(1.0-vh,5.0),spec=D*G*F/max(0.001,4.0*nv*nl),diffuse=(1.0-F)*(1.0-m)*base/PI;
  float3 environment=mix(u.environmentGround.rgb,u.environmentSky.rgb,clamp(N.y*0.5+0.5,0.0,1.0));float3 environmentFresnel=f0+(1.0-f0)*pow(1.0-nv,5.0);float3 reflectionDirection=reflect(-viewDirection,N);float3 reflectedEnvironment=mix(u.environmentGround.rgb,u.environmentSky.rgb,clamp(reflectionDirection.y*0.5+0.5,0.0,1.0));float reflectionBlur=clamp(r*r,0.0,1.0);float3 environmentAverage=(u.environmentGround.rgb+u.environmentSky.rgb)*0.5;reflectedEnvironment=mix(reflectedEnvironment,environmentAverage,reflectionBlur);float3 environmentSpecular=reflectedEnvironment*environmentFresnel*0.28;float3 diffuseEnvironment=base*(1.0-m)*(1.0-environmentFresnel)*environment*0.22;float3 ambient=u.pbr>0.5?diffuseEnvironment+environmentSpecular:base*0.16;
  float3 color=u.authoredLightCount.x>0.5?ambient+(u.pbr>0.5?authoredPBRDirect(base,N,v.world,viewDirection,r,m,u,shadowMap,shadowSampler):authoredDirect(base,N,v.world,u,shadowMap,shadowSampler)):ambient+(diffuse+spec)*nl*2.4;color=color/(1.0+color);return float4(color,u.alpha.x>1.5?alphaValue:1.0);
}
)shader";
static const char *glVertex = R"(#version 150
in vec3 pos;in vec3 color;in vec3 normal;in vec2 texcoord;uniform mat4 mvp;uniform mat4 model;uniform mat4 normalMatrix;uniform float selected;uniform float pbr;uniform float roughness;uniform float metalness;uniform vec3 cameraPosition;uniform vec3 lightDirection;out vec3 pigment;out vec3 worldNormal;out vec3 worldPosition;out vec2 uv;
void main(){gl_Position=mvp*vec4(pos,1.0);pigment=mix(color,vec3(1.0,0.83,0.42),selected*0.26);worldNormal=pbr>0.5?normalize((normalMatrix*vec4(normal,0)).xyz):vec3(0,1,0);worldPosition=(model*vec4(pos,1)).xyz;uv=texcoord;})";
static const char *glFragment = R"(#version 150
in vec3 pigment;in vec3 worldNormal;in vec3 worldPosition;in vec2 uv;uniform float pbr;uniform float roughness;uniform float metalness;uniform float hasBaseColorTexture;uniform float hasNormalMap;uniform float hasMetalRoughnessMap;uniform float alphaMode;uniform float alphaCutoff;uniform sampler2D baseColorMap;uniform sampler2D normalMap;uniform sampler2D metalRoughnessMap;uniform vec3 cameraPosition;uniform vec3 lightDirection;uniform vec3 environmentSky;uniform vec3 environmentGround;uniform float authoredLightCount;uniform vec4 authoredLights[32];uniform mat4 shadowMatrix;uniform vec4 shadowParams;uniform sampler2DShadow shadowMap;out vec4 fragColor;
vec3 srgbToLinear(vec3 c){c=max(c,vec3(0));return mix(c/12.92,pow((c+0.055)/1.055,vec3(2.4)),step(vec3(0.04045),c));}
float spotFalloff(float cone,float angle,float penumbra){float outer=cos(angle),inner=cos(angle*(1.0-penumbra));if(inner<=outer)return step(outer,cone);float t=clamp((cone-outer)/(inner-outer),0.0,1.0);return t*t*(3.0-2.0*t);}
float shadowVisibility(vec3 world,vec3 N,vec3 L,float caster){if(caster<.5||shadowParams.z<.5)return 1.0;vec3 biased=world+N*(shadowParams.x*(1.0-clamp(dot(N,L),0.0,1.0)));vec4 clip=shadowMatrix*vec4(biased,1);vec3 ndc=clip.xyz/clip.w;vec2 uv=vec2(ndc.x*.5+.5,.5-ndc.y*.5);if(any(lessThanEqual(uv,vec2(0)))||any(greaterThanEqual(uv,vec2(1)))||ndc.z<=-1||ndc.z>=1)return 1.0;return texture(shadowMap,vec3(uv,ndc.z*.5+.5-shadowParams.y));}
vec3 mappedNormal(vec3 n){vec2 du=dFdx(uv),dv=dFdy(uv);float det=du.x*dv.y-du.y*dv.x;if(abs(det)<1e-8)return n;vec3 dx=dFdx(worldPosition),dy=dFdy(worldPosition),tangentRaw=(dx*dv.y-dy*du.y)/det;tangentRaw-=n*dot(n,tangentRaw);float tangentLength=dot(tangentRaw,tangentRaw);if(tangentLength<1e-12)return n;vec3 t=tangentRaw*inversesqrt(tangentLength),b=normalize(cross(n,t))*(det<0?-1.0:1.0),m=texture(normalMap,uv).xyz*2.0-1.0;return normalize(t*m.x+b*m.y+n*m.z);}
vec3 authoredDirect(vec3 base,vec3 N,vec3 world){vec3 sum=vec3(0);for(int i=0;i<8;i++){if(float(i)>=authoredLightCount)break;vec4 source=authoredLights[i*4],colorIntensity=authoredLights[i*4+1],shape=authoredLights[i*4+2],forward=authoredLights[i*4+3];vec3 delta=source.xyz-world;float distanceToLight=length(delta),attenuation=1;vec3 L;if(source.w<.5)L=normalize(-forward.xyz);else{L=delta/max(distanceToLight,.001);if(shape.x>0){float edge=max(1-pow(distanceToLight/shape.x,4),0);attenuation*=edge*edge;}if(shape.w>0)attenuation/=max(pow(max(distanceToLight,.01),shape.w),.01);if(source.w>1.5)attenuation*=spotFalloff(dot(normalize(world-source.xyz),normalize(forward.xyz)),shape.y,shape.z);}sum+=base*colorIntensity.rgb*(colorIntensity.a*max(dot(N,L),0)*attenuation*shadowVisibility(world,N,L,forward.w));}return sum;}
vec3 authoredPBRDirect(vec3 base,vec3 N,vec3 world,vec3 V,float rough,float metal){const float PI=3.14159265;vec3 sum=vec3(0);for(int i=0;i<8;i++){if(float(i)>=authoredLightCount)break;vec4 source=authoredLights[i*4],ci=authoredLights[i*4+1],shape=authoredLights[i*4+2],forward=authoredLights[i*4+3];vec3 delta=source.xyz-world;float d=length(delta),attenuation=1;vec3 L;if(source.w<.5)L=normalize(-forward.xyz);else{L=delta/max(d,.001);if(shape.x>0){float edge=max(1-pow(d/shape.x,4),0);attenuation*=edge*edge;}if(shape.w>0)attenuation/=max(pow(max(d,.01),shape.w),.01);if(source.w>1.5)attenuation*=spotFalloff(dot(normalize(world-source.xyz),normalize(forward.xyz)),shape.y,shape.z);}float nl=max(0,dot(N,L));if(nl<=0)continue;vec3 H=normalize(L+V);float nv=max(.001,dot(N,V)),nh=max(0,dot(N,H)),vh=max(0,dot(H,V)),r=max(.045,rough),m=clamp(metal,0,1),a=r*r,a2=a*a;float D=a2/(PI*pow(max(.001,nh*nh*(a2-1)+1),2)),k=pow(r+1,2)/8,G=(nv/(nv*(1-k)+k))*(nl/(nl*(1-k)+k));vec3 f0=mix(vec3(.04),base,m),F=f0+(1-f0)*pow(1-vh,5),spec=D*G*F/max(.001,4*nv*nl),diffuse=(1-F)*(1-m)*base/PI;sum+=(diffuse+spec)*ci.rgb*(ci.a*nl*attenuation*shadowVisibility(world,N,L,forward.w));}return sum;}
void main(){if(pbr<0.5&&authoredLightCount<.5){fragColor=vec4(srgbToLinear(pigment),1);return;}vec4 baseSample=hasBaseColorTexture>0.5?texture(baseColorMap,uv):vec4(1);vec3 base=pigment*baseSample.rgb;float alphaValue=hasBaseColorTexture>0.5?baseSample.a:1.0;if(alphaMode>0.5&&alphaMode<1.5&&alphaValue<alphaCutoff)discard;float rough=roughness,metal=metalness;if(hasMetalRoughnessMap>0.5){vec3 packed=texture(metalRoughnessMap,uv).rgb;rough*=packed.g;metal*=packed.b;}vec3 V=normalize(cameraPosition-worldPosition),N=pbr>0.5?normalize(worldNormal):normalize(cross(dFdx(worldPosition),dFdy(worldPosition)));if(dot(N,V)<0)N=-N;if(pbr>0.5&&hasNormalMap>0.5)N=mappedNormal(N);const float PI=3.14159265;vec3 L=normalize(lightDirection),H=normalize(L+V);float nl=max(0,dot(N,L)),nv=max(.001,dot(N,V)),nh=max(0,dot(N,H)),vh=max(0,dot(H,V)),r=max(.045,rough),m=clamp(metal,0,1),a=r*r,a2=a*a;float D=a2/(PI*pow(max(.001,nh*nh*(a2-1)+1),2)),k=pow(r+1,2)/8,G=(nv/(nv*(1-k)+k))*(nl/(nl*(1-k)+k));vec3 f0=mix(vec3(.04),base,m),F=f0+(1-f0)*pow(1-vh,5),spec=D*G*F/max(.001,4*nv*nl),diffuse=(1-F)*(1-m)*base/PI,environment=mix(environmentGround,environmentSky,clamp(N.y*.5+.5,0,1)),environmentFresnel=f0+(1-f0)*pow(1-nv,5);vec3 reflectionDirection=reflect(-V,N),reflectedEnvironment=mix(environmentGround,environmentSky,clamp(reflectionDirection.y*.5+.5,0,1));float reflectionBlur=clamp(r*r,0,1);reflectedEnvironment=mix(reflectedEnvironment,(environmentGround+environmentSky)*.5,reflectionBlur);vec3 environmentSpecular=reflectedEnvironment*environmentFresnel*.28,ambient=pbr>.5?base*(1-m)*(1-environmentFresnel)*environment*.22+environmentSpecular:base*.16,c=authoredLightCount>.5?ambient+(pbr>.5?authoredPBRDirect(base,N,worldPosition,V,r,m):authoredDirect(base,N,worldPosition)):ambient+(diffuse+spec)*nl*2.4;c=c/(1+c);fragColor=vec4(c,alphaMode>1.5?alphaValue:1.0);})";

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
@property(nonatomic, strong) NSData *indexBytes;
@property(nonatomic, strong) NSData *baseColorPNG;
@property(nonatomic, strong) NSData *normalPNG;
@property(nonatomic, strong) NSData *metalRoughnessPNG;
@property(nonatomic, copy) NSString *key;
@property(nonatomic, copy) NSString *baseColorTextureID;
@property(nonatomic, copy) NSString *baseColorUVOrigin;
@property(nonatomic, copy) NSString *normalTextureID;
@property(nonatomic, copy) NSString *metalRoughnessTextureID;
@property(nonatomic, copy) NSString *normalUVOrigin;
@property(nonatomic, copy) NSString *metalRoughnessUVOrigin;
@property(nonatomic) uint32_t baseColorWidth;
@property(nonatomic) uint32_t baseColorHeight;
@property(nonatomic) uint32_t normalWidth;
@property(nonatomic) uint32_t normalHeight;
@property(nonatomic) uint32_t metalRoughnessWidth;
@property(nonatomic) uint32_t metalRoughnessHeight;
@property(nonatomic, strong) id<MTLBuffer> metal;
@property(nonatomic, strong) id<MTLBuffer> metalIndices;
@property(nonatomic, strong) id<MTLTexture> metalTexture;
@property(nonatomic, strong) id<MTLTexture> normalMetalTexture;
@property(nonatomic, strong) id<MTLTexture> metalRoughnessMetalTexture;
@property(nonatomic) GLuint gl;
@property(nonatomic) GLuint glIndices;
@property(nonatomic) GLuint glTexture;
@property(nonatomic) GLuint glNormalTexture;
@property(nonatomic) GLuint glMetalRoughnessTexture;
@property(nonatomic) NSInteger count;
@property(nonatomic) NSInteger indexCount;
@property(nonatomic) BOOL pbr;
@property(nonatomic) float roughness;
@property(nonatomic) float metalness;
@property(nonatomic) NSInteger alphaMode;
@property(nonatomic) float alphaCutoff;
@end
@implementation DrawPart
@end

// This completion owns its pass/context independently of the NSView. Closing a
// window cannot refund textures still used by a submitted combined frame.
struct VRUIFence {
    VRGameUIRenderPass *__strong pass;
    CGLContextObj context;
    GLsync fence;
    uint64_t serial,generation;
    double deadline;
    void (^done)(BOOL,NSString *);
    ~VRUIFence(){CGLReleaseContext(context);}
};
static void pollUIFence(std::shared_ptr<VRUIFence> ticket) {
    CGLContextObj previous=CGLGetCurrentContext();if(previous)CGLRetainContext(previous);
    BOOL known=NO,failed=CGLSetCurrentContext(ticket->context)!=kCGLNoError;
    GLenum state=failed?GL_WAIT_FAILED:glClientWaitSync(ticket->fence,0,0);
    if(state==GL_ALREADY_SIGNALED||state==GL_CONDITION_SATISFIED){glDeleteSync(ticket->fence);ticket->fence=nullptr;known=glGetError()==GL_NO_ERROR;failed=!known;}
    else if(state==GL_WAIT_FAILED||NSProcessInfo.processInfo.systemUptime>=ticket->deadline)failed=YES;
    if(CGLSetCurrentContext(previous)!=kCGLNoError){failed=YES;known=NO;}if(previous)CGLReleaseContext(previous);
    if(!known&&!failed){dispatch_after(dispatch_time(DISPATCH_TIME_NOW,16*NSEC_PER_MSEC),dispatch_get_main_queue(),^{pollUIFence(ticket);});return;}
    NSString *error=nil;
    // completedThrough performs GL deletion in the borrowed context as well.
    previous=CGLGetCurrentContext();if(previous)CGLRetainContext(previous);
    if(CGLSetCurrentContext(ticket->context)!=kCGLNoError)known=NO;
    BOOL ok=known&&ticket->pass.lastSubmittedSerial>ticket->serial ? YES : [ticket->pass completedThrough:ticket->serial generation:ticket->generation known:known error:&error];
    if(CGLSetCurrentContext(previous)!=kCGLNoError){gameuibudget::processLedger().poison();ok=NO;error=@"OpenGL UI context 복원 실패";}if(previous)CGLReleaseContext(previous);
    if(ticket->done)ticket->done(ok,error?:(!known?@"OpenGL UI 완료를 확인하지 못했습니다.":nil));
}
static void waitUIFence(VRGameUIRenderPass *pass,CGLContextObj context,GLsync fence,uint64_t serial,uint64_t generation,void (^done)(BOOL,NSString *)) {
    if(!fence){NSString *error=nil;[pass completedThrough:serial generation:generation known:NO error:&error];if(done)done(NO,error);return;}
    auto value=std::make_shared<VRUIFence>();value->pass=pass;value->context=CGLRetainContext(context);value->fence=fence;value->serial=serial;value->generation=generation;value->deadline=NSProcessInfo.processInfo.systemUptime+9;value->done=[done copy];
    dispatch_async(dispatch_get_main_queue(),^{pollUIFence(value);});
}

@interface VRViewport () <MTKViewDelegate>
- (NSArray *)uploadParts:(NSArray *)parts error:(NSString **)error;
- (void)releaseParts:(NSArray *)parts;
- (void)afterRetiredResources:(void (^)(BOOL, NSString *))ready;
- (void)retireCurrentResources;
- (void)checkRetirement;
- (void)reportRuntimeGPUFailure:(NSString *)message;
- (void)markGPUFailure:(NSString *)message;
@end
@implementation VRViewport {
    MTKView *_metal;
    GLCanvas *_gl;
    id<MTLRenderPipelineState> _pipeline;
    id<MTLRenderPipelineState> _blendPipeline;
    id<MTLRenderPipelineState> _shadowPipeline,_shadowMaskPipeline;
    id<MTLDepthStencilState> _depth;
    id<MTLDepthStencilState> _blendDepth;
    id<MTLDepthStencilState> _shadowDepth;
    id<MTLTexture> _shadowTexture;
    id<MTLSamplerState> _shadowSampler;
    id<MTLCommandQueue> _queue;
    id<MTLTexture> _whiteBaseColorTexture;
    GLuint _program, _vao, _guideBuffer,_glShadowProgram,_glShadowFBO,_glShadowTexture;
    GLint _glShadowResolution;
    GLint _mvp, _tint, _modelUniform, _normalUniform, _pbrUniform, _roughnessUniform, _metalnessUniform, _cameraUniform, _lightUniform,_environmentSkyUniform,_environmentGroundUniform,_authoredLightCountUniform,_authoredLightsUniform;
    GLint _hasBaseColorTextureUniform, _baseColorTextureUniform, _hasNormalMapUniform, _normalMapUniform, _hasMetalRoughnessMapUniform, _metalRoughnessMapUniform;
    GLint _alphaModeUniform, _alphaCutoffUniform;
    GLint _shadowMatrixUniform,_shadowParamsUniform,_shadowMapUniform;
    id<MTLSamplerState> _materialSampler;
    NSString *_backend, *_selected, *_actor;
    NSDictionary *_scene, *_objects, *_poses, *_transforms;
    NSSet *_hidden;
    NSArray<DrawPart *> *_draws;
    NSArray *_parts;
    VRRuntimeRender *_runtime;
    VRGameUIRuntime *_ui;
    VRGameUIRenderPass *_uiPass;
    std::shared_ptr<VRGameUIPrepared> _uiReady;
    gameuiruntime::FramePtr _uiReadyFrame,_uiFrame;
    std::optional<gameuismoke::Sample> _uiSmokeSample;
    gameuibudget::Owner _uiOwner;
    uint64_t _uiSerial,_uiFlight;
    BOOL _uiDrawBlocked,_uiInstallRetry,_uiSuspendedInput;
    NSTimeInterval _uiInstallDeadline;

    id<MTLCommandBuffer> _lastGPUCommand, _retiredGPUCommand;
    id<MTLCommandBuffer> _observedMetalCommand;
    GLsync _lastGLFence, _retiredGLFence;
    BOOL _unfencedGLFailure;
    NSTimer *_retirementTimer;
    NSTimeInterval _retirementDeadline;
    NSString *_retirementError;
    NSString *_recoveryBackend;
    NSDictionary *_reportedFailureToken;
    BOOL _failureNotified;
    void (^_retirementReady)(BOOL, NSString *);
    NSUInteger _backendGeneration;
    uint32_t _requestedGraphicsQuality,_actualSampleCount;
    NSMutableSet *_keys;
    int _jumps, _interactions;
    BOOL _playing, _dragged;
    NSPoint _mouse;
    editorview::Camera _editCamera;
    NSString *_projectionMode;
    BOOL _wireframeEnabled;
    std::vector<runtimecatalog::AuthoredLight> _authoredLights;
}
- (instancetype)initWithFrame:(NSRect)frame {
    if ((self = [super initWithFrame:frame])) {
        _keys = [NSMutableSet set];
        _projectionMode = @"perspective";
        __weak VRViewport *weak = self;
        _runtime = [[VRRuntimeRender alloc]
            initWithUpload:^id(NSArray *parts, NSString **error) { return [weak uploadParts:parts error:error]; }
            release:^(id parts) { [weak releaseParts:parts]; }
            wait:^(void (^ready)(BOOL, NSString *)) { [weak afterRetiredResources:ready]; }
            publish:^{ [weak retireCurrentResources]; }];
        _ui=[VRGameUIRuntime new];
        _ui.send=^(NSDictionary *packet){VRViewport *view=weak;if(view.runtimeUISend)view.runtimeUISend(packet);};
        _ui.failed=^(NSString *message){[weak reportRuntimeGPUFailure:message];};
        _ui.prepared=^(gameuiruntime::FramePtr frame,std::shared_ptr<VRGameUIPrepared> bundle){
            VRViewport *view=weak;if(!view)return;view->_uiReady=bundle;view->_uiReadyFrame=frame;[view installRuntimeUI];
        };
        [self resetCamera];
    }
    return self;
}
- (NSString *)backend {
    return _backend;
}
- (void)setRequestedGraphicsQuality:(NSUInteger)quality {
    if(!_backend)_requestedGraphicsQuality=vrPlayerGraphicsQualityValid((uint32_t)quality)?(uint32_t)quality:VRPlayerGraphicsQualityStandard;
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
    if (_lastGLFence && _lastGLFence != _retiredGLFence) glDeleteSync(_lastGLFence);
    if (_retiredGLFence) glDeleteSync(_retiredGLFence);
    _lastGLFence = _retiredGLFence = nullptr;
    _unfencedGLFailure = NO;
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
    if(_glShadowProgram)glDeleteProgram(_glShadowProgram);
    if(_glShadowFBO)glDeleteFramebuffers(1,&_glShadowFBO);
    if(_glShadowTexture)glDeleteTextures(1,&_glShadowTexture);
    _glShadowProgram=_glShadowFBO=_glShadowTexture=0;_glShadowResolution=0;
    if (_vao)
        glDeleteVertexArrays(1, &_vao);
    _program = _vao = 0;
    [_gl removeFromSuperview];
    _gl = nil;
}
- (BOOL)useBackend:(NSString *)requested error:(NSString **)error {
    NSString *name = [requested.lowercaseString isEqual:@"opengl"] ? @"opengl" : @"metal";
    if (_retirementError) {
        if (error) *error = @"그래픽 장치를 복구한 뒤 그래픽 API를 바꿀 수 있습니다.";
        return NO;
    }
    if ([name isEqual:_backend])
        return YES;
    if (_runtime.hasCatalog) {
        if (error) *error = @"플레이와 메시 준비를 마친 뒤 그래픽 API를 바꿀 수 있습니다.";
        return NO;
    }
    NSString *old = _backend;
    ++_backendGeneration;
    [self destroyGL];
    [_metal removeFromSuperview];
    _metal = nil;
    _draws = nil;
    _backend = nil;
    _pipeline = nil;
    _blendPipeline = nil;
    _shadowPipeline = _shadowMaskPipeline = nil;
    _shadowDepth = nil;
    _shadowTexture = nil;
    _shadowSampler = nil;
    _queue = nil;
    _whiteBaseColorTexture = nil;
    _materialSampler = nil;
    _depth = nil;
    _blendDepth = nil;
    _lastGPUCommand = _retiredGPUCommand = _observedMetalCommand = nil;
    [_retirementTimer invalidate]; _retirementTimer = nil;
    _retirementReady = nil; _retirementError = nil;
    if ([name isEqual:@"metal"]) {
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        NSError *err = nil;
        if (device) {
            _metal = [[MTKView alloc] initWithFrame:self.bounds device:device];
            const uint32_t requested=vrPlayerGraphicsQualityRequestedSamples(_requestedGraphicsQuality);
            _actualSampleCount=vrPlayerGraphicsQualityChooseSamples(requested,[device supportsTextureSampleCount:2],[device supportsTextureSampleCount:4]);
            _metal.sampleCount=_actualSampleCount;
            _metal.colorPixelFormat = MTLPixelFormatBGRA8Unorm_sRGB;
            _metal.depthStencilPixelFormat = MTLPixelFormatDepth32Float;
            _metal.clearColor = MTLClearColorMake(viewportalpha::srgbToLinear(.40f), viewportalpha::srgbToLinear(.54f), viewportalpha::srgbToLinear(.57f), 1);
            _metal.framebufferOnly = NO;
            id<MTLLibrary> lib = [device newLibraryWithSource:metalShader options:nil error:&err];
            MTLRenderPipelineDescriptor *d = [MTLRenderPipelineDescriptor new];
            d.vertexFunction = [lib newFunctionWithName:@"vs"];
            d.fragmentFunction = [lib newFunctionWithName:@"fs"];
            d.colorAttachments[0].pixelFormat = _metal.colorPixelFormat;
            d.depthAttachmentPixelFormat = _metal.depthStencilPixelFormat;
            d.rasterSampleCount = _metal.sampleCount;
            if (lib)
                _pipeline = [device newRenderPipelineStateWithDescriptor:d error:&err];
            if(lib){MTLRenderPipelineDescriptor *shadow=[MTLRenderPipelineDescriptor new];shadow.vertexFunction=[lib newFunctionWithName:@"shadowVS"];shadow.depthAttachmentPixelFormat=MTLPixelFormatDepth32Float;shadow.rasterSampleCount=1;_shadowPipeline=[device newRenderPipelineStateWithDescriptor:shadow error:&err];MTLRenderPipelineDescriptor *masked=[shadow copy];masked.fragmentFunction=[lib newFunctionWithName:@"shadowMaskFS"];_shadowMaskPipeline=[device newRenderPipelineStateWithDescriptor:masked error:&err];}
            if (lib) {
                MTLRenderPipelineDescriptor *blend = [d copy];
                MTLRenderPipelineColorAttachmentDescriptor *color = blend.colorAttachments[0];
                color.blendingEnabled = YES;
                color.rgbBlendOperation = MTLBlendOperationAdd;
                color.sourceRGBBlendFactor = MTLBlendFactorSourceAlpha;
                color.destinationRGBBlendFactor = MTLBlendFactorOneMinusSourceAlpha;
                color.alphaBlendOperation = MTLBlendOperationAdd;
                color.sourceAlphaBlendFactor = MTLBlendFactorOne;
                color.destinationAlphaBlendFactor = MTLBlendFactorOneMinusSourceAlpha;
                _blendPipeline = [device newRenderPipelineStateWithDescriptor:blend error:&err];
            }
            _queue = [device newCommandQueue];
            MTLSamplerDescriptor *sampler=[MTLSamplerDescriptor new];sampler.minFilter=MTLSamplerMinMagFilterLinear;sampler.magFilter=MTLSamplerMinMagFilterLinear;sampler.sAddressMode=MTLSamplerAddressModeRepeat;sampler.tAddressMode=MTLSamplerAddressModeRepeat;
            _materialSampler=[device newSamplerStateWithDescriptor:sampler];
            MTLSamplerDescriptor *shadowSampler=[MTLSamplerDescriptor new];shadowSampler.minFilter=MTLSamplerMinMagFilterLinear;shadowSampler.magFilter=MTLSamplerMinMagFilterLinear;shadowSampler.sAddressMode=MTLSamplerAddressModeClampToEdge;shadowSampler.tAddressMode=MTLSamplerAddressModeClampToEdge;shadowSampler.compareFunction=MTLCompareFunctionLessEqual;_shadowSampler=[device newSamplerStateWithDescriptor:shadowSampler];
            MTLTextureDescriptor *whiteDescriptor=[MTLTextureDescriptor texture2DDescriptorWithPixelFormat:MTLPixelFormatRGBA8Unorm_sRGB width:1 height:1 mipmapped:NO];
            whiteDescriptor.usage=MTLTextureUsageShaderRead;whiteDescriptor.storageMode=MTLStorageModeShared;
            _whiteBaseColorTexture=[device newTextureWithDescriptor:whiteDescriptor];
            if(_whiteBaseColorTexture){const uint32_t white=0xffffffff;[_whiteBaseColorTexture replaceRegion:MTLRegionMake2D(0,0,1,1) mipmapLevel:0 withBytes:&white bytesPerRow:4];}
            MTLDepthStencilDescriptor *z = [MTLDepthStencilDescriptor new];
            z.depthCompareFunction = MTLCompareFunctionLessEqual;
            z.depthWriteEnabled = YES;
            _depth = [device newDepthStencilStateWithDescriptor:z];
            MTLDepthStencilDescriptor *transparentDepth = [z copy];
            transparentDepth.depthWriteEnabled = NO;
            _blendDepth = [device newDepthStencilStateWithDescriptor:transparentDepth];
            _shadowDepth=[device newDepthStencilStateWithDescriptor:z];
        }
        if (_metal && _pipeline && _blendPipeline && _shadowPipeline && _shadowMaskPipeline && _queue && _materialSampler && _shadowSampler && _whiteBaseColorTexture && _depth && _blendDepth && _shadowDepth) {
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
        NSOpenGLPixelFormat *format=nil;_actualSampleCount=1;
        const uint32_t requested=vrPlayerGraphicsQualityRequestedSamples(_requestedGraphicsQuality);
        const uint32_t candidates[]={4,2,1};
        for(const uint32_t samples:candidates){
            if(samples>requested)continue;
            NSOpenGLPixelFormatAttribute attrs[16];NSUInteger i=0;
            attrs[i++]=NSOpenGLPFAOpenGLProfile;attrs[i++]=NSOpenGLProfileVersion3_2Core;
            attrs[i++]=NSOpenGLPFADoubleBuffer;attrs[i++]=NSOpenGLPFAColorSize;attrs[i++]=24;
            attrs[i++]=NSOpenGLPFADepthSize;attrs[i++]=24;
            if(samples>1){attrs[i++]=NSOpenGLPFAMultisample;attrs[i++]=NSOpenGLPFASampleBuffers;attrs[i++]=1;attrs[i++]=NSOpenGLPFASamples;attrs[i++]=samples;}
            attrs[i++]=0;NSOpenGLPixelFormat *candidate=[[NSOpenGLPixelFormat alloc] initWithAttributes:attrs];
            if(!candidate)continue;
            GLint buffers=0,count=1;[candidate getValues:&buffers forAttribute:NSOpenGLPFASampleBuffers forVirtualScreen:0];
            [candidate getValues:&count forAttribute:NSOpenGLPFASamples forVirtualScreen:0];
            if(samples>1&&(!buffers||count<(GLint)samples))continue;
            format=candidate;_actualSampleCount=samples;break;
        }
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
            if(_actualSampleCount>1)glEnable(GL_MULTISAMPLE);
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
            glBindAttribLocation(_program, 2, "normal");
            glBindAttribLocation(_program, 3, "texcoord");
            glLinkProgram(_program);
            GLint ok = 0;
            glGetProgramiv(_program, GL_LINK_STATUS, &ok);
            static const char *shadowVertexSource=R"(#version 150
in vec3 pos;in vec2 texcoord;uniform mat4 shadowMatrix;uniform mat4 model;out vec2 uv;
void main(){gl_Position=shadowMatrix*model*vec4(pos,1.0);uv=texcoord;})";
            static const char *shadowFragmentSource=R"(#version 150
in vec2 uv;uniform sampler2D baseColorMap;uniform float alphaTest;uniform float alphaCutoff;
void main(){if(alphaTest>0.5&&texture(baseColorMap,uv).a<alphaCutoff)discard;})";
            GLuint shadowVertex=glCreateShader(GL_VERTEX_SHADER),shadowFragment=glCreateShader(GL_FRAGMENT_SHADER);glShaderSource(shadowVertex,1,&shadowVertexSource,nullptr);glCompileShader(shadowVertex);glShaderSource(shadowFragment,1,&shadowFragmentSource,nullptr);glCompileShader(shadowFragment);GLint shadowVertexOK=0,shadowFragmentOK=0;glGetShaderiv(shadowVertex,GL_COMPILE_STATUS,&shadowVertexOK);glGetShaderiv(shadowFragment,GL_COMPILE_STATUS,&shadowFragmentOK);
            if(shadowVertexOK&&shadowFragmentOK){_glShadowProgram=glCreateProgram();glAttachShader(_glShadowProgram,shadowVertex);glAttachShader(_glShadowProgram,shadowFragment);glBindAttribLocation(_glShadowProgram,0,"pos");glBindAttribLocation(_glShadowProgram,3,"texcoord");glLinkProgram(_glShadowProgram);glGetProgramiv(_glShadowProgram,GL_LINK_STATUS,&shadowVertexOK);if(!shadowVertexOK){glDeleteProgram(_glShadowProgram);_glShadowProgram=0;}}
            glDeleteShader(shadowVertex);glDeleteShader(shadowFragment);
            if (ok && _glShadowProgram) {
                glGenVertexArrays(1, &_vao);
                glGenBuffers(1, &_guideBuffer);
                _mvp = glGetUniformLocation(_program, "mvp");
                _tint = glGetUniformLocation(_program, "selected");
                _modelUniform=glGetUniformLocation(_program,"model");_normalUniform=glGetUniformLocation(_program,"normalMatrix");
                _pbrUniform=glGetUniformLocation(_program,"pbr");_roughnessUniform=glGetUniformLocation(_program,"roughness");
                _metalnessUniform=glGetUniformLocation(_program,"metalness");_cameraUniform=glGetUniformLocation(_program,"cameraPosition");
                _lightUniform=glGetUniformLocation(_program,"lightDirection");
                _environmentSkyUniform=glGetUniformLocation(_program,"environmentSky");_environmentGroundUniform=glGetUniformLocation(_program,"environmentGround");
                _authoredLightCountUniform=glGetUniformLocation(_program,"authoredLightCount");_authoredLightsUniform=glGetUniformLocation(_program,"authoredLights[0]");
                _hasBaseColorTextureUniform=glGetUniformLocation(_program,"hasBaseColorTexture");_baseColorTextureUniform=glGetUniformLocation(_program,"baseColorMap");
                _hasNormalMapUniform=glGetUniformLocation(_program,"hasNormalMap");_normalMapUniform=glGetUniformLocation(_program,"normalMap");
                _hasMetalRoughnessMapUniform=glGetUniformLocation(_program,"hasMetalRoughnessMap");_metalRoughnessMapUniform=glGetUniformLocation(_program,"metalRoughnessMap");
                _alphaModeUniform=glGetUniformLocation(_program,"alphaMode");_alphaCutoffUniform=glGetUniformLocation(_program,"alphaCutoff");
                _shadowMatrixUniform=glGetUniformLocation(_program,"shadowMatrix");_shadowParamsUniform=glGetUniformLocation(_program,"shadowParams");_shadowMapUniform=glGetUniformLocation(_program,"shadowMap");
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
        _whiteBaseColorTexture = nil;
        if (old)
            [self useBackend:old error:nil];
        return NO;
    }
    [self setParts:_parts ?: @[]];
    return YES;
}
- (BOOL)needsBackendRecovery { return _retirementError != nil; }
- (void)recordBackendFailure:(NSString *)message requestedBackend:(NSString *)backend {
    _recoveryBackend = backend.length ? backend : @"auto";
    [self markGPUFailure:message ?: @"그래픽 장치를 시작하지 못했습니다."];
}
- (BOOL)recoverBackend:(NSString **)error {
    if (!_retirementError) return YES;
    // A timeout is not proof that the old GPU has released its buffers. Keep
    // polling nonblockingly rather than allocating a third resident bundle.
    id<MTLCommandBuffer> commands[] = {_lastGPUCommand, _retiredGPUCommand};
    for (id<MTLCommandBuffer> command : commands) {
        if (!command) continue;
        if (command.status != MTLCommandBufferStatusCompleted && command.status != MTLCommandBufferStatusError) {
            if (error) *error = @"이전 Metal 작업의 종료를 기다리고 있습니다.";
            return NO;
        }
    }
    if (_gl && _unfencedGLFailure) {
        if (error) *error = @"OpenGL 완료 표시를 만들지 못했습니다. 앱을 다시 실행하세요.";
        return NO;
    }
    if (_gl && (_lastGLFence || _retiredGLFence)) {
        [_gl.openGLContext makeCurrentContext];
        GLsync fences[] = {_lastGLFence, _retiredGLFence};
        for (GLsync fence : fences) {
            if (!fence) continue;
            GLenum state = glClientWaitSync(fence, 0, 0);
            if (!VRGraphicsFenceAllowsRecreation(state)) {
                if (error) *error = state == GL_TIMEOUT_EXPIRED ? @"이전 OpenGL 작업의 종료를 기다리고 있습니다." :
                    @"이전 OpenGL 작업의 종료를 확인할 수 없습니다. 앱을 다시 실행하세요.";
                return NO;
            }
        }
    }
    NSString *requested = _recoveryBackend ?: _backend ?: @"auto";
    [self closeRuntime];
    [_runtime clear]; // Clears catalogs but preserves this bridge's high-water mark.
    [self releaseParts:_draws]; _draws = nil; _parts = nil;
    _retirementError = nil; _reportedFailureToken = nil; _failureNotified = NO;
    _backend = nil; // Force recreation even for the same API; no fallback to a failed context.
    NSString *failure = nil;
    if (![self useBackend:requested error:&failure] || _retirementError) {
        [self markGPUFailure:failure ?: @"그래픽 장치를 다시 만들지 못했습니다."];
        if (error) *error = _retirementError;
        return NO;
    }
    _recoveryBackend = nil;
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
    _actor = nil;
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
    nlohmann::json lightEntries=nlohmann::json::array();
    for(NSDictionary *object in scene[@"objects"]){
        NSDictionary *components=[object[@"components"] isKindOfClass:NSDictionary.class]?object[@"components"]:@{};
        NSDictionary *light=[components[@"light"] isKindOfClass:NSDictionary.class]?components[@"light"]:nil;
        if(!light)continue;
        lightEntries.push_back({{"objectId",[object[@"id"] UTF8String]?:""},{"kind",[light[@"kind"] UTF8String]?:""},{"color",[light[@"color"] UTF8String]?:""},
            {"intensity",[light[@"intensity"] doubleValue]},{"distance",[light[@"distance"] doubleValue]},{"angle",[light[@"angle"] doubleValue]},
            {"penumbra",[light[@"penumbra"] doubleValue]},{"decay",[light[@"decay"] doubleValue]},{"castShadow",[light[@"castShadow"] boolValue]},
            {"shadowResolution",[light[@"shadowResolution"] intValue]}});
    }
    _authoredLights=runtimecatalog::parseAuthoredLights(lightEntries,nullptr,true);
    if (_playing != playing) {
        _playing = playing;
        _poses = @{};
        _hidden = [NSSet set];
        _jumps = 0;
        _interactions = 0;
        [_keys removeAllObjects];
        if (playing)
            [self.window makeFirstResponder:self];
    }
    [self redraw];
}
- (void)releaseParts:(NSArray *)parts {
    if (!_gl) return;
    [_gl.openGLContext makeCurrentContext];
    std::set<GLuint> textures;
    for (DrawPart *part in parts) {
        GLuint names[2] = {part.gl,part.glIndices};
        glDeleteBuffers(2,names);part.gl=0;part.glIndices=0;
        GLuint maps[3]={part.glTexture,part.glNormalTexture,part.glMetalRoughnessTexture};
        for(GLuint texture:maps)if(texture)textures.insert(texture);
        part.glTexture=part.glNormalTexture=part.glMetalRoughnessTexture=0;
    }
    for(GLuint texture:textures)glDeleteTextures(1,&texture);
}
- (NSArray *)uploadParts:(NSArray *)parts error:(NSString **)error {
    if (!_metal && !_gl) {
        if (error) *error = @"GPU가 준비되지 않았습니다.";
        [self markGPUFailure:@"GPU가 준비되지 않았습니다."];
        return nil;
    }
    if (_gl) {
        [_gl.openGLContext makeCurrentContext];
        if (!_vao) {
            if (error) *error = @"OpenGL 메시 정점 배열을 준비하지 못했습니다.";
            return nil;
        }
        // In a 3.2 core context the element-buffer binding belongs to a VAO;
        // bind the same VAO used by drawGL before staging indexed resources.
        glBindVertexArray(_vao);
        GLenum pending = GL_NO_ERROR;
        for (NSUInteger i = 0; i < 16; ++i) { pending = glGetError(); if (pending == GL_NO_ERROR) break; }
        if (pending != GL_NO_ERROR) {
            if (error) *error = @"OpenGL 상태를 초기화하지 못했습니다.";
            [self markGPUFailure:@"OpenGL 상태를 초기화하지 못했습니다."]; return nil;
        }
    }
    NSMutableArray *draws = [NSMutableArray array];
    NSMutableDictionary *metalTextureCache=[NSMutableDictionary dictionary],*glTextureCache=[NSMutableDictionary dictionary],*texturePayloads=[NSMutableDictionary dictionary];
    uint64_t retainedTextureBytes=0;
    for (NSDictionary *entry in parts) {
        NSData *data = entry[@"bytes"];
        NSData *indexData=entry[@"indexBytes"];
        NSDictionary *pbr = [entry[@"pbr"] isKindOfClass:NSDictionary.class] ? entry[@"pbr"] : nil;
        NSString *textureID=[pbr[@"baseColorTextureId"] isKindOfClass:NSString.class]?pbr[@"baseColorTextureId"]:nil;
        NSString *normalTextureID=[pbr[@"normalTextureId"] isKindOfClass:NSString.class]?pbr[@"normalTextureId"]:nil;
        NSString *metalRoughnessTextureID=[pbr[@"metalRoughnessTextureId"] isKindOfClass:NSString.class]?pbr[@"metalRoughnessTextureId"]:nil;
        const BOOL textured=textureID.length>0||normalTextureID.length>0||metalRoughnessTextureID.length>0;
        NSArray *textureRoles=@[@"baseColor",@"normal",@"metalRoughness"];
        NSArray *textureIDs=@[textureID?:@"",normalTextureID?:@"",metalRoughnessTextureID?:@""];
        for(NSUInteger role=0;role<textureRoles.count;++role){
            NSString *mapID=textureIDs[role];if(!mapID.length)continue;
            NSString *name=textureRoles[role];NSData *png=[entry[[name stringByAppendingString:@"PNG"]] isKindOfClass:NSData.class]?entry[[name stringByAppendingString:@"PNG"]]:nil;
            NSNumber *width=[entry[[name stringByAppendingString:@"Width"]] isKindOfClass:NSNumber.class]?entry[[name stringByAppendingString:@"Width"]]:nil;
            NSNumber *height=[entry[[name stringByAppendingString:@"Height"]] isKindOfClass:NSNumber.class]?entry[[name stringByAppendingString:@"Height"]]:nil;
            NSString *origin=[entry[[name stringByAppendingString:@"UVOrigin"]] isKindOfClass:NSString.class]?entry[[name stringByAppendingString:@"UVOrigin"]]:nil;
            if(!png.length||!width||!height||!origin||!width.unsignedIntValue||width.unsignedIntValue>2048||!height.unsignedIntValue||height.unsignedIntValue>2048||!([origin isEqual:@"top-left"]||[origin isEqual:@"bottom-left"])){
                if(error)*error=@"PBR 텍스처의 PNG·크기·UV 원점 자료가 잘못되었습니다.";[self releaseParts:draws];return nil;
            }
        }
        const NSUInteger stride = textured ? 11 : pbr ? 9 : 6;
        if (![data isKindOfClass:NSData.class] || data.length % (stride * sizeof(float)) ||
            (indexData && (![indexData isKindOfClass:NSData.class] || indexData.length % (3 * sizeof(uint32_t)))) ) {
            if (error) *error = @"메시 정점 자료의 크기가 잘못되었습니다.";
            [self releaseParts:draws]; return nil;
        }
        DrawPart *d = [DrawPart new];
        d.key = entry[@"id"] ?: @"";
        d.baseColorTextureID=textureID;d.normalTextureID=normalTextureID;d.metalRoughnessTextureID=metalRoughnessTextureID;
        d.pbr = pbr != nil; d.roughness = pbr ? [pbr[@"roughness"] floatValue] : .96f; d.metalness = pbr ? [pbr[@"metalness"] floatValue] : 0;
        viewportalpha::Mode alphaMode=viewportalpha::Mode::Opaque;
        if(pbr&&[pbr[@"alphaMode"] isKindOfClass:NSString.class])viewportalpha::parse([pbr[@"alphaMode"] UTF8String]?:"",alphaMode);
        d.alphaMode=static_cast<NSInteger>(alphaMode);
        d.alphaCutoff=viewportalpha::cutoff(pbr&&[pbr[@"alphaCutoff"] isKindOfClass:NSNumber.class]?[pbr[@"alphaCutoff"] floatValue]:.5f);
        d.count = data.length / (stride * sizeof(float));
        d.bytes = data;
        d.indexBytes=indexData;d.indexCount=indexData.length/sizeof(uint32_t);
        d->bounds = editorview::Bounds((const float *)data.bytes, d.count, stride);
        [draws addObject:d];
        if (_metal && data.length) {
            d.metal = [_metal.device newBufferWithBytes:data.bytes
                                                 length:data.length
                                                options:MTLResourceStorageModeShared];
            if (!d.metal) {
                if (error) *error = @"Metal 메시 메모리를 할당하지 못했습니다.";
                [self markGPUFailure:@"Metal 메시 메모리를 할당하지 못했습니다."];
                [self releaseParts:draws]; return nil;
            }
            if(indexData.length){
                d.metalIndices=[_metal.device newBufferWithBytes:indexData.bytes length:indexData.length options:MTLResourceStorageModeShared];
                if(!d.metalIndices){if(error)*error=@"Metal 메시 인덱스를 올리지 못했습니다.";[self markGPUFailure:@"Metal 메시 인덱스를 올리지 못했습니다."];[self releaseParts:draws];return nil;}
            }
            for(NSUInteger role=0;role<textureRoles.count;++role){
                NSString *mapID=textureIDs[role];if(!mapID.length)continue;NSString *name=textureRoles[role];
                NSData *png=entry[[name stringByAppendingString:@"PNG"]];NSNumber *width=entry[[name stringByAppendingString:@"Width"]],*height=entry[[name stringByAppendingString:@"Height"]];NSString *origin=entry[[name stringByAppendingString:@"UVOrigin"]];
                NSString *cacheKey=[NSString stringWithFormat:@"%@:%@",role==0?@"baseColor":@"linear",mapID];
                if(role==0){d.baseColorPNG=png;d.baseColorWidth=width.unsignedIntValue;d.baseColorHeight=height.unsignedIntValue;d.baseColorUVOrigin=origin;}
                else if(role==1){d.normalPNG=png;d.normalWidth=width.unsignedIntValue;d.normalHeight=height.unsignedIntValue;d.normalUVOrigin=origin;}
                else{d.metalRoughnessPNG=png;d.metalRoughnessWidth=width.unsignedIntValue;d.metalRoughnessHeight=height.unsignedIntValue;d.metalRoughnessUVOrigin=origin;}
                NSData *existing=texturePayloads[cacheKey];if(existing&&![existing isEqualToData:png]){if(error)*error=@"같은 PBR 텍스처 ID에 서로 다른 이미지가 연결되었습니다.";[self releaseParts:draws];return nil;}
                id<MTLTexture> texture=metalTextureCache[cacheKey];
                if(!texture){
                    try{auto pixels=gameuipaint::decodeMaterialPNG(mapID.UTF8String,std::vector<uint8_t>((const uint8_t *)png.bytes,(const uint8_t *)png.bytes+png.length),width.unsignedIntValue,height.unsignedIntValue,origin.UTF8String,retainedTextureBytes);retainedTextureBytes+=pixels.rgba.size();
                        const MTLPixelFormat format=role==0?MTLPixelFormatRGBA8Unorm_sRGB:MTLPixelFormatRGBA8Unorm;
                        MTLTextureDescriptor *descriptor=[MTLTextureDescriptor texture2DDescriptorWithPixelFormat:format width:pixels.width height:pixels.height mipmapped:NO];descriptor.usage=MTLTextureUsageShaderRead;
                        texture=[_metal.device newTextureWithDescriptor:descriptor];if(texture)[texture replaceRegion:MTLRegionMake2D(0,0,pixels.width,pixels.height) mipmapLevel:0 withBytes:pixels.rgba.data() bytesPerRow:pixels.width*4];
                    }catch(...){texture=nil;}
                    if(!texture){if(error)*error=@"Metal PBR 텍스처를 디코딩하거나 만들지 못했습니다.";[self markGPUFailure:@"Metal PBR 텍스처를 준비하지 못했습니다."];[self releaseParts:draws];return nil;}
                    metalTextureCache[cacheKey]=texture;texturePayloads[cacheKey]=png;
                }
                if(role==0)d.metalTexture=texture;else if(role==1)d.normalMetalTexture=texture;else d.metalRoughnessMetalTexture=texture;
            }
        }
        if (_gl && data.length) {
            GLuint n = 0;
            glGenBuffers(1, &n);
            glBindBuffer(GL_ARRAY_BUFFER, n);
            glBufferData(GL_ARRAY_BUFFER, data.length, data.bytes, GL_STATIC_DRAW);
            d.gl = n;
            if (!n || glGetError() != GL_NO_ERROR) {
                if (error) *error = @"OpenGL 메시 메모리를 할당하지 못했습니다.";
                [self markGPUFailure:@"OpenGL 메시 메모리를 할당하지 못했습니다."];
                [self releaseParts:draws]; return nil;
            }
            if(indexData.length){
                GLuint indexName=0;glGenBuffers(1,&indexName);glBindBuffer(GL_ELEMENT_ARRAY_BUFFER,indexName);
                glBufferData(GL_ELEMENT_ARRAY_BUFFER,indexData.length,indexData.bytes,GL_STATIC_DRAW);d.glIndices=indexName;
                if(!indexName||glGetError()!=GL_NO_ERROR){if(error)*error=@"OpenGL 메시 인덱스를 올리지 못했습니다.";[self markGPUFailure:@"OpenGL 메시 인덱스를 올리지 못했습니다."];[self releaseParts:draws];return nil;}
            }
            for(NSUInteger role=0;role<textureRoles.count;++role){
                NSString *mapID=textureIDs[role];if(!mapID.length)continue;NSString *name=textureRoles[role];
                NSData *png=entry[[name stringByAppendingString:@"PNG"]];NSNumber *width=entry[[name stringByAppendingString:@"Width"]],*height=entry[[name stringByAppendingString:@"Height"]];NSString *origin=entry[[name stringByAppendingString:@"UVOrigin"]];
                NSString *cacheKey=[NSString stringWithFormat:@"%@:%@",role==0?@"baseColor":@"linear",mapID];NSData *existing=texturePayloads[cacheKey];GLuint texture=[glTextureCache[cacheKey] unsignedIntValue];
                if(existing&&![existing isEqualToData:png]){if(error)*error=@"같은 PBR 텍스처 ID에 서로 다른 이미지가 연결되었습니다.";[self releaseParts:draws];return nil;}
                if(!texture){
                    try{auto pixels=gameuipaint::decodeMaterialPNG(mapID.UTF8String,std::vector<uint8_t>((const uint8_t *)png.bytes,(const uint8_t *)png.bytes+png.length),width.unsignedIntValue,height.unsignedIntValue,origin.UTF8String,retainedTextureBytes);retainedTextureBytes+=pixels.rgba.size();
                        glGenTextures(1,&texture);glBindTexture(GL_TEXTURE_2D,texture);glPixelStorei(GL_UNPACK_ALIGNMENT,1);
                        glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_S,GL_REPEAT);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_T,GL_REPEAT);
                        const GLint format=role==0?GL_SRGB8_ALPHA8:GL_RGBA;glTexImage2D(GL_TEXTURE_2D,0,format,pixels.width,pixels.height,0,GL_RGBA,GL_UNSIGNED_BYTE,pixels.rgba.data());
                    }catch(...){texture=0;}
                    if(!texture||glGetError()!=GL_NO_ERROR){if(texture)glDeleteTextures(1,&texture);if(error)*error=@"OpenGL PBR 텍스처를 디코딩하거나 만들지 못했습니다.";[self markGPUFailure:@"OpenGL PBR 텍스처를 준비하지 못했습니다."];[self releaseParts:draws];return nil;}
                    glTextureCache[cacheKey]=@(texture);texturePayloads[cacheKey]=png;
                }
                if(role==0)d.glTexture=texture;else if(role==1)d.glNormalTexture=texture;else d.glMetalRoughnessTexture=texture;
            }
        }
    }
    return draws;
}
- (void)retireCurrentResources {
    if (_lastGPUCommand) _retiredGPUCommand = _lastGPUCommand;
    if (_lastGLFence) _retiredGLFence = _lastGLFence;
    [self checkRetirement];
}
- (void)finishRetirement:(BOOL)ok error:(NSString *)error {
    [_retirementTimer invalidate]; _retirementTimer = nil;
    _retirementDeadline = 0;
    if (!ok) [self markGPUFailure:error ?: @"이전 GPU 작업을 완료하지 못했습니다."];
    void (^ready)(BOOL, NSString *) = _retirementReady; _retirementReady = nil;
    if (ready) ready(ok, error);
}
- (void)checkRetirement {
    if (_retirementError) { [self finishRetirement:NO error:_retirementError]; return; }
    if (_retiredGPUCommand) {
        if (_retiredGPUCommand.status == MTLCommandBufferStatusError) {
            [self finishRetirement:NO error:_retiredGPUCommand.error.localizedDescription ?: @"Metal 작업이 실패했습니다."];
            return;
        }
        if (_retiredGPUCommand.status == MTLCommandBufferStatusCompleted) {
            if (_lastGPUCommand == _retiredGPUCommand) _lastGPUCommand = nil;
            _retiredGPUCommand = _observedMetalCommand = nil;
        } else if (_observedMetalCommand != _retiredGPUCommand) {
            _observedMetalCommand = _retiredGPUCommand;
            __weak VRViewport *weak = self;
            [_retiredGPUCommand addCompletedHandler:^(id<MTLCommandBuffer> completed) {
                dispatch_async(dispatch_get_main_queue(), ^{ [weak checkRetirement]; });
            }];
        }
    }
    if (_retiredGLFence) {
        [_gl.openGLContext makeCurrentContext];
        const GLenum status = glClientWaitSync(_retiredGLFence, 0, 0);
        if (status == GL_WAIT_FAILED) { [self finishRetirement:NO error:@"OpenGL 작업 완료를 확인하지 못했습니다."]; return; }
        if (status == GL_ALREADY_SIGNALED || status == GL_CONDITION_SATISFIED) {
            if (_lastGLFence == _retiredGLFence) _lastGLFence = nullptr;
            glDeleteSync(_retiredGLFence); _retiredGLFence = nullptr;
        }
    }
    if (!_retiredGPUCommand && !_retiredGLFence) { [self finishRetirement:YES error:nil]; return; }
    const NSTimeInterval now = NSProcessInfo.processInfo.systemUptime;
    if (_retirementDeadline && now >= _retirementDeadline) {
        [self finishRetirement:NO error:@"이전 GPU 작업이 9초 안에 완료되지 않았습니다."]; return;
    }
    if (!_retirementDeadline) _retirementDeadline = now + 9;
    if (!_retirementTimer) {
        __weak VRViewport *weak = self;
        _retirementTimer = [NSTimer timerWithTimeInterval:.016 repeats:YES block:^(NSTimer *timer) {
            VRViewport *view = weak;
            if (view) [view checkRetirement]; else [timer invalidate];
        }];
        [NSRunLoop.mainRunLoop addTimer:_retirementTimer forMode:NSRunLoopCommonModes];
    }
}
- (void)afterRetiredResources:(void (^)(BOOL, NSString *))ready {
    // Only the newest geometry request owns a stage. Replacing this callback
    // does not retain obsolete packet bytes while a device is slow or stalled.
    _retirementReady = [ready copy];
    [self checkRetirement];
}
- (void)setParts:(NSArray *)parts { [self installLegacyParts:parts completion:nil]; }
- (void)installLegacyParts:(NSArray *)parts completion:(void (^)(BOOL, NSString *))completion {
    __weak VRViewport *weak = self;
    [_runtime installLegacyParts:parts completion:^(id resources, NSString *error) {
        VRViewport *view = weak;
        if (!view) return;
        if (!resources) { if (completion) completion(NO, error); return; }
        [view releaseParts:view->_draws];
        view->_draws = resources; view->_parts = parts;
        [view redraw];
        if (completion) completion(YES, nil);
    }];
}
- (BOOL)hasRuntimeCatalog { return _runtime.hasCatalog; }
- (NSDictionary *)runtimeToken { return _runtime.currentToken; }
- (BOOL)hasRuntimeUI{return _ui.enabled;}
- (NSString *)runtimeUIPhase{return _ui.phase;}
- (NSDictionary *)runtimeUIViewport{return _ui.initialViewportACK;}
- (BOOL)runtimeUIAck:(NSDictionary *)packet error:(NSString **)error {
    BOOL ok=[_ui ack:packet error:error];if(_ui.blocksGameplay||![_ui.phase isEqual:@"playing"])[self clearKeys:!self.window.keyWindow||self.window.miniaturized||self.window.attachedSheet!=nil];return ok;
}
- (void)runtimeUIIntent:(NSString *)intent{[_ui intent:intent];}
- (BOOL)presentedRuntimeUI:(gameuiruntime::FramePtr)frame owner:(gameuibudget::Owner)owner {
    // A submitted old pair can become visible while the next pair is preparing.
    // Its actual surface token still advances; only visit/viewport changes or a
    // newer completed surface invalidate it. Budget barriers live in _ui.
    if(_retirementError||![_ui current:frame owner:owner]||![_ui display:frame])return NO;
    if(_uiSuspendedInput||_ui.blocksGameplay){if(_ui.ready)_uiSuspendedInput=NO;[self clearKeys:!self.window.keyWindow||self.window.miniaturized||self.window.attachedSheet!=nil];}
    if(self.runtimeUIPresented){auto flat=frame->world;flat["ui"]=frame->ui;self.runtimeUIPresented(VRGameUINativeJSON(flat));}
    return YES;
}
- (NSSize)runtimeUIPixels {NSRect bounds=_metal?NSMakeRect(0,0,_metal.drawableSize.width,_metal.drawableSize.height):[_gl convertRectToBacking:_gl.bounds];return NSMakeSize(floor(bounds.size.width),floor(bounds.size.height));}
- (void)resizeRuntimeUI:(NSSize)pixels {
    if(!_ui.enabled)return;
    NSDictionary *before=_ui.viewportACK;
    if([before[@"width"] doubleValue]==pixels.width&&[before[@"height"] doubleValue]==pixels.height)return;
    _uiDrawBlocked=YES;_uiSuspendedInput=YES;_uiFlight=0;_uiInstallDeadline=0;_uiReady.reset();_uiReadyFrame.reset();_uiFrame.reset();
    [_ui resizeWidth:(uint32_t)fmax(0,pixels.width) height:(uint32_t)fmax(0,pixels.height)];[self retireRuntimeUIPass];[self clearKeys:YES];
}
- (NSPoint)runtimeUIPointer:(NSEvent *)event {
    NSPoint p=[self convertPoint:event.locationInWindow fromView:nil];NSSize size=[self runtimeUIPixels];
    return NSMakePoint(p.x*size.width/fmax(1,self.bounds.size.width),(self.bounds.size.height-p.y)*size.height/fmax(1,self.bounds.size.height));
}
- (VRGameUIRenderPass *)newRuntimeUIPass:(gameuibudget::Owner)owner error:(NSString **)error {
    if(_metal)return [[VRGameUIRenderPass alloc] initWithMetalDevice:_metal.device colorFormat:_metal.colorPixelFormat depthFormat:_metal.depthStencilPixelFormat sampleCount:_metal.sampleCount owner:owner error:error];
    CGLContextObj previous=CGLGetCurrentContext();if(previous)CGLRetainContext(previous);
    CGLContextObj context=_gl.openGLContext.CGLContextObj;
    VRGameUIRenderPass *pass=nil;
    if(context&&CGLSetCurrentContext(context)==kCGLNoError)pass=[[VRGameUIRenderPass alloc] initWithGLContext:context owner:owner error:error];
    if(CGLSetCurrentContext(previous)!=kCGLNoError){gameuibudget::processLedger().poison();pass=nil;if(error)*error=@"OpenGL UI context 복원 실패";}if(previous)CGLReleaseContext(previous);return pass;
}
- (void)retireRuntimeUIPass {
    if(!_uiPass)return;
    CGLContextObj previous=CGLGetCurrentContext();if(previous)CGLRetainContext(previous);
    BOOL ok=!_gl||CGLSetCurrentContext(_gl.openGLContext.CGLContextObj)==kCGLNoError;
    if(ok)[_uiPass retire];else gameuibudget::processLedger().poison();
    if(CGLSetCurrentContext(previous)!=kCGLNoError)gameuibudget::processLedger().poison();if(previous)CGLReleaseContext(previous);
}
- (void)stopRuntimeUI {
    [_ui stop];_uiReady.reset();_uiReadyFrame.reset();_uiFrame.reset();_uiDrawBlocked=YES;_uiFlight=0;_uiInstallDeadline=0;[self retireRuntimeUIPass];_uiPass=nil;
}
- (void)prepareRuntime:(NSDictionary *)packet completion:(void (^)(BOOL, NSString *))completion {
    NSString *error=nil;NSSize pixels=[self runtimeUIPixels];const auto before=[_ui owner];const BOOL wasEnabled=_ui.enabled;
    if(![_ui prepare:packet width:(uint32_t)pixels.width height:(uint32_t)pixels.height error:&error]){completion(NO,error);return;}
    const auto after=[_ui owner];const BOOL duplicate=wasEnabled&&_ui.enabled&&before.id==after.id&&before.generation==after.generation;
    if(_ui.enabled&&!duplicate){
        VRGameUIRenderPass *probe=[self newRuntimeUIPass:[_ui owner] error:&error];
        if(!probe){[self stopRuntimeUI];completion(NO,error?:@"게임 UI GPU를 준비하지 못했습니다.");return;}
        _uiDrawBlocked=YES;_uiSuspendedInput=YES;_uiInstallDeadline=0;_uiReady.reset();_uiReadyFrame.reset();_uiFrame.reset();[self retireRuntimeUIPass];[_ui block];[self clearKeys:YES];
    }else if(!_ui.enabled){[self retireRuntimeUIPass];_uiPass=nil;_uiFrame.reset();_uiReady.reset();_uiDrawBlocked=NO;}
    NSMutableDictionary *world=[packet mutableCopy];[world removeObjectForKey:@"ui"];
    [_runtime prepare:world completion:completion];
}
- (NSInteger)applyRuntimeFrame:(NSDictionary *)frame error:(NSString **)error {
    if(_ui.enabled){
        try {
            NSDictionary *world=VRGameUINativeJSON(gameuiruntime::stripWorld(VRGameUIJSON(frame)));
            NSInteger checked=[_runtime validateFrame:world error:error];if(checked<=0)return checked;
            NSInteger accepted=[_ui offer:frame error:error];return accepted<0?-1:0;
        }catch(const std::exception &failure){if(error)*error=[NSString stringWithUTF8String:failure.what()];return -1;}
    }
    const NSInteger result = [_runtime applyFrame:frame error:error];
    if (result == 1) {[self releaseParts:_draws];_draws=nil;_parts=nil;[self redraw];}
    return result;
}
- (void)installRuntimeUI {
    if(!_uiReady||!_uiReady->renderResources)return;
    const auto owner=_uiReady->renderResources->owner();
    if(![_ui current:_uiReadyFrame owner:owner]){_uiReady.reset();_uiReadyFrame.reset();return;}
    if(gameuibudget::processLedger().snapshot().poisoned){_uiReady.reset();[self reportRuntimeGPUFailure:@"게임 UI GPU 완료를 확인할 수 없습니다. 앱을 다시 실행하세요."];return;}
    const auto bytes=_uiReady->renderResources->plan->textureBytes;
    if(gameuibudget::processLedger().snapshot().gpuBytes+bytes>gameuibudget::MaxGPUBytes){[_ui blockUntilFrame:_uiReadyFrame->identity.frame];[self clearKeys:!self.window.keyWindow||self.window.miniaturized||self.window.attachedSheet!=nil];}
    _uiDrawBlocked=YES;[self retireRuntimeUIPass];
    if((_uiPass&&!_uiPass.retired)||gameuibudget::processLedger().snapshot().gpuBytes+bytes>gameuibudget::MaxGPUBytes){
        if(!_uiInstallDeadline)_uiInstallDeadline=NSProcessInfo.processInfo.systemUptime+9;
        if(NSProcessInfo.processInfo.systemUptime>=_uiInstallDeadline){[self reportRuntimeGPUFailure:@"게임 UI GPU 자원 해제를 확인하지 못했습니다. 앱을 다시 실행하세요."];return;}
        if(!_uiInstallRetry){_uiInstallRetry=YES;__weak VRViewport *weak=self;dispatch_after(dispatch_time(DISPATCH_TIME_NOW,16*NSEC_PER_MSEC),dispatch_get_main_queue(),^{VRViewport *view=weak;if(view){view->_uiInstallRetry=NO;[view installRuntimeUI];}});}return;
    }
    _uiInstallDeadline=0;_uiPass=nil;NSString *error=nil;VRGameUIRenderPass *pass=[self newRuntimeUIPass:owner error:&error];
    if(!pass){_uiReady.reset();[self reportRuntimeGPUFailure:error?:@"게임 UI GPU 준비 실패"];return;}
    _uiSmokeSample=self.runtimeUIProbe?gameuismoke::select(*_uiReady->renderResources->plan):std::nullopt;
    CGLContextObj previous=CGLGetCurrentContext();if(previous)CGLRetainContext(previous);
    BOOL current=!_gl||CGLSetCurrentContext(_gl.openGLContext.CGLContextObj)==kCGLNoError;
    const uint64_t uploadSerial=_gl?++_uiSerial:0;
    BOOL ok=current&&[pass upload:std::move(_uiReady->renderResources) generation:owner.generation uploadSerial:uploadSerial error:&error];
    _uiReady.reset();
    if(_gl&&pass.lastSubmittedSerial){GLsync fence=glFenceSync(GL_SYNC_GPU_COMMANDS_COMPLETE,0);glFlush();waitUIFence(pass,_gl.openGLContext.CGLContextObj,fence,uploadSerial,owner.generation,^(BOOL done,NSString *failure){if(!done){gameuibudget::processLedger().poison();}});}
    if(CGLSetCurrentContext(previous)!=kCGLNoError){gameuibudget::processLedger().poison();ok=NO;error=@"OpenGL UI context 복원 실패";}if(previous)CGLReleaseContext(previous);
    if(!ok){[pass retire];[self reportRuntimeGPUFailure:error?:@"게임 UI 업로드 실패"];return;}
    NSDictionary *world=VRGameUINativeJSON(_uiReadyFrame->world);
    if([_runtime applyFrame:world error:&error]!=1){[pass retire];[self reportRuntimeGPUFailure:error?:@"세계/UI 프레임 확정 실패"];return;}
    _uiPass=pass;_uiOwner=owner;_uiFrame=std::move(_uiReadyFrame);_uiDrawBlocked=NO;_uiFlight=0;
    [self releaseParts:_draws];_draws=nil;_parts=nil;[self redraw];
}
- (BOOL)cancelRuntime:(NSDictionary *)packet error:(NSString **)error {
    NSDictionary *token=_runtime.currentToken;BOOL matches=[packet[@"visitEpoch"] isEqual:token[@"visitEpoch"]]&&[packet[@"resourceRevision"] isEqual:token[@"resourceRevision"]];
    BOOL ok=[_runtime cancel:packet error:error];if(ok&&matches)[self stopRuntimeUI];return ok;
}
- (void)invalidateRuntime {
    [self stopRuntimeUI];
    [_runtime invalidate];
}
- (void)closeRuntime {
    [self stopRuntimeUI];
    [_runtime invalidateAll];
    ++_backendGeneration;
    _retirementReady = nil;
    [_retirementTimer invalidate]; _retirementTimer = nil;
    _retirementDeadline = 0;
}
- (void)markGPUFailure:(NSString *)message {
    _retirementError = message;
    if (!_recoveryBackend) _recoveryBackend = _backend;
    if (_failureNotified) return;
    _failureNotified = YES;
    const NSUInteger generation = _backendGeneration;
    __weak VRViewport *weak = self;
    // Upload and publication hooks must return before invalidating their
    // transaction. The queued notification also covers hidden/zero-actor views.
    dispatch_async(dispatch_get_main_queue(), ^{
        VRViewport *view = weak;
        if (!view || view->_backendGeneration != generation || !view->_retirementError) return;
        [view reportRuntimeGPUFailure:view->_retirementError];
        if (view.graphicsFailed) view.graphicsFailed(view->_retirementError);
    });
}
- (void)reportRuntimeGPUFailure:(NSString *)message {
    [self markGPUFailure:message];
    [self stopRuntimeUI];[self clearKeys:YES];
    NSDictionary *token = _runtime.currentToken;
    [_runtime invalidate];
    if (token && ![_reportedFailureToken isEqual:token]) {
        _reportedFailureToken = token;
        if (self.runtimeFailed) self.runtimeFailed(token, message);
    }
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
    if (_playing || _runtime.hasPublishedFrame) {
        camera.game = true;
        V3 p = _runtime.hasPublishedFrame ? xyz(_runtime.cameraFocus) : [self model:_actor].columns[3].xyz;
        camera.pivot = {p.x * .78f, .6f + p.y * .34f, p.z * .78f};
    }
    return camera;
}
- (Mat)camera {
    return nativeMatrix([self currentCamera].matrix(self.aspect));
}
- (std::string_view)theme {
    return [(_runtime.hasPublishedFrame ? _runtime.theme : _scene[@"theme"]) UTF8String] ?: "grove";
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
- (void)eachDraw:(void (^)(DrawPart *, Mat, float))draw {
    struct Item { DrawPart *part; Mat model; float selected; };
    std::vector<Item> items;
    std::vector<viewportalpha::SortEntry> order;
    const auto camera=[self currentCamera];
    const auto axes=camera.axes();
    const auto eye=editorview::add(camera.pivot,axes.back,camera.distance(self.aspect));
    const auto add=[&](DrawPart *part,Mat model,float selected){
        const size_t index=items.size();items.push_back({part,model,selected});
        const auto c=part->bounds.center();
        V4 world=simd_mul(model,(V4){c[0],c[1],c[2],1});
        const editorview::Vec relative={world.x-eye[0],world.y-eye[1],world.z-eye[2]};
        const auto mode=static_cast<viewportalpha::Mode>(part.alphaMode);
        order.push_back({index,mode,-editorview::dot(relative,axes.back)});
    };
    if (_runtime.hasPublishedFrame) {
        NSArray<DrawPart *> *resources = _runtime.resources;
        for (NSDictionary *item in _runtime.draws) {
            const NSUInteger index = [item[@"resource"] unsignedIntegerValue];
            DrawPart *part = resources[index];
            if (!part.count) continue;
            Mat matrix; memcpy(&matrix, [item[@"matrix"] bytes], sizeof(matrix));
            add(part,matrix,0);
        }
    } else {
        for (DrawPart *part in _draws) if ([self visible:part])
            add(part,[self model:part.key],float(!_playing && [part.key isEqual:_selected]));
    }
    viewportalpha::sortDraws(order);
    for(const auto &entry:order){const auto &item=items[entry.index];draw(item.part,item.model,item.selected);}
}
- (void)mtkView:(MTKView *)view drawableSizeWillChange:(CGSize)size {
    [self resizeRuntimeUI:NSMakeSize(floor(size.width),floor(size.height))];
}
- (void)drawGuide:(const editorview::Vertices &)vertices
            metal:(id<MTLRenderCommandEncoder>)encoder
        primitive:(MTLPrimitiveType)primitive
           matrix:(Mat)transform {
    if (vertices.empty())
        return;
    Uniform u{};u.mvp=transform;u.model=matrix_identity_float4x4;u.normal=matrix_identity_float4x4;
    [encoder setVertexBytes:vertices.data() length:vertices.size() * sizeof(editorview::Vertex) atIndex:0];
    [encoder setVertexBytes:&u length:sizeof(u) atIndex:1];
    [encoder setFragmentBytes:&u length:sizeof(u) atIndex:1];
    [encoder setFragmentTexture:_whiteBaseColorTexture atIndex:0];
    [encoder setFragmentTexture:_whiteBaseColorTexture atIndex:1];
    [encoder setFragmentTexture:_whiteBaseColorTexture atIndex:2];
    [encoder setFragmentSamplerState:_materialSampler atIndex:0];
    [encoder drawPrimitives:primitive vertexStart:0 vertexCount:vertices.size()];
}
- (void)drawGuide:(const editorview::Vertices &)vertices gl:(GLenum)primitive matrix:(Mat)transform {
    if (vertices.empty())
        return;
    glUniformMatrix4fv(_mvp, 1, GL_FALSE, (float *)&transform);
    glUniform1f(_tint, 0);
    glUniform1f(_pbrUniform,0);
    glDisableVertexAttribArray(2);glVertexAttrib3f(2,0,1,0);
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
    if (_retirementError || (_ui.enabled&&(_uiDrawBlocked||!_uiFrame||_uiFlight))) return;
    MTLRenderPassDescriptor *pass = view.currentRenderPassDescriptor;
    id<CAMetalDrawable> drawable = view.currentDrawable;
    if (!pass || !drawable)
        return;
    id<MTLCommandBuffer> cmd = [_queue commandBuffer];
    if (!cmd) {
        [self reportRuntimeGPUFailure:@"Metal 그리기 작업을 만들지 못했습니다."];
        return;
    }
    Mat camera = [self camera];
    const auto cameraData=[self currentCamera];const auto cameraAxes=cameraData.axes();
    const auto cameraEye=editorview::add(cameraData.pivot,cameraAxes.back,cameraData.distance(self.aspect));
    const float lightLength=std::sqrt(.9f*.9f+1.75f*1.75f+.65f*.65f);
    const std::array<float,4> lightDirection={-.9f/lightLength,1.75f/lightLength,.65f/lightLength,0};
    std::vector<runtimecatalog::ResolvedLight> renderLights;
    if(_runtime.hasPublishedFrame){for(NSDictionary *entry in _runtime.lights)renderLights.push_back(resolvedLightDictionary(entry));}
    else for(const auto &source:_authoredLights){NSString *key=[NSString stringWithUTF8String:source.objectId.c_str()];if([_hidden containsObject:key])continue;renderLights.push_back(runtimecatalog::resolveLight(source,sharedMatrix([self model:key])));}
    editorview::DirectionalShadowCamera shadowCamera;const auto caster=std::find_if(renderLights.begin(),renderLights.end(),[](const auto &light){return light.kind=="directional"&&light.castShadow;});
    if(caster!=renderLights.end()){
        std::vector<editorview::ShadowBounds> shadowBounds;
        if(_runtime.hasPublishedFrame){NSArray<DrawPart *> *runtimeResources=_runtime.resources;for(NSDictionary *entry in _runtime.draws){const NSUInteger index=[entry[@"resource"] unsignedIntegerValue];if(index>=runtimeResources.count)continue;DrawPart *part=runtimeResources[index];if(part.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Blend))continue;Mat model;memcpy(&model,[entry[@"matrix"] bytes],sizeof(model));shadowBounds.push_back({part->bounds,sharedMatrix(model)});}}
        else for(DrawPart *part in _draws)if([self visible:part]&&part.alphaMode!=static_cast<NSInteger>(viewportalpha::Mode::Blend))shadowBounds.push_back({part->bounds,sharedMatrix([self model:part.key])});
        shadowCamera=editorview::fitDirectionalShadowCamera(caster->direction,shadowBounds,caster->shadowResolution);
        if(shadowCamera.valid){
            if(!_shadowTexture||_shadowTexture.width!=static_cast<NSUInteger>(caster->shadowResolution)){MTLTextureDescriptor *descriptor=[MTLTextureDescriptor texture2DDescriptorWithPixelFormat:MTLPixelFormatDepth32Float width:caster->shadowResolution height:caster->shadowResolution mipmapped:NO];descriptor.usage=MTLTextureUsageRenderTarget|MTLTextureUsageShaderRead;descriptor.storageMode=MTLStorageModePrivate;_shadowTexture=[view.device newTextureWithDescriptor:descriptor];}
            if(!_shadowTexture){[self reportRuntimeGPUFailure:@"Metal 그림자 깊이 맵을 만들지 못했습니다."];return;}
            MTLRenderPassDescriptor *shadowPass=[MTLRenderPassDescriptor renderPassDescriptor];shadowPass.depthAttachment.texture=_shadowTexture;shadowPass.depthAttachment.loadAction=MTLLoadActionClear;shadowPass.depthAttachment.storeAction=MTLStoreActionStore;shadowPass.depthAttachment.clearDepth=1;
            id<MTLRenderCommandEncoder> shadowEncoder=[cmd renderCommandEncoderWithDescriptor:shadowPass];if(!shadowEncoder){[self reportRuntimeGPUFailure:@"Metal 그림자 그리기 작업을 만들지 못했습니다."];return;}
            [shadowEncoder setDepthStencilState:_shadowDepth];[shadowEncoder setDepthBias:1.0f slopeScale:1.0f clamp:0.0f];
            [self eachDraw:^(DrawPart *p,Mat model,float selected){(void)selected;if(!p.metal||p.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Blend))return;const BOOL masked=p.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Mask);[shadowEncoder setRenderPipelineState:masked?_shadowMaskPipeline:_shadowPipeline];Uniform u{};u.pbr=p.pbr?1:0;u.hasTexture=p.baseColorTextureID.length?1:0;u.hasNormalMap=p.normalTextureID.length?1:0;u.hasMetalRoughnessMap=p.metalRoughnessTextureID.length?1:0;u.alpha[1]=p.alphaCutoff;u.model=model;u.shadowMatrix=nativeMatrix(shadowCamera.viewProjection);[shadowEncoder setVertexBuffer:p.metal offset:0 atIndex:0];[shadowEncoder setVertexBytes:&u length:sizeof(u) atIndex:1];if(masked){[shadowEncoder setFragmentBytes:&u length:sizeof(u) atIndex:1];[shadowEncoder setFragmentTexture:(p.metalTexture?:_whiteBaseColorTexture) atIndex:0];[shadowEncoder setFragmentSamplerState:_materialSampler atIndex:0];}if(p.indexCount)[shadowEncoder drawIndexedPrimitives:MTLPrimitiveTypeTriangle indexCount:p.indexCount indexType:MTLIndexTypeUInt32 indexBuffer:p.metalIndices indexBufferOffset:0];else [shadowEncoder drawPrimitives:MTLPrimitiveTypeTriangle vertexStart:0 vertexCount:p.count];}];
            [shadowEncoder endEncoding];
        }
    }
    const Mat shadowMatrix=shadowCamera.valid?nativeMatrix(shadowCamera.viewProjection):matrix_identity_float4x4;const std::array<float,4> shadowParams={shadowCamera.valid?shadowCamera.texelWorldSize*1.5f:0.f,.0008f,shadowCamera.valid?1.f:0.f,0.f};
    id<MTLRenderCommandEncoder> enc=[cmd renderCommandEncoderWithDescriptor:pass];
    if(!enc){[self reportRuntimeGPUFailure:@"Metal 그리기 작업을 만들지 못했습니다."];return;}
    [enc setRenderPipelineState:_pipeline];[enc setDepthStencilState:nil];
    [self drawGuide:editorview::sky([self theme]) metal:enc primitive:MTLPrimitiveTypeTriangle matrix:matrix_identity_float4x4];
    [enc setDepthStencilState:_depth];
    if (_wireframeEnabled && !_playing && !_runtime.hasPublishedFrame)[enc setTriangleFillMode:MTLTriangleFillModeLines];
    [self eachDraw:^(DrawPart *p, Mat model, float selected) {
        if (p.metal) {
            const BOOL blended=p.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Blend);
            [enc setRenderPipelineState:blended?_blendPipeline:_pipeline];
            [enc setDepthStencilState:blended?_blendDepth:_depth];
            Uniform u{};u.mvp=simd_mul(camera,model);u.selected=selected;u.pbr=p.pbr?1:0;u.roughness=p.roughness;u.metalness=p.metalness;u.hasTexture=p.baseColorTextureID.length?1:0;u.hasNormalMap=p.normalTextureID.length?1:0;u.hasMetalRoughnessMap=p.metalRoughnessTextureID.length?1:0;
            u.alpha[0]=static_cast<float>(p.alphaMode);u.alpha[1]=p.alphaCutoff;
            u.model=model;u.normal=nativeMatrix(editorview::normalMatrix(sharedMatrix(model)));u.shadowMatrix=shadowMatrix;std::memcpy(u.shadowParams,shadowParams.data(),sizeof(u.shadowParams));
            u.camera[0]=cameraEye[0];u.camera[1]=cameraEye[1];u.camera[2]=cameraEye[2];u.camera[3]=1;
            std::memcpy(u.light,lightDirection.data(),sizeof(lightDirection));
             const auto environment=editorview::hemisphereEnvironment([self theme]);
             for(size_t axis=0;axis<3;++axis){u.environmentSky[axis]=environment.sky[axis];u.environmentGround[axis]=environment.ground[axis];}
             u.environmentSky[3]=u.environmentGround[3]=1;
            fillAuthoredLights(u,renderLights);
            [enc setVertexBuffer:p.metal offset:0 atIndex:0];
            [enc setVertexBytes:&u length:sizeof(u) atIndex:1];
            [enc setFragmentBytes:&u length:sizeof(u) atIndex:1];
            [enc setFragmentTexture:(p.metalTexture?:_whiteBaseColorTexture) atIndex:0];[enc setFragmentTexture:(p.normalMetalTexture?:_whiteBaseColorTexture) atIndex:1];[enc setFragmentTexture:(p.metalRoughnessMetalTexture?:_whiteBaseColorTexture) atIndex:2];[enc setFragmentTexture:_shadowTexture atIndex:3];[enc setFragmentSamplerState:_materialSampler atIndex:0];[enc setFragmentSamplerState:_shadowSampler atIndex:1];
            if(p.indexCount)[enc drawIndexedPrimitives:MTLPrimitiveTypeTriangle indexCount:p.indexCount indexType:MTLIndexTypeUInt32 indexBuffer:p.metalIndices indexBufferOffset:0];
            else [enc drawPrimitives:MTLPrimitiveTypeTriangle vertexStart:0 vertexCount:p.count];
        }
    }];
    if (!_playing && !_runtime.hasPublishedFrame) {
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
    VRGameUIRenderPass *uiPass=_ui.enabled?_uiPass:nil;
    auto uiFrame=_uiFrame;auto uiOwner=_uiOwner;
    const uint64_t uiSerial=uiPass?++_uiSerial:0;
    NSString *uiError=nil;BOOL uiOK=!uiPass||[uiPass encodeMetal:enc generation:uiOwner.generation serial:uiSerial error:&uiError];
    if(uiPass)_uiFlight=uiSerial;
    [enc endEncoding];
    // This separate diagnostic samples the authored UI pass, never the world
    // centre pixel. Missing safe targets stay failures instead of false PASS.
    auto uiEvidence=uiPass&&self.runtimeUIProbe?std::make_shared<gameuismoke::Evidence>(uiFrame->identity):nullptr;
    const auto uiSample=_uiSmokeSample;
    id<MTLBuffer> uiPixel=nil;BOOL uiCopy=NO;
    if(uiEvidence&&uiSample&&uiOK){
        uiPixel=[view.device newBufferWithLength:256 options:MTLResourceStorageModeShared];
        if(uiPixel){id<MTLBlitCommandEncoder> copy=[cmd blitCommandEncoder];if(copy){
            [copy copyFromTexture:drawable.texture sourceSlice:0 sourceLevel:0 sourceOrigin:MTLOriginMake(uiSample->x,uiSample->y,0)
                sourceSize:MTLSizeMake(1,1,1) toBuffer:uiPixel destinationOffset:0 destinationBytesPerRow:256 destinationBytesPerImage:256];
            [copy endEncoding];uiCopy=YES;
        }}
    }
    void (^probe)(BOOL) = self.probe;
    if (probe && (_draws.count || _runtime.hasPublishedFrame)) {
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
    if(uiPass){
        auto completed=std::make_shared<std::array<bool,2>>(std::array<bool,2>{false,false});
        __weak VRViewport *weakUI=self;
        void (^publish)(void)=^{VRViewport *viewport=weakUI;if(viewport&&(*completed)[0]&&(*completed)[1]&&uiOK&&[viewport presentedRuntimeUI:uiFrame owner:uiOwner]){
            if(uiEvidence&&viewport.runtimeUIProbe){uiEvidence->presented(uiFrame->identity);auto flat=uiFrame->world;flat["ui"]=uiFrame->ui;
                viewport.runtimeUIProbe(uiEvidence->result()==gameuismoke::Result::Passed,VRGameUINativeJSON(flat));}
        }};
        [drawable addPresentedHandler:^(id<MTLDrawable> shown){BOOL displayed=shown.presentedTime>0;dispatch_async(dispatch_get_main_queue(),^{(*completed)[1]=displayed;publish();});}];
            const BOOL uiBGRA=view.colorPixelFormat==MTLPixelFormatBGRA8Unorm||view.colorPixelFormat==MTLPixelFormatBGRA8Unorm_sRGB;
        [cmd addCompletedHandler:^(id<MTLCommandBuffer> finished){BOOL known=finished.status==MTLCommandBufferStatusCompleted;
            BOOL sampled=NO;if(known&&uiCopy&&uiPixel&&uiSample){const uint8_t *p=(const uint8_t *)uiPixel.contents;
                sampled=p&&gameuismoke::matches(*uiSample,{p[uiBGRA?2:0],p[1],p[uiBGRA?0:2],p[3]});}
            dispatch_async(dispatch_get_main_queue(),^{
            if(uiEvidence)uiEvidence->readback(uiFrame->identity,sampled);
            NSString *error=nil;BOOL ok=[uiPass completedThrough:uiSerial generation:uiOwner.generation known:known error:&error];
            VRViewport *viewport=weakUI;if(viewport&&viewport->_uiFlight==uiSerial)viewport->_uiFlight=0;
            (*completed)[0]=ok;if(!ok&&viewport)[viewport reportRuntimeGPUFailure:error?:@"게임 UI Metal 작업 실패"];publish();[viewport installRuntimeUI];
        });}];
    }
    if(uiOK)[cmd presentDrawable:drawable];
    _lastGPUCommand = cmd;
    const NSUInteger generation = _backendGeneration;
    __weak VRViewport *weak = self;
    [cmd addCompletedHandler:^(id<MTLCommandBuffer> completed) {
        if (completed.status != MTLCommandBufferStatusError) return;
        NSString *failure = completed.error.localizedDescription ?: @"Metal 그리기 작업이 실패했습니다.";
        dispatch_async(dispatch_get_main_queue(), ^{
            VRViewport *viewport = weak;
            if (viewport && viewport->_backendGeneration == generation)
                [viewport reportRuntimeGPUFailure:failure];
        });
    }];
    [cmd commit];
    if(!uiOK)[self reportRuntimeGPUFailure:uiError?:@"게임 UI Metal 그리기 실패"];
}
- (void)drawGL {
    if (!_gl.window || !_program || _retirementError || (_ui.enabled&&(_uiDrawBlocked||!_uiFrame||_uiFlight)))
        return;
    if (_gl.openGLContext.view != _gl)
        [_gl.openGLContext setView:_gl];
    [_gl.openGLContext makeCurrentContext];
    [_gl.openGLContext update];
    glEnable(GL_FRAMEBUFFER_SRGB);
    NSRect bounds = [_gl convertRectToBacking:_gl.bounds];
    glViewport(0, 0, bounds.size.width, bounds.size.height);
    glEnable(GL_DEPTH_TEST);
    glDisable(GL_BLEND);
    glDepthMask(GL_TRUE);
    glClearColor(viewportalpha::srgbToLinear(.40f), viewportalpha::srgbToLinear(.54f), viewportalpha::srgbToLinear(.57f), 1);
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
    if (_wireframeEnabled && !_playing && !_runtime.hasPublishedFrame)
        glPolygonMode(GL_FRONT_AND_BACK, GL_LINE);
    const auto cameraData=[self currentCamera];const auto cameraAxes=cameraData.axes();
    const auto cameraEye=editorview::add(cameraData.pivot,cameraAxes.back,cameraData.distance(self.aspect));
    const float lightLength=std::sqrt(.9f*.9f+1.75f*1.75f+.65f*.65f);
    const std::array<float,3> lightDirection={-.9f/lightLength,1.75f/lightLength,.65f/lightLength};
    std::vector<runtimecatalog::ResolvedLight> renderLights;
    if(_runtime.hasPublishedFrame){for(NSDictionary *entry in _runtime.lights)renderLights.push_back(resolvedLightDictionary(entry));}
    else for(const auto &source:_authoredLights){NSString *key=[NSString stringWithUTF8String:source.objectId.c_str()];if([_hidden containsObject:key])continue;renderLights.push_back(runtimecatalog::resolveLight(source,sharedMatrix([self model:key])));}
    editorview::DirectionalShadowCamera shadowCamera;const auto caster=std::find_if(renderLights.begin(),renderLights.end(),[](const auto &light){return light.kind=="directional"&&light.castShadow;});
    if(caster!=renderLights.end()){
        std::vector<editorview::ShadowBounds> shadowBounds;
        if(_runtime.hasPublishedFrame){NSArray<DrawPart *> *runtimeResources=_runtime.resources;for(NSDictionary *entry in _runtime.draws){const NSUInteger index=[entry[@"resource"] unsignedIntegerValue];if(index>=runtimeResources.count)continue;DrawPart *part=runtimeResources[index];if(part.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Blend))continue;Mat model;memcpy(&model,[entry[@"matrix"] bytes],sizeof(model));shadowBounds.push_back({part->bounds,sharedMatrix(model)});}}
        else for(DrawPart *part in _draws)if([self visible:part]&&part.alphaMode!=static_cast<NSInteger>(viewportalpha::Mode::Blend))shadowBounds.push_back({part->bounds,sharedMatrix([self model:part.key])});
        shadowCamera=editorview::fitDirectionalShadowCamera(caster->direction,shadowBounds,caster->shadowResolution);
        if(shadowCamera.valid){
            if(!_glShadowTexture)glGenTextures(1,&_glShadowTexture);if(!_glShadowFBO)glGenFramebuffers(1,&_glShadowFBO);
            glBindTexture(GL_TEXTURE_2D,_glShadowTexture);if(_glShadowResolution!=caster->shadowResolution){glTexImage2D(GL_TEXTURE_2D,0,GL_DEPTH_COMPONENT24,caster->shadowResolution,caster->shadowResolution,0,GL_DEPTH_COMPONENT,GL_FLOAT,nullptr);_glShadowResolution=caster->shadowResolution;}
            glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_LINEAR);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_COMPARE_MODE,GL_COMPARE_REF_TO_TEXTURE);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_COMPARE_FUNC,GL_LEQUAL);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_S,GL_CLAMP_TO_BORDER);glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_WRAP_T,GL_CLAMP_TO_BORDER);const GLfloat whiteBorder[4]={1,1,1,1};glTexParameterfv(GL_TEXTURE_2D,GL_TEXTURE_BORDER_COLOR,whiteBorder);
            glBindFramebuffer(GL_FRAMEBUFFER,_glShadowFBO);glFramebufferTexture2D(GL_FRAMEBUFFER,GL_DEPTH_ATTACHMENT,GL_TEXTURE_2D,_glShadowTexture,0);glDrawBuffer(GL_NONE);glReadBuffer(GL_NONE);
            if(glCheckFramebufferStatus(GL_FRAMEBUFFER)!=GL_FRAMEBUFFER_COMPLETE){glBindFramebuffer(GL_FRAMEBUFFER,0);[self reportRuntimeGPUFailure:@"OpenGL 그림자 깊이 맵을 준비하지 못했습니다."];return;}
            GLint previousDepthFunction=GL_LESS,previousPolygonMode[2]={GL_FILL,GL_FILL};glGetIntegerv(GL_DEPTH_FUNC,&previousDepthFunction);glGetIntegerv(GL_POLYGON_MODE,previousPolygonMode);
            glViewport(0,0,caster->shadowResolution,caster->shadowResolution);glEnable(GL_DEPTH_TEST);glDepthFunc(GL_LEQUAL);glDepthMask(GL_TRUE);glPolygonMode(GL_FRONT_AND_BACK,GL_FILL);glEnable(GL_POLYGON_OFFSET_FILL);glPolygonOffset(1.f,1.f);glColorMask(GL_FALSE,GL_FALSE,GL_FALSE,GL_FALSE);glClearDepth(1);glClear(GL_DEPTH_BUFFER_BIT);glUseProgram(_glShadowProgram);glBindVertexArray(_vao);
            const auto shadowMatrix=nativeMatrix(shadowCamera.viewProjection);glUniformMatrix4fv(glGetUniformLocation(_glShadowProgram,"shadowMatrix"),1,GL_FALSE,(const GLfloat *)&shadowMatrix);const GLint modelLocation=glGetUniformLocation(_glShadowProgram,"model"),alphaTestLocation=glGetUniformLocation(_glShadowProgram,"alphaTest"),cutoffLocation=glGetUniformLocation(_glShadowProgram,"alphaCutoff"),baseMapLocation=glGetUniformLocation(_glShadowProgram,"baseColorMap");glUniform1i(baseMapLocation,0);
            [self eachDraw:^(DrawPart *p,Mat model,float selected){(void)selected;if(!p.gl||p.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Blend))return;const BOOL masked=p.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Mask),textured=p.baseColorTextureID.length||p.normalTextureID.length||p.metalRoughnessTextureID.length;const GLsizei stride=static_cast<GLsizei>((textured?11:p.pbr?9:6)*sizeof(float));glUniformMatrix4fv(modelLocation,1,GL_FALSE,(const GLfloat *)&model);glUniform1f(alphaTestLocation,masked?1.f:0.f);glUniform1f(cutoffLocation,p.alphaCutoff);glBindBuffer(GL_ARRAY_BUFFER,p.gl);glEnableVertexAttribArray(0);glVertexAttribPointer(0,3,GL_FLOAT,GL_FALSE,stride,(void *)0);if(textured){glEnableVertexAttribArray(3);glVertexAttribPointer(3,2,GL_FLOAT,GL_FALSE,stride,(void *)36);}else{glDisableVertexAttribArray(3);glVertexAttrib2f(3,0,0);}glActiveTexture(GL_TEXTURE0);glBindTexture(GL_TEXTURE_2D,p.glTexture);if(p.indexCount){glBindBuffer(GL_ELEMENT_ARRAY_BUFFER,p.glIndices);glDrawElements(GL_TRIANGLES,(GLsizei)p.indexCount,GL_UNSIGNED_INT,(void *)0);}else{glBindBuffer(GL_ELEMENT_ARRAY_BUFFER,0);glDrawArrays(GL_TRIANGLES,0,(GLsizei)p.count);}}];
            glColorMask(GL_TRUE,GL_TRUE,GL_TRUE,GL_TRUE);glDisable(GL_POLYGON_OFFSET_FILL);glBindFramebuffer(GL_FRAMEBUFFER,0);glDrawBuffer(GL_BACK);glReadBuffer(GL_BACK);glViewport(0,0,bounds.size.width,bounds.size.height);glDepthFunc(static_cast<GLenum>(previousDepthFunction));glPolygonMode(GL_FRONT_AND_BACK,static_cast<GLenum>(previousPolygonMode[0]));glUseProgram(_program);glBindVertexArray(_vao);
        }
    }
    const editorview::Matrix shadowMatrix=shadowCamera.valid?shadowCamera.viewProjection:editorview::identity;const std::array<float,4> shadowParams={shadowCamera.valid?shadowCamera.texelWorldSize*1.5f:0.f,.0008f,shadowCamera.valid?1.f:0.f,0.f};
    Uniform lightUniform{};fillAuthoredLights(lightUniform,renderLights);
    glUniformMatrix4fv(_shadowMatrixUniform,1,GL_FALSE,shadowMatrix.data());glUniform4fv(_shadowParamsUniform,1,shadowParams.data());glUniform1i(_shadowMapUniform,3);glActiveTexture(GL_TEXTURE3);glBindTexture(GL_TEXTURE_2D,_glShadowTexture);glActiveTexture(GL_TEXTURE0);
    [self eachDraw:^(DrawPart *p, Mat model, float selected) {
        if (p.gl) {
            const BOOL blended=p.alphaMode==static_cast<NSInteger>(viewportalpha::Mode::Blend);
            if(blended){glEnable(GL_BLEND);glBlendFunc(GL_SRC_ALPHA,GL_ONE_MINUS_SRC_ALPHA);glDepthMask(GL_FALSE);}
            else {glDisable(GL_BLEND);glDepthMask(GL_TRUE);}
            Mat transform = simd_mul(camera, model);
            Mat normal=nativeMatrix(editorview::normalMatrix(sharedMatrix(model)));
            glUniformMatrix4fv(_mvp, 1, GL_FALSE, (float *)&transform);
            glUniform1f(_tint, selected);
            glUniformMatrix4fv(_modelUniform,1,GL_FALSE,(float *)&model);glUniformMatrix4fv(_normalUniform,1,GL_FALSE,(float *)&normal);
            glUniform1f(_pbrUniform,p.pbr?1:0);glUniform1f(_roughnessUniform,p.roughness);glUniform1f(_metalnessUniform,p.metalness);
            glUniform1f(_alphaModeUniform,static_cast<float>(p.alphaMode));glUniform1f(_alphaCutoffUniform,p.alphaCutoff);
            glUniform3fv(_cameraUniform,1,cameraEye.data());glUniform3fv(_lightUniform,1,lightDirection.data());
            const auto environment=editorview::hemisphereEnvironment([self theme]);
            glUniform3fv(_environmentSkyUniform,1,environment.sky.data());glUniform3fv(_environmentGroundUniform,1,environment.ground.data());
            glUniform1f(_authoredLightCountUniform,lightUniform.authoredLightCount[0]);glUniform4fv(_authoredLightsUniform,32,reinterpret_cast<const GLfloat *>(lightUniform.authoredLights));
            glBindBuffer(GL_ARRAY_BUFFER, p.gl);
            const BOOL textured=p.baseColorTextureID.length>0||p.normalTextureID.length>0||p.metalRoughnessTextureID.length>0;
            const GLsizei stride=static_cast<GLsizei>((textured?11:p.pbr?9:6)*sizeof(float));
            glEnableVertexAttribArray(0);
            glVertexAttribPointer(0, 3, GL_FLOAT, GL_FALSE, stride, (void *)0);
            glEnableVertexAttribArray(1);
            glVertexAttribPointer(1, 3, GL_FLOAT, GL_FALSE, stride, (void *)12);
            if(p.pbr){glEnableVertexAttribArray(2);glVertexAttribPointer(2,3,GL_FLOAT,GL_FALSE,stride,(void *)24);}
            else {glDisableVertexAttribArray(2);glVertexAttrib3f(2,0,1,0);}
            if(textured){glEnableVertexAttribArray(3);glVertexAttribPointer(3,2,GL_FLOAT,GL_FALSE,stride,(void *)36);}
            else {glDisableVertexAttribArray(3);glVertexAttrib2f(3,0,0);}
            glActiveTexture(GL_TEXTURE0);glBindTexture(GL_TEXTURE_2D,p.glTexture);glUniform1f(_hasBaseColorTextureUniform,p.baseColorTextureID.length?1:0);glUniform1i(_baseColorTextureUniform,0);
            glActiveTexture(GL_TEXTURE1);glBindTexture(GL_TEXTURE_2D,p.glNormalTexture);glUniform1f(_hasNormalMapUniform,p.normalTextureID.length?1:0);glUniform1i(_normalMapUniform,1);
            glActiveTexture(GL_TEXTURE2);glBindTexture(GL_TEXTURE_2D,p.glMetalRoughnessTexture);glUniform1f(_hasMetalRoughnessMapUniform,p.metalRoughnessTextureID.length?1:0);glUniform1i(_metalRoughnessMapUniform,2);
            glActiveTexture(GL_TEXTURE0);
            if(p.indexCount){glBindBuffer(GL_ELEMENT_ARRAY_BUFFER,p.glIndices);glDrawElements(GL_TRIANGLES,(GLsizei)p.indexCount,GL_UNSIGNED_INT,(void *)0);}
            else {glBindBuffer(GL_ELEMENT_ARRAY_BUFFER,0);glDrawArrays(GL_TRIANGLES, 0, (GLsizei)p.count);}
        }
    }];
    glDisable(GL_BLEND);
    glDepthMask(GL_TRUE);
    glPolygonMode(GL_FRONT_AND_BACK, GL_FILL);
    if (!_playing && !_runtime.hasPublishedFrame) {
        DrawPart *p = [self selectedPart];
        if (p)
            [self drawGuide:editorview::selectionCorners(p->bounds)
                         gl:GL_LINES
                     matrix:simd_mul(camera, [self model:p.key])];
        [self drawGuide:editorview::axesGuide(_editCamera, self.bounds.size.width, self.bounds.size.height)
                     gl:GL_LINES
                 matrix:matrix_identity_float4x4];
    }
    VRGameUIRenderPass *uiPass=_ui.enabled?_uiPass:nil;auto uiFrame=_uiFrame;auto uiOwner=_uiOwner;
    uint64_t uiSerial=uiPass?++_uiSerial:0;NSString *uiError=nil;
    BOOL uiOK=!uiPass||[uiPass drawGLGeneration:uiOwner.generation serial:uiSerial error:&uiError];
    if(uiPass)_uiFlight=uiSerial;
    auto uiEvidence=uiPass&&self.runtimeUIProbe?std::make_shared<gameuismoke::Evidence>(uiFrame->identity):nullptr;
    if(uiEvidence){BOOL sampled=NO;if(_uiSmokeSample&&uiOK){
        GLint buffer=0,alignment=0,row=0,skipRows=0,skipPixels=0;
        glGetIntegerv(GL_PIXEL_PACK_BUFFER_BINDING,&buffer);glGetIntegerv(GL_PACK_ALIGNMENT,&alignment);glGetIntegerv(GL_PACK_ROW_LENGTH,&row);glGetIntegerv(GL_PACK_SKIP_ROWS,&skipRows);glGetIntegerv(GL_PACK_SKIP_PIXELS,&skipPixels);
        glBindBuffer(GL_PIXEL_PACK_BUFFER,0);glPixelStorei(GL_PACK_ALIGNMENT,1);glPixelStorei(GL_PACK_ROW_LENGTH,0);glPixelStorei(GL_PACK_SKIP_ROWS,0);glPixelStorei(GL_PACK_SKIP_PIXELS,0);
        std::array<uint8_t,4> rgba{};glReadPixels(_uiSmokeSample->x,(GLint)bounds.size.height-1-_uiSmokeSample->y,1,1,GL_RGBA,GL_UNSIGNED_BYTE,rgba.data());
        const BOOL readOK=glGetError()==GL_NO_ERROR;
        sampled=readOK&&gameuismoke::matches(*_uiSmokeSample,rgba);uiOK=uiOK&&readOK;
        glBindBuffer(GL_PIXEL_PACK_BUFFER,buffer);glPixelStorei(GL_PACK_ALIGNMENT,alignment);glPixelStorei(GL_PACK_ROW_LENGTH,row);glPixelStorei(GL_PACK_SKIP_ROWS,skipRows);glPixelStorei(GL_PACK_SKIP_PIXELS,skipPixels);
        const BOOL restored=glGetError()==GL_NO_ERROR;sampled=sampled&&restored;uiOK=uiOK&&restored;
    }uiEvidence->readback(uiFrame->identity,sampled);}
    if (self.probe && (_draws.count || _runtime.hasPublishedFrame)) {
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
    // Deleting a VBO does not prove that queued draws released its storage.
    // Keep the publication fence until a later nonblocking retirement poll.
    if (_lastGLFence && _lastGLFence != _retiredGLFence) glDeleteSync(_lastGLFence);
    _lastGLFence = glFenceSync(GL_SYNC_GPU_COMMANDS_COMPLETE, 0);
    if (!_lastGLFence) _unfencedGLFailure = YES;
    const GLenum drawError = glGetError();
    GLsync uiFence=uiPass?glFenceSync(GL_SYNC_GPU_COMMANDS_COMPLETE,0):nullptr;
    glFlush();
    if(uiOK)[_gl.openGLContext flushBuffer];
    const BOOL swapped=uiOK&&glGetError()==GL_NO_ERROR;
    if(uiPass){__weak VRViewport *weak=self;waitUIFence(uiPass,_gl.openGLContext.CGLContextObj,uiFence,uiSerial,uiOwner.generation,^(BOOL ok,NSString *error){
        VRViewport *viewport=weak;if(!viewport)return;if(viewport->_uiFlight==uiSerial)viewport->_uiFlight=0;
        if(ok&&swapped){if([viewport presentedRuntimeUI:uiFrame owner:uiOwner]&&uiEvidence&&viewport.runtimeUIProbe){
            uiEvidence->presented(uiFrame->identity);auto flat=uiFrame->world;flat["ui"]=uiFrame->ui;
            viewport.runtimeUIProbe(uiEvidence->result()==gameuismoke::Result::Passed,VRGameUINativeJSON(flat));
        }}else [viewport reportRuntimeGPUFailure:error?:uiError?:@"게임 UI OpenGL 게시 실패"];
        [viewport installRuntimeUI];
    });}
    if (!_lastGLFence || drawError != GL_NO_ERROR)
        [self reportRuntimeGPUFailure:@"OpenGL 그리기 작업을 완료하지 못했습니다."];
}
- (void)resizeSubviewsWithOldSize:(NSSize)old {
    [super resizeSubviewsWithOldSize:old];
    [self resizeRuntimeUI:[self runtimeUIPixels]];
    [self redraw];
}
- (void)viewDidChangeBackingProperties {
    [super viewDidChangeBackingProperties];
    if(_gl){[_gl.openGLContext update];[self resizeRuntimeUI:[self runtimeUIPixels]];}
    [self redraw];
}
- (void)mouseDown:(NSEvent *)e {
    [self.window makeFirstResponder:self];
    _mouse = e.locationInWindow;
    _dragged = NO;
    if(_ui.enabled){
        if(self.window.keyWindow){NSPoint p=[self runtimeUIPointer:e];if([_ui pointerDownX:p.x y:p.y])return;}
        if(_ui.blocksGameplay||!self.window.keyWindow)return;
    }
    if(_playing){_interactions++;[self sendInputPaused:NO];}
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
    if(_ui.enabled){if(self.window.keyWindow){NSPoint p=[self runtimeUIPointer:e];[_ui pointerUpX:p.x y:p.y];}else [_ui cancelPointer];return;}
    if (_dragged || _playing || _runtime.hasPublishedFrame || !self.pick)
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
                                      depth,(const uint32_t *)part.indexBytes.bytes,part.indexCount,part->bounds.stride))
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
        if(_ui.enabled){if(!e.isARepeat&&([_ui.phase isEqual:@"playing"]||[_ui.phase isEqual:@"paused"]))[_ui intent:[_ui.phase isEqual:@"paused"]?@"resume":@"pause"];return;}
        if (!e.isARepeat && self.stop)
            self.stop();
        return;
    }
    if (e.keyCode == 15) {
        if(_ui.enabled){if(!e.isARepeat)[_ui intent:@"restart"];return;}
        if (!e.isARepeat && self.replay)
            self.replay();
        return;
    }
    if(_ui.enabled&&_ui.blocksGameplay){[self clearKeys:NO];return;}
    std::string candidate = interactionkey::fromMacKeyCode(e.keyCode);
    NSString *binding = interactionBinding(self.interactionKey);
    if (candidate.length() && [binding isEqualToString:[NSString stringWithUTF8String:candidate.c_str()]]) {
        if (!e.isARepeat) { _interactions++; [self sendInputPaused:NO]; }
        return;
    }
    // KeyE was the legacy host-side interaction shortcut. Do not leak it after
    // the player chooses a different binding.
    if ([[self key:e] isEqualToString:@"KeyE"]) return;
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
    [self sendInputPaused:NO];
}
- (void)keyUp:(NSEvent *)e {
    std::string candidate = interactionkey::fromMacKeyCode(e.keyCode);
    NSString *binding = interactionBinding(self.interactionKey);
    if ((candidate.length() && [binding isEqualToString:[NSString stringWithUTF8String:candidate.c_str()]]) ||
        [[self key:e] isEqualToString:@"KeyE"])
        return;
    NSString *code = [self key:e];
    if (code && [_keys containsObject:code]) {
        [_keys removeObject:code];
        [self sendInputPaused:NO];
    } else
        [super keyUp:e];
}
- (void)sendInputPaused:(BOOL)paused {
    paused=[_ui inputPausedForFocus:paused];
    if(_playing&&self.inputChanged)self.inputChanged(paused||(_ui.enabled&&_ui.blocksGameplay)?@[]:_keys.allObjects,_jumps,_interactions,paused);
}
- (void)resetInputCounters {
    _jumps=0;_interactions=0;[_keys removeAllObjects];
}
- (void)clearKeys:(BOOL)paused {
    if(paused||(_ui.enabled&&!_ui.ready))[_ui cancelPointer];
    [_keys removeAllObjects];
    [self sendInputPaused:paused];
}
- (BOOL)resignFirstResponder {
    [self clearKeys:!self.window.isKeyWindow || self.window.miniaturized || self.window.attachedSheet != nil];
    return [super resignFirstResponder];
}
@end
