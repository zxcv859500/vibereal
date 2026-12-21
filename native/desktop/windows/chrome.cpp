#include "chrome.hpp"
#include <commctrl.h>
#include <algorithm>
#include <vector>
#include <cmath>

namespace chrome {
namespace {
constexpr wchar_t kindKey[] = L"Vibereal.ButtonKind", iconKey[] = L"Vibereal.Icon",
                  surfaceKey[] = L"Vibereal.Surface", inkKey[] = L"Vibereal.Ink",
                  activeKey[] = L"Vibereal.Active", hotKey[] = L"Vibereal.Hot";
HBRUSH brushes[4]{};
HBITMAP actorAtlas = nullptr;
int scale = 96;
int u(int v) {
    return MulDiv(v, scale, 96);
}
void tag(HWND w, const wchar_t *key, UINT_PTR value) {
    SetPropW(w, key, reinterpret_cast<HANDLE>(value + 1));
}
UINT_PTR value(HWND w, const wchar_t *key, UINT_PTR fallback = 0) {
    auto v = reinterpret_cast<UINT_PTR>(GetPropW(w, key));
    return v ? v - 1 : fallback;
}
void roundRect(HDC dc, RECT r, COLORREF fill, COLORREF border, int radius) {
    HBRUSH b = CreateSolidBrush(fill);
    HPEN p = CreatePen(PS_SOLID, 1, border);
    auto previousB = SelectObject(dc, b), previousP = SelectObject(dc, p);
    RoundRect(dc, r.left, r.top, r.right, r.bottom, u(radius), u(radius));
    SelectObject(dc, previousB);
    SelectObject(dc, previousP);
    DeleteObject(b);
    DeleteObject(p);
}
LRESULT CALLBACK hover(HWND w, UINT msg, WPARAM wp, LPARAM lp, UINT_PTR id, DWORD_PTR) {
    if (msg == WM_MOUSEMOVE && !GetPropW(w, hotKey)) {
        SetPropW(w, hotKey, (HANDLE)1);
        TRACKMOUSEEVENT t{sizeof(t), TME_LEAVE, w, 0};
        TrackMouseEvent(&t);
        InvalidateRect(w, nullptr, FALSE);
    }
    if (msg == WM_MOUSELEAVE) {
        RemovePropW(w, hotKey);
        InvalidateRect(w, nullptr, FALSE);
    }
    if (msg == WM_NCDESTROY)
        RemoveWindowSubclass(w, hover, id);
    return DefSubclassProc(w, msg, wp, lp);
}
} // namespace
COLORREF color(Surface s) {
    switch (s) {
    case Surface::Workspace:
        return workspace;
    case Surface::Panel:
        return panel;
    case Surface::Strip:
        return strip;
    default:
        return field;
    }
}
void setup(int dpi) {
    shutdown();
    actorAtlas = (HBITMAP)LoadImageW(GetModuleHandleW(nullptr), MAKEINTRESOURCEW(10), IMAGE_BITMAP, 0, 0,
                                     LR_CREATEDIBSECTION);
    scale = dpi;
    for (int i = 0; i < 4; i++)
        brushes[i] = CreateSolidBrush(color(static_cast<Surface>(i)));
}
void shutdown() {
    if (actorAtlas) {
        DeleteObject(actorAtlas);
        actorAtlas = nullptr;
    }
    for (auto &b : brushes)
        if (b) {
            DeleteObject(b);
            b = nullptr;
        }
}
void darkTitle(HWND w) {
    if (auto lib = LoadLibraryW(L"dwmapi.dll")) {
        using Fn = HRESULT(WINAPI *)(HWND, DWORD, LPCVOID, DWORD);
        auto set = reinterpret_cast<Fn>(GetProcAddress(lib, "DwmSetWindowAttribute"));
        BOOL yes = TRUE;
        if (set) {
            if (FAILED(set(w, 20, &yes, sizeof(yes))))
                set(w, 19, &yes, sizeof(yes));
        }
        FreeLibrary(lib);
    }
}
void styleText(HWND w, Surface surface, COLORREF ink) {
    tag(w, surfaceKey, (int)surface);
    tag(w, inkKey, ink);
}
void styleButton(HWND w, Button kind, Icon icon) {
    auto style = GetWindowLongPtrW(w, GWL_STYLE);
    SetWindowLongPtrW(w, GWL_STYLE, (style & ~BS_TYPEMASK) | BS_OWNERDRAW);
    tag(w, kindKey, static_cast<int>(kind));
    tag(w, iconKey, static_cast<int>(icon));
    SetWindowSubclass(w, hover, 1, 0);
}
void setActive(HWND w, bool yes) {
    if (w) {
        tag(w, activeKey, yes);
        InvalidateRect(w, nullptr, FALSE);
    }
}
void decorateEdit(HWND w, int dpi) {
    SendMessageW(w, EM_SETMARGINS, EC_LEFTMARGIN | EC_RIGHTMARGIN,
                 MAKELPARAM(MulDiv(7, dpi, 96), MulDiv(6, dpi, 96)));
    styleText(w, Surface::Field);
}
LRESULT colorControl(HDC dc, HWND w, UINT msg) {
    auto surf = static_cast<Surface>(
        value(w, surfaceKey,
              static_cast<int>(msg == WM_CTLCOLOREDIT || msg == WM_CTLCOLORLISTBOX ? Surface::Field
                                                                                   : Surface::Panel)));
    auto ink = (COLORREF)value(w, inkKey, text);
    if (!IsWindowEnabled(w))
        ink = RGB(128, 137, 148);
    SetTextColor(dc, ink);
    SetBkColor(dc, color(surf));
    return (LRESULT)brushes[static_cast<int>(surf)];
}
void fill(HDC dc, RECT r, COLORREF c) {
    SetDCBrushColor(dc, c);
    FillRect(dc, &r, (HBRUSH)GetStockObject(DC_BRUSH));
}
void line(HDC d, int x, int y, int a, int b, COLORREF c, int width) {
    auto p = CreatePen(PS_SOLID, width, c);
    auto old = SelectObject(d, p);
    MoveToEx(d, x, y, nullptr);
    LineTo(d, a, b);
    SelectObject(d, old);
    DeleteObject(p);
}
COLORREF tint(Icon i) {
    switch (i) {
    case Icon::Level:
        return RGB(117, 173, 239);
    case Icon::Player:
        return RGB(231, 163, 105);
    case Icon::Tree:
        return RGB(126, 194, 147);
    case Icon::Rock:
        return RGB(154, 172, 194);
    case Icon::Crystal:
        return RGB(111, 205, 215);
    case Icon::Gate:
        return RGB(199, 162, 222);
    case Icon::Platform:
        return RGB(202, 173, 123);
    case Icon::Hazard:
        return RGB(223, 138, 133);
    case Icon::Lamp:
        return RGB(235, 191, 108);
    default:
        return muted;
    }
}
void glyph(HDC d, Icon icon, RECT r, COLORREF ink) {
    const int s = std::min(r.right - r.left, r.bottom - r.top);
    const int x = (r.left + r.right - s) / 2, y = (r.top + r.bottom - s) / 2;
    auto pt = [&](int a, int b) { return POINT{x + MulDiv(a, s - 1, 16), y + MulDiv(b, s - 1, 16)}; };
    auto stroke = [&](std::initializer_list<POINT> p) {
        std::vector<POINT> q(p);
        Polyline(d, q.data(), int(q.size()));
    };
    auto poly = [&](std::initializer_list<POINT> p) {
        std::vector<POINT> q(p);
        Polygon(d, q.data(), int(q.size()));
    };
    auto p = CreatePen(PS_SOLID, std::max(1, s / 14), ink);
    auto op = SelectObject(d, p);
    auto ob = SelectObject(d, GetStockObject(NULL_BRUSH));
    auto box = [&](int a, int b, int c, int e) {
        auto k = pt(a, b), l = pt(c, e);
        Rectangle(d, k.x, k.y, l.x + 1, l.y + 1);
    };
    switch (icon) {
    case Icon::Level:
    case Icon::Rock:
    case Icon::Platform:
    case Icon::Grid: {
        int top = icon == Icon::Platform ? 4 : 1;
        poly({pt(1, 5), pt(8, top), pt(15, 5), pt(15, 11), pt(8, 15), pt(1, 11)});
        stroke({pt(1, 5), pt(8, 9), pt(15, 5)});
        stroke({pt(8, 9), pt(8, 15)});
        break;
    }
    case Icon::Crystal:
        poly({pt(8, 0), pt(14, 7), pt(8, 16), pt(2, 7)});
        stroke({pt(8, 0), pt(8, 16)});
        break;
    case Icon::Tree:
        poly({pt(8, 0), pt(13, 8), pt(11, 8), pt(15, 13), pt(1, 13), pt(5, 8), pt(3, 8)});
        stroke({pt(8, 13), pt(8, 16)});
        break;
    case Icon::Gate:
        stroke({pt(1, 15), pt(1, 6), pt(5, 1), pt(11, 1), pt(15, 6), pt(15, 15)});
        stroke({pt(4, 15), pt(4, 7), pt(7, 4), pt(10, 4), pt(12, 7), pt(12, 15)});
        break;
    case Icon::Hazard:
        poly({pt(1, 14), pt(8, 1), pt(15, 14)});
        stroke({pt(8, 6), pt(8, 10)});
        break;
    case Icon::Lamp:
        poly({pt(3, 4), pt(13, 4), pt(11, 12), pt(5, 12)});
        stroke({pt(8, 1), pt(8, 4)});
        stroke({pt(8, 12), pt(8, 15)});
        break;
    case Icon::Player: {
        auto a = pt(5, 0), b = pt(11, 7);
        Ellipse(d, a.x, a.y, b.x, b.y);
        stroke({pt(2, 15), pt(3, 10), pt(8, 8), pt(13, 10), pt(14, 15)});
        break;
    }
    case Icon::Save:
        box(2, 1, 14, 15);
        box(5, 2, 11, 6);
        box(5, 9, 11, 15);
        break;
    case Icon::Add:
        stroke({pt(8, 2), pt(8, 14)});
        stroke({pt(2, 8), pt(14, 8)});
        break;
    case Icon::Undo:
    case Icon::Redo: {
        auto a = [&](int x, int y) { return pt(icon == Icon::Undo ? x : 16 - x, y); };
        stroke({a(6, 3), a(1, 7), a(6, 11)});
        stroke({a(1, 7), a(9, 7), a(14, 10), a(15, 13)});
        break;
    }
    case Icon::Play: {
        SetDCBrushColor(d, ink);
        SelectObject(d, GetStockObject(DC_BRUSH));
        poly({pt(4, 2), pt(14, 8), pt(4, 14)});
        break;
    }
    case Icon::Stop: {
        SetDCBrushColor(d, ink);
        SelectObject(d, GetStockObject(DC_BRUSH));
        box(3, 3, 13, 13);
        break;
    }
    case Icon::Settings:
    case Icon::Details:
        for (int i = 0; i < 3; i++) {
            int b = 3 + 5 * i, a = i == 1 ? 10 : 5;
            stroke({pt(1, b), pt(15, b)});
            box(a - 1, b - 1, a + 1, b + 1);
        }
        break;
    case Icon::Console:
        stroke({pt(1, 3), pt(6, 8), pt(1, 13)});
        stroke({pt(8, 13), pt(15, 13)});
        break;
    case Icon::Drawer:
        poly({pt(1, 4), pt(7, 4), pt(9, 6), pt(15, 6), pt(15, 14), pt(1, 14)});
        break;
    case Icon::Layers:
        poly({pt(1, 5), pt(8, 1), pt(15, 5), pt(8, 9)});
        stroke({pt(1, 9), pt(8, 13), pt(15, 9)});
        break;
    case Icon::Search: {
        auto a = pt(1, 1), b = pt(11, 11);
        Ellipse(d, a.x, a.y, b.x, b.y);
        stroke({pt(10, 10), pt(15, 15)});
        break;
    }
    default:
        break;
    }
    SelectObject(d, ob);
    SelectObject(d, op);
    DeleteObject(p);
}
bool drawButton(const DRAWITEMSTRUCT &item) {
    if (item.CtlType != ODT_BUTTON || !GetPropW(item.hwndItem, kindKey))
        return false;
    HWND w = item.hwndItem;
    HDC d = item.hDC;
    RECT r = item.rcItem;
    auto kind = static_cast<Button>(value(w, kindKey));
    auto icon = static_cast<Icon>(value(w, iconKey));
    bool active = value(w, activeKey) != 0, down = (item.itemState & ODS_SELECTED) != 0,
         disabled = (item.itemState & ODS_DISABLED) != 0, over = GetPropW(w, hotKey) != nullptr;
    COLORREF bg = kind == Button::Tool ? strip : panel, border = bg, ink = text;
    if (kind == Button::Play) {
        bg = RGB(40, 83, 60);
        border = RGB(64, 106, 82);
        ink = RGB(162, 233, 185);
    }
    if (kind == Button::Stop) {
        bg = strip;
        border = edge;
        ink = RGB(231, 154, 147);
    }
    if (kind == Button::Apply) {
        bg = RGB(47, 91, 141);
        border = RGB(61, 109, 160);
        ink = RGB(228, 241, 255);
    }
    if (kind == Button::Choice || kind == Button::Popup || kind == Button::Plain || kind == Button::Asset) {
        bg = strip;
        border = edge;
    }
    if (kind == Button::Tab) {
        bg = active ? panel : workspace;
        border = bg;
        ink = active ? text : muted;
    }
    if (active && kind == Button::Asset) {
        bg = RGB(43, 62, 83);
        border = accent;
    }
    if (over && !disabled && kind != Button::Play && kind != Button::Apply)
        bg = RGB(58, 65, 75);
    if (down)
        bg = RGB(52, 76, 104);
    if (disabled) {
        bg = kind == Button::Tab ? workspace : panel;
        border = bg;
        ink = RGB(117, 124, 134);
    }
    fill(d, r, kind == Button::Tool || kind == Button::Play || kind == Button::Stop ? strip : workspace);
    roundRect(d, r, bg, border, 5);
    if (active && kind == Button::Tab) {
        RECT a{r.left + u(3), r.top, r.right - u(3), r.top + u(2)};
        fill(d, a, accent);
    }
    wchar_t title[192]{};
    GetWindowTextW(w, title, 192);
    auto old = SelectObject(d, (HFONT)SendMessageW(w, WM_GETFONT, 0, 0));
    SetBkMode(d, TRANSPARENT);
    SetTextColor(d, ink);
    int size = kind == Button::Asset ? u(27) : u(15);
    if (kind == Button::Asset) {
        const Icon order[] = {Icon::Tree,     Icon::Rock,   Icon::Crystal, Icon::Lamp,
                              Icon::Platform, Icon::Hazard, Icon::Gate};
        auto found = std::find(std::begin(order), std::end(order), icon);
        int availableW = std::max(1L, r.right - r.left - u(6)),
            availableH = std::max(1L, r.bottom - r.top - u(23));
        int width = std::min(availableW, availableH * 4 / 3), height = width * 3 / 4;
        int x = (r.right + r.left - width) / 2, y = r.top + u(3);
        if (actorAtlas && found != std::end(order)) {
            HDC mem = CreateCompatibleDC(d);
            auto oldBitmap = SelectObject(mem, actorAtlas);
            auto mode = SetStretchBltMode(d, HALFTONE);
            POINT origin;
            SetBrushOrgEx(d, 0, 0, &origin);
            StretchBlt(d, x, y, width, height, mem, static_cast<int>(found - std::begin(order)) * 80, 0, 80,
                       60, SRCCOPY);
            SetBrushOrgEx(d, origin.x, origin.y, nullptr);
            SetStretchBltMode(d, mode);
            SelectObject(mem, oldBitmap);
            DeleteDC(mem);
        } else {
            glyph(d, icon, {x, y, x + width, y + height}, disabled ? ink : tint(icon));
        }
        r.top = y + height;
        DrawTextW(d, title, -1, &r, DT_CENTER | DT_VCENTER | DT_SINGLELINE | DT_END_ELLIPSIS | DT_NOPREFIX);
    } else {
        if (kind == Button::Popup && !disabled) {
            int cx = r.right - u(10), cy = (r.top + r.bottom) / 2;
            line(d, cx - u(3), cy - u(1), cx, cy + u(2), ink);
            line(d, cx, cy + u(2), cx + u(4), cy - u(2), ink);
            r.right -= u(13);
        }
        SIZE t{};
        GetTextExtentPoint32W(d, title, lstrlenW(title), &t);
        int total = t.cx + (icon != Icon::None ? size + (t.cx ? u(5) : 0) : 0),
            x = r.left + std::max(u(3), int(r.right - r.left - total) / 2), cy = (r.top + r.bottom) / 2;
        if (icon != Icon::None) {
            glyph(d, icon, {x, cy - size / 2, x + size, cy - size / 2 + size}, ink);
            x += size + u(5);
        }
        RECT txt = {x, r.top, r.right - u(3), r.bottom};
        DrawTextW(d, title, -1, &txt, DT_SINGLELINE | DT_VCENTER | DT_END_ELLIPSIS | DT_NOPREFIX);
    }
    SelectObject(d, old);
    if ((item.itemState & ODS_FOCUS) && !(item.itemState & ODS_NOFOCUSRECT)) {
        RECT outline = item.rcItem;
        InflateRect(&outline, -u(3), -u(3));
        DrawFocusRect(d, &outline);
    }
    return true;
}
} // namespace chrome
