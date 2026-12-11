#include "project_generations_dialog.hpp"
#include "../shared/project_generations_model.hpp"
#include "behavior_forms.hpp"
#include "chrome.hpp"
#include <memory>

namespace generationui { namespace {
using namespace behaviorui::forms;
constexpr wchar_t ClassName[] = L"Vibereal.ProjectGenerations";
enum Control { Rows = 1, Refresh = 2, Restore = 3, Close = 4, Feedback = 5, CheckpointName = 6, CreateCheckpoint = 7, DeleteCheckpoint = 8 };
Json startupPacket = Json::object();
bool startupPresented = false;
uint64_t requestSerial = 0;

std::wstring rowText(const projectgenerations::Generation &item) {
    const std::string name = item.kind == "checkpoint"
        ? "이름 지점 · " + (item.label.empty() ? (item.name.empty() ? "이름 확인 필요" : item.name) : item.label)
        : "자동 저장 · " + (item.name.empty() ? "이름 없는 프로젝트" : item.name);
    return wide(name + "  ·  " + item.createdAt + "  ·  " + std::to_string(item.sizeBytes / 1024) + " KiB");
}

class Dialog {
    HWND owner{}, rows{}, feedback{}, restore{}, refresh{}, checkpointName{}, createCheckpoint{}, deleteCheckpoint{};
    HINSTANCE instance; HFONT font; int dpi; behaviorui::Send send;
    projectgenerations::Model model; bool restoring = false, childModal = false, operationPending = false;
    std::string pendingRequestID, pendingOperationID;
    int px(int n) const { return MulDiv(n, dpi, 96); }
    HWND widget(const wchar_t *kind, const wchar_t *caption, DWORD style, int id, int x, int y, int w, int h) {
        HWND control = CreateWindowExW(0, kind, caption, WS_CHILD | WS_VISIBLE | style,
            px(x), px(y), px(w), px(h), window, (HMENU)(INT_PTR)id, instance, nullptr);
        if (!control) throw std::runtime_error("프로젝트 복구 창을 만들지 못했습니다.");
        SendMessageW(control, WM_SETFONT, (WPARAM)font, TRUE);
        if (!_wcsicmp(kind, L"EDIT")) { chrome::styleText(control, chrome::Surface::Field); chrome::decorateEdit(control, dpi); }
        else if (!_wcsicmp(kind, L"BUTTON")) chrome::styleButton(control, chrome::Button::Plain);
        else chrome::styleText(control, chrome::Surface::Panel);
        return control;
    }
    HWND button(const wchar_t *title, int id, int x, int y, int width) {
        return widget(L"BUTTON", title, WS_TABSTOP | BS_PUSHBUTTON, id, x, y, width, 32);
    }
    const projectgenerations::Generation *selected() const {
        const int index = static_cast<int>(SendMessageW(rows,LB_GETCURSEL,0,0));
        if (index == LB_ERR || size_t(index) >= model.generations().size()) return nullptr;
        return &model.generations()[size_t(index)];
    }
    void message(const std::string &value) { SetWindowTextW(feedback, wide(value).c_str()); }
    std::string requestID() { return "generation-recovery-" + std::to_string(++requestSerial); }
    void render() {
        if (!rows) return;
        const int old = static_cast<int>(SendMessageW(rows,LB_GETCURSEL,0,0)); SendMessageW(rows,LB_RESETCONTENT,0,0);
        for (const auto &item : model.generations()) SendMessageW(rows,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(rowText(item).c_str()));
        if (!model.generations().empty()) SendMessageW(rows,LB_SETCURSEL,old>=0&&size_t(old)<model.generations().size()?old:0,0);
        const auto *item = selected();
        EnableWindow(rows, !restoring && !operationPending && !model.generations().empty());
        EnableWindow(refresh, !restoring && !operationPending); EnableWindow(restore, !restoring && !operationPending && item);
        EnableWindow(createCheckpoint, !restoring && !operationPending && model.canCreateCheckpoint());
        EnableWindow(deleteCheckpoint, !restoring && !operationPending && item && item->kind == "checkpoint");
        EnableWindow(checkpointName, !restoring && !operationPending && model.canCreateCheckpoint());
        if (!model.message().empty()) message(model.message());
    }
    void request(Json value) {
        try { send(std::move(value)); }
        catch (const std::exception &error) { message(error.what()); }
        render();
    }
    bool confirm() {
        childModal = true;
        const int answer = MessageBoxW(window, L"선택한 세대로 현재 프로젝트를 바꾸고 다시 여시겠습니까?",
            L"프로젝트 복구 지점", MB_YESNO | MB_DEFBUTTON2 | MB_ICONWARNING);
        childModal = false; return answer == IDYES;
    }
    void perform(int id) {
        if (id == Close) { close(); return; }
        if (id == Refresh) { if (!restoring && !operationPending) request(model.listRequest()); return; }
        if (id == CreateCheckpoint) {
            if (restoring || operationPending || !model.canCreateCheckpoint()) return;
            try {
                pendingOperationID = requestID();
                Json command = model.createRequest(narrowStrict(text(checkpointName)), pendingOperationID);
                send(std::move(command)); operationPending = true; render(); message("이름 있는 복구 지점을 저장하고 있습니다…");
            } catch (const std::exception &error) { pendingOperationID.clear(); message(error.what()); render(); }
            return;
        }
        if (id == DeleteCheckpoint) {
            const auto *item = selected(); if (!item || item->kind != "checkpoint" || operationPending) return;
            childModal = true;
            const int answer = MessageBoxW(window, L"선택한 이름 있는 복구 지점을 삭제할까요?", L"프로젝트 복구 지점", MB_YESNO | MB_DEFBUTTON2 | MB_ICONQUESTION);
            childModal = false; if (answer != IDYES) return;
            try {
                pendingOperationID = requestID();
                Json command = model.deleteRequest(item->id, item->kind, pendingOperationID);
                send(std::move(command)); operationPending = true; render(); message("복구 지점을 삭제하고 있습니다…");
            } catch (const std::exception &error) { pendingOperationID.clear(); message(error.what()); render(); }
            return;
        }
        if (id != Restore || restoring || operationPending) return;
        const auto *item = selected(); if (!item || !confirm()) return;
        try {
            pendingRequestID = requestID();
            Json command = model.restoreRequest(item->id, item->kind, pendingRequestID);
            try { send(std::move(command)); restoring = true; }
            catch (const std::exception &error) { pendingRequestID.clear(); message(error.what()); }
            render(); if (restoring) message("프로젝트를 복구하고 있습니다…");
        } catch (const std::exception &error) { message(error.what()); }
    }
    bool discard() {
        if (childModal) return false;
        if (restoring || operationPending) { message("복구 작업 결과를 확인하는 동안에는 닫을 수 없습니다."); return false; }
        return true;
    }
public:
    HWND window{};
    Dialog(HWND parent, HINSTANCE app, HFONT f, int scale, const Json &initial, behaviorui::Send callback)
        : owner(parent), instance(app), font(f), dpi(scale), send(std::move(callback)) {
        if (initial.value("type", std::string()) == "projectGenerations") model.receive(initial);
        WNDCLASSEXW cls{sizeof(cls)}; cls.hInstance = app; cls.lpfnWndProc = proc; cls.lpszClassName = ClassName;
        cls.hCursor = LoadCursor(nullptr, IDC_ARROW); RegisterClassExW(&cls);
        RECT rect; GetWindowRect(parent, &rect);
        window = CreateWindowExW(WS_EX_CONTROLPARENT, ClassName, L"프로젝트 복구 지점",
            WS_POPUP | WS_CAPTION | WS_SYSMENU, rect.left + px(45), rect.top + px(45), px(690), px(460), parent, nullptr, app, this);
        if (!window) throw std::runtime_error("프로젝트 복구 창을 만들지 못했습니다.");
        try {
            chrome::darkTitle(window);
            widget(L"STATIC", L"자동 저장 세대와 이름 있는 복구 지점을 관리합니다. 복구 전에 현재 프로젝트도 자동 보관합니다.", 0, 0, 20, 18, 640, 36);
            rows = widget(L"LISTBOX", L"", WS_TABSTOP | WS_VSCROLL | LBS_NOTIFY | LBS_NOINTEGRALHEIGHT | LBS_HASSTRINGS,
                Rows, 20, 65, 640, 210);
            feedback = widget(L"STATIC", L"", 0, Feedback, 20, 280, 640, 38);
            widget(L"STATIC", L"이름", 0, 0, 20, 328, 90, 27);
            checkpointName = widget(L"EDIT", L"", WS_TABSTOP | WS_BORDER | ES_AUTOHSCROLL, CheckpointName, 115, 325, 270, 29);
            createCheckpoint = button(L"현재 상태 이름 저장", CreateCheckpoint, 400, 324, 160);
            refresh = button(L"새로고침", Refresh, 20, 375, 100);
            deleteCheckpoint = button(L"이름 지점 삭제", DeleteCheckpoint, 225, 375, 120);
            restore = button(L"선택 지점 복구…", Restore, 410, 375, 140);
            button(L"닫기", Close, 570, 375, 90);
            render(); EnableWindow(owner, FALSE); ShowWindow(window, SW_SHOW); SetFocus(rows);
            if (!model.hasCandidates()) request(model.listRequest());
        } catch (...) { DestroyWindow(window); throw; }
    }
    ~Dialog() { if (window) DestroyWindow(window); }
    bool close() { if (!window) return true; if (!discard()) return false; DestroyWindow(window); return true; }
    void receive(const Json &packet) {
        if (!window) return;
        const auto type = packet.value("type", std::string());
        if (type == "projectGenerations") {
            model.receive(packet);
            if (operationPending && model.responseRequestID() == pendingOperationID) { operationPending = false; pendingOperationID.clear(); }
            render(); return;
        }
        if (type == "state" && restoring && packet.value("projectGenerationRestoreRequestId", std::string()) == pendingRequestID) { DestroyWindow(window); return; }
        if ((type == "notice" || type == "connectionError") && packet.contains("message") && packet["message"].is_string()) {
            if (restoring && packet.value("projectGenerationRestoreRequestId", std::string()) == pendingRequestID) {
                restoring = false; pendingRequestID.clear();
            }
            if (operationPending && packet.value("projectGenerationRequestId", std::string()) == pendingOperationID) {
                operationPending = false; pendingOperationID.clear();
            }
            message(packet["message"].get<std::string>());
            render();
            message(packet["message"].get<std::string>());
        }
    }
    void command(int id, int notification) { if (id == Rows && notification == LBN_SELCHANGE) { render(); return; } perform(id); }
    static LRESULT CALLBACK proc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
        auto self = (Dialog *)GetWindowLongPtrW(hwnd, GWLP_USERDATA);
        if (msg == WM_NCCREATE) { self = (Dialog *)((CREATESTRUCTW *)lp)->lpCreateParams; SetWindowLongPtrW(hwnd, GWLP_USERDATA, (LONG_PTR)self); }
        if (!self) return DefWindowProcW(hwnd, msg, wp, lp);
        if (msg == WM_COMMAND) { self->command(LOWORD(wp), HIWORD(wp)); return 0; }
        if (msg == WM_CLOSE) { self->close(); return 0; }
        if (msg == WM_DESTROY) { self->window = nullptr; EnableWindow(self->owner, TRUE); SetForegroundWindow(self->owner); return 0; }
        if (msg == WM_ERASEBKGND) { RECT rect; GetClientRect(hwnd, &rect); chrome::fill((HDC)wp, rect, chrome::panel); return 1; }
        if (msg == WM_DRAWITEM && chrome::drawButton(*(DRAWITEMSTRUCT *)lp)) return TRUE;
        if (msg == WM_CTLCOLORSTATIC || msg == WM_CTLCOLOREDIT || msg == WM_CTLCOLORBTN || msg == WM_CTLCOLORLISTBOX) return chrome::colorControl((HDC)wp, (HWND)lp, msg);
        return DefWindowProcW(hwnd, msg, wp, lp);
    }
};
std::unique_ptr<Dialog> active;
}

bool available(const Json &state) {
    const auto summary = state.value("projectGenerations", Json::array());
    if (state.value("projectRevision", std::string()).size() > 0) return true;
    const bool startupAvailable = startupPacket.value("type", std::string()) == "projectGenerations" &&
        startupPacket.value("generations", Json::array()).is_array() && startupPacket.value("generations", Json::array()).size() > 0;
    return (summary.is_array() && summary.size() > 0) || startupAvailable;
}
bool needsOpen() {
    return !startupPresented && startupPacket.value("type", std::string()) == "projectGenerations" &&
        startupPacket.value("currentProjectUnavailable", false) && startupPacket.value("generations", Json::array()).is_array() &&
        startupPacket.value("generations", Json::array()).size() > 0;
}
void open(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state, behaviorui::Send send) {
    if (active && active->window) { SetForegroundWindow(active->window); return; }
    const bool hasStartupList = startupPacket.value("type", std::string()) == "projectGenerations" &&
        startupPacket.value("generations", Json::array()).is_array() && startupPacket.value("generations", Json::array()).size() > 0;
    Json initial = hasStartupList ? startupPacket : state;
    if (hasStartupList) startupPresented = true;
    active = std::make_unique<Dialog>(owner, instance, font, dpi, initial, std::move(send));
}
void packet(const Json &packet) {
    if (packet.value("type", std::string()) == "projectGenerations" && packet.value("currentProjectUnavailable", false)) {
        startupPacket = packet; startupPresented = false;
    } else if (packet.value("type", std::string()) == "state" && packet.value("projectRevision", std::string()).size() > 0) {
        startupPacket = Json::object(); startupPresented = false;
    }
    if (active) active->receive(packet);
}
bool confirmClose() { return !active || active->close(); }
void shutdown() { active.reset(); startupPacket = Json::object(); startupPresented = false; }
} // namespace generationui
