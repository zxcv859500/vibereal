#pragma once
#include "behavior_editor.hpp"
namespace prefabui {
enum Command { Source = 400, Manage, Capture, Inspect, List, Place, Selected };
using Send = behaviorui::Send;
void library(HWND, HINSTANCE, HFONT, int, const Json &, const std::string &selection, Send,
             const std::string &prefab = "");
void capture(HWND, HINSTANCE, HFONT, int, const Json &, const std::string &, Send);
void inspect(HWND, HINSTANCE, HFONT, int, const Json &, const std::string &, Send);
void place(HWND, HINSTANCE, HFONT, int, const Json &, const std::string &, Send);
void packet(const Json &);
// Returns a user-facing reason when a stale/busy prompt cannot open a form.
std::wstring prompt(HWND, HINSTANCE, HFONT, int, const Json &state, const Json &message, Send);
std::string owner(const Json &, const std::string &actor);
std::wstring provenance(const Json &, const std::string &actor);
struct Browser {
    HWND list{}, summary{}, manage{}, capture{}, place{};
    std::string selected;
    std::vector<std::string> ids;
    void create(HWND, HINSTANCE, HFONT);
    void refresh(const Json &);
    void selection(const Json &);
    void layout(bool visible, int dpi, int x, int y, int width, int height);
};
} // namespace prefabui
