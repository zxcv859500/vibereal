#include "levels.hpp"
#include "chrome.hpp"
#include <algorithm>

using Json = nlohmann::json;
namespace levelui {
namespace {
std::wstring wide(const std::string &s) {
    int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), int(s.size()), nullptr, 0);
    std::wstring out(n, L' ');
    if (n) MultiByteToWideChar(CP_UTF8, 0, s.data(), int(s.size()), out.data(), n);
    return out;
}
std::wstring rowTitle(const Json &entry, const std::string &start) {
    auto text = wide(entry.value("name","레벨"));
    if (entry.value("id","") == start) text += L"   ·   시작 레벨";
    return text;
}
}
const Json &items(const Json &project) {
    static const Json empty = Json::array();
    auto it = project.find("levels");
    return it != project.end() && it->is_array() ? *it : empty;
}
const Json *find(const Json &project, const std::string &levelID) {
    for (const auto &level : items(project))
        if (level.value("id","") == levelID) return &level;
    return nullptr;
}
std::wstring title(const Json &project, const std::string &levelID) {
    const auto *level = find(project, levelID);
    return level ? wide(level->value("name","레벨")) : L"";
}
std::wstring portalLabel(const Json &project, const Json &gate) {
    auto link = gate.find("portal");
    if (link == gate.end() || !link->is_object()) return L"게임 목표 관문";
    const auto *level = find(project, link->value("levelId",""));
    if (!level) return L"포탈 목적지 확인";
    auto name = wide(level->value("name","레벨"));
    const auto actor = link->value("actorId","");
    for (const auto &dest : level->at("gates"))
        if (!actor.empty() && dest.value("id","") == actor) return name + L" / " + wide(dest.value("name","관문"));
    return name + L" / 플레이어 시작점";
}
void Browser::create(HWND owner, HFONT font, int density) {
    dpi = density;
    const auto control = [&](const wchar_t *kind, const wchar_t *text, int command, DWORD flags) {
        HWND w = CreateWindowExW(0, kind, text, WS_CHILD | flags, 0, 0, 0, 0, owner,
                                 reinterpret_cast<HMENU>(INT_PTR(command)), GetModuleHandleW(nullptr), nullptr);
        SendMessageW(w, WM_SETFONT, (WPARAM)font, FALSE);
        return w;
    };
    const auto button = [&](const wchar_t *text, int command, chrome::Icon icon = chrome::Icon::None) {
        HWND w = control(L"BUTTON", text, command, WS_TABSTOP | BS_PUSHBUTTON);
        chrome::styleButton(w, chrome::Button::Choice, icon);
        return w;
    };
    heading = control(L"STATIC", L"프로젝트 레벨", 0, SS_CENTERIMAGE | SS_NOPREFIX);
    chrome::styleText(heading, chrome::Surface::Panel);
    list = control(L"LISTBOX", L"프로젝트 레벨", List,
                   LBS_NOTIFY | WS_BORDER | LBS_NOINTEGRALHEIGHT | WS_VSCROLL | WS_TABSTOP);
    chrome::styleText(list, chrome::Surface::Field);
    add = button(L"레벨 추가…", Create, chrome::Icon::Add);
    play = button(L"시작 레벨에서 플레이", PlayGame, chrome::Icon::Play);
    rename = button(L"이름 변경…", Rename);
    duplicate = button(L"복제", Duplicate);
    start = button(L"시작 레벨 지정", SetStart);
    remove = button(L"삭제", Delete);
}
void Browser::layout(bool open, int left, int top, int width, int height) {
    for (auto w : {heading, list, add, play, rename, duplicate, start, remove})
        ShowWindow(w, open ? SW_SHOWNA : SW_HIDE);
    if (!open) return;
    const auto move = [&](HWND w, int x, int y, int width, int height) {
        MoveWindow(w, MulDiv(left + x,dpi,96), MulDiv(top + y,dpi,96),
                   MulDiv(width,dpi,96), MulDiv(height,dpi,96), TRUE);
    };
    const int controls = std::clamp(width/3,188,244), col = (controls-6)/2, boundary = width-12-controls;
    move(heading,12,8,143,23);
    move(add,158,7,102,25);
    move(play,width-205,7,193,25);
    move(list,12,42,boundary-23,height-53);
    move(rename,boundary,42,col,26);
    move(duplicate,boundary+col+6,42,col,26);
    move(start,boundary,76,col,26);
    move(remove,boundary+col+6,76,col,26);
}
void Browser::update(const Json &project, bool editing) {
    const auto &levels = items(project);
    auto active = project.value("activeLevelId",""), first = project.value("startLevelId","");
    const auto top = SendMessageW(list, LB_GETTOPINDEX, 0, 0);
    SendMessageW(list, WM_SETREDRAW, FALSE, 0);
    SendMessageW(list, LB_RESETCONTENT, 0, 0);
    int current = -1;
    for (size_t i=0; i<levels.size(); i++) {
        const auto &level = levels[i];
        const auto label = rowTitle(level,first);
        SendMessageW(list,LB_ADDSTRING,0,(LPARAM)label.c_str());
        if (level.value("id","")==active) current = int(i);
    }
    SendMessageW(list,LB_SETTOPINDEX,std::max<LRESULT>(0,top),0);
    SendMessageW(list,LB_SETCURSEL,current,0);
    SendMessageW(list,WM_SETREDRAW,TRUE,0);
    InvalidateRect(list,nullptr,TRUE);
    SetWindowTextW(heading,(L"프로젝트 레벨   " + std::to_wstring(levels.size())).c_str());
    for (auto w : {list,add,play,rename,duplicate}) EnableWindow(w,editing && current >= 0);
    EnableWindow(start,editing && current >= 0 && active != first);
    EnableWindow(remove,editing && levels.size()>1);
}
std::string Browser::choice(const Json &project) const {
    auto index = SendMessageW(list, LB_GETCURSEL, 0, 0);
    const auto &levels = items(project);
    return index < 0 || size_t(index)>=levels.size() ? "" : levels[size_t(index)].value("id","");
}
std::string Browser::menu(HWND anchor, const Json &project, int &command) const {
    HMENU choices = CreatePopupMenu();
    const auto &levels = items(project);
    const auto first = project.value("startLevelId",""), active = project.value("activeLevelId","");
    constexpr UINT firstLevel = 1000;
    for (size_t i=0; i<levels.size(); ++i) {
        auto text = rowTitle(levels[i],first);
        // A literal ampersand in a user name should not become a menu accelerator.
        for(size_t pos=0;(pos=text.find(L'&',pos))!=text.npos;pos+=2) text.insert(pos,L"&");
        AppendMenuW(choices, MF_STRING | (levels[i].value("id","")==active ? MF_CHECKED:0),
                    firstLevel+i,text.c_str());
    }
    if (!levels.empty()) AppendMenuW(choices,MF_SEPARATOR,0,nullptr);
    AppendMenuW(choices,MF_STRING,Manager,L"레벨 관리…");
    AppendMenuW(choices,MF_STRING,PlayGame,L"시작 레벨에서 플레이");
    RECT r{}; GetWindowRect(anchor,&r);
    command = TrackPopupMenu(choices,TPM_RETURNCMD|TPM_NONOTIFY|TPM_LEFTALIGN,
        r.left,r.bottom,0,GetParent(anchor),nullptr);
    DestroyMenu(choices);
    return command >= int(firstLevel) && size_t(command-firstLevel)<levels.size() ?
        levels[command-firstLevel].value("id","") : "";
}
} // namespace levelui
