#pragma once
#include "chrome.hpp"
#include <algorithm>

namespace connectionui {
constexpr int Title = 31001, Details = 31002, Close = 31003;
inline void layout(HWND window) {
    RECT r{}; GetClientRect(window, &r);
    const int width = std::max(1L, r.right - 48), height = std::max(60L, r.bottom - 160);
    MoveWindow(GetDlgItem(window, Title), 24, 24, width, 36, TRUE);
    MoveWindow(GetDlgItem(window, Details), 24, 76, width, height, TRUE);
    MoveWindow(GetDlgItem(window, Close), 24, std::max(80L, r.bottom - 56), 140, 32, TRUE);
}
inline void show(HWND window, HFONT font, const std::wstring &message) {
    EnumChildWindows(window, [](HWND control, LPARAM) -> BOOL { ShowWindow(control, SW_HIDE); return TRUE; }, 0);
    auto title = CreateWindowW(L"STATIC", L"호스트 연결이 종료되었습니다", WS_CHILD | WS_VISIBLE | SS_NOPREFIX,
        0,0,1,1,window,reinterpret_cast<HMENU>(Title),nullptr,nullptr);
    auto text = message + L"\r\n\r\n편집과 플레이를 중지했습니다. 이 창을 닫고 같은 배포본의 프로그램을 다시 실행하세요.";
    auto details = CreateWindowExW(WS_EX_CLIENTEDGE,L"EDIT",text.c_str(),WS_CHILD | WS_VISIBLE | WS_TABSTOP | WS_VSCROLL | ES_MULTILINE | ES_READONLY,
        0,0,1,1,window,reinterpret_cast<HMENU>(Details),nullptr,nullptr);
    auto close = CreateWindowW(L"BUTTON",L"창 닫기",WS_CHILD | WS_VISIBLE | WS_TABSTOP | BS_OWNERDRAW,
        0,0,1,1,window,reinterpret_cast<HMENU>(Close),nullptr,nullptr);
    for (auto control : {title,details,close}) SendMessageW(control,WM_SETFONT,reinterpret_cast<WPARAM>(font),TRUE);
    chrome::styleText(title,chrome::Surface::Panel); chrome::styleText(details,chrome::Surface::Panel);
    chrome::styleButton(close,chrome::Button::Tool);
    layout(window); SetFocus(close); InvalidateRect(window,nullptr,TRUE);
}
}
