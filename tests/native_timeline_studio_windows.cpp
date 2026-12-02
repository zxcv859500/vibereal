// Full owned native editor entry, timeline actions and live runtime panel.
#define wmain priorFunctionControllerMain
#include "native_functions_windows.cpp"
#undef wmain
int wmain(int argc,wchar_t **argv){try{
 check(argc==2||(argc==3&&std::wstring(argv[2])==L"--embedded"),"helper ownership required");bool embedded=argc==3;ownedImage=argv[1];auto main=wait(nullptr,L"Vibereal.NativeStudio");if(embedded){bool ready=false;for(int i=0;i<600&&!ready;++i){ready=text(main).find(L"내장 UI 시간 검증")!=std::wstring::npos;if(!ready)Sleep(25);}check(ready,"embedded initial state not ready");}
 int entry=0;for(int i=0;i<200&&!entry;++i){entry=buttonID(main,L"게임 행동…");Sleep(25);}check(entry>0,"behavior entry missing");command(main,entry);auto manager=wait(L"게임 행동",L"Vibereal.Behavior");
 command(manager,11);command(manager,31);auto rule=ruleWindow();treeNode(rule,21,{0});command(rule,41);auto form=wait(L"행동 선택");select(form,1000,L"기다리기");finish(form);form=wait(L"기다리기");edit(form,1000,L"0");finish(form);finish(rule);
 command(manager,13);command(manager,31);auto fn=wait(L"현재 레벨 함수 편집 · 인자 → 행동 → 반환");treeNode(fn,22,{0});form=chooseAction(fn,L"위치 보간",true);select(form,1015,L"천천히 시작·끝");finish(form);finish(fn);
 if(embedded)finish(manager);else{command(manager,1);awaitText(manager,L"시간 전체 UI 테스트 거절");command(manager,1);gone(manager);}
 int play=buttonID(main,L"플레이");check(play>0,"play missing");command(main,play);command(main,273);auto runtime=wait(L"실행 변수 · 읽기 전용",L"Vibereal.RuntimeVariables");awaitText(runtime,L"level:out = 7");awaitText(runtime,L"level:done = 1");PostMessageW(runtime,WM_CLOSE,0,0);
 if(embedded){PostMessageW(main,WM_CLOSE,0,0);for(int i=0;i<400&&IsWindow(main);++i)Sleep(25);check(!IsWindow(main),"embedded main did not close");std::puts("PASS actual embedded helper timeline Manager, return7/done1 and normal window close");}
 else std::puts("PASS owned full Studio wait/tween forms, exact rejected draft retry and live return7/done1");return 0;
}catch(const std::exception&e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}}
