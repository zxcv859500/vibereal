/* Draw a Vibereal scene snapshot through the selected platform GPU API. */
#define SOKOL_IMPL
#include "vendor/sokol_app.h"
#include "vendor/sokol_gfx.h"
#include "vendor/sokol_glue.h"
#include "vendor/sokol_log.h"
#include <stdio.h>
#include <math.h>

#if defined(SOKOL_METAL)
#define API_TITLE "Metal"
#elif defined(SOKOL_D3D11)
#define API_TITLE "Direct3D 11"
#else
#define API_TITLE "OpenGL"
#endif

typedef struct {
    sg_pipeline pipeline;
    sg_buffer vertices;
    sg_shader shader;
    float camera[16];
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
    shader.uniform_blocks[0].size = sizeof(state.camera);
#if defined(SOKOL_METAL)
    shader.vertex_func.source =
        "#include <metal_stdlib>\nusing namespace metal;\n"
        "struct In { float3 p [[attribute(0)]]; float3 color [[attribute(1)]]; };"
        "struct Out { float4 p [[position]]; float3 color; };"
        "vertex Out scene_vs(In v [[stage_in]],constant float4x4& vp [[buffer(0)]])"
        "{ Out o; o.p=vp*float4(v.p,1); o.p.z=(o.p.z+o.p.w)*0.5; o.color=v.color; return o; }";
    shader.vertex_func.entry = "scene_vs";
    shader.fragment_func.source =
        "#include <metal_stdlib>\nusing namespace metal;\n"
        "struct In { float4 p [[position]]; float3 color; };"
        "fragment float4 scene_fs(In v [[stage_in]]) {return float4(v.color,1);}";
    shader.fragment_func.entry = "scene_fs";
#elif defined(SOKOL_D3D11)
    shader.attrs[0].hlsl_sem_name = "POSITION";
    shader.attrs[1].hlsl_sem_name = "COLOR";
    shader.vertex_func.source =
        "cbuffer Camera:register(b0){column_major float4x4 vp;};"
        "struct Out{float4 color:COLOR0; float4 p:SV_Position;};"
        "Out main(float3 p:POSITION,float3 color:COLOR0){Out o;"
        "o.p=mul(vp,float4(p,1));o.p.z=(o.p.z+o.p.w)*0.5;o.color=float4(color,1);return o;}";
    shader.fragment_func.source = "float4 main(float4 color:COLOR0,float4 p:SV_Position):SV_Target0{return color;}";
#else
    shader.attrs[0].glsl_name = "position";
    shader.attrs[1].glsl_name = "color";
    shader.uniform_blocks[0].glsl_uniforms[0] =
        (sg_glsl_shader_uniform){.glsl_name="vp",.type=SG_UNIFORMTYPE_MAT4};
    shader.vertex_func.source =
        "#version 410 core\nlayout(location=0) in vec3 position;layout(location=1) in vec3 color;"
        "uniform mat4 vp;out vec3 materialColor;void main(){gl_Position=vp*vec4(position,1);materialColor=color;}";
    shader.fragment_func.source =
        "#version 410 core\nin vec3 materialColor;out vec4 result;void main(){result=vec4(materialColor,1);}";
#endif
    return shader;
}

/* frame.bin is written atomically by the local launcher before this process starts. */
static bool load_scene(void) {
    FILE *file = fopen("frame.bin","rb");
    if (!file) return false;
    bool ok = false;
    float *vertices = NULL;
    if (fseek(file,0,SEEK_END)!=0) goto cleanup;
    long bytes = ftell(file) - (long)sizeof(state.camera);
    bool has_pivot = bytes%72==12;
    if(has_pivot) bytes-=12;
    if (bytes<72 || bytes>600000L*24 || bytes%72!=0) goto cleanup;
    rewind(file);
    if (fread(state.camera,sizeof(float),16,file)!=16) goto cleanup;
    if (has_pivot && fread(state.pivot,sizeof(float),3,file)!=3) goto cleanup;
    vertices = malloc((size_t)bytes);
    if (!vertices || fread(vertices,1,(size_t)bytes,file)!=(size_t)bytes) goto cleanup;
    state.vertex_count = (int)(bytes/24);
    state.vertices = sg_make_buffer(&(sg_buffer_desc){
        .data={.ptr=vertices,.size=(size_t)bytes}, .label="Scene positions and colors"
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
            [1]={.format=SG_VERTEXFORMAT_FLOAT3}
        }
    });
    if (sg_query_pipeline_state(state.pipeline)!=SG_RESOURCESTATE_VALID) {sapp_quit();return;}
    float sx=0, sy=0;
    for(int i=0;i<3;++i) { sx+=state.camera[4*i]*state.camera[4*i]; sy+=state.camera[4*i+1]*state.camera[4*i+1]; }
    state.aspect = sx>0 && sy>0 ? sqrtf(sy/sx) : 1.6f;
}
static void view_matrix(float out[16]) {
    const float cy=cosf(state.yaw),sy=sinf(state.yaw),cp=cosf(state.pitch),sp=sinf(state.pitch);
    float rotation[16]={cy,sy*sp,-sy*cp,0, 0,cp,sp,0, sy,-cy*sp,cy*cp,0, 0,0,0,1};
    // Orbit about the captured focus rather than the world origin.
    for(int row=0;row<3;++row) {
        rotation[12+row]=state.pivot[row];
        for(int k=0;k<3;++k) rotation[12+row]-=rotation[k*4+row]*state.pivot[k];
    }
    const float ar=sapp_widthf()/fmaxf(1,sapp_heightf());
    for(int col=0;col<4;++col) for(int row=0;row<4;++row) {
        float v=0;
        for(int k=0;k<4;++k) v+=state.camera[k*4+row]*rotation[col*4+k];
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
    float vp[16];
    view_matrix(vp);
    sg_swapchain swap=sglue_swapchain();
    sg_begin_pass(&(sg_pass){.swapchain=swap,.action.colors[0]={
        .load_action=SG_LOADACTION_CLEAR,.clear_value={0.68f,0.79f,0.80f,1.0f}
    }});
    sg_apply_pipeline(state.pipeline);
    sg_apply_bindings(&(sg_bindings){.vertex_buffers[0]=state.vertices});
    sg_apply_uniforms(0,&(sg_range){.ptr=vp,.size=sizeof(vp)});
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
