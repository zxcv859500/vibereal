#include "../native/desktop/windows/game_ui_render_lifetime.hpp"
#include "../native/desktop/shared/game_ui_budget.hpp"
#include <functional>
#include <iostream>
using namespace gameui;
unsigned checks=0;
void check(bool value,const char *message){++checks;if(!value)throw std::runtime_error(message);}
void rejects(const std::function<void()> &fn,const char *message){bool rejected=false;try{fn();}catch(const std::exception&){rejected=true;}check(rejected,message);}
void seal(RenderLifetime &life,RenderLifetime::Use &use,RenderFrameToken token){life.sealed(token);life.sealUse(use,token);}
int main(){try{
    rejects([]{RenderLifetime life(0);},"zero device generation rejected");
    RenderLifetime life(7);RenderLifetime::Use active;
    life.touch(active);check(active.submitted&&active.touched&&!active.lastUse,"upload marks outstanding queue work");
    check(!life.releasable(active),"unsealed upload cannot release");
    rejects([&]{life.complete({7,1});},"unsubmitted completion rejected");
    rejects([&]{life.checkSeal({8,1});},"different device cannot seal");
    seal(life,active,{7,1});check(!active.touched&&active.lastUse==1,"caller fence seals upload");
    life.complete({7,1});check(!life.releasable(active),"active textures retain lease after frame completes");
    life.touch(active);check(active.touched,"reused textures acquire a new last use");
    life.retire(active);check(!life.releasable(active),"old completion cannot retire newer unsealed draw");
    rejects([&]{life.touch(active);},"retired texture cannot draw again");
    rejects([&]{life.checkSeal({7,1});},"repeated seal serial rejected");
    seal(life,active,{7,2});check(!life.releasable(active),"newer frame awaits its own completion");
    life.complete({7,1});check(!life.releasable(active),"duplicate older completion cannot release newer frame");
    rejects([&]{life.complete({8,2});},"wrong device completion rejected");
    rejects([&]{life.complete({7,3});},"future completion rejected");
    life.complete({7,2});check(life.releasable(active),"matching completed last use permits release");
    RenderLifetime::Use never;life.retire(never);check(life.releasable(never),"never submitted candidate can release immediately");
    RenderLifetime::Use failed;life.touch(failed);life.retire(failed);check(!life.releasable(failed),"partial failed upload remains charged without returned handle");
    seal(life,failed,{7,3});life.complete({7,3});check(life.releasable(failed),"fresh completion retires failed upload");
    RenderLifetime::Use unknown;life.touch(unknown);life.retire(unknown);seal(life,unknown,{7,4});life.lose();
    check(life.lost()&&!life.releasable(unknown),"unknown fence never proves release");
    rejects([&]{life.complete({7,4});},"unknown completion cannot be revived");
    rejects([&]{life.checkSeal({7,5});},"lost generation cannot submit again");
    RenderLifetime holes(9);RenderLifetime::Use older,newer;
    holes.touch(older);seal(holes,older,{9,1});holes.retire(older);
    holes.touch(newer);seal(holes,newer,{9,100});holes.retire(newer);
    rejects([&]{holes.complete({9,50});},"unissued serial inside submitted range rejects");
    check(!holes.releasable(older)&&!holes.releasable(newer),"rejected hole does not release any pending set");
    holes.complete({9,1});check(holes.releasable(older)&&!holes.releasable(newer),"exact older token only completes earlier work");
    holes.complete({9,100});check(holes.releasable(newer),"exact later token completes later work");
    RenderLifetime bounded(10);RenderLifetime::Use repeated;
    for(uint64_t serial=1;serial<=64;++serial){bounded.touch(repeated);seal(bounded,repeated,{10,serial});}
    rejects([&]{bounded.sealed({10,65});},"uncompleted caller tokens have bounded storage");
    check(repeated.lastUse==64,"full queue does not alter resource last use");
    bounded.complete({10,64});bounded.touch(repeated);seal(bounded,repeated,{10,65});bounded.retire(repeated);bounded.complete({10,65});
    check(bounded.releasable(repeated),"queue admits again after confirmed completion");
    using namespace gameuibudget;
    Ledger ledger;std::string error;auto editor=ledger.reserveGPU(MaxGPUBytes/2,{1,1},error);auto runtime=ledger.reserveGPU(MaxGPUBytes/2,{2,7},error);
    check(bool(editor)&&bool(runtime)&&ledger.snapshot().gpuBytes==MaxGPUBytes,"editor and runtime share exact process texture budget");
    check(!ledger.reserveGPU(4,{3,1},error),"new owner cannot exceed shared budget");
    editor.markSubmitted();runtime.markSubmitted();
    RenderLifetime partial(7);RenderLifetime::Use work;partial.touch(work);partial.retire(work);
    check(!partial.releasable(work)&&ledger.snapshot().gpuBytes==MaxGPUBytes,"partial upload retains full reservation");
    seal(partial,work,{7,1});partial.complete({7,1});if(partial.releasable(work))runtime.complete();
    check(ledger.snapshot().gpuBytes==MaxGPUBytes/2,"matching completion refunds only runtime reservation");
    editor.quarantine();check(ledger.snapshot().gpuBytes==MaxGPUBytes/2&&ledger.snapshot().quarantinedBytes==MaxGPUBytes/2&&ledger.snapshot().poisoned,"unknown editor fence preserves charge and blocks runtime");
    check(!ledger.reserveGPU(4,{2,8},error),"new device generation cannot bypass unknown work");
    Ledger cpu;auto prepared=cpu.acquireCPU({1,1},error);check(bool(prepared),"CPU preparation admitted");
    auto result=std::move(prepared);check(!prepared&&bool(result)&&cpu.snapshot().cpuBusy,"completed result retains admission after ownership transfer");
    check(!cpu.acquireCPU({2,1},error),"pending runtime cannot overlap retained editor result");
    result.release();auto next=cpu.acquireCPU({2,1},error);check(bool(next),"next owner admitted after actual result disposal");
    std::cout<<"PASS "<<checks<<" borrowed UI lifetime/admission CPU checks\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL after "<<checks<<": "<<e.what()<<'\n';return 1;}}
