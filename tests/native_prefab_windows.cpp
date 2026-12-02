// Operates only a uniquely copied helper image, validated for every HWND.
#include "windows_behavior_driver.hpp"
void finish(HWND w) {
    command(w, 1);
    gone(w);
}
void selectRow(HWND w, int id, int row) {
    auto list = GetDlgItem(w, id);
    check(list != nullptr, "list missing");
    SendMessageW(list, LB_SETCURSEL, row, 0);
    SendMessageW(w, WM_COMMAND, MAKEWPARAM(id, LBN_SELCHANGE), reinterpret_cast<LPARAM>(list));
}
void bounds(HWND w) {
    RECT client{};
    GetClientRect(w, &client);
    struct Query {
        HWND root;
        RECT client;
        bool okay = true;
    } q{w, client};
    EnumChildWindows(
        w,
        [](HWND c, LPARAM p) -> BOOL {
            auto &q = *reinterpret_cast<Query *>(p);
            if (!IsWindowVisible(c))
                return TRUE;
            wchar_t cls[40]{};
            GetClassNameW(c, cls, 40);
            if (_wcsicmp(cls, L"BUTTON"))
                return TRUE;
            RECT r{};
            GetWindowRect(c, &r);
            MapWindowPoints(nullptr, q.root, reinterpret_cast<POINT *>(&r), 2);
            q.okay &= r.left >= 0 && r.top >= 0 && r.right <= q.client.right && r.bottom <= q.client.bottom;
            return TRUE;
        },
        reinterpret_cast<LPARAM>(&q));
    check(q.okay, "visible button clipped");
}
HWND definition(HWND main) {
    command(main, 401);
    auto lib = wait(L"프로젝트 프리팹", L"Vibereal.PrefabLibrary");
    bounds(lib);
    command(lib, 31);
    auto editor = wait(L"프리팹 원본 편집", L"Vibereal.PrefabDefinition");
    bounds(editor);
    return editor;
}
int wmain(int argc, wchar_t **argv) {
    try {
        check(argc >= 2, "owned helper required");
        ownedImage = argv[1];
        auto main = wait(nullptr, L"Vibereal.NativeStudio");
        for (int i = 0; i < 200 && !buttonID(main, L"게임 행동…"); ++i)
            Sleep(25);
        command(main, 400);
        check(IsWindowVisible(GetDlgItem(main, 404)), "prefab drawer list missing");
        bounds(main);
        auto editor = definition(main);
        if (argc == 3 && std::wstring(argv[2]) == L"--usage") {
            command(editor, 35);
            auto inputs = wait(L"프리팹 외부 입력");
            pick(inputs, 10, L"변수 · 타입과 상태");
            command(inputs, 31);
            auto metadata = wait(L"프리팹 입력 정의");
            edit(metadata, 1000, L"외부 점수");
            finish(metadata);
            finish(inputs);
            command(editor, 36);
            auto choice = wait(L"원본 입력 · 사용처 선택");
            select(choice, 1000, L"보조 레벨 / 다른 문");
            finish(choice);
            auto bindings = wait(L"보조 레벨 / 다른 문");
            command(bindings, 30);
            auto value = wait(L"외부 입력 연결");
            select(value, 1000, L"두 번째 레벨 값 · level:elsewhere");
            finish(value);
            finish(bindings);
            finish(editor);
            std::puts("PASS source input and another-level instance binding are one atomic request using that level's "
                      "candidates");
            return 0;
        }
        if (argc == 3 && std::wstring(argv[2]) == L"--noop") {
            command(editor, 1);
            std::puts("NOOP_PENDING");
            std::fflush(stdout);
            Sleep(200);
            check(IsWindow(editor) && !IsWindowEnabled(GetDlgItem(editor, 1)), "no-op closed without receipt");
            gone(editor);
            std::puts("PASS unchanged revision source save closes only on exact receipt");
            return 0;
        }
        if (argc == 3 && std::wstring(argv[2]) == L"--disconnect") {
            command(editor, 10);
            auto name = wait(L"프리팹 이름");
            edit(name, 1000, L"연결 종료 시 보존할 초안");
            finish(name);
            command(editor, 1);
            std::puts("DISCONNECT_PENDING");
            std::fflush(stdout);
            awaitText(editor, L"연결이 끊겼습니다");
            check(IsWindow(editor) && IsWindowVisible(editor) && contains(editor, L"연결 종료 시 보존할 초안"),
                  "connection loss destroyed draft");
            command(editor, 2);
            gone(editor);
            std::puts("PASS connection loss preserves visible source draft and prevents save");
            return 0;
        }
        if (argc == 3 && std::wstring(argv[2]) == L"--stale") {
            command(editor, 10);
            auto name = wait(L"프리팹 이름");
            edit(name, 1000, L"보존할 초안");
            finish(name);
            std::puts("DRAFT_OPEN");
            std::fflush(stdout);
            awaitText(editor, L"다른 작업이 프로젝트를 변경");
            command(editor, 1);
            check(IsWindow(editor), "stale draft closed");
            check(contains(editor, L"보존할 초안"), "stale draft discarded");
            command(editor, 2);
            std::puts("PASS stale source draft remains visible and cannot apply");
            return 0;
        }
        command(editor, 10);
        auto form = wait(L"프리팹 이름");
        edit(form, 1000, L"공용 문 수정");
        finish(form);
        command(editor, 31);
        form = wait(L"프리팹 액터 속성");
        edit(form, 1000, L"원본 문");
        edit(form, 1003, L"#336699");
        finish(form);
        command(editor, 33);
        auto components = wait(L"컴포넌트", L"Vibereal.Behavior");
        command(components, 31);
        form = wait(L"표시");
        select(form, 1000, L"구");
        finish(form);
        finish(components);
        command(editor, 34);
        auto behavior = wait(L"프리팹 행동 초안", L"Vibereal.Behavior");
        check(!IsWindowEnabled(GetDlgItem(behavior, 14)), "project functions not read only");
        command(behavior, 11);
        command(behavior, 31);
        auto rule = ruleWindow();
        actionNode(rule, 0);
        auto action = actionForm(rule, L"변수 설정", L"외부 상태 · binding:state", true);
        edit(action, 1000, L"7");
        finish(action);
        finish(rule);
        finish(behavior);
        command(editor, 1);
        Sleep(200);
        check(IsWindow(editor) && !IsWindowEnabled(GetDlgItem(editor, 1)),
              "unrelated notice or uncorrelated state completed pending request");
        awaitText(editor, L"프리팹 테스트 거절");
        check(contains(editor, L"공용 문 수정"), "rejected source name lost");
        command(editor, 1);
        gone(editor);
        auto lib = wait(L"프로젝트 프리팹", L"Vibereal.PrefabLibrary");
        command(lib, 2);
        gone(lib);
        command(main, 403);
        auto instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
        bounds(instance);
        check(SendMessageW(GetDlgItem(instance, 20), LB_GETCOUNT, 0, 0) >= 2, "order override row missing");
        SendMessageW(GetDlgItem(instance, 20), LB_SETSEL, TRUE, 1);
        command(instance, 30);
        gone(instance);
        command(main, 405);
        auto place = wait(L"프리팹 배치", L"Vibereal.PrefabPlace");
        bounds(place);
        command(place, 1);
        awaitText(place, L"필수 입력 연결");
        command(place, 31);
        auto bindings = wait(L"프리팹 입력 연결");
        bounds(bindings);
        command(bindings, 1);
        awaitText(bindings, L"필수 입력을 모두 연결");
        command(bindings, 30);
        form = wait(L"외부 입력 연결");
        select(form, 1000, L"외부 상태 · game:state");
        finish(form);
        finish(bindings);
        finish(place);
        command(main, 403);
        instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
        command(instance, 33);
        bindings = wait(L"프리팹 입력 연결");
        command(bindings, 30);
        form = wait(L"외부 입력 연결");
        select(form, 1000, L"대체 상태 · game:state2");
        finish(form);
        finish(bindings);
        awaitText(instance, L"입력 테스트 거절");
        command(instance, 33);
        bindings = wait(L"프리팹 입력 연결");
        command(bindings, 30);
        form = wait(L"외부 입력 연결");
        check(text(GetDlgItem(form, 1000)) == L"대체 상태 · game:state2", "rejected binding draft lost");
        finish(form);
        finish(bindings);
        gone(instance);
        command(main, 403);
        instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
        command(instance, 31);
        auto confirmation = wait(L"원본에 적용", L"#32770");
        command(confirmation, IDYES);
        gone(confirmation);
        gone(instance);
        command(main, 403);
        instance = wait(L"프리팹 인스턴스 · 재정의", L"Vibereal.PrefabInstance");
        command(instance, 32);
        confirmation = wait(L"프리팹 연결 해제", L"#32770");
        command(confirmation, IDYES);
        gone(confirmation);
        gone(instance);
        command(main, 401);
        lib = wait(L"프로젝트 프리팹", L"Vibereal.PrefabLibrary");
        command(lib, 33);
        auto remove = wait(L"프리팹 원본 삭제");
        SendMessageW(GetDlgItem(remove, 30), BM_SETCHECK, BST_CHECKED, 0);
        finish(remove);
        command(lib, 2);
        gone(lib);
        selectRow(main, 121, 2);
        command(main, 402);
        auto capture = wait(L"선택 계층을 프리팹으로 저장", L"Vibereal.PrefabCapture");
        bounds(capture);
        edit(capture, 10, L"새 스위치 원본");
        finish(capture);
        std::puts("PASS owned native drawer/source hierarchy+components+binding behavior draft, exact rejected retry, "
                  "rule-order revert and explicit placement binding");
        return 0;
    } catch (const std::exception &e) {
        std::fprintf(stderr, "FAIL %s\n", e.what());
        return 1;
    }
}
