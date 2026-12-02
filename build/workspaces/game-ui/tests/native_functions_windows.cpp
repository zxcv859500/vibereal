// Real owned Win32 function/action forms; host adapter validates every applied result.
#include "windows_behavior_driver.hpp"
void treeNode(HWND w,int id,std::initializer_list<int> path) {auto tree=GetDlgItem(w,id);auto item=TreeView_GetRoot(tree);for(auto n:path){item=TreeView_GetChild(tree,item);while(n-->0&&item)item=TreeView_GetNextSibling(tree,item);}check(item!=nullptr,"action path missing");check(TreeView_SelectItem(tree,item)!=FALSE,"tree selection failed");}
HWND chooseAction(HWND w,const wchar_t *kind,bool editing=false){command(w,editing?41:40);auto p=wait(L"행동 선택");select(p,1000,kind);command(p,1);gone(p);if(std::wstring(kind)==L"조건 분기")return wait(L"조건에 따라 실행");if(std::wstring(kind)==L"함수 실행")return wait(L"함수 호출");return wait(kind);}
void finish(HWND w){command(w,1);gone(w);}
void parameter(HWND f,const wchar_t *id,const wchar_t *name,const wchar_t *type,bool collider=false){command(f,11);command(f,30);auto p=wait(L"함수 인자 정의");edit(p,1000,id);edit(p,1003,name);select(p,1006,type);finish(p);if(std::wstring(type)==L"액터"){p=wait(L"액터 인자 조건");SendMessageW(GetDlgItem(p,200),BM_SETCHECK,collider?BST_CHECKED:BST_UNCHECKED,0);SendMessageW(p,WM_COMMAND,MAKEWPARAM(200,BN_CLICKED),reinterpret_cast<LPARAM>(GetDlgItem(p,200)));finish(p);}}
void valueSource(HWND props,int picker,const wchar_t *kind,const wchar_t *choice){auto e=valueEditor(props,picker);source(e,kind,choice);finish(e);}
void addCall(HWND rule,const wchar_t *actorName,const wchar_t *number){auto p=chooseAction(rule,L"함수 실행");pick(p,10,L"[현재 레벨] 이동 계산 · 숫자");
 SendMessageW(GetDlgItem(p,20),LB_SETCURSEL,0,0);command(p,30);auto v=wait(L"크기");edit(v,1000,number);finish(v);
 SendMessageW(GetDlgItem(p,20),LB_SETCURSEL,1,0);command(p,30);v=wait(L"대상");valueSource(v,1001,L"액터",actorName);finish(v);
 pick(p,21,L"합계 · level:total");finish(p);
}
int wmain(int argc,wchar_t **argv){try{
 check(argc==2,"helper ownership required");ownedImage=argv[1];auto main=wait(nullptr,L"Vibereal.NativeStudio");int entry=0;for(int i=0;i<200&&!entry;++i){entry=buttonID(main,L"게임 행동…");Sleep(25);}check(entry>0,"behavior entry missing");command(main,entry);auto m=wait(L"게임 행동",L"Vibereal.Behavior");
 // Add then delete a temporary function and signal: no surviving feature may promote logic1.
 command(m,13);command(m,30);auto f=wait(L"현재 레벨 함수 편집 · 인자 → 행동 → 반환");command(f,40);auto p=wait(L"행동 선택");select(p,1000,L"결과 반환");finish(p);finish(f);command(m,32);signal(m,L"temporary",L"숫자");command(m,32);finish(m);
 command(main,entry);m=wait(L"게임 행동",L"Vibereal.Behavior");command(m,13);command(m,30);f=wait(L"현재 레벨 함수 편집 · 인자 → 행동 → 반환");
 check(contains(f,L"행동 3 이상"),"logic3 terminal hint missing");command(f,10);p=wait(L"함수 이름·반환");edit(p,1000,L"이동 계산");select(p,1003,L"숫자");finish(p);
 parameter(f,L"n",L"크기",L"숫자");parameter(f,L"target",L"대상",L"액터",true);
 command(f,12);command(f,30);p=wait(L"지역 변수 정의");edit(p,1000,L"temp");edit(p,1003,L"임시");finish(p);p=wait(L"지역 변수 초기값");edit(p,1000,L"3");finish(p);
 p=actionForm(f,L"변수 설정",L"임시 · local:temp");auto e=valueEditor(p);source(e,L"계산",L"더하기");node(e,{0});source(e,L"변수",L"임시 · local:temp");node(e,{1});source(e,L"함수 인자",L"크기");finish(e);finish(p);
 p=chooseAction(f,L"위치 설정");valueSource(p,1001,L"함수 인자",L"대상");valueSource(p,1004,L"함수 인자",L"크기");edit(p,1006,L"1");edit(p,1009,L"0");finish(p);
 p=chooseAction(f,L"충돌 전환");valueSource(p,1001,L"함수 인자",L"대상");valueSource(p,1004,L"계산",L"참/거짓 반전");e=valueEditor(p,1004);node(e,{0});SendMessageW(GetDlgItem(e,205),BM_SETCHECK,BST_UNCHECKED,0);command(e,210);finish(e);finish(p);
 p=chooseAction(f,L"조건 분기");finish(p);
 treeNode(f,22,{3,0});p=chooseAction(f,L"결과 반환");valueSource(p,1001,L"변수",L"임시 · local:temp");finish(p);
 treeNode(f,22,{3,1});p=chooseAction(f,L"결과 반환");edit(p,1000,L"0");finish(p);
 // Changing parameter type retains the old body and makes it invalid until repaired.
 command(f,11);SendMessageW(GetDlgItem(f,20),LB_SETCURSEL,0,0);command(f,31);p=wait(L"함수 인자 정의");select(p,1006,L"문자열");finish(p);command(f,1);awaitText(f,L"값 종류");
 command(f,31);p=wait(L"함수 인자 정의");select(p,1006,L"숫자");finish(p);finish(f);
 // Reopen then cancel a modified function: original body must remain intact.
 command(m,31);f=wait(L"현재 레벨 함수 편집 · 인자 → 행동 → 반환");treeNode(f,22,{0});command(f,42);command(f,2);gone(f);
 command(m,11);command(m,31);auto r=ruleWindow();addCall(r,L"문",L"5");addCall(r,L"다른 문",L"7");finish(r);
 command(m,1);awaitText(m,L"함수 테스트 거절");command(m,1);gone(m);
 // Existing logic3 stays3 even after visiting / adding / removing a signal.
 command(main,entry);m=wait(L"게임 행동",L"Vibereal.Behavior");signal(m,L"temporary",L"숫자");command(m,32);finish(m);
 int play=buttonID(main,L"플레이");check(play>0,"play missing");command(main,play);command(main,273);auto runtime=wait(L"실행 변수 · 읽기 전용",L"Vibereal.RuntimeVariables");awaitText(runtime,L"level:total = 10");PostMessageW(runtime,WM_CLOSE,0,0);
 std::puts("PASS owned Win32 function management, no-op version, typed parameters/local, parameter AST and axis, collision expression, branch returns, invalid type repair, cancel, named call mapping, host rejection and runtime");return 0;
}catch(const std::exception&e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}}
