#pragma once
#include "behavior_editor.hpp"
namespace saveui {
enum Command { Open = 491 };
void open(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,behaviorui::Send send);
void packet(const Json &packet);
bool translate(MSG &message);
bool confirmClose();
void shutdown();
}
