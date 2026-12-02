// Win32 controller for native_behavior_windows.py. Build with -municode -luser32 -lgdi32.
#include <windows.h>
#include <commctrl.h>
#include <cstdio>
#include <stdexcept>
#include <string>

void check(bool value, const char *message) { if (!value) throw std::runtime_error(message); }
std::wstring text(HWND w) { wchar_t value[4096]{}; SendMessageW(w,WM_GETTEXT,4096,reinterpret_cast<LPARAM>(value)); return value; }
DWORD ownedPID=0;
std::wstring ownedImage;
HWND wait(const wchar_t *title, const wchar_t *cls=L"Vibereal.BehaviorForm") {
    struct Query {const wchar_t *title,*cls;HWND found=nullptr;} q{title,cls};
    for(int i=0;i<400;++i) {
        EnumWindows([](HWND w,LPARAM p)->BOOL {
            auto &q=*reinterpret_cast<Query*>(p);wchar_t cls[128]{};GetClassNameW(w,cls,128);
            if(!IsWindowVisible(w)||std::wstring(cls)!=q.cls)return TRUE;
            DWORD pid=0;GetWindowThreadProcessId(w,&pid);if(ownedPID&&pid!=ownedPID)return TRUE;
            auto process=OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION,FALSE,pid);if(!process)return TRUE;
            wchar_t image[32768]{};DWORD size=32768;bool match=QueryFullProcessImageNameW(process,0,image,&size)&&!_wcsicmp(image,ownedImage.c_str());CloseHandle(process);
            if(!match||(q.title&&text(w)!=q.title))return TRUE;
            ownedPID=pid;q.found=w;return FALSE;
        },reinterpret_cast<LPARAM>(&q));
        if(q.found)return q.found;Sleep(25);
    }
    std::fwprintf(stderr,L"missing owned dialog: %ls\n",title?title:cls);throw std::runtime_error("dialog did not open");
}
void gone(HWND w) { for (int i=0;i<200 && IsWindow(w);++i) Sleep(25); if(IsWindow(w)){std::fwprintf(stderr,L"Open dialog: %ls\n",text(w).c_str());EnumChildWindows(w,[](HWND c,LPARAM)->BOOL{auto t=text(c);if(IsWindowVisible(c)&&!t.empty())std::fwprintf(stderr,L"  %d: %ls\n",GetDlgCtrlID(c),t.c_str());return TRUE;},0);}check(!IsWindow(w),"dialog did not close"); }
void command(HWND w,int id) { PostMessageW(w,WM_COMMAND,id,0); Sleep(40); }
void edit(HWND w,int id,const wchar_t *value) {
    auto control=GetDlgItem(w,id);
    if(!control){std::fprintf(stderr,"edit missing, id=%d\n",id);throw std::runtime_error("edit missing");}
    check(SendMessageW(control,WM_SETTEXT,0,reinterpret_cast<LPARAM>(value))!=0,"edit text not accepted");
}
void select(HWND w,int id,const wchar_t *label) {
    auto control=GetDlgItem(w,id); auto index=SendMessageW(control,CB_FINDSTRINGEXACT,-1,reinterpret_cast<LPARAM>(label));
    check(index>=0,"choice missing"); SendMessageW(control,CB_SETCURSEL,index,0);
}
bool contains(HWND w,const wchar_t *needle) {
    struct Search { const wchar_t *needle; bool found; } query{needle,false};
    EnumChildWindows(w,[](HWND c,LPARAM data)->BOOL { auto &q=*reinterpret_cast<Search*>(data); if(text(c).find(q.needle)!=std::wstring::npos)q.found=true;return TRUE;},reinterpret_cast<LPARAM>(&query));
    return query.found;
}
void awaitText(HWND w,const wchar_t *needle) { for(int i=0;i<200 && !contains(w,needle);++i)Sleep(25);check(contains(w,needle),"expected validation feedback missing"); }
void behaviorNotice(HWND manager) {
    HWND feedback=nullptr;
    EnumChildWindows(manager,[](HWND w,LPARAM p)->BOOL {
        if(text(w).find(L"사용자 정의 모드")!=std::wstring::npos)*reinterpret_cast<HWND*>(p)=w;
        return TRUE;
    },reinterpret_cast<LPARAM>(&feedback));
    check(feedback!=nullptr,"custom-mode explanation missing");
    const auto explanation=text(feedback);
    check(explanation.find(L"수정·가시·관문 포탈")!=std::wstring::npos && explanation.find(L"이동·승패는 행동으로")!=std::wstring::npos,"custom-mode behavior contract missing");
    RECT available{},required{},position{},button{},client{};GetClientRect(feedback,&available);required=available;
    HDC dc=GetDC(feedback);auto oldFont=SelectObject(dc,reinterpret_cast<HFONT>(SendMessageW(feedback,WM_GETFONT,0,0)));
    DrawTextW(dc,explanation.c_str(),int(explanation.size()),&required,DT_CALCRECT|DT_WORDBREAK|DT_NOPREFIX);
    SelectObject(dc,oldFont);ReleaseDC(feedback,dc);
    check(required.bottom<=available.bottom,"custom-mode explanation clipped");
    GetWindowRect(feedback,&position);GetWindowRect(GetDlgItem(manager,1),&button);
    check(position.bottom<=button.top,"custom-mode explanation overlaps apply button");
    MapWindowPoints(nullptr,manager,reinterpret_cast<POINT*>(&button),2);GetClientRect(manager,&client);
    check(button.bottom<=client.bottom,"apply button clipped");
}
int menuID(HMENU menu,const wchar_t *label) {
    for(int i=0;i<GetMenuItemCount(menu);++i) {
        wchar_t value[256]{};GetMenuStringW(menu,i,value,256,MF_BYPOSITION);
        if(std::wstring(value)==label)return GetMenuItemID(menu,i);
        if(auto child=GetSubMenu(menu,i)){int id=menuID(child,label);if(id>0)return id;}
    }
    return 0;
}
int buttonID(HWND window,const wchar_t *label) {
    struct Search {const wchar_t *label;int id;} query{label,0};
    EnumChildWindows(window,[](HWND w,LPARAM p)->BOOL {
        auto &q=*reinterpret_cast<Search*>(p);wchar_t cls[64]{};GetClassNameW(w,cls,64);
        if(!_wcsicmp(cls,L"BUTTON") && IsWindowVisible(w) && text(w)==q.label)q.id=GetDlgCtrlID(w);
        return TRUE;
    },reinterpret_cast<LPARAM>(&query));return query.id;
}
void variable(HWND manager,const wchar_t *id,const wchar_t *name,const wchar_t *scope,const wchar_t *type,const wchar_t *options=nullptr) {
    command(manager,30); auto metadata=wait(L"변수 정의");
    edit(metadata,1000,id);edit(metadata,1003,name);select(metadata,1006,scope);select(metadata,1009,type);
    if(options)edit(metadata,1012,options);
    command(metadata,1); auto initial=wait(L"변수 초기값");
    if(std::wstring(scope)==L"엔티티") SendMessageW(GetDlgItem(initial,1003),CB_SETCURSEL,1,0);
    command(initial,1);gone(initial);
}
void action(HWND rule,const wchar_t *type,const wchar_t *variableName=nullptr,const wchar_t *value=nullptr) {
    command(rule,40);auto choose=wait(L"행동 선택");select(choose,1000,type);command(choose,1);gone(choose);
    if(variableName) {
        auto variable=wait(L"변수 선택");select(variable,1000,variableName);command(variable,1);gone(variable);
    }
    if(std::wstring(type)==L"불리언 반전")return;
    auto properties=wait(type);
    if(std::wstring(type)==L"변수 설정")select(properties,1000,value);
    else if(std::wstring(type)==L"표시 전환") {
        command(properties,1001);auto value=wait(L"값 선택 · 수식 편집",L"Vibereal.ValueEditor");
        select(value,201,L"액터");SendMessageW(value,WM_COMMAND,MAKEWPARAM(201,CBN_SELCHANGE),reinterpret_cast<LPARAM>(GetDlgItem(value,201)));
        select(value,203,L"문");SendMessageW(value,WM_COMMAND,MAKEWPARAM(203,CBN_SELCHANGE),reinterpret_cast<LPARAM>(GetDlgItem(value,203)));
        command(value,210);command(value,1);gone(value);SendMessageW(GetDlgItem(properties,1003),BM_SETCHECK,BST_UNCHECKED,0);
    } else edit(properties,1000,value);
    command(properties,1);gone(properties);
}
int actionIndex(HWND rule, bool count=false) {auto tree=GetDlgItem(rule,21);auto selected=TreeView_GetSelection(tree);int i=0;for(auto node=TreeView_GetChild(tree,TreeView_GetRoot(tree));node;node=TreeView_GetNextSibling(tree,node),++i)if(!count&&node==selected)return i;return count?i:-1;}
void selectAction(HWND rule,int index){auto tree=GetDlgItem(rule,21);auto node=TreeView_GetChild(tree,TreeView_GetRoot(tree));while(index-->0&&node)node=TreeView_GetNextSibling(tree,node);check(node!=nullptr,"action missing");TreeView_SelectItem(tree,node);}
int wmain(int argc,wchar_t **argv) {
    try {
        check(argc>=2,"owned helper image required");ownedImage=argv[1];
        if(argc==3 && std::wstring(argv[2])==L"--player") {
            auto main=wait(nullptr,L"Vibereal.GamePlayer");auto view=FindWindowExW(main,nullptr,L"Vibereal.GameViewport",nullptr);
            check(view!=nullptr,"game viewport missing");awaitText(main,L"사용자 정의 게임");
            PostMessageW(view,WM_KEYDOWN,'E',0);Sleep(100);PostMessageW(view,WM_KEYUP,'E',1LL<<31);Sleep(100);
            std::puts("PASS: packaged player custom HUD and KeyE");return 0;
        }
        auto main=wait(nullptr,L"Vibereal.NativeStudio");
        if(argc==3 && std::wstring(argv[2])==L"--notice") {
            int id=0;for(int i=0;i<200 && !id;++i){id=buttonID(main,L"게임 행동…");Sleep(25);}
            check(id>0,"behavior entry missing");command(main,id);auto manager=wait(L"게임 행동",L"Vibereal.Behavior");
            behaviorNotice(manager);command(manager,2);gone(manager);
            std::puts("PASS: custom-mode explanation, text height and apply-button bounds");return 0;
        }
        if(argc==3 && std::wstring(argv[2])==L"--stale") {
            int id=0;for(int i=0;i<200 && !id;++i){id=buttonID(main,L"게임 행동…");Sleep(25);}
            check(id>0,"behavior entry missing");command(main,id);auto manager=wait(L"게임 행동",L"Vibereal.Behavior");
            std::puts("DRAFT_OPEN");std::fflush(stdout);awaitText(manager,L"다른 작업이 프로젝트를 변경");
            command(manager,1);check(IsWindow(manager),"stale scene accepted");command(manager,2);gone(manager);
            std::puts("PASS: a newer authored scene blocks stale behavior submission");return 0;
        }
        HWND outliner=nullptr;
        for(int attempt=0;attempt<200 && !outliner;++attempt) {
            EnumChildWindows(main,[](HWND w,LPARAM p)->BOOL {
                wchar_t cls[64]{};GetClassNameW(w,cls,64);
                if(!_wcsicmp(cls,L"LISTBOX") && IsWindowVisible(w) && SendMessageW(w,LB_GETCOUNT,0,0)==4)*reinterpret_cast<HWND*>(p)=w;
                return TRUE;
            },reinterpret_cast<LPARAM>(&outliner));Sleep(25);
        }
        check(outliner!=nullptr,"entity outliner missing");
        SendMessageW(outliner,LB_SETCURSEL,2,0);
        SendMessageW(main,WM_COMMAND,MAKEWPARAM(GetDlgCtrlID(outliner),LBN_SELCHANGE),reinterpret_cast<LPARAM>(outliner));
        int components=buttonID(main,L"컴포넌트…");check(components>0,"component entry missing");
        command(main,components);auto manager=wait(L"컴포넌트",L"Vibereal.Behavior");
        command(manager,30);auto choose=wait(L"컴포넌트 추가");select(choose,1000,L"감지 영역");command(choose,1);
        auto trigger=wait(L"감지 영역");edit(trigger,1003,L"0");command(trigger,1);
        check(IsWindow(trigger),"invalid trigger size was accepted");awaitText(trigger,L"허용 숫자 범위");
        edit(trigger,1003,L"4");edit(trigger,1004,L"2");edit(trigger,1005,L"4");command(trigger,1);gone(trigger);
        command(manager,1);awaitText(manager,L"예상 검증 오류");check(IsWindow(manager),"host error discarded component draft");
        command(manager,1);gone(manager);

        SendMessageW(outliner,LB_SETCURSEL,0,0);
        SendMessageW(main,WM_COMMAND,MAKEWPARAM(GetDlgCtrlID(outliner),LBN_SELCHANGE),reinterpret_cast<LPARAM>(outliner));
        int behavior=buttonID(main,L"게임 행동…");check(behavior>0,"behavior entry missing");
        command(main,behavior);manager=wait(L"게임 행동",L"Vibereal.Behavior");
        behaviorNotice(manager);
        variable(manager,L"unlocked",L"열림",L"게임 전체",L"참/거짓");
        variable(manager,L"count",L"횟수",L"현재 레벨",L"숫자");
        variable(manager,L"state",L"상태",L"엔티티",L"문자열·상태",L"닫힘\r\n열림");
        check(SendMessageW(GetDlgItem(manager,20),LB_GETCOUNT,0,0)==3,"typed variables missing");
        command(manager,11);command(manager,30);auto rule=wait(L"규칙 편집 · 이벤트 → 조건 → 행동");
        command(rule,11);choose=wait(L"이벤트 선택");select(choose,1000,L"상호작용 E");command(choose,1);
        auto event=wait(L"상호작용 E");select(event,1000,L"스위치 (switch)");command(event,1);gone(event);
        command(rule,30);choose=wait(L"조건의 변수");select(choose,1000,L"열림 · game:unlocked");command(choose,1);
        auto condition=wait(L"조건 비교");check(SendMessageW(GetDlgItem(condition,1000),CB_GETCOUNT,0,0)==2,"boolean ordering operators were offered");
        command(condition,1);gone(condition);
        action(rule,L"불리언 반전",L"열림 · game:unlocked");
        action(rule,L"변수 더하기",L"횟수 · level:count",L"2");
        action(rule,L"변수 설정",L"상태 · entity:switch:state",L"열림");
        action(rule,L"표시 전환");
        action(rule,L"안내 표시",nullptr,L"문이 열렸습니다.");
        check(actionIndex(rule,true)==5,"actions missing");
        selectAction(rule,4);command(rule,43);
        check(actionIndex(rule)==3,"action did not move up");
        command(rule,44);check(actionIndex(rule)==4,"action did not move down");
        command(rule,1);gone(rule);
        command(manager,1);awaitText(manager,L"대상 검증 실패");check(IsWindow(manager),"host error discarded logic draft");
        command(manager,1);gone(manager);
        int play=buttonID(main,L"플레이");check(play>0,"play button missing");command(main,play);Sleep(300);
        auto view=FindWindowExW(main,nullptr,L"Vibereal.Viewport",nullptr);check(view!=nullptr,"viewport missing");
        PostMessageW(view,WM_KEYDOWN,'E',0);Sleep(100);PostMessageW(view,WM_KEYDOWN,'E',1LL<<30);Sleep(50);PostMessageW(view,WM_KEYUP,'E',1LL<<31);Sleep(100);
        command(main,273); // RuntimeVariables menu command, owned by main.cpp.
        auto runtime=wait(L"실행 변수 · 읽기 전용",L"Vibereal.RuntimeVariables");
        awaitText(runtime,L"game:unlocked = 예");awaitText(runtime,L"level:count = 2");
        auto values=FindWindowExW(runtime,nullptr,L"EDIT",nullptr);
        check(values && (GetWindowLongPtrW(values,GWL_STYLE)&ES_READONLY),"runtime variables are editable");
        PostMessageW(runtime,WM_CLOSE,0,0);
        std::puts("PASS: component catalog/ranges, typed variables/scopes/state choices, event/condition/action forms, host-error draft preservation, KeyE, read-only runtime variables");
        return 0;
    } catch(const std::exception &e) { std::fprintf(stderr,"%s\n",e.what());return 2; }
}
