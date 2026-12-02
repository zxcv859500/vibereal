// Drives the real Win32 controls used by native_transform_windows.py.
// Build as a console program with -std=c++17 -municode -static -luser32 -lgdi32.
#include <windows.h>
#include <cstdio>
#include <stdexcept>
#include <string>
#include <vector>

namespace {
void require(bool condition, const char *message) {
    if (!condition) throw std::runtime_error(message);
}
std::wstring text(HWND window) {
    wchar_t buffer[2048]{};
    SendMessageW(window, WM_GETTEXT, 2048, reinterpret_cast<LPARAM>(buffer));
    return buffer;
}
std::vector<HWND> controls(HWND window, const wchar_t *className) {
    struct Context { const wchar_t *className; std::vector<HWND> result; } context{className, {}};
    EnumChildWindows(window, [](HWND child, LPARAM data) -> BOOL {
        auto &context = *reinterpret_cast<Context *>(data);
        wchar_t name[80]{};
        GetClassNameW(child, name, 80);
        if (!_wcsicmp(name, context.className)) context.result.push_back(child);
        return TRUE;
    }, reinterpret_cast<LPARAM>(&context));
    return context.result;
}
HWND button(HWND window, const wchar_t *name) {
    for (HWND control : controls(window, L"BUTTON"))
        if (text(control) == name) return control;
    throw std::runtime_error("button not found");
}
void click(HWND control) {
    SendMessageW(control, BM_CLICK, 0, 0);
    Sleep(50);
}
HWND form() {
    for (int attempt = 0; attempt < 100; ++attempt) {
        if (HWND window = FindWindowW(L"Vibereal.Settings", nullptr)) return window;
        Sleep(20);
    }
    throw std::runtime_error("transform dialog did not open");
}
void select(HWND window, int row) {
    HWND outliner = nullptr;
    for (HWND control : controls(window, L"LISTBOX"))
        if (IsWindowVisible(control) && SendMessageW(control, LB_GETCOUNT, 0, 0) == 5) outliner = control;
    require(outliner != nullptr, "fixture outliner not found");
    SendMessageW(outliner, LB_SETCURSEL, row, 0);
    SendMessageW(window, WM_COMMAND, MAKEWPARAM(GetDlgCtrlID(outliner), LBN_SELCHANGE),
                 reinterpret_cast<LPARAM>(outliner));
    Sleep(50);
}
} // namespace

int wmain(int argc, wchar_t **argv) {
    try {
        HWND window = FindWindowW(L"Vibereal.NativeStudio", nullptr);
        require(window != nullptr, "native editor window not found");
        select(window, 3);
        click(button(window, L"변환…"));
        HWND dialog = form();
        const auto explanation = text(GetDlgItem(dialog, 900));
        require(explanation.find(L"형식 4") != std::wstring::npos &&
                explanation.find(L"강체 물리") != std::wstring::npos &&
                explanation.find(L"9.81") != std::wstring::npos,
                "format 4 physics and default gravity explanation missing");
        HWND feedback = GetDlgItem(dialog, 900);
        RECT available{}, required{};
        GetClientRect(feedback, &available);
        required = available;
        HDC dc = GetDC(feedback);
        auto oldFont = SelectObject(dc, reinterpret_cast<HFONT>(SendMessageW(feedback, WM_GETFONT, 0, 0)));
        DrawTextW(dc, explanation.c_str(), int(explanation.size()), &required,
                  DT_CALCRECT | DT_WORDBREAK | DT_NOPREFIX);
        SelectObject(dc, oldFont);
        ReleaseDC(feedback, dc);
        require(required.bottom <= available.bottom, "physics explanation is clipped");
        if (argc == 2 && std::wstring(argv[1]) == L"--identity") {
            const auto edits = controls(dialog, L"EDIT");
            require(edits.size() == 6, "rotation and axis-scale fields missing");
            for (int i = 0; i < 6; ++i)
                require(std::stod(text(edits[i])) == (i < 3 ? 0 : 1), "identity defaults changed");
            click(button(dialog, L"적용"));
            require(!IsWindow(dialog), "identity transform was not submitted");
            std::puts("Native transform identity defaults and physics explanation passed");
            return 0;
        }
        auto combos = controls(dialog, L"COMBOBOX");
        require(combos.size() == 1, "parent selector missing");
        require(SendMessageW(combos[0], CB_GETCOUNT, 0, 0) == 3, "self or descendant offered as parent");
        click(button(dialog, L"취소"));

        select(window, 4);
        click(button(window, L"변환…"));
        dialog = form();
        const auto edits = controls(dialog, L"EDIT");
        require(edits.size() == 6, "rotation and axis-scale fields missing");
        SendMessageW(edits[1], WM_SETTEXT, 0, reinterpret_cast<LPARAM>(L"900"));
        click(button(dialog, L"적용"));
        require(IsWindow(dialog), "invalid rotation was submitted");
        require(text(GetDlgItem(dialog, 900)).find(L"-360~360") != std::wstring::npos,
                "rotation limit explanation missing");

        const wchar_t *values[] = {L"10", L"45", L"-20", L"2", L"1", L"0.5"};
        for (int i = 0; i < 6; ++i)
            SendMessageW(edits[i], WM_SETTEXT, 0, reinterpret_cast<LPARAM>(values[i]));
        combos = controls(dialog, L"COMBOBOX");
        require(SendMessageW(combos[0], CB_GETCOUNT, 0, 0) == 4, "valid parents omitted");
        SendMessageW(combos[0], CB_SETCURSEL, 3, 0);
        click(button(dialog, L"적용"));
        require(!IsWindow(dialog), "valid transform was not submitted");
        std::puts("Native transform dialog: hierarchy choices, bounds, rotation and axis scale passed");
        return 0;
    } catch (const std::exception &error) {
        std::fprintf(stderr, "Native transform dialog: %s\n", error.what());
        return 2;
    }
}
