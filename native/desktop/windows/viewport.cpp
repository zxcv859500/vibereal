#include "viewport.hpp"
#include "../shared/viewport_guides.hpp"
#include <cstring>
#include <d3d11.h>
#include <d3dcompiler.h>
#include <wrl/client.h>
#include <GL/gl.h>
#include <algorithm>
#include <cmath>
#include <utility>

using editorview::Matrix;
using Microsoft::WRL::ComPtr;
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
    explicit State(HWND view) : hwnd(view) {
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
    ComPtr<ID3D11DepthStencilView> depth;
    ComPtr<ID3D11VertexShader> vs;
    ComPtr<ID3D11PixelShader> ps;
    ComPtr<ID3D11Buffer> constant;
    ComPtr<ID3D11InputLayout> layout;
    ComPtr<ID3D11RasterizerState> raster, wireRaster;
    ComPtr<ID3D11DepthStencilState> noDepth;
    ComPtr<ID3D11Buffer> guides;
    std::vector<editorview::Bounds> bounds;
    std::string theme = "grove", selected;
    bool wire = false;
    std::vector<ComPtr<ID3D11Buffer>> buffers;
    std::vector<Part> parts;
    std::unordered_map<std::string, Pose> poses;
    unsigned width = 0, height = 0;
    editorview::Camera editor;
    bool active = false;
    std::array<float, 3> targetPos{};
    void close() {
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
        buffers.clear();
        target.Reset();
        depth.Reset();
        layout.Reset();
        raster.Reset();
        wireRaster.Reset();
        noDepth.Reset();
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
        static const char shader[] =
            "cbuffer Camera:register(b0){column_major float4x4 matrixVP;};"
            "struct Out{float4 c:COLOR0;float4 p:SV_POSITION;};"
            "Out vertexMain(float3 p:POSITION,float3 col:COLOR0){Out o;o.p=mul(matrixVP,float4(p,1));"
            "o.p.z=(o.p.z+o.p.w)*0.5;o.c=float4(col,1);return o;}"
            "float4 pixelMain(Out v):SV_Target{return v.c;}";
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
        cbd.ByteWidth = 64;
        cbd.Usage = D3D11_USAGE_DEFAULT;
        cbd.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
        if (FAILED(device->CreateBuffer(&cbd, nullptr, &constant)))
            return false;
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
    bool upload(const std::vector<Part> &next) {
        if (!device)
            return true;
        std::vector<ComPtr<ID3D11Buffer>> built;
        for (auto &part : next) {
            if (part.vertices.empty()) {
                built.emplace_back();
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
        }
        buffers.swap(built);
        return true;
    }
    bool resize(unsigned w, unsigned h) {
        if (target && depth && w == width && h == height)
            return true;
        ctx->OMSetRenderTargets(0, nullptr, nullptr);
        target.Reset();
        depth.Reset();
        if (FAILED(swap->ResizeBuffers(0, w, h, DXGI_FORMAT_UNKNOWN, 0)))
            return false;
        ComPtr<ID3D11Texture2D> color, stencil;
        if (FAILED(swap->GetBuffer(0, IID_PPV_ARGS(color.GetAddressOf()))) ||
            FAILED(device->CreateRenderTargetView(color.Get(), nullptr, &target)))
            return false;
        D3D11_TEXTURE2D_DESC desc{};
        desc.Width = w;
        desc.Height = h;
        desc.MipLevels = 1;
        desc.ArraySize = 1;
        desc.Format = DXGI_FORMAT_D24_UNORM_S8_UINT;
        desc.SampleDesc.Count = 1;
        desc.BindFlags = D3D11_BIND_DEPTH_STENCIL;
        if (FAILED(device->CreateTexture2D(&desc, nullptr, &stencil)) ||
            FAILED(device->CreateDepthStencilView(stencil.Get(), nullptr, &depth)))
            return false;
        width = w;
        height = h;
        return true;
    }
    editorview::Camera camera() const {
        auto camera = editor;
        if (active) {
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
            ctx->UpdateSubresource(constant.Get(), 0, nullptr, matrix.data(), 0, 0);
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
};

Viewport::Viewport(HWND view) : s(new State(view)) {}
Viewport::~Viewport() { s->close(); }
bool Viewport::backend(const std::string &requested, std::wstring &error) {
    s->close();
    bool ok = requested == "opengl" ? s->openGL() : s->direct3D();
    if (!ok && requested == "auto") {
        s->close();
        ok = s->openGL();
    }
    if (!ok || !s->upload(s->parts)) {
        s->close();
        error = L"그래픽 장치를 열 수 없습니다. 설정에서 다른 그래픽 API를 선택하세요.";
        return false;
    }
    return true;
}
bool Viewport::mesh(std::vector<Part> next, std::wstring &error) {
    if (!s->upload(next)) {
        error = L"그래픽 메모리에 장면을 올릴 수 없습니다.";
        return false;
    }
    s->bounds.clear();
    for (const auto &part : next)
        s->bounds.emplace_back(part.vertices.data(), part.vertices.size() / 6);
    s->parts.swap(next);
    return true;
}
void Viewport::transform(std::unordered_map<std::string, Pose> values) { s->poses = std::move(values); }
void Viewport::setProjectionMode(const std::string &mode) {
    if (!s->active)
        s->editor.mode = editorview::projection(mode);
}
void Viewport::setWireframeEnabled(bool enabled) {
    if (!s->active)
        s->wire = enabled;
}
void Viewport::select(const std::string &id) { s->selected = id; }
void Viewport::setTheme(const std::string &theme) { s->theme = theme; }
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
    s->targetPos = {};
}
void Viewport::focus(const std::string &id) {
    if (s->active)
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
    auto it = s->poses.find(id);
    if (it != s->poses.end()) {
        const auto &p = it->second.p;
        s->targetPos = {p[0] * .78f, .6f + p[1] * .34f, p[2] * .78f};
    }
}
std::string Viewport::pick(int x, int y) const {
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
        if (editorview::intersectMesh(r, s->bounds[i], part.vertices.data(), part.vertices.size() / 6, depth))
            nearest = part.id;
    }
    return nearest;
}
const std::string &Viewport::driver() const { return s->api; }
bool Viewport::draw(std::array<unsigned char, 3> *centerPixel) {
    RECT rc{};
    GetClientRect(s->hwnd, &rc);
    const auto w = rc.right, h = rc.bottom;
    if (!w || !h || s->api.empty())
        return false;
    const auto vp = s->camera().matrix(static_cast<float>(w) / h);
    const float sky[] = {.10f, .16f, .20f, 1};
    if (s->gl) {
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
        glPolygonMode(GL_FRONT_AND_BACK, s->wire && !s->active ? GL_LINE : GL_FILL);
    } else {
        s->ctx->OMSetDepthStencilState(nullptr, 0);
        s->ctx->RSSetState(s->wire && !s->active ? s->wireRaster.Get() : s->raster.Get());
    }
    for (size_t i = 0; i < s->parts.size(); ++i) {
        const auto &part = s->parts[i];
        if (part.vertices.empty())
            continue;
        auto it = s->poses.find(part.id);
        if (!part.id.empty() && (it == s->poses.end() || it->second.hidden))
            continue;
        auto matrix = it == s->poses.end() ? vp : editorview::product(vp, model(it->second));
        if (s->gl) {
            glLoadMatrixf(matrix.data());
            glVertexPointer(3, GL_FLOAT, 24, part.vertices.data());
            glColorPointer(3, GL_FLOAT, 24, part.vertices.data() + 3);
            glDrawArrays(GL_TRIANGLES, 0, part.vertices.size() / 6);
        } else {
            UINT stride = 24, offset = 0;
            s->ctx->IASetVertexBuffers(0, 1, s->buffers[i].GetAddressOf(), &stride, &offset);
            s->ctx->UpdateSubresource(s->constant.Get(), 0, nullptr, matrix.data(), 0, 0);
            s->ctx->Draw(static_cast<UINT>(part.vertices.size() / 6), 0);
        }
    }
    if (!s->active) {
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
    if (s->gl) {
        if (centerPixel) {
            glPixelStorei(GL_PACK_ALIGNMENT, 1);
            glReadPixels(w / 2, h / 2, 1, 1, GL_RGB, GL_UNSIGNED_BYTE, centerPixel->data());
        }
        return SwapBuffers(s->dc);
    }
    if (centerPixel && !s->pixel(*centerPixel))
        return false;
    return SUCCEEDED(s->swap->Present(0, 0));
}
