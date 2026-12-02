#include "game_ui_canvas.hpp"
#include "game_ui_canvas_state.hpp"
#include "game_ui_canvas_interaction.hpp"
#include "game_ui_gpu.hpp"
#include "game_ui_worker.hpp"
#include <commctrl.h>
#include <windowsx.h>
#include <atomic>
#include <condition_variable>
#include <mutex>
#include <optional>
#include <stdexcept>
#include <thread>
#include <utility>

namespace gameui {
namespace {
using Json=gameuipaint::Json;
constexpr wchar_t CanvasClass[]=L"Vibereal.GameUICanvas";
std::wstring wide(const std::string &value){if(value.empty())return {};const int n=MultiByteToWideChar(CP_UTF8,0,value.data(),int(value.size()),nullptr,0);std::wstring result(size_t(n),L'\0');MultiByteToWideChar(CP_UTF8,0,value.data(),int(value.size()),result.data(),n);return result;}

}
struct Canvas::State {
    HWND hwnd{},cover{};HINSTANCE module{};std::function<void(const std::wstring&)> status;std::unique_ptr<CanvasGPU> gpu;
    CanvasState state;Json screen,projection,images;std::string requested="auto",opened;gameuischeduler::Owner workOwner{gameuischeduler::nextOwner(),1};gameuischeduler::Lease cpu;std::unique_ptr<PreparedCanvas> prepared;
    Canvas::Editing editing;CanvasInteraction interaction;std::string selected;double handleScale=1;
    bool retiring=false,retired=true,closed=false,deviceError=false,recreate=false,detached=false,retirementFailed=false;uint64_t retirementStarted=0,frameStarted=0;
    static std::unique_ptr<State> &retirement(){static std::unique_ptr<State> value;return value;}
    static bool &lostOwner(){static bool value=false;return value;}
    State(HINSTANCE m,std::function<void(const std::wstring&)> callback):module(m),status(std::move(callback)){}
    void notify(const std::wstring &value){if(status)status(value);}
    bool ready()const{return state.phase()==CanvasState::Phase::Ready&&!deviceError&&!retiring;}
    bool editable()const{return editing.current&&editing.current(interaction.core().snapshot());}
    bool cancel(){const bool active=interaction.core().active();interaction.cancel();if(GetCapture()==hwnd)ReleaseCapture();if(active)InvalidateRect(hwnd,nullptr,FALSE);return active;}
    void clearInteraction(){cancel();interaction.clear();}
    void installInteraction(){
        if(!ready()||!screen.is_object())return;
        RECT r{};GetClientRect(hwnd,&r);interaction.install(screen,projection,{double(r.right),double(r.bottom),handleScale},selected,state.ticket());
        InvalidateRect(hwnd,nullptr,FALSE);
    }
    void pointerDown(int x,int y){
        if(!ready()||!editable())return;
        SetFocus(hwnd);
        const bool capture=interaction.begin(ready(),editable(),state.ticket(),x,y);
        selected=interaction.core().selected();
        if(editing.select)editing.select(selected);
        if(capture){SetCapture(hwnd);if(GetCapture()!=hwnd){cancel();notify(L"포인터를 캡처하지 못했습니다. 초안을 보존했습니다.");}}
        InvalidateRect(hwnd,nullptr,FALSE);
    }
    void pointerMove(int x,int y){
        if(!interaction.core().active())return;
        if(GetCapture()!=hwnd){cancel();return;}
        interaction.move(ready(),editable(),state.ticket(),x,y);
        if(!interaction.core().active()){cancel();return;}
        InvalidateRect(hwnd,nullptr,FALSE);
    }
    void pointerUp(int x,int y){
        if(!interaction.core().active())return;
        if(GetCapture()!=hwnd){cancel();return;}
        auto edit=interaction.finish(ready(),editable(),state.ticket(),x,y);
        const auto error=interaction.core().error();
        // finish clears active before ReleaseCapture synchronously dispatches
        // WM_CAPTURECHANGED. The returned candidate is consumed only once.
        ReleaseCapture();InvalidateRect(hwnd,nullptr,FALSE);
        if(!error.empty()){notify(wide(error));return;}
        if(edit&&editing.commit&&!editing.commit(edit->before,edit->after))notify(L"편집 상태가 바뀌어 드래그를 취소했습니다. 현재 초안을 보존했습니다.");
    }
    void coverOld(){if(!cover)return;RECT rect{};GetWindowRect(hwnd,&rect);MapWindowPoints(nullptr,GetParent(hwnd),reinterpret_cast<POINT*>(&rect),2);SetWindowPos(cover,HWND_TOP,rect.left,rect.top,rect.right-rect.left,rect.bottom-rect.top,SWP_NOACTIVATE|SWP_SHOWWINDOW);}
    void ensureTimer(){if(!SetTimer(hwnd,1,16,nullptr))throw std::runtime_error("UI canvas timer failed");}
    void startRetirement(){
        if(retiring||!gpu||gpu->backend().empty())return;
        gpu->retire();retiring=true;retired=false;retirementStarted=GetTickCount64();ensureTimer();
    }
    void fail(const std::string &error){
        clearInteraction();
        prepared.reset();cpu.release();cancelPreparation(workOwner);++workOwner.generation;state.fail(state.ticket());deviceError=true;recreate=true;
        notify(L"GPU 캔버스 오류 · "+wide(error)+L" · 초안은 보존했습니다.");coverOld();
        // Keep potentially submitted textures alive. A future retry must pass
        // the same retirement barrier; never allocate over an unknown fence.
        try{startRetirement();}catch(...){KillTimer(hwnd,1);}
    }
    void clear(){
        clearInteraction();screen=nullptr;
        coverOld();
        cancelPreparation(workOwner);++workOwner.generation;state.invalidate();prepared.reset();cpu.release();projection=nullptr;images=nullptr;
        try{startRetirement();}catch(const std::exception &e){fail(e.what());}
        InvalidateRect(hwnd,nullptr,FALSE);
    }
    void queue(){
        clearInteraction();
        coverOld();
        cancelPreparation(workOwner);++workOwner.generation;prepared.reset();cpu.release();state.invalidate();
        RECT client{};GetClientRect(hwnd,&client);
        try{startRetirement();}catch(const std::exception &e){fail(e.what());return;}
        if(!projection.is_object()||client.right<=0||client.bottom<=0){InvalidateRect(hwnd,nullptr,FALSE);return;}
        const auto p=projection,i=images;const auto m=module;const uint32_t w=client.right,h=client.bottom;
        auto job=submitPreparation(workOwner,[p,i,m,w,h](const auto &cancelled){return prepareCanvasResources(gameuipaint::prepare(p,i,w,h),m,cancelled);});
        state.begin(job.serial);notify(L"GPU 캔버스 준비 중 · 이전 화면은 표시하지 않습니다.");
        try{ensureTimer();}catch(const std::exception &e){fail(e.what());}
        InvalidateRect(hwnd,nullptr,FALSE);
    }
    void poll(){
        if(retiring){
            try{
                if(gpu->pollRetired()==CanvasGPU::Retired::Waiting){if(GetTickCount64()-retirementStarted>=10000){retirementFailed=true;KillTimer(hwnd,1);fail("UI GPU completion timed out; restart the application before allocating new UI textures");}return;}
                retiring=false;retired=true;
            }catch(const std::exception &e){retirementFailed=true;KillTimer(hwnd,1);fail(e.what());return;}
        }
        if(detached){DestroyWindow(hwnd);return;}
        if(auto result=takePreparation(workOwner)){
            if(state.accepts(result->ticket.serial)){
                if(!result->error.empty()){deviceError=false;state.fail(result->ticket.serial);notify(L"GPU 캔버스 준비 오류 · "+wide(result->error)+L" · 초안은 보존했습니다.");}
                else {cpu=std::move(result->lease);prepared=std::move(result->prepared);}
            }
        }
        if(prepared&&state.accepts(state.ticket())&&retired){
            try {
                if(lostOwner())throw std::runtime_error("Previous UI GPU ownership could not be retained; restart the application before uploading textures");
                auto &old=retirement();
                if(old&&old->hwnd){
                    if(old->retirementFailed)throw std::runtime_error("Previous UI GPU completion failed; restart the application to retry safely");
                    notify(L"닫힌 캔버스의 GPU 작업 종료를 기다리는 중…");return;
                }
                old.reset();
                if(!gpu)gpu=std::make_unique<CanvasGPU>(hwnd);
                if(opened!=requested||recreate){gpu->close();opened.clear();recreate=false;}
                if(gpu->backend().empty()){gpu->open(requested);opened=requested;}
                gpu->upload(*prepared);prepared.reset();cpu.release();
                state.uploaded(state.ticket(),true,true);deviceError=false;gpu->firstFrame();frameStarted=GetTickCount64();
                notify(L"GPU 캔버스 · 첫 화면의 GPU 완료를 기다리는 중…");
            }catch(const std::exception &e){fail(e.what());return;}
        }
        if(state.phase()==CanvasState::Phase::Rendering){
            try{
                if(gpu->pollFirstFrame()){
                    state.publish(state.ticket(),true,true);installInteraction();if(cover)ShowWindow(cover,SW_HIDE);
                    notify(L"GPU 캔버스 · "+wide(gpu->backend())+L" · 선택·드래그로 초안 편집 · 게임 실행은 아직 미지원");
                }else if(GetTickCount64()-frameStarted>=10000)fail("UI first-frame completion timed out");
            }catch(const std::exception &e){fail(e.what());return;}
        }
        if(!retiring&&state.phase()!=CanvasState::Phase::Preparing&&state.phase()!=CanvasState::Phase::Rendering)KillTimer(hwnd,1);
    }
    void draw(){
        if(!gpu||gpu->backend().empty()||deviceError){RECT client{};GetClientRect(hwnd,&client);auto dc=GetDC(hwnd);auto brush=CreateSolidBrush(RGB(14,15,19));FillRect(dc,&client,brush);DeleteObject(brush);ReleaseDC(hwnd,dc);return;}
        try{gpu->draw(state.phase()==CanvasState::Phase::Ready||state.phase()==CanvasState::Phase::Rendering,ready()&&editable()?interaction.core().overlayDraws():std::vector<gameuipaint::Draw>{});}catch(const std::exception &e){fail(e.what());}
    }
    // Detach only while resources are awaiting an API completion fence. The
    // original HWND/HDC stay alive, and the global slot blocks a new canvas's
    // upload until this exact resource owner has retired.
    bool detach(){
        clearInteraction();editing={};screen=nullptr;
        status={};cancelPreparation(workOwner);++workOwner.generation;state.invalidate();prepared.reset();cpu.release();projection=nullptr;images=nullptr;
        if(!gpu||gpu->backend().empty()||gpu->residentBytes()==0)return false;
        try{startRetirement();if(gpu->pollRetired()==CanvasGPU::Retired::Complete){retiring=false;retired=true;return false;}}
        catch(...){retirementFailed=true;}
        auto &old=retirement();
        // A newer canvas cannot upload while old is live, so it can never
        // also need a second texture retirement slot.
        if(old&&old->hwnd){lostOwner()=true;return false;} // Defensive: poll() never admits a second upload.
        ShowWindow(hwnd,SW_HIDE);SetWindowLongPtrW(hwnd,GWL_STYLE,(GetWindowLongPtrW(hwnd,GWL_STYLE)&~WS_CHILD)|WS_POPUP);
        SetParent(hwnd,nullptr);SetWindowLongPtrW(hwnd,GWLP_HWNDPARENT,0);
        if(GetParent(hwnd)!=nullptr||(GetWindowLongPtrW(hwnd,GWL_STYLE)&WS_CHILD)){lostOwner()=true;return false;}
        detached=true;
        if(retirementFailed)KillTimer(hwnd,1);else try{ensureTimer();}catch(...){retirementFailed=true;KillTimer(hwnd,1);}
        return true;
    }
    static LRESULT CALLBACK coverProc(HWND hwnd,UINT message,WPARAM wp,LPARAM lp,UINT_PTR id,DWORD_PTR data){
        if(message==WM_NCDESTROY){auto self=reinterpret_cast<State*>(data);self->cover=nullptr;RemoveWindowSubclass(hwnd,coverProc,id);}
        return DefSubclassProc(hwnd,message,wp,lp);
    }
    static LRESULT CALLBACK proc(HWND hwnd,UINT message,WPARAM wp,LPARAM lp){
        auto self=reinterpret_cast<State*>(GetWindowLongPtrW(hwnd,GWLP_USERDATA));
        if(message==WM_NCCREATE){self=static_cast<State*>(reinterpret_cast<CREATESTRUCTW*>(lp)->lpCreateParams);self->hwnd=hwnd;SetWindowLongPtrW(hwnd,GWLP_USERDATA,reinterpret_cast<LONG_PTR>(self));}
        if(!self)return DefWindowProcW(hwnd,message,wp,lp);
        switch(message){
        case WM_ERASEBKGND:return 1;
        case WM_GETDLGCODE:return DLGC_WANTARROWS;
        case WM_LBUTTONDOWN:try{self->pointerDown(GET_X_LPARAM(lp),GET_Y_LPARAM(lp));}catch(const std::exception &e){self->cancel();self->notify(wide(e.what()));}return 0;
        case WM_MOUSEMOVE:try{self->pointerMove(GET_X_LPARAM(lp),GET_Y_LPARAM(lp));}catch(const std::exception &e){self->cancel();self->notify(wide(e.what()));}return 0;
        case WM_LBUTTONUP:try{self->pointerUp(GET_X_LPARAM(lp),GET_Y_LPARAM(lp));}catch(const std::exception &e){self->cancel();self->notify(wide(e.what()));}return 0;
        case WM_CANCELMODE:case WM_KILLFOCUS:self->cancel();return 0;
        case WM_CAPTURECHANGED:if(reinterpret_cast<HWND>(lp)!=hwnd)self->cancel();return 0;
        case WM_SIZE:try{self->queue();}catch(const std::exception &e){self->fail(e.what());}return 0;
        case WM_MOVE:self->coverOld();if(self->state.phase()==CanvasState::Phase::Ready&&self->cover)ShowWindow(self->cover,SW_HIDE);return 0;
        case WM_TIMER:if(wp==1)self->poll();return 0;
        case WM_PAINT:{PAINTSTRUCT paint{};BeginPaint(hwnd,&paint);self->draw();EndPaint(hwnd,&paint);return 0;}
        case WM_NCDESTROY:self->clearInteraction();self->closed=true;cancelPreparation(self->workOwner);++self->workOwner.generation;self->prepared.reset();self->cpu.release();self->gpu.reset();if(self->cover)DestroyWindow(self->cover);KillTimer(hwnd,1);self->hwnd=nullptr;SetWindowLongPtrW(hwnd,GWLP_USERDATA,0);return DefWindowProcW(hwnd,message,wp,lp);
        }return DefWindowProcW(hwnd,message,wp,lp);
    }
};
Canvas::Canvas(HWND parent,HINSTANCE module,std::function<void(const std::wstring&)> status):s(new State(module,std::move(status))){
    WNDCLASSEXW cls{sizeof(cls)};cls.hInstance=module;cls.lpfnWndProc=State::proc;cls.lpszClassName=CanvasClass;cls.style=CS_OWNDC;cls.hCursor=LoadCursor(nullptr,IDC_ARROW);RegisterClassExW(&cls);
    if(!CreateWindowExW(0,CanvasClass,L"게임 UI GPU 캔버스",WS_CHILD|WS_VISIBLE|WS_CLIPSIBLINGS|WS_TABSTOP,0,0,1,1,parent,nullptr,module,s.get()))throw std::runtime_error("UI GPU canvas window failed");
    s->cover=CreateWindowExW(0,L"STATIC",L"",WS_CHILD|WS_VISIBLE|WS_CLIPSIBLINGS|SS_BLACKRECT,0,0,1,1,parent,nullptr,module,nullptr);
    if(!s->cover){DestroyWindow(s->hwnd);throw std::runtime_error("UI canvas status cover failed");}
    if(!SetWindowSubclass(s->cover,State::coverProc,1,reinterpret_cast<DWORD_PTR>(s.get()))){DestroyWindow(s->cover);s->cover=nullptr;DestroyWindow(s->hwnd);throw std::runtime_error("UI canvas cover lifecycle hook failed");}
    s->coverOld();
}
Canvas::~Canvas(){
    if(s->cover){DestroyWindow(s->cover);s->cover=nullptr;}
    if(!s->hwnd)return;
    if(s->detach())State::retirement()=std::move(s);
    else DestroyWindow(s->hwnd);
}
HWND Canvas::window()const{return s->hwnd;}
void Canvas::editing(Editing callbacks){s->cancel();s->editing=std::move(callbacks);}
void Canvas::selection(const std::string &id){if(s->selected==id)return;s->cancel();s->selected=id;s->interaction.select(id);InvalidateRect(s->hwnd,nullptr,FALSE);}
void Canvas::handleScale(double value){if(s->handleScale==value)return;s->cancel();s->handleScale=value;s->installInteraction();}
bool Canvas::active()const{return s->interaction.core().active();}
bool Canvas::cancel(){return s->cancel();}
void Canvas::submit(const Json &screen,const Json &projection,const Json &images,const std::string &backend){s->screen=screen;s->projection=projection;s->images=images;s->requested=backend;s->queue();}
void Canvas::invalidate(){s->clear();}
void Canvas::backend(const std::string &backend){if(s->requested==backend)return;s->requested=backend;s->queue();}
}
