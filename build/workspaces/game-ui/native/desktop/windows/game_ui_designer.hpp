#pragma once
#include "behavior_editor.hpp"
namespace gameui {
enum Command { Open = 460 };
void open(HWND owner, HINSTANCE, HFONT, int dpi, const Json &, behaviorui::Send);
void packet(const Json &);
// Routes owned-window keyboard messages before the world/editor accelerators.
bool translate(MSG &);
bool confirmClose();
void shutdown();
} // namespace gameui
