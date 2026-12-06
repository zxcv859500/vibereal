#pragma once
#include "../shared/game_ui_paint.hpp"
#include <functional>

namespace gameui {
struct PreparedCanvas {
    gameuipaint::Plan plan;
    std::vector<gameuipaint::PixelBuffer> pixels;
};
// CPU-only preparation. Call from a COM-initialized worker, never WM_PAINT.
// Cancellation throws before publishing; no partial resource set is returned.
PreparedCanvas prepareCanvasResources(gameuipaint::Plan, void *module,
                                     const std::function<bool()> &cancelled);
}
