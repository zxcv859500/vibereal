#pragma once
#include "behavior_editor.hpp"
namespace generationui {
enum Command { Open = 493 };
bool available(const Json &state);
bool needsOpen();
void open(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state, behaviorui::Send send);
void packet(const Json &packet);
bool confirmClose();
void shutdown();
}
