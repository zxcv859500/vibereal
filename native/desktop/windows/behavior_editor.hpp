#pragma once
#include "transport.hpp"
#include <functional>

namespace behaviorui {
using Send = std::function<void(Json)>;
void components(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state,
                const std::string &actor, Send send);
void componentTypes(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state, Send send);
void logic(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state, Send send);
// Local draft subforms: no IPC and no fabricated declarations are persisted.
bool componentsDraft(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,Json &object);
bool logicDraft(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,Json &logic);
void runtime(HWND owner, HINSTANCE instance, HFONT font, int dpi, Send send);
// Keeps an unsuccessful host validation in the editing window, preserving the draft.
void packet(const Json &message);
}
