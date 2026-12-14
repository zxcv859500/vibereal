#include "project_release_dialog.hpp"
#include "../shared/project_release_model.hpp"
#include "../shared/interaction_key.hpp"
#include "behavior_forms.hpp"
#include <shobjidl.h>
#include <wrl/client.h>
#include <memory>

namespace releaseui { namespace {
using namespace behaviorui::forms;
constexpr wchar_t ClassName[]=L"Vibereal.ProjectRelease";
enum Control { Save=1,Cancel=2,Title=10,Version,Build,Choose,Remove,Defaults,Reload,WindowPreset,WindowMode,GraphicsQuality,InteractionKey,SaveLocation };
class Dialog {
    HWND owner{},title{},version{},build{},windowPreset{},windowMode{},graphicsQuality{},interactionKey{},saveLocation{},icon{},feedback{},save{},reload{};
    HINSTANCE instance;HFONT font;int dpi;
    behaviorui::Send send;
    projectrelease::Draft draft;
    std::vector<HWND> edits;
    bool refreshing=true,touched=false,childModal=false;
    int px(int n)const{return MulDiv(n,dpi,96);}
    HWND widget(const wchar_t *kind,const wchar_t *label,DWORD style,int id,int x,int y,int w,int h){
        HWND c=CreateWindowExW(0,kind,label,WS_CHILD|WS_VISIBLE|style,px(x),px(y),px(w),px(h),window,(HMENU)(INT_PTR)id,instance,nullptr);
        if(!c)throw std::runtime_error("배포 설정 입력란을 만들지 못했습니다.");SendMessageW(c,WM_SETFONT,(WPARAM)font,TRUE);
        if(!_wcsicmp(kind,L"EDIT")){chrome::styleText(c,chrome::Surface::Field);chrome::decorateEdit(c,dpi);}
        else if(!_wcsicmp(kind,L"BUTTON"))chrome::styleButton(c,chrome::Button::Plain);
        else chrome::styleText(c,chrome::Surface::Panel);return c;
    }
    HWND button(const wchar_t *label,int id,int x,int y,int w,bool edit=false){HWND c=widget(L"BUTTON",label,WS_TABSTOP|BS_PUSHBUTTON,id,x,y,w,30);if(edit)edits.push_back(c);return c;}
    void message(const std::string &s){SetWindowTextW(feedback,wide(s).c_str());}
    void read(){if(draft.pending())return;auto a=narrowStrict(text(title)),b=narrowStrict(text(version)),c=narrowStrict(text(build));draft.title=std::move(a);draft.versionString=std::move(b);draft.buildText=std::move(c);const LRESULT selected=SendMessageW(windowPreset,CB_GETCURSEL,0,0);if(selected<0||selected>=VRPlayerWindowPresetCount)throw std::runtime_error("게임 기본 창 크기를 확인하세요.");draft.windowPreset=static_cast<uint32_t>(selected);const LRESULT mode=SendMessageW(windowMode,CB_GETCURSEL,0,0);if(mode<0||mode>=VRPlayerWindowModeCount)throw std::runtime_error("게임 기본 창 모드를 확인하세요.");draft.windowMode=static_cast<uint32_t>(mode);const LRESULT quality=SendMessageW(graphicsQuality,CB_GETCURSEL,0,0);if(quality<0||quality>=VRPlayerGraphicsQualityCount)throw std::runtime_error("게임 기본 그래픽 품질을 확인하세요.");draft.graphicsQuality=static_cast<uint32_t>(quality);const auto choices=interactionkey::choices();const LRESULT key=SendMessageW(interactionKey,CB_GETCURSEL,0,0);if(key<0||static_cast<size_t>(key)>=choices.size())throw std::runtime_error("게임 기본 상호작용 키를 확인하세요.");draft.interactionKey=choices[static_cast<size_t>(key)];const LRESULT location=SendMessageW(saveLocation,CB_GETCURSEL,0,0);if(location<0||location>1)throw std::runtime_error("게임 기본 저장 위치를 확인하세요.");draft.saveLocation=location==1?"portable":"user-data";}
    void fields(){refreshing=true;SetWindowTextW(title,wide(draft.title).c_str());SetWindowTextW(version,wide(draft.versionString).c_str());SetWindowTextW(build,wide(draft.buildText).c_str());SendMessageW(windowPreset,CB_SETCURSEL,draft.windowPreset,0);SendMessageW(windowMode,CB_SETCURSEL,draft.windowMode,0);SendMessageW(graphicsQuality,CB_SETCURSEL,draft.graphicsQuality,0);const auto choices=interactionkey::choices();auto key=std::find(choices.begin(),choices.end(),draft.interactionKey);SendMessageW(interactionKey,CB_SETCURSEL,key==choices.end()?0:static_cast<WPARAM>(key-choices.begin()),0);SendMessageW(saveLocation,CB_SETCURSEL,draft.saveLocation=="portable"?1:0,0);refreshing=false;touched=false;controls();}
    void controls(){
        for(HWND c:edits)EnableWindow(c,!draft.pending());EnableWindow(save,draft.canSave());EnableWindow(reload,!draft.pending()&&!draft.disconnected&&draft.supported);
        std::wstring label=L"기본 아이콘 사용";
        if(draft.iconAction=="import"){auto path=wide(draft.iconPath);label=L"새 아이콘: "+path.substr(path.find_last_of(L"/\\")+1)+L" · 저장할 때 검사합니다.";}
        else if(draft.iconAction=="keep"&&draft.saved().contains("icon")&&draft.saved()["icon"].value("present",false)){const auto &i=draft.saved()["icon"];label=L"저장된 아이콘 · "+std::to_wstring(i["width"].get<unsigned>())+L" × "+std::to_wstring(i["height"].get<unsigned>())+L"px · "+std::to_wstring(i["bytes"].get<unsigned>())+L"바이트";}
        SetWindowTextW(icon,label.c_str());message(draft.message);
    }
    bool discard(){
        if(childModal)return false;if(draft.pending()){message("저장 결과를 확인하는 동안에는 닫을 수 없습니다.");return false;}
        try{read();}catch(const std::exception &e){message(e.what());}
        if(!touched&&!draft.dirty())return true;
        childModal=true;const int result=MessageBoxW(window,L"저장하지 않은 배포 설정을 버릴까요?",L"게임 배포 설정",MB_YESNO|MB_DEFBUTTON2|MB_ICONQUESTION);childModal=false;return result==IDYES;
    }
    void choose(){
        if(childModal||draft.pending())return;read();
        Microsoft::WRL::ComPtr<IFileOpenDialog> dialog;
        if(FAILED(CoCreateInstance(CLSID_FileOpenDialog,nullptr,CLSCTX_INPROC_SERVER,IID_PPV_ARGS(dialog.GetAddressOf()))))throw std::runtime_error("PNG 파일 선택기를 열지 못했습니다.");
        COMDLG_FILTERSPEC filter{L"정사각 PNG 아이콘 (256~1024px, 4 MiB까지)",L"*.png"};dialog->SetFileTypes(1,&filter);dialog->SetOptions(FOS_FORCEFILESYSTEM|FOS_FILEMUSTEXIST|FOS_PATHMUSTEXIST|FOS_NOCHANGEDIR);dialog->SetTitle(L"게임 출시 아이콘 선택 · 저장할 때 검사·복사합니다");
        childModal=true;HRESULT shown=dialog->Show(window);childModal=false;if(shown==HRESULT_FROM_WIN32(ERROR_CANCELLED))return;if(FAILED(shown))throw std::runtime_error("PNG 파일을 선택하지 못했습니다.");
        Microsoft::WRL::ComPtr<IShellItem> item;PWSTR raw=nullptr;if(FAILED(dialog->GetResult(&item))||FAILED(item->GetDisplayName(SIGDN_FILESYSPATH,&raw)))throw std::runtime_error("PNG 파일 경로를 읽지 못했습니다.");
        std::wstring path(raw);CoTaskMemFree(raw);draft.chooseIcon(narrowStrict(path));touched=true;controls();
    }
public:
    HWND window{};
    Dialog(HWND parent,HINSTANCE app,HFONT f,int scale,const Json &state,behaviorui::Send callback):owner(parent),instance(app),font(f),dpi(scale),send(std::move(callback)){
        draft.receive(state);WNDCLASSEXW cls{sizeof(cls)};cls.hInstance=app;cls.lpfnWndProc=proc;cls.lpszClassName=ClassName;cls.hCursor=LoadCursor(nullptr,IDC_ARROW);RegisterClassExW(&cls);
        RECT r;GetWindowRect(parent,&r);window=CreateWindowExW(WS_EX_CONTROLPARENT,ClassName,L"게임 배포 설정",WS_POPUP|WS_CAPTION|WS_SYSMENU,r.left+px(70),r.top+px(70),px(580),px(700),parent,nullptr,app,this);
        if(!window)throw std::runtime_error("게임 배포 설정 창을 만들지 못했습니다.");
        try{
            chrome::darkTitle(window);
            widget(L"STATIC",L"이름은 80자까지, 버전은 숫자 세 개, 빌드는 1~9999입니다. 창 크기·모드, 그래픽 품질·상호작용 키와 저장 위치는 네이티브 게임 기본값입니다.",0,0,20,15,530,50);
            const wchar_t *labels[]={L"출시 이름",L"버전",L"빌드 번호"};HWND fields[3];
            for(int i=0;i<3;++i){widget(L"STATIC",labels[i],0,0,20,79+i*38,95,26);fields[i]=widget(L"EDIT",L"",WS_TABSTOP|WS_BORDER|ES_AUTOHSCROLL,Title+i,120,76+i*38,430,27);edits.push_back(fields[i]);}
            title=fields[0];version=fields[1];build=fields[2];SendMessageW(title,EM_SETCUEBANNER,TRUE,(LPARAM)L"프로젝트 이름 사용");
            widget(L"STATIC",L"기본 창 크기",0,0,20,195,95,26);windowPreset=widget(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,WindowPreset,120,190,430,220);edits.push_back(windowPreset);
            for(const wchar_t *choice:{L"플랫폼 기본 크기",L"컴팩트 · 960 × 600",L"HD · 1280 × 720",L"대형 · 1600 × 900"})SendMessageW(windowPreset,CB_ADDSTRING,0,(LPARAM)choice);
            widget(L"STATIC",L"기본 창 모드",0,0,20,233,95,26);windowMode=widget(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,WindowMode,120,228,430,120);edits.push_back(windowMode);
            for(const wchar_t *choice:{L"창 모드",L"전체 화면"})SendMessageW(windowMode,CB_ADDSTRING,0,(LPARAM)choice);
            widget(L"STATIC",L"기본 그래픽 품질",0,0,20,271,95,26);graphicsQuality=widget(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,GraphicsQuality,120,266,430,120);edits.push_back(graphicsQuality);
            for(const wchar_t *choice:{L"표준 · 기본 샘플링",L"부드럽게 · 지원 시 최대 4× MSAA"})SendMessageW(graphicsQuality,CB_ADDSTRING,0,(LPARAM)choice);
            widget(L"STATIC",L"기본 상호작용 키",0,0,20,309,95,26);interactionKey=widget(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,InteractionKey,120,304,430,120);edits.push_back(interactionKey);
            for(const auto &choice:interactionkey::choices())SendMessageW(interactionKey,CB_ADDSTRING,0,(LPARAM)wide(interactionkey::label(choice)).c_str());
            widget(L"STATIC",L"기본 저장 위치",0,0,20,342,95,26);saveLocation=widget(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,SaveLocation,120,337,430,100);edits.push_back(saveLocation);
            for(const wchar_t *choice:{L"사용자 데이터 폴더 · 기본값",L"게임 옆 이동식 폴더"})SendMessageW(saveLocation,CB_ADDSTRING,0,(LPARAM)choice);
            widget(L"STATIC",L"이동식 폴더는 내보낸 게임 옆 Vibereal Saves에 기록하며 폴더가 쓰기 가능해야 합니다. 설정을 바꾸면 기존 저장은 이동하지 않고 이전 위치에 남습니다.",0,0,20,378,530,48);
            icon=widget(L"STATIC",L"",0,0,20,432,530,36);button(L"PNG 선택…",Choose,20,469,130,true);button(L"기본 아이콘",Remove,160,469,130,true);
            widget(L"STATIC",L"아이콘은 256~1024px 정사각 PNG, 최대 4 MiB입니다. 애니메이션 PNG는 지원하지 않습니다. 저장할 때 검사·복사하며 원본은 바꾸지 않습니다.",0,0,20,508,530,48);
            feedback=widget(L"STATIC",L"",0,0,20,560,530,43);button(L"기본값 복원",Defaults,15,626,115,true);reload=button(L"저장본 다시 읽기",Reload,135,626,155);button(L"취소",Cancel,355,626,90);save=button(L"저장",Save,455,626,95);
            this->fields();EnableWindow(owner,FALSE);ShowWindow(window,SW_SHOW);SetFocus(title);
        }catch(...){DestroyWindow(window);throw;}
    }
    ~Dialog(){if(window)DestroyWindow(window);}
    bool close(){if(!window)return true;if(!discard())return false;DestroyWindow(window);return true;}
    bool translate(MSG &msg){if(!window)return false;if(msg.hwnd!=window&&!IsChild(window,msg.hwnd))return false;
        if(msg.message==WM_KEYDOWN&&msg.wParam==VK_ESCAPE){close();return true;}
        if(msg.message==WM_KEYDOWN&&msg.wParam==VK_RETURN){
            HWND focused=GetFocus();wchar_t kind[32]{};
            if(focused&&IsChild(window,focused)&&GetClassNameW(focused,kind,32)&&!_wcsicmp(kind,L"BUTTON")){
                if(IsWindowEnabled(focused))SendMessageW(focused,BM_CLICK,0,0);
            }else command(Save,0);
            return true;
        }
        if(IsDialogMessageW(window,&msg))return true;
        // Dispatch owned keys here so the main editor cannot reinterpret Ctrl+Z/S.
        TranslateMessage(&msg);DispatchMessageW(&msg);return true;
    }
    void receive(const Json &packet){if(!window)return;bool applied=draft.receive(packet);if(applied){DestroyWindow(window);return;}controls();}
    void command(int id,int notification){try{
        if(id==WindowPreset&&notification==CBN_SELCHANGE&&!refreshing){read();touched=true;controls();return;}
        if(id==WindowMode&&notification==CBN_SELCHANGE&&!refreshing){read();touched=true;controls();return;}
        if(id==GraphicsQuality&&notification==CBN_SELCHANGE&&!refreshing){read();touched=true;controls();return;}
        if(id==InteractionKey&&notification==CBN_SELCHANGE&&!refreshing){read();touched=true;controls();return;}
        if(id==SaveLocation&&notification==CBN_SELCHANGE&&!refreshing){read();touched=true;controls();return;}
        if((id==Title||id==Version||id==Build)&&notification==EN_CHANGE&&!refreshing){touched=true;read();controls();return;}
        if(id==Cancel){close();return;}if(draft.pending())return;
        if(id==Choose){choose();return;}if(id==Remove){read();draft.removeIcon();touched=true;controls();return;}
        if(id==Defaults){draft.defaults();fields();touched=true;return;}
        if(id==Reload){if(discard()){draft.reload();fields();}return;}
        if(id==Save){read();static uint64_t serial=0;auto request=draft.begin("release-"+std::to_string(GetCurrentProcessId())+"-"+std::to_string(++serial));controls();try{send(std::move(request));}catch(const std::exception &e){draft.fail(e.what());controls();}return;}
    }catch(const std::exception &e){message(e.what());}}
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
