#pragma once
#include <windows.h>
#include <string>

namespace chrome {
enum class Surface { Workspace, Panel, Strip, Field };
enum class Button { Plain, Tool, Play, Stop, Apply, Tab, Choice, Popup, Asset };
enum class Icon {
    None,
    Level,
    Player,
    Crystal,
    Tree,
    Rock,
    Gate,
    Platform,
    Hazard,
    Lamp,
    Save,
    Add,
    Undo,
    Redo,
    Play,
    Stop,
    Settings,
    Console,
    Drawer,
    Grid,
    Details,
    Layers,
    Search
};

constexpr COLORREF workspace = RGB(23, 25, 29), panel = RGB(35, 38, 43), strip = RGB(45, 49, 55),
                   field = RGB(26, 29, 34), edge = RGB(62, 67, 75), text = RGB(229, 233, 238),
                   muted = RGB(155, 165, 177), accent = RGB(97, 169, 242), play = RGB(114, 200, 153),
                   good = RGB(49, 102, 73);

COLORREF color(Surface surface);
void setup(int dpi);
void shutdown();
void darkTitle(HWND window);
void styleText(HWND hwnd, Surface surface, COLORREF ink = chrome::text);
void styleButton(HWND hwnd, Button kind, Icon icon = Icon::None);
void setActive(HWND hwnd, bool yes);
void decorateEdit(HWND hwnd, int dpi);
LRESULT colorControl(HDC dc, HWND hwnd, UINT msg);
bool drawButton(const DRAWITEMSTRUCT &item);
void glyph(HDC dc, Icon icon, RECT rect, COLORREF ink);
COLORREF tint(Icon icon);
void fill(HDC dc, RECT rect, COLORREF ink);
void line(HDC dc, int x1, int y1, int x2, int y2, COLORREF ink, int width = 1);
} // namespace chrome
