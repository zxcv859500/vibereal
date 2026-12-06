#include "../native/desktop/shared/game_ui_smoke.hpp"
#include <cstdio>
#include <limits>
#include <stdexcept>
using namespace gameuismoke;
using namespace gameuipaint;
static unsigned checks=0;
static void check(bool value,const char *message){++checks;if(!value)throw std::runtime_error(message);}
static Draw quad(double left,double top,double right,double bottom,std::array<float,4> c={1,0,1,1}) {
    const auto v=[&](double x,double y){return Vertex{float(x*2-1),float(1-y*2),0,0,c[0],c[1],c[2],c[3]};};
    auto a=v(left,top),b=v(right,top),d=v(right,bottom),e=v(left,bottom);return {"",{a,b,d,a,d,e}};
}
static Plan plan(){Plan p;p.pixelWidth=200;p.pixelHeight=100;p.draws={quad(0,0,1,1)};return p;}
static Json projection(const char *id,const char *color) {
    return {{"screenId",id},{"modal",false},{"width",200},{"height",100},{"scale",1},{"nodes",Json::array({
        {{"id","root"},{"name","root"},{"type","container"},{"parent",""},{"rect",{0,0,200,100}},{"clip",{0,0,200,100}},
         {"visible",true},{"enabled",true},{"hitTest","none"},{"layout","canvas"},{"gap",0},{"padding",{0,0,0,0}},{"background",color}}
    })}};
}
int main(){try {
    auto p=plan();auto sample=select(p);check(bool(sample),"opaque authored solid has a safe sample");
    check(sample->x==100&&sample->y==50&&sample->rgba==std::array<uint8_t,4>{255,0,255,255},"top-left drawable coordinates and UNORM colour");
    check(matches(*sample,{255,0,255,255}),"exact GPU byte match");check(matches(*sample,{253,2,253,253}),"small byte quantization tolerance");
    check(!matches(*sample,{252,0,255,255}),"wrong RGB does not pass");check(!matches(*sample,{255,0,255,252}),"wrong alpha does not pass");
    p.draws.clear();check(!select(p),"empty UI has no proof");p=plan();p.pixelWidth=0;check(!select(p),"zero drawable has no proof");
    p=plan();p.pixelHeight=16385;check(!select(p),"out of contract dimensions rejected");
    p=plan();p.draws[0].texture="image";check(!select(p),"textured quad is not a solid proof");
    p=plan();p.draws[0]=quad(0,0,1,1,{.5,0,.5,.5});check(!select(p),"translucent colour depends on the world and is ineligible");
    p=plan();p.draws[0].vertices[2].r=.8;check(!select(p),"interpolated colour cannot supply constant proof");
    p=plan();for(auto &v:p.draws[0].vertices)v.r=std::numeric_limits<float>::quiet_NaN();check(!select(p),"nonfinite colour rejected");
    p=plan();p.draws[0].vertices[1].x=std::numeric_limits<float>::quiet_NaN();check(!select(p),"nonfinite geometry rejected");
    p=plan();p.draws[0].vertices[1].y=.5;check(!select(p),"nonrectangular triangle cannot be sampled as a quad");
    p=plan();p.draws[0]=quad(0,0,.01,.01);check(!select(p),"edge-only thin quad has no safe interior");
    p=plan();p.draws[0]=quad(.2,.3,.8,.7);sample=select(p);check(sample&&sample->x>=41&&sample->x<159&&sample->y>=31&&sample->y<69,"cropped plan geometry determines sample interior");
    p=plan();auto text=quad(0,0,1,1);text.texture="text";p.draws.push_back(text);check(!select(p),"later texture conservatively obscures opaque background");
    p=plan();text=quad(.4,.4,.6,.6);text.texture="text";p.draws.push_back(text);sample=select(p);check(sample&&!(sample->x>=79&&sample->x<=121&&sample->y>=39&&sample->y<=61),"search avoids later text coverage");
    p=plan();p.draws.push_back(quad(.2,.2,.8,.8,{0,1,0,1}));sample=select(p);check(sample&&sample->rgba==std::array<uint8_t,4>{0,255,0,255},"reverse paint order chooses actual top solid");
    p=plan();p.draws.resize(8193,p.draws[0]);check(!select(p),"draw budget remains bounded");
    auto actual=prepareScreens(Json::array({projection("hud","#204080ff")}),Json::array(),400,200);sample=select(actual);
    check(sample&&sample->rgba==std::array<uint8_t,4>{32,64,128,255},"actual shared painter yields canonical expected colour");
    check(sample&&sample->x==200&&sample->y==100,"actual painter applies physical viewport exactly once");
    actual=prepareScreens(Json::array({projection("under","#204080ff"),projection("over","#ff00ffff")}),Json::array(),200,100);sample=select(actual);
    check(sample&&sample->rgba==std::array<uint8_t,4>{255,0,255,255},"actual multi-screen painter preserves top screen");
    actual=prepareScreens(Json::array({projection("hud","#20408000")}),Json::array(),200,100);check(!select(actual),"real fully transparent UI cannot claim GPU evidence");

    gameuiruntime::Identity token{"visit",2,3,4};Evidence first(token);check(first.result()==Result::Pending,"new pair is not ready");
    first.readback(token,true);check(first.result()==Result::Pending,"GPU readback alone cannot pass");first.presented(token);check(first.result()==Result::Passed,"matching displayed pair plus real readback passes");
    Evidence reversed(token);reversed.presented(token);check(reversed.result()==Result::Pending,"presentation alone cannot pass");reversed.readback(token,true);check(reversed.result()==Result::Passed,"reverse callback order has identical outcome");
    for(unsigned field=0;field<4;++field){auto wrong=token;if(field==0)wrong.epoch="old";if(field==1)++wrong.resource;if(field==2)++wrong.frame;if(field==3)++wrong.viewport;
        Evidence e(token);e.readback(wrong,true);e.presented(token);check(e.result()==Result::Pending,"wrong visit/resource/frame/viewport readback ignored");
        Evidence shown(token);shown.readback(token,true);shown.presented(wrong);check(shown.result()==Result::Pending,"wrong displayed identity cannot complete this readback");}
    Evidence missing(token);missing.readback(token,false);missing.presented(token);check(missing.result()==Result::Failed,"missing target/readback failure cannot be success");
    missing.readback(token,true);check(missing.result()==Result::Failed,"a duplicate callback cannot erase failure");
    Evidence closed(token);closed.readback(token,true);closed.cancel();closed.presented(token);check(closed.result()==Result::Failed,"close/resize cancellation cannot be resurrected");
    std::printf("PASS %u UI smoke CPU checks (no GPU or presentation executed)\n",checks);return 0;
}catch(const std::exception &e){std::fprintf(stderr,"FAIL %s\n",e.what());return 2;}}
