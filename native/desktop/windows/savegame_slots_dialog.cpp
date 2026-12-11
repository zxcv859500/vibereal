#include "savegame_slots_dialog.hpp"
#include "../shared/savegame_slots_model.hpp"
#include "behavior_forms.hpp"
#include "chrome.hpp"
#include <memory>

namespace slotui { namespace {
using namespace behaviorui::forms;
constexpr wchar_t ClassName[]=L"Vibereal.SavegameSlots";
enum Control { Rows=1,Label=2,Refresh=3,Save=4,Load=5,Recover=6,Delete=7,Close=8,Feedback=9 };
uint64_t serial=0;

std::string statusName(const savegameslots::Slot &slot){
    if(slot.status=="empty")return "비어 있음";
    if(slot.status=="valid")return "정상";
    if(slot.status=="corrupt")return "손상됨";
    return "확인 필요";
}
std::wstring rowText(const savegameslots::Slot &slot){
    std::string value=slot.id+"  ·  "+statusName(slot);
    if(!slot.current.is_null()){
        value+="  ·  "+slot.current.value("label",std::string("이름 없음"));
        const auto level=slot.current.value("levelId",std::string());
        if(!level.empty())value+="  ·  레벨 "+level;
        const auto saved=slot.current.value("savedAt",std::string());
        if(!saved.empty())value+="  ·  "+saved;
    }
    if(!slot.previousRevision.empty())value+="  ·  이전 정상본 있음";
    if(!slot.problems.empty())value+="  ·  "+slot.problems.front();
    return wide(value);
}

class Dialog {
    HWND owner{},rows{},label{},feedback{},save{},load{},recover{},erase{},refresh{};
    HINSTANCE instance;HFONT font;int dpi;behaviorui::Send send;savegameslots::Model model;
    std::string displayedSlot;bool childModal=false,refreshingLabel=false;
    int px(int n)const{return MulDiv(n,dpi,96);}
    HWND widget(const wchar_t *kind,const wchar_t *caption,DWORD style,int id,int x,int y,int w,int h){
        HWND c=CreateWindowExW(0,kind,caption,WS_CHILD|WS_VISIBLE|style,px(x),px(y),px(w),px(h),window,(HMENU)(INT_PTR)id,instance,nullptr);
        if(!c)throw std::runtime_error("세이브 슬롯 창을 만들지 못했습니다.");SendMessageW(c,WM_SETFONT,(WPARAM)font,TRUE);
        if(!_wcsicmp(kind,L"EDIT")){chrome::styleText(c,chrome::Surface::Field);chrome::decorateEdit(c,dpi);}
        else if(!_wcsicmp(kind,L"BUTTON")){const auto type=style&BS_TYPEMASK;if(type!=BS_CHECKBOX&&type!=BS_AUTOCHECKBOX)chrome::styleButton(c,chrome::Button::Plain);}
        else chrome::styleText(c,chrome::Surface::Panel);return c;
    }
    HWND button(const wchar_t *title,int id,int x,int y,int width){return widget(L"BUTTON",title,WS_TABSTOP|BS_PUSHBUTTON,id,x,y,width,32);}
    void message(const std::string &value){SetWindowTextW(feedback,wide(value).c_str());}
    const savegameslots::Slot *selected()const{
        const auto index=static_cast<int>(SendMessageW(rows,LB_GETCURSEL,0,0));if(index==LB_ERR||size_t(index)>=model.slots().size())return nullptr;
        return &model.slots()[size_t(index)];
    }
    std::string requestID(){return "slot-"+std::to_string(GetCurrentProcessId())+"-"+std::to_string(++serial);}
    void render(){
        if(!rows)return;const int old=static_cast<int>(SendMessageW(rows,LB_GETCURSEL,0,0));SendMessageW(rows,LB_RESETCONTENT,0,0);
        for(const auto &slot:model.slots())SendMessageW(rows,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(rowText(slot).c_str()));
        if(!model.slots().empty())SendMessageW(rows,LB_SETCURSEL,old>=0&&size_t(old)<model.slots().size()?old:0,0);
        const auto *slot=selected();const std::string id=slot?slot->id:"";
        if(id!=displayedSlot){displayedSlot=id;refreshingLabel=true;
            const std::string current=slot&&!slot->current.is_null()?slot->current.value("label",std::string()):(id.empty()||id=="auto"?std::string():std::string("진행 저장"));
            SetWindowTextW(label,wide(current).c_str());refreshingLabel=false;}
        EnableWindow(save,slot&&model.canSave(id));EnableWindow(load,slot&&model.canLoad(id));
        EnableWindow(recover,slot&&model.canRecover(id));EnableWindow(erase,slot&&model.canDelete(id));
        EnableWindow(refresh,!model.pending()&&!model.disconnected());EnableWindow(rows,!model.pending()&&!model.disconnected());
        EnableWindow(label,slot&&id!="auto"&&model.playing()&&!model.pending()&&!model.disconnected()&&!model.stale());
        if(!model.warnings().empty()){
            std::string warnings;for(const auto &warning:model.warnings()){if(!warnings.empty())warnings+=" · ";warnings+=warning;}
            message(warnings);
        }else if(!model.message().empty())message(model.message());
        else if(model.disconnected())message("호스트 연결이 끊겼습니다.");
    }
    void request(Json command){
        try{send(std::move(command));}
        catch(const std::exception &error){model.receive({{"type","connectionError"},{"message",error.what()}});}
        render();
    }
    void inspect(){request(model.beginInspect(requestID()));}
    bool confirm(const wchar_t *body,const wchar_t *title){
        childModal=true;const int answer=MessageBoxW(window,body,title,MB_YESNO|MB_DEFBUTTON2|MB_ICONQUESTION);childModal=false;return answer==IDYES;
    }
    void perform(int id){
        if(id==Close){close();return;}
        if(id==Refresh){if(!model.pending()&&!model.disconnected())try{inspect();}catch(const std::exception &error){message(error.what());}return;}
        const auto *slot=selected();if(!slot)return;const std::string slotID=slot->id;
        try{
            if(id==Save){
                if(!model.canSave(slotID))return;
                auto command=model.beginSave(requestID(),slotID,narrowStrict(text(label)));
                message("현재 진행을 슬롯에 저장하고 있습니다…");request(std::move(command));return;
            }
            if(id==Load){
                if(!model.canLoad(slotID)||!confirm(L"선택한 저장본을 불러올까요?",L"저장 슬롯 불러오기"))return;
                auto command=model.beginLoad(requestID(),slotID);message("저장본을 검사하고 새 실행을 준비하고 있습니다…");request(std::move(command));return;
            }
            if(id==Recover){
                if(!model.canRecover(slotID)||!confirm(L"이전 정상 저장본으로 슬롯을 복구할까요?",L"저장 슬롯 복구"))return;
                auto command=model.beginRecover(requestID(),slotID);message("이전 저장본을 복구하고 있습니다…");request(std::move(command));return;
            }
            if(id==Delete){
                if(!model.canDelete(slotID)||!confirm(L"현재 슬롯 데이터와 이전 저장본을 삭제할까요?",L"저장 슬롯 삭제"))return;
                auto command=model.beginDelete(requestID(),slotID);message("슬롯을 삭제하고 있습니다…");request(std::move(command));return;
            }
        }catch(const std::exception &error){message(error.what());render();}
    }
    bool discard(){
        if(childModal)return false;if(model.pending()){message("저장 슬롯 작업 결과를 확인하는 동안에는 닫을 수 없습니다.");return false;}return true;
    }
public:
    HWND window{};
    Dialog(HWND parent,HINSTANCE app,HFONT f,int scale,const Json &state,behaviorui::Send callback):owner(parent),instance(app),font(f),dpi(scale),send(std::move(callback)){
        if(!model.receive(state)&&!model.saveEnabled())throw std::runtime_error("세이브가 활성화된 프로젝트에서만 슬롯을 사용할 수 있습니다.");
        WNDCLASSEXW cls{sizeof(cls)};cls.hInstance=app;cls.lpfnWndProc=proc;cls.lpszClassName=ClassName;cls.hCursor=LoadCursor(nullptr,IDC_ARROW);RegisterClassExW(&cls);
        RECT r;GetWindowRect(parent,&r);window=CreateWindowExW(WS_EX_CONTROLPARENT,ClassName,L"세이브 슬롯",WS_POPUP|WS_CAPTION|WS_SYSMENU,r.left+px(45),r.top+px(45),px(760),px(475),parent,nullptr,app,this);
        if(!window)throw std::runtime_error("세이브 슬롯 창을 만들지 못했습니다.");
        try{
            chrome::darkTitle(window);
            widget(L"STATIC",L"플레이 중에는 수동 슬롯에 저장할 수 있습니다. 불러오기·복구·삭제는 플레이를 중지한 뒤 사용할 수 있습니다. 자동 슬롯은 읽기 전용입니다.",0,0,20,14,700,40);
            rows=widget(L"LISTBOX",L"",WS_TABSTOP|WS_VSCROLL|LBS_NOTIFY|LBS_NOINTEGRALHEIGHT|LBS_HASSTRINGS,Rows,20,61,700,215);
            widget(L"STATIC",L"저장 이름",0,0,20,294,88,27);label=widget(L"EDIT",L"",WS_TABSTOP|WS_BORDER|ES_AUTOHSCROLL,Label,112,291,430,29);
            feedback=widget(L"STATIC",L"",0,Feedback,20,333,700,44);
            refresh=button(L"새로고침",Refresh,20,393,100);save=button(L"현재 진행 저장",Save,130,393,145);load=button(L"불러오기",Load,285,393,105);
            recover=button(L"이전본 복구",Recover,400,393,115);erase=button(L"삭제",Delete,525,393,80);button(L"닫기",Close,620,393,100);
            model.beginInspect(requestID());render();EnableWindow(owner,FALSE);ShowWindow(window,SW_SHOW);SetFocus(rows);
            send(model.request());
        }catch(...){DestroyWindow(window);throw;}
    }
    ~Dialog(){if(window)DestroyWindow(window);}
    bool close(){if(!window)return true;if(!discard())return false;DestroyWindow(window);return true;}
    bool translate(MSG &msg){if(!window)return false;if(msg.hwnd!=window&&!IsChild(window,msg.hwnd))return false;
        if(msg.message==WM_KEYDOWN&&msg.wParam==VK_ESCAPE){close();return true;}
        if(IsDialogMessageW(window,&msg))return true;TranslateMessage(&msg);DispatchMessageW(&msg);return true;}
    void receive(const Json &packet){if(!window)return;if(model.receive(packet))displayedSlot.clear();render();}
    void command(int id,int notification){
        if(id==Rows&&notification==LBN_SELCHANGE){displayedSlot.clear();render();return;}
        if(id==Label&&notification==EN_CHANGE){if(refreshingLabel)return;const auto *slot=selected();EnableWindow(save,slot&&model.canSave(slot->id));return;}
        perform(id);
    }
    static LRESULT CALLBACK proc(HWND hwnd,UINT msg,WPARAM wp,LPARAM lp){
        auto self=(Dialog *)GetWindowLongPtrW(hwnd,GWLP_USERDATA);if(msg==WM_NCCREATE){self=(Dialog *)((CREATESTRUCTW *)lp)->lpCreateParams;SetWindowLongPtrW(hwnd,GWLP_USERDATA,(LONG_PTR)self);}
        if(!self)return DefWindowProcW(hwnd,msg,wp,lp);
        if(msg==WM_COMMAND){self->command(LOWORD(wp),HIWORD(wp));return 0;}
        if(msg==WM_CLOSE){self->close();return 0;}
        if(msg==WM_DESTROY){self->window=nullptr;EnableWindow(self->owner,TRUE);SetForegroundWindow(self->owner);return 0;}
        if(msg==WM_ERASEBKGND){RECT r;GetClientRect(hwnd,&r);chrome::fill((HDC)wp,r,chrome::panel);return 1;}
        if(msg==WM_DRAWITEM&&chrome::drawButton(*(DRAWITEMSTRUCT *)lp))return TRUE;
        if(msg==WM_CTLCOLORSTATIC||msg==WM_CTLCOLOREDIT||msg==WM_CTLCOLORBTN||msg==WM_CTLCOLORLISTBOX)return chrome::colorControl((HDC)wp,(HWND)lp,msg);
        return DefWindowProcW(hwnd,msg,wp,lp);
    }
};
std::unique_ptr<Dialog> active;
}
bool available(const Json &state){
    const auto save=state.value("projectSave",Json::object());
    return save.is_object()&&save.value("configured",false)&&save.value("saveEnabled",false)&&save.value("gameId",std::string()).size()>0;
}
void open(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,behaviorui::Send send){if(active&&active->window){SetForegroundWindow(active->window);return;}active=std::make_unique<Dialog>(owner,instance,font,dpi,state,std::move(send));}
void packet(const Json &packet){if(active)active->receive(packet);}
bool translate(MSG &message){return active&&active->translate(message);}
bool confirmClose(){return !active||active->close();}
void shutdown(){active.reset();}
}
