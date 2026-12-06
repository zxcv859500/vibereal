#pragma once
#include "../shared/game_ui_runtime.hpp"
#include "game_ui_render_pass.hpp"
#include "game_ui_presentation.hpp"
#include "../shared/game_ui_smoke.hpp"
#include <functional>
namespace gameui {
// Viewport owns device/context/presentation. This adapter owns only UI staging,
// borrowed textures and completion records on that exact queue.
class RuntimeView {
public:
    RuntimeView(HWND,HINSTANCE);
    ~RuntimeView();
    void sender(std::function<void(gameuiruntime::Json)>);
    void displayed(std::function<void(const gameuiruntime::Json &)>);
    void probe(std::function<void(bool,const gameuiruntime::Json &)>);
    std::optional<gameuismoke::Sample> smokeSample()const;
    void device(ID3D11Device*,ID3D11DeviceContext*,HDC,HGLRC);
    void prepare(const gameuiruntime::Json &,uint32_t,uint32_t);
    bool offer(const gameuiruntime::Json &);
    void resize(uint32_t,uint32_t);
    void poll();
    gameuiruntime::FramePtr candidate()const;
    void activate();
    bool drawable()const;
    void draw();
    void sealDraw(std::optional<bool> smokeReadback={}); // before the one Present/SwapBuffers
    void presented(Presentation);
    void stop();
    void failure(const std::string &);
    bool failed()const;
    bool needsDeviceRecovery()const;
    bool busy()const;
    gameuiruntime::Controller &controller();
private:
    struct State;std::unique_ptr<State> s;
};
}
