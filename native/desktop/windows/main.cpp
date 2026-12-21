#include "transport.hpp"
#include "chrome.hpp"
#include "asset_library.hpp"
#include "levels.hpp"
#include "player.hpp"
#include "pose_data.hpp"
#include "behavior_editor.hpp"
#include "prefab_editor.hpp"
#include "connection_failure.hpp"
#include "runtime_stage.hpp"
#include "game_ui_support.hpp"
#include "game_ui_designer.hpp"
#include "project_release_dialog.hpp"
#include "project_save_dialog.hpp"
#include "savegame_slots_dialog.hpp"
#include "project_generations_dialog.hpp"
#include "../shared/interaction_key.hpp"
#include "../shared/scene_hierarchy.hpp"
#include <commctrl.h>
#include <imm.h>
#include <mmsystem.h>
#include <shobjidl.h>
#include <shellapi.h>
#include <windowsx.h>
#include <wrl/client.h>
#include <algorithm>
#include <cmath>
#include <cstring>
#include <cstdio>
#include <cwctype>
#include <memory>
#include <set>
#include <unordered_map>

using Microsoft::WRL::ComPtr;
namespace {
constexpr UINT RefreshLibraryPreview = WM_APP + 2;
constexpr wchar_t StudioClass[] = L"Vibereal.NativeStudio", ViewClass[] = L"Vibereal.Viewport",
                  FormClass[] = L"Vibereal.Settings", SplitterClass[] = L"Vibereal.Splitter";
enum ID {
    NewGrove = 101,
    NewDusk,
    NewFrost,
    NewPhysics,
    Open,
    Save,
    SaveAs,
    DuplicateProject,
    ArchiveProject,
    Export,
    Import,
    Quit,
    Undo,
    Redo,
    Play,
    Stop,
    Settings,
    Project,
    Focus,
    Apply,
    Remove,
    Body,
    Plan,
    Selection,
    ResetModel,
    Help,
    Licenses,
    SearchActors,
    ConsoleTab,
    DrawerTab,
    AddMenu,
    ChooseAsset,
    AddAsset,
    ResetView,
    Projection,
    Shading,
    FileMenu,
    EditMenu,
    HelpMenu,
    Example,
    SceneSettings,
    EmptyFilter,
    BuiltinSource,
    ProjectSource,
    LibraryImport,
    LibrarySearch,
    LibraryList,
    LibraryRename,
    LibraryRemove,
    LibraryPreview,
    LibraryBaseColor = 242,
    BaseColorFirst = 4000,
    ProjFirst = 170,
    SolidMode = 175,
    WireMode,
    AssetFirst = 180,
    AddFirst = 200,
    ProjectRename = 237,
    LibraryReimport = 240,
    LibrarySourceEdit,
    LibraryUsage = 243,
    LibraryDeduplicate = 244,
    LibraryReplaceReferences = 245,
    LibraryFolder = 246,
    LibraryAudioPlay = 247,
    LibraryTags = 248,
    ReplaceAssetFirst = 5000,
    FormSave = 250,
    FormCancel,
    FormTest,
    FormProbe,
    ProviderChoice,
    ExportMac = 265,
    ExportWin64,
    ExportWinARM,
    ExportHTML,
    Transform,
    Components,
    GameLogic,
    ConvertPlayer,
    RuntimeVariables,
    ProjectComponentTypes,
    OpenProjectFolder,
    SaveProjectFolder,
    ResetWorkspaceLayout
};
constexpr UINT_PTR AudioPreviewTimer = 4;
constexpr int RecentProjectFirst = 30000;
constexpr int RecentProjectLimit = 10;
enum class Form { Settings, Project, Body, AssetName, AssetSource, AssetFolder, AssetMetadata, LevelCreate, LevelName, ProjectName, Portal, Transform };
const std::vector<std::string> kinds = {"crystal", "tree", "rock", "gate", "platform", "hazard", "lamp", "entity"};
const std::vector<std::wstring> kindNames = {L"수정", L"나무", L"바위", L"관문", L"단상", L"가시", L"등불", L"일반 엔티티"};
HINSTANCE instance;
HWND mainWindow, view, list, caption, inspectorTitle, prompt, promptLabel, sendButton, playButton, stopButton,
    status, modeLabel, driverLabel, form;
HFONT font, heading;
HANDLE privateFont;
HMENU menu, recentProjectsMenu;
int dpi = 96;
int rightPanelWidthDip = 0, outlinerHeightDip = 0;
int consoleDockHeightDip = 0, contentDockHeightDip = 0, levelsDockHeightDip = 0;
int currentRightPanelWidthDip = 0, currentOutlinerHeightDip = 0, currentDockHeightDip = 0;
std::vector<HWND> inspectorLabels, inspectorEdits, inspectorActions;
std::unique_ptr<Viewport> viewport;
Transport channel;
bool connectionFailed = false;
bool closeRequested = false;
std::wstring connectionError;
bool integrationSmoke = false;
void debugLine(const std::string &line);
Json state = Json::object(), scene = Json::object(), gameFrame = Json::object();
std::vector<std::string> ids;
std::set<std::string> outlinerExpandedIDs;
std::wstring outlinerQuery;
struct OutlinerNode {
    std::string id;
    std::wstring name, kind;
    int parent = -1;
    std::vector<size_t> children;
};
std::unordered_map<std::string, HTREEITEM> outlinerItems;
bool outlinerRefreshing = false, outlinerInitialized = false;
std::string selected, actor, requested = "auto", lastGraphicsError;
std::string savegameFrameAckRequestId, savegameFrameAckVisitEpoch;
uint64_t savegameFrameAckResourceRevision = 0;
bool isPlaying = false, dragging = false, panning = false, smoke = false, smokeOK = false,
     meshFailure = false;
runtimegpu::RecoveryGate graphicsRecovery;
bool hostStarted=false;
std::wstring initialProjectPath;
bool initialProjectOpenSent=false;
int jumpCount = 0, interactionCount = 0;
POINT lastMouse, mouseDown;
bool moved = false, appActive = true;
std::set<std::string> keys;
std::unordered_map<std::string, Pose> rest;
std::wstring lastNotice;

using chrome::Button;
using chrome::Icon;
using chrome::Surface;
enum class Dock { Closed, Console, Content, Levels };
enum class WorkspaceSplitter { None, Right, Inspector, Dock };
HWND rightSplitter, inspectorSplitter, dockSplitter;
WorkspaceSplitter activeSplitter = WorkspaceSplitter::None;
POINT splitterOrigin{};
int splitterRightStart = 0, splitterOutlinerStart = 0, splitterDockStart = 0;
levelui::Browser levels;
HWND levelSwitcher, levelTab;
std::string editSelection;
Dock dock = Dock::Console;
int assetIndex = 0, projectionIndex = 0;
bool projectSource = false, prefabSource = false;
prefabui::Browser prefabs;
std::string placedAsset;
AssetLibrary library;
HWND builtinSourceTab, projectSourceTab, prefabSourceTab, prefabActorButton, gameUIButton;
bool isWireframe = false;
const wchar_t *viewNames[] = {L"원근", L"상단", L"정면", L"우측"};
const char *projections[] = {"perspective", "top", "front", "right"};
const Icon actorIcons[] = {Icon::Crystal,  Icon::Tree,   Icon::Rock, Icon::Gate,
                           Icon::Platform, Icon::Hazard, Icon::Lamp, Icon::Level};
HWND outlinerTitle, detailsTab, sceneTab, searchActors, countLabel, viewKind, viewStyle, viewReset,
    detailsSection, projectionTab, drawerTab, consoleTab, addAsset, importAsset, example,
    worldButton, behaviorButton, sceneFile, doUndo, doRedo, addMenu, preferences, navFile, navEdit, navHelp, brand,
    shapeSection, searchEmpty;
std::vector<HWND> assetButtons, worldLabels, worldValues;
HMENU filePopup, editPopup, addPopup, helpPopup;
RECT toolbarArea{}, outlineArea{}, detailsArea{}, viewArea{}, dockArea{}, railArea{};
void layout();
void notice(std::wstring message);
void refreshRecentProjectsMenu();
void initFonts();
bool hasAssetSource(const std::string &id) {
    for (const auto &source : state.value("assetSourceIds", Json::array()))
        if (source.is_string() && source.get<std::string>() == id)
            return true;
    return false;
}
void showForm(Form which);
void closeForm();
HWND field(const std::string &key);
std::string editingAsset, editingAssetRevision, assetSourceDraft;
bool assetSourceSavePending = false;
Form currentForm;
Icon actorIcon(const std::string &kind) {
    if (kind == "player")
        return Icon::Player;
    auto it = std::find(kinds.begin(), kinds.end(), kind);
    return it == kinds.end() ? Icon::Level : actorIcons[it - kinds.begin()];
}
bool meshActor(const Json &o) {
    return (o.value("type", "") == "rock" || o.value("type", "") == "entity") && (o.contains("assetId") || o.contains("model"));
}
Json sceneSpeed() {
    for (const auto &o : scene.value("objects",Json::array())) {
        const auto components = o.value("components",Json::object());
        if (components.contains("controller")) return components.at("controller").at("speed");
    }
    return scene.value("speed",4);
}
std::wstring actorKindName(const std::string &kind) {
    if (kind == "player")
        return L"플레이어";
    auto it = std::find(kinds.begin(), kinds.end(), kind);
    return it == kinds.end() ? L"레벨" : kindNames[it - kinds.begin()];
}
int px(int value) {
    return MulDiv(value, dpi, 96);
}
std::wstring workspaceSettingsPath() {
    DWORD length = GetEnvironmentVariableW(L"LOCALAPPDATA", nullptr, 0);
    if (!length) return {};
    std::wstring directory(length, L'\0');
    DWORD copied = GetEnvironmentVariableW(L"LOCALAPPDATA", directory.data(), length);
    if (!copied || copied >= length) return {};
    directory.resize(copied);
    directory += L"\\Vibereal";
    CreateDirectoryW(directory.c_str(), nullptr);
    directory += L"\\Studio";
    CreateDirectoryW(directory.c_str(), nullptr);
    return directory + L"\\workspace.ini";
}
int readWorkspaceDimension(const wchar_t *key, int fallback) {
    const auto path = workspaceSettingsPath();
    return path.empty() ? fallback : int(GetPrivateProfileIntW(L"Workspace", key, fallback, path.c_str()));
}
void loadWorkspaceLayout() {
    rightPanelWidthDip = readWorkspaceDimension(L"RightPanelWidth", 0);
    outlinerHeightDip = readWorkspaceDimension(L"OutlinerHeight", 0);
    consoleDockHeightDip = readWorkspaceDimension(L"ConsoleHeight", 0);
    contentDockHeightDip = readWorkspaceDimension(L"ContentHeight", 0);
    levelsDockHeightDip = readWorkspaceDimension(L"LevelsHeight", 0);
}
void saveWorkspaceDimension(const wchar_t *key, int value) {
    const auto path = workspaceSettingsPath();
    if (path.empty()) return;
    const std::wstring text = std::to_wstring(value);
    WritePrivateProfileStringW(L"Workspace", key, text.c_str(), path.c_str());
}
void saveWorkspaceLayout() {
    saveWorkspaceDimension(L"RightPanelWidth", rightPanelWidthDip);
    saveWorkspaceDimension(L"OutlinerHeight", outlinerHeightDip);
    saveWorkspaceDimension(L"ConsoleHeight", consoleDockHeightDip);
    saveWorkspaceDimension(L"ContentHeight", contentDockHeightDip);
    saveWorkspaceDimension(L"LevelsHeight", levelsDockHeightDip);
}
void resetWorkspaceLayout() {
    rightPanelWidthDip = 0;
    outlinerHeightDip = 0;
    consoleDockHeightDip = 0;
    contentDockHeightDip = 0;
    levelsDockHeightDip = 0;
    saveWorkspaceLayout();
    layout();
    notice(L"패널 배치를 기본값으로 초기화했습니다.");
}
std::wstring wide(const std::string &value) {
    if (value.empty())
        return {};
    int n = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, value.data(), value.size(), nullptr, 0);
    if (!n)
        return {};
    std::wstring out(n, L' ');
    MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, value.data(), value.size(), out.data(), n);
    return out;
}
std::string utf8(const std::wstring &value) {
    if (value.empty())
        return {};
    int n = WideCharToMultiByte(CP_UTF8, 0, value.data(), value.size(), nullptr, 0, nullptr, nullptr);
    std::string out(n, ' ');
    WideCharToMultiByte(CP_UTF8, 0, value.data(), value.size(), out.data(), n, nullptr, nullptr);
    return out;
}
std::wstring contents(HWND control) {
    int count = GetWindowTextLengthW(control);
    std::wstring value(count + 1, 0);
    GetWindowTextW(control, value.data(), value.size());
    value.resize(wcslen(value.c_str()));
    return value;
}
std::wstring number(const Json &value) {
    return value.is_number() ? wide(value.dump()) : L"";
}
double parseNumber(HWND control) {
    auto value = contents(control);
    wchar_t *end = nullptr;
    double result = std::wcstod(value.c_str(), &end);
    if (end == value.c_str())
        throw std::runtime_error("number");
    while (iswspace(*end))
        ++end;
    if (*end || !std::isfinite(result))
        throw std::runtime_error("number");
    return result;
}
int whole(HWND w) {
    double n = parseNumber(w);
    if (n != std::floor(n) || n < 0 || n > 2147483647)
        throw std::runtime_error("integer");
    return static_cast<int>(n);
}
HWND widget(HWND parent, const wchar_t *cls, const wchar_t *text, DWORD style, int id = 0, DWORD ex = 0) {
    HWND w = CreateWindowExW(ex, cls, text, WS_CHILD | WS_VISIBLE | style, 0, 0, 5, 5, parent,
                             (HMENU)(INT_PTR)id, instance, nullptr);
    SendMessageW(w, WM_SETFONT, (WPARAM)font, FALSE);
    return w;
}
HWND label(HWND parent, const wchar_t *text) {
    return widget(parent, L"STATIC", text, SS_NOPREFIX | SS_CENTERIMAGE);
}
HWND button(HWND parent, const wchar_t *text, int id) {
    HWND w = widget(parent, L"BUTTON", text, WS_TABSTOP | BS_PUSHBUTTON, id);
    chrome::styleButton(w, Button::Plain, Icon::None);
    return w;
}
HWND edit(HWND parent, const wchar_t *text, DWORD style = 0) {
    HWND w = widget(parent, L"EDIT", text, WS_TABSTOP | ES_AUTOHSCROLL | style | WS_BORDER);
    chrome::decorateEdit(w, dpi);
    return w;
}
void place(HWND w, int x, int y, int width, int height) {
    MoveWindow(w, px(x), px(y), px(width), px(height), TRUE);
}
HWND command(const wchar_t *title, int id, Button style, Icon icon = Icon::None) {
    HWND w = button(mainWindow, title, id);
    chrome::styleButton(w, style, icon);
    return w;
}
HWND panelLabel(const wchar_t *name, Surface surf = Surface::Panel, COLORREF ink = chrome::text,
                bool bold = false) {
    HWND w = label(mainWindow, name);
    chrome::styleText(w, surf, ink);
    if (bold) {
        SetPropW(w, L"Vibereal.HeadingFont", (HANDLE)1);
        SendMessageW(w, WM_SETFONT, (WPARAM)heading, 0);
    }
    return w;
}
void visible(HWND w, bool yes) {
    if (w)
        ShowWindow(w, yes ? SW_SHOWNA : SW_HIDE);
}
void notice(std::wstring message);
void frameStatus(const Json &frame) {
    const auto &s=frame.at("status");
    std::wstring summary=wide(s.value("message",""));
    if(scene.value("rules",Json::object()).value("mode","")!="custom")summary+=L"   •   수정 "+number(s.at("collected"))+L" / "+number(s.at("goal"));
    if(s.contains("remaining")&&s.at("remaining").is_number())summary+=L"   •   "+number(s["remaining"])+L"초";
    if(lastNotice!=summary)notice(summary);
}
void acknowledgeSavegameFrameIfNeeded(const Json &frame) {
    if(savegameFrameAckRequestId.empty()||frame.value("visitEpoch",std::string{})!=savegameFrameAckVisitEpoch||
       frame.value("resourceRevision",uint64_t{})!=savegameFrameAckResourceRevision)return;
    channel.send({{"type","runtimeFrameAccepted"},{"saveRequestId",savegameFrameAckRequestId},
                  {"visitEpoch",savegameFrameAckVisitEpoch},{"resourceRevision",savegameFrameAckResourceRevision}});
    savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;
}
void refreshIndex();
void toggleDock(Dock next) {
    dock = dock == next ? Dock::Closed : next;
    layout();
    if (dock == Dock::Console && !isPlaying)
        SetFocus(prompt);
    else
        SetFocus(view);
}
void notice(std::wstring message) {
    lastNotice = std::move(message);
    SetWindowTextW(status, lastNotice.c_str());
    if (form)
        SetDlgItemTextW(form, 900, lastNotice.c_str());
}
void reviewAIPlan(const Json &packet) {
    const auto token = packet.value("planToken", std::string{});
    const auto revision = packet.value("baseProjectRevision", std::string{});
    const auto currentRevision = state.value("projectRevision", std::string{});
    const bool canRefine = packet.value("canRefine", false);
    if (connectionFailed || isPlaying || token.empty() || revision.empty() || revision != currentRevision) {
        if (!token.empty()) channel.send({{"type", "discardPlan"}, {"planToken", token}});
        notice(L"프로젝트가 변경되어 AI 변경안을 폐기했습니다. 최신 장면에서 다시 요청하세요.");
        return;
    }
    std::wstring details = wide(packet.value("summary", std::string("AI 변경안"))) + L"\n\n";
    if (packet.contains("changes") && packet.at("changes").is_array()) {
        for (const auto &change : packet.at("changes")) {
            if (!change.is_object()) continue;
            details += L"• " + wide(change.value("group", std::string{})) + L" · " + wide(change.value("name", std::string{})) +
                       L"\n  이전: " + wide(change.value("before", std::string("없음"))) +
                       L"\n  제안: " + wide(change.value("after", std::string("없음"))) + L"\n\n";
        }
    }
    UINT dialogFlags = MB_ICONINFORMATION | MB_YESNO | MB_DEFBUTTON2;
    if (canRefine) {
        details += L"\n추가 요청을 선택하면 지시를 더 입력해 이 변경안에 묶을 수 있습니다. 최대 6개 요청을 한 번에 적용합니다.\n\n예: 변경안 적용 · 아니오: 추가 요청 · 취소: 전체 폐기";
        dialogFlags = MB_ICONINFORMATION | MB_YESNOCANCEL | MB_DEFBUTTON3;
    }
    const int response = MessageBoxW(mainWindow, details.c_str(), L"AI 변경안 검토", dialogFlags);
    const bool current = !isPlaying && state.value("projectRevision", std::string{}) == revision;
    if (response == IDYES && current) {
        channel.send({{"type", "applyPlan"}, {"planToken", token}, {"baseProjectRevision", revision}});
        notice(L"AI 변경안을 저장하고 있습니다.");
    } else if (canRefine && response == IDNO && current) {
        channel.send({{"type", "refinePlanReady"}, {"planToken", token}, {"baseProjectRevision", revision}});
        notice(L"추가 요청을 입력하세요. 다음 미리보기에 기존 변경이 함께 표시됩니다.");
        if (prompt) SetFocus(prompt);
    } else {
        channel.send({{"type", "discardPlan"}, {"planToken", token}});
        notice(current ? L"AI 변경안을 적용하지 않았습니다." : L"프로젝트가 변경되어 오래된 AI 변경안을 적용하지 않았습니다.");
    }
}
void tx(const std::string &type) {
    const auto issue = gameuisupport::actionIssue(state, type);
    if (!issue.empty()) { notice(wide(issue)); return; }
    if((type=="play"||type=="playGame")&&graphicsRecovery.faulted()){
        notice(L"그래픽 장치를 복구하고 있습니다. 복구 후 다시 플레이하세요.");return;
    }
    channel.send({{"type", type}});
}
bool lastUIBlocked=false,lastUISuspended=false;
void input(bool paused = false) {
    const bool blocked=viewport&&viewport->runtimeUIBlocked();
    lastUIBlocked=blocked;lastUISuspended=viewport&&viewport->runtimeUISuspended();
    channel.send({{"type", "input"}, {"keys", blocked?std::set<std::string>{}:keys}, {"jump", jumpCount}, {"interact", interactionCount}, {"paused", paused||lastUISuspended}});
}
void releaseKeys(bool paused) {
    keys.clear();
    if (isPlaying)
        input(paused);
}
void sendSelection(const std::string &type) {
    channel.send({{"type", type}, {"selection", selected}});
}
const Json *object() {
    if (selected.empty() || !scene.contains("objects"))
        return nullptr;
    for (auto &o : scene["objects"])
        if (o.value("id", "") == selected)
            return &o;
    return nullptr;
}
void inspector() {
    const Json *obj = object();
    bool enabled = obj && !isPlaying;
    std::vector<std::string> fields = {"name", "x", "y", "z", "scale", "color"};
    for (size_t i = 0; i < fields.size(); ++i) {
        std::wstring text;
        if (obj && obj->contains(fields[i])) {
            const auto &val = obj->at(fields[i]);
            text = val.is_string() ? wide(val.get<std::string>()) : number(val);
        }
        SetWindowTextW(inspectorEdits[i], text.c_str());
        EnableWindow(inspectorEdits[i], enabled);
    }
    for (auto w : inspectorActions)
        EnableWindow(w, enabled);
    if (obj) {
        auto type = obj->value("type", "");
        const auto components = obj->value("components", Json::object());
        const bool controller = type == "player" || (components.is_object() && components.contains("controller") && components.at("controller").is_object());
        const bool custom = scene.value("rules", Json::object()).value("mode", "") == "custom";
        const auto objects = scene.value("objects", Json::array());
        const auto hasExitRole = [](const Json &candidate) {
            if (candidate.value("type", "") == "gate")
                return true;
            const auto componentSet = candidate.value("components", Json::object());
            const auto gameplay = componentSet.is_object() ? componentSet.value("gameplay", Json::object()) : Json::object();
            return gameplay.is_object() && gameplay.value("role", "") == "exit";
        };
        const auto exitCount = std::count_if(objects.begin(), objects.end(), hasExitRole);
        const bool selectedExit = hasExitRole(*obj);
        EnableWindow(inspectorActions[5], enabled && objects.size() > 1 && (custom || !controller) && (custom || !selectedExit || exitCount > 1));
        SetWindowTextW(inspectorActions[1], type == "entity" ? L"컴포넌트…" : type == "gate" ? L"포탈 연결…" : L"물리 설정");
        EnableWindow(inspectorActions[1],
                     enabled && (type == "entity" || type == "gate" || type == "tree" || type == "lamp" || type == "platform" || type == "rock"));
        EnableWindow(inspectorActions[4], enabled && (obj->contains("model") || obj->contains("assetId")));
        const auto *asset = AssetLibrary::find(scene, obj->value("assetId", ""));
        auto section = asset ? L"메시 액터  ·  " + wide(asset->at("name").get<std::string>())
                             : meshActor(*obj) ? L"메시 액터" : L"액터 속성";
        if (type == "gate") section = levelui::portalLabel(state,*obj);
        auto source=prefabui::provenance(state,selected);if(!source.empty())section=source;
        SetWindowTextW(prefabActorButton,source.empty()?L"프리팹 저장…":L"프리팹…");EnableWindow(prefabActorButton,enabled);
        SetWindowTextW(shapeSection, section.c_str());
    }
    SetWindowTextW(inspectorTitle, obj ? wide(obj->value("name", "오브젝트")).c_str()
                                       : wide(scene.value("name", "레벨")).c_str());
    if (!obj && worldValues.size() == 5 && !scene.empty()) {
        auto rules = scene.value("rules", Json::object());
        auto mode = rules.value("mode", "collect"), theme = scene.value("theme", "grove");
        const auto physics = scene.value("physics", Json::object());
        std::vector<std::wstring> values = {theme == "grove"  ? L"숲"
                                            : theme == "dusk" ? L"황혼"
                                                              : L"서리",
                                            mode == "collect" ? L"수집"
                                            : mode == "race"  ? L"레이스"
                                            : mode == "custom" ? L"사용자 정의" : L"생존",
                                            mode == "collect" ? number(scene.value("goal", 0)) + L" 개"
                                            : mode == "custom" ? L"게임 행동에서 설정" : number(rules.value("seconds", 60)) + L" 초",
                                            number(sceneSpeed()),
                                            physics.contains("gravity") ? number(physics.at("gravity"))
                                                                        : L"기본값"};
        for (size_t i = 0; i < values.size(); ++i)
            SetWindowTextW(worldValues[i], values[i].c_str());
        SetWindowTextW(worldLabels[2], mode == "collect" ? L"수집 목표" : L"제한 시간");
    }
    if (viewport) {
        viewport->select(selected);
        InvalidateRect(view, nullptr, FALSE);
    }
    if (status)
        layout();
}
void applyObject() {
    auto obj = object();
    if (!obj || isPlaying)
        return;
    Json result = *obj;
    result["name"] = utf8(contents(inspectorEdits[0]));
    try {
        for (int i = 0; i < 4; i++)
            result[std::vector<std::string>{"x", "y", "z", "scale"}[i]] = parseNumber(inspectorEdits[i + 1]);
    } catch (...) {
        notice(L"위치와 크기에 유효한 숫자를 입력하세요.");
        return;
    }
    auto color = utf8(contents(inspectorEdits[5]));
    if (color.empty())
        result.erase("color");
    else
        result["color"] = color;
    channel.send({{"type", "update"}, {"object", std::move(result)}});
}
void applyPoses() {
    if (viewport->runtimeDisplay()) { InvalidateRect(view,nullptr,FALSE); return; }
    auto result = rest;
    try {
        if (isPlaying && gameFrame.contains("poses")) {
            for (auto &p : gameFrame.at("poses")) {
                auto found = result.find(p.at("id").get<std::string>());
                if (found != result.end()) {
                    poseio::apply(found->second, p);
                }
            }
            for (auto &id : gameFrame.at("hidden")) {
                auto found = result.find(id.get<std::string>());
                if (found != result.end())
                    found->second.hidden = true;
            }
        }
    } catch (const Json::exception &) {
        notice(L"플레이 상태를 읽을 수 없습니다.");
    }
    viewport->transform(std::move(result));
    if (isPlaying)
        viewport->follow(actor);
    InvalidateRect(view, nullptr, FALSE);
}
void refreshIndex() {
    if (!list || !scene.contains("objects"))
        return;
    auto query = contents(searchActors);
    auto lower = [](std::wstring text) {
        std::transform(text.begin(), text.end(), text.begin(), std::towlower);
        return text;
    };
    query = lower(query);
    const bool preserveCurrentExpansion = !outlinerInitialized || outlinerQuery.empty();
    std::set<std::string> expandedIDs = outlinerExpandedIDs;
    if (outlinerInitialized && outlinerQuery.empty()) {
        auto collectExpanded = [&](auto &&self, HTREEITEM item) -> void {
            if (!item) return;
            TVITEMW info{}; info.hItem = item; info.mask = TVIF_PARAM;
            if (TreeView_GetItem(list, &info) && info.lParam >= 0 && static_cast<size_t>(info.lParam) < ids.size()) {
                const auto &id = ids[static_cast<size_t>(info.lParam)];
                const auto key = id.empty() ? "@world" : id;
                if (TreeView_GetItemState(list, item, TVIS_EXPANDED) & TVIS_EXPANDED) expandedIDs.insert(key);
                else expandedIDs.erase(key);
            }
            for (HTREEITEM child = TreeView_GetChild(list, item); child; child = TreeView_GetNextSibling(list, child))
                self(self, child);
        };
        collectExpanded(collectExpanded, TreeView_GetRoot(list));
    }

    const auto topology = scenehierarchy::build(scene.at("objects"));
    std::vector<OutlinerNode> nodes;
    std::unordered_map<std::string, size_t> indexByID;
    nodes.reserve(scene.at("objects").size());
    for (size_t index = 0; index < scene.at("objects").size(); ++index) {
        const auto &object = scene.at("objects")[index];
        const auto id = object.value("id", std::string{});
        const auto type = object.value("type", std::string{});
        const auto kind = meshActor(object) ? L"메시 액터" : actorKindName(type);
        indexByID.emplace(id, nodes.size());
        nodes.push_back({id, wide(object.value("name", id)), kind, topology.parent[index], topology.children[index]});
    }
    const auto &roots = topology.roots;

    std::vector<std::vector<size_t>> visibleChildren(nodes.size());
    std::vector<bool> included(nodes.size(), false);
    std::set<std::string> matchingIDs;
    size_t shown = 0;
    auto include = [&](auto &&self, size_t index) -> bool {
        for (size_t child : nodes[index].children)
            if (self(self, child)) visibleChildren[index].push_back(child);
        const bool matches = query.empty() || lower(nodes[index].name).find(query) != std::wstring::npos ||
                             lower(nodes[index].kind).find(query) != std::wstring::npos ||
                             lower(wide(scene.at("objects")[index].value("type", std::string{}))).find(query) != std::wstring::npos;
        if (matches) { matchingIDs.insert(nodes[index].id); ++shown; }
        included[index] = matches || !visibleChildren[index].empty();
        return included[index];
    };
    std::vector<size_t> visibleRoots;
    for (size_t index : roots) if (include(include, index)) visibleRoots.push_back(index);
    const auto sceneName = wide(scene.value("name", "레벨"));
    const bool worldMatches = query.empty() || lower(sceneName).find(query) != std::wstring::npos;
    const bool worldVisible = worldMatches || !visibleRoots.empty();

    if (!outlinerInitialized) {
        expandedIDs.insert("@world");
        for (size_t index = 0; index < nodes.size(); ++index)
            if (!visibleChildren[index].empty()) expandedIDs.insert(nodes[index].id);
    }
    // Save the current tree state before temporary search expansions are added.
    if (preserveCurrentExpansion) outlinerExpandedIDs = expandedIDs;
    if (outlinerInitialized && !query.empty()) {
        expandedIDs.insert("@world");
        for (const auto &id : matchingIDs) {
            auto found = indexByID.find(id);
            for (int parent = found == indexByID.end() ? -1 : nodes[found->second].parent;
                 parent >= 0; parent = nodes[static_cast<size_t>(parent)].parent)
                expandedIDs.insert(nodes[static_cast<size_t>(parent)].id);
        }
    }
    if (query.empty()) outlinerExpandedIDs = expandedIDs;
    outlinerQuery = query;

    ids.clear();
    outlinerItems.clear();
    std::vector<std::pair<HTREEITEM, std::string>> added;
    outlinerRefreshing = true;
    TreeView_DeleteAllItems(list);
    if (worldVisible) {
        const auto worldLabel = sceneName + L" · 레벨";
        ids.push_back("");
        TVINSERTSTRUCTW root{};
        root.hParent = TVI_ROOT; root.hInsertAfter = TVI_LAST;
        root.item.mask = TVIF_TEXT | TVIF_PARAM; root.item.pszText = const_cast<wchar_t *>(worldLabel.c_str());
        root.item.lParam = static_cast<LPARAM>(ids.size() - 1);
        auto world = TreeView_InsertItem(list, &root);
        outlinerItems.emplace("", world);
        added.emplace_back(world, "@world");
    }
    auto insertNode = [&](auto &&self, size_t index, HTREEITEM parent) -> void {
        const auto caption = nodes[index].name + L" · " + nodes[index].kind;
        ids.push_back(nodes[index].id);
        TVINSERTSTRUCTW item{};
        item.hParent = parent; item.hInsertAfter = TVI_LAST;
        item.item.mask = TVIF_TEXT | TVIF_PARAM;
        item.item.pszText = const_cast<wchar_t *>(caption.c_str());
        item.item.lParam = static_cast<LPARAM>(ids.size() - 1);
        auto handle = TreeView_InsertItem(list, &item);
        outlinerItems[nodes[index].id] = handle;
        added.emplace_back(handle, nodes[index].id);
        for (size_t child : visibleChildren[index]) self(self, child, handle);
    };
    if (worldVisible) for (size_t index : visibleRoots) insertNode(insertNode, index, outlinerItems.at(""));
    for (const auto &[handle, id] : added)
        if (expandedIDs.count(id)) TreeView_Expand(list, handle, TVE_EXPAND);
    auto current = outlinerItems.find(selected);
    if (current != outlinerItems.end() && !selected.empty()) {
        TreeView_Expand(list, outlinerItems.at(""), TVE_EXPAND);
        auto found = indexByID.find(selected);
        for (int parent = found == indexByID.end() ? -1 : nodes[found->second].parent;
             parent >= 0; parent = nodes[static_cast<size_t>(parent)].parent) {
            auto ancestor = outlinerItems.find(nodes[static_cast<size_t>(parent)].id);
            if (ancestor != outlinerItems.end()) TreeView_Expand(list, ancestor->second, TVE_EXPAND);
        }
    }
    TreeView_SelectItem(list, current == outlinerItems.end() ? nullptr : current->second);
    outlinerInitialized = true;
    outlinerRefreshing = false;

    auto count = std::to_wstring(scene["objects"].size());
    SetWindowTextW(
        countLabel,
        (query.empty() ? count + L" 액터" : std::to_wstring(shown) + L" / " + count + L" 액터").c_str());
    visible(searchEmpty, !query.empty() && !worldMatches && shown == 0);
}
void sceneChanged() {
    viewport->setTheme(scene.value("theme", "grove"));
    viewport->authoredLights(scene);
    if(const auto warning=viewport->authoredLightWarning();!warning.empty())notice(warning);
    float extent = 10;
    rest = poseio::scene(scene, actor, extent);
    if (!rest.count(selected))
        selected.clear();
    refreshIndex();
    library.refresh(scene);
    viewport->fit(extent);
    inspector();
    applyPoses();
}
void updateBackend(const std::string &backend) {
    if (isPlaying || viewport->runtimeBusy()) {
        if(graphicsRecovery.faulted()&&!connectionFailed)SetTimer(mainWindow,3,1000,nullptr);
        notice(L"실행 준비 또는 플레이 중에는 그래픽 API를 바꿀 수 없습니다. 먼저 정지하세요."); return;
    }
    requested = backend;
    std::wstring error;
    bool ok=false;
    auto rebuild=[&]{return ok=viewport->backend(backend,error);};
    if(graphicsRecovery.faulted())
        graphicsRecovery.advance(runtimegpu::Client::Editor,isPlaying,viewport->runtimeBusy(),rebuild,
            []{channel.send({{"type","ready"}});},[]{});
    else graphicsRecovery.backendResult(rebuild());
    const auto driver = viewport->driver();
    SetWindowTextW(driverLabel, driver == "opengl"  ? L"GPU    OpenGL"
                                : driver == "d3d11" ? L"GPU    Direct3D 11"
                                                    : L"그래픽 장치 없음");
    if(const auto warning=viewport->authoredLightWarning();!warning.empty())notice(warning);
    if (!ok) {
        notice(error);
        if(!connectionFailed)SetTimer(mainWindow,3,1000,nullptr);
    }
    InvalidateRect(view, nullptr, FALSE);
}
void applyPacket(Packet packet) {
    auto &msg = packet.data;
    behaviorui::packet(msg);
    prefabui::packet(msg);
    gameui::packet(msg);
    releaseui::packet(msg);
    saveui::packet(msg);
    slotui::packet(msg);
    generationui::packet(msg);
    if (generationui::needsOpen() && !connectionFailed) {
        try { generationui::open(mainWindow, instance, font, dpi, state, [](Json request) { channel.send(std::move(request)); }); }
        catch (const std::exception &error) { notice(wide(error.what())); }
    }
    auto type = msg.value("type", "");
    if (type == "connectionError") {
        connectionFailed = true;
        connectionError = wide(msg.value("message", "호스트 연결이 끊겼습니다."));
        isPlaying = false; keys.clear(); viewport->stopRuntime(); viewport->playing(false);
        EnumChildWindows(mainWindow, [](HWND control, LPARAM) -> BOOL {
            wchar_t name[32]{}; GetClassNameW(control, name, 32);
            if (!_wcsicmp(name, L"BUTTON") || !_wcsicmp(name, L"EDIT") || !_wcsicmp(name, L"COMBOBOX") || !_wcsicmp(name, L"LISTBOX"))
                EnableWindow(control, FALSE);
            return TRUE;
        }, 0);
        notice(connectionError);
        connectionui::show(mainWindow, font, connectionError);
        if (integrationSmoke) { debugLine("native-session connection failed"); PostMessageW(mainWindow, WM_CLOSE, 0, 0); }
        return;
    }
    if (connectionFailed || type == "closed") return;
    if (type == "planPreview") { reviewAIPlan(msg); return; }
    if (type == "assetSourceEditor") {
        if (isPlaying || form) { notice(L"OBJ 편집기를 열 수 없습니다. 다른 편집 창을 닫고 다시 시도하세요."); return; }
        editingAsset = msg.value("assetId", std::string{});
        editingAssetRevision = msg.value("baseProjectRevision", std::string{});
        assetSourceDraft = msg.value("sourceText", std::string{});
        if (editingAsset.empty() || editingAssetRevision.empty() || !AssetLibrary::find(scene, editingAsset)) {
            notice(L"에셋 상태가 변경되었습니다. 프로젝트 에셋을 다시 선택하세요."); return;
        }
        SetWindowTextW(library.search, L"");
        library.selectedID = editingAsset;
        library.refresh(scene);
        showForm(Form::AssetSource);
        return;
    }
    if (type == "assetSourceSaved") {
        if (currentForm == Form::AssetSource && assetSourceSavePending &&
            msg.value("assetId", std::string{}) == editingAsset) {
            assetSourceSavePending = false;
            assetSourceDraft.clear();
            closeForm();
        }
        return;
    }
    if(type=="prefabPrompt"){auto issue=prefabui::prompt(mainWindow,instance,font,dpi,state,msg,[](Json request){channel.send(std::move(request));});if(!issue.empty())notice(issue);return;}
    if(type=="runtimeUIAck"){viewport->runtimeUIAck(msg);releaseKeys(!appActive||form);return;}
    if (type == "runtimePrepare") {
        savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;
        const Json epoch=msg.at("visitEpoch"),revision=msg.at("resourceRevision");
        viewport->runtimePrepare(msg,std::move(packet.parts),[epoch,revision](bool ok,std::wstring error){
            Json ack={{"type","runtimePrepared"},{"visitEpoch",epoch},{"resourceRevision",revision},{"ok",ok}};
            if(ok&&viewport->runtimeUIEnabled())ack["uiViewport"]=viewport->runtimeUIViewportACK();
            if(!ok){ack["message"]=utf8(error);notice(error);}
            graphicsRecovery.prepared(ok,viewport->needsGraphicsRecovery(),[&]{channel.send(std::move(ack));});
            if(graphicsRecovery.faulted()&&!connectionFailed)SetTimer(mainWindow,3,1000,nullptr);
        });return;
    }
    if(type=="runtimeCancel"){
        savegameFrameAckRequestId.clear();savegameFrameAckVisitEpoch.clear();savegameFrameAckResourceRevision=0;
        runtimecatalog::fields(msg,{"type","visitEpoch","resourceRevision"},{"type","visitEpoch","resourceRevision"});
        viewport->runtimeCancel(runtimecatalog::id(msg.at("visitEpoch")),runtimecatalog::integer(msg.at("resourceRevision"),1));return;
    }
    if (type == "mesh") {
        viewport->meshAsync(std::move(packet.parts),[](bool ok,std::wstring error){
            meshFailure=!ok;
            if(!ok){
                notice(error);
                if(viewport->needsGraphicsRecovery()){
                    graphicsRecovery.fail();
                    if(!connectionFailed){
                        if(graphicsRecovery.takeStopRequest())channel.send({{"type","stop"}}); // Legacy mesh has no runtime ACK token.
                        SetTimer(mainWindow,3,1000,nullptr);
                    }
                }
            }
            else applyPoses(); // Also restores poses when editor rebake follows state(false).
            InvalidateRect(view,nullptr,FALSE);
        });return;
    }
    if (type == "notice") {
        if (!msg.value("pending", false)) {
            placedAsset.clear();
            library.revealImport = false;
            if (assetSourceSavePending && currentForm == Form::AssetSource) {
                assetSourceSavePending = false;
                EnableWindow(field("sourceText"), TRUE);
                EnableWindow(GetDlgItem(form, FormSave), TRUE);
                EnableWindow(GetDlgItem(form, FormCancel), TRUE);
                SetDlgItemTextW(form, 900, wide(msg.value("message", "OBJ 원본을 저장하지 못했습니다.")).c_str());
            }
        }
        notice(wide(msg.value("message", "")));
        return;
    }
    if (type == "frame") {
        if (!isPlaying)
            return;
        const auto &incoming=msg.at("frame");
        const auto requestId=msg.value("saveRequestId",std::string{});
        if(!requestId.empty()&&incoming.contains("visitEpoch")&&incoming.contains("resourceRevision")){
            savegameFrameAckRequestId=requestId;savegameFrameAckVisitEpoch=incoming.at("visitEpoch").get<std::string>();
            savegameFrameAckResourceRevision=incoming.at("resourceRevision").get<uint64_t>();
        }
        if(incoming.contains("visitEpoch")){
            bool applied=false;std::wstring error;
            if(!viewport->runtimeFrame(incoming,applied,error)){
                viewport->stopRuntime();notice(error);
                channel.send({{"type","runtimePrepared"},{"visitEpoch",incoming.at("visitEpoch")},{"resourceRevision",incoming.at("resourceRevision")},{"ok",false},{"message",utf8(error)}});return;
            }
            if(!applied)return;
            if(!viewport->runtimeUIEnabled())acknowledgeSavegameFrameIfNeeded(incoming);
        }else if(viewport->runtimeBusy()||viewport->runtimeDisplay())return;
        // UI chrome follows the confirmed same-frame world/UI presentation.
        if(viewport->runtimeUIEnabled())return;
        gameFrame = std::move(msg.at("frame"));
        applyPoses();
        frameStatus(gameFrame);
        return;
    }
    if (type == "document") {
        extern void showDocument(const std::wstring &, const std::wstring &);
        showDocument(wide(msg.value("title", "")), wide(msg.value("text", "")));
        return;
    }
    if (type != "state")
        return;
    auto backend = msg.value("backend", requested);
    if (backend != requested)
        updateBackend(backend);
    bool active = msg.value("playing", false);
    bool transition = active != isPlaying;
    auto oldLevel = state.value("activeLevelId","");
    const bool changedLevel = oldLevel != msg.value("activeLevelId","");
    if (active && !isPlaying) editSelection = selected;
    if (changedLevel) {
        selected.clear();
        gameFrame = Json::object();
        placedAsset.clear();
        SetWindowTextW(searchActors, L"");
    }
    if (!active && isPlaying) selected = editSelection;
    isPlaying = active;
    graphicsRecovery.hostState(active);
    if(active&&graphicsRecovery.takeStopRequest())channel.send({{"type","stop"}});
    if (!active) viewport->stopRuntime();
    if (transition) {
        keys.clear();
        jumpCount = 0;
        interactionCount = 0;
        gameFrame = Json::object();
        viewport->playing(active);
        SetFocus(active ? view : list);
    }
    state = std::move(msg);
    refreshRecentProjectsMenu();
    if (!active && state.contains("selection") && state.at("selection").is_string()) { selected=state.at("selection"); SetWindowTextW(searchActors,L""); }
    prefabs.refresh(state);
    auto levelName = wide(state.at("scene").value("name","레벨"));
    auto projectName = wide(state.value("projectName",state.at("scene").value("name","Vibereal")));
    SetWindowTextW(caption,projectName.c_str());
    SetWindowTextW(mainWindow,(levelName + L"  —  " + projectName + L"  —  Vibereal Studio").c_str());
    SetWindowTextW(levelSwitcher,(L"레벨  ·  " + levelName).c_str());
    EnableWindow(levelSwitcher, !active && !levelui::items(state).empty());
    EnableWindow(levelTab, !active && !levelui::items(state).empty());
    levels.update(state,!active);
    library.usage = state.value("assetUsage",Json::object());
    library.dedup = state.value("assetDedup",Json::object());
    Json displayScene = state.at("scene");
    if (state.contains("transforms")) displayScene["transforms"] = state.at("transforms");
    if (changedLevel || scene != displayScene) {
        scene = std::move(displayScene);
        if (!placedAsset.empty()) {
            for (const auto &o : scene.at("objects")) {
                auto id = o.at("id").get<std::string>();
                if (o.value("assetId", "") == placedAsset && !rest.count(id)) {
                    selected = id;
                    SetWindowTextW(searchActors, L"");
                    placedAsset.clear();
                    break;
                }
            }
        }
        sceneChanged();
    } else {
        library.details(scene);
        inspector();
        if (transition) applyPoses();
    }
    EnableWindow(stopButton, active);
    for (HWND w : {viewKind, viewStyle, viewReset, searchActors, addMenu, example, importAsset})
        EnableWindow(w, !active);
    EnableWindow(worldButton, !active);
    EnableWindow(addAsset, !active && (!projectSource || library.placeable));
    EnableWindow(library.rename, !active && !library.selectedID.empty());
    EnableWindow(library.remove, !active && !library.selectedID.empty());
    EnableWindow(library.replace, !active && !library.selectedID.empty());
    EnableWindow(doUndo, !active && state.value("canUndo", false));
    EnableWindow(doRedo, !active && state.value("canRedo", false));
    SetWindowTextW(viewKind, active ? L"게임 뷰" : viewNames[projectionIndex]);
    SetWindowTextW(viewStyle, active ? L"솔리드" : isWireframe ? L"와이어프레임" : L"솔리드");
    chrome::setActive(playButton, active);
    EnableWindow(list, !active);
    EnableWindow(prompt, !active);
    EnableWindow(sendButton, !active);
    SetWindowTextW(playButton, active ? L"재시작" : L"플레이");
    SetWindowTextW(modeLabel, active ? L"WASD 이동  ·  Space 점프  ·  E 상호작용  ·  Esc 편집" : L"Ctrl + Enter   적용");
    EnableMenuItem(menu, Undo,
                   MF_BYCOMMAND | (!active && state.value("canUndo", false) ? MF_ENABLED : MF_GRAYED));
    EnableMenuItem(menu, Redo,
                   MF_BYCOMMAND | (!active && state.value("canRedo", false) ? MF_ENABLED : MF_GRAYED));
    EnableMenuItem(menu, Stop, MF_BYCOMMAND | (active ? MF_ENABLED : MF_GRAYED));
    EnableMenuItem(menu, releaseui::Open, MF_BYCOMMAND | (!active && state.contains("gameRelease") ? MF_ENABLED : MF_GRAYED));
    EnableMenuItem(menu, saveui::Open, MF_BYCOMMAND | (!active && state.contains("projectSave") ? MF_ENABLED : MF_GRAYED));
    EnableMenuItem(menu, slotui::Open, MF_BYCOMMAND | (slotui::available(state) && !connectionFailed ? MF_ENABLED : MF_GRAYED));
    EnableMenuItem(menu, generationui::Open, MF_BYCOMMAND | (generationui::available(state) && !isPlaying && !connectionFailed ? MF_ENABLED : MF_GRAYED));
    if (graphicsRecovery.faulted())
        notice(L"그래픽 장치를 복구하고 있습니다. 계속 실패하면 설정의 그래픽 API를 변경하거나 앱을 다시 실행하세요.");
    else if (!state.value("message", "").empty())
        notice(wide(state.value("message", "")));
    else if (transition || lastNotice.empty())
        notice(active ? L"플레이 중" : L"장면을 편집할 준비가 되었습니다.");
}
void chooseFile(const std::string &action) {
    if ((action == "duplicateProject" || action == "archiveProject") && isPlaying) return;
    const auto issue = gameuisupport::actionIssue(state, action);
    if (!issue.empty()) { notice(wide(issue)); return; }
    if (action == "obj" && selected.empty()) {
        notice(L"OBJ를 적용할 오브젝트를 선택하세요.");
        return;
    }
    std::string target = action == "assetReimport" ? library.selectedID : "";
    if (action == "assetReimport" && target.empty()) return;
    const bool save = action == "save" || action == "export" || action == "duplicateProject" || action == "archiveProject";
    ComPtr<IFileDialog> picker;
    if (FAILED(CoCreateInstance(save ? CLSID_FileSaveDialog : CLSID_FileOpenDialog, nullptr,
                                CLSCTX_INPROC_SERVER, IID_PPV_ARGS(picker.GetAddressOf())))) {
        notice(L"Windows 파일 선택기를 열 수 없습니다.");
        return;
    }
    FILEOPENDIALOGOPTIONS opts;
    if (SUCCEEDED(picker->GetOptions(&opts)))
        picker->SetOptions(opts | FOS_FORCEFILESYSTEM | FOS_PATHMUSTEXIST |
                           (save ? FOS_OVERWRITEPROMPT : FOS_FILEMUSTEXIST));
    COMDLG_FILTERSPEC filter{L"Vibereal 프로젝트 (*.vibereal, *.json)", L"*.vibereal;*.json"};
    if (action == "duplicateProject" || action == "archiveProject")
        filter = {L"Vibereal 프로젝트 파일 (*.vibereal)", L"*.vibereal"};
    LPCWSTR ext = save && action != "export" ? L"vibereal" : action == "export" ? L"html" : L"json";
    if (action == "assetImport" || action == "assetReimport") {
        const auto *selectedAsset = action == "assetReimport" ? AssetLibrary::find(scene, library.selectedID) : nullptr;
        const bool selectedImage = selectedAsset && selectedAsset->value("kind", std::string{}) == "image";
        const bool selectedAudio = selectedAsset && selectedAsset->value("kind", std::string{}) == "audio";
        filter = action == "assetReimport" && selectedImage
                     ? COMDLG_FILTERSPEC{L"PNG 이미지 (*.png)", L"*.png"}
                     : action == "assetReimport" && selectedAudio
                           ? COMDLG_FILTERSPEC{L"PCM WAV 오디오 (*.wav)", L"*.wav"}
                     : action == "assetReimport"
                           ? COMDLG_FILTERSPEC{L"정적 모델 (*.obj; *.gltf; *.glb)", L"*.obj;*.gltf;*.glb"}
                           : COMDLG_FILTERSPEC{L"에셋 파일 (*.png; *.wav; *.obj; *.gltf; *.glb)", L"*.png;*.wav;*.obj;*.gltf;*.glb"};
        ext = nullptr;
    }
    if (action == "obj") {
        filter = {L"Wavefront 모델 (*.obj)", L"*.obj"};
        ext = L"obj";
    }
    if (action == "export") {
        filter = {L"브라우저용 HTML 게임 (*.html)", L"*.html"};
        ext = L"html";
    }
    picker->SetFileTypes(1, &filter);
    if (ext) picker->SetDefaultExtension(ext);
    const auto *selectedAsset = action == "assetReimport" ? AssetLibrary::find(scene, library.selectedID) : nullptr;
    const bool selectedImage = selectedAsset && selectedAsset->value("kind", std::string{}) == "image";
    const bool selectedAudio = selectedAsset && selectedAsset->value("kind", std::string{}) == "audio";
    picker->SetTitle(action == "assetReimport" ? (selectedImage ? L"프로젝트 PNG 이미지 다시 연결" : selectedAudio ? L"프로젝트 PCM WAV 오디오 다시 연결" : L"프로젝트 에셋의 모델 다시 연결")
                     : action == "assetImport" ? L"프로젝트 에셋 가져오기"
                     : action == "obj"      ? L"선택한 오브젝트의 OBJ 가져오기"
                     : action == "duplicateProject" ? L"프로젝트 복제본 만들기"
                     : action == "archiveProject" ? L"프로젝트 보관 파일 만들기"
                     : action == "export" ? L"게임 내보내기"
                     : save               ? L"프로젝트 저장"
                                          : L"프로젝트 열기");
    if (action == "assetReimport")
        picker->SetOkButtonLabel(L"프로젝트에 복사");
    if (save) {
        auto name = wide(state.value("projectName",scene.value("name", "Vibereal")));
        if (action == "duplicateProject") name += L" 복사본";
        if (action == "archiveProject") name += L" 보관본";
        name += (action == "export" ? L".html" : L".vibereal");
        picker->SetFileName(name.c_str());
    }
    if (FAILED(picker->Show(mainWindow))) return;
    const auto currentIssue = gameuisupport::actionIssue(state, action);
    if (!currentIssue.empty()) { notice(wide(currentIssue)); return; }
    ComPtr<IShellItem> file;
    PWSTR name = nullptr;
    if (SUCCEEDED(picker->GetResult(&file)) && SUCCEEDED(file->GetDisplayName(SIGDN_FILESYSPATH, &name))) {
        if (action == "assetImport") {
            library.revealImport = true;
            projectSource = true; prefabSource = false;
            dock = Dock::Content;
            layout();
        }
        if (action == "assetReimport")
            channel.send({{"type", action}, {"path", utf8(name)}, {"assetId", target}});
        else
            channel.send({{"type", action}, {"path", utf8(name)}, {"selection", selected}});
        CoTaskMemFree(name);
    }
}
void chooseProjectFolder(bool save) {
    ComPtr<IFileOpenDialog> picker;
    if (FAILED(CoCreateInstance(CLSID_FileOpenDialog, nullptr, CLSCTX_INPROC_SERVER,
                                IID_PPV_ARGS(picker.GetAddressOf())))) {
        notice(L"Windows 프로젝트 폴더 선택기를 열 수 없습니다.");
        return;
    }
    FILEOPENDIALOGOPTIONS options;
    if (SUCCEEDED(picker->GetOptions(&options)))
        picker->SetOptions(options | FOS_PICKFOLDERS | FOS_FORCEFILESYSTEM | FOS_PATHMUSTEXIST);
    picker->SetTitle(save ? L"프로젝트 폴더에 저장" : L"프로젝트 폴더 열기");
    picker->SetOkButtonLabel(save ? L"폴더에 저장" : L"프로젝트 열기");
    if (FAILED(picker->Show(mainWindow))) return;
    ComPtr<IShellItem> folder;
    PWSTR path = nullptr;
    if (SUCCEEDED(picker->GetResult(&folder)) && SUCCEEDED(folder->GetDisplayName(SIGDN_FILESYSPATH, &path))) {
        if (save && MessageBoxW(mainWindow,
                                L"현재 프로젝트를 이 폴더에 저장할까요?\n\n기존 Vibereal 프로젝트가 있으면 폴더 전체를 교체합니다. 다른 파일이 있는 폴더는 저장되지 않습니다.",
                                L"프로젝트 폴더 저장", MB_ICONWARNING | MB_YESNO | MB_DEFBUTTON2) != IDYES) {
            CoTaskMemFree(path);
            return;
        }
        channel.send({{"type", save ? "saveDirectory" : "openDirectory"}, {"path", utf8(path)}});
        CoTaskMemFree(path);
    }
}

void exportNative(const std::string &target) {
    const auto issue = gameuisupport::actionIssue(state, "exportNative");
    if (!issue.empty()) { notice(wide(issue)); return; }
    ComPtr<IFileSaveDialog> picker;
    if (FAILED(CoCreateInstance(CLSID_FileSaveDialog, nullptr, CLSCTX_INPROC_SERVER,
                                IID_PPV_ARGS(picker.GetAddressOf())))) {
        notice(L"Windows 파일 선택기를 열 수 없습니다.");
        return;
    }
    const bool mac = target == "macos-universal";
    const wchar_t *extension = mac ? L"zip" : L"exe";
    COMDLG_FILTERSPEC filter{mac ? L"macOS 앱 ZIP (*.zip)" : L"Windows 게임 실행 파일 (*.exe)",
                            mac ? L"*.zip" : L"*.exe"};
    picker->SetFileTypes(1, &filter);
    picker->SetDefaultExtension(extension);
    picker->SetTitle(mac ? L"macOS Universal 게임 내보내기" : target == "windows-arm64" ? L"Windows ARM64 게임 내보내기" : L"Windows x64 게임 내보내기");
    auto name = wide(state.value("gameRelease", Json::object()).value("effectiveTitle", state.value("projectName", "Game")));
    for (auto &character : name)
        if (character < 32 || wcschr(L"<>:\"/\\|?*", character)) character = L'_';
    picker->SetFileName((name + (mac ? L"-macOS.zip" : target == "windows-arm64" ? L"-Windows-ARM64.exe" : L"-Windows-x64.exe")).c_str());
    FILEOPENDIALOGOPTIONS options;
    if (SUCCEEDED(picker->GetOptions(&options)))
        picker->SetOptions(options | FOS_FORCEFILESYSTEM | FOS_PATHMUSTEXIST | FOS_OVERWRITEPROMPT);
    if (FAILED(picker->Show(mainWindow))) return;
    const auto currentIssue = gameuisupport::actionIssue(state, "exportNative");
    if (!currentIssue.empty()) { notice(wide(currentIssue)); return; }
    ComPtr<IShellItem> file;
    PWSTR path = nullptr;
    if (SUCCEEDED(picker->GetResult(&file)) && SUCCEEDED(file->GetDisplayName(SIGDN_FILESYSPATH, &path))) {
        channel.send({{"type", "exportNative"}, {"target", target}, {"path", utf8(path)}});
        CoTaskMemFree(path);
    }
}

struct Field {
    std::string key;
    HWND ctrl = nullptr;
    std::vector<std::string> choices;
};
std::string editingLevel, editingGate;
std::string editingTransform;
std::vector<Field> fields;
HWND field(const std::string &key) {
    for (auto &f : fields)
        if (f.key == key)
            return f.ctrl;
    return nullptr;
}
std::string value(const std::string &key) {
    for (auto &f : fields)
        if (f.key == key) {
            if (key == "trustEndpoint")
                return SendMessageW(f.ctrl, BM_GETCHECK, 0, 0) == BST_CHECKED ? "true" : "false";
            if (f.choices.empty())
                return utf8(contents(f.ctrl));
            auto i = SendMessageW(f.ctrl, CB_GETCURSEL, 0, 0);
            return i >= 0 ? f.choices.at(i) : std::string();
        }
    return {};
}
void addField(const std::string &key, const wchar_t *title, const std::wstring &initial,
              std::vector<std::string> keys = {}, std::vector<std::wstring> names = {}, bool secret = false) {
    int row = static_cast<int>(fields.size()), y = 18 + row * 42;
    place(label(form, title), 16, y, 135, 28);
    HWND ctrl;
    if (!keys.empty()) {
        ctrl = widget(form, L"COMBOBOX", L"", CBS_DROPDOWNLIST | WS_VSCROLL | WS_TABSTOP,
                      key == "provider" ? ProviderChoice : key == "destination" ? levelui::PortalTarget : 0);
        int chosen = 0;
        for (size_t i = 0; i < keys.size(); ++i) {
            const auto text = names.empty() ? wide(keys[i]) : names[i];
            SendMessageW(ctrl, CB_ADDSTRING, 0, (LPARAM)text.c_str());
            if (wide(keys[i]) == initial)
                chosen = static_cast<int>(i);
        }
        SendMessageW(ctrl, CB_SETCURSEL, chosen, 0);
        place(ctrl, 154, y, 272, 240);
    } else {
        ctrl = edit(form, initial.c_str(), secret ? ES_PASSWORD : 0);
        place(ctrl, 154, y, 272, 27);
        if (secret)
            SendMessageW(ctrl, EM_SETLIMITTEXT, 8192, 0);
    }
    fields.push_back({key, ctrl, std::move(keys)});
}
void addMultilineField(const std::string &key, const wchar_t *title, const std::wstring &initial) {
    place(label(form, title), 16, 16, 802, 24);
    HWND ctrl = widget(form, L"EDIT", initial.c_str(), ES_MULTILINE | ES_AUTOVSCROLL | ES_AUTOHSCROLL |
                       WS_VSCROLL | WS_HSCROLL | WS_TABSTOP | WS_BORDER);
    chrome::decorateEdit(ctrl, dpi);
    place(ctrl, 16, 44, 802, 478);
    SendMessageW(ctrl, EM_SETLIMITTEXT, 2u << 20, 0);
    fields.push_back({key, ctrl, {}});
}
void arrivalChoices(const std::string &initial = "") {
    auto found = std::find_if(fields.begin(),fields.end(),[](const Field &f){ return f.key=="arrival"; });
    if (found == fields.end()) return;
    auto w = found->ctrl;
    found->choices = {""};
    SendMessageW(w, CB_RESETCONTENT, 0, 0);
    SendMessageW(w, CB_ADDSTRING, 0, (LPARAM)L"플레이어 시작점");
    const auto *target = levelui::find(state,value("destination"));
    if (target && target->contains("gates")) {
        for (const auto &gate : target->at("gates")) {
            found->choices.push_back(gate.at("id").get<std::string>());
            auto name = wide(gate.value("name","관문"));
            SendMessageW(w,CB_ADDSTRING,0,(LPARAM)name.c_str());
        }
    }
    auto i = std::find(found->choices.begin(),found->choices.end(),initial);
    SendMessageW(w,CB_SETCURSEL,i==found->choices.end()?0:i-found->choices.begin(),0);
    EnableWindow(w,target!=nullptr);
}
void providerChanged(bool defaults) {
    auto provider = value("provider");
    bool local = provider == "local", openai = provider == "openai", mistral = provider == "mistral";
    bool cloud = openai || mistral;
    EnableWindow(field("model"), !local);
    EnableWindow(field("endpoint"), !local);
    EnableWindow(field("apiProtocol"), openai);
    const auto endpointValue = value("endpoint");
    const auto defaultKeyEndpoint = openai
                                        ? endpointValue == "https://api.openai.com/v1" || endpointValue == "https://api.openai.com:443/v1"
                                        : mistral && (endpointValue == "https://api.mistral.ai/v1" || endpointValue == "https://api.mistral.ai:443/v1");
    EnableWindow(field("trustEndpoint"), cloud && !defaultKeyEndpoint);
    visible(field("trustEndpoint"), cloud && !defaultKeyEndpoint);
    EnableWindow(field("contextScope"), !local);
    EnableWindow(field("agentMode"), !local);
    EnableWindow(field("apiKey"), cloud);
    EnableWindow(field("clearKey"), cloud);
    EnableWindow(GetDlgItem(form, FormProbe), !local);
    auto saved = state.value("settings", Json::object());
    const auto savedKeys = saved.value("hasKeys", Json::object());
    const bool hasProviderKey = savedKeys.value(provider, provider == saved.value("provider", "") && saved.value("hasKey", false));
    SendMessageW(
        field("apiKey"), EM_SETCUEBANNER, FALSE,
        (LPARAM)(hasProviderKey ? L"공란으로 두면 이 공급자의 키 유지" : L"이 공급자의 API 키 입력"));
    if (!defaults)
        return;
    bool same = provider == saved.value("provider", "local");
    auto model = same                    ? saved.value("model", "")
                 : openai                ? "gpt-4o-mini"
                 : mistral               ? "mistral-small-latest"
                 : provider == "ollama" ? "qwen2.5:7b"
                                         : "";
    auto endpoint = same                   ? saved.value("endpoint", "")
                    : provider == "ollama" ? "http://127.0.0.1:11434"
                    : openai               ? "https://api.openai.com/v1"
                    : mistral              ? "https://api.mistral.ai/v1"
                                           : "";
    SetWindowTextW(field("model"), wide(model).c_str());
    SetWindowTextW(field("endpoint"), wide(endpoint).c_str());
    const auto protocol = same ? saved.value("apiProtocol", "responses") : std::string("responses");
    const auto protocolIndex = protocol == "chat_completions" ? 1 : 0;
    SendMessageW(field("apiProtocol"), CB_SETCURSEL, protocolIndex, 0);
    const auto trustedEndpoint = same ? saved.value("trustedEndpoint", "") : std::string{};
    const bool selectedDefaultEndpoint = openai
                                             ? endpoint == "https://api.openai.com/v1" || endpoint == "https://api.openai.com:443/v1"
                                             : mistral && (endpoint == "https://api.mistral.ai/v1" || endpoint == "https://api.mistral.ai:443/v1");
    const bool endpointTrusted = !selectedDefaultEndpoint && trustedEndpoint == endpoint;
    SendMessageW(field("trustEndpoint"), BM_SETCHECK, endpointTrusted ? BST_CHECKED : BST_UNCHECKED, 0);
    EnableWindow(field("trustEndpoint"), cloud && !selectedDefaultEndpoint);
    visible(field("trustEndpoint"), cloud && !selectedDefaultEndpoint);
    if (!cloud) {
        SetWindowTextW(field("apiKey"), L"");
        SendMessageW(field("clearKey"), BM_SETCHECK, BST_UNCHECKED, 0);
    } else if (!same) {
        SetWindowTextW(field("apiKey"), L"");
        SendMessageW(field("clearKey"), BM_SETCHECK, BST_UNCHECKED, 0);
    }
}
void closeForm() {
    if (form)
        DestroyWindow(form);
}
void saveForm(bool test = false) {
    try {
        if (currentForm == Form::Settings) {
            if (test) {
                tx("testSettings");
                return;
            }
            channel.send({{"type", "settings"},
                          {"provider", value("provider")},
                          {"model", value("model")},
                          {"endpoint", value("endpoint")},
                          {"apiProtocol", value("apiProtocol")},
                          {"trustedEndpoint", value("trustEndpoint") == "true" ? value("endpoint") : ""},
                          {"contextScope", value("contextScope")},
                          {"agentMode", value("agentMode") == "agent"},
                          {"interactionKey", value("interactionKey")},
                          {"apiKey", value("apiKey")},
                          {"clearKey", SendMessageW(field("clearKey"), BM_GETCHECK, 0, 0) == BST_CHECKED},
                          {"backend", value("backend")}});
            SetWindowTextW(field("apiKey"), L"");
        } else if (currentForm == Form::AssetName) {
            auto name = contents(field("name"));
            if (name.find_first_not_of(L" \t\n\r") == std::wstring::npos) {
                SetDlgItemTextW(form, 900, L"에셋 이름을 입력하세요.");
                return;
            }
            auto query = contents(library.search);
            if (!query.empty() && FindNLSStringEx(LOCALE_NAME_USER_DEFAULT, FIND_FROMSTART | NORM_IGNORECASE,
                    name.data(), int(name.size()), query.data(), int(query.size()), nullptr, nullptr, nullptr, 0) < 0)
                SetWindowTextW(library.search, L"");
            channel.send({{"type", "assetRename"}, {"assetId", editingAsset}, {"name", utf8(name)}});
        } else if (currentForm == Form::AssetFolder) {
            channel.send({{"type", "assetStorageFolderSet"}, {"assetId", editingAsset},
                          {"bundleFolder", utf8(contents(field("bundleFolder")))},
                          {"baseProjectRevision", editingAssetRevision}});
        } else if (currentForm == Form::AssetMetadata) {
            const auto input = utf8(contents(field("tags")));
            std::vector<std::string> tags;
            size_t begin = 0;
            while (begin <= input.size()) {
                const auto end = input.find(',', begin);
                auto tag = input.substr(begin, end == std::string::npos ? std::string::npos : end - begin);
                const auto first = tag.find_first_not_of(" \t\r\n");
                if (first != std::string::npos) {
                    const auto last = tag.find_last_not_of(" \t\r\n");
                    tags.push_back(tag.substr(first, last - first + 1));
                }
                if (end == std::string::npos) break;
                begin = end + 1;
            }
            channel.send({{"type", "assetMetadataSet"}, {"assetId", editingAsset}, {"tags", tags},
                          {"license", utf8(contents(field("license")))}, {"sourceUrl", utf8(contents(field("sourceUrl")))},
                          {"creator", utf8(contents(field("creator")))}, {"creationTool", utf8(contents(field("creationTool")))},
                          {"baseProjectRevision", editingAssetRevision}});
        } else if (currentForm == Form::AssetSource) {
            const auto text = utf8(contents(field("sourceText")));
            if (text.empty() || text.size() > (2u << 20) || text.find(char{0}) != std::string::npos) {
                SetDlgItemTextW(form, 900, L"OBJ 원본은 UTF-8 텍스트 1~2 MiB여야 합니다. 초안은 유지됩니다.");
                return;
            }
            channel.send({{"type", "assetSourceEdit"}, {"assetId", editingAsset},
                          {"baseProjectRevision", editingAssetRevision}, {"sourceText", text}});
            assetSourceSavePending = true;
            EnableWindow(field("sourceText"), FALSE);
            EnableWindow(GetDlgItem(form, FormSave), FALSE);
            EnableWindow(GetDlgItem(form, FormCancel), FALSE);
            SetDlgItemTextW(form, 900, L"OBJ를 검증하고 프로젝트에 저장하는 중입니다…");
            return;
        } else if (currentForm == Form::Transform) {
            const auto found = std::find_if(scene.at("objects").begin(), scene.at("objects").end(),
                [](const Json &o) { return o.value("id", "") == editingTransform; });
            if (found == scene.at("objects").end()) {
                SetDlgItemTextW(form, 900, L"편집하던 액터가 없어졌습니다. 창을 닫고 다시 선택하세요.");
                return;
            }
            Json next = *found;
            Json rotation = Json::array(), scale = Json::array();
            for (const auto *axis : {"x", "y", "z"}) {
                const double r = parseNumber(field(std::string("rotation_")+axis));
                const double s = parseNumber(field(std::string("scale_")+axis));
                if (r < -360 || r > 360 || s < .05 || s > 20) {
                    SetDlgItemTextW(form, 900, L"회전은 -360~360도, 축 배율은 0.05~20 범위로 입력하세요.");
                    return;
                }
                rotation.push_back(r);
                scale.push_back(s);
            }
            if (rotation == Json::array({0, 0, 0})) next.erase("rotation");
            else next["rotation"] = rotation;
            if (scale == Json::array({1, 1, 1})) next.erase("scale3");
            else next["scale3"] = scale;
            const auto parent = value("parent");
            if (parent.empty()) next.erase("parentId");
            else next["parentId"] = parent;
            channel.send({{"type", "update"}, {"object", std::move(next)}});
        } else if (currentForm == Form::Portal) {
            if (value("destination").empty()) channel.send({{"type","portalClear"},{"selection",editingGate}});
            else channel.send({{"type","portalSet"},{"selection",editingGate},{"targetLevelId",value("destination")},{"targetActorId",value("arrival")}});
        } else if (currentForm == Form::LevelCreate || currentForm == Form::LevelName || currentForm == Form::ProjectName) {
            auto name = contents(field("name"));
            if (name.find_first_not_of(L" \t\n\r") == std::wstring::npos) {
                SetDlgItemTextW(form,900,L"이름을 입력하세요.");
                return;
            }
            if (currentForm == Form::LevelCreate)
                channel.send({{"type","levelCreate"},{"name",utf8(name)},{"template",value("template")}});
            else if(currentForm == Form::LevelName)
                channel.send({{"type","levelRename"},{"levelId",editingLevel},{"name",utf8(name)}});
            else channel.send({{"type","projectRename"},{"name",utf8(name)}});
        } else if (currentForm == Form::Project) {
            Json j = {{"type", "project"},
                      {"name", value("name")},
                      {"theme", value("theme")},
                      {"mode", value("mode")},
                      {"seconds", whole(field("seconds"))},
                      {"goal", whole(field("goal"))},
                      {"speed", parseNumber(field("speed"))}};
            j["gravity"] = value("gravity").empty() ? Json(nullptr) : Json(parseNumber(field("gravity")));
            channel.send(std::move(j));
        } else {
            auto obj = object();
            if (!obj) {
                closeForm();
                return;
            }
            Json o = *obj;
            auto kind = value("kind");
            if (kind == "none")
                o.erase("body");
            else
                o["body"] = {{"kind", kind},
                             {"shape", value("shape")},
                             {"mass", parseNumber(field("mass"))},
                             {"friction", parseNumber(field("friction"))},
                             {"bounce", parseNumber(field("bounce"))}};
            channel.send({{"type", "update"}, {"object", std::move(o)}});
        }
        closeForm();
    } catch (...) {
        SetDlgItemTextW(form, 900, L"각 입력란의 숫자 형식을 확인하세요.");
    }
}
LRESULT CALLBACK formProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_CTLCOLORSTATIC:
    case WM_CTLCOLOREDIT:
    case WM_CTLCOLORLISTBOX:
    case WM_CTLCOLORBTN:
        return chrome::colorControl((HDC)wp, (HWND)lp, msg);
    case WM_ERASEBKGND: {
        RECT r;
        GetClientRect(hwnd, &r);
        chrome::fill((HDC)wp, r, chrome::panel);
        return 1;
    }
    case WM_DRAWITEM:
        if (chrome::drawButton(*(DRAWITEMSTRUCT *)lp))
            return TRUE;
        break;
    case WM_COMMAND:
        if (currentForm == Form::Settings && (HWND)lp == field("endpoint") && HIWORD(wp) == EN_CHANGE) {
            SendMessageW(field("trustEndpoint"), BM_SETCHECK, BST_UNCHECKED, 0);
            providerChanged(false);
            return 0;
        }
        switch (LOWORD(wp)) {
        case FormSave:
            saveForm();
            return 0;
        case FormTest:
            saveForm(true);
            return 0;
        case FormProbe:
            tx("probeSettings");
            return 0;
        case FormCancel:
            closeForm();
            return 0;
        case levelui::PortalTarget:
            if (HIWORD(wp)==CBN_SELCHANGE) arrivalChoices();
            return 0;
        case ProviderChoice:
            if (HIWORD(wp) == CBN_SELCHANGE)
                providerChanged(true);
            return 0;
        }
        break;
    case WM_CLOSE:
        if (currentForm == Form::AssetSource && assetSourceSavePending) {
            notice(L"OBJ 저장이 끝날 때까지 편집 창을 닫을 수 없습니다.");
            return 0;
        }
        DestroyWindow(hwnd);
        return 0;
    case WM_DESTROY:
        if (currentForm == Form::AssetSource && !assetSourceSavePending) {
            assetSourceDraft.clear();
            editingAssetRevision.clear();
        }
        fields.clear();
        form = nullptr;
        EnableWindow(mainWindow, TRUE);
        SetForegroundWindow(mainWindow);
        if (isPlaying) {
            SetFocus(view);
            input(false);
        }
        return 0;
    }
    return DefWindowProcW(hwnd, msg, wp, lp);
}
void showForm(Form which) {
    if (form) {
        SetForegroundWindow(form);
        return;
    }
    if (which == Form::Portal && (!object() || object()->value("type","")!="gate")) return;
    if ((which == Form::Body || which == Form::Transform) && !object())
        return;
    if ((which == Form::AssetName || which == Form::AssetSource || which == Form::AssetFolder || which == Form::AssetMetadata) && !AssetLibrary::find(scene, library.selectedID))
        return;
    if (which != Form::Settings && (scene.empty() || isPlaying))
        return;
    currentForm = which;
    RECT owner;
    GetWindowRect(mainWindow, &owner);
    auto title = which == Form::LevelCreate ? L"새 레벨"
                 : which == Form::LevelName ? L"레벨 이름 변경"
                 : which == Form::ProjectName ? L"게임 이름 변경"
                 : which == Form::Portal ? L"관문의 포탈 연결"
                 : which == Form::Transform ? L"회전 · 축 배율 · 부모"
                 : which == Form::AssetName ? L"에셋 이름 변경"
                 : which == Form::AssetFolder ? L"프로젝트 안에서 에셋 파일 이동"
                 : which == Form::AssetMetadata ? L"프로젝트 에셋 메타데이터 편집"
                 : which == Form::AssetSource ? L"OBJ 원본 편집"
                 : which == Form::Settings  ? L"환경 설정"
                 : which == Form::Project ? L"장면 설정"
                                          : L"강체 속성";
    const int formWidth = which == Form::AssetSource ? 850 : 462;
    const int formHeight = which == Form::AssetSource ? 640 : 436;
    const int formX = owner.left + (owner.right - owner.left - px(formWidth)) / 2;
    const int formY = which == Form::AssetSource
                          ? owner.top + std::max<LONG>(0, (owner.bottom - owner.top - px(formHeight)) / 2)
                          : owner.top + px(65);
    form = CreateWindowExW(WS_EX_CONTROLPARENT, FormClass, title, WS_POPUP | WS_CAPTION | WS_SYSMENU,
                           formX, formY, px(formWidth), px(formHeight), mainWindow, nullptr, instance, nullptr);
    if (!form)
        return;
    chrome::darkTitle(form);
    std::wstring feedbackText;
    if (which == Form::Settings) {
        auto prefs = state.value("settings", Json::object());
        addField("provider", L"AI 공급자", wide(prefs.value("provider", "local")),
                 {"local", "openai", "mistral", "ollama"}, {L"로컬 명령", L"OpenAI", L"Mistral", L"Ollama"});
        addField("model", L"모델", wide(prefs.value("model", "")));
        addField("endpoint", L"서버 주소", wide(prefs.value("endpoint", "")));
        addField("apiProtocol", L"OpenAI 호환 API", wide(prefs.value("apiProtocol", "responses")),
                 {"responses", "chat_completions"}, {L"Responses API", L"Chat Completions API"});
        addField("contextScope", L"AI 전송 범위", wide(prefs.value("contextScope", "current")),
                 {"current", "project"}, {L"현재 레벨 + 요약", L"전체 프로젝트"});
        addField("agentMode", L"AI 실행 방식", prefs.value("agentMode", false) ? L"agent" : L"single",
                 {"single", "agent"}, {L"한 번에 변경", L"단계 나눠 검증"});
        std::vector<std::string> interactionCodes = interactionkey::choices();
        std::vector<std::wstring> interactionLabels;
        interactionLabels.reserve(interactionCodes.size());
        for (const auto &key : interactionCodes) interactionLabels.push_back(wide(interactionkey::label(key)));
        addField("interactionKey", L"플레이 상호작용 키", wide(prefs.value("interactionKey", "KeyE")),
                 interactionCodes, interactionLabels);
        addField("apiKey", L"API 키", L"", {}, {}, true);
        SendMessageW(
            field("apiKey"), EM_SETCUEBANNER, FALSE,
            (LPARAM)(prefs.value("hasKey", false) ? L"공란으로 두면 저장된 키 유지" : L"API 키 입력"));
        const int y = 18 + fields.size() * 42;
        HWND clear = widget(form, L"BUTTON", L"저장된 API 키 삭제", BS_AUTOCHECKBOX | WS_TABSTOP);
        place(clear, 154, y, 272, 28);
        fields.push_back({"clearKey", clear, {}});
        HWND trustEndpoint = widget(form, L"BUTTON", L"이 주소로 공급자 API 키 전송 허용", BS_AUTOCHECKBOX | WS_TABSTOP);
        place(trustEndpoint, 154, 18 + static_cast<int>(fields.size()) * 42, 272, 28);
        fields.push_back({"trustEndpoint", trustEndpoint, {}});
        addField("backend", (isPlaying||viewport->runtimeBusy())?L"그래픽 API · 정지 후":L"그래픽 API", wide(requested), {"auto", "d3d11", "opengl"},
                 {L"자동", L"Direct3D 11", L"OpenGL"});
        EnableWindow(field("backend"),!isPlaying&&!viewport->runtimeBusy());
        providerChanged(true);
    } else if (which == Form::AssetName) {
        editingAsset = library.selectedID;
        addField("name", L"에셋 이름", wide(AssetLibrary::find(scene, editingAsset)->at("name").get<std::string>()));
        SendMessageW(field("name"), EM_SETSEL, 0, -1);
    } else if (which == Form::AssetFolder) {
        editingAsset = library.selectedID;
        editingAssetRevision = state.value("projectRevision", std::string{});
        const auto *asset = AssetLibrary::find(scene, editingAsset);
        if (!asset) { closeForm(); return; }
        addField("bundleFolder", L"폴더 · 예: props/wood (비우면 기본 위치)", wide(asset->value("bundleFolder", std::string{})));
        SendMessageW(field("bundleFolder"), EM_SETLIMITTEXT, 160, 0);
        feedbackText = L"에셋 파일과 보관 중인 OBJ 원본이 함께 이동합니다. 프로젝트 안의 상대 폴더만 입력하세요.";
    } else if (which == Form::AssetMetadata) {
        editingAsset = library.selectedID;
        editingAssetRevision = state.value("projectRevision", std::string{});
        const auto *asset = AssetLibrary::find(scene, editingAsset);
        if (!asset) { closeForm(); return; }
        std::string joined;
        if (asset->contains("tags") && asset->at("tags").is_array()) for (const auto &tag : asset->at("tags")) {
            if (!tag.is_string()) continue;
            if (!joined.empty()) joined += ", ";
            joined += tag.get<std::string>();
        }
        addField("tags", L"태그 · 쉼표로 구분", wide(joined));
        SendMessageW(field("tags"), EM_SETLIMITTEXT, 1054, 0);
        addField("license", L"라이선스", wide(asset->value("license", std::string{})));
        addField("sourceUrl", L"출처 URL", wide(asset->value("sourceUrl", std::string{})));
        addField("creator", L"제작자", wide(asset->value("creator", std::string{})));
        addField("creationTool", L"제작 도구", wide(asset->value("creationTool", std::string{})));
        SendMessageW(field("license"), EM_SETLIMITTEXT, 256, 0);
        SendMessageW(field("sourceUrl"), EM_SETLIMITTEXT, 2048, 0);
        SendMessageW(field("creator"), EM_SETLIMITTEXT, 240, 0);
        SendMessageW(field("creationTool"), EM_SETLIMITTEXT, 240, 0);
        feedbackText = L"태그는 최대 16개·각 32자입니다. 라이선스는 SPDX ID 또는 직접 입력, URL은 HTTP/HTTPS만 허용합니다.";
    } else if (which == Form::AssetSource) {
        editingAsset = library.selectedID;
        addMultilineField("sourceText", L"Wavefront OBJ 원본 · 2 MiB 이하", wide(assetSourceDraft));
    } else if (which == Form::LevelCreate || which == Form::LevelName || which == Form::ProjectName) {
        std::wstring name;
        if (which == Form::LevelName) {
            editingLevel = levels.choice(state);
            name = levelui::title(state,editingLevel);
        } else if (which == Form::ProjectName) name = wide(state.value("projectName",""));
        addField("name",which == Form::ProjectName ? L"게임 이름" : L"레벨 이름",name);
        if (which == Form::LevelCreate) {
            addField("template",L"템플릿",L"grove",{"grove","dusk","frost","physics"},
                {L"솔바람 섬",L"노을 고개",L"서리 등대",L"물리 놀이터"});
        }
        SendMessageW(field("name"),EM_SETSEL,0,-1);
    } else if (which == Form::Portal) {
        editingGate = selected;
        auto link = object()->value("portal",Json::object());
        std::vector<std::string> ids{""};
        std::vector<std::wstring> names{L"게임 목표 관문"};
        for (const auto &level : levelui::items(state)) {
            auto id = level.value("id","");
            if (id == state.value("activeLevelId","")) continue;
            ids.push_back(id);
            names.push_back(wide(level.value("name","레벨")));
        }
        addField("destination", L"목적지 레벨", wide(link.value("levelId","")), ids, names);
        addField("arrival", L"도착 위치", L"", {""}, {L"플레이어 시작점"});
        arrivalChoices(link.value("actorId",""));
    } else if (which == Form::Transform) {
        editingTransform = selected;
        const auto &o = *object();
        const auto rotation = o.value("rotation", Json::array({0,0,0}));
        const auto scales = o.value("scale3", Json::array({1,1,1}));
        const std::vector<std::string> axes{"x", "y", "z"};
        const std::vector<std::wstring> axisNames{L"X", L"Y", L"Z"};
        for (size_t i = 0; i < axes.size(); ++i)
            addField("rotation_"+axes[i], (L"회전 "+axisNames[i]+L" (도)").c_str(), number(rotation.at(i)));
        for (size_t i = 0; i < axes.size(); ++i)
            addField("scale_"+axes[i], (L"축 배율 "+axisNames[i]).c_str(), number(scales.at(i)));
        std::unordered_map<std::string, std::string> parents;
        for (const auto &candidate : scene.at("objects"))
            parents[candidate.at("id").get<std::string>()] = candidate.value("parentId", "");
        std::vector<std::string> parentIds{""};
        std::vector<std::wstring> parentNames{L"없음 · 월드 기준"};
        for (const auto &candidate : scene.at("objects")) {
            auto id = candidate.at("id").get<std::string>(), ancestor = id;
            std::set<std::string> visited;
            bool descendant = false;
            while (!ancestor.empty() && visited.insert(ancestor).second) {
                if (ancestor == selected) { descendant = true; break; }
                const auto entry = parents.find(ancestor);
                if (entry == parents.end()) break;
                ancestor = entry->second;
            }
            if (descendant) continue;
            parentIds.push_back(id);
            parentNames.push_back(wide(candidate.value("name", id)) + L" (" + wide(id) + L")");
        }
        addField("parent", L"부모 액터", wide(o.value("parentId", "")), parentIds, parentNames);
    } else if (which == Form::Project) {
        auto rules = scene.value("rules", Json::object()), physics = scene.value("physics", Json::object());
        addField("name", L"장면 이름", wide(scene.value("name", "")));
        addField("theme", L"테마", wide(scene.value("theme", "grove")), {"grove", "dusk", "frost"},
                 {L"숲", L"황혼", L"서리"});
        addField("mode", L"게임 규칙", wide(rules.value("mode", "collect")), {"collect", "race", "survive", "custom"},
                 {L"수집", L"레이스", L"생존", L"사용자 정의 · 게임 행동"});
        addField("seconds", L"제한 시간 (초)", number(rules.value("seconds", 60)));
        addField("goal", L"수집 목표", number(scene.at("goal")));
        addField("speed", L"이동 속도", number(sceneSpeed()));
        addField("gravity", L"중력 (공란 시 기본)",
                 physics.contains("gravity") ? number(physics.at("gravity")) : L"");
    } else {
        auto body = object()->value("body", Json::object());
        addField("kind", L"강체", wide(body.value("kind", "none")), {"none", "static", "dynamic"},
                 {L"기본", L"고정", L"동적"});
        addField("shape", L"충돌 모양", wide(body.value("shape", "box")), {"box", "sphere", "capsule"},
                 {L"상자", L"구", L"캡슐"});
        addField("mass", L"질량", number(body.value("mass", 1.0)));
        addField("friction", L"마찰 계수", number(body.value("friction", 0.5)));
        addField("bounce", L"반발 계수", number(body.value("bounce", 0.0)));
    }
    if (which == Form::AssetSource) {
        auto feedback = widget(form, L"STATIC", L"원본을 적용하면 메시와 모든 레벨 사용처를 한 번에 갱신하고 undo에 추가합니다.", SS_NOPREFIX, 900);
        place(feedback, 16, 528, 802, 34);
        place(button(form, L"취소", FormCancel), 636, 570, 84, 32);
        place(button(form, L"검증 후 적용", FormSave), 728, 570, 110, 32);
        SetWindowPos(form, nullptr, 0, 0, px(850), px(640), SWP_NOMOVE | SWP_NOZORDER);
        releaseKeys(true);
        EnableWindow(mainWindow, FALSE);
        ShowWindow(form, SW_SHOW);
        SetFocus(fields.front().ctrl);
        return;
    }
    int y = 18 + static_cast<int>(fields.size()) * 42;
    auto feedback = widget(form, L"STATIC", L"", SS_NOPREFIX, 900);
    const int feedbackHeight = which == Form::Transform ? 96 : which == Form::Settings ? 144 : 40;
    place(feedback, 16, y, 410, feedbackHeight);
    if (!feedbackText.empty())
        SetWindowTextW(feedback, feedbackText.c_str());
    if (which == Form::Settings)
        SetWindowTextW(feedback, L"OpenAI Responses/Chat Completions와 Mistral JSON Schema Chat Completions를 지원합니다. 요청과 해당 공급자 키는 표시한 주소로 전송됩니다. 공식 주소 외 사용자 지정 서버는 주소별 키 전송 허용을 선택해야 하며, 원격 서버는 HTTPS를 사용하세요. localhost HTTP는 개발용으로 허용됩니다.\n전체 프로젝트 문맥은 선택한 경우에만 보냅니다(512 KiB 한도). 모델 정점·면과 PNG 원본은 제외합니다.\n전체 프로젝트 범위와 ‘단계 나눠 검증’을 함께 선택하면 여러 레벨 장면과 요청한 공용 함수·Game UI 변경을 각각 미리 보고, 승인 후 한 번에 저장·되돌릴 수 있습니다.\n장면·규칙 변경은 지정한 레벨에 적용하고, 공용 함수·Game UI 변경은 프로젝트 공용 대상으로 저장합니다.\n구조화 출력 시험은 저장된 AI 설정을 사용하므로 설정을 저장한 뒤 다시 열어 실행하세요.\n플레이 상호작용 숫자 키는 키보드 상단 줄과 숫자 키패드 모두 인식합니다.");
    if (which == Form::Portal)
        SetWindowTextW(feedback,levelui::items(state).size()<2 ? L"레벨 관리에서 목적지로 쓸 다른 레벨을 추가하세요."
                         : L"플레이어가 이 관문에 닿으면 지정한 레벨로 이동합니다.");
    int actionY = y + feedbackHeight + 5;
    if (which == Form::Settings) {
        place(button(form, L"저장된 설정 연결 확인", FormTest), 16, y + feedbackHeight + 5, 154, 31);
        HWND probe = button(form, L"구조화 출력 시험 · 토큰 사용", FormProbe);
        place(probe, 178, y + feedbackHeight + 5, 248, 31);
        EnableWindow(probe, value("provider") != "local");
        actionY += 36;
    }
    if (which == Form::Transform)
        SetWindowTextW(feedback, L"위치·회전은 부모 기준이며 축 배율은 기존 배율에 곱합니다. 부모를 바꾸면 월드 배치가 바뀔 수 있습니다.\n회전·축별 크기·부모가 있는 장면은 형식 4로 저장하며 강체 물리로 실행합니다. 설정한 중력이 없으면 9.81을 사용합니다.");
    place(button(form, L"취소", FormCancel), 242, actionY, 85, 31);
    place(button(form, L"적용", FormSave), 336, actionY, 90, 31);
    SetWindowPos(form, nullptr, 0, 0, px(462), px(y + feedbackHeight + 88), SWP_NOMOVE | SWP_NOZORDER);
    releaseKeys(true);
    EnableWindow(mainWindow, FALSE);
    ShowWindow(form, SW_SHOW);
    SetFocus(fields.front().ctrl);
}
enum class SmokeStep { Settings, DrawerAdded, Undone, Physics, Plan, Mesh, Falling, Stop, Done };
SmokeStep smokeStep = SmokeStep::Settings;
size_t smokeObjectCount = 0;
std::string dropID;
double dropHeight = 0;
Json smokeReport;
size_t meshVertices = 0;
RECT box(int x, int y, int w, int h) {
    return {px(x), px(y), px(x + w), px(y + h)};
}
void layout() {
    if (!status)
        return;
    RECT rc;
    GetClientRect(mainWindow, &rc);
    int w = MulDiv(rc.right, 96, dpi), h = MulDiv(rc.bottom, 96, dpi);
    const int gutter = 5, left = 5, rail = 30, top = 79;
    int rightMaximum = std::max(247, std::min(560, w - 430));
    int rightWidth = std::clamp(rightPanelWidthDip > 0 ? rightPanelWidthDip : std::clamp(w / 4, 252, 350),
                                247, rightMaximum);
    int rx = w - rightWidth - gutter, lw = rx - left - gutter;
    int contentEnd = h - rail - gutter, sidesHeight = contentEnd - top;
    int defaultDockHeight = std::clamp(h / 5, 119, 175);
    int *dockPreference = &consoleDockHeightDip;
    if (dock == Dock::Levels) {
        defaultDockHeight = std::clamp(h / 4, 189, 225);
        dockPreference = &levelsDockHeightDip;
    } else if (dock == Dock::Content) {
        dockPreference = &contentDockHeightDip;
        if (projectSource || prefabSource) defaultDockHeight = std::clamp(h / 4, 189, 225);
    }
    if (dock == Dock::Content && projectSource) defaultDockHeight = std::max(defaultDockHeight, 217);
    int dockMinimum = dock == Dock::Console ? 80 : dock == Dock::Content && !projectSource && !prefabSource ? 100 : 119;
    int dockMaximum = std::max(dockMinimum, sidesHeight - 180);
    int dockHeight = dock == Dock::Closed ? 0 : std::clamp(*dockPreference > 0 ? *dockPreference : defaultDockHeight,
                                                           dockMinimum, dockMaximum);
    if (dock == Dock::Content && projectSource) dockHeight = std::max(dockHeight, 217);
    int dockY = contentEnd - dockHeight;
    int vpHeight = sidesHeight - dockHeight - (dockHeight ? gutter : 0);
    const int outMaximum = std::max(120, sidesHeight - dockHeight - 150);
    const int outHeight = std::clamp(outlinerHeightDip > 0 ? outlinerHeightDip : sidesHeight * 42 / 100,
                                     120, outMaximum),
              detailY = top + outHeight + gutter;
    currentRightPanelWidthDip = rightWidth;
    currentOutlinerHeightDip = outHeight;
    currentDockHeightDip = dockHeight;
    toolbarArea = box(0, 33, w, 40);
    viewArea = box(left, top, lw, vpHeight);
    outlineArea = box(rx, top, rightWidth, outHeight);
    detailsArea = box(rx, detailY, rightWidth, contentEnd - detailY);
    dockArea = box(left, dockY, lw, dockHeight);
    railArea = box(0, h - rail, w, rail);
    place(rightSplitter, rx - gutter, top, gutter * 2, contentEnd - top);
    place(inspectorSplitter, rx, top + outHeight - gutter, rightWidth, gutter * 2);
    place(dockSplitter, left, dockY - gutter, lw, gutter * 2);
    visible(dockSplitter, dock != Dock::Closed);
    for (HWND splitter : {rightSplitter, inspectorSplitter, dockSplitter})
        if (splitter) SetWindowPos(splitter, HWND_TOP, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE);

    place(brand, 41, 2, 148, 29);
    place(navFile, 193, 2, 52, 28);
    place(navEdit, 246, 2, 53, 28);
    place(navHelp, 300, 2, 64, 28);
    place(caption, std::max(331, w - 302), 2, std::min(265, w - 366), 29);
    int t = 44;
    place(sceneFile, 10, t - 5, 66, 28);
    place(addMenu, 86, t - 5, 71, 28);
    place(doUndo, 170, t - 5, 91, 28);
    place(doRedo, 265, t - 5, 91, 28);
    place(playButton, 373, t - 5, 77, 28);
    place(stopButton, 454, t - 5, 61, 28);
    place(levelSwitcher, 527, t - 5, std::min(215, w - 628), 28);
    place(preferences, w - 85, t - 5, 73, 28);
    place(sceneTab, left + 11, top + 2, 118, 27);
    place(viewKind, left + 134, top + 5, 78, 23);
    place(viewStyle, left + 217, top + 5, 106, 23);
    place(viewReset, left + lw - 95, top + 5, 86, 23);
    place(view, left + 1, top + 32, lw - 2, vpHeight - 33);
    int y = top;
    place(outlinerTitle, rx + 12, y + 2, rightWidth - 114, 25);
    place(countLabel, rx + rightWidth - 83, y + 2, 72, 25);
    place(searchActors, rx + 9, y + 35, rightWidth - 18, 24);
    place(list, rx + 2, y + 65, rightWidth - 4, outHeight - 67);
    place(searchEmpty, rx + 15, y + 70, rightWidth - 34, 28);
    place(detailsTab, rx + 12, detailY + 2, rightWidth - 22, 25);
    place(inspectorTitle, rx + 13, detailY + 31, rightWidth - 24, 29);
    int l = rx + 12, n = rightWidth - 24;
    const bool obj = object() != nullptr;
    for (auto handle : inspectorLabels)
        visible(handle, obj);
    for (auto handle : inspectorEdits)
        visible(handle, obj);
    for (auto handle : inspectorActions)
        visible(handle, obj);
    visible(shapeSection, obj);
    visible(prefabActorButton, obj);
    for (HWND w : worldLabels)
        visible(w, !obj);
    for (HWND w : worldValues)
        visible(w, !obj);
    visible(worldButton, !obj);
    visible(behaviorButton, !obj);
    EnableWindow(behaviorButton, !isPlaying);
    SetWindowTextW(detailsSection, !obj ? L"월드 설정"
        : object()->value("parentId", "").empty() ? L"트랜스폼 · 월드 기준" : L"트랜스폼 · 부모 기준");
    place(detailsSection, l, detailY + 67, n, 20);
    if (obj) {
        y = detailY + 91;
        int slice = (n - 8) / 3;
        for (int i = 0; i < 3; i++) {
            place(inspectorLabels[i + 1], l + i * (slice + 4), y, 19, 24);
            place(inspectorEdits[i + 1], l + i * (slice + 4) + 20, y, slice - 20, 24);
        }
        place(inspectorLabels[4], l, y + 32, 44, 24);
        place(inspectorEdits[4], l + 48, y + 32, n - 48, 24);
        place(shapeSection, l, y + 65, n-100, 19);
        place(prefabActorButton,l+n-96,y+63,96,23);
        place(inspectorLabels[0], l, y + 89, 42, 23);
        place(inspectorEdits[0], l + 48, y + 89, n - 48, 23);
        place(inspectorLabels[5], l, y + 118, 42, 23);
        place(inspectorEdits[5], l + 48, y + 118, n - 48, 23);
        // The six commands use two compact rows at typical editor sizes.
        const int cell = (n - 8) / 3;
        int actionsY = y + 147;
        for (size_t i = 0; i < inspectorActions.size(); i++)
            place(inspectorActions[i], l + int(i % 3) * (cell + 4), actionsY + int(i / 3) * 29, cell, 25);
    } else {
        int rowY = detailY + 94;
        for (size_t i = 0; i < worldLabels.size(); ++i) {
            place(worldLabels[i], l + 3, rowY + int(i) * 25, n / 2 - 5, 22);
            place(worldValues[i], l + n / 2, rowY + int(i) * 25, n / 2 - 3, 22);
        }
        place(worldButton, l, rowY + int(worldLabels.size()) * 25 + 8, n, 29);
        place(behaviorButton, l, rowY + int(worldLabels.size()) * 25 + 44, n, 29);
    }

    place(drawerTab, 9, h - rail + 2, 141, 26);
    place(consoleTab, 155, h - rail + 2, 125, 26);
    chrome::setActive(drawerTab, dock == Dock::Content);
    chrome::setActive(consoleTab, dock == Dock::Console);
    place(levelTab,298,h-rail+2,87,25);
    chrome::setActive(levelTab,dock==Dock::Levels);
    place(status,395,h-rail+2,std::max(80,w-545),25);
    levels.layout(dock==Dock::Levels,left,dockY,lw,dockHeight);
    place(driverLabel, w - 125, h - rail + 2, 111, 25);
    bool console = dock == Dock::Console, content = dock == Dock::Content;
    const bool hasAsset = AssetLibrary::find(scene, library.selectedID) != nullptr;
    const auto *selectedProjectAsset = AssetLibrary::find(scene, library.selectedID);
    const bool selectedAudio = selectedProjectAsset && selectedProjectAsset->value("kind", std::string{}) == "audio";
    if (!library.audioPlaying || isPlaying || !(content && projectSource))
        KillTimer(mainWindow, AudioPreviewTimer);
    if (isPlaying || !(content && projectSource)) library.stopAudioPreview();
    for (HWND ctrl : {promptLabel, prompt, sendButton, example, modeLabel})
        visible(ctrl, console);
    for (HWND ctrl : {builtinSourceTab, projectSourceTab, prefabSourceTab, gameUIButton})
        visible(ctrl, content);
    chrome::setActive(builtinSourceTab, !projectSource && !prefabSource);
    chrome::setActive(prefabSourceTab, prefabSource);
    visible(addAsset,content&&!prefabSource);visible(importAsset,content&&!prefabSource);
    chrome::setActive(projectSourceTab, projectSource);
    bool libraryOpen = content && projectSource;
    prefabs.layout(content&&prefabSource,dpi,left+13,dockY+41,lw-26,dockHeight-52);
    EnableWindow(addAsset, !isPlaying && (!projectSource || library.placeable));
    for (auto ctrl : assetButtons)
        visible(ctrl, content && !projectSource && !prefabSource);
    for (HWND ctrl : {library.search, library.list})
        visible(ctrl, libraryOpen);
    for (HWND ctrl : {library.preview, library.title, library.summary, library.rename, library.tags, library.replace, library.source, library.usageDetails, library.folder, library.audioPlay, library.remove})
        visible(ctrl, libraryOpen && hasAsset);
    visible(library.audioPlay, libraryOpen && selectedAudio);
    if (library.audioPlay)
        SetWindowTextW(library.audioPlay, library.audioPlaying && library.audioAssetID == library.selectedID ? L"중지" : L"미리 듣기");
    visible(library.deduplicate, libraryOpen && hasAsset && library.duplicateCount > 0);
    visible(library.replaceReferences, libraryOpen && hasAsset && library.replacementCount > 0);
    for (HWND ctrl : {library.rename, library.replace, library.remove})
        EnableWindow(ctrl, !isPlaying && hasAsset);
    EnableWindow(library.source, !isPlaying && hasAsset && hasAssetSource(library.selectedID));
    EnableWindow(library.folder, !isPlaying && hasAsset && !state.value("projectRevision", std::string{}).empty());
    EnableWindow(library.tags, !isPlaying && hasAsset && !state.value("projectRevision", std::string{}).empty());
    EnableWindow(library.usageDetails, !isPlaying && hasAsset);
    EnableWindow(library.deduplicate, !isPlaying && hasAsset && library.duplicateCount > 0);
    EnableWindow(library.replaceReferences, !isPlaying && hasAsset && library.replacementCount > 0);
    EnableWindow(library.summary, !isPlaying && hasAsset && library.baseColorEligible);
    EnableWindow(library.audioPlay, !isPlaying && selectedAudio);
    visible(library.empty, libraryOpen && !hasAsset);
    if (console) {
        place(promptLabel, left + 15, dockY + 9, 183, 23);
        place(example, left + lw - 144, dockY + 8, 130, 22);
        place(prompt, left + 14, dockY + 39, lw - 132, dockHeight - 75);
        place(sendButton, left + lw - 106, dockY + 39, 92, dockHeight - 75);
        place(modeLabel, left + 16, contentEnd - 30, lw - 32, 22);
    } else if (content) {
        place(builtinSourceTab, left + 11, dockY + 7, 82, 25);
        place(projectSourceTab, left + 97, dockY + 7, 115, 25);
        place(prefabSourceTab, left + 216, dockY + 7, 76, 25);
        place(gameUIButton, left + 298, dockY + 7, 104, 25);
        EnableWindow(gameUIButton, !isPlaying && state.value("gameUISupport", Json::object()).value("screenEditing", false));
        place(importAsset, left + lw - 225, dockY + 7, 110, 25);
        place(addAsset, left + lw - 111, dockY + 7, 99, 25);
        if (prefabSource) {
            // Native prefab list and authoring controls are laid out above.
        } else if (projectSource) {
            int l = left + 13, y = dockY + 41, bodyH = dockHeight - 52;
            int indexW = std::clamp(lw * 37 / 100, 170, 360);
            place(library.search, l, y, indexW, 24);
            place(library.list, l, y + 29, indexW, bodyH - 29);
            int previewX = l + indexW + 13, imageW = std::min({108, bodyH, lw / 7});
            int dataX = previewX + imageW + 12, dataW = left + lw - 12 - dataX;
            SetWindowPos(library.preview, nullptr, px(previewX), px(y), px(imageW), px(imageW),
                         SWP_NOZORDER | SWP_NOACTIVATE | SWP_NOCOPYBITS);
            place(library.title, dataX, y + 1, dataW - 114, 23);
            place(library.usageDetails, dataX + dataW - 110, y + 1, 110, 24);
            if (library.duplicateCount > 0 && dataW >= 190) {
                const int deduplicateWidth = 100;
                visible(library.deduplicate, libraryOpen && hasAsset);
                place(library.summary, dataX, y + 28, dataW - deduplicateWidth - 5, 23);
                place(library.deduplicate, dataX + dataW - deduplicateWidth, y + 28, deduplicateWidth, 24);
            } else {
                visible(library.deduplicate, false);
                place(library.summary, dataX, y + 28, dataW, 23);
            }
            place(library.rename, dataX, y + 57, 73, 24);
            place(library.replace, dataX + 77, y + 57, 83, 24);
            if (selectedAudio) {
                place(library.audioPlay, dataX, y + 85, std::min(100, dataW), 24);
                place(library.remove, dataX + std::min(107, dataW), y + 85, std::min(46, std::max(0, dataW - 107)), 24);
            } else if (dataW >= 305) {
                place(library.source, dataX + 164, y + 57, 90, 24);
                place(library.remove, dataX + 258, y + 57, 46, 24);
            } else {
                place(library.source, dataX, y + 85, 103, 24);
                place(library.remove, dataX + 107, y + 85, 46, 24);
            }
            place(library.replaceReferences, dataX, y + 113, std::min(190, dataW), 24);
            const int metadataWidth = std::min(190, dataW);
            const int metadataGap = std::min(6, metadataWidth);
            const int metadataButtonWidth = std::max(0, (metadataWidth - metadataGap) / 2);
            place(library.folder, dataX, y + 141, metadataButtonWidth, 24);
            place(library.tags, dataX + metadataButtonWidth + metadataGap, y + 141,
                  metadataButtonWidth, 24);
            place(library.empty, previewX, y, left + lw - 13 - previewX, bodyH);
        } else {
            int cell = std::min(92, (lw - 32 - int(kinds.size()-1) * 5) / int(kinds.size()));
            int assetH = std::min(93, dockHeight - 49);
            for (size_t i = 0; i < assetButtons.size(); i++)
                place(assetButtons[i], left + 14 + int(i) * (cell + 5), dockY + 39, cell, assetH);
        }
    }
    InvalidateRect(mainWindow, nullptr, FALSE);
}
void drawWorkspace(HDC d) {
    RECT r;
    GetClientRect(mainWindow, &r);
    chrome::fill(d, r, chrome::workspace);
    chrome::glyph(d, Icon::Level, box(13, 8, 18, 18), RGB(118, 190, 251));
    for (auto a : {viewArea, outlineArea, detailsArea, dockArea})
        if (a.right > a.left && a.bottom > a.top) {
            chrome::fill(d, a, chrome::panel);
            chrome::line(d, a.left, a.top, a.right, a.top, chrome::edge);
        }
    chrome::fill(d, toolbarArea, chrome::strip);
    chrome::fill(d, railArea, chrome::strip);
    for (auto a : {outlineArea, detailsArea, viewArea}) {
        int y = a.top + px(29);
        chrome::line(d, a.left + 1, y, a.right - 1, y, chrome::edge);
    }
    chrome::line(d, viewArea.left + px(8), viewArea.top, viewArea.left + px(119), viewArea.top,
                 chrome::accent, px(2));
    chrome::line(d, railArea.left, railArea.top, railArea.right, railArea.top, chrome::edge);
    for (int x : {79, 164, 366})
        chrome::line(d, px(x), toolbarArea.top + px(8), px(x), toolbarArea.bottom - px(8), chrome::edge);
}
LRESULT CALLBACK documentProc(HWND hwnd, UINT message, WPARAM wp, LPARAM lp) {
    switch (message) {
    case WM_CTLCOLORSTATIC:
    case WM_CTLCOLOREDIT:
        return chrome::colorControl((HDC)wp, (HWND)lp, message);
    case WM_SIZE:
        if (auto text = GetDlgItem(hwnd, 1))
            MoveWindow(text, 0, 0, LOWORD(lp), HIWORD(lp), TRUE);
        return 0;
    case WM_CLOSE:
        DestroyWindow(hwnd);
        return 0;
    }
    return DefWindowProcW(hwnd, message, wp, lp);
}
void showDocument(const std::wstring &title, const std::wstring &text) {
    static const wchar_t cls[] = L"Vibereal.Document";
    static bool registered = false;
    if (!registered) {
        WNDCLASSW wc{};
        wc.lpfnWndProc = documentProc;
        wc.lpszClassName = cls;
        wc.hInstance = instance;
        wc.hCursor = LoadCursor(nullptr, IDC_ARROW);
        wc.hIcon = LoadIconW(instance, MAKEINTRESOURCEW(1));
        registered = RegisterClassW(&wc) != 0;
    }
    if (!registered)
        return;
    HWND doc = CreateWindowExW(0, cls, title.c_str(), WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN, CW_USEDEFAULT,
                               CW_USEDEFAULT, px(700), px(555), mainWindow, nullptr, instance, nullptr);
    if (!doc)
        return;
    chrome::darkTitle(doc);
    std::wstring display;
    display.reserve(text.size());
    for (auto c : text) {
        if (c == L'\n' && (display.empty() || display.back() != L'\r'))
            display += L'\r';
        display += c;
    }
    HWND textBox = widget(doc, L"EDIT", display.c_str(),
                          ES_MULTILINE | ES_READONLY | WS_VSCROLL | ES_AUTOVSCROLL | WS_TABSTOP, 1);
    SendMessageW(textBox, EM_SETMARGINS, EC_LEFTMARGIN | EC_RIGHTMARGIN, MAKELONG(px(15), px(15)));
    RECT r;
    GetClientRect(doc, &r);
    MoveWindow(textBox, 0, 0, r.right, r.bottom, TRUE);
    ShowWindow(doc, SW_SHOW);
    SetFocus(textBox);
}
void menuItem(HMENU m, int id, const wchar_t *name) {
    AppendMenuW(m, MF_STRING, id, name);
}
void refreshRecentProjectsMenu() {
    if (!recentProjectsMenu) return;
    while (GetMenuItemCount(recentProjectsMenu) > 0)
        DeleteMenu(recentProjectsMenu, 0, MF_BYPOSITION);
    const auto projects = state.value("recentProjects", Json::array());
    int added = 0;
    if (projects.is_array()) {
        for (const auto &project : projects) {
            if (added >= RecentProjectLimit || !project.is_object()) break;
            const auto path = project.value("path", std::string{});
            if (path.empty()) continue;
            auto name = project.value("name", std::string{});
            if (name.empty()) {
                const auto separator = path.find_last_of("/\\");
                name = separator == std::string::npos ? path : path.substr(separator + 1);
            }
            if (project.value("directory", false)) name += " (폴더)";
            const auto label = wide(name);
            menuItem(recentProjectsMenu, RecentProjectFirst + added, label.c_str());
            ++added;
        }
    }
    if (added == 0)
        AppendMenuW(recentProjectsMenu, MF_STRING | MF_GRAYED, 0, L"최근 항목 없음");
    if (menu) DrawMenuBar(mainWindow);
}
void makeMenu() {
    menu = CreateMenu();
    auto file = CreatePopupMenu(), templates = CreatePopupMenu(), ed = CreatePopupMenu(),
         add = CreatePopupMenu(), game = CreatePopupMenu(), window = CreatePopupMenu(), help = CreatePopupMenu();
    menuItem(templates, NewGrove, L"솔바람 섬");
    menuItem(templates, NewDusk, L"황혼");
    menuItem(templates, NewFrost, L"서리 등대");
    menuItem(templates, NewPhysics, L"물리 놀이터");
    AppendMenuW(file, MF_POPUP, (UINT_PTR)templates, L"새 게임 프로젝트");
    menuItem(file, ProjectRename, L"게임 이름 변경…");
    menuItem(file, levelui::Manager, L"레벨 관리…");
    menuItem(file, Open, L"프로젝트 열기…\tCtrl+O");
    recentProjectsMenu = CreatePopupMenu();
    AppendMenuW(file, MF_POPUP, (UINT_PTR)recentProjectsMenu, L"최근 프로젝트");
    menuItem(file, Save, L"프로젝트 저장\tCtrl+S");
    menuItem(file, SaveAs, L"다른 이름으로 저장…");
    menuItem(file, DuplicateProject, L"프로젝트 복제…");
    menuItem(file, ArchiveProject, L"프로젝트 보관 파일 만들기…");
    menuItem(file, OpenProjectFolder, L"프로젝트 폴더 열기…");
    menuItem(file, SaveProjectFolder, L"프로젝트 폴더로 저장…");
    menuItem(file, releaseui::Open, L"게임 배포 설정…");
    menuItem(file, saveui::Open, L"세이브게임 설정…");
    menuItem(file, slotui::Open, L"세이브 슬롯…");
    menuItem(file, generationui::Open, L"프로젝트 복구 지점…");
    auto nativeExport = CreatePopupMenu();
    menuItem(nativeExport, ExportMac, L"macOS Universal 앱 (.zip)…");
    menuItem(nativeExport, ExportWin64, L"Windows x64 게임 (.exe)…");
    menuItem(nativeExport, ExportWinARM, L"Windows ARM64 게임 (.exe)…");
    AppendMenuW(file, MF_POPUP, (UINT_PTR)nativeExport, L"네이티브 게임 내보내기");
    menuItem(file, ExportHTML, L"브라우저용 HTML 내보내기…");
    menuItem(file, LibraryImport, L"프로젝트 에셋 가져오기…");
    AppendMenuW(file, MF_SEPARATOR, 0, nullptr);
    menuItem(file, Quit, L"종료");
    refreshRecentProjectsMenu();
    menuItem(ed, Undo, L"실행 취소\tCtrl+Z");
    menuItem(ed, Redo, L"다시 실행\tCtrl+Y");
    menuItem(ed, Project, L"장면 설정…");
    menuItem(ed, Transform, L"선택한 액터 변환…");
    menuItem(ed, prefabui::Manage, L"프로젝트 프리팹…");
    menuItem(ed, gameui::Open, L"게임 UI 디자이너…");
    menuItem(ed, ProjectComponentTypes, L"사용자 컴포넌트 정의…");
    menuItem(ed, prefabui::Capture, L"선택 계층을 프리팹으로 저장…");
    menuItem(ed, prefabui::Inspect, L"선택 프리팹의 입력·재정의…");
    menuItem(ed, Components, L"선택한 엔티티 컴포넌트…");
    menuItem(ed, GameLogic, L"게임 행동…");
    menuItem(ed, RuntimeVariables, L"실행 변수 · 실행 진단…");
    menuItem(ed, ConvertPlayer, L"선택 액터를 일반 엔티티로 변환");
    menuItem(ed, Settings, L"AI 및 그래픽 설정…");
    menuItem(ed, Import, L"선택한 오브젝트에 OBJ 가져오기…");
    for (size_t i = 0; i < kinds.size(); i++)
        menuItem(add, AddFirst + i, kindNames[i].c_str());
    menuItem(game, Play, L"플레이 / 다시 시작\tF5");
    menuItem(game, Stop, L"편집으로 돌아가기\tEsc");
    menuItem(window, ResetWorkspaceLayout, L"패널 배치 초기화");
    AppendMenuW(menu, MF_POPUP, (UINT_PTR)file, L"파일(&F)");
    AppendMenuW(menu, MF_POPUP, (UINT_PTR)ed, L"편집(&E)");
    AppendMenuW(menu, MF_POPUP, (UINT_PTR)add, L"오브젝트 추가(&A)");
    AppendMenuW(menu, MF_POPUP, (UINT_PTR)game, L"플레이(&P)");
    AppendMenuW(menu, MF_POPUP, (UINT_PTR)window, L"창(&W)");
    menuItem(help, Help, L"사용 설명서");
    menuItem(help, Licenses, L"오픈소스 라이선스");
    AppendMenuW(menu, MF_POPUP, (UINT_PTR)help, L"도움말(&H)");
    filePopup = file;
    editPopup = ed;
    addPopup = add;
    helpPopup = help;
}
LRESULT CALLBACK promptProc(HWND w, UINT msg, WPARAM wp, LPARAM lp, UINT_PTR subclass, DWORD_PTR) {
    if (msg == WM_NCDESTROY)
        RemoveWindowSubclass(w, promptProc, subclass);
    auto result = DefSubclassProc(w, msg, wp, lp);
    if (msg == WM_PAINT && GetWindowTextLengthW(w) == 0 && GetFocus() != w && IsWindowEnabled(w)) {
        HDC dc = GetDC(w);
        auto old = SelectObject(dc, font);
        RECT r;
        GetClientRect(w, &r);
        r.left += px(8);
        r.right -= px(7);
        r.top += px(5);
        SetBkMode(dc, TRANSPARENT);
        SetTextColor(dc, chrome::muted);
        DrawTextW(dc, L"장면에서 만들거나 바꾸고 싶은 것을 설명하세요…", -1, &r,
                  DT_SINGLELINE | DT_END_ELLIPSIS | DT_NOPREFIX);
        SelectObject(dc, old);
        ReleaseDC(w, dc);
    }
    if (msg == WM_KILLFOCUS || msg == WM_SETFOCUS)
        InvalidateRect(w, nullptr, TRUE);
    return result;
}
void createUI() {
    makeMenu();
    brand = panelLabel(L"VIBEREAL  STUDIO", Surface::Workspace, chrome::text, true);
    navFile = command(L"파일", FileMenu, Button::Tab);
    navEdit = command(L"편집", EditMenu, Button::Tab);
    navHelp = command(L"도움말", HelpMenu, Button::Tab);
    caption = panelLabel(L"", Surface::Workspace, chrome::muted);
    sceneFile = command(L"저장", Save, Button::Tool, Icon::Save);
    addMenu = command(L"추가", AddMenu, Button::Tool, Icon::Add);
    doUndo = command(L"실행 취소", Undo, Button::Tool, Icon::Undo);
    doRedo = command(L"다시 실행", Redo, Button::Tool, Icon::Redo);
    playButton = command(L"플레이", Play, Button::Play, Icon::Play);
    stopButton = command(L"중지", Stop, Button::Stop, Icon::Stop);
    preferences = command(L"설정", Settings, Button::Tool, Icon::Settings);
    levelSwitcher = command(L"레벨",levelui::Switcher,Button::Popup,Icon::Layers);
    levelTab = command(L"레벨 관리",levelui::Manager,Button::Tab,Icon::Layers);
    levels.create(mainWindow,font,dpi);
    EnableWindow(stopButton, FALSE);
    sceneTab = panelLabel(L"레벨 뷰포트", Surface::Panel, chrome::text, true);
    viewKind = command(L"원근", Projection, Button::Popup);
    viewStyle = command(L"솔리드", Shading, Button::Popup);
    viewReset = command(L"시점 초기화", ResetView, Button::Tool);
    outlinerTitle = panelLabel(L"월드 아웃라이너", Surface::Panel, chrome::text, true);
    countLabel = panelLabel(L"", Surface::Panel, chrome::muted);
    searchActors = widget(mainWindow, L"EDIT", L"", WS_TABSTOP | ES_AUTOHSCROLL | WS_BORDER, SearchActors);
    chrome::decorateEdit(searchActors, dpi);
    SendMessageW(searchActors, EM_SETCUEBANNER, TRUE, (LPARAM)L"이름 또는 유형 검색");
    SendMessageW(searchActors, EM_SETLIMITTEXT, 128, 0);
    list = widget(mainWindow, WC_TREEVIEWW, L"",
                  WS_BORDER | WS_TABSTOP | WS_VSCROLL | TVS_HASLINES | TVS_HASBUTTONS | TVS_LINESATROOT |
                      TVS_SHOWSELALWAYS,
                  Selection);
    TreeView_SetBkColor(list, chrome::panel);
    TreeView_SetTextColor(list, chrome::text);
    TreeView_SetIndent(list, px(16));
    searchEmpty = panelLabel(L"일치하는 액터가 없습니다.", Surface::Panel, chrome::muted);
    view = widget(mainWindow, ViewClass, L"레벨 뷰포트", WS_CLIPSIBLINGS | WS_CLIPCHILDREN | WS_TABSTOP);
    rightSplitter = CreateWindowExW(0, SplitterClass, L"뷰포트와 패널 크기 조정", WS_CHILD | WS_VISIBLE | WS_TABSTOP,
                                    0, 0, 1, 1, mainWindow,
                                    nullptr, instance, (LPVOID)(INT_PTR)WorkspaceSplitter::Right);
    inspectorSplitter = CreateWindowExW(0, SplitterClass, L"아웃라이너와 디테일 크기 조정",
                                        WS_CHILD | WS_VISIBLE | WS_TABSTOP, 0, 0, 1, 1, mainWindow,
                                        nullptr, instance, (LPVOID)(INT_PTR)WorkspaceSplitter::Inspector);
    dockSplitter = CreateWindowExW(0, SplitterClass, L"아래 패널 크기 조정", WS_CHILD | WS_VISIBLE | WS_TABSTOP,
                                   0, 0, 1, 1, mainWindow,
                                   nullptr, instance, (LPVOID)(INT_PTR)WorkspaceSplitter::Dock);
    detailsTab = panelLabel(L"디테일", Surface::Panel, chrome::text, true);
    inspectorTitle = panelLabel(L"월드 설정", Surface::Panel, chrome::text, true);
    detailsSection = panelLabel(L"트랜스폼", Surface::Panel, chrome::accent);
    shapeSection = panelLabel(L"액터 속성", Surface::Panel, chrome::muted);
    prefabActorButton=command(L"프리팹 저장…",prefabui::Selected,Button::Choice);
    for (auto title : {L"테마", L"게임 규칙", L"수집 목표", L"이동 속도", L"중력"}) {
        worldLabels.push_back(panelLabel(title, Surface::Panel, chrome::muted));
        worldValues.push_back(panelLabel(L"", Surface::Panel, chrome::text));
    }
    worldButton = command(L"월드 설정 편집…", SceneSettings, Button::Choice, Icon::Details);
    behaviorButton = command(L"게임 행동…", GameLogic, Button::Choice, Icon::Details);
    for (auto title : {L"이름", L"X", L"Y", L"Z", L"배율", L"색상"}) {
        inspectorLabels.push_back(panelLabel(title, Surface::Panel, chrome::muted));
        inspectorEdits.push_back(edit(mainWindow, L""));
    }
    chrome::styleText(inspectorLabels[1], Surface::Panel, RGB(229, 136, 132));
    chrome::styleText(inspectorLabels[2], Surface::Panel, RGB(128, 199, 151));
    chrome::styleText(inspectorLabels[3], Surface::Panel, RGB(127, 173, 235));
    SendMessageW(inspectorEdits.back(), EM_SETCUEBANNER, FALSE, (LPARAM)L"#RRGGBB");
    for (const auto &it : std::vector<std::pair<int, const wchar_t *>>{{Apply, L"속성 적용"},
                                                                       {Body, L"물리 설정"},
                                                                       {Transform, L"변환…"},
                                                                       {Import, L"OBJ 교체"},
                                                                       {ResetModel, L"모델 복원"},
                                                                       {Remove, L"삭제"}})
        inspectorActions.push_back(
            command(it.second, it.first, it.first == Apply ? Button::Apply : Button::Choice));
    promptLabel = panelLabel(L"바이브 콘솔", Surface::Panel, chrome::text, true);
    example = command(L"예시  ·  나무 추가", Example, Button::Choice);
    modeLabel = panelLabel(L"Ctrl + Enter   적용", Surface::Panel, chrome::muted);
    prompt = widget(mainWindow, L"EDIT", L"",
                    ES_MULTILINE | ES_WANTRETURN | ES_AUTOVSCROLL | WS_BORDER | WS_TABSTOP);
    chrome::decorateEdit(prompt, dpi);
    SendMessageW(prompt, EM_SETLIMITTEXT, 4000, 0);
    SetWindowSubclass(prompt, promptProc, 2, 0);
    sendButton = command(L"적용", Plan, Button::Apply, Icon::Console);
    builtinSourceTab = command(L"기본 액터", BuiltinSource, Button::Tab);
    projectSourceTab = command(L"프로젝트 에셋", ProjectSource, Button::Tab, Icon::Drawer);
    prefabSourceTab = command(L"프리팹", prefabui::Source, Button::Tab, Icon::Drawer);
    prefabs.create(mainWindow,instance,font);
    gameUIButton = command(L"게임 UI…", gameui::Open, Button::Choice, Icon::Layers);
    importAsset = command(L"에셋 가져오기", LibraryImport, Button::Choice, Icon::Add);
    library.search = widget(mainWindow, L"EDIT", L"", WS_TABSTOP | ES_AUTOHSCROLL | WS_BORDER, LibrarySearch);
    chrome::decorateEdit(library.search, dpi);
    SendMessageW(library.search, EM_SETCUEBANNER, TRUE, (LPARAM)L"이름·태그·폴더 검색");
    SendMessageW(library.search, EM_SETLIMITTEXT, 128, 0);
    library.list = widget(mainWindow, L"LISTBOX", L"", WS_TABSTOP | LBS_NOTIFY | LBS_NOINTEGRALHEIGHT | WS_VSCROLL | WS_BORDER, LibraryList);
    library.preview = widget(mainWindow, L"STATIC", L"", SS_OWNERDRAW, LibraryPreview);
    library.title = widget(mainWindow, L"STATIC", L"", SS_NOPREFIX | SS_CENTERIMAGE | SS_ENDELLIPSIS);
    SendMessageW(library.title, WM_SETFONT, (WPARAM)heading, FALSE);
    SetPropW(library.title, L"Vibereal.HeadingFont", (HANDLE)1);
    library.summary = command(L"", LibraryBaseColor, Button::Choice);
    library.rename = command(L"이름 변경", LibraryRename, Button::Choice);
    library.tags = command(L"메타데이터…", LibraryTags, Button::Choice);
    library.replace = command(L"모델 다시 연결…", LibraryReimport, Button::Choice);
    library.source = command(L"OBJ 원본 편집…", LibrarySourceEdit, Button::Choice);
    library.usageDetails = command(L"사용처 보기…", LibraryUsage, Button::Choice);
    library.deduplicate = command(L"중복 통합", LibraryDeduplicate, Button::Choice);
    library.replaceReferences = command(L"참조 대체 후 삭제", LibraryReplaceReferences, Button::Choice);
    library.folder = command(L"프로젝트 폴더 이동…", LibraryFolder, Button::Choice);
    library.audioPlay = command(L"미리 듣기", LibraryAudioPlay, Button::Choice);
    library.remove = command(L"삭제", LibraryRemove, Button::Choice);
    library.empty = panelLabel(L"PNG, PCM WAV 또는 OBJ, glTF, GLB 에셋을 가져와 프로젝트에 추가하세요.", Surface::Panel, chrome::muted);
    addAsset = command(L"레벨에 추가", AddAsset, Button::Apply, Icon::Add);
    for (size_t i = 0; i < kinds.size(); i++)
        assetButtons.push_back(
            command(kindNames[i].c_str(), AssetFirst + int(i), Button::Asset, actorIcons[i]));
    chrome::setActive(assetButtons[0], true);
    drawerTab = command(L"콘텐츠 드로어", DrawerTab, Button::Tab, Icon::Drawer);
    consoleTab = command(L"바이브 콘솔", ConsoleTab, Button::Tab, Icon::Console);
    status = panelLabel(L"엔진을 연결하고 있습니다.", Surface::Strip, chrome::muted);
    driverLabel = panelLabel(L"", Surface::Strip, chrome::muted);
    inspector();
    layout();
    viewport = std::make_unique<Viewport>(view);
    viewport->runtimeUISender([](Json packet){channel.send(std::move(packet));});
    viewport->runtimeUIDisplayed([](const Json &frame){if(!isPlaying||connectionFailed||closeRequested)return;acknowledgeSavegameFrameIfNeeded(frame);gameFrame=frame;frameStatus(frame);});
    updateBackend(requested);
}
void popup(HWND anchor, HMENU choices) {
    RECT r;
    GetWindowRect(anchor, &r);
    SetFocus(anchor);
    TrackPopupMenu(choices, TPM_LEFTALIGN | TPM_TOPALIGN, r.left, r.bottom, 0, mainWindow, nullptr);
}
void viewMenu(HWND anchor, bool projection) {
    HMENU m = CreatePopupMenu();
    if (projection) {
        for (int i = 0; i < 4; i++) {
            AppendMenuW(m, MF_STRING | ((i == projectionIndex) ? MF_CHECKED : 0), ProjFirst + i,
                        viewNames[i]);
        }
    } else {
        AppendMenuW(m, MF_STRING | (!isWireframe ? MF_CHECKED : 0), SolidMode, L"솔리드");
        AppendMenuW(m, MF_STRING | (isWireframe ? MF_CHECKED : 0), WireMode, L"와이어프레임");
    }
    popup(anchor, m);
    DestroyMenu(m);
}
void focusViewport() {
    if (isPlaying || !viewport)
        return;
    if (object())
        viewport->focus(selected);
    else
        viewport->resetCamera();
    SetFocus(view);
    InvalidateRect(view, nullptr, FALSE);
}
void handleCommand(int id, int notification) {
    if (closeRequested) return;
    if (id == connectionui::Close) { PostMessageW(mainWindow,WM_CLOSE,0,0); return; }
    if (connectionFailed && id != Quit && id != FormCancel) { notice(connectionError); return; }
    if (id >= RecentProjectFirst && id < RecentProjectFirst + RecentProjectLimit) {
        if (isPlaying) return;
        const auto projects = state.value("recentProjects", Json::array());
        if (!projects.is_array()) return;
        int itemIndex = 0;
        for (const auto &project : projects) {
            if (!project.is_object()) continue;
            const auto path = project.value("path", std::string{});
            if (path.empty()) continue;
            if (itemIndex++ != id - RecentProjectFirst) continue;
            channel.send({{"type", project.value("directory", false) ? "openDirectory" : "open"}, {"path", path}});
            return;
        }
        return;
    }
    if (id >= AssetFirst && id < AssetFirst + int(kinds.size())) {
        assetIndex = id - AssetFirst;
        for (size_t i = 0; i < assetButtons.size(); i++)
            chrome::setActive(assetButtons[i], int(i) == assetIndex);
        return;
    }
    if (id >= ProjFirst && id < ProjFirst + 4 && !isPlaying) {
        projectionIndex = id - ProjFirst;
        viewport->setProjectionMode(projections[projectionIndex]);
        SetWindowTextW(viewKind, viewNames[projectionIndex]);
        SetFocus(view);
        InvalidateRect(view, nullptr, FALSE);
        return;
    }
    if (id >= NewGrove && id <= NewPhysics) {
        static const char *names[] = {"grove", "dusk", "frost", "physics"};
        channel.send({{"type", "new"}, {"template", names[id - NewGrove]}});
        return;
    }
    if (id >= AddFirst && id < AddFirst + static_cast<int>(kinds.size())) {
        channel.send({{"type", "add"}, {"kind", kinds[id - AddFirst]}});
        return;
    }
    switch (id) {
    case levelui::Switcher:
        if (!isPlaying) {
            int action=0;
            auto target=levels.menu(levelSwitcher,state,action);
            if (!target.empty() && target!=state.value("activeLevelId",""))
                channel.send({{"type","levelSelect"},{"levelId",target}});
            else if (action==levelui::Manager || action==levelui::PlayGame)
                handleCommand(action,0);
        }
        break;
    case levelui::Manager:
        if (!isPlaying) toggleDock(Dock::Levels);
        break;
    case levelui::List:
        if (!isPlaying && notification==LBN_SELCHANGE) {
            auto id=levels.choice(state);
            if (!id.empty() && id!=state.value("activeLevelId",""))
                channel.send({{"type","levelSelect"},{"levelId",id}});
        }
        break;
    case levelui::Create:
        showForm(Form::LevelCreate); break;
    case ProjectRename:
        showForm(Form::ProjectName); break;
    case levelui::Rename:
        showForm(Form::LevelName); break;
    case levelui::SetStart:
    case levelui::Duplicate:
    case levelui::Delete: {
        if (isPlaying) break;
        auto target=levels.choice(state);
        if (target.empty()) break;
        const char *op=id==levelui::SetStart ? "levelStart" : id==levelui::Delete ? "levelDelete" : "levelDuplicate";
        if (id==levelui::Delete) {
            auto question = L"‘" + levelui::title(state,target) + L"’ 레벨을 게임에서 삭제할까요? 이 레벨로 향하는 포탈 연결도 해제됩니다.";
            if (MessageBoxW(mainWindow,question.c_str(),L"레벨 삭제",MB_ICONQUESTION|MB_YESNO|MB_DEFBUTTON2)!=IDYES) break;
        }
        channel.send({{"type",op},{"levelId",target}});
        break;
    }
    case levelui::PlayGame:
        if (!isPlaying) tx("playGame");
        break;
    case BuiltinSource:
    case ProjectSource:
        projectSource = id == ProjectSource; prefabSource=false;
        layout();
        break;
    case LibrarySearch:
        if (notification == EN_CHANGE) {
            library.refresh(scene);
            layout();
        }
        break;
    case LibraryList:
        if (notification == LBN_SELCHANGE || notification == LBN_DBLCLK) {
            library.selectRow(scene);
            layout();
            if (notification == LBN_DBLCLK) handleCommand(AddAsset, 0);
        }
        break;
    case LibraryImport:
        if (!isPlaying) chooseFile("assetImport");
        break;
    case LibraryReimport:
        if (!isPlaying) chooseFile("assetReimport");
        break;
    case LibraryAudioPlay:
        if (!isPlaying) {
            const bool stoppingAudio = library.audioPlaying && library.audioAssetID == library.selectedID;
            KillTimer(mainWindow, AudioPreviewTimer);
            library.playAudioPreview(scene);
            if (!stoppingAudio && !library.audioPlaying) notice(L"PCM WAV 미리듣기를 시작하지 못했습니다.");
            if (library.audioPlaying && library.audioDurationMS)
                SetTimer(mainWindow, AudioPreviewTimer, library.audioDurationMS + 100, nullptr);
            layout();
        }
        break;
    case LibrarySourceEdit:
        if (!isPlaying && hasAssetSource(library.selectedID)) {
            channel.send({{"type", "assetSourceGet"}, {"assetId", library.selectedID},
                          {"baseProjectRevision", state.value("projectRevision", std::string{})}});
            notice(L"OBJ 원본을 여는 중입니다.");
        }
        break;
    case LibraryUsage:
        if (!isPlaying && AssetLibrary::find(scene, library.selectedID))
            channel.send({{"type", "assetUsageGet"}, {"assetId", library.selectedID}});
        break;
    case LibraryDeduplicate:
        if (!isPlaying && library.duplicateCount > 0 && AssetLibrary::find(scene, library.selectedID)) {
            const auto selectedAssetID = library.selectedID;
            const auto duplicateCount = library.duplicateCount;
            const auto revision = state.value("projectRevision", std::string{});
            auto question = L"선택한 에셋 ID를 유지하고 같은 내용의 다른 에셋 " +
                            std::to_wstring(duplicateCount) + L"개를 통합할까요?\n\n" +
                            L"모든 레벨·프리팹·재질 참조와 OBJ 원본을 함께 갱신합니다. 한 번 실행 취소할 수 있습니다.";
            if (MessageBoxW(mainWindow, question.c_str(), L"중복 에셋 통합", MB_ICONQUESTION | MB_YESNO | MB_DEFBUTTON2) == IDYES)
                channel.send({{"type", "assetDeduplicate"}, {"assetId", selectedAssetID},
                              {"baseProjectRevision", revision}});
        }
        break;
    case LibraryReplaceReferences:
        if (!isPlaying && library.replacementCount > 0) {
            const auto selectedAssetID = library.selectedID;
            const auto *selectedAsset = AssetLibrary::find(scene, selectedAssetID);
            if (!selectedAsset) break;
            const auto selectedName = selectedAsset->value("name", std::string{});
            const auto selectedKind = AssetLibrary::normalizedKind(*selectedAsset);
            const auto revision = state.value("projectRevision", std::string{});
            HMENU choices = CreatePopupMenu();
            if (!choices) break;
            std::vector<std::pair<std::string, std::string>> replacements;
            if (scene.contains("assets")) for (const auto &candidate : scene.at("assets")) {
                const auto id = candidate.value("id", std::string{});
                if (id.empty() || id == selectedAssetID || AssetLibrary::normalizedKind(candidate) != selectedKind)
                    continue;
                const auto name = candidate.value("name", std::string{});
                const UINT item = ReplaceAssetFirst + UINT(replacements.size());
                replacements.emplace_back(id, name);
                const auto label = wide(name);
                AppendMenuW(choices, MF_STRING, item, label.c_str());
            }
            if (replacements.empty()) {
                DestroyMenu(choices);
                break;
            }
            RECT button{};
            GetWindowRect(library.replaceReferences, &button);
            const UINT selectedItem = TrackPopupMenu(choices, TPM_RETURNCMD | TPM_LEFTALIGN | TPM_TOPALIGN,
                                                     button.left, button.bottom, 0, mainWindow, nullptr);
            DestroyMenu(choices);
            if (selectedItem < ReplaceAssetFirst || size_t(selectedItem - ReplaceAssetFirst) >= replacements.size())
                break;
            const auto replacement = replacements[selectedItem - ReplaceAssetFirst];
            const auto question = L"‘" + wide(selectedName) + L"’의 모든 참조를 ‘" + wide(replacement.second) +
                L"’로 바꾸고 원본을 삭제할까요?\n\n레벨·프리팹·메시 기본색 참조를 함께 갱신하고 한 번에 실행 취소할 수 있습니다.";
            if (MessageBoxW(mainWindow, question.c_str(), L"프로젝트 에셋 대체", MB_ICONQUESTION | MB_YESNO | MB_DEFBUTTON2) == IDYES)
                channel.send({{"type", "assetReplaceAndDelete"}, {"assetId", selectedAssetID},
                              {"replacementAssetId", replacement.first}, {"baseProjectRevision", revision}});
        }
        break;
    case LibraryFolder:
        if (!isPlaying && AssetLibrary::find(scene, library.selectedID))
            showForm(Form::AssetFolder);
        break;
    case LibraryTags:
        if (!isPlaying && AssetLibrary::find(scene, library.selectedID))
            showForm(Form::AssetMetadata);
        break;
    case LibraryBaseColor: {
        if (isPlaying || !library.baseColorEligible) break;
        const Json *mesh = AssetLibrary::find(scene,library.selectedID);
        if (!mesh) break;
        HMENU choices = CreatePopupMenu();
        if (!choices) break;
        std::vector<std::string> imageIDs{std::string{}};
        const auto current = mesh->value("baseColorImageId",std::string{});
        AppendMenuW(choices,MF_STRING | (current.empty()?MF_CHECKED:0),BaseColorFirst,L"기본색 연결 해제");
        if (scene.contains("assets")) for (const auto &candidate : scene.at("assets")) {
            if (candidate.value("kind",std::string{})!="image") continue;
            const int itemID=BaseColorFirst+int(imageIDs.size());
            imageIDs.push_back(candidate.at("id").get<std::string>());
            const auto label=wide(candidate.at("name").get<std::string>());
            AppendMenuW(choices,MF_STRING | (current==imageIDs.back()?MF_CHECKED:0),itemID,label.c_str());
        }
        POINT point{};GetCursorPos(&point);
        const UINT selectedItem=TrackPopupMenu(choices,TPM_RETURNCMD|TPM_LEFTALIGN|TPM_TOPALIGN,point.x,point.y,0,mainWindow,nullptr);
        DestroyMenu(choices);
        if(selectedItem>=BaseColorFirst && size_t(selectedItem-BaseColorFirst)<imageIDs.size()) {
            const auto imageID=imageIDs[selectedItem-BaseColorFirst];
            if(imageID!=current)channel.send({{"type","assetBaseColorSet"},{"assetId",library.selectedID},
                                               {"baseColorImageId",imageID}});
        }
        break;
    }
    case LibraryRename:
        showForm(Form::AssetName);
        break;
    case LibraryRemove:
        if (!isPlaying) {
            auto assetID = library.selectedID;
            const Json *asset = AssetLibrary::find(scene, assetID);
            if (!asset) break;
            auto question = L"‘" + wide(asset->at("name").get<std::string>()) + L"’ 에셋을 프로젝트에서 삭제할까요?\n\n이미 배치한 액터와 모델은 레벨에 그대로 남습니다.";
            if (MessageBoxW(mainWindow, question.c_str(), L"프로젝트 에셋 삭제", MB_YESNO | MB_ICONQUESTION | MB_DEFBUTTON2) == IDYES)
                channel.send({{"type","assetDelete"},{"assetId",assetID}});
        }
        break;
    case SearchActors:
        if (notification == EN_CHANGE)
            refreshIndex();
        break;
    case ConsoleTab:
        toggleDock(Dock::Console);
        break;
    case DrawerTab:
        toggleDock(Dock::Content);
        break;
    case FileMenu:
        popup(navFile, filePopup);
        break;
    case EditMenu:
        popup(navEdit, editPopup);
        break;
    case HelpMenu:
        popup(navHelp, helpPopup);
        break;
    case AddMenu:
        if (!isPlaying)
            popup(addMenu, addPopup);
        break;
    case AddAsset:
        if (!isPlaying) {
            if (!projectSource) handleCommand(AddFirst + assetIndex, 0);
            else if (!library.selectedID.empty() && library.placeable) {
                placedAsset = library.selectedID;
                channel.send({{"type", "assetPlace"}, {"assetId", library.selectedID}});
            }
        }
        break;
    case Projection:
        if (!isPlaying)
            viewMenu(viewKind, true);
        break;
    case Shading:
        if (!isPlaying)
            viewMenu(viewStyle, false);
        break;
    case SolidMode:
    case WireMode:
        if (!isPlaying) {
            isWireframe = id == WireMode;
            viewport->setWireframeEnabled(isWireframe);
            SetWindowTextW(viewStyle, isWireframe ? L"와이어프레임" : L"솔리드");
            SetFocus(view);
            InvalidateRect(view, nullptr, FALSE);
        }
        break;
    case ResetView:
        if (!isPlaying) {
            viewport->resetCamera();
            SetFocus(view);
            InvalidateRect(view, nullptr, FALSE);
        }
        break;
    case ResetWorkspaceLayout:
        resetWorkspaceLayout();
        break;
    case Example:
        if (!isPlaying) {
            SetWindowTextW(prompt, L"플레이어 주변에 나무 세 그루를 추가해 줘");
            SetFocus(prompt);
            SendMessageW(prompt, EM_SETSEL, -1, -1);
        }
        break;
    case SceneSettings:
        showForm(Form::Project);
        break;
    case Open:
        chooseFile("open");
        break;
    case Save:
        if (state.value("projectFilePath", std::string{}).empty() && state.value("projectFolderPath", std::string{}).empty()) chooseFile("save");
        else channel.send({{"type", "save"}});
        break;
    case SaveAs:
        chooseFile("save");
        break;
    case DuplicateProject:
        chooseFile("duplicateProject");
        break;
    case ArchiveProject:
        chooseFile("archiveProject");
        break;
    case OpenProjectFolder:
        chooseProjectFolder(false);
        break;
    case SaveProjectFolder:
        chooseProjectFolder(true);
        break;
    case releaseui::Open:
        if (!isPlaying && !form && !connectionFailed) {
            try { releaseui::open(mainWindow, instance, font, dpi, state, [](Json request) { channel.send(std::move(request)); }); }
            catch (const std::exception &error) { notice(wide(error.what())); }
        }
        break;
    case saveui::Open:
        if (!isPlaying && !form && !connectionFailed) {
            try { saveui::open(mainWindow, instance, font, dpi, state, [](Json request) { channel.send(std::move(request)); }); }
            catch (const std::exception &error) { notice(wide(error.what())); }
        }
        break;
    case slotui::Open:
        if (!form && !connectionFailed && slotui::available(state)) {
            try { slotui::open(mainWindow, instance, font, dpi, state, [](Json request) { channel.send(std::move(request)); }); }
            catch (const std::exception &error) { notice(wide(error.what())); }
        }
        break;
    case generationui::Open:
        if (!isPlaying && !form && !connectionFailed && generationui::available(state)) {
            try { generationui::open(mainWindow, instance, font, dpi, state, [](Json request) { channel.send(std::move(request)); }); }
            catch (const std::exception &error) { notice(wide(error.what())); }
        }
        break;
    case Export:
    case ExportWin64:
        exportNative("windows-amd64");
        break;
    case ExportMac:
        exportNative("macos-universal");
        break;
    case ExportWinARM:
        exportNative("windows-arm64");
        break;
    case ExportHTML:
        chooseFile("export");
        break;
    case Import:
        chooseFile("obj");
        break;
    case Quit:
        PostMessageW(mainWindow, WM_CLOSE, 0, 0);
        break;
    case Undo:
        tx("undo");
        break;
    case Redo:
        tx("redo");
        break;
    case Help:
        tx("help");
        break;
    case Licenses:
        tx("licenses");
        break;
    case Settings:
        showForm(Form::Settings);
        break;
    case Project:
        showForm(Form::Project);
        break;
    case Body:
        if (object() && object()->value("type","") == "entity") {
            if (!isPlaying) behaviorui::components(mainWindow,instance,font,dpi,state,selected,[](Json packet){ channel.send(std::move(packet)); });
            break;
        }
        showForm(object() && object()->value("type","")=="gate" ? Form::Portal : Form::Body);
        break;
    case gameui::Open:
        if (!isPlaying && !connectionFailed) {
            try { gameui::open(mainWindow, instance, font, dpi, state, [](Json request) { channel.send(std::move(request)); }); }
            catch (const std::exception &e) { notice(wide(e.what())); }
        }
        return;
    case prefabui::Selected:
        if(!isPlaying)handleCommand(prefabui::owner(state,selected).empty()?prefabui::Capture:prefabui::Inspect,0);return;
    case prefabui::Source:
        projectSource=false;prefabSource=true;dock=Dock::Content;prefabs.refresh(state);layout();return;
    case prefabui::List:
        prefabs.selection(state);
        if(notification!=LBN_DBLCLK)return;
        [[fallthrough]];
    case prefabui::Manage:
        if(!isPlaying)prefabui::library(mainWindow,instance,font,dpi,state,selected,[](Json request){channel.send(std::move(request));},prefabs.selected);return;
    case prefabui::Capture:
        if(!isPlaying)prefabui::capture(mainWindow,instance,font,dpi,state,selected,[](Json request){channel.send(std::move(request));});return;
    case prefabui::Inspect:
        if(!isPlaying)prefabui::inspect(mainWindow,instance,font,dpi,state,selected,[](Json request){channel.send(std::move(request));});return;
    case prefabui::Place:
        if(!isPlaying)prefabui::place(mainWindow,instance,font,dpi,state,prefabs.selected,[](Json request){channel.send(std::move(request));});return;
    case Components:
        if (!isPlaying) behaviorui::components(mainWindow,instance,font,dpi,state,selected,[](Json packet){ channel.send(std::move(packet)); });
        break;
    case GameLogic:
        if (!isPlaying) behaviorui::logic(mainWindow,instance,font,dpi,state,[](Json packet){ channel.send(std::move(packet)); });
        break;
    case ProjectComponentTypes:
        if (!isPlaying && !connectionFailed) behaviorui::componentTypes(mainWindow,instance,font,dpi,state,[](Json packet){ channel.send(std::move(packet)); });
        break;
    case RuntimeVariables:
        behaviorui::runtime(mainWindow,instance,font,dpi,[](Json packet){channel.send(std::move(packet));});
        break;
    case ConvertPlayer:
        if (!isPlaying) sendSelection("convertActor");
        break;
    case Transform:
        showForm(Form::Transform);
        break;
    case Play: {
        const auto issue = gameuisupport::actionIssue(state, "play");
        if (!issue.empty()) { notice(wide(issue)); break; }
        keys.clear();
        jumpCount = 0;
        interactionCount = 0;
        tx("play");
        SetFocus(view);
        break;
    }
    case Stop:
        tx("stop");
        break;
    case Focus:
        focusViewport();
        break;
    case Apply:
        applyObject();
        break;
    case Remove:
        if (!selected.empty())
            sendSelection("delete");
        break;
    case ResetModel:
        if (object() && !isPlaying) sendSelection("resetModel");
        break;
    case Selection:
        break;
    case Plan: {
        auto text = utf8(contents(prompt));
        if (!text.empty()) {
            const bool preview = state.value("settings", Json::object()).value("provider", std::string("local")) != "local";
            channel.send({{"type", "plan"}, {"prompt", text}, {"selection", selected}, {"preview", preview}});
            notice(L"제작 지시를 처리하고 있습니다.");
        }
    } break;
    }
}
std::string code(WPARAM key) {
    switch (key) {
    case 'W':
        return "KeyW";
    case 'A':
        return "KeyA";
    case 'S':
        return "KeyS";
    case 'D':
        return "KeyD";
    case 'E':
        return "KeyE";
    case VK_UP:
        return "ArrowUp";
    case VK_DOWN:
        return "ArrowDown";
    case VK_LEFT:
        return "ArrowLeft";
    case VK_RIGHT:
        return "ArrowRight";
    default:
        return "";
    }
}
LRESULT CALLBACK viewProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_TIMER:
        if((wp==Viewport::RuntimePollTimer||wp==Viewport::RuntimeUIPollTimer)&&viewport){viewport->pollRuntime();if(isPlaying&&(lastUIBlocked!=viewport->runtimeUIBlocked()||lastUISuspended!=viewport->runtimeUISuspended()))releaseKeys(!appActive||form);}
        return 0;
    case WM_SIZE:if(viewport){viewport->runtimeUIResize();if(isPlaying&&viewport->runtimeUIEnabled())releaseKeys(!appActive||form);}return 0;
    case WM_GETDLGCODE:
        return DLGC_WANTARROWS | DLGC_WANTCHARS;
    case WM_ERASEBKGND:
        return 1;
    case WM_PAINT: {
        PAINTSTRUCT ps;
        BeginPaint(hwnd, &ps);
        if (viewport && !graphicsRecovery.faulted() && !viewport->draw()) {
            graphicsRecovery.fail();
            auto token=viewport->runtimeToken();
            if(token.is_object()&&isPlaying){
                token["type"]="runtimePrepared";token["ok"]=false;token["message"]="실행 중 그래픽 장치가 응답하지 않습니다.";
                viewport->stopRuntime();
                graphicsRecovery.prepared(false,true,[&]{channel.send(std::move(token));});
            }else if(hostStarted&&graphicsRecovery.takeStopRequest())channel.send({{"type","stop"}});
            notice(L"뷰포트 연결이 끊어졌습니다. 그래픽 장치를 복구하고 있습니다.");
            SetTimer(mainWindow, 3, 1000, nullptr);
        }
        EndPaint(hwnd, &ps);
        return 0;
    }
    case WM_MBUTTONDOWN:
        if (!isPlaying && viewport) {
            SetFocus(hwnd);
            panning = true;
            lastMouse = {GET_X_LPARAM(lp), GET_Y_LPARAM(lp)};
            SetCapture(hwnd);
        }
        return 0;
    case WM_MBUTTONUP:
        if (panning) {
            panning = false;
            ReleaseCapture();
        }
        return 0;
    case WM_LBUTTONDOWN:
        SetFocus(hwnd);
        if(isPlaying){
            if(viewport&&viewport->runtimeUIEnabled()){
                const bool blocked=viewport->runtimeUIBlocked();
                const bool consumed=viewport->runtimeUIPointerDown(GET_X_LPARAM(lp),GET_Y_LPARAM(lp));
                if(consumed){SetCapture(hwnd);if(GetCapture()!=hwnd)viewport->runtimeUICancelPointer();return 0;}
                if(blocked||!appActive)return 0;
            }else if(!appActive)return 0;
            ++interactionCount;input();return 0;
        }
        if (!isPlaying) {
            dragging = true;
            mouseDown = lastMouse = {GET_X_LPARAM(lp), GET_Y_LPARAM(lp)};
            moved = false;
            SetCapture(hwnd);
        }
        return 0;
    case WM_MOUSEMOVE:
        if (panning && viewport) {
            POINT next{GET_X_LPARAM(lp), GET_Y_LPARAM(lp)};
            viewport->pan(float(next.x - lastMouse.x), float(next.y - lastMouse.y));
            lastMouse = next;
            InvalidateRect(hwnd, nullptr, FALSE);
            return 0;
        }
        if (dragging && viewport) {
            POINT next{GET_X_LPARAM(lp), GET_Y_LPARAM(lp)};
            moved = moved || std::abs(next.x - mouseDown.x) + std::abs(next.y - mouseDown.y) > px(3);
            if (moved) {
                viewport->orbit((float)(next.x - lastMouse.x), (float)(next.y - lastMouse.y));
                lastMouse = next;
            }
            InvalidateRect(hwnd, nullptr, FALSE);
        }
        return 0;
    case WM_CAPTURECHANGED:
        if(viewport)viewport->runtimeUICancelPointer();
        panning = false;
        dragging = false;
        return 0;
    case WM_LBUTTONUP:
        if(isPlaying&&viewport->runtimeUIEnabled()){if(GetCapture()==hwnd){viewport->runtimeUIPointerUp(GET_X_LPARAM(lp),GET_Y_LPARAM(lp));ReleaseCapture();}return 0;}
        if (dragging) {
            dragging = false;
            ReleaseCapture();
            if (!moved && viewport) {
                selected = viewport->pick(GET_X_LPARAM(lp), GET_Y_LPARAM(lp));
                if (!selected.empty() && std::find(ids.begin(), ids.end(), selected) == ids.end()) {
                    SetWindowTextW(searchActors, L"");
                    refreshIndex();
                }
                auto it = outlinerItems.find(selected);
                TreeView_SelectItem(list, it == outlinerItems.end() ? nullptr : it->second);
                inspector();
            }
        }
        return 0;
    case WM_MOUSEWHEEL:
        if (viewport && !isPlaying) {
            viewport->zoom(GET_WHEEL_DELTA_WPARAM(wp) / 120.f);
            InvalidateRect(hwnd, nullptr, FALSE);
        }
        return 0;
    case WM_KEYDOWN:
    case WM_KEYUP: {
        if (!isPlaying) {
            if (msg == WM_KEYDOWN && wp == 'F' && !(GetKeyState(VK_CONTROL) & 0x8000)) {
                focusViewport();
                return 0;
            }
            break;
        }
        bool down = msg == WM_KEYDOWN, repeat = (lp & (1u << 30)) != 0;
        if (down && !repeat && wp == 'R') {
            if(viewport->runtimeUIEnabled())viewport->runtimeUIIntent("restart");else handleCommand(Play, 0);
            return 0;
        }
        if(viewport->runtimeUIBlocked()){keys.clear();input(!appActive||form);return 0;}
        const auto interactionKey = state.value("settings", Json::object()).value("interactionKey", std::string("KeyE"));
        if (!interactionKey.empty() && interactionkey::fromVirtualKey(static_cast<unsigned int>(wp)) == interactionKey) {
            if (down && !repeat) { ++interactionCount; input(); }
            return 0;
        }
        if (wp == VK_SPACE) {
            if (down && !repeat) {
                ++jumpCount;
                input();
            }
            return 0;
        }
        auto k = code(wp);
        if (k.empty())
            break;
        if (k == "KeyE") return 0;
        if (down ? keys.insert(k).second : keys.erase(k) != 0)
            input();
        return 0;
    }
    case WM_KILLFOCUS:
        if(viewport)viewport->runtimeUICancelPointer();
        releaseKeys(!appActive || form);
        return 0;
    }
    return DefWindowProcW(hwnd, msg, wp, lp);
}
void debugLine(const std::string &line) {
    DWORD n;
    auto text = line + "\n";
    WriteFile(GetStdHandle(STD_ERROR_HANDLE), text.data(), text.size(), &n, nullptr);
}
void renderSmoke() {
    const float tri[] = {-6, 0, -4, 1, 0, 0, 6, 0, -4, 1, 0, 0, 0, 0, 7, 1, 0, 0};
    std::wstring error;
    viewport->mesh({{"", std::vector<float>(std::begin(tri), std::end(tri))}}, error);
    std::array<unsigned char, 3> rgb{};
    smokeOK = viewport->draw(&rgb) && rgb[0] > 220 && rgb[1] < 30 && rgb[2] < 30;
    debugLine(Json{{"type", "smoke"}, {"backend", viewport->driver()}, {"rgb", rgb}, {"ok", smokeOK}}.dump());
    PostMessageW(mainWindow, WM_CLOSE, 0, 0);
}
// Exercise the same Win32 controls used by a creator; the launcher supplies a temporary project.
void checkSession(HWND window, const std::string &packet) {
    switch (smokeStep) {
    case SmokeStep::Settings: {
        if (packet != "state")
            return;
        if (state.value("settings", Json::object()).value("provider", "local") != "local") {
            debugLine("native-session requires an isolated local-provider project");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        handleCommand(Settings, 0);
        if (!form || !(GetWindowLongPtrW(field("apiKey"), GWL_STYLE) & ES_PASSWORD)) {
            debugLine("secure settings field missing");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        closeForm();
        const Json savedScene = scene;
        const std::string savedSelection = selected;
        const auto savedExpandedIDs = outlinerExpandedIDs;
        outlinerExpandedIDs.insert("__world");
        Json child = scene.at("objects").at(0);
        child["id"] = "qa_outliner_child";
        child["name"] = "Outliner QA Child";
        child["parentId"] = actor;
        Json match = child;
        match["id"] = "qa_outliner_match";
        match["name"] = "Hierarchy Search Target";
        match["type"] = "entity";
        match["parentId"] = child.at("id");
        Json collision = scene.at("objects").at(0);
        collision["id"] = "__world";
        collision["name"] = "World Expansion Key Collision";
        collision.erase("parentId");
        scene["objects"].push_back(child);
        scene["objects"].push_back(match);
        scene["objects"].push_back(collision);
        selected.clear();
        SetWindowTextW(searchActors, L"");
        refreshIndex();
        auto priorActor = outlinerItems.find(actor);
        auto collisionItem = outlinerItems.find("__world");
        auto worldBeforeSearch = outlinerItems.find("");
        if (priorActor != outlinerItems.end()) TreeView_Expand(list, priorActor->second, TVE_COLLAPSE);
        if (collisionItem == outlinerItems.end() || worldBeforeSearch == outlinerItems.end() ||
            !(TreeView_GetItemState(list, worldBeforeSearch->second, TVIS_EXPANDED) & TVIS_EXPANDED)) {
            debugLine("outliner expansion-key collision fixture did not initialize");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        TreeView_Expand(list, collisionItem->second, TVE_COLLAPSE);
        SetWindowTextW(searchActors, L"Hierarchy Search Target");
        refreshIndex();
        auto rootItem = outlinerItems.find("");
        auto actorItem = outlinerItems.find(actor);
        auto childItem = outlinerItems.find("qa_outliner_child");
        auto matchItem = outlinerItems.find("qa_outliner_match");
        if (rootItem == outlinerItems.end() || actorItem == outlinerItems.end() ||
            childItem == outlinerItems.end() || matchItem == outlinerItems.end() ||
            TreeView_GetParent(list, actorItem->second) != rootItem->second ||
            TreeView_GetParent(list, childItem->second) != actorItem->second ||
            TreeView_GetParent(list, matchItem->second) != childItem->second ||
            !(TreeView_GetItemState(list, actorItem->second, TVIS_EXPANDED) & TVIS_EXPANDED) ||
            !(TreeView_GetItemState(list, childItem->second, TVIS_EXPANDED) & TVIS_EXPANDED)) {
            debugLine("outliner hierarchy search or ancestor expansion failed");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        SetWindowTextW(searchActors, L"");
        refreshIndex();
        auto restoredActor = outlinerItems.find(actor);
        auto restoredCollision = outlinerItems.find("__world");
        auto restoredWorld = outlinerItems.find("");
        if (restoredActor == outlinerItems.end() || restoredCollision == outlinerItems.end() ||
            restoredWorld == outlinerItems.end() ||
            !(TreeView_GetItemState(list, restoredWorld->second, TVIS_EXPANDED) & TVIS_EXPANDED) ||
            (TreeView_GetItemState(list, restoredActor->second, TVIS_EXPANDED) & TVIS_EXPANDED) ||
            (TreeView_GetItemState(list, restoredCollision->second, TVIS_EXPANDED) & TVIS_EXPANDED)) {
            debugLine("outliner search did not restore the user's collapsed hierarchy");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        scene = savedScene;
        selected = savedSelection;
        outlinerExpandedIDs = savedExpandedIDs;
        refreshIndex();
        SetWindowTextW(searchActors, L"플레이어");
        refreshIndex();
        if (!outlinerItems.count(actor)) {
            debugLine("outliner filter failed");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        TreeView_SelectItem(list, outlinerItems.at(actor));
        if (selected != actor || !object() || !IsWindowVisible(inspectorEdits[1]) ||
            !IsWindowEnabled(importAsset)) {
            debugLine("filtered selection mismatch");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        SetWindowTextW(searchActors, L"");
        SendMessageW(drawerTab, BM_CLICK, 0, 0);
        if (dock != Dock::Content || !IsWindowVisible(assetButtons[1])) {
            debugLine("drawer did not open");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        smokeObjectCount = scene.at("objects").size();
        SendMessageW(assetButtons[1], BM_CLICK, 0, 0);
        smokeStep = SmokeStep::DrawerAdded;
        SendMessageW(addAsset, BM_CLICK, 0, 0);
        return;
    }
    case SmokeStep::DrawerAdded:
        if (packet == "state" && scene.at("objects").size() == smokeObjectCount + 1) {
            smokeStep = SmokeStep::Undone;
            SendMessageW(doUndo, BM_CLICK, 0, 0);
        }
        return;
    case SmokeStep::Undone:
        if (packet == "state" && scene.at("objects").size() == smokeObjectCount) {
            SendMessageW(consoleTab, BM_CLICK, 0, 0);
            handleCommand(ProjFirst + 1, 0);
            handleCommand(WireMode, 0);
            if (projectionIndex != 1 || !isWireframe) {
                debugLine("view mode switch failed");
                PostMessageW(window, WM_CLOSE, 0, 0);
                return;
            }
            handleCommand(ProjFirst, 0);
            handleCommand(SolidMode, 0);
            smokeStep = SmokeStep::Physics;
            handleCommand(NewPhysics, 0);
        }
        return;
    case SmokeStep::Physics:
        if (packet != "state" || !scene.contains("physics"))
            return;
        smokeObjectCount = scene.at("objects").size();
        for (const auto &o : scene.at("objects"))
            if (o.contains("body") && o["body"].value("kind", "") == "dynamic" && o.value("y", 0.0) > 1) {
                dropID = o.at("id").get<std::string>();
                dropHeight = o.at("y").get<double>();
                break;
            }
        if (dropID.empty()) {
            debugLine("no falling body");
            PostMessageW(window, WM_CLOSE, 0, 0);
            return;
        }
        smokeStep = SmokeStep::Plan;
        SetWindowTextW(prompt, L"나무 1개 추가");
        SendMessageW(sendButton, BM_CLICK, 0, 0);
        return;
    case SmokeStep::Plan:
        if (packet == "state" && scene.at("objects").size() == smokeObjectCount + 1)
            smokeStep = SmokeStep::Mesh;
        return;
    case SmokeStep::Mesh:
        if (packet == "mesh" && meshVertices >= 3 && !meshFailure && !graphicsRecovery.faulted()) {
            smokeStep = SmokeStep::Falling;
            SendMessageW(playButton, BM_CLICK, 0, 0);
        }
        return;
    case SmokeStep::Falling:
        if (packet != "frame" || !gameFrame.contains("poses"))
            return;
        for (const auto &pose : gameFrame.at("poses")) {
            if (pose.value("id", "") != dropID || pose.at("p").at(1).get<double>() > dropHeight - .025)
                continue;
            std::array<unsigned char, 3> rgb{};
            const bool drawn =
                viewport->draw(&rgb) &&
                std::abs(int(rgb[0]) - 26) + std::abs(int(rgb[1]) - 41) + std::abs(int(rgb[2]) - 51) > 12;
            smokeReport = {{"type", "native-session"},
                           {"backend", viewport->driver()},
                           {"vertices", meshVertices},
                           {"poses", gameFrame["poses"].size()},
                           {"rgb", rgb},
                           {"drawn", drawn},
                           {"prompt", true},
                           {"secureField", true},
                           {"outliner", true},
                           {"drawerUndo", true},
                           {"cameraModes", true},
                           {"drop", dropHeight - pose.at("p").at(1).get<double>()}};
            smokeStep = SmokeStep::Stop;
            SendMessageW(stopButton, BM_CLICK, 0, 0);
            return;
        }
        return;
    case SmokeStep::Stop:
        if (packet == "state" && !isPlaying) {
            smokeOK = smokeReport.at("drawn").get<bool>();
            smokeReport["ok"] = smokeOK;
            debugLine(smokeReport.dump());
            smokeStep = SmokeStep::Done;
            PostMessageW(window, WM_CLOSE, 0, 0);
        }
        return;
    case SmokeStep::Done:
        return;
    }
}
BOOL CALLBACK refreshChildFont(HWND child, LPARAM) {
    HFONT selected = GetPropW(child, L"Vibereal.HeadingFont") ? heading : font;
    SendMessageW(child, WM_SETFONT, (WPARAM)selected, TRUE);
    return TRUE;
}
void refreshWorkspaceFonts(UINT nextDpi) {
    if (!nextDpi || nextDpi == UINT(dpi)) return;
    HFONT oldFont = font, oldHeading = heading;
    dpi = int(nextDpi);
    chrome::setup(dpi);
    initFonts();
    if (mainWindow) EnumChildWindows(mainWindow, refreshChildFont, 0);
    if (oldFont) DeleteObject(oldFont);
    if (oldHeading) DeleteObject(oldHeading);
}
void keepWindowOnVisibleDisplay(HWND hwnd) {
    MONITORINFO monitor{sizeof(monitor)};
    HMONITOR nearest = MonitorFromWindow(hwnd, MONITOR_DEFAULTTONEAREST);
    if (!nearest || !GetMonitorInfoW(nearest, &monitor)) return;
    RECT frame{};
    if (!GetWindowRect(hwnd, &frame)) return;
    RECT caption{frame.left, frame.top, frame.right, std::min(frame.bottom, frame.top + px(40))};
    RECT visibleCaption{};
    if (frame.top >= monitor.rcWork.top &&
        IntersectRect(&visibleCaption, &caption, &monitor.rcWork) &&
        visibleCaption.right - visibleCaption.left >= px(80) &&
        visibleCaption.bottom - visibleCaption.top >= px(30)) return;
    const int areaWidth = monitor.rcWork.right - monitor.rcWork.left;
    const int areaHeight = monitor.rcWork.bottom - monitor.rcWork.top;
    const int width = std::min<int>(frame.right - frame.left, areaWidth);
    const int height = std::min<int>(frame.bottom - frame.top, areaHeight);
    SetWindowPos(hwnd, nullptr, monitor.rcWork.left + (areaWidth - width) / 2,
                 monitor.rcWork.top + (areaHeight - height) / 2, width, height,
                 SWP_NOZORDER | SWP_NOACTIVATE);
}
LRESULT CALLBACK mainProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_CTLCOLORSTATIC:
    case WM_CTLCOLOREDIT:
    case WM_CTLCOLORLISTBOX:
    case WM_CTLCOLORBTN:
        return chrome::colorControl((HDC)wp, (HWND)lp, msg);
    case WM_PAINT: {
        PAINTSTRUCT ps;
        auto dc = BeginPaint(hwnd, &ps);
        drawWorkspace(dc);
        EndPaint(hwnd, &ps);
        return 0;
    }
    case WM_ERASEBKGND:
        return 1;
    case WM_DRAWITEM: {
        auto &it = *(DRAWITEMSTRUCT *)lp;
        if (chrome::drawButton(it))
            return TRUE;
        if (it.CtlID == LibraryPreview) {
            library.drawPreview(it);
            return TRUE;
        }
        break;
    }
    case WM_GETMINMAXINFO: {
        auto m = (MINMAXINFO *)lp;
        MONITORINFO monitor{sizeof(monitor)};
        HMONITOR nearest = MonitorFromWindow(hwnd, MONITOR_DEFAULTTONEAREST);
        if (nearest && GetMonitorInfoW(nearest, &monitor)) {
            m->ptMinTrackSize = {std::min(px(845), int(monitor.rcWork.right - monitor.rcWork.left)),
                                 std::min(px(685), int(monitor.rcWork.bottom - monitor.rcWork.top))};
        } else {
            m->ptMinTrackSize = {px(845), px(685)};
        }
        return 0;
    }
    case WM_DISPLAYCHANGE:
    case WM_SETTINGCHANGE:
        keepWindowOnVisibleDisplay(hwnd);
        layout();
        return 0;
    case RefreshLibraryPreview:
        if (dock == Dock::Content && projectSource)
            RedrawWindow(library.preview, nullptr, nullptr, RDW_INVALIDATE | RDW_ERASE | RDW_UPDATENOW);
        return 0;
    case WM_SIZE:
        if (connectionFailed) { connectionui::layout(hwnd); return 0; }
        if (mainWindow && status) {
            layout();
            // Repaint after the top-level resize finishes copying child window bits.
            if (dock == Dock::Content && projectSource) PostMessageW(hwnd, RefreshLibraryPreview, 0, 0);
            InvalidateRect(view, nullptr, FALSE);
        }
        return 0;
    case WM_DPICHANGED: {
        if (activeSplitter != WorkspaceSplitter::None) {
            activeSplitter = WorkspaceSplitter::None;
            if (GetCapture()) ReleaseCapture();
            saveWorkspaceLayout();
        }
        const UINT nextDpi = LOWORD(wp);
        refreshWorkspaceFonts(nextDpi);
        const RECT *suggested = reinterpret_cast<const RECT *>(lp);
        if (suggested)
            SetWindowPos(hwnd, nullptr, suggested->left, suggested->top,
                         suggested->right - suggested->left, suggested->bottom - suggested->top,
                         SWP_NOZORDER | SWP_NOACTIVATE);
        layout();
        return 0;
    }
    case WM_COMMAND:
        handleCommand(LOWORD(wp), HIWORD(wp));
        return 0;
    case WM_NOTIFY: {
        auto header = reinterpret_cast<NMHDR *>(lp);
        if (header && header->idFrom == Selection && header->hwndFrom == list) {
            if (header->code == TVN_SELCHANGEDW) {
                auto change = reinterpret_cast<NMTREEVIEWW *>(lp);
                auto index = change->itemNew.lParam;
                if (!outlinerRefreshing && index >= 0 && static_cast<size_t>(index) < ids.size()) {
                    selected = ids[static_cast<size_t>(index)];
                    inspector();
                }
                return 0;
            }
            if (header->code == NM_DBLCLK) {
                POINT point{};
                GetCursorPos(&point);
                ScreenToClient(list, &point);
                TVHITTESTINFO hit{}; hit.pt = point;
                TreeView_HitTest(list, &hit);
                if (hit.hItem && (hit.flags & (TVHT_ONITEMLABEL | TVHT_ONITEMICON))) focusViewport();
                return 0;
            }
        }
        break;
    }
    case WM_ACTIVATEAPP:
        appActive = wp != 0;
        if (!appActive)
            releaseKeys(true);
        else if (isPlaying && !form)
            input(false);
        return 0;
    case WM_TIMER:
        if (wp == AudioPreviewTimer) {
            KillTimer(hwnd, AudioPreviewTimer);
            library.stopAudioPreview();
            layout();
        }
        if (wp == 1) {
            KillTimer(hwnd, 1);
            renderSmoke();
        }
        if (wp == 2) {
            KillTimer(hwnd, 2);
            debugLine("native smoke timeout");
            PostMessageW(hwnd, WM_CLOSE, 0, 0);
        }
        if (wp == 3) {
            KillTimer(hwnd, 3);
            if (graphicsRecovery.faulted()&&!connectionFailed)
                updateBackend(requested);
        }
        return 0;
    case HostMessage:
        for (auto &p : channel.receive()) {
            try {
                const auto type = p.data.value("type", "");
                if (type == "mesh") {
                    meshVertices = 0;
                    for (auto &part : p.parts)
                        meshVertices += part.vertices.size() / part.stride();
                }
                applyPacket(std::move(p));
                if (type == "state" && !initialProjectPath.empty() && !initialProjectOpenSent) {
                    channel.send({{"type", "open"}, {"path", utf8(initialProjectPath)}});
                    initialProjectOpenSent = true;
                }
                if (integrationSmoke)
                    checkSession(hwnd, type);
            } catch (const std::exception &) {
                notice(L"엔진 응답을 읽을 수 없습니다.");
            }
        }
        return 0;
    case WM_CLOSE:
        if (!releaseui::confirmClose()) return 0;
        if (!saveui::confirmClose()) return 0;
        if (!slotui::confirmClose()) return 0;
        if (!generationui::confirmClose()) return 0;
        if (!gameui::confirmClose()) return 0;
        if(viewport)viewport->stopRuntime();
        library.stopPreview();
        closeRequested = true;
        keys.clear();
        if (smoke || channel.requestQuit()) DestroyWindow(hwnd);
        else notice(L"호스트에 종료를 알리는 중입니다…");
        return 0;
    case HostQuitMessage:
        DestroyWindow(hwnd);
        return 0;
    case WM_DESTROY:
        PostQuitMessage(0);
        return 0;
    }
    return DefWindowProcW(hwnd, msg, wp, lp);
}
HFONT editorFont(const wchar_t *family, int height, int weight) {
    return CreateFontW(-px(height), 0, 0, 0, weight, FALSE, FALSE, FALSE, DEFAULT_CHARSET, OUT_DEFAULT_PRECIS,
                       CLIP_DEFAULT_PRECIS, CLEARTYPE_QUALITY, 0, family);
}
bool supportsKorean(HFONT f) {
    if (!f)
        return false;
    HDC dc = GetDC(nullptr);
    auto old = SelectObject(dc, f);
    WORD glyphs[3] = {};
    auto n = GetGlyphIndicesW(dc, L"한글가", 3, glyphs, GGI_MARK_NONEXISTING_GLYPHS);
    SelectObject(dc, old);
    ReleaseDC(nullptr, dc);
    return n == 3 && std::all_of(std::begin(glyphs), std::end(glyphs),
                                 [](WORD glyph) { return glyph != 0 && glyph != 0xffff; });
}
void initFonts() {
    const wchar_t *family = L"Malgun Gothic";
    font = editorFont(family, 13, FW_NORMAL);
    if (!supportsKorean(font)) {
        if (!privateFont) {
            HRSRC resource = FindResourceW(instance, MAKEINTRESOURCEW(11), RT_RCDATA);
            if (resource) {
                HGLOBAL blob = LoadResource(instance, resource);
                DWORD count = 0;
                HANDLE loaded = AddFontMemResourceEx(LockResource(blob), SizeofResource(instance, resource),
                                                      nullptr, &count);
                if (loaded && count) privateFont = loaded;
                else if (loaded) RemoveFontMemResourceEx(loaded);
            }
        }
        if (privateFont) {
            DeleteObject(font);
            family = L"NanumGothic";
            font = editorFont(family, 13, FW_NORMAL);
        }
    }
    heading = editorFont(family, 14, FW_SEMIBOLD);
}
bool composing(HWND w) {
    auto ctx = ImmGetContext(w);
    if (!ctx)
        return false;
    LONG len = ImmGetCompositionStringW(ctx, GCS_COMPSTR, nullptr, 0);
    ImmReleaseContext(w, ctx);
    return len > 0;
}
void beginWorkspaceResize(HWND handle, WorkspaceSplitter splitter) {
    activeSplitter = splitter;
    GetCursorPos(&splitterOrigin);
    ScreenToClient(mainWindow, &splitterOrigin);
    splitterOrigin.x = MulDiv(splitterOrigin.x, 96, dpi);
    splitterOrigin.y = MulDiv(splitterOrigin.y, 96, dpi);
    splitterRightStart = currentRightPanelWidthDip;
    splitterOutlinerStart = currentOutlinerHeightDip;
    splitterDockStart = currentDockHeightDip;
    SetCapture(handle);
}
void updateWorkspaceResize() {
    if (activeSplitter == WorkspaceSplitter::None) return;
    POINT cursor{};
    GetCursorPos(&cursor);
    ScreenToClient(mainWindow, &cursor);
    cursor.x = MulDiv(cursor.x, 96, dpi);
    cursor.y = MulDiv(cursor.y, 96, dpi);
    RECT client{};
    GetClientRect(mainWindow, &client);
    const int width = MulDiv(client.right, 96, dpi);
    const int height = MulDiv(client.bottom, 96, dpi);
    const int deltaX = cursor.x - splitterOrigin.x;
    const int deltaY = cursor.y - splitterOrigin.y;
    if (activeSplitter == WorkspaceSplitter::Right) {
        rightPanelWidthDip = std::clamp(splitterRightStart - deltaX, 247, std::max(247, width - 430));
    } else if (activeSplitter == WorkspaceSplitter::Inspector) {
        const int maxHeight = std::max(120, height - 79 - 32 - currentDockHeightDip - 150);
        outlinerHeightDip = std::clamp(splitterOutlinerStart + deltaY, 120, maxHeight);
    } else {
        const int minHeight = dock == Dock::Console ? 80
                              : dock == Dock::Content && !projectSource && !prefabSource ? 100
                                                                                           : 119;
        const int maxHeight = std::max(minHeight, height - 79 - 32 - 180);
        const int value = std::clamp(splitterDockStart - deltaY, minHeight, maxHeight);
        if (dock == Dock::Console) consoleDockHeightDip = value;
        else if (dock == Dock::Content) contentDockHeightDip = value;
        else if (dock == Dock::Levels) levelsDockHeightDip = value;
        else return;
    }
    layout();
}
void nudgeWorkspaceSplitter(WorkspaceSplitter splitter, int deltaX, int deltaY) {
    RECT client{};
    GetClientRect(mainWindow, &client);
    const int width = MulDiv(client.right, 96, dpi);
    const int height = MulDiv(client.bottom, 96, dpi);
    if (splitter == WorkspaceSplitter::Right) {
        rightPanelWidthDip = std::clamp(currentRightPanelWidthDip - deltaX, 247, std::max(247, width - 430));
    } else if (splitter == WorkspaceSplitter::Inspector) {
        const int maximum = std::max(120, height - 79 - 32 - currentDockHeightDip - 150);
        outlinerHeightDip = std::clamp(currentOutlinerHeightDip + deltaY, 120, maximum);
    } else if (splitter == WorkspaceSplitter::Dock && dock != Dock::Closed) {
        const int minimum = dock == Dock::Console ? 80
                           : dock == Dock::Content && !projectSource && !prefabSource ? 100
                                                                                        : 119;
        const int maximum = std::max(minimum, height - 79 - 32 - 180);
        const int value = std::clamp(currentDockHeightDip - deltaY, minimum, maximum);
        if (dock == Dock::Console) consoleDockHeightDip = value;
        else if (dock == Dock::Content) contentDockHeightDip = value;
        else if (dock == Dock::Levels) levelsDockHeightDip = value;
    } else return;
    layout();
    saveWorkspaceLayout();
}
LRESULT CALLBACK workspaceSplitterProc(HWND hwnd, UINT message, WPARAM wp, LPARAM lp) {
    auto kind = static_cast<WorkspaceSplitter>(GetWindowLongPtrW(hwnd, GWLP_USERDATA));
    switch (message) {
    case WM_NCCREATE: {
        auto create = reinterpret_cast<CREATESTRUCTW *>(lp);
        SetWindowLongPtrW(hwnd, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(create->lpCreateParams));
        kind = static_cast<WorkspaceSplitter>(reinterpret_cast<INT_PTR>(create->lpCreateParams));
        break;
    }
    case WM_SETCURSOR:
        SetCursor(LoadCursorW(nullptr, kind == WorkspaceSplitter::Right ? IDC_SIZEWE : IDC_SIZENS));
        return TRUE;
    case WM_LBUTTONDOWN:
        if (kind != WorkspaceSplitter::None) {
            SetFocus(hwnd);
            beginWorkspaceResize(hwnd, kind);
        }
        return 0;
    case WM_GETDLGCODE:
        return DLGC_WANTARROWS;
    case WM_KEYDOWN:
        if (kind == WorkspaceSplitter::Right && wp == VK_LEFT) nudgeWorkspaceSplitter(kind, -10, 0);
        else if (kind == WorkspaceSplitter::Right && wp == VK_RIGHT) nudgeWorkspaceSplitter(kind, 10, 0);
        else if (kind != WorkspaceSplitter::Right && wp == VK_UP) nudgeWorkspaceSplitter(kind, 0, -10);
        else if (kind != WorkspaceSplitter::Right && wp == VK_DOWN) nudgeWorkspaceSplitter(kind, 0, 10);
        else return DefWindowProcW(hwnd, message, wp, lp);
        return 0;
    case WM_MOUSEMOVE:
        if (GetCapture() == hwnd && activeSplitter == kind) updateWorkspaceResize();
        return 0;
    case WM_LBUTTONUP:
        if (GetCapture() == hwnd && activeSplitter == kind) {
            updateWorkspaceResize();
            activeSplitter = WorkspaceSplitter::None;
            ReleaseCapture();
            saveWorkspaceLayout();
        }
        return 0;
    case WM_CAPTURECHANGED:
        if (activeSplitter == kind) {
            activeSplitter = WorkspaceSplitter::None;
            saveWorkspaceLayout();
        }
        return 0;
    case WM_PAINT: {
        PAINTSTRUCT ps{};
        HDC dc = BeginPaint(hwnd, &ps);
        RECT area{};
        GetClientRect(hwnd, &area);
        chrome::fill(dc, area, chrome::panel);
        if (kind == WorkspaceSplitter::Right) {
            int center = (area.left + area.right) / 2;
            chrome::line(dc, center, area.top, center, area.bottom, chrome::edge);
        } else {
            int center = (area.top + area.bottom) / 2;
            chrome::line(dc, area.left, center, area.right, center, chrome::edge);
        }
        if (GetFocus() == hwnd) {
            InflateRect(&area, -1, -1);
            DrawFocusRect(dc, &area);
        }
        EndPaint(hwnd, &ps);
        return 0;
    }
    }
    return DefWindowProcW(hwnd, message, wp, lp);
}
HWND makeMainWindow() {
    for (auto [cls, proc] : std::vector<std::pair<const wchar_t *, WNDPROC>>{
             {StudioClass, mainProc}, {ViewClass, viewProc}, {FormClass, formProc},
             {SplitterClass, workspaceSplitterProc}}) {
        WNDCLASSEXW def{};
        def.cbSize = sizeof(def);
        def.style = cls == ViewClass ? CS_OWNDC : CS_DBLCLKS;
        def.lpfnWndProc = proc;
        def.hInstance = instance;
        def.hCursor = LoadCursor(nullptr, IDC_ARROW);
        def.hIcon = LoadIconW(instance, MAKEINTRESOURCEW(1));
        def.hIconSm = def.hIcon;
        def.hbrBackground = nullptr;
        def.lpszClassName = cls;
        if (!RegisterClassExW(&def))
            return nullptr;
    }
    RECT work;
    SystemParametersInfoW(SPI_GETWORKAREA, 0, &work, 0);
    int w = std::min((int)(work.right - work.left), px(1320)),
        h = std::min((int)(work.bottom - work.top), px(835));
    return CreateWindowExW(
        WS_EX_CONTROLPARENT, StudioClass, L"Vibereal Studio", WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN,
        work.left + (work.right - work.left - w) / 2, work.top + (work.bottom - work.top - h) / 2, w, h,
        nullptr, nullptr, instance, nullptr);
}
} // namespace
int WINAPI wWinMain(HINSTANCE app, HINSTANCE, LPWSTR, int show) {
    instance = app;
    int argc = 0;
    bool game = false, gameSmoke = false, iconRequested = false, invalidIconArgument = false;
    bool projectOpenRequested = false, invalidProjectArgument = false;
    std::wstring iconSource;
    LPWSTR *argv = CommandLineToArgvW(GetCommandLineW(), &argc);
    for (int i = 1; i < argc; ++i) {
        if (wcscmp(argv[i], L"--smoke") == 0)
            smoke = true;
        else if (wcscmp(argv[i], L"--smoke-session") == 0)
            integrationSmoke = true;
        else if (wcscmp(argv[i], L"--backend") == 0 && i + 1 < argc)
            requested = utf8(argv[++i]);
        else if (wcscmp(argv[i], L"--open-project") == 0) {
            if (projectOpenRequested || i + 1 >= argc || !argv[i + 1][0] || wcsncmp(argv[i + 1], L"--", 2) == 0)
                invalidProjectArgument = true;
            else
                initialProjectPath = argv[++i];
            projectOpenRequested = true;
        }
        else if (wcscmp(argv[i], L"--game") == 0)
            game = true;
        else if (wcscmp(argv[i], L"--game-icon-source") == 0) {
            if (iconRequested || i + 1 >= argc || !argv[i + 1][0] || wcsncmp(argv[i + 1], L"--", 2) == 0)
                invalidIconArgument = true;
            else iconSource = argv[++i];
            iconRequested = true;
        }
        else if (wcscmp(argv[i], L"--smoke-game") == 0)
            gameSmoke = true;
    }
    LocalFree(argv);
    if (invalidProjectArgument) {
        MessageBoxW(nullptr, L"프로젝트 열기 경로 인자가 없거나 중복되었습니다.", L"Vibereal Studio", MB_OK | MB_ICONERROR);
        return 2;
    }
    if (game && invalidIconArgument) {
        const char *error="{\"type\":\"game-icon-error\",\"message\":\"게임 아이콘 경로 인자가 없거나 중복되었습니다.\"}\n";
        fputs(error,stderr);return 1;
    }
    if (game) {
        // Keep the standalone player on its existing system-DPI behavior. It does not
        // yet handle WM_DPICHANGED, unlike the Studio window below.
        SetProcessDPIAware();
        return runGameWindow(app, show, requested, gameSmoke, iconSource);
    }
    using SetDpiAwarenessContext = BOOL(WINAPI *)(HANDLE);
    auto setDpiContext = reinterpret_cast<SetDpiAwarenessContext>(
        GetProcAddress(GetModuleHandleW(L"user32.dll"), "SetProcessDpiAwarenessContext"));
    if (!setDpiContext || !setDpiContext(reinterpret_cast<HANDLE>(static_cast<INT_PTR>(-4)))) // PER_MONITOR_AWARE_V2
        SetProcessDPIAware();
    HDC screen = GetDC(nullptr);
    dpi = GetDeviceCaps(screen, LOGPIXELSX);
    ReleaseDC(nullptr, screen);
    loadWorkspaceLayout();
    HRESULT com = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
    INITCOMMONCONTROLSEX ic{sizeof(ic), ICC_STANDARD_CLASSES | ICC_TREEVIEW_CLASSES};
    InitCommonControlsEx(&ic);
    initFonts();
    chrome::setup(dpi);
    mainWindow = makeMainWindow();
    if (!mainWindow)
        return 1;
    chrome::darkTitle(mainWindow);
    createUI();
    ShowWindow(mainWindow, show == SW_HIDE ? SW_SHOWNORMAL : show);
    UpdateWindow(mainWindow);
    if (smoke)
        SetTimer(mainWindow, 1, 180, nullptr);
    else {
        if (integrationSmoke)
            SetTimer(mainWindow, 2, 60000, nullptr);
        channel.start(mainWindow);
        hostStarted=true;
        tx("ready");
        if(graphicsRecovery.takeStopRequest())channel.send({{"type","stop"}});
    }
    ACCEL aliases[] = {{FVIRTKEY | FCONTROL, 'O', Open},
                       {FVIRTKEY | FCONTROL, 'S', Save},
                       {FVIRTKEY, VK_F5, Play},
                       {FVIRTKEY, VK_ESCAPE, Stop},
                       {FVIRTKEY | FCONTROL, VK_SPACE, DrawerTab},
                       {FVIRTKEY | FALT, 'F', FileMenu},
                       {FVIRTKEY | FALT, 'E', EditMenu},
                       {FVIRTKEY | FALT, 'H', HelpMenu}};
    HACCEL accel = CreateAcceleratorTableW(aliases, int(std::size(aliases)));
    MSG message;
    while (GetMessageW(&message, nullptr, 0, 0) > 0) {
        if(message.message==WM_KEYDOWN&&message.wParam==VK_ESCAPE&&message.hwnd==view&&isPlaying&&viewport&&viewport->runtimeUIEnabled()){
            if(!(message.lParam&(1u<<30)))viewport->runtimeUIIntent(viewport->runtimeUIPhase()=="paused"?"resume":"pause");continue;
        }
        if ((message.message == WM_KEYDOWN || message.message == WM_SYSKEYDOWN) && composing(message.hwnd)) {
            TranslateMessage(&message);
            DispatchMessageW(&message);
            continue;
        }
        if (releaseui::translate(message)) continue;
        if (saveui::translate(message)) continue;
        if (gameui::translate(message)) continue;
        if (form) {
            if (message.message == WM_KEYDOWN && message.wParam == VK_ESCAPE) {
                closeForm();
                continue;
            }
            if (IsDialogMessageW(form, &message))
                continue;
        } else {
            const bool ctrl = (GetKeyState(VK_CONTROL) & 0x8000) != 0;
            if (message.message == WM_KEYDOWN && ctrl && message.wParam == VK_RETURN &&
                message.hwnd == prompt) {
                handleCommand(Plan, 0);
                continue;
            }
            if (message.message == WM_KEYDOWN && ctrl && (message.wParam == 'Z' || message.wParam == 'Y')) {
                wchar_t cls[20];
                GetClassNameW(message.hwnd, cls, 20);
                if (_wcsicmp(cls, L"EDIT")) {
                    handleCommand(message.wParam == 'Z' ? Undo : Redo, 0);
                    continue;
                }
            }
            if (message.message == WM_KEYDOWN && !ctrl && message.wParam == 'F' && message.hwnd == list &&
                !isPlaying) {
                focusViewport();
                continue;
            }
            if (TranslateAcceleratorW(mainWindow, accel, &message))
                continue;
            if (message.message == WM_KEYDOWN && message.wParam == VK_TAB &&
                IsDialogMessageW(mainWindow, &message))
                continue;
        }
        TranslateMessage(&message);
        DispatchMessageW(&message);
    }
    if (!smoke)
        channel.finish();
    gameui::shutdown();
    releaseui::shutdown();
    saveui::shutdown();
    slotui::shutdown();
    generationui::shutdown();
    library.stopPreview();
    viewport.reset();
    DestroyAcceleratorTable(accel);
    DeleteObject(heading);
    DeleteObject(font);
    if (privateFont)
        RemoveFontMemResourceEx(privateFont);
    DestroyMenu(menu);
    chrome::shutdown();
    if (SUCCEEDED(com))
        CoUninitialize();
    return (smoke || integrationSmoke) && !smokeOK ? 2 : 0;
}
