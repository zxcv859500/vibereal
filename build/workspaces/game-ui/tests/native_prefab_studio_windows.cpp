// Actual HWND forms; every dialog is checked against the unique copied helper image.
#define wmain prefabFixtureMain
#include "native_prefab_windows.cpp"
#undef wmain

void barrier(const char *label) {
    std::printf("MARK %s\n", label);
    std::fflush(stdout);
    check(std::getchar() == '\n', "host verification barrier failed");
}
void history(HWND main, int id, const char *label) {
    command(main, id);
    const wchar_t *expected = id == 110 ? L"실행 취소" : L"다시 실행";
    bool shown = false;
    for (int i = 0; i < 400 && !shown; ++i) {
        for (HWND child = GetWindow(main, GW_CHILD); child; child = GetWindow(child, GW_HWNDNEXT)) {
            wchar_t cls[40]{};
            GetClassNameW(child, cls, 40);
            // Ignore toolbar buttons bearing the same words. The status label
            // is updated only after the new state reaches the native UI.
            if (!_wcsicmp(cls, L"STATIC") && text(child) == expected)
                shown = true;
        }
        if (!shown)
            Sleep(25);
    }
    check(shown, "native history state did not reach status label");
    barrier(label);
}
void consoleRequest(HWND main, const wchar_t *value) {
    command(main, 126);
    HWND input = nullptr;
    for (HWND child = GetWindow(main, GW_CHILD); child; child = GetWindow(child, GW_HWNDNEXT)) {
        wchar_t cls[40]{};
        GetClassNameW(child, cls, 40);
        if (!_wcsicmp(cls, L"EDIT") && (GetWindowLongPtrW(child, GWL_STYLE) & ES_MULTILINE) &&
            SendMessageW(child, EM_GETLIMITTEXT, 0, 0) == 4000)
            input = child;
    }
    check(input != nullptr, "native vibe console missing");
    check(SendMessageW(input, WM_SETTEXT, 0, reinterpret_cast<LPARAM>(value)) != 0, "console text failed");
    command(main, 120);
}
void pressE(HWND main) {
    auto view = FindWindowExW(main, nullptr, L"Vibereal.Viewport", nullptr);
    check(view != nullptr, "owned viewport missing");
    PostMessageW(view, WM_KEYDOWN, 'E', 0);
    Sleep(140);
    PostMessageW(view, WM_KEYUP, 'E', 1u << 31);
}
void selectLastRoot(HWND main) {
    auto list = GetDlgItem(main, 121);
    int chosen = -1;
    for (int i = 0; i < SendMessageW(list, LB_GETCOUNT, 0, 0); ++i) {
        wchar_t value[512]{};
        SendMessageW(list, LB_GETTEXT, i, reinterpret_cast<LPARAM>(value));
        if (std::wstring(value).find(L"윈도 원본문") != std::wstring::npos)
            chosen = i;
    }
    check(chosen >= 0, "placed root missing from outliner");
    selectRow(main, 121, chosen);
}
void setInspectorColor(HWND main, const wchar_t *before, const wchar_t *after) {
    HWND color = nullptr;
    for (HWND child = GetWindow(main, GW_CHILD); child; child = GetWindow(child, GW_HWNDNEXT)) {
        wchar_t cls[40]{};
        GetClassNameW(child, cls, 40);
        if (!_wcsicmp(cls, L"EDIT") && IsWindowVisible(child) && text(child) == before)
            color = child;
    }
    check(color != nullptr, "owned actor color edit missing");
    SendMessageW(color, WM_SETTEXT, 0, reinterpret_cast<LPARAM>(after));
    command(main, 117);
}
int wmain(int argc, wchar_t **argv) {
    try {
        check(argc == 2 || (argc == 3 && std::wstring(argv[2]) == L"--full"), "owned helper required");
        bool full = argc == 3;
        ownedImage = argv[1];
        auto main = wait(nullptr, L"Vibereal.NativeStudio");
        for (int i = 0; i < 300 && !buttonID(main, L"게임 행동…"); ++i)
            Sleep(25);
        selectRow(main, 121, 2);
        consoleRequest(main, L"윈도 공용 문 프리팹으로 저장");
        auto capture = wait(L"선택 계층을 프리팹으로 저장", L"Vibereal.PrefabCapture");
        check(text(GetDlgItem(capture, 10)) == L"윈도 공용 문", "natural create name lost");
        auto rules = GetDlgItem(capture, 20);
        int expectedRules = full ? 5 : 4;
        for (int i = 0; i < 200 && SendMessageW(rules, LB_GETCOUNT, 0, 0) != expectedRules; ++i)
            Sleep(25);
        check(SendMessageW(rules, LB_GETCOUNT, 0, 0) == expectedRules, "capture rule list incomplete");
        check(SendMessageW(rules, LB_GETSELCOUNT, 0, 0) == 0, "capture rules were implicitly selected");
        for (auto name : {L"travel", L"interact", L"pulse"}) {
            auto row = SendMessageW(rules, LB_FINDSTRINGEXACT, -1, reinterpret_cast<LPARAM>(name));
            check(row >= 0, "capture rule missing");
            SendMessageW(rules, LB_SETSEL, TRUE, row);
        }
        finish(capture);
        barrier("captured");

        auto source = definition(main);
        command(source, 31);
        auto properties = wait(L"프리팹 액터 속성");
        edit(properties, 1000, L"윈도 원본문");
        edit(properties, 1003, L"#336699");
        finish(properties);
        command(source, 1);
        awaitText(source, L"프로젝트가 변경");
        command(source, 31);
        properties = wait(L"프리팹 액터 속성");
        check(text(GetDlgItem(properties, 1000)) == L"윈도 원본문" &&
                  text(GetDlgItem(properties, 1003)) == L"#336699",
              "actual host rejection discarded source draft");
        command(properties, 2);
        gone(properties);
        command(source, 1);
        gone(source);
        command(wait(L"프로젝트 프리팹", L"Vibereal.PrefabLibrary"), 2);
        barrier("source");

        consoleRequest(main, L"윈도 공용 문 프리팹 배치");
        auto place = wait(L"프리팹 배치", L"Vibereal.PrefabPlace");
        command(place, 1);
        awaitText(place, L"필수 입력 연결");
        command(place, 30);
        auto transform = wait(L"프리팹 배치 변환");
        edit(transform, 1000, L"40");
        finish(transform);
        command(place, 31);
        auto bindings = wait(L"프리팹 입력 연결");
        const wchar_t *choices[] = {L"플레이어 · hero", L"key · game:key", L"public · public"};
        for (int i = 0; i < 3; ++i) {
            selectRow(bindings, 20, i);
            command(bindings, 30);
            auto target = wait(L"외부 입력 연결");
            select(target, 1000, choices[i]);
            finish(target);
        }
        selectRow(bindings, 20, 3);
        command(bindings, 30);
        auto target = wait(L"포탈 레벨 연결");
        select(target, 1000, L"b");
        finish(target);
        target = wait(L"포탈 도착 지점");
        select(target, 1000, L"도착 지점");
        finish(target);
        finish(bindings);
        finish(place);
        barrier("placed");

        consoleRequest(main, L"프리팹 재정의 복원");
        auto instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
        command(instance, 30);
        awaitText(instance, L"되돌릴 재정의");
        command(instance, 2);
        consoleRequest(main, L"프리팹 원본 적용");
        instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
        command(wait(L"원본에 적용", L"#32770"), IDNO);
        command(instance, 2);
        consoleRequest(main, L"프리팹 연결 해제");
        instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
        command(wait(L"프리팹 연결 해제", L"#32770"), IDNO);
        command(instance, 2);
        barrier("prompts");

        history(main, 110, "undo");
        history(main, 111, "redo");
        if (!full) {
            history(main, 110, "unplaced");
        }
        command(main, 112);
        barrier("playing");
        command(main, 273);
        auto runtime = wait(L"실행 변수 · 읽기 전용", L"Vibereal.RuntimeVariables");
        pressE(main);
        awaitText(runtime, L"entity:door:opens = 1");
        awaitText(runtime, L"level:pulseCount = 1");
        barrier("opened");
        pressE(main);
        barrier("portal");
        PostMessageW(runtime, WM_CLOSE, 0, 0);
        command(main, 113);
        barrier("stopped");
        if (full) {
            selectLastRoot(main);
            command(main, 403);
            instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
            command(instance, 33);
            bindings = wait(L"프리팹 입력 연결");
            const wchar_t *alternatives[] = {L"대체 표시 대상 · otherActor", L"otherKey · game:otherKey", L"otherPublic · otherPublic"};
            for (int i = 0; i < 3; ++i) {
                selectRow(bindings, 20, i);
                command(bindings, 30);
                target = wait(L"외부 입력 연결");
                select(target, 1000, alternatives[i]);
                finish(target);
            }
            selectRow(bindings, 20, 3);
            command(bindings, 30);
            target = wait(L"포탈 레벨 연결");
            select(target, 1000, L"b");
            finish(target);
            target = wait(L"포탈 도착 지점");
            select(target, 1000, L"대체 도착 지점");
            finish(target);
            finish(bindings);
            gone(instance);
            barrier("bound");
            history(main, 110, "bindingUndo");
            history(main, 111, "bindingRedo");

            selectLastRoot(main);
            setInspectorColor(main, L"#336699", L"#ee8844");
            barrier("overridden");
            consoleRequest(main, L"프리팹 재정의 복원");
            instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
            check(SendMessageW(GetDlgItem(instance, 20), LB_GETCOUNT, 0, 0) == 1, "color override list missing");
            SendMessageW(GetDlgItem(instance, 20), LB_SETSEL, TRUE, 0);
            command(instance, 30);
            gone(instance);
            barrier("reverted");
            setInspectorColor(main, L"#336699", L"#22aa88");
            barrier("overriddenAgain");
            consoleRequest(main, L"프리팹 원본 적용");
            instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
            command(wait(L"원본에 적용", L"#32770"), IDYES);
            gone(instance);
            barrier("applied");
            consoleRequest(main, L"프리팹 연결 해제");
            instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
            command(wait(L"프리팹 연결 해제", L"#32770"), IDYES);
            gone(instance);
            barrier("unpacked");
            history(main, 110, "unpackUndo");

            command(main, 401);
            auto library = wait(L"프로젝트 프리팹", L"Vibereal.PrefabLibrary");
            command(library, 33);
            auto removal = wait(L"프리팹 원본 삭제");
            SendMessageW(GetDlgItem(removal, 30), BM_SETCHECK, BST_CHECKED, 0);
            finish(removal);
            command(library, 2);
            gone(library);
            barrier("deleted");
            history(main, 110, "deleteUndo");
        }
        std::puts("PASS owned Win32 natural prefab prompts, explicit capture/bindings, real host rejected source retry, undo/redo, native E edges and runtime variables");
        return 0;
    } catch (const std::exception &error) {
        std::fprintf(stderr, "FAIL %s\n", error.what());
        return 1;
    }
}
