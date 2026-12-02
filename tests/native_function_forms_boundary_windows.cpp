// Real controls for invalid function/action drafts and Unicode limits.
#include "../native/desktop/windows/behavior_actions.hpp"
#define wmain priorExpressionTestMain
#include "native_expression_windows.cpp"
#undef wmain
using behaviorui::forms::Environment;
HWND form(const wchar_t *name) {
 for(int i=0;i<400;++i){struct Q{const wchar_t *name;HWND found=nullptr;}q{name};
  EnumWindows([](HWND w,LPARAM p)->BOOL{DWORD pid;GetWindowThreadProcessId(w,&pid);if(pid!=GetCurrentProcessId()||!IsWindowVisible(w))return TRUE;auto &q=*reinterpret_cast<Q*>(p);if(text(w)==q.name){q.found=w;return FALSE;}return TRUE;},reinterpret_cast<LPARAM>(&q));if(q.found)return q.found;Sleep(10);
 }throw std::runtime_error("owned boundary form missing");
}
void post(HWND w,int id){PostMessageW(w,WM_COMMAND,id,0);Sleep(30);}
void finishForm(HWND w){post(w,1);for(int i=0;i<200&&IsWindow(w);++i)Sleep(10);require(!IsWindow(w),"form did not close");}
void labelChoice(HWND w,int id,const wchar_t *s){auto h=GetDlgItem(w,id);auto n=SendMessageW(h,CB_FINDSTRINGEXACT,-1,reinterpret_cast<LPARAM>(s));require(n>=0,"boundary choice missing");SendMessageW(h,CB_SETCURSEL,n,0);SendMessageW(w,WM_COMMAND,MAKEWPARAM(id,CBN_SELCHANGE),reinterpret_cast<LPARAM>(h));}
void run(const std::function<void()> &drive,const std::function<void()> &body){std::exception_ptr failure;std::thread controller([&]{try{drive();}catch(...){failure=std::current_exception();EnumWindows([](HWND w,LPARAM)->BOOL{DWORD pid;GetWindowThreadProcessId(w,&pid);if(pid==GetCurrentProcessId()&&w!=owner)PostMessageW(w,WM_CLOSE,0,0);return TRUE;},0);}PostMessageW(owner,WM_NULL,0,0);});body();controller.join();if(failure)std::rethrow_exception(failure);}
void chooseKind(const wchar_t *kind){auto w=form(L"행동 선택");labelChoice(w,1000,kind);finishForm(w);}
int wmain(int argc,wchar_t **argv){try{
 require(argc==2,"catalog needed");Json catalog;std::ifstream file{std::filesystem::path(argv[1])};file>>catalog;
 instance=GetModuleHandleW(nullptr);chrome::setup(96);font=CreateFontW(-14,0,0,0,400,FALSE,FALSE,FALSE,DEFAULT_CHARSET,0,0,0,0,L"Arial");WNDCLASSW cls{};cls.hInstance=instance;cls.lpfnWndProc=DefWindowProcW;cls.lpszClassName=L"Vibereal.FunctionBoundaryOwner";RegisterClassW(&cls);owner=CreateWindowW(cls.lpszClassName,L"Function boundary",WS_OVERLAPPEDWINDOW,10,10,950,760,nullptr,nullptr,instance,nullptr);ShowWindow(owner,SW_SHOW);
 Json objects=Json::array({{{"id","door"},{"name","문"},{"type","entity"},{"components",{{"collider",Json::object()}}}}});
 Environment env{instance,font,96,{{"levels",Json::array()},{"activeLevelId","level"}},catalog,objects,{}};
 values::Context c{catalog,Json::array(),Json::array(),{{"type","start"}}};c.objects=objects;
 std::wstring stars;for(int i=0;i<80;++i)stars+=L"\U0001F31F";
 run([&]{auto w=form(L"이름 경계");require(SendMessageW(GetDlgItem(w,1000),EM_GETLIMITTEXT,0,0)>=160,"UTF16 capacity clipped");setText(w,1000,(stars+L"\U0001F31F").c_str());post(w,1);require(IsWindow(w),"81 codepoints accepted");contains(w,L"글자 수");setText(w,1000,stars.c_str());finishForm(w);},[&]{auto f=forms::spec("name","이름","string");f["maxLength"]=80;forms::Properties p(env,owner,L"이름 경계",Json::array({f}),{{"name","이름"}});require(p.run()&&p.result.at("name")==forms::narrow(stars),"80 codepoints rejected/lost");});
 std::wstring longStars=stars+stars+stars;
 run([&]{auto w=form(L"문구 경계");require(SendMessageW(GetDlgItem(w,1000),EM_GETLIMITTEXT,0,0)>=480,"text240 UTF16 capacity clipped");setText(w,1000,longStars.c_str());finishForm(w);},[&]{forms::Properties p(env,owner,L"문구 경계",Json::array({{{"key","text"},{"label","문구"},{"type","string"},{"expression",true},{"maxLength",240}}}),{{"text","안내"}},L"",L"적용",&c);require(p.run()&&p.result.at("text")==forms::narrow(longStars),"240 supplementary characters not preserved");});
 Json oldCall={{"type","call"},{"function","deleted"},{"arguments",Json::array({{{"parameter","lost"},{"value",op("add",Json::array({1,2}))}}})},{"result","local:removed"}};auto before=oldCall;
 run([&]{chooseKind(L"함수 실행");auto w=form(L"함수 호출");require(text(GetDlgItem(w,10))==L"확인 필요 · level:deleted","deleted function ID invisible");require(SendMessageW(GetDlgItem(w,20),LB_GETCOUNT,0,0)==1,"obsolete mapping disappeared");post(w,1);require(IsWindow(w),"missing function accepted");contains(w,L"찾을 수 없습니다");post(w,2);},[&]{require(!editCatalogItem(env,owner,catalog.at("actions"),c.variables,oldCall,L"행동 선택",c.signals,c.event,&c)&&oldCall==before,"cancelled missing call lost draft");});
 Json move={{"type","move"},{"target","door"},{"value",Json::array({op("add",Json::array({1,2})),1,0})}};before=move;
 run([&]{chooseKind(L"위치 설정");auto w=form(L"위치 설정");setText(w,1006,L"-1");post(w,1);require(IsWindow(w),"invalid rootY closed draft");contains(w,L"축 값");setText(w,1006,L"2");finishForm(w);},[&]{require(editCatalogItem(env,owner,catalog.at("actions"),c.variables,move,L"행동 선택",c.signals,c.event,&c),"valid vector repair rejected");before["value"][1]=2;require(move==before,"vector repair rewrote another axis/legacy target");});
 std::puts("PASS real Win32 supplementary Unicode80/81 and raw240, deleted function/mapping visibility and cancel, invalid rootY draft repair preserving X AST and legacy target");DestroyWindow(owner);DeleteObject(font);chrome::shutdown();return 0;
}catch(const std::exception&e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}}
