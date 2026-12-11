#include "project_save_dialog.hpp"
#include "../shared/project_save_model.hpp"
#include "chrome.hpp"
#include "behavior_forms.hpp"
#include <memory>
#include <limits>
#include <vector>

namespace saveui { namespace {
using namespace behaviorui::forms;
constexpr wchar_t ClassName[]=L"Vibereal.ProjectSave";
enum Control { Save=1,Cancel=2,Enabled=10,Version=11,Reload=12,Fork=13,Migrations=14,Template=15 };

uint32_t number(HWND control){
    const auto raw=text(control);if(raw.empty())throw std::runtime_error("세이브 데이터 버전을 입력하세요.");
    uint64_t value=0;for(wchar_t c:raw){if(c<L'0'||c>L'9')throw std::runtime_error("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.");
        const unsigned digit=unsigned(c-L'0');if(value>(std::numeric_limits<uint32_t>::max()-digit)/10)throw std::runtime_error("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.");value=value*10+digit;}
    if(value==0)throw std::runtime_error("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.");return static_cast<uint32_t>(value);
}

class Dialog {
    HWND owner{},enabled{},version{},migrations{},identity{},feedback{},save{},reload{},fork{},templateButton{};
    HINSTANCE instance;HFONT font;int dpi;behaviorui::Send send;projectsave::Draft draft;
    std::vector<HWND> edits;bool refreshing=true,touched=false,childModal=false;
    int px(int n)const{return MulDiv(n,dpi,96);}
    HWND widget(const wchar_t *kind,const wchar_t *label,DWORD style,int id,int x,int y,int w,int h){
        HWND c=CreateWindowExW(0,kind,label,WS_CHILD|WS_VISIBLE|style,px(x),px(y),px(w),px(h),window,(HMENU)(INT_PTR)id,instance,nullptr);
        if(!c)throw std::runtime_error("세이브 설정 입력란을 만들지 못했습니다.");SendMessageW(c,WM_SETFONT,(WPARAM)font,TRUE);
        if(!_wcsicmp(kind,L"EDIT")){chrome::styleText(c,chrome::Surface::Field);chrome::decorateEdit(c,dpi);}
        else if(!_wcsicmp(kind,L"BUTTON")){
            const auto type=style&BS_TYPEMASK;
            if(type!=BS_CHECKBOX&&type!=BS_AUTOCHECKBOX&&type!=BS_3STATE&&type!=BS_AUTO3STATE&&type!=BS_RADIOBUTTON&&type!=BS_AUTORADIOBUTTON)
                chrome::styleButton(c,chrome::Button::Plain);
        }
        else chrome::styleText(c,chrome::Surface::Panel);return c;
    }
    HWND button(const wchar_t *label,int id,int x,int y,int w,bool edit=false){HWND c=widget(L"BUTTON",label,WS_TABSTOP|BS_PUSHBUTTON,id,x,y,w,30);if(edit)edits.push_back(c);return c;}
    void status(const std::string &value){SetWindowTextW(feedback,wide(value).c_str());}
    void read(){if(draft.pending())return;draft.saveEnabled=SendMessageW(enabled,BM_GETCHECK,0,0)==BST_CHECKED;draft.dataVersion=number(version);draft.migrationJSON=narrow(text(migrations));draft.message.clear();}
    bool inputValid(){try{(void)number(version);return draft.migrationsValid();}catch(...){return false;}}
    bool canBuildTemplate(){try{return draft.supported&&!draft.pending()&&!draft.disconnected&&number(version)>1;}catch(...){return false;}}
    void fields(){refreshing=true;SendMessageW(enabled,BM_SETCHECK,draft.saveEnabled?BST_CHECKED:BST_UNCHECKED,0);SetWindowTextW(version,std::to_wstring(draft.dataVersion).c_str());SetWindowTextW(migrations,wide(draft.migrationJSON).c_str());refreshing=false;touched=false;controls();}
    void controls(){
        const bool editable=draft.supported&&!draft.pending()&&!draft.disconnected;
        for(HWND c:edits)EnableWindow(c,editable);
        EnableWindow(templateButton,canBuildTemplate());
        EnableWindow(save,draft.canSave()&&inputValid());
        EnableWindow(fork,draft.canSave()&&!draft.dirty()&&inputValid());
        EnableWindow(reload,draft.supported&&!draft.pending()&&!draft.disconnected);
        const std::string id=draft.gameId();
        SetWindowTextW(identity,(id.empty()?L"아직 게임 ID가 없습니다. 처음 활성화할 때 생성됩니다.":wide("게임 ID: "+id)).c_str());
        status(draft.migrationsValid()?(draft.message.empty()?draft.savedMessage():draft.message):draft.migrationError());
    }
    bool discard(){
        if(childModal)return false;if(draft.pending()){status("저장 결과를 확인하는 동안에는 닫을 수 없습니다.");return false;}
        try{read();}catch(const std::exception &e){status(e.what());}
        if(!touched&&!draft.dirty())return true;
        childModal=true;const int result=MessageBoxW(window,L"저장하지 않은 세이브 설정을 버릴까요?",L"세이브게임 설정",MB_YESNO|MB_DEFBUTTON2|MB_ICONQUESTION);childModal=false;return result==IDYES;
    }
    void begin(bool separate){
        read();static uint64_t serial=0;
        auto request=separate?draft.beginFork("save-"+std::to_string(GetCurrentProcessId())+"-"+std::to_string(++serial))
                             :draft.beginSet("save-"+std::to_string(GetCurrentProcessId())+"-"+std::to_string(++serial));
        controls();try{send(std::move(request));}catch(const std::exception &e){draft.fail(e.what());controls();}
    }
public:
    HWND window{};
    Dialog(HWND parent,HINSTANCE app,HFONT f,int scale,const Json &state,behaviorui::Send callback):owner(parent),instance(app),font(f),dpi(scale),send(std::move(callback)){
        draft.receive(state);WNDCLASSEXW cls{sizeof(cls)};cls.hInstance=app;cls.lpfnWndProc=proc;cls.lpszClassName=ClassName;cls.hCursor=LoadCursor(nullptr,IDC_ARROW);RegisterClassExW(&cls);
        RECT r;GetWindowRect(parent,&r);window=CreateWindowExW(WS_EX_CONTROLPARENT,ClassName,L"세이브게임 설정",WS_POPUP|WS_CAPTION|WS_SYSMENU,r.left+px(40),r.top+px(30),px(620),px(700),parent,nullptr,app,this);
        if(!window)throw std::runtime_error("세이브게임 설정 창을 만들지 못했습니다.");
        try{
            chrome::darkTitle(window);
            widget(L"STATIC",L"지원되는 원본은 편집기에서 테스트 플레이할 수 있습니다. 세이브 슬롯 창에서 진행을 관리합니다. 배포 게임 저장·불러오기는 플랫폼 인수 전까지 사용할 수 없습니다.",0,0,20,12,570,38);
            enabled=widget(L"BUTTON",L"게임 세이브 사용",WS_TABSTOP|BS_AUTOCHECKBOX,Enabled,20,55,210,28);edits.push_back(enabled);
            widget(L"STATIC",L"데이터 버전",0,0,20,91,100,27);version=widget(L"EDIT",L"",WS_TABSTOP|WS_BORDER|ES_AUTOHSCROLL,Version,130,88,170,28);edits.push_back(version);
            widget(L"STATIC",L"양의 정수 1~4294967295. 비활성화해도 기존 ID와 버전은 유지됩니다.",0,0,20,123,570,27);
            widget(L"STATIC",L"세이브 변환표 · strict JSON · 최대 1 MiB",0,0,20,156,320,24);
            templateButton=button(L"기본 경로 초안으로 교체",Template,350,153,240);
            migrations=widget(L"EDIT",L"",WS_TABSTOP|WS_BORDER|WS_VSCROLL|ES_LEFT|ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN,Migrations,20,182,570,220);edits.push_back(migrations);
            widget(L"STATIC",L"변환표가 없으면 이전 dataVersion 슬롯은 불러오기에서 거절됩니다. 기본 초안은 빈 변환 배열과 pending action 취소 정책을 사용합니다. 저장할 때 호스트가 전체 규칙을 검증합니다.",0,0,20,410,570,58);
            identity=widget(L"STATIC",L"",0,0,20,473,570,25);
            fork=button(L"별도 게임으로 분기…",Fork,20,506,170);
            widget(L"STATIC",L"분기하면 기존 슬롯은 기존 게임 ID에 남고 새 ID는 별도 슬롯 공간을 사용합니다. 저장하지 않은 설정은 먼저 저장하거나 되돌려야 합니다.",0,0,205,506,385,40);
            feedback=widget(L"STATIC",L"",0,0,20,552,570,48);
            reload=button(L"저장본 다시 읽기",Reload,20,620,150);button(L"취소",Cancel,410,620,80);save=button(L"저장",Save,500,620,90);
            fields();EnableWindow(owner,FALSE);ShowWindow(window,SW_SHOW);SetFocus(enabled);
        }catch(...){DestroyWindow(window);throw;}
    }
    ~Dialog(){if(window)DestroyWindow(window);}
    bool close(){if(!window)return true;if(!discard())return false;DestroyWindow(window);return true;}
    bool translate(MSG &msg){if(!window)return false;if(msg.hwnd!=window&&!IsChild(window,msg.hwnd))return false;
        if(msg.message==WM_KEYDOWN&&msg.wParam==VK_ESCAPE){close();return true;}
        if(msg.message==WM_KEYDOWN&&msg.wParam==VK_RETURN){HWND focused=GetFocus();if(focused==migrations){SendMessageW(migrations,EM_REPLACESEL,TRUE,(LPARAM)L"\r\n");return true;}wchar_t kind[32]{};
            if(focused&&IsChild(window,focused)&&GetClassNameW(focused,kind,32)&&!_wcsicmp(kind,L"BUTTON")){if(IsWindowEnabled(focused))SendMessageW(focused,BM_CLICK,0,0);}
            else if(IsWindowEnabled(save))begin(false);return true;}
        if(IsDialogMessageW(window,&msg))return true;TranslateMessage(&msg);DispatchMessageW(&msg);return true;
    }
    void receive(const Json &packet){if(!window)return;bool applied=draft.receive(packet);if(applied){DestroyWindow(window);return;}controls();}
    void insertStarter(){
        try{read();if(!draft.migrationJSON.empty()&&MessageBoxW(window,L"현재 변환표를 기본 경로 초안으로 바꿀까요?",L"세이브 변환표",MB_YESNO|MB_DEFBUTTON2|MB_ICONQUESTION)!=IDYES)return;
            SetWindowTextW(migrations,wide(draft.starterMigrationJSON()).c_str());read();touched=true;controls();}
        catch(const std::exception &e){status(e.what());controls();}
    }
    void command(int id,int notification){
        if(((id==Enabled&&notification==BN_CLICKED)||((id==Version||id==Migrations)&&notification==EN_CHANGE))&&!refreshing){touched=true;try{read();}catch(const std::exception &e){draft.fail(e.what());}controls();return;}
        if(id==Cancel){close();return;}if(draft.pending())return;
        if(id==Template){insertStarter();return;}
        if(id==Reload){if(discard()){draft.reload();fields();}return;}
        if(id==Save){try{begin(false);}catch(const std::exception &e){draft.fail(e.what());controls();}return;}
        if(id==Fork){try{begin(true);}catch(const std::exception &e){draft.fail(e.what());controls();}return;}
    }
    static LRESULT CALLBACK proc(HWND hwnd,UINT msg,WPARAM wp,LPARAM lp){
        auto self=(Dialog *)GetWindowLongPtrW(hwnd,GWLP_USERDATA);if(msg==WM_NCCREATE){self=(Dialog *)((CREATESTRUCTW *)lp)->lpCreateParams;SetWindowLongPtrW(hwnd,GWLP_USERDATA,(LONG_PTR)self);}
        if(!self)return DefWindowProcW(hwnd,msg,wp,lp);
        if(msg==WM_COMMAND){self->command(LOWORD(wp),HIWORD(wp));return 0;}
        if(msg==WM_CLOSE){self->close();return 0;}
        if(msg==WM_DESTROY){self->window=nullptr;EnableWindow(self->owner,TRUE);SetForegroundWindow(self->owner);return 0;}
        if(msg==WM_ERASEBKGND){RECT r;GetClientRect(hwnd,&r);chrome::fill((HDC)wp,r,chrome::panel);return 1;}
        if(msg==WM_DRAWITEM&&chrome::drawButton(*(DRAWITEMSTRUCT *)lp))return TRUE;
        if(msg==WM_CTLCOLORSTATIC||msg==WM_CTLCOLOREDIT||msg==WM_CTLCOLORBTN)return chrome::colorControl((HDC)wp,(HWND)lp,msg);
        return DefWindowProcW(hwnd,msg,wp,lp);
    }
};
std::unique_ptr<Dialog> active;
}
void open(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,behaviorui::Send send){if(active&&active->window){SetForegroundWindow(active->window);return;}active=std::make_unique<Dialog>(owner,instance,font,dpi,state,std::move(send));}
void packet(const Json &packet){if(active)active->receive(packet);}
bool translate(MSG &message){return active&&active->translate(message);}
bool confirmClose(){return !active||active->close();}
void shutdown(){active.reset();}
}
