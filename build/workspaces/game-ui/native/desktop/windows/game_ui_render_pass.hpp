#pragma once
#include "game_ui_resources.hpp"
#include "game_ui_render_lifetime.hpp"
#include "../shared/game_ui_budget.hpp"
#include <windows.h>
#include <memory>
struct ID3D11Device;
struct ID3D11DeviceContext;

namespace gameui {
// Borrows the Viewport's device and target. Does not create an HWND/context,
// resize/clear a target, Present/SwapBuffers, or manufacture a completion ACK.
class RenderPass {
    struct Set;
public:
    using Textures=std::shared_ptr<const Set>;
    RenderPass(ID3D11Device*,ID3D11DeviceContext*,gameuibudget::Owner);
    RenderPass(HDC,HGLRC,gameuibudget::Owner);
    ~RenderPass();
    RenderPass(const RenderPass&)=delete;
    RenderPass& operator=(const RenderPass&)=delete;
    // Worker validation must already have completed. A failed upload remains
    // owned here and is retired by the next seal+complete, never refunded early.
    Textures upload(const PreparedCanvas&);
    void draw(const Textures&,const std::vector<gameuipaint::Draw>&);
    void retire(const Textures&);
    // Called AFTER the Viewport inserts its world+UI completion fence/query.
    // Includes partial failed uploads since the last seal, even without a draw.
    void seal(RenderFrameToken);
    // Caller observed successful completion of that exact queue token.
    void complete(RenderFrameToken);
    // Permanently blocks allocations when completion cannot be established.
    void unknownCompletion() noexcept;
    // Requires actual D3D GetDeviceRemovedReason failure; not a generic close.
    bool completeRemovedDevice() noexcept;
    uint64_t residentBytes() const noexcept;
private:
    struct State;
    std::unique_ptr<State> s;
};
}
