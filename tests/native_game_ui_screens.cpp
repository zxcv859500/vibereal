#include "../native/desktop/shared/game_ui_paint.hpp"
#include <functional>
#include <iostream>
#include <stdexcept>
using namespace gameuipaint;
unsigned checks=0;
void check(bool value,const char *message){++checks;if(!value)throw std::runtime_error(message);}
void rejects(const std::function<void()> &fn,const char *message){bool rejected=false;try{fn();}catch(const std::exception&){rejected=true;}check(rejected,message);}
Json node(const std::string &id="node",const std::string &type="text") {
    Json n={{"id",id},{"type",type},{"rect",{0,0,10,10}},{"clip",{0,0,100,100}},
        {"visible",true},{"enabled",true}};
    if(type=="text"||type=="button")n.update({{"resolvedText","한글"},{"fontSize",20},{"align","left"},{"wrap",true},{"color","#FFFFFFFF"}});
    if(type=="button"||type=="container")n["background"]="#80402080";
    if(type=="image")n.update({{"imageId","shared"},{"imageSrc",{0,0,1,1}},{"imageDest",{0,0,10,10}},{"tint","#FFFFFFFF"}});
    return n;
}
Json screen(const std::string &id,Json nodes){return {{"screenId",id},{"modal",false},{"width",100},{"height",100},{"scale",1},{"nodes",std::move(nodes)}};}
std::vector<PixelBuffer> pixels(const Plan &p){std::vector<PixelBuffer> out;for(const auto &j:p.images)out.push_back(pad(j.key,j.contentWidth,j.contentHeight,std::vector<uint8_t>(size_t(j.contentWidth)*j.contentHeight*4,128)));for(const auto &j:p.texts)out.push_back(pad(j.key,j.contentWidth,j.contentHeight,std::vector<uint8_t>(size_t(j.contentWidth)*j.contentHeight*4,128)));return out;}
int main(){try{
    Json library=Json::array({{{"id","shared"},{"png","iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+j5mQAAAAASUVORK5CYII="}}});
    Json a=screen("hud",{node(),node("picture","image")}),b=screen("overlay",{node(),node("picture","image")});
    Json inputs=Json::array({a,b});const auto before=inputs.dump(),imagesBefore=library.dump();
    const auto old=prepare(a,library,100,100),one=prepareScreens(Json::array({a}),library,100,100);
    check(old.texts[0].key=="text:node:0","legacy key remains unchanged");
    check(one.texts[0].key=="text:hud:node:0","runtime key includes screen identity");
    check(old.textureBytes==one.textureBytes&&old.draws.size()==one.draws.size(),"single screen retains byte and draw accounting");
    check(old.draws[0].vertices[0].x==one.draws[0].vertices[0].x&&old.texts[0].fontSize==one.texts[0].fontSize,"single screen geometry/font remains unchanged");
    auto combined=prepareScreens(inputs,library,100,100);
    check(combined.images.size()==1&&combined.texts.size()==2,"shared image dedupe and per-screen text");
    check(combined.textureBytes==old.textureBytes*2-4,"shared image bytes counted once");
    check(combined.draws.size()==4&&combined.draws[0].texture=="text:hud:node:0"&&combined.draws[1].texture=="image:shared"&&combined.draws[2].texture=="text:overlay:node:0"&&combined.draws[3].texture=="image:shared","input screen stacking and per-screen draw order");
    validate(combined,pixels(combined));check(true,"combined plan validates through production validator");
    check(inputs.dump()==before&&library.dump()==imagesBefore,"successful composition preserves inputs");
    auto longNode=node(std::string(64,'N'));auto longScreen=screen(std::string(64,'S'),{longNode});
    auto longPlan=prepareScreens(Json::array({longScreen}),Json::array(),100,100);validate(longPlan,pixels(longPlan));check(longPlan.texts[0].key.size()>128,"both maximum length IDs survive validation");
    auto empty=prepareScreens(Json::array(),library,320,180);validate(empty,{});check(empty.draws.empty()&&empty.images.empty()&&empty.textureBytes==0&&empty.width==320&&empty.height==180&&empty.density==1,"empty UI produces valid pixel-sized plan");
    rejects([&]{prepareScreens(Json::array(),Json::object(),320,180);},"empty UI still validates library");
    rejects([&]{prepareScreens(Json::array(),library,0,180);},"empty UI still validates pixel size");
    rejects([&]{prepareScreens(Json::array({a,a}),library,100,100);},"duplicate screen IDs reject");
    auto changed=b;changed["width"]=101;rejects([&]{prepareScreens(Json::array({a,changed}),library,100,100);},"different viewport width rejects");
    changed=b;changed["height"]=101;rejects([&]{prepareScreens(Json::array({a,changed}),library,100,100);},"different viewport height rejects");
    changed=b;changed["scale"]=2;rejects([&]{prepareScreens(Json::array({a,changed}),library,100,100);},"different scale rejects");
    changed=b;changed["role"]="overlay";rejects([&]{prepareScreens(Json::array({a,changed}),library,100,100);},"unchanged six-field projection shape enforced");
    changed=b;changed["nodes"][0]["id"]="bad:id";rejects([&]{prepareScreens(Json::array({a,changed}),library,100,100);},"namespace delimiter cannot enter IDs");
    auto many=Json::array();for(unsigned i=0;i<17;++i)many.push_back(screen("s"+std::to_string(i),{node()}));
    rejects([&]{prepareScreens(many,Json::array(),100,100);},"screen count capped at sixteen");
    auto largeNodes=Json::array();for(unsigned i=0;i<4;++i){auto n=node("n"+std::to_string(i));n["rect"]={0,0,128,128};n["clip"]={0,0,128,128};largeNodes.push_back(n);}
    auto largeA=screen("a",largeNodes),largeB=screen("b",largeNodes),largeC=screen("c",largeNodes);
    for(auto *s:{&largeA,&largeB,&largeC}){(*s)["width"]=128;(*s)["height"]=128;}
    auto exact=prepareScreens(Json::array({largeA,largeB}),Json::array(),1024,1024);
    check(exact.textureBytes==MaxResidentBytes,"two screens jointly reach exact GPU budget");
    rejects([&]{prepareScreens(Json::array({largeA,largeB,largeC}),Json::array(),1024,1024);},"combined GPU budget rejects individually valid screens");
    auto buttons=Json::array();for(unsigned i=0;i<256;++i){auto n=node("n"+std::to_string(i),"button");n["rect"]={0,0,1,1};buttons.push_back(n);}
    many=Json::array({screen("s0",buttons),screen("s1",buttons)});
    exact=prepareScreens(many,Json::array(),100,100);check(exact.draws.size()==1024&&exact.texts.size()==512,"aggregate exact 512 node cap accepted");
    many.push_back(screen("s2",{node()}));
    rejects([&]{prepareScreens(many,Json::array(),100,100);},"aggregate node cap rejects individually valid screens");
    check(inputs.dump()==before&&library.dump()==imagesBefore,"failed candidates preserve caller inputs");
    std::cout<<"PASS "<<checks<<" native multi-screen paint checks\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL after "<<checks<<": "<<e.what()<<'\n';return 1;}}
