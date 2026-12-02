#pragma once
#include "behavior_editor.hpp"
namespace releaseui {
enum Command { Open = 490 };
void open(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,behaviorui::Send send);
void packet(const Json &packet);
bool translate(MSG &message);
bool confirmClose();
void shutdown();
}
