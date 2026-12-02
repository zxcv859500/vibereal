#import "../native/desktop/macos/GameUIRenderPass.h"
#include <iostream>
#include <functional>
using namespace gameuipaint;
unsigned checks=0;
void check(bool b,const char *s){++checks;if(!b)throw std::runtime_error(s);}
void rejects(const std::function<void()> &f,const char *s){bool rejected=false;try{f();}catch(const std::exception &){rejected=true;}check(rejected,s);}
int main(){@autoreleasepool{try{
    gameuibudget::Ledger ledger;std::string error;gameuibudget::Owner owner{5,7};
    Json n={{"id","text"},{"type","text"},{"rect",{0,0,100,100}},{"clip",{0,0,100,100}},{"visible",true},{"enabled",true},{"resolvedText","A"},{"fontSize",20},{"align","left"},{"wrap",false},{"color","#ffffffff"}};
    Json projection={{"screenId","s"},{"modal",false},{"width",100},{"height",100},{"scale",1},{"nodes",Json::array({n})}};
    auto plan=prepare(projection,Json::array(),100,100);std::vector<PixelBuffer> pixels;
    for(const auto &t:plan.texts)pixels.push_back(pad(t.key,t.contentWidth,t.contentHeight,std::vector<uint8_t>(size_t(t.contentWidth)*t.contentHeight*4,128)));
    {auto admission=ledger.acquireCPU(owner,error);VRGameUIRenderResources r(plan,std::vector<PixelBuffer>(pixels),std::move(admission));
        check(r.plan->textureBytes==plan.textureBytes&&r.pixels.size()==1,"validated immutable resources retained");
        check(ledger.snapshot().cpuBusy,"prepared result keeps CPU admission");
        check(!ledger.acquireCPU({6,1},error),"second preparation blocked until result consumption");
        check(r.owner().generation==7,"generation follows prepared result");}
    check(!ledger.snapshot().cpuBusy,"discarded result releases CPU admission");
    rejects([&]{VRGameUIRenderResources r(plan,std::vector<PixelBuffer>(pixels),{});},"unadmitted preparation cannot enter upload");
    auto malformed=pixels;malformed[0].rgba[0]=0;
    rejects([&]{VRGameUIRenderResources r(plan,std::vector<PixelBuffer>(malformed),ledger.acquireCPU(owner,error));},"invalid text coverage rejected before GPU");
    check(!ledger.snapshot().cpuBusy,"validation exception returns CPU admission");
    auto invalid=plan;invalid.textureBytes++;
    rejects([&]{VRGameUIRenderResources r(invalid,std::vector<PixelBuffer>(pixels),ledger.acquireCPU(owner,error));},"incorrect texture budget rejected");
    check(!ledger.snapshot().cpuBusy,"budget rejection returns admission");
    auto held=ledger.acquireCPU(owner,error);auto badPixels=malformed;
    rejects([&]{VRGameUIRenderResources r(plan,std::move(badPixels),std::move(held));},"validation failure with caller-held admission");
    check(bool(held)&&ledger.snapshot().cpuBusy,"failed constructor leaves admission with caller until its buffers are discarded");
    badPixels.clear();held.release();check(!ledger.snapshot().cpuBusy,"caller clears failed pixels before releasing admission");
    std::cout<<"PASS "<<checks<<" Mac render resource CPU assertions (no device/view)\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL after "<<checks<<": "<<e.what()<<"\n";return 1;}}}
