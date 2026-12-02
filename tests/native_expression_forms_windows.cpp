#include "windows_behavior_driver.hpp"
int wmain(int argc,wchar_t **argv) {
    try {
        check(argc==2,"owned helper image argument required");ownedImage=argv[1];auto main=wait(nullptr,L"Vibereal.NativeStudio");
        int behavior=0;for(int i=0;i<200&&!behavior;++i){behavior=buttonID(main,L"게임 행동…");Sleep(25);}check(behavior>0,"behavior entry missing");
        command(main,behavior);auto manager=wait(L"게임 행동",L"Vibereal.Behavior");
        command(manager,12);command(manager,1);gone(manager); // Visiting empty signals must preserve logic1.
        command(main,behavior);manager=wait(L"게임 행동",L"Vibereal.Behavior");
        signal(manager,L"damage",L"숫자");signal(manager,L"blank",L"문자열·상태");
        check(contains(manager,L"데이터 종류: 문자열·상태"),"localized signal summary missing");
        command(manager,11);command(manager,31);auto rule=ruleWindow();
        command(rule,30);auto choose=wait(L"조건의 변수");select(choose,1000,L"체력 · level:a");command(choose,1);gone(choose);
        auto props=wait(L"조건 비교");select(props,1000,L"미만");auto expression=valueEditor(props,1004);
        source(expression,L"변수",L"한도 · level:b");command(expression,1);gone(expression);command(props,1);gone(props);
        actionNode(rule,0);
        props=actionForm(rule,L"변수 설정",L"체력 · level:a",true);expression=valueEditor(props);
        source(expression,L"계산",L"더하기");node(expression,{0});source(expression,L"변수",L"한도 · level:b");
        node(expression,{1});source(expression,L"계산",L"곱하기");node(expression,{1,0});edit(expression,204,L"2");command(expression,210);
        node(expression,{1,1});edit(expression,204,L"3");command(expression,210);command(expression,1);gone(expression);command(props,1);gone(props);
        // Reopen every layer and apply untouched: no AST loss or scalar rewrite.
        actionNode(rule,0);props=actionForm(rule,L"변수 설정",L"체력 · level:a",true);expression=valueEditor(props);
        command(expression,1);gone(expression);command(props,1);gone(props);
        emit(rule,L"blank · 문자열·상태");props=wait(L"신호 보내기");edit(props,1000,L"");command(props,1);gone(props);
        command(rule,1);gone(rule);
        // Change event: capture new - old into a declared numeric signal.
        command(manager,30);rule=ruleWindow();eventChoice(rule,L"변수 변경");choose=wait(L"변수 선택");select(choose,1000,L"체력 · level:a");command(choose,1);gone(choose);
        emit(rule,L"damage · 숫자");props=wait(L"신호 보내기");expression=valueEditor(props);
        source(expression,L"계산",L"빼기");node(expression,{0});source(expression,L"이벤트 값",L"변경 후 값");node(expression,{1});source(expression,L"이벤트 값",L"변경 전 값");
        command(expression,1);gone(expression);command(props,1);gone(props);command(rule,1);gone(rule);
        // Receiver reads the immutable payload and adds it to total.
        command(manager,30);rule=ruleWindow();eventChoice(rule,L"신호 받기");signalChoice(L"damage · 숫자");
        props=actionForm(rule,L"변수 더하기",L"합계 · level:total");expression=valueEditor(props);source(expression,L"이벤트 값",L"신호로 받은 값");command(expression,1);gone(expression);command(props,1);gone(props);command(rule,1);gone(rule);
        // A signal type change invalidates all dependent rules, retaining drafts.
        command(manager,12);SendMessageW(GetDlgItem(manager,20),LB_SETCURSEL,0,0);command(manager,31);props=wait(L"신호 정의");select(props,1003,L"참/거짓");command(props,1);gone(props);
        command(manager,1);awaitText(manager,L"값 종류");check(IsWindow(manager),"invalid signal declaration accepted");
        command(manager,31);props=wait(L"신호 정의");select(props,1003,L"숫자");command(props,1);gone(props);
        command(manager,1);awaitText(manager,L"수식 테스트 거절");command(manager,1);gone(manager);
        int play=buttonID(main,L"플레이");check(play>0,"play button missing");command(main,play);
        command(main,273);auto runtime=wait(L"실행 변수 · 읽기 전용",L"Vibereal.RuntimeVariables");awaitText(runtime,L"level:a = 16");awaitText(runtime,L"level:total = 13");PostMessageW(runtime,WM_CLOSE,0,0);
        std::puts("PASS owned Win32 behavior UI: legacy no-op, typed signals, variable condition, nested arithmetic reopen, old/new and payload, empty string, invalid signal repair, host rejection draft, runtime result");return 0;
    }catch(const std::exception &e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}
}
