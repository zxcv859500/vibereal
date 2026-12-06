#pragma once
#include "behavior_editor.hpp"
namespace slotui {
enum Command { Open = 492 };
bool available(const Json &state);
void open(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,behaviorui::Send send);
void packet(const Json &packet);
bool translate(MSG &message);
bool confirmClose();
void shutdown();
}
