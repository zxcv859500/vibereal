#include "game_ui_runtime_view.hpp"
#include "game_ui_worker.hpp"
#include "game_ui_display_status.hpp"
#include <d3d11.h>
#include <wrl/client.h>
#include <GL/gl.h>
#include <cstdio>
#include <cstring>
#include <stdexcept>
namespace gameui {
namespace {
using Json=gameuiruntime::Json;using Microsoft::WRL::ComPtr;
void require(bool ok,const char *message){if(!ok)throw std::runtime_error(message);}
using Fence=void*;using FenceFn=Fence(APIENTRY*)(GLenum,GLbitfield);using WaitFn=GLenum(APIENTRY*)(Fence,GLbitfield,unsigned long long);using DeleteFn=void(APIENTRY*)(Fence);
struct Current {
    HDC dc=wglGetCurrentDC();HGLRC gl=wglGetCurrentContext();bool restored=false;
    Current(HDC d,HGLRC g){require(wglMakeCurrent(d,g)!=FALSE,"Runtime UI WGL context unavailable");}
    void finish(){if(restored)return;restored=true;if(!wglMakeCurrent(dc,gl)){gameuibudget::processLedger().poison();throw std::runtime_error("Runtime UI WGL restore failed");}}
    ~Current(){try{finish();}catch(...){}}
};
template<class T>T extension(const char *name){auto p=wglGetProcAddress(name);require(p&&p!=reinterpret_cast<PROC>(1)&&p!=reinterpret_cast<PROC>(2)&&p!=reinterpret_cast<PROC>(3)&&p!=reinterpret_cast<PROC>(-1),"Runtime UI requires OpenGL completion fences");return reinterpret_cast<T>(p);}
}
struct RuntimeView::State {
    HWND hwnd;HINSTANCE module;gameuiruntime::Controller control;std::function<void(Json)> send;
    std::function<void(const Json &)> displayed;DisplayStatus chrome;
    std::function<void(bool,const Json &)> probe;
    gameuischeduler::Owner work{gameuischeduler::nextOwner(),1},gpuOwner{gameuischeduler::nextOwner(),1};
    std::unique_ptr<RenderPass> pass;ComPtr<ID3D11Device> device;ComPtr<ID3D11DeviceContext> context;HDC dc=nullptr;HGLRC gl=nullptr;
    FenceFn fenceFn=nullptr;WaitFn waitFn=nullptr;DeleteFn deleteFn=nullptr;
    struct Completion {RenderFrameToken token;ComPtr<ID3D11Query> query;Fence fence=nullptr;uint64_t started=0;gameuiruntime::FramePtr frame;bool presented=false;std::optional<gameuismoke::Evidence> smoke;};
    std::optional<Completion> completion;uint64_t serial=0;bool fault=false;
    std::shared_ptr<const Json> images;std::optional<PreparedResult> prepared;
    gameuiruntime::FramePtr readyFrame,currentFrame;RenderPass::Textures readyTextures,currentTextures;
    gameuipaint::Plan readyPlan,currentPlan;
    State(HWND w,HINSTANCE m):hwnd(w),module(m){}
    void transmit(Json value){if(send)send(std::move(value));}
    void cancelWork(){cancelPreparation(work);++work.generation;prepared.reset();readyFrame.reset();const bool pending=readyTextures&&readyTextures!=currentTextures&&pass;if(pending)pass->retire(readyTextures);readyTextures.reset();if(pending&&!completion)seal({});}
    void emitFailure(const char *error){
        if(fault)return;fault=true;control.block();
        try{cancelWork();}catch(...){if(pass&&!pass->completeRemovedDevice())pass->unknownCompletion();}
        if(control.enabled())transmit({{"type","runtimePrepared"},{"visitEpoch",epoch},{"resourceRevision",resource},{"ok",false},{"message",std::string(error).substr(0,3000)}});
    }
    std::string epoch;uint64_t resource=0;
    void seal(gameuiruntime::FramePtr frame){
        require(pass&&!completion,"Runtime UI completion slot unavailable");Completion c;c.token={gpuOwner.generation,++serial};c.started=GetTickCount64();c.frame=std::move(frame);
        // Reserve the completion object before submitting anything that can
        // fail: upload work is also retained by this exact queue fence.
        completion.emplace(std::move(c));auto &value=*completion;
        try{
            if(gl){Current current(dc,gl);value.fence=fenceFn(0x9117,0);require(value.fence&&glGetError()==GL_NO_ERROR,"Runtime UI GL fence failed");glFlush();current.finish();}
            else{D3D11_QUERY_DESC desc{D3D11_QUERY_EVENT,0};require(SUCCEEDED(device->CreateQuery(&desc,&value.query)),"Runtime UI completion query failed");context->End(value.query.Get());context->Flush();}
            pass->seal(value.token);
        }catch(...){pass->unknownCompletion();throw;}
    }
    void pollCompletion(){
        if(!completion)return;auto &c=*completion;bool done=false;
        if(gl){Current current(dc,gl);auto status=waitFn(c.fence,0,0);require(status==0x911A||status==0x911C||status==0x911B,"Runtime UI GL completion failed");done=status!=0x911B;current.finish();}
        else{if(FAILED(device->GetDeviceRemovedReason())){pass->completeRemovedDevice();throw std::runtime_error("Runtime UI Direct3D device removed");}auto status=context->GetData(c.query.Get(),nullptr,0,D3D11_ASYNC_GETDATA_DONOTFLUSH);require(status==S_OK||status==S_FALSE,"Runtime UI completion query failed");done=status==S_OK;}
        require(done||GetTickCount64()-c.started<10000,"Runtime UI GPU completion timed out");if(!done)return;
        if(gl){Current current(dc,gl);deleteFn(c.fence);c.fence=nullptr;require(glGetError()==GL_NO_ERROR,"Runtime UI GL fence deletion failed");current.finish();}
        pass->complete(c.token);auto frame=c.frame;const bool shown=c.presented;auto smoke=std::move(c.smoke);completion.reset();
        if(shown&&frame&&control.enabled()&&!fault&&frame->identity.epoch==epoch&&frame->identity.resource==resource&&frame->identity.viewport==control.viewport().revision&&control.viewport().width&&control.viewport().height){
            control.display(frame);if(chrome.accept(control,frame)&&displayed)try{displayed(frame->world);}catch(const std::exception &e){emitFailure(e.what());}
            if(smoke&&probe&&!fault){smoke->presented(frame->identity);auto flat=frame->world;flat["ui"]=frame->ui;
                probe(smoke->result()==gameuismoke::Result::Passed,flat);}
        }
    }
    void consume(){
        if(!prepared){if(auto value=takePreparation(work))prepared=std::move(value);}
        if(!prepared)return;
        auto frame=std::static_pointer_cast<const gameuiruntime::Frame>(prepared->context);
        if(prepared->lease.cancelled()||!control.enabled()||!frame||frame->identity.viewport!=control.viewport().revision||(currentFrame&&frame->identity.frame<=currentFrame->identity.frame)||(readyFrame&&frame->identity.frame<=readyFrame->identity.frame)){prepared.reset();return;}
        require(prepared->error.empty(),prepared->error.c_str());require(bool(prepared->prepared),"Runtime UI preparation returned no resources");
        if(completion||readyFrame)return;
        const auto needed=prepared->prepared->plan.textureBytes;const auto memory=gameuibudget::processLedger().snapshot();require(!memory.poisoned,"Runtime UI GPU ownership is unknown; restart the application");
        if(memory.gpuBytes>gameuibudget::MaxGPUBytes-needed){
            control.block();
            if(readyTextures&&readyTextures!=currentTextures)pass->retire(readyTextures);readyTextures.reset();readyFrame.reset();
            if(currentTextures){pass->retire(currentTextures);currentTextures.reset();currentFrame.reset();}
            // Other editor owner may still occupy the ledger. Never allocate
            // over its charge; a bounded wait is handled by the adapter timer.
            if(gameuibudget::processLedger().snapshot().gpuBytes>gameuibudget::MaxGPUBytes-needed){if(!budgetWait)budgetWait=GetTickCount64();require(GetTickCount64()-budgetWait<10000,"Shared UI texture budget is occupied by another view");return;}
        }
        budgetWait=0;
        try{auto textures=pass->upload(*prepared->prepared);if(readyTextures&&readyTextures!=currentTextures)pass->retire(readyTextures);readyTextures=std::move(textures);readyFrame=frame;readyPlan=std::move(prepared->prepared->plan);prepared.reset();}
        catch(...){prepared.reset();if(!completion)seal({});throw;}
    }
    uint64_t budgetWait=0;
};
RuntimeView::RuntimeView(HWND w,HINSTANCE m):s(new State(w,m)){}
RuntimeView::~RuntimeView(){
    s->displayed={};
    s->probe={};
    cancelPreparation(s->work);s->prepared.reset();
    if(s->pass){try{if(s->readyTextures&&s->readyTextures!=s->currentTextures)s->pass->retire(s->readyTextures);if(s->currentTextures)s->pass->retire(s->currentTextures);if(s->completion)s->pollCompletion();if(s->completion)s->pass->unknownCompletion();}catch(...){if(!s->pass->completeRemovedDevice())s->pass->unknownCompletion();}}
    if(s->completion&&s->completion->fence){try{Current current(s->dc,s->gl);s->deleteFn(s->completion->fence);current.finish();}catch(...){}}
}
void RuntimeView::sender(std::function<void(Json)> send){s->send=std::move(send);}
void RuntimeView::displayed(std::function<void(const Json &)> callback){s->displayed=std::move(callback);}
void RuntimeView::probe(std::function<void(bool,const Json &)> callback){s->probe=std::move(callback);}
std::optional<gameuismoke::Sample> RuntimeView::smokeSample()const{return s->probe&&drawable()?gameuismoke::select(s->currentPlan):std::nullopt;}
void RuntimeView::device(ID3D11Device *d,ID3D11DeviceContext *c,HDC dc,HGLRC gl){
    require(!s->pass,"Runtime UI device already bound");s->device=d;s->context=c;s->dc=dc;s->gl=gl;
    if(gl){Current current(dc,gl);const char *version=reinterpret_cast<const char*>(glGetString(GL_VERSION)),*extensions=reinterpret_cast<const char*>(glGetString(GL_EXTENSIONS));int major=0,minor=0;require(version&&std::sscanf(version,"%d.%d",&major,&minor)==2,"Runtime UI GL version unavailable");require(major>3||(major==3&&minor>=2)||(extensions&&std::strstr(extensions,"GL_ARB_sync")),"Runtime UI needs GL_ARB_sync");s->fenceFn=extension<FenceFn>("glFenceSync");s->waitFn=extension<WaitFn>("glClientWaitSync");s->deleteFn=extension<DeleteFn>("glDeleteSync");current.finish();s->pass=std::make_unique<RenderPass>(dc,gl,s->gpuOwner);}
    else s->pass=std::make_unique<RenderPass>(d,c,s->gpuOwner);
}
void RuntimeView::prepare(const Json &header,uint32_t w,uint32_t h){stop();
    // A CPU/known upload failure may be retried after its exact retirement.
    // Unknown completion and a removed device still require device recovery.
    if(s->fault&&s->pass&&!s->completion&&s->pass->residentBytes()==0&&!gameuibudget::processLedger().snapshot().poisoned&&(!s->device||SUCCEEDED(s->device->GetDeviceRemovedReason())))s->fault=false;
    require(s->pass&&!s->fault,"Runtime UI GPU unavailable");auto catalog=gameuiruntime::parseCatalog(header.at("ui"));s->epoch=header.at("visitEpoch");s->resource=header.at("resourceRevision");s->images=std::make_shared<const Json>(catalog.images);s->control.prepare(s->epoch,s->resource,std::move(catalog),w,h);}
bool RuntimeView::offer(const Json &flat){
    require(!s->fault,"Runtime UI is stopped after a failure");
    auto frame=s->control.offer(flat);if(!frame)return false;
    if(s->currentFrame&&s->currentTextures&&frame->projections==s->currentFrame->projections){
        if(s->readyTextures&&s->readyTextures!=s->currentTextures){s->pass->retire(s->readyTextures);s->readyTextures.reset();if(!s->completion)s->seal({});}
        s->readyFrame=frame;s->readyTextures=s->currentTextures;s->readyPlan=s->currentPlan;return true;
    }
    const auto images=s->images;const auto module=s->module;const auto viewport=s->control.viewport();
    submitPreparation(s->work,[frame,images,module,viewport](const auto &cancelled){auto plan=gameuipaint::prepareScreens(frame->projections,*images,viewport.width,viewport.height);return prepareCanvasResources(std::move(plan),module,cancelled);},frame);
    return true;
}
void RuntimeView::resize(uint32_t w,uint32_t h){try{auto packet=s->control.resize(w,h);if(packet){s->cancelWork();s->transmit(std::move(*packet));}else if(!w||!h){s->cancelWork();}}catch(const std::exception &e){s->emitFailure(e.what());}}
void RuntimeView::poll(){
    if(!s->pass)return;
    try{s->pollCompletion();}catch(const std::exception &e){if(s->pass->completeRemovedDevice())s->completion.reset();else s->pass->unknownCompletion();s->emitFailure(e.what());}
    // CPU/known partial-upload errors do not imply an unknown GPU completion.
    // Their successfully inserted fence remains pollable after reporting failure.
    if(!s->fault)try{s->consume();}catch(const std::exception &e){s->emitFailure(e.what());}
    if(s->readyFrame||s->completion||(s->currentFrame&&!s->control.ready()))InvalidateRect(s->hwnd,nullptr,FALSE);
}
gameuiruntime::FramePtr RuntimeView::candidate()const{return !s->fault&&!s->completion?s->readyFrame:gameuiruntime::FramePtr{};}
void RuntimeView::activate(){require(bool(candidate())&&s->readyTextures,"Runtime UI candidate unavailable");if(s->currentTextures&&s->currentTextures!=s->readyTextures)s->pass->retire(s->currentTextures);s->currentFrame=std::move(s->readyFrame);s->currentTextures=std::move(s->readyTextures);s->currentPlan=std::move(s->readyPlan);}
bool RuntimeView::drawable()const{return !s->fault&&!s->completion&&s->currentFrame&&s->currentTextures&&s->currentFrame->identity.viewport==s->control.viewport().revision&&s->control.viewport().width&&s->control.viewport().height;}
void RuntimeView::draw(){require(drawable(),"Runtime UI bundle unavailable");s->pass->draw(s->currentTextures,s->currentPlan.draws);}
void RuntimeView::sealDraw(std::optional<bool> readback){s->seal(s->currentFrame);if(s->probe){s->completion->smoke.emplace(s->currentFrame->identity);s->completion->smoke->readback(s->currentFrame->identity,readback.value_or(false));}}
void RuntimeView::presented(Presentation result){if(s->completion)s->completion->presented=result.succeeded&&result.displayed;if(!result.succeeded){try{if(s->pass&&!s->completion)s->seal({});}catch(...){if(!s->pass->completeRemovedDevice())s->pass->unknownCompletion();}s->emitFailure("World/UI presentation failed");}}
void RuntimeView::stop(){s->control.stop();s->chrome.clear();try{s->cancelWork();if(s->currentTextures&&s->pass){s->pass->retire(s->currentTextures);if(!s->completion)s->seal({});}}catch(...){s->fault=true;if(s->pass&&!s->pass->completeRemovedDevice())s->pass->unknownCompletion();}s->currentTextures.reset();s->currentFrame.reset();s->images.reset();}
void RuntimeView::failure(const std::string &error){s->emitFailure(error.c_str());}
bool RuntimeView::failed()const{return s->fault;}
bool RuntimeView::needsDeviceRecovery()const{return (s->fault&&gameuibudget::processLedger().snapshot().poisoned)||(s->device&&FAILED(s->device->GetDeviceRemovedReason()));}
bool RuntimeView::busy()const{return bool(s->completion)||bool(s->prepared)||bool(s->readyFrame);}
gameuiruntime::Controller &RuntimeView::controller(){return s->control;}
}
