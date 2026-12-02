#pragma once
#include "game_ui_resources.hpp"
#include <windows.h>
#include <memory>
#include <string>

namespace gameui {
class CanvasGPU {
public:
    enum class Retired { Waiting, Complete };
    explicit CanvasGPU(HWND);
    ~CanvasGPU();
    void open(const std::string &requested);
    const std::string &backend() const;
    uint64_t residentBytes() const;
    // No texture allocation may start until retirement reports Complete.
    void retire();
    Retired pollRetired();
    void upload(const PreparedCanvas &);
    void firstFrame();
    bool pollFirstFrame();
    // Transient editor guides are solid quads, submitted after the prepared
    // scene without texture uploads or replacing its resource generation.
    void draw(bool ready,const std::vector<gameuipaint::Draw> &overlays={});
    void close();
private:
    struct State;
    std::unique_ptr<State> s;
};
}
