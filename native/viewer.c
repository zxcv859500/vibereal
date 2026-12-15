/* Draw a Vibereal scene snapshot through the selected platform GPU API. */
#define SOKOL_IMPL
#include "vendor/sokol_app.h"
#include "vendor/sokol_gfx.h"
#include "vendor/sokol_glue.h"
#include "vendor/sokol_log.h"
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <stdio.h>
#include <math.h>
#include <string.h>

#define FRAME_VERSION 2.0f
#define FRAME_HEADER_FLOATS 33
#define FRAME_VERTEX_FLOATS 13
#define FRAME_VERTEX_BYTES (FRAME_VERTEX_FLOATS*sizeof(float))
#define FRAME_MAX_VERTICES 600000

#if defined(SOKOL_METAL)
#define API_TITLE "Metal"
#elif defined(SOKOL_D3D11)
#define API_TITLE "Direct3D 11"
#else
#define API_TITLE "OpenGL"
#endif

typedef struct {
    float vp[16];
    float camera_pos[4];
    float light_dir[4];
    float light_color[4];
    float sun_intensity[4];
    float fog_color[4];
} scene_uniforms;

_Static_assert(sizeof(scene_uniforms)==36*sizeof(float), "viewer shader uniform layout must stay 144 bytes");
_Static_assert(FRAME_HEADER_FLOATS==33 && FRAME_VERTEX_FLOATS==13, "frame v2 must stay aligned with the Go and browser contracts");

typedef struct {
    sg_pipeline pipeline;
    sg_buffer vertices;
    sg_shader shader;
    scene_uniforms uniforms;
    float pivot[3];
    int vertex_count;
    int frames;
    float yaw, pitch, zoom, aspect;
    bool dragging, smoke;
} viewer_state;

static viewer_state state = {.zoom=1.0f};

static sg_shader_desc shader_desc(void) {
    sg_shader_desc shader = {0};
    shader.uniform_blocks[0].stage = SG_SHADERSTAGE_VERTEX;
    shader.uniform_blocks[0].size = sizeof(state.uniforms);
#if defined(SOKOL_METAL)
    shader.vertex_func.source =
        "#include <metal_stdlib>\nusing namespace metal;\n"
        "struct Params { float4x4 vp; float4 camera_pos; float4 light_dir; float4 light_color; float4 sun_intensity; float4 fog_color; };"
        "struct In { float3 p [[attribute(0)]]; float3 color [[attribute(1)]]; float3 normal [[attribute(2)]]; float roughness [[attribute(3)]]; float metalness [[attribute(4)]]; float pbr [[attribute(5)]]; float fog [[attribute(6)]]; };"
        "struct Out { float4 p [[position]]; float3 color [[user(locn0)]]; float3 normal [[user(locn1)]]; float roughness [[user(locn2)]]; float metalness [[user(locn3)]]; float pbr [[user(locn4)]]; float fog [[user(locn5)]]; float3 view_dir [[user(locn6)]]; float3 light_dir [[user(locn7)]]; float3 radiance [[user(locn8)]]; float3 fog_color [[user(locn9)]]; };"
        "vertex Out scene_vs(In v [[stage_in]],constant Params& u [[buffer(0)]])"
        "{ Out o; o.p=u.vp*float4(v.p,1); o.p.z=(o.p.z+o.p.w)*0.5; o.color=v.color; o.normal=v.normal; o.roughness=v.roughness; o.metalness=v.metalness; o.pbr=v.pbr; o.fog=v.fog; o.view_dir=u.camera_pos.xyz-v.p; o.light_dir=u.light_dir.xyz; o.radiance=u.light_color.xyz*u.sun_intensity.x; o.fog_color=u.fog_color.xyz; return o; }";
    shader.vertex_func.entry = "scene_vs";
    shader.fragment_func.source =
        "#include <metal_stdlib>\nusing namespace metal;\n"
        "struct In { float4 p [[position]]; float3 color [[user(locn0)]]; float3 normal [[user(locn1)]]; float roughness [[user(locn2)]]; float metalness [[user(locn3)]]; float pbr [[user(locn4)]]; float fog [[user(locn5)]]; float3 view_dir [[user(locn6)]]; float3 light_dir [[user(locn7)]]; float3 radiance [[user(locn8)]]; float3 fog_color [[user(locn9)]]; };"
        "float srgb(float c) { c=max(c,0.0); return c<=0.0031308?c*12.92:1.055*pow(c,0.416666667)-0.055; }"
        "float3 shade(In v) { float3 n=normalize(v.normal), view=normalize(v.view_dir), light=normalize(v.light_dir); float nl=max(dot(n,light),0.0), nv=max(dot(n,view),0.0); float3 result=v.color*(1.0-v.metalness)*0.08; if(nl>0.0&&nv>0.0){ float3 halfv=normalize(view+light); float nh=max(dot(n,halfv),0.0), vh=max(dot(view,halfv),0.0); float alpha=max(v.roughness*v.roughness,0.002); float a2=alpha*alpha; float denom=nh*nh*(a2-1.0)+1.0; float d=a2/max(3.14159265*denom*denom,0.001); float k=(v.roughness+1.0)*(v.roughness+1.0)*0.125; float gv=nv/max(nv*(1.0-k)+k,0.001), gl=nl/max(nl*(1.0-k)+k,0.001); float3 dielectric=float3(0.04); float3 f0=dielectric+(v.color-dielectric)*v.metalness; float3 f=f0+(1.0-f0)*pow(1.0-vh,5.0); float3 spec=d*gv*gl*f/max(4.0*nv*nl,0.001); float3 diffuse=(1.0-f)*(1.0-v.metalness)*v.color/3.14159265; result+=(diffuse+spec)*v.radiance*nl; } result=result+(v.fog_color-result)*clamp(v.fog,0.0,1.0); return float3(srgb(result.r),srgb(result.g),srgb(result.b)); }"
        "fragment float4 scene_fs(In v [[stage_in]]) { return float4(v.pbr<0.5?v.color:shade(v),1); }";
    shader.fragment_func.entry = "scene_fs";
#elif defined(SOKOL_D3D11)
    shader.attrs[0].hlsl_sem_name = "POSITION";
    shader.attrs[1].hlsl_sem_name = "COLOR";
    shader.attrs[2].hlsl_sem_name = "NORMAL";
    shader.attrs[3].hlsl_sem_name = "TEXCOORD"; shader.attrs[3].hlsl_sem_index = 0;
    shader.attrs[4].hlsl_sem_name = "TEXCOORD"; shader.attrs[4].hlsl_sem_index = 1;
    shader.attrs[5].hlsl_sem_name = "TEXCOORD"; shader.attrs[5].hlsl_sem_index = 2;
    shader.attrs[6].hlsl_sem_name = "TEXCOORD"; shader.attrs[6].hlsl_sem_index = 3;
    shader.vertex_func.source =
        "cbuffer Params:register(b0){column_major float4x4 vp;float4 camera_pos;float4 light_dir;float4 light_color;float4 sun_intensity;float4 fog_color;};"
        "struct Out{float3 color:COLOR0;float3 normal:TEXCOORD0;float rough:TEXCOORD1;float metal:TEXCOORD2;float pbr:TEXCOORD3;float fog:TEXCOORD4;float3 view_dir:TEXCOORD5;float3 light_dir:TEXCOORD6;float3 radiance:TEXCOORD7;float3 fog_color:TEXCOORD8;float4 p:SV_Position;};"
        "Out main(float3 p:POSITION,float3 color:COLOR0,float3 normal:NORMAL,float rough:TEXCOORD0,float metal:TEXCOORD1,float pbr:TEXCOORD2,float fog:TEXCOORD3){Out o;"
        "o.p=mul(vp,float4(p,1));o.p.z=(o.p.z+o.p.w)*0.5;o.color=color;o.normal=normal;o.rough=rough;o.metal=metal;o.pbr=pbr;o.fog=fog;o.view_dir=camera_pos.xyz-p;o.light_dir=light_dir.xyz;o.radiance=light_color.xyz*sun_intensity.x;o.fog_color=fog_color.xyz;return o;}";
    shader.fragment_func.source =
        "float srgb(float c){c=max(c,0.0);return c<=0.0031308?c*12.92:1.055*pow(c,0.416666667)-0.055;}"
        "float4 main(float3 color:COLOR0,float3 normal:TEXCOORD0,float rough:TEXCOORD1,float metal:TEXCOORD2,float pbr:TEXCOORD3,float fog:TEXCOORD4,float3 view_dir:TEXCOORD5,float3 light_dir:TEXCOORD6,float3 radiance:TEXCOORD7,float3 fog_color:TEXCOORD8,float4 p:SV_Position):SV_Target0{"
        "if(pbr<0.5)return float4(color,1);float3 n=normalize(normal),v=normalize(view_dir),l=normalize(light_dir);float nl=max(dot(n,l),0.0),nv=max(dot(n,v),0.0);float3 result=color*(1.0-metal)*0.08;"
        "if(nl>0.0&&nv>0.0){float3 h=normalize(v+l);float nh=max(dot(n,h),0.0),vh=max(dot(v,h),0.0);float a=max(rough*rough,0.002),a2=a*a,den=nh*nh*(a2-1.0)+1.0;float d=a2/max(3.14159265*den*den,0.001),k=(rough+1.0)*(rough+1.0)*0.125;float gv=nv/max(nv*(1.0-k)+k,0.001),gl=nl/max(nl*(1.0-k)+k,0.001);float3 f0=lerp(float3(0.04,0.04,0.04),color,metal),f=f0+(1.0-f0)*pow(1.0-vh,5.0);float3 spec=d*gv*gl*f/max(4.0*nv*nl,0.001),diff=(1.0-f)*(1.0-metal)*color/3.14159265;result+=(diff+spec)*radiance*nl;}"
        "result=lerp(result,fog_color,saturate(fog));return float4(srgb(result.r),srgb(result.g),srgb(result.b),1);}";
#else
    shader.attrs[0].glsl_name = "position";
    shader.attrs[1].glsl_name = "color";
    shader.attrs[2].glsl_name = "normal";
    shader.attrs[3].glsl_name = "roughness";
    shader.attrs[4].glsl_name = "metalness";
    shader.attrs[5].glsl_name = "pbr";
    shader.attrs[6].glsl_name = "fog";
    shader.uniform_blocks[0].glsl_uniforms[0] =
        (sg_glsl_shader_uniform){.glsl_name="vp",.type=SG_UNIFORMTYPE_MAT4};
    shader.uniform_blocks[0].glsl_uniforms[1] = (sg_glsl_shader_uniform){.glsl_name="camera_pos",.type=SG_UNIFORMTYPE_FLOAT4};
    shader.uniform_blocks[0].glsl_uniforms[2] = (sg_glsl_shader_uniform){.glsl_name="light_dir",.type=SG_UNIFORMTYPE_FLOAT4};
    shader.uniform_blocks[0].glsl_uniforms[3] = (sg_glsl_shader_uniform){.glsl_name="light_color",.type=SG_UNIFORMTYPE_FLOAT4};
    shader.uniform_blocks[0].glsl_uniforms[4] = (sg_glsl_shader_uniform){.glsl_name="sun_intensity",.type=SG_UNIFORMTYPE_FLOAT4};
    shader.uniform_blocks[0].glsl_uniforms[5] = (sg_glsl_shader_uniform){.glsl_name="fog_color",.type=SG_UNIFORMTYPE_FLOAT4};
    shader.vertex_func.source =
        "#version 410 core\nlayout(location=0) in vec3 position;layout(location=1) in vec3 color;layout(location=2) in vec3 normal;layout(location=3) in float roughness;layout(location=4) in float metalness;layout(location=5) in float pbr;layout(location=6) in float fog;"
        "uniform mat4 vp;uniform vec4 camera_pos;uniform vec4 light_dir;uniform vec4 light_color;uniform vec4 sun_intensity;uniform vec4 fog_color;"
        "out vec3 materialColor;out vec3 materialNormal;out float materialRoughness;out float materialMetalness;out float materialPbr;out float materialFog;out vec3 viewDir;out vec3 lightDir;out vec3 radiance;out vec3 fogColor;"
        "void main(){gl_Position=vp*vec4(position,1);materialColor=color;materialNormal=normal;materialRoughness=roughness;materialMetalness=metalness;materialPbr=pbr;materialFog=fog;viewDir=camera_pos.xyz-position;lightDir=light_dir.xyz;radiance=light_color.xyz*sun_intensity.x;fogColor=fog_color.xyz;}";
    shader.fragment_func.source =
        "#version 410 core\nin vec3 materialColor;in vec3 materialNormal;in float materialRoughness;in float materialMetalness;in float materialPbr;in float materialFog;in vec3 viewDir;in vec3 lightDir;in vec3 radiance;in vec3 fogColor;out vec4 result;"
        "float srgb(float c){c=max(c,0.0);return c<=0.0031308?c*12.92:1.055*pow(c,0.416666667)-0.055;}"
        "void main(){if(materialPbr<0.5){result=vec4(materialColor,1);return;}vec3 n=normalize(materialNormal),v=normalize(viewDir),l=normalize(lightDir);float nl=max(dot(n,l),0.0),nv=max(dot(n,v),0.0);vec3 shaded=materialColor*(1.0-materialMetalness)*0.08;"
        "if(nl>0.0&&nv>0.0){vec3 h=normalize(v+l);float nh=max(dot(n,h),0.0),vh=max(dot(v,h),0.0);float a=max(materialRoughness*materialRoughness,0.002),a2=a*a,den=nh*nh*(a2-1.0)+1.0;float d=a2/max(3.14159265*den*den,0.001),k=(materialRoughness+1.0)*(materialRoughness+1.0)*0.125;float gv=nv/max(nv*(1.0-k)+k,0.001),gl=nl/max(nl*(1.0-k)+k,0.001);vec3 f0=mix(vec3(0.04),materialColor,materialMetalness),f=f0+(1.0-f0)*pow(1.0-vh,5.0);vec3 spec=d*gv*gl*f/max(4.0*nv*nl,0.001),diff=(1.0-f)*(1.0-materialMetalness)*materialColor/3.14159265;shaded+=(diff+spec)*radiance*nl;}"
        "shaded=mix(shaded,fogColor,clamp(materialFog,0.0,1.0));result=vec4(srgb(shaded.r),srgb(shaded.g),srgb(shaded.b),1);} ";
#endif
    return shader;
}

/* frame.bin v2 carries matrix/pivot/light/fog state and 13 floats per vertex. */
static bool load_scene(void) {
    FILE *file = fopen("frame.bin","rb");
    if (!file) return false;
    bool ok = false;
    float *vertices = NULL;
    if (fseek(file,0,SEEK_END)!=0) goto cleanup;
    long total = ftell(file);
    long header_bytes = (long)FRAME_HEADER_FLOATS*sizeof(float);
    long bytes = total-header_bytes;
    if (total<header_bytes || total>header_bytes+(long)FRAME_MAX_VERTICES*FRAME_VERTEX_BYTES ||
        bytes<3L*FRAME_VERTEX_BYTES || bytes%(3L*FRAME_VERTEX_BYTES)!=0) goto cleanup;
    rewind(file);
    float header[FRAME_HEADER_FLOATS];
    if (fread(header,sizeof(float),FRAME_HEADER_FLOATS,file)!=FRAME_HEADER_FLOATS || header[32]!=FRAME_VERSION) goto cleanup;
    for(int i=0;i<FRAME_HEADER_FLOATS;i++) if(!isfinite(header[i])) goto cleanup;
    memcpy(state.uniforms.vp,header,16*sizeof(float));
    memcpy(state.pivot,header+16,3*sizeof(float));
    memcpy(state.uniforms.camera_pos,header+19,3*sizeof(float));state.uniforms.camera_pos[3]=1;
    memcpy(state.uniforms.light_dir,header+22,3*sizeof(float));state.uniforms.light_dir[3]=0;
    memcpy(state.uniforms.light_color,header+25,3*sizeof(float));state.uniforms.light_color[3]=1;
    state.uniforms.sun_intensity[0]=header[28];state.uniforms.sun_intensity[1]=0;state.uniforms.sun_intensity[2]=0;state.uniforms.sun_intensity[3]=1;
    memcpy(state.uniforms.fog_color,header+29,3*sizeof(float));state.uniforms.fog_color[3]=1;
    vertices = malloc((size_t)bytes);
    if (!vertices || fread(vertices,1,(size_t)bytes,file)!=(size_t)bytes) goto cleanup;
    state.vertex_count = (int)(bytes/FRAME_VERTEX_BYTES);
    for(int i=0;i<state.vertex_count;i++) {
        const float *v=vertices+(size_t)i*FRAME_VERTEX_FLOATS;
        for(int j=0;j<FRAME_VERTEX_FLOATS;j++) if(!isfinite(v[j])) goto cleanup;
        if(v[9]<0||v[9]>1||v[10]<0||v[10]>1||(v[11]!=0&&v[11]!=1)||v[12]<0||v[12]>1) goto cleanup;
        if(v[11]==1) {
            float normal_length_sq=v[6]*v[6]+v[7]*v[7]+v[8]*v[8];
            if(!isfinite(normal_length_sq)||normal_length_sq<0.8f||normal_length_sq>1.2f) goto cleanup;
        }
    }
    state.vertices = sg_make_buffer(&(sg_buffer_desc){
        .data={.ptr=vertices,.size=(size_t)bytes}, .label="Scene PBR preview vertices"
    });
    ok = sg_query_buffer_state(state.vertices)==SG_RESOURCESTATE_VALID;
cleanup:
    free(vertices); fclose(file);
    return ok;
}

static void init(void) {
    sg_setup(&(sg_desc){.environment=sglue_environment(),.logger.func=slog_func});
    if (!sg_isvalid() || !load_scene()) {sapp_quit();return;}
    sg_shader_desc desc = shader_desc();
    state.shader = sg_make_shader(&desc);
    state.pipeline = sg_make_pipeline(&(sg_pipeline_desc){
        .shader=state.shader,
        .depth={.write_enabled=true,.compare=SG_COMPAREFUNC_LESS_EQUAL},
        .layout.attrs={
            [0]={.format=SG_VERTEXFORMAT_FLOAT3},
            [1]={.format=SG_VERTEXFORMAT_FLOAT3},
            [2]={.format=SG_VERTEXFORMAT_FLOAT3},
            [3]={.format=SG_VERTEXFORMAT_FLOAT},
            [4]={.format=SG_VERTEXFORMAT_FLOAT},
            [5]={.format=SG_VERTEXFORMAT_FLOAT},
            [6]={.format=SG_VERTEXFORMAT_FLOAT}
        }
    });
    if (sg_query_pipeline_state(state.pipeline)!=SG_RESOURCESTATE_VALID) {sapp_quit();return;}
    float sx=0, sy=0;
    for(int i=0;i<3;++i) { sx+=state.uniforms.vp[4*i]*state.uniforms.vp[4*i]; sy+=state.uniforms.vp[4*i+1]*state.uniforms.vp[4*i+1]; }
    state.aspect = sx>0 && sy>0 ? sqrtf(sy/sx) : 1.6f;
}
static void view_matrix(float out[16], float camera_position[4]) {
    const float cy=cosf(state.yaw),sy=sinf(state.yaw),cp=cosf(state.pitch),sp=sinf(state.pitch);
    float rotation[16]={cy,sy*sp,-sy*cp,0, 0,cp,sp,0, sy,-cy*sp,cy*cp,0, 0,0,0,1};
    // Orbit about the captured focus rather than the world origin.
    for(int row=0;row<3;++row) {
        rotation[12+row]=state.pivot[row];
        for(int k=0;k<3;++k) rotation[12+row]-=rotation[k*4+row]*state.pivot[k];
    }
    // The preview rotates the world in view space. Transform the fixed viewer
    // camera back into the original world frame used by the PBR vertex data.
    for(int column=0;column<3;++column) {
        camera_position[column]=state.pivot[column];
        for(int row=0;row<3;++row)
            camera_position[column]+=rotation[column*4+row]*(state.uniforms.camera_pos[row]-state.pivot[row]);
    }
    camera_position[3]=1;
    const float ar=sapp_widthf()/fmaxf(1,sapp_heightf());
    for(int col=0;col<4;++col) for(int row=0;row<4;++row) {
        float v=0;
        for(int k=0;k<4;++k) v+=state.uniforms.vp[k*4+row]*rotation[col*4+k];
        if(row==0) v*=state.zoom*fminf(1,state.aspect/ar);
        if(row==1) v*=state.zoom*fminf(1,ar/state.aspect);
        out[col*4+row]=v;
    }
}
// Read the central pixel in the D3D smoke test. A successful swapchain alone
// cannot tell whether the vertex and pixel shader signatures are linked.
#if defined(SOKOL_D3D11)
static bool smoke_pixel(sg_swapchain swap) {
    ID3D11Device* device=(ID3D11Device*)sg_d3d11_device();
    ID3D11DeviceContext* context=(ID3D11DeviceContext*)sg_d3d11_device_context();
    ID3D11RenderTargetView* target=(ID3D11RenderTargetView*)swap.d3d11.render_view;
    ID3D11Resource* source=NULL;
    target->lpVtbl->GetResource(target,&source);
    if(!source) return false;
    ID3D11Texture2D* texture=(ID3D11Texture2D*)source;
    D3D11_TEXTURE2D_DESC desc={0};
    texture->lpVtbl->GetDesc(texture,&desc);
    desc.Usage=D3D11_USAGE_STAGING;desc.BindFlags=0;desc.CPUAccessFlags=D3D11_CPU_ACCESS_READ;desc.MiscFlags=0;
    ID3D11Texture2D* readback=NULL;
    bool ok=false;
    if(SUCCEEDED(device->lpVtbl->CreateTexture2D(device,&desc,NULL,&readback))) {
        context->lpVtbl->CopyResource(context,(ID3D11Resource*)readback,source);
        D3D11_MAPPED_SUBRESOURCE mapped={0};
        if(SUCCEEDED(context->lpVtbl->Map(context,(ID3D11Resource*)readback,0,D3D11_MAP_READ,0,&mapped))){
            const unsigned char* p=(unsigned char*)mapped.pData+(desc.Height/2)*mapped.RowPitch+(desc.Width/2)*4;
            // The smoke fixture is an RGB triangle with barycentric weights 1/4,1/4,1/2.
            ok=p[0]>108&&p[0]<148&&p[1]>46&&p[1]<84&&p[2]>46&&p[2]<84&&p[3]==255;
            fprintf(stderr,"D3D11 smoke BGRA pixel %u %u %u %u\n",p[0],p[1],p[2],p[3]);
            context->lpVtbl->Unmap(context,(ID3D11Resource*)readback,0);
        }
        readback->lpVtbl->Release(readback);
    }
    source->lpVtbl->Release(source);
    return ok;
}
#endif
static void frame(void) {
    if (!sg_isvalid() || sg_query_pipeline_state(state.pipeline)!=SG_RESOURCESTATE_VALID) return;
    float vp[16],camera_position[4];
    view_matrix(vp,camera_position);
    sg_swapchain swap=sglue_swapchain();
    sg_begin_pass(&(sg_pass){.swapchain=swap,.action.colors[0]={
        .load_action=SG_LOADACTION_CLEAR,.clear_value={0.68f,0.79f,0.80f,1.0f}
    }});
    sg_apply_pipeline(state.pipeline);
    sg_apply_bindings(&(sg_bindings){.vertex_buffers[0]=state.vertices});
    scene_uniforms uniforms=state.uniforms;
    memcpy(uniforms.vp,vp,sizeof(vp));
    memcpy(uniforms.camera_pos,camera_position,sizeof(camera_position));
    sg_apply_uniforms(0,&(sg_range){.ptr=&uniforms,.size=sizeof(uniforms)});
    sg_draw(0,state.vertex_count,1);
    sg_end_pass();
#if defined(SOKOL_D3D11)
    if(state.smoke && state.frames==2 && !smoke_pixel(swap)){sapp_quit();sg_commit();return;}
#endif
    sg_commit();
    if (++state.frames==3) {
        FILE *f=fopen("ready.tmp","wb");
        if(f) {
            fprintf(f,"%s\n%d\n",API_TITLE,state.vertex_count/3);
            fclose(f);
            rename("ready.tmp","ready");
        }
        if(state.smoke) sapp_quit();
    }
}
static void event(const sapp_event* e) {
    switch(e->type) {
        case SAPP_EVENTTYPE_MOUSE_DOWN: state.dragging=e->mouse_button==SAPP_MOUSEBUTTON_LEFT; break;
        case SAPP_EVENTTYPE_MOUSE_UP:
        case SAPP_EVENTTYPE_UNFOCUSED: state.dragging=false; break;
        case SAPP_EVENTTYPE_MOUSE_MOVE:
            if(state.dragging){state.yaw+=e->mouse_dx*.009f;state.pitch=fmaxf(-1.4f,fminf(1.4f,state.pitch+e->mouse_dy*.006f));}
            break;
        case SAPP_EVENTTYPE_MOUSE_SCROLL: state.zoom=fmaxf(.25f,fminf(6,state.zoom*expf(e->scroll_y*.12f)));break;
        case SAPP_EVENTTYPE_KEY_DOWN:
            if(e->key_code==SAPP_KEYCODE_ESCAPE) sapp_quit();
            if(e->key_code==SAPP_KEYCODE_R){state.zoom=1;state.yaw=state.pitch=0;}
            break;
        default: break;
    }
}
static void cleanup(void) { if(sg_isvalid()) sg_shutdown(); }
sapp_desc sokol_main(int argc,char *argv[]) {
    state.smoke=argc==2 && strcmp(argv[1],"--smoke")==0;
    return (sapp_desc){.init_cb=init,.frame_cb=frame,.cleanup_cb=cleanup,.event_cb=event,
        .width=960,.height=640,.high_dpi=true,.sample_count=1,.gl={.major_version=4,.minor_version=1},
        .window_title="Vibereal Studio  |  " API_TITLE "  |  Drag to orbit, scroll to zoom, Esc to close",
        .logger.func=slog_func,.icon.sokol_default=true};
}
