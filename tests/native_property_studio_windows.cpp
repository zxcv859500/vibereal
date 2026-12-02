// Full owned native editor entry, property/requirement controls, live runtime panel.
#define wmain priorFunctionControllerMain
#include "native_functions_windows.cpp"
#undef wmain
void bodyRequirement(HWND w){auto c=GetDlgItem(w,201);check(c!=nullptr,"body requirement checkbox missing");SendMessageW(c,BM_SETCHECK,BST_CHECKED,0);SendMessageW(w,WM_COMMAND,MAKEWPARAM(201,BN_CLICKED),reinterpret_cast<LPARAM>(c));}
void propertyValue(HWND props,int picker,const wchar_t *name,const wchar_t *targetKind,const wchar_t *target){auto e=valueEditor(props,picker);source(e,L"액터 속성",name);node(e,{0});source(e,targetKind,target);finish(e);}
int wmain(int argc,wchar_t **argv){try{
 check(argc==2||(argc==3&&std::wstring(argv[2])==L"--embedded"),"helper ownership required");bool embedded=argc==3;ownedImage=argv[1];auto main=wait(nullptr,L"Vibereal.NativeStudio");if(embedded){bool ready=false;for(int i=0;i<600&&!ready;++i){ready=text(main).find(L"내장 UI 속성 검증")!=std::wstring::npos;if(!ready)Sleep(25);}check(ready,"embedded initial state not ready");}int entry=0;for(int i=0;i<200&&!entry;++i){entry=buttonID(main,L"게임 행동…");Sleep(25);}check(entry>0,"behavior entry missing");command(main,entry);auto m=wait(L"게임 행동",L"Vibereal.Behavior");
 command(m,13);command(m,31);auto f=wait(L"현재 레벨 함수 편집 · 인자 → 행동 → 반환");command(f,31);auto p=wait(L"함수 인자 정의");finish(p);p=wait(L"액터 인자 조건");bodyRequirement(p);finish(p);
 treeNode(f,22,{0});p=chooseAction(f,L"결과 반환",true);propertyValue(p,1001,L"현재 본체 질량",L"함수 인자",L"대상");finish(p);finish(f);
 command(m,11);command(m,31);auto r=ruleWindow();SendMessageW(GetDlgItem(r,20),LB_SETCURSEL,0,0);command(r,31);p=wait(L"조건의 변수");finish(p);p=wait(L"조건 비교");propertyValue(p,1004,L"현재 월드 위치 x (m)",L"액터",L"문");finish(p);
 treeNode(r,21,{1});command(r,41);p=wait(L"행동 선택");select(p,1000,L"변수 설정");finish(p);p=wait(L"변수 선택");finish(p);p=wait(L"변수 설정");propertyValue(p,1001,L"현재 월드 위치 x (m)",L"액터",L"문");finish(p);finish(r);
 if(embedded)finish(m);else{command(m,1);awaitText(m,L"속성 전체 UI 테스트 거절");command(m,1);gone(m);}
 int play=buttonID(main,L"플레이");check(play>0,"play missing");command(main,play);command(main,273);auto runtime=wait(L"실행 변수 · 읽기 전용",L"Vibereal.RuntimeVariables");awaitText(runtime,L"level:out = 4");awaitText(runtime,L"level:mass = 0");PostMessageW(runtime,WM_CLOSE,0,0);
 if(embedded){PostMessageW(main,WM_CLOSE,0,0);for(int i=0;i<400&&IsWindow(main);++i)Sleep(25);check(!IsWindow(main),"embedded main did not close");std::puts("PASS actual embedded helper property Manager, out4/mass0 runtime and normal window close");}
 else std::puts("PASS owned full Studio property/target, actor requirements, condition, exact rejected draft retry and live out4/mass0");return 0;
}catch(const std::exception&e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}}
