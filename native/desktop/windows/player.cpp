#include "player.hpp"
#include "chrome.hpp"
#include "transport.hpp"
#include "connection_failure.hpp"
#include "pose_data.hpp"
#include "runtime_stage.hpp"
#include "runtime_audio.hpp"
#include "player_branding.hpp"
#include "savegame_slots_dialog.hpp"
#include "../shared/player_window_settings.hpp"
#include "../shared/player_graphics_quality.hpp"
#include "../shared/interaction_key.hpp"
#include <windowsx.h>
#include <commctrl.h>
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cwchar>
#include <set>

namespace {
constexpr wchar_t PlayerClass[] = L"Vibereal.GamePlayer", GameViewClass[] = L"Vibereal.GameViewport",
                  DocumentClass[] = L"Vibereal.GameDocument";
enum Action { Restart = 701, Pause, Fullscreen, Exit, Licenses, ContinueGame, NewGame, SaveCheckpoint, SaveSlots, StopGame, SoundSettings, WindowSettings };
constexpr wchar_t AudioSettingsClass[] = L"Vibereal.GameAudioSettings";
constexpr wchar_t WindowSettingsClass[] = L"Vibereal.GameWindowSettings";
HWND window, view, title, progress, message, restartButton, pauseButton, fullscreenButton;
HWND documentWindow, documentText;
HINSTANCE instance;
HFONT font;
HANDLE privateFont;
int dpi = 96, jumps = 0, interacts = 0;
bool paused = false, playing = false, active = true, fullscreen = false, smoke = false, smokeOK = false, stateReceived = false;
bool customMode = false,lastUIBlocked=false,lastUISuspended=false;
HWND audioSettingsWindow{}, musicSlider{}, effectsSlider{}, musicValue{}, effectsValue{};
HWND windowSettingsWindow{}, windowSizeCombo{};
uint32_t windowPreset = VRPlayerWindowPlatformDefault;
uint32_t creatorWindowPreset = VRPlayerWindowPlatformDefault;
uint32_t creatorWindowMode = VRPlayerWindowModeWindowed;
uint32_t creatorGraphicsQuality = VRPlayerGraphicsQualityStandard;
std::string creatorInteractionKey = "KeyE";
VRPlayerWindowPreferences savedWindowPreferences{};
VRPlayerWindowSize platformDefaultWindowSize{1100,740};
runtimegpu::RecoveryGate graphicsRecovery;
size_t vertices = 0, frames = 0;
std::string backend, actor, level;
std::wstring lastMessage;
std::set<std::string> keys;
std::unordered_map<std::string, Pose> poses;
std::unique_ptr<Viewport> viewport;
Transport transport;
runtimeaudio::Player runtimeAudio;
bool connectionFailed = false;
bool hostStarted = false;
bool closeRequested = false;
Json playerState = Json::object();
std::string audioPreferenceIdentity;
std::string windowPreferenceIdentity;
std::string savegameFrameAckRequestId, savegameFrameAckVisitEpoch;
uint64_t savegameFrameAckResourceRevision = 0;
std::string checkpointSaveRequestId;
uint64_t checkpointSaveSerial = 0;
WINDOWPLACEMENT placement{sizeof(WINDOWPLACEMENT)};

int px(int value) { return MulDiv(value, dpi, 96); }
std::wstring wide(const std::string &value) {
    int count = MultiByteToWideChar(CP_UTF8, 0, value.data(), int(value.size()), nullptr, 0);
    std::wstring result(count, L' ');
    MultiByteToWideChar(CP_UTF8, 0, value.data(), int(value.size()), result.data(), count);
    return result;
}
void diagnostic(const Json &value) {
    const std::string line = value.dump() + "\n";
    DWORD written;
    WriteFile(GetStdHandle(STD_ERROR_HANDLE), line.data(), DWORD(line.size()), &written, nullptr);
}
void status(const std::wstring &value) {
    lastMessage = value;
    SetWindowTextW(message, paused&&!graphicsRecovery.faulted() ? L"일시 정지 · Esc 또는 계속하기로 돌아가세요." : value.c_str());
}
std::string currentAudioPreferenceIdentity() {
    std::string id;
    if (playerState.contains("projectSave") && playerState["projectSave"].is_object())
        id = playerState["projectSave"].value("gameId", std::string{});
    if (id.empty()) id = playerState.value("projectName", std::string("Vibereal"));
    if (id.empty()) id = "Vibereal";
    if (id.size() > 512) id.resize(512);
    return id;
}
std::wstring audioRegistrySubkey(const std::string &identity) {
    uint64_t hash = 14695981039346656037ull;
    for (unsigned char byte : identity) { hash ^= byte; hash *= 1099511628211ull; }
    wchar_t suffix[32]{};
    std::swprintf(suffix, sizeof(suffix)/sizeof(suffix[0]), L"%016llx", static_cast<unsigned long long>(hash));
    return std::wstring(L"Software\\Vibereal\\PlayerAudio\\") + suffix;
}
std::wstring windowRegistrySubkey(const std::string &identity) {
    uint64_t hash = 14695981039346656037ull;
    for (unsigned char byte : identity) { hash ^= byte; hash *= 1099511628211ull; }
    wchar_t suffix[32]{};
    std::swprintf(suffix, sizeof(suffix)/sizeof(suffix[0]), L"%016llx", static_cast<unsigned long long>(hash));
    return std::wstring(L"Software\\Vibereal\\PlayerWindow\\") + suffix;
}
bool registryString(HKEY key, const wchar_t *name, std::wstring &value) {
    DWORD type=0,bytes=0;
    if(RegQueryValueExW(key,name,nullptr,&type,nullptr,&bytes)!=ERROR_SUCCESS||type!=REG_SZ||bytes<sizeof(wchar_t)||bytes>4096)return false;
    std::wstring candidate(bytes/sizeof(wchar_t),L'\0');
    if(RegQueryValueExW(key,name,nullptr,&type,reinterpret_cast<BYTE *>(candidate.data()),&bytes)!=ERROR_SUCCESS)return false;
    while(!candidate.empty()&&candidate.back()==L'\0')candidate.pop_back();
    value=std::move(candidate);return true;
}
int registryVolume(HKEY key,const wchar_t *name) {
    DWORD type=0,value=100,bytes=sizeof(value);
    if(RegQueryValueExW(key,name,nullptr,&type,reinterpret_cast<BYTE *>(&value),&bytes)!=ERROR_SUCCESS||type!=REG_DWORD||bytes!=sizeof(value)||value>100)return 100;
    return static_cast<int>(value);
}
void saveAudioPreferences() {
    if(audioPreferenceIdentity.empty())return;
    HKEY key{};const auto path=audioRegistrySubkey(audioPreferenceIdentity);
    if(RegCreateKeyExW(HKEY_CURRENT_USER,path.c_str(),0,nullptr,REG_OPTION_NON_VOLATILE,KEY_SET_VALUE|KEY_QUERY_VALUE,nullptr,&key,nullptr)!=ERROR_SUCCESS)return;
    const auto scope=wide(audioPreferenceIdentity);const DWORD bytes=static_cast<DWORD>((scope.size()+1)*sizeof(wchar_t));
    const DWORD music=static_cast<DWORD>(runtimeAudio.settings().music),effects=static_cast<DWORD>(runtimeAudio.settings().effects);
    RegSetValueExW(key,L"identity",0,REG_SZ,reinterpret_cast<const BYTE *>(scope.c_str()),bytes);
    RegSetValueExW(key,L"music",0,REG_DWORD,reinterpret_cast<const BYTE *>(&music),sizeof(music));
    RegSetValueExW(key,L"effects",0,REG_DWORD,reinterpret_cast<const BYTE *>(&effects),sizeof(effects));
    RegCloseKey(key);
}
void loadAudioPreferences() {
    const auto identity=currentAudioPreferenceIdentity();
    if(identity==audioPreferenceIdentity)return;
    audioPreferenceIdentity=identity;
    int music=100,effects=100;HKEY key{};const auto path=audioRegistrySubkey(identity);
    if(RegOpenKeyExW(HKEY_CURRENT_USER,path.c_str(),0,KEY_QUERY_VALUE,&key)==ERROR_SUCCESS){
        std::wstring savedIdentity;
        if(registryString(key,L"identity",savedIdentity)&&savedIdentity==wide(identity)){
            music=registryVolume(key,L"music");effects=registryVolume(key,L"effects");
        }
        RegCloseKey(key);
    }
    runtimeAudio.setBusVolume(vibeaudio::Bus::Music,music);runtimeAudio.setBusVolume(vibeaudio::Bus::Effects,effects);
    if(musicSlider)SendMessageW(musicSlider,TBM_SETPOS,TRUE,music);
    if(effectsSlider)SendMessageW(effectsSlider,TBM_SETPOS,TRUE,effects);
    if(musicValue)SetWindowTextW(musicValue,(std::to_wstring(music)+L"%").c_str());
    if(effectsValue)SetWindowTextW(effectsValue,(std::to_wstring(effects)+L"%").c_str());
}
void saveWindowPreferenceValue(const wchar_t *name,DWORD value) {
    if(windowPreferenceIdentity.empty())return;
    HKEY key{};const auto path=windowRegistrySubkey(windowPreferenceIdentity);
    if(RegCreateKeyExW(HKEY_CURRENT_USER,path.c_str(),0,nullptr,REG_OPTION_NON_VOLATILE,KEY_SET_VALUE|KEY_QUERY_VALUE,nullptr,&key,nullptr)!=ERROR_SUCCESS)return;
    const auto scope=wide(windowPreferenceIdentity);const DWORD bytes=static_cast<DWORD>((scope.size()+1)*sizeof(wchar_t));
    RegSetValueExW(key,L"identity",0,REG_SZ,reinterpret_cast<const BYTE *>(scope.c_str()),bytes);
    RegSetValueExW(key,name,0,REG_DWORD,reinterpret_cast<const BYTE *>(&value),sizeof(value));
    RegCloseKey(key);
}
void saveWindowPresetPreference() {
    vrPlayerWindowSetPreset(&savedWindowPreferences,windowPreset);
    saveWindowPreferenceValue(L"preset",savedWindowPreferences.preset);
}
void saveWindowModePreference() {
    vrPlayerWindowSetMode(&savedWindowPreferences,fullscreen?VRPlayerWindowModeFullscreen:VRPlayerWindowModeWindowed);
    saveWindowPreferenceValue(L"mode",savedWindowPreferences.mode);
}
void applyWindowPreset(uint32_t preset) {
    windowPreset=vrPlayerWindowNormalizedPreset(preset);
    if(!window)return;
    if(fullscreen)return;
    if(IsZoomed(window))ShowWindow(window,SW_RESTORE);
    const VRPlayerWindowSize size=vrPlayerWindowResolve(windowPreset,platformDefaultWindowSize);
    RECT bounds{0,0,px(size.width),px(size.height)};
    const LONG_PTR style=GetWindowLongPtrW(window,GWL_STYLE),exStyle=GetWindowLongPtrW(window,GWL_EXSTYLE);
    if(!AdjustWindowRectEx(&bounds,static_cast<DWORD>(style),GetMenu(window)!=nullptr,static_cast<DWORD>(exStyle)))return;
    LONG width=bounds.right-bounds.left,height=bounds.bottom-bounds.top;
    MONITORINFO monitor{sizeof(MONITORINFO)};
    const bool hasMonitor=GetMonitorInfoW(MonitorFromWindow(window,MONITOR_DEFAULTTONEAREST),&monitor)!=FALSE;
    if(hasMonitor){width=std::min(width,monitor.rcWork.right-monitor.rcWork.left);height=std::min(height,monitor.rcWork.bottom-monitor.rcWork.top);}
    RECT old{};GetWindowRect(window,&old);
    LONG x=old.left+((old.right-old.left)-width)/2,y=old.top+((old.bottom-old.top)-height)/2;
    if(hasMonitor){
        x=std::max(monitor.rcWork.left,std::min(x,monitor.rcWork.right-width));
        y=std::max(monitor.rcWork.top,std::min(y,monitor.rcWork.bottom-height));
    }
    SetWindowPos(window,nullptr,static_cast<int>(x),static_cast<int>(y),static_cast<int>(width),static_cast<int>(height),SWP_NOZORDER|SWP_NOACTIVATE);
    GetWindowPlacement(window,&placement);
}
void applyWindowMode(uint32_t mode,bool persist) {
    const bool desired=vrPlayerWindowNormalizedMode(mode)==VRPlayerWindowModeFullscreen;
    if(fullscreen!=desired){
        fullscreen=desired;
        if(fullscreen){
            GetWindowPlacement(window,&placement);
            MONITORINFO monitor{sizeof(MONITORINFO)};
            GetMonitorInfoW(MonitorFromWindow(window,MONITOR_DEFAULTTONEAREST),&monitor);
            SetWindowLongPtrW(window,GWL_STYLE,WS_POPUP|WS_CLIPCHILDREN);
            const auto bounds=monitor.rcMonitor;
            SetWindowPos(window,HWND_TOP,bounds.left,bounds.top,bounds.right-bounds.left,bounds.bottom-bounds.top,SWP_FRAMECHANGED);
        }else{
            SetWindowLongPtrW(window,GWL_STYLE,WS_OVERLAPPEDWINDOW|WS_CLIPCHILDREN);
            SetWindowPlacement(window,&placement);
            SetWindowPos(window,nullptr,0,0,0,0,SWP_NOMOVE|SWP_NOSIZE|SWP_NOZORDER|SWP_FRAMECHANGED);
            applyWindowPreset(windowPreset);
        }
    }
    if(fullscreenButton)SetWindowTextW(fullscreenButton,fullscreen?L"창 모드":L"전체 화면");
    if(persist)saveWindowModePreference();
    if(view)SetFocus(view);
}
void loadWindowPreferences() {
    const auto identity=currentAudioPreferenceIdentity();
    if(identity==windowPreferenceIdentity)return;
    windowPreferenceIdentity=identity;savedWindowPreferences={};
    HKEY key{};const auto path=windowRegistrySubkey(identity);
    if(RegOpenKeyExW(HKEY_CURRENT_USER,path.c_str(),0,KEY_QUERY_VALUE,&key)==ERROR_SUCCESS){
        std::wstring savedIdentity;
        DWORD type=0,preset=VRPlayerWindowPlatformDefault,bytes=sizeof(preset);
        if(registryString(key,L"identity",savedIdentity)&&savedIdentity==wide(identity)&&
           RegQueryValueExW(key,L"preset",nullptr,&type,reinterpret_cast<BYTE *>(&preset),&bytes)==ERROR_SUCCESS&&
           type==REG_DWORD&&bytes==sizeof(preset)&&vrPlayerWindowValidPreset(preset))vrPlayerWindowSetPreset(&savedWindowPreferences,preset);
        if(registryString(key,L"identity",savedIdentity)&&savedIdentity==wide(identity)){
            DWORD mode=VRPlayerWindowModeWindowed,modeType=0,modeBytes=sizeof(mode);
            if(RegQueryValueExW(key,L"mode",nullptr,&modeType,reinterpret_cast<BYTE *>(&mode),&modeBytes)==ERROR_SUCCESS&&
               modeType==REG_DWORD&&modeBytes==sizeof(mode)&&vrPlayerWindowValidMode(mode))vrPlayerWindowSetMode(&savedWindowPreferences,mode);
        }
        RegCloseKey(key);
    }
    windowPreset=vrPlayerWindowInitialPreset(creatorWindowPreset,savedWindowPreferences.hasPreset,savedWindowPreferences.preset);
    applyWindowPreset(windowPreset);
    applyWindowMode(vrPlayerWindowInitialMode(creatorWindowMode,savedWindowPreferences.hasMode,savedWindowPreferences.mode),false);
    if(windowSizeCombo)SendMessageW(windowSizeCombo,CB_SETCURSEL,windowPreset,0);
}
void updateWindowPresetFromDialog() {
    if(!windowSizeCombo)return;
    const LRESULT selected=SendMessageW(windowSizeCombo,CB_GETCURSEL,0,0);
    if(selected<0||selected>=VRPlayerWindowPresetCount)return;
    applyWindowPreset(static_cast<uint32_t>(selected));saveWindowPresetPreference();
}
void pauseGame(bool value);
void input();
void setAudioVolume(vibeaudio::Bus bus,HWND slider,HWND label) {
    if(!slider)return;
    const int value=static_cast<int>(SendMessageW(slider,TBM_GETPOS,0,0));
    if(!runtimeAudio.setBusVolume(bus,value))return;
    SetWindowTextW(label,(std::to_wstring(value)+L"%").c_str());
}
LRESULT CALLBACK audioSettingsProc(HWND hwnd,UINT message,WPARAM wp,LPARAM lp) {
    switch(message){
    case WM_CREATE: {
        const auto text=[&](const wchar_t *value,int x,int y,int width,int height){return CreateWindowExW(0,L"STATIC",value,WS_CHILD|WS_VISIBLE|SS_LEFT|SS_CENTERIMAGE,x,y,width,height,hwnd,nullptr,instance,nullptr);};
        text(L"음악",px(22),px(58),px(72),px(24));text(L"효과음",px(22),px(112),px(72),px(24));
        text(L"효과음은 발생 위치에서 멀어질수록 작아집니다. 음량은 이 게임의 현재 사용자 계정에 저장됩니다.",px(22),px(16),px(370),px(36));
        musicSlider=CreateWindowExW(0,TRACKBAR_CLASSW,L"",WS_CHILD|WS_VISIBLE|WS_TABSTOP|TBS_AUTOTICKS,px(92),px(58),px(245),px(32),hwnd,reinterpret_cast<HMENU>(701),instance,nullptr);
        effectsSlider=CreateWindowExW(0,TRACKBAR_CLASSW,L"",WS_CHILD|WS_VISIBLE|WS_TABSTOP|TBS_AUTOTICKS,px(92),px(112),px(245),px(32),hwnd,reinterpret_cast<HMENU>(702),instance,nullptr);
        musicValue=text(L"100%",px(343),px(60),px(52),px(24));effectsValue=text(L"100%",px(343),px(114),px(52),px(24));
        for(HWND slider:{musicSlider,effectsSlider}){SendMessageW(slider,TBM_SETRANGE,TRUE,MAKELONG(0,100));SendMessageW(slider,TBM_SETTICFREQ,10,0);}
        SendMessageW(musicSlider,TBM_SETPOS,TRUE,runtimeAudio.settings().music);SendMessageW(effectsSlider,TBM_SETPOS,TRUE,runtimeAudio.settings().effects);
        SetWindowTextW(musicValue,(std::to_wstring(runtimeAudio.settings().music)+L"%").c_str());SetWindowTextW(effectsValue,(std::to_wstring(runtimeAudio.settings().effects)+L"%").c_str());
        CreateWindowExW(0,L"BUTTON",L"기본값 복원",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,px(22),px(174),px(112),px(31),hwnd,reinterpret_cast<HMENU>(703),instance,nullptr);
        CreateWindowExW(0,L"BUTTON",L"닫기",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_DEFPUSHBUTTON,px(320),px(174),px(75),px(31),hwnd,reinterpret_cast<HMENU>(704),instance,nullptr);
        return 0;
    }
    case WM_HSCROLL:
        if(reinterpret_cast<HWND>(lp)==musicSlider)setAudioVolume(vibeaudio::Bus::Music,musicSlider,musicValue);
        else if(reinterpret_cast<HWND>(lp)==effectsSlider)setAudioVolume(vibeaudio::Bus::Effects,effectsSlider,effectsValue);
        if(LOWORD(wp)==TB_ENDTRACK)saveAudioPreferences();
        return 0;
    case WM_COMMAND:
        if(LOWORD(wp)==703){runtimeAudio.setBusVolume(vibeaudio::Bus::Music,100);runtimeAudio.setBusVolume(vibeaudio::Bus::Effects,100);SendMessageW(musicSlider,TBM_SETPOS,TRUE,100);SendMessageW(effectsSlider,TBM_SETPOS,TRUE,100);SetWindowTextW(musicValue,L"100%");SetWindowTextW(effectsValue,L"100%");saveAudioPreferences();return 0;}
        if(LOWORD(wp)==704){DestroyWindow(hwnd);return 0;}
        break;
    case WM_CLOSE: DestroyWindow(hwnd);return 0;
    case WM_DESTROY:
        saveAudioPreferences();
        audioSettingsWindow=nullptr;musicSlider=effectsSlider=musicValue=effectsValue=nullptr;
        if(window&&IsWindow(window)&&!closeRequested){EnableWindow(window,TRUE);ShowWindow(window,SW_SHOW);SetActiveWindow(window);SetFocus(view);}
        return 0;
    }
    return DefWindowProcW(hwnd,message,wp,lp);
}
void showAudioSettings() {
    if(audioSettingsWindow){ShowWindow(audioSettingsWindow,SW_SHOWNORMAL);SetForegroundWindow(audioSettingsWindow);return;}
    loadAudioPreferences();keys.clear();jumps=0;interacts=0;input();EnableWindow(window,FALSE);
    audioSettingsWindow=CreateWindowExW(WS_EX_DLGMODALFRAME,AudioSettingsClass,L"게임 소리 설정",WS_CAPTION|WS_SYSMENU|WS_POPUP,
        CW_USEDEFAULT,CW_USEDEFAULT,px(430),px(252),window,nullptr,instance,nullptr);
    if(!audioSettingsWindow){EnableWindow(window,TRUE);SetActiveWindow(window);SetFocus(view);return;}
    RECT owner{};GetWindowRect(window,&owner);RECT dialog{};GetWindowRect(audioSettingsWindow,&dialog);
    SetWindowPos(audioSettingsWindow,nullptr,owner.left+(owner.right-owner.left-(dialog.right-dialog.left))/2,
                 owner.top+(owner.bottom-owner.top-(dialog.bottom-dialog.top))/2,0,0,SWP_NOSIZE|SWP_NOZORDER|SWP_SHOWWINDOW);
    SetFocus(musicSlider);
}
LRESULT CALLBACK windowSettingsProc(HWND hwnd,UINT message,WPARAM wp,LPARAM lp) {
    switch(message){
    case WM_CTLCOLORSTATIC: case WM_CTLCOLOREDIT: case WM_CTLCOLORBTN: case WM_CTLCOLORLISTBOX:
        return chrome::colorControl(reinterpret_cast<HDC>(wp),reinterpret_cast<HWND>(lp),message);
    case WM_ERASEBKGND: {
        RECT bounds{};GetClientRect(hwnd,&bounds);chrome::fill(reinterpret_cast<HDC>(wp),bounds,chrome::workspace);return 1;
    }
    case WM_CREATE: {
        const auto text=[&](const wchar_t *value,int x,int y,int width,int height){HWND control=CreateWindowExW(0,L"STATIC",value,WS_CHILD|WS_VISIBLE|SS_LEFT|SS_CENTERIMAGE,px(x),px(y),px(width),px(height),hwnd,nullptr,instance,nullptr);if(control){SendMessageW(control,WM_SETFONT,reinterpret_cast<WPARAM>(font),TRUE);chrome::styleText(control,chrome::Surface::Panel);}return control;};
        text(L"창 크기는 이 게임의 현재 사용자 계정에 저장됩니다. 전체 화면을 종료하면 마지막으로 저장한 창 크기를 복원합니다.",20,18,380,42);
        text(L"창 크기",22,82,74,28);
        windowSizeCombo=CreateWindowExW(0,WC_COMBOBOXW,L"",WS_CHILD|WS_VISIBLE|WS_TABSTOP|CBS_DROPDOWNLIST,px(98),px(82),px(294),px(120),hwnd,reinterpret_cast<HMENU>(801),instance,nullptr);
        if(windowSizeCombo){SendMessageW(windowSizeCombo,WM_SETFONT,reinterpret_cast<WPARAM>(font),TRUE);chrome::styleText(windowSizeCombo,chrome::Surface::Field);}
        for(const wchar_t *label:{L"플랫폼 기본 크기",L"컴팩트 · 960 × 600",L"HD · 1280 × 720",L"대형 · 1600 × 900"})SendMessageW(windowSizeCombo,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label));
        SendMessageW(windowSizeCombo,CB_SETCURSEL,windowPreset,0);
        CreateWindowExW(0,L"BUTTON",L"적용",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_DEFPUSHBUTTON,px(235),px(145),px(75),px(31),hwnd,reinterpret_cast<HMENU>(802),instance,nullptr);
        CreateWindowExW(0,L"BUTTON",L"닫기",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,px(317),px(145),px(75),px(31),hwnd,reinterpret_cast<HMENU>(803),instance,nullptr);
        return 0;
    }
    case WM_COMMAND:
        if(LOWORD(wp)==802){updateWindowPresetFromDialog();return 0;}
        if(LOWORD(wp)==803){DestroyWindow(hwnd);return 0;}
        break;
    case WM_CLOSE: DestroyWindow(hwnd);return 0;
    case WM_DESTROY:
        windowSettingsWindow=nullptr;windowSizeCombo=nullptr;
        if(window&&IsWindow(window)&&!closeRequested){EnableWindow(window,TRUE);ShowWindow(window,SW_SHOW);SetActiveWindow(window);SetFocus(view);}
        return 0;
    }
    return DefWindowProcW(hwnd,message,wp,lp);
}
void showWindowSettings() {
    if(!stateReceived)return;
    if(windowSettingsWindow){ShowWindow(windowSettingsWindow,SW_SHOWNORMAL);SetForegroundWindow(windowSettingsWindow);return;}
    loadWindowPreferences();keys.clear();jumps=0;interacts=0;input();EnableWindow(window,FALSE);
    windowSettingsWindow=CreateWindowExW(WS_EX_DLGMODALFRAME,WindowSettingsClass,L"게임 창 크기",WS_CAPTION|WS_SYSMENU|WS_POPUP,
        CW_USEDEFAULT,CW_USEDEFAULT,px(430),px(230),window,nullptr,instance,nullptr);
    if(!windowSettingsWindow){EnableWindow(window,TRUE);SetActiveWindow(window);SetFocus(view);return;}
    RECT owner{};GetWindowRect(window,&owner);RECT dialog{};GetWindowRect(windowSettingsWindow,&dialog);
    chrome::darkTitle(windowSettingsWindow);
    SetWindowPos(windowSettingsWindow,nullptr,owner.left+(owner.right-owner.left-(dialog.right-dialog.left))/2,
                 owner.top+(owner.bottom-owner.top-(dialog.bottom-dialog.top))/2,0,0,SWP_NOSIZE|SWP_NOZORDER|SWP_SHOWWINDOW);
    SetFocus(windowSizeCombo);
}
void updateGameMenu() {
    if (!window || !GetMenu(window)) return;
    HMENU gameMenu=GetSubMenu(GetMenu(window),0);
    if(!gameMenu)return;
    bool saveEnabled=false;
    if(playerState.contains("projectSave")&&playerState["projectSave"].is_object())
        saveEnabled=playerState["projectSave"].value("saveEnabled",false);
    EnableMenuItem(gameMenu,NewGame,MF_BYCOMMAND|((!playing&&!connectionFailed)?MF_ENABLED:MF_GRAYED));
    EnableMenuItem(gameMenu,ContinueGame,MF_BYCOMMAND|((!playing&&playerState.value("savegameContinueAvailable",false)&&!connectionFailed)?MF_ENABLED:MF_GRAYED));
    EnableMenuItem(gameMenu,SaveCheckpoint,MF_BYCOMMAND|((playing&&saveEnabled&&checkpointSaveRequestId.empty()&&!connectionFailed)?MF_ENABLED:MF_GRAYED));
    EnableMenuItem(gameMenu,SaveSlots,MF_BYCOMMAND|(slotui::available(playerState)&&!connectionFailed?MF_ENABLED:MF_GRAYED));
    EnableMenuItem(gameMenu,StopGame,MF_BYCOMMAND|(playing&&!connectionFailed?MF_ENABLED:MF_GRAYED));
    EnableMenuItem(gameMenu,SoundSettings,MF_BYCOMMAND|(!connectionFailed&&!closeRequested?MF_ENABLED:MF_GRAYED));
    EnableMenuItem(gameMenu,WindowSettings,MF_BYCOMMAND|(stateReceived&&!connectionFailed&&!closeRequested?MF_ENABLED:MF_GRAYED));
    DrawMenuBar(window);
}
void frameStatus(const Json &frame) {
    const auto &state=frame.at("status");
    const auto mode=state.value("mode",std::string{});
    auto score=mode=="won"?std::wstring(L"목표 달성"):mode=="lost"?std::wstring(L"다시 도전"):
        customMode?std::wstring(L"사용자 정의 게임"):L"수정 "+std::to_wstring(state.value("collected",0))+L" / "+std::to_wstring(state.value("goal",0));
    if(mode!="won"&&mode!="lost"&&state.contains("remaining")&&state["remaining"].is_number())
        score=L"남은 시간 "+std::to_wstring(state["remaining"].get<int>())+L"초";
    SetWindowTextW(progress,score.c_str());status(wide(state.value("message","")));
}
void acknowledgeSavegameFrameIfNeeded(const Json &frame) {
    if(savegameFrameAckRequestId.empty()||frame.value("visitEpoch",std::string{})!=savegameFrameAckVisitEpoch||
       frame.value("resourceRevision",uint64_t{})!=savegameFrameAckResourceRevision)return;
    transport.send({{"type","runtimeFrameAccepted"},{"saveRequestId",savegameFrameAckRequestId},
                    {"visitEpoch",savegameFrameAckVisitEpoch},{"resourceRevision",savegameFrameAckResourceRevision}});
    savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;
}
void graphicsFailureStatus(const std::wstring &value) {
    lastMessage=value+L" R 또는 다시 시작으로 복구를 시도하세요. 계속 실패하면 앱을 다시 실행하세요.";
    SetWindowTextW(message,lastMessage.c_str()); // Also visible before the prepare callback latches the fault.
}
void input() {
    if (connectionFailed || closeRequested) return;
    const bool blocked=viewport&&viewport->runtimeUIBlocked();
    lastUIBlocked=blocked;lastUISuspended=viewport&&viewport->runtimeUISuspended();
    const bool manualPause=paused&&!(viewport&&viewport->runtimeUIEnabled());
    runtimeAudio.setPaused(manualPause||!active||lastUISuspended);
    transport.send({{"type", "input"}, {"keys", blocked?std::set<std::string>{}:keys}, {"jump", jumps}, {"interact", interacts}, {"paused", manualPause || !active || lastUISuspended}});
}
void pauseGame(bool value) {
    if(viewport&&viewport->runtimeUIEnabled()){viewport->runtimeUIIntent(value?"pause":"resume");return;}
    if (connectionFailed || closeRequested) return;
    paused = value;
    keys.clear();
    input();
    SetWindowTextW(pauseButton, paused ? L"계속하기" : L"일시 정지");
    status(lastMessage);
    SetFocus(view);
}
void startGame() {
    keys.clear();
    jumps = 0;
    interacts = 0;
    paused = false;
    SetWindowTextW(progress, L"");
    SetWindowTextW(pauseButton, L"일시 정지");
    ShowWindow(view, SW_HIDE);
    status(L"게임을 다시 시작합니다.");
    transport.send({{"type", "playGame"}});
    input();
    SetFocus(view);
}
runtimegpu::Recovery recoverGraphics() {
    if(connectionFailed||closeRequested){graphicsRecovery.cancelRestart();return runtimegpu::Recovery::Idle;}
    std::wstring error;
    const auto result=graphicsRecovery.advance(runtimegpu::Client::Player,playing,viewport->runtimeBusy(),
        [&]{viewport->stopRuntime();viewport->playing(false);return viewport->backend(backend,error);},
        []{transport.send({{"type","ready"}});},[]{startGame();});
    if(result==runtimegpu::Recovery::Failed)graphicsFailureStatus(error);
    return result;
}
void restart() {
    if(viewport&&viewport->runtimeUIEnabled()){SetWindowTextW(progress,L"");viewport->runtimeUIIntent("restart");return;}
    if(connectionFailed||closeRequested)return;
    graphicsRecovery.requestRestart();
    if(recoverGraphics()==runtimegpu::Recovery::Waiting)
        status(L"게임 정지를 기다린 뒤 그래픽 장치를 복구합니다.");
}
void toggleFullscreen() {
    applyWindowMode(fullscreen?VRPlayerWindowModeWindowed:VRPlayerWindowModeFullscreen,true);
}
void layout() {
    if (!view) return;
    RECT r{};
    GetClientRect(window, &r);
    const int width = int(r.right), height = int(r.bottom);
    const int top = px(51), bottom = px(53), gutter = px(14), button = px(91), gap = px(7);
    MoveWindow(title, gutter, px(15), std::max(px(100), width - px(480)), px(24), TRUE);
    MoveWindow(progress, std::max(gutter, width-px(460)), px(16), px(153), px(22), TRUE);
    int left = width-gutter-3*button-2*gap;
    for (HWND control : {restartButton, pauseButton, fullscreenButton}) {
        MoveWindow(control, left, px(10), button, px(31), TRUE);
        left += button+gap;
    }
    MoveWindow(view, 0, top, width, std::max(1, height-top-bottom), TRUE);
    MoveWindow(message, gutter, height-bottom+px(8), std::max(1,width-2*gutter), px(21), TRUE);
    InvalidateRect(window, nullptr, TRUE);
    InvalidateRect(view, nullptr, FALSE);
}
void sceneChanged(const Json &scene) {
    customMode = scene.value("rules",Json::object()).value("mode","") == "custom";
    viewport->authoredLights(scene);
    float extent = 10;
    poses = poseio::scene(scene, actor, extent);
    viewport->setTheme(scene.value("theme", "grove"));
    viewport->fit(extent);
    viewport->playing(true);
    viewport->transform(poses);
    viewport->follow(actor);
}
void packet(Packet packet) {
    const auto &data = packet.data;
    const auto type = data.value("type", "");
    slotui::packet(data);
    if (type == "connectionError") {
        connectionFailed = true; playing = paused = false; keys.clear(); runtimeAudio.resetSession(); viewport->stopRuntime();graphicsRecovery.cancelRestart();
        checkpointSaveRequestId.clear();
        EnableWindow(restartButton, FALSE); EnableWindow(pauseButton, FALSE);
        updateGameMenu();
        SetWindowTextW(progress, L"연결 끊김");
        status(wide(data.value("message", "호스트 연결이 끊겼습니다.")));
        connectionui::show(window,font,wide(data.value("message","호스트 연결이 끊겼습니다.")));
        if (smoke) {
            diagnostic({{"type", "native-game"}, {"ok", false}, {"error", data.value("message", "연결 실패")}});
            PostMessageW(window, WM_CLOSE, 0, 0);
        }
        return;
    }
    if (connectionFailed || type == "closed") return;
    if(type=="runtimeUIAck"){viewport->runtimeUIAck(data);paused=viewport->runtimeUIPhase()=="paused";keys.clear();input();SetWindowTextW(pauseButton,paused?L"계속하기":L"일시 정지");return;}
    if(type=="runtimePrepare"){
        savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;
        size_t count=0;for(const auto &part:packet.parts)count+=part.vertices.size()/part.stride();
        const Json epoch=data.at("visitEpoch"),revision=data.at("resourceRevision");
        viewport->runtimePrepare(data,std::move(packet.parts),[epoch,revision,count](bool ok,std::wstring error){
            Json ack={{"type","runtimePrepared"},{"visitEpoch",epoch},{"resourceRevision",revision},{"ok",ok}};
            if(ok&&viewport->runtimeUIEnabled())ack["uiViewport"]=viewport->runtimeUIViewportACK();
            if(!ok){
                ack["message"]="실행 GPU 자원을 준비하지 못했습니다.";
                if(viewport->needsGraphicsRecovery())graphicsFailureStatus(error);else status(error);
            }else vertices=count;
            graphicsRecovery.prepared(ok,viewport->needsGraphicsRecovery(),[&]{transport.send(std::move(ack));});
            recoverGraphics();
        });return;
    }
    if(type=="runtimeCancel"){
        savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;
        runtimecatalog::fields(data,{"type","visitEpoch","resourceRevision"},{"type","visitEpoch","resourceRevision"});
        viewport->runtimeCancel(runtimecatalog::id(data.at("visitEpoch")),runtimecatalog::integer(data.at("resourceRevision"),1));return;
    }
    if (type == "state") {
        const auto previousLevel=level;
        const bool wasPlaying=playing;
        playerState=data;
        stateReceived=true;
        loadAudioPreferences();
        loadWindowPreferences();
        if(data.contains("savegameSlotReceipt")&&data["savegameSlotReceipt"].is_object()&&
           data["savegameSlotReceipt"].value("requestId",std::string{})==checkpointSaveRequestId)
            checkpointSaveRequestId.clear();
        auto scene = data.at("scene");
        if (data.contains("transforms")) scene["transforms"] = data.at("transforms");
        const auto game = wide(data.value("projectName", "Vibereal"));
        const auto name = wide(scene.value("name", ""));
        SetWindowTextW(window, game.c_str());
        SetWindowTextW(title, (game + L"  ·  " + name).c_str());
        const auto next = data.value("activeLevelId", "");
        const bool nextPlaying=data.value("playing", false);
        if((wasPlaying&&!nextPlaying)||(wasPlaying&&next!=previousLevel))runtimeAudio.resetSession();
        if (next != level || poses.empty()) {
            if(!viewport->runtimeDisplay())ShowWindow(view, SW_HIDE);
            level = next;
            sceneChanged(scene);
            SetWindowTextW(progress, L"");
        }
        playing = nextPlaying;
        if(!playing){savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;}
        graphicsRecovery.hostState(playing);
        if(playing&&graphicsRecovery.takeStopRequest())transport.send({{"type","stop"}});
        if (!playing) {viewport->stopRuntime();viewport->playing(false);ShowWindow(view, SW_HIDE);}
        if (playing && !wasPlaying) {viewport->playing(true);input();}
        EnableWindow(pauseButton, playing);
        if(!graphicsRecovery.faulted())status(wide(data.value("message", "")));
        updateGameMenu();
        recoverGraphics();
    } else if (type == "mesh") {
        vertices = 0;
        for (const auto &part : packet.parts) vertices += part.vertices.size()/part.stride();
        viewport->meshAsync(std::move(packet.parts),[](bool ok,std::wstring error){
            if(!ok){
                if(viewport->needsGraphicsRecovery())graphicsFailureStatus(error);else status(error);
                if(viewport->needsGraphicsRecovery()){
                    graphicsRecovery.fail();
                    if(graphicsRecovery.takeStopRequest())transport.send({{"type","stop"}});
                }
            }
            else viewport->transform(poses);
            InvalidateRect(view,nullptr,FALSE);
            recoverGraphics();
        });
    } else if (type == "frame" && playing && !graphicsRecovery.faulted()) {
        const auto &frame = data.at("frame");
        runtimeAudio.setPaused(paused||!active||(viewport&&viewport->runtimeUISuspended()));
        runtimeAudio.consume(frame,playerState.value("scene",Json::object()));
        const auto requestId=data.value("saveRequestId",std::string{});
        if(!requestId.empty()&&frame.contains("visitEpoch")&&frame.contains("resourceRevision")){
            savegameFrameAckRequestId=requestId;savegameFrameAckVisitEpoch=frame.at("visitEpoch").get<std::string>();
            savegameFrameAckResourceRevision=frame.at("resourceRevision").get<uint64_t>();
        }
        if(frame.contains("visitEpoch")){
            bool applied=false;std::wstring error;
            if(!viewport->runtimeFrame(frame,applied,error)){
                savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;
                viewport->stopRuntime();status(error);
                transport.send({{"type","runtimePrepared"},{"visitEpoch",frame.at("visitEpoch")},{"resourceRevision",frame.at("resourceRevision")},{"ok",false},{"message","실행 프레임을 표시할 수 없습니다."}});return;
            }
            if(!applied)return;
            if(!viewport->runtimeUIEnabled())acknowledgeSavegameFrameIfNeeded(frame);
        }else{
            if(viewport->runtimeBusy()||viewport->runtimeDisplay())return;
        for (const auto &pose : frame.at("poses")) {
            auto found = poses.find(pose.at("id").get<std::string>());
            if (found != poses.end()) {
                poseio::apply(found->second, pose);
            }
        }
        for (auto &[id, pose] : poses) pose.hidden = false;
        for (const auto &id : frame.at("hidden")) {
            auto found = poses.find(id.get<std::string>());
            if (found != poses.end()) found->second.hidden = true;
        }
        viewport->transform(poses);
        viewport->follow(actor);
        }
        ShowWindow(view, SW_SHOW);
        if(!viewport->runtimeUIEnabled())frameStatus(frame);
        ++frames;
        if (smoke && frames >= 3 && vertices > 0 && !graphicsRecovery.faulted()) {
            std::array<unsigned char,3> rgb{};
            smokeOK = viewport->draw(&rgb);
            diagnostic({{"type", "native-game"}, {"backend", viewport->driver()}, {"vertices", vertices},
                        {"poses", frame.at("poses").size()}, {"rgb", rgb}, {"ok", smokeOK}});
            PostMessageW(window, WM_CLOSE, 0, 0);
        }
    } else if (type == "notice") {
        if(!checkpointSaveRequestId.empty()&&data.value("saveRequestId",std::string{})==checkpointSaveRequestId&&
           data.value("pending",true)==false){checkpointSaveRequestId.clear();updateGameMenu();}
        if(!graphicsRecovery.faulted())status(wide(data.value("message", "")));
    }
    else if (type == "document") {
        if (!documentWindow)
            documentWindow = CreateWindowExW(WS_EX_CONTROLPARENT,DocumentClass,L"오픈소스 라이선스",
                WS_OVERLAPPEDWINDOW,CW_USEDEFAULT,CW_USEDEFAULT,px(760),px(580),window,nullptr,instance,nullptr);
        if (documentWindow) {
            std::wstring text = wide(data.value("text", "")), content;
            content.reserve(text.size());
            for (wchar_t character : text) { if (character == L'\n') content += L'\r'; content += character; }
            SetWindowTextW(documentText,content.c_str());
            ShowWindow(documentWindow,SW_SHOWNORMAL);
            SetForegroundWindow(documentWindow);
            SetFocus(documentText);
        }
    }
    InvalidateRect(view, nullptr, FALSE);
}
std::string movement(WPARAM key) {
    switch (key) {
    case 'W': return "KeyW";
    case 'A': return "KeyA";
    case 'S': return "KeyS";
    case 'D': return "KeyD";
    case VK_UP: return "ArrowUp";
    case VK_LEFT: return "ArrowLeft";
    case VK_DOWN: return "ArrowDown";
    case VK_RIGHT: return "ArrowRight";
    default: return {};
    }
}
LRESULT CALLBACK viewProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_TIMER:
        if((wp==Viewport::RuntimePollTimer||wp==Viewport::RuntimeUIPollTimer)&&viewport){viewport->pollRuntime();if(lastUIBlocked!=viewport->runtimeUIBlocked()||lastUISuspended!=viewport->runtimeUISuspended()){keys.clear();input();}}
        return 0;
    case WM_ERASEBKGND: return 1;
    case WM_SIZE:if(viewport){viewport->runtimeUIResize();if(viewport->runtimeUIEnabled()){keys.clear();input();}}return 0;
    case WM_LBUTTONDOWN:{
        SetFocus(hwnd);
        if(!playing||!active||connectionFailed||closeRequested)return 0;
        if(viewport&&viewport->runtimeUIEnabled()){
            const bool blocked=viewport->runtimeUIBlocked();
            const bool consumed=viewport->runtimeUIPointerDown(GET_X_LPARAM(lp),GET_Y_LPARAM(lp));
            if(consumed){SetCapture(hwnd);if(GetCapture()!=hwnd)viewport->runtimeUICancelPointer();return 0;}
            if(blocked||paused)return 0;
        }else if(paused){
            return 0;
        }
        ++interacts;input();return 0;
    }
    case WM_LBUTTONUP:if(viewport&&GetCapture()==hwnd){viewport->runtimeUIPointerUp(GET_X_LPARAM(lp),GET_Y_LPARAM(lp));ReleaseCapture();}return 0;
    case WM_CAPTURECHANGED:if(viewport)viewport->runtimeUICancelPointer();return 0;
    case WM_KILLFOCUS:if(viewport)viewport->runtimeUICancelPointer();keys.clear();input();return 0;
    case WM_GETDLGCODE: return DLGC_WANTARROWS | DLGC_WANTCHARS;
    case WM_PAINT: {
        PAINTSTRUCT ps;
        BeginPaint(hwnd, &ps);
        if (viewport && !graphicsRecovery.faulted() && !viewport->draw()) {
            graphicsRecovery.fail();auto token=viewport->runtimeToken();
            if(token.is_object()&&playing){
                token["type"]="runtimePrepared";token["ok"]=false;token["message"]="게임 그래픽 장치가 응답하지 않습니다.";
                viewport->stopRuntime();
                graphicsRecovery.prepared(false,true,[&]{transport.send(std::move(token));});
            }else if(hostStarted&&graphicsRecovery.takeStopRequest())transport.send({{"type","stop"}});
            graphicsFailureStatus(L"그래픽 장치가 응답하지 않습니다.");
        }
        EndPaint(hwnd, &ps);
        return 0;
    }
    }
    return DefWindowProcW(hwnd, msg, wp, lp);
}
LRESULT CALLBACK playerProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_CTLCOLORSTATIC: case WM_CTLCOLORBTN:
        return chrome::colorControl((HDC)wp, (HWND)lp, msg);
    case runtimeaudio::outputDeviceChangedMessage:
        if (!closeRequested) runtimeAudio.defaultOutputDeviceChanged();
        return 0;
    case WM_DRAWITEM: if (chrome::drawButton(*(DRAWITEMSTRUCT *)lp)) return TRUE; break;
    case WM_PAINT: {
        PAINTSTRUCT ps;
        HDC dc = BeginPaint(hwnd, &ps);
        RECT r{}; GetClientRect(hwnd, &r);
        chrome::fill(dc, r, chrome::workspace);
        r = {px(14), r.bottom-px(24), r.right-px(14), r.bottom-px(3)};
        SetBkMode(dc, TRANSPARENT); SetTextColor(dc, chrome::muted);
        auto old = SelectObject(dc, font);
        const std::wstring controls=L"WASD / 방향키 이동   ·   Space 점프   ·   "+wide(interactionkey::label(creatorInteractionKey))+L"/화면 클릭 상호작용   ·   R 재시작   ·   Esc 일시 정지   ·   F11 전체 화면";
        if (!connectionFailed) DrawTextW(dc, controls.c_str(), -1, &r, DT_SINGLELINE | DT_END_ELLIPSIS);
        SelectObject(dc, old); EndPaint(hwnd, &ps); return 0;
    }
    case WM_ERASEBKGND: return 1;
    case WM_SIZE: if(connectionFailed)connectionui::layout(window);else layout(); return 0;
    case WM_GETMINMAXINFO: ((MINMAXINFO *)lp)->ptMinTrackSize = {px(760),px(480)}; return 0;
    case WM_ACTIVATEAPP:
        active = wp != 0;
        keys.clear(); input(); return 0;
    case WM_COMMAND:
        if (closeRequested) return 0;
        switch (LOWORD(wp)) {
        case Restart: restart(); break;
        case Pause: pauseGame(!paused); break;
        case Fullscreen: toggleFullscreen(); break;
        case Exit: PostMessageW(hwnd,WM_CLOSE,0,0); break;
        case connectionui::Close: PostMessageW(hwnd,WM_CLOSE,0,0); break;
        case Licenses:
            pauseGame(true);
            transport.send({{"type","licenses"}});
            break;
        case ContinueGame: if(!playing&&playerState.value("savegameContinueAvailable",false))transport.send({{"type","continueGame"}}); break;
        case NewGame: if(!playing)transport.send({{"type","newGame"}}); break;
        case SaveCheckpoint:
            if(playing&&!connectionFailed&&checkpointSaveRequestId.empty()&&playerState.contains("projectSave")&&playerState["projectSave"].is_object()&&playerState["projectSave"].value("saveEnabled",false)){
                checkpointSaveRequestId="checkpoint-save-"+std::to_string(GetCurrentProcessId())+"-"+std::to_string(++checkpointSaveSerial);
                transport.send({{"type","checkpointSave"},{"saveRequestId",checkpointSaveRequestId}});
                updateGameMenu();
            }
            break;
        case SaveSlots:
            if(slotui::available(playerState))try{slotui::open(window,instance,font,dpi,playerState,[](Json request){transport.send(std::move(request));});}
            catch(const std::exception &error){status(wide(error.what()));}
            break;
        case SoundSettings: showAudioSettings(); break;
        case WindowSettings: showWindowSettings(); break;
        case StopGame:
            if(playing){savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;transport.send({{"type","stop"}});}
            break;
        }
        return 0;
    case HostMessage:
        for (auto &p : transport.receive()) {
            try { packet(std::move(p)); }
            catch (const std::exception &) { status(L"게임 데이터를 읽을 수 없습니다. 다시 시작해 주세요."); }
        }
        return 0;
    case WM_TIMER:
        diagnostic({{"type","native-game"},{"ok",false},{"error","게임 프레임 대기 시간 초과"}});
        PostMessageW(hwnd,WM_CLOSE,0,0); return 0;
    case WM_CLOSE:
        if(!slotui::confirmClose())return 0;
        closeRequested=true;
        if(audioSettingsWindow)DestroyWindow(audioSettingsWindow);
        if(windowSettingsWindow)DestroyWindow(windowSettingsWindow);
        runtimeAudio.shutdownOutputDeviceNotifications();
        runtimeAudio.stop();
        if(viewport)viewport->stopRuntime();
        keys.clear();
        if (transport.requestQuit()) DestroyWindow(hwnd);
        else status(L"호스트에 종료를 알리는 중입니다…");
        return 0;
    case HostQuitMessage: DestroyWindow(hwnd); return 0;
    case WM_DESTROY: PostQuitMessage(0); return 0;
    }
    return DefWindowProcW(hwnd,msg,wp,lp);
}
LRESULT CALLBACK documentProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_CREATE:
        documentText = CreateWindowExW(WS_EX_CLIENTEDGE,L"EDIT",L"",WS_CHILD | WS_VISIBLE | WS_TABSTOP |
            ES_MULTILINE | ES_READONLY | ES_AUTOVSCROLL | WS_VSCROLL,0,0,0,0,hwnd,nullptr,instance,nullptr);
        SendMessageW(documentText,WM_SETFONT,(WPARAM)font,TRUE);
        SendMessageW(documentText,EM_SETLIMITTEXT,0x7ffffffe,0);
        return 0;
    case WM_SIZE:
        MoveWindow(documentText,0,0,LOWORD(lp),HIWORD(lp),TRUE); return 0;
    case WM_CLOSE:
        DestroyWindow(hwnd); SetFocus(view); return 0;
    case WM_DESTROY:
        documentWindow = documentText = nullptr; return 0;
    }
    return DefWindowProcW(hwnd,msg,wp,lp);
}
HWND control(const wchar_t *cls, const wchar_t *text, DWORD style, int id = 0) {
    HWND result = CreateWindowExW(0,cls,text,WS_CHILD | WS_VISIBLE | style,0,0,0,0,window,(HMENU)(INT_PTR)id,instance,nullptr);
    SendMessageW(result,WM_SETFONT,(WPARAM)font,TRUE);
    chrome::styleText(result,chrome::Surface::Workspace);
    if (id) chrome::styleButton(result,chrome::Button::Tool);
    return result;
}
void initFont() {
    const wchar_t *family = L"Malgun Gothic";
    HRSRC resource = FindResourceW(instance, MAKEINTRESOURCEW(11), RT_RCDATA);
    if (resource) {
        DWORD count = 0;
        privateFont = AddFontMemResourceEx(LockResource(LoadResource(instance,resource)),SizeofResource(instance,resource),nullptr,&count);
        if (privateFont && count) family = L"NanumGothic";
    }
    font = CreateFontW(-px(13),0,0,0,FW_NORMAL,FALSE,FALSE,FALSE,DEFAULT_CHARSET,OUT_DEFAULT_PRECIS,CLIP_DEFAULT_PRECIS,CLEARTYPE_QUALITY,DEFAULT_PITCH,family);
}
} // namespace

int runGameWindow(HINSTANCE app, int show, const std::string &requested, bool test,
                  const std::wstring &iconSource) {
    instance = app; backend = requested; smoke = test;
    creatorWindowPreset=VRPlayerWindowPlatformDefault;
    HRSRC windowPresetResource=FindResourceW(app,MAKEINTRESOURCEW(12),RT_RCDATA);
    if(windowPresetResource&&SizeofResource(app,windowPresetResource)==sizeof(DWORD)){
        HGLOBAL loaded=LoadResource(app,windowPresetResource);const BYTE *raw=loaded?static_cast<const BYTE *>(LockResource(loaded)):nullptr;
        if(raw){const uint32_t preset=uint32_t(raw[0])|(uint32_t(raw[1])<<8)|(uint32_t(raw[2])<<16)|(uint32_t(raw[3])<<24);if(vrPlayerWindowValidPreset(preset))creatorWindowPreset=preset;}
    }
    creatorWindowMode=VRPlayerWindowModeWindowed;
    HRSRC windowModeResource=FindResourceW(app,MAKEINTRESOURCEW(13),RT_RCDATA);
    if(windowModeResource&&SizeofResource(app,windowModeResource)==sizeof(DWORD)){
        HGLOBAL loaded=LoadResource(app,windowModeResource);const BYTE *raw=loaded?static_cast<const BYTE *>(LockResource(loaded)):nullptr;
        if(raw){const uint32_t mode=uint32_t(raw[0])|(uint32_t(raw[1])<<8)|(uint32_t(raw[2])<<16)|(uint32_t(raw[3])<<24);if(vrPlayerWindowValidMode(mode))creatorWindowMode=mode;}
    }
    creatorGraphicsQuality=VRPlayerGraphicsQualityStandard;
    HRSRC graphicsQualityResource=FindResourceW(app,MAKEINTRESOURCEW(14),RT_RCDATA);
    if(graphicsQualityResource&&SizeofResource(app,graphicsQualityResource)==sizeof(DWORD)){
        HGLOBAL loaded=LoadResource(app,graphicsQualityResource);const BYTE *raw=loaded?static_cast<const BYTE *>(LockResource(loaded)):nullptr;
        if(raw){const uint32_t quality=uint32_t(raw[0])|(uint32_t(raw[1])<<8)|(uint32_t(raw[2])<<16)|(uint32_t(raw[3])<<24);if(vrPlayerGraphicsQualityValid(quality))creatorGraphicsQuality=quality;}
    }
    creatorInteractionKey="KeyE";
    HRSRC interactionKeyResource=FindResourceW(app,MAKEINTRESOURCEW(15),RT_RCDATA);
    if(interactionKeyResource){const DWORD size=SizeofResource(app,interactionKeyResource);if(size==4||size==6){HGLOBAL loaded=LoadResource(app,interactionKeyResource);const char *raw=loaded?static_cast<const char *>(LockResource(loaded)):nullptr;if(raw){std::string candidate(raw,size);if(interactionkey::valid(candidate))creatorInteractionKey=std::move(candidate);}}}
    HDC screen = GetDC(nullptr); dpi = GetDeviceCaps(screen,LOGPIXELSX); ReleaseDC(nullptr,screen);
    PlayerIcons gameIcons;
    if (!gameIcons.load(iconSource, px(32), px(16))) {
        diagnostic({{"type", "game-icon-error"}, {"message", "게임 실행 파일의 아이콘을 읽을 수 없습니다."}});
        return 1;
    }
    initFont(); chrome::setup(dpi);
    INITCOMMONCONTROLSEX controls{sizeof(controls),ICC_BAR_CLASSES};InitCommonControlsEx(&controls);
    for (auto [name, procedure] : std::vector<std::pair<const wchar_t *,WNDPROC>>{{PlayerClass,playerProc},{GameViewClass,viewProc},{DocumentClass,documentProc},{AudioSettingsClass,audioSettingsProc},{WindowSettingsClass,windowSettingsProc}}) {
        WNDCLASSEXW cls{sizeof(WNDCLASSEXW)};
        cls.hInstance = app; cls.lpfnWndProc = procedure; cls.lpszClassName = name;
        cls.style = name == GameViewClass ? CS_OWNDC : 0;
        cls.hCursor = LoadCursor(nullptr,IDC_ARROW); cls.hIcon = LoadIconW(app,MAKEINTRESOURCEW(1)); cls.hIconSm = cls.hIcon;
        if (!RegisterClassExW(&cls)) return 1;
    }
    window = CreateWindowExW(0,PlayerClass,L"게임 준비 중",WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN,CW_USEDEFAULT,CW_USEDEFAULT,px(1100),px(740),nullptr,nullptr,app,nullptr);
    if (!window) return 1;
    runtimeAudio.watchDefaultOutputDevice(window);
    gameIcons.apply(window);
    chrome::darkTitle(window);
    HMENU menu = CreateMenu(), gameMenu = CreatePopupMenu(), helpMenu = CreatePopupMenu();
    AppendMenuW(gameMenu,MF_STRING,Restart,L"다시 시작\tR");
    AppendMenuW(gameMenu,MF_STRING,ContinueGame,L"이어 하기");
    AppendMenuW(gameMenu,MF_STRING,NewGame,L"새 게임");
    AppendMenuW(gameMenu,MF_STRING,SaveCheckpoint,L"현재 지점 저장");
    AppendMenuW(gameMenu,MF_STRING,SaveSlots,L"세이브 슬롯…");
    AppendMenuW(gameMenu,MF_STRING,SoundSettings,L"소리 설정…");
    AppendMenuW(gameMenu,MF_STRING,WindowSettings,L"창 크기 설정…");
    EnableMenuItem(gameMenu,WindowSettings,MF_BYCOMMAND|MF_GRAYED);
    AppendMenuW(gameMenu,MF_STRING,StopGame,L"메뉴로 돌아가기");
    AppendMenuW(gameMenu,MF_SEPARATOR,0,nullptr);
    AppendMenuW(gameMenu,MF_STRING,Pause,L"일시 정지 / 계속하기\tEsc");
    AppendMenuW(gameMenu,MF_STRING,Fullscreen,L"전체 화면 / 창 모드\tF11");
    AppendMenuW(gameMenu,MF_SEPARATOR,0,nullptr);
    AppendMenuW(gameMenu,MF_STRING,Exit,L"게임 종료\tAlt+F4");
    AppendMenuW(helpMenu,MF_STRING,Licenses,L"오픈소스 라이선스");
    AppendMenuW(menu,MF_POPUP,(UINT_PTR)gameMenu,L"게임");
    AppendMenuW(menu,MF_POPUP,(UINT_PTR)helpMenu,L"도움말");
    SetMenu(window,menu);
    SetWindowPos(window,nullptr,0,0,0,0,SWP_NOMOVE|SWP_NOSIZE|SWP_NOZORDER|SWP_FRAMECHANGED);
    RECT defaultClient{};GetClientRect(window,&defaultClient);
    platformDefaultWindowSize={MulDiv(defaultClient.right-defaultClient.left,96,dpi),MulDiv(defaultClient.bottom-defaultClient.top,96,dpi)};
    title = control(L"STATIC",L"게임 준비 중",SS_LEFT | SS_ENDELLIPSIS);
    progress = control(L"STATIC",L"",SS_RIGHT);
    message = control(L"STATIC",L"게임을 불러오고 있습니다.",SS_LEFT | SS_ENDELLIPSIS);
    restartButton = control(L"BUTTON",L"다시 시작",BS_OWNERDRAW | WS_TABSTOP,Restart);
    pauseButton = control(L"BUTTON",L"일시 정지",BS_OWNERDRAW | WS_TABSTOP,Pause);
    fullscreenButton = control(L"BUTTON",L"전체 화면",BS_OWNERDRAW | WS_TABSTOP,Fullscreen);
    view = control(GameViewClass,L"",WS_TABSTOP);
    viewport = std::make_unique<Viewport>(view,creatorGraphicsQuality);
    viewport->runtimeUISender([](Json packet){transport.send(std::move(packet));});
    viewport->runtimeUIDisplayed([](const Json &frame){if(playing&&!connectionFailed&&!closeRequested&&!graphicsRecovery.faulted()){acknowledgeSavegameFrameIfNeeded(frame);frameStatus(frame);}});
    if(smoke)viewport->runtimeUIProbe([](bool passed,const Json &frame){
        if(!playing||connectionFailed||closeRequested||graphicsRecovery.faulted())return;
        smokeOK=passed;
        diagnostic({{"type","native-game"},{"backend",viewport->driver()},{"vertices",vertices},{"poses",frame.at("poses").size()},
            {"uiFrame",frame.at("ui").at("frame")},{"ok",smokeOK},{"scope","opaque solid GPU readback and same displayed world/UI pair; text/image appearance unverified"},
            {"error",passed?"":"no safe opaque-solid sample or GPU readback mismatch"}});
        PostMessageW(window,WM_CLOSE,0,0);
    });
    std::wstring error;
    graphicsRecovery.backendResult(viewport->backend(backend,error));
    if (graphicsRecovery.faulted()) graphicsFailureStatus(error);
    layout(); ShowWindow(window,show == SW_HIDE ? SW_SHOWNORMAL : show); UpdateWindow(window); SetFocus(view);
    transport.start(window, "player");hostStarted=true;transport.send({{"type","ready"}});
    if(graphicsRecovery.takeStopRequest())transport.send({{"type","stop"}});
    if (smoke) SetTimer(window,1,45000,nullptr);
    MSG msg{};
    BOOL messageResult = 0;
    while ((messageResult = GetMessageW(&msg,nullptr,0,0)) > 0) {
        if(slotui::translate(msg))continue;
        if(windowSettingsWindow&&(msg.hwnd==windowSettingsWindow||IsChild(windowSettingsWindow,msg.hwnd))){
            if(IsDialogMessageW(windowSettingsWindow,&msg))continue;
            TranslateMessage(&msg);DispatchMessageW(&msg);continue;
        }
        if(audioSettingsWindow&&(msg.hwnd==audioSettingsWindow||IsChild(audioSettingsWindow,msg.hwnd))){
            if(IsDialogMessageW(audioSettingsWindow,&msg))continue;
            TranslateMessage(&msg);DispatchMessageW(&msg);continue;
        }
        if (documentWindow && (msg.hwnd == documentWindow || IsChild(documentWindow,msg.hwnd))) {
            if (msg.message == WM_KEYDOWN && msg.wParam == VK_ESCAPE) PostMessageW(documentWindow,WM_CLOSE,0,0);
            else { TranslateMessage(&msg); DispatchMessageW(&msg); }
            continue;
        }
        if (msg.message == WM_KEYDOWN || msg.message == WM_KEYUP) {
            const bool down = msg.message == WM_KEYDOWN, repeat = (msg.lParam & (1LL<<30)) != 0;
            const auto interaction = interactionkey::fromVirtualKey(static_cast<unsigned int>(msg.wParam));
            if (!interaction.empty()) {
                if (interaction == creatorInteractionKey) {
                    if (down && !repeat && !paused && playing && active && !connectionFailed && !closeRequested && !viewport->runtimeUIBlocked()) { ++interacts; input(); }
                    continue;
                }
                if (interaction == "KeyE") continue;
            }
            const auto key = movement(msg.wParam);
            if (!key.empty()) {
                if (down && !paused && playing && !viewport->runtimeUIBlocked()) keys.insert(key); else keys.erase(key);
                input(); continue;
            }
            if (down && !repeat) {
                if (msg.wParam == 'R') { restart(); continue; }
                if (msg.wParam == VK_ESCAPE) { pauseGame(!paused); continue; }
                if (msg.wParam == VK_F11) { toggleFullscreen(); continue; }
                if (msg.wParam == VK_SPACE && !paused && playing && !viewport->runtimeUIBlocked()) { ++jumps; input(); continue; }
            }
            if (down && msg.wParam == VK_TAB && IsDialogMessageW(window,&msg)) continue;
        }
        TranslateMessage(&msg); DispatchMessageW(&msg);
    }
    // GetMessage can fail without dispatching WM_DESTROY. Release all HWNDs
    // before their fonts, renderer and the owned exported-game HICONs.
    if (IsWindow(documentWindow)) DestroyWindow(documentWindow);
    slotui::shutdown();
    runtimeAudio.stop();
    if (IsWindow(window)) DestroyWindow(window);
    transport.finish(); viewport.reset(); DeleteObject(font);
    if (privateFont) RemoveFontMemResourceEx(privateFont);
    chrome::shutdown();
    return messageResult == -1 ? 1 : (smoke && !smokeOK ? 2 : 0);
}
