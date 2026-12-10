#include "game_ui_runtime.hpp"
#include "runtime_catalog.hpp"
#include <algorithm>
#include <cmath>
#include <set>
#include <limits>
#include <atomic>

namespace gameuiruntime {
namespace {
using namespace runtimecatalog;
constexpr uint64_t MaxSequence=9007199254740990ULL;
bool choice(const std::string &s,std::initializer_list<const char*> values){for(auto v:values)if(s==v)return true;return false;}
std::string text(const Json &j,size_t max,bool nonempty=false){require(j.is_string(),"UI string required");auto s=j.get<std::string>();require(s.size()<=max&&(!nonempty||!s.empty()),"UI string length");return s;}
void scalarLimit(const std::string &s,size_t max){size_t n=0;for(unsigned char c:s)if((c&0xc0)!=0x80)++n;require(n<=max,"UI Unicode scalar length");}
void color(const Json &j){auto s=text(j,9);require(s.size()==9&&s[0]=='#',"UI color format");for(size_t i=1;i<s.size();++i)require((s[i]>='0'&&s[i]<='9')||(s[i]>='a'&&s[i]<='f')||(s[i]>='A'&&s[i]<='F'),"UI color digit");}
uint64_t sequence(const Json &j,uint64_t min=1){return integer(j,min,MaxSequence);}
void dimensions(uint32_t w,uint32_t h){require(w>0&&w<=16384&&h>0&&h<=16384,"UI drawable size outside range");}
bool validPhase(const std::string &s){return choice(s,{"title","playing","paused"});}
void transition(const Json &v){
    if(v.is_null())return;
    fields(v,{"intent","seq","portal"},{"intent","seq"});sequence(v.at("seq"));
    const auto name=text(v.at("intent"),32);require(choice(name,{"newGame","restart","returnToTitle","portal"}),"UI transition intent");
    require(v.contains("portal")== (name=="portal"),"UI transition portal union");
    if(name=="portal"){
        const auto &p=v.at("portal");fields(p,{"levelId","actorId"},{"levelId"});id(p.at("levelId"));if(p.contains("actorId"))id(p.at("actorId"));
    }
}
void rect(const Json &j){auto a=vector<4>(j,1e12);require(a[2]>=0&&a[3]>=0,"UI rectangle size");}
bool contains(const Json &r,double x,double y){return x>=r[0].get<double>()&&y>=r[1].get<double>()&&x<r[0].get<double>()+r[2].get<double>()&&y<r[1].get<double>()+r[3].get<double>();}
struct Hit {std::string screen,node;bool active=false;};
Hit hit(const Json &projections,double x,double y){
    if(!std::isfinite(x)||!std::isfinite(y))return {};
    for(auto screen=projections.rbegin();screen!=projections.rend();++screen){
        if(x<0||y<0||x>=screen->at("width").get<double>()||y>=screen->at("height").get<double>())continue;
        const auto &nodes=screen->at("nodes");for(auto n=nodes.rbegin();n!=nodes.rend();++n){
            if(!n->at("visible").get<bool>()||n->at("hitTest")!="auto")continue;
            if(contains(n->at("rect"),x,y)&&contains(n->at("clip"),x,y))return {screen->at("screenId"),n->at("id"),n->at("type")=="button"&&n->at("enabled").get<bool>()};
        }
        if(screen->at("modal").get<bool>())return {screen->at("screenId"),{},false};
    }return {};
}
void projections(const Json &values,const Viewport &v,const Catalog &catalog){
    array(values,16);size_t total=0;std::set<std::string> screens;
    const double expectedScale=std::min(double(v.width)/catalog.referenceSize[0],double(v.height)/catalog.referenceSize[1]);
    for(const auto &p:values){
        fields(p,{"screenId","modal","width","height","scale","nodes"},{"screenId","modal","width","height","scale","nodes"});
        require(screens.insert(id(p.at("screenId"))).second,"Duplicate UI screen");boolean(p.at("modal"));
        require(number(p.at("width"),16384)==v.width&&number(p.at("height"),16384)==v.height&&number(p.at("scale"),16384)==expectedScale,"UI projection viewport mismatch");
        const auto &nodes=p.at("nodes");array(nodes,256);require(!nodes.empty()&&nodes.size()<=512-total,"UI projection aggregate node limit");total+=nodes.size();std::set<std::string> ids;
        for(const auto &n:nodes){
            fields(n,{"id","name","type","parent","rect","visible","enabled","hitTest","bindings","clip","layout","gap","padding","background","text","fontSize","color","align","wrap","resolvedText","imageId","fit","tint","imageSrc","imageDest"},
                {"id","name","type","parent","rect","visible","enabled","hitTest","clip"});
            require(ids.insert(id(n.at("id"))).second,"Duplicate UI node");scalarLimit(text(n.at("name"),320,true),80);auto parent=text(n.at("parent"),64);if(!parent.empty())id(n.at("parent"));
            auto type=text(n.at("type"),16);require(choice(type,{"container","text","button","image"}),"UI node type");
            rect(n.at("rect"));rect(n.at("clip"));boolean(n.at("visible"));boolean(n.at("enabled"));require(choice(text(n.at("hitTest"),8),{"auto","none"}),"UI hit policy");
            std::set<std::string> allowed={"id","name","type","parent","rect","visible","enabled","hitTest","bindings","clip"};
            if(type=="container"){
                for(auto k:{"layout","gap","padding","background"})allowed.insert(k);
                require(choice(text(n.at("layout"),8),{"canvas","row","column"}),"UI container layout");require(number(n.at("gap"),1024)>=0,"UI layout gap");auto pad=vector<4>(n.at("padding"),1024);for(auto x:pad)require(x>=0,"UI layout padding");color(n.at("background"));
            }
            if(type=="text"||type=="button"){
                for(auto k:{"text","fontSize","color","align","wrap","resolvedText"})allowed.insert(k);
                scalarLimit(text(n.at("text"),4096),1024);scalarLimit(text(n.at("resolvedText"),4096),1024);integer(n.at("fontSize"),8,96);color(n.at("color"));require(choice(text(n.at("align"),8),{"left","center","right"}),"UI text alignment");boolean(n.at("wrap"));
                if(type=="button"){allowed.insert("background");color(n.at("background"));}
            }
            if(type=="image"){
                for(auto k:{"imageId","fit","tint","imageSrc","imageDest"})allowed.insert(k);
                id(n.at("imageId"));require(choice(text(n.at("fit"),8),{"contain","cover","stretch"}),"UI image fit");color(n.at("tint"));rect(n.at("imageSrc"));rect(n.at("imageDest"));
            }
            for(auto i=n.begin();i!=n.end();++i)require(allowed.count(i.key()),"UI node subtype field");
            if(n.contains("bindings")){
                const auto &bindings=n.at("bindings");require(bindings.is_object(),"UI binding object");
                for(auto b=bindings.begin();b!=bindings.end();++b){require(b.key()=="visible"||b.key()=="enabled"||((type=="text"||type=="button")&&b.key()=="text"),"UI binding slot");fields(b.value(),{"variable","type","fallback"},{"variable","type","fallback"});auto variable=text(b->at("variable"),70);auto colon=variable.find(':');require(colon!=std::string::npos&&(variable.substr(0,colon)=="game"||variable.substr(0,colon)=="level"),"UI binding scope");id(Json(variable.substr(colon+1)));auto valueType=text(b->at("type"),12);require(choice(valueType,{"boolean","number","string","stringList"})&&(b.key()=="text"||valueType=="boolean"),"UI binding type");if(valueType=="boolean")boolean(b->at("fallback"));else if(valueType=="number")number(b->at("fallback"),std::numeric_limits<double>::max());else if(valueType=="stringList"){const auto &list=b->at("fallback");array(list,8);std::string joined;bool first=true;for(const auto &entry:list){auto line=text(entry,480);scalarLimit(line,120);if(!first)joined+='\n';first=false;joined+=line;}scalarLimit(joined,1024);}else scalarLimit(text(b->at("fallback"),640),160);}
            }
            // Image reference/source geometry and resource expansion are checked
            // by prepareScreens on the admitted worker before GPU display.
        }
    }
}
Json receipt(const Json &j){
    fields(j,{"seq","visitEpoch","status","phase","reason","message","transition"},{"seq","visitEpoch","status","phase"});sequence(j.at("seq"));id(j.at("visitEpoch"));require(validPhase(text(j.at("phase"),16)),"UI ACK phase");
    const auto status=text(j.at("status"),16);require(choice(status,{"applied","rejected","failed","transition"}),"UI ACK status");
    require(j.contains("reason")==(status=="rejected")&&j.contains("message")==(status=="failed")&&j.contains("transition")==(status=="transition"),"UI ACK union");
    if(status=="rejected")require(choice(text(j.at("reason"),40),{"staleVisit","failedVisit","transitionPending","staleDisplay","notAnActiveButton","noAction","notPlaying","notPaused","notTitle","alreadyTitle"}),"UI ACK rejection reason");
    if(status=="failed")scalarLimit(text(j.at("message"),4096,true),1024);
    if(status=="transition"){transition(j.at("transition"));require(!j.at("transition").is_null()&&j.at("transition").at("seq")==j.at("seq"),"UI ACK transition sequence");}
    return j;
}
}
Catalog parseCatalog(const Json &j){
    fields(j,{"version","images","referenceSize"},{"version","images","referenceSize"});require(integer(j.at("version"),1,1)==1,"UI catalog version");
    Catalog c;const auto &size=j.at("referenceSize");require(size.is_array()&&size.size()==2,"UI reference dimensions");for(size_t i=0;i<2;++i){c.referenceSize[i]=number(size[i],4096);require(c.referenceSize[i]>=1&&std::floor(c.referenceSize[i])==c.referenceSize[i],"UI reference size");}
    const auto &images=j.at("images");array(images,64);std::set<std::string> ids;uint64_t encoded=0;
    for(const auto &im:images){fields(im,{"id","name","png"},{"id","name","png"});require(ids.insert(id(im.at("id"))).second,"Duplicate UI image");scalarLimit(text(im.at("name"),320,true),80);auto png=text(im.at("png"),5592408,true);require(png.size()%4==0,"UI PNG base64 length");encoded+=png.size();require(encoded<=5592576,"UI PNG aggregate encoded budget");}
    require(j.dump().size()<=6u*1024u*1024u,"UI catalog budget");c.images=images;
    // Existing paint parser checks canonical base64, PNG header/dimensions,
    // decoded PNG aggregate4MiB and image pixels32MiB without inflating PNG.
    Json probe={{"screenId","catalog"},{"modal",false},{"width",1},{"height",1},{"scale",1},{"nodes",Json::array({{{"id","root"},{"type","container"},{"visible",false},{"enabled",false},{"rect",{0,0,1,1}},{"clip",{0,0,1,1}},{"background","#00000000"}}})}};
    (void)gameuipaint::prepare(probe,c.images,1,1);return c;
}
Controller::Controller(){static std::atomic<uint64_t> owner{1};owner_=owner.fetch_add(1);}
Json stripWorld(const Json &flat){require(flat.is_object()&&flat.dump().size()<=1024u*1024u+4096,"UI combined frame budget");Json world=flat;world.erase("ui");require(world.dump().size()<=512u*1024u,"World frame budget");return world;}
void Controller::prepare(std::string epoch,uint64_t resource,Catalog c,uint32_t w,uint32_t h){dimensions(w,h);id(Json(epoch));sequence(Json(resource));stop();epoch_=std::move(epoch);resource_=resource;catalog_=std::move(c);viewport_={w,h,1};initialViewport_=viewport_;enabled_=true;}
Json Controller::viewportACK()const{require(enabled_&&viewport_.width&&viewport_.height,"UI viewport unavailable");return {{"width",viewport_.width},{"height",viewport_.height},{"revision",viewport_.revision}};}
Json Controller::initialViewportACK()const{require(enabled_,"UI initial viewport unavailable");return {{"width",initialViewport_.width},{"height",initialViewport_.height},{"revision",initialViewport_.revision}};}
std::optional<Json> Controller::resize(uint32_t w,uint32_t h){
    if(!enabled_)return {};if(w==viewport_.width&&h==viewport_.height)return {};
    block();if(!w||!h){viewport_.width=w;viewport_.height=h;return {};}
    dimensions(w,h);require(viewport_.revision<MaxSequence,"UI viewport sequence exhausted");viewport_={w,h,viewport_.revision+1};
    return Json{{"type","runtimeUIViewport"},{"visitEpoch",epoch_},{"resourceRevision",resource_},{"viewportRevision",viewport_.revision},{"width",w},{"height",h}};
}
FramePtr Controller::offer(const Json &flat){
    require(enabled_,"UI visit is unavailable");auto world=stripWorld(flat);require(flat.contains("ui"),"UI-enabled frame is missing UI");const auto &ui=flat.at("ui");
    fields(ui,{"version","visitEpoch","resourceRevision","frame","viewportRevision","phase","processedSeq","transition","failure","blocksGameplay","projections"},{"version","visitEpoch","resourceRevision","frame","viewportRevision","phase","processedSeq","transition","failure","blocksGameplay","projections"});
    require(ui.dump().size()<=512u*1024u,"UI frame budget");integer(ui.at("version"),1,1);auto epoch=id(ui.at("visitEpoch"));auto resource=sequence(ui.at("resourceRevision"));
    require(flat.at("visitEpoch")==ui.at("visitEpoch")&&flat.at("resourceRevision")==ui.at("resourceRevision"),"World/UI identity mismatch");
    auto f=sequence(ui.at("frame")),v=sequence(ui.at("viewportRevision"));if(epoch!=epoch_||resource!=resource_||v!=viewport_.revision||!viewport_.width||!viewport_.height)return {};
    require(f>seen_,"UI frame sequence regression");auto name=text(ui.at("phase"),16);require(validPhase(name),"UI phase");auto processed=sequence(ui.at("processedSeq"),0);require(processed>=processed_&&processed<=nextSeq_,"UI processed sequence regressed or was never sent");transition(ui.at("transition"));if(!ui.at("failure").is_null())text(ui.at("failure"),4096,true);boolean(ui.at("blocksGameplay"));
    projections(ui.at("projections"),viewport_,catalog_);bool modal=false;for(const auto &p:ui.at("projections"))modal=modal||p.at("modal").get<bool>();
    require(ui.at("blocksGameplay").get<bool>()==(name!="playing"||!ui.at("transition").is_null()||!ui.at("failure").is_null()||modal),"UI gameplay block mismatch");
    auto result=std::shared_ptr<Frame>(new Frame);result->owner=owner_;result->generation=generation_;result->identity={epoch,resource,f,v};result->phase=name;result->blocksGameplay=ui.at("blocksGameplay");result->ui=ui;result->projections=ui.at("projections");result->world=std::move(world);seen_=f;processed_=processed;return result;
}
void Controller::display(FramePtr frame){
    require(enabled_&&frame&&frame->owner==owner_&&frame->generation==generation_&&frame->identity.epoch==epoch_&&frame->identity.resource==resource_&&frame->identity.viewport==viewport_.revision&&viewport_.width&&viewport_.height,"Stale UI display completion");
    require(!displayed_||frame->identity.frame>=displayed_->identity.frame,"UI displayed frame regression");
    if(displayed_&&displayed_->phase!=frame->phase)cancelPointer();
    const bool caughtUp=frame->ui.at("processedSeq").get<uint64_t>()>=acked_;
    if(caughtUp)phase_=frame->phase;
    displayed_=std::move(frame);ready_=caughtUp;
}
void Controller::cancelPointer()noexcept{press_.reset();}
void Controller::block()noexcept{ready_=false;cancelPointer();}
void Controller::stop()noexcept{block();++generation_;enabled_=terminal_=false;displayed_.reset();outstanding_.clear();lastAck_=nullptr;epoch_.clear();phase_.clear();resource_=seen_=processed_=nextSeq_=acked_=0;viewport_={};initialViewport_={};catalog_.images.clear();catalog_.referenceSize={1280,720};}
bool Controller::pointerDown(double x,double y){cancelPointer();if(!ready()||!displayed_)return false;auto h=hit(displayed_->projections,x,y);if(!h.active)return false;press_=Press{displayed_,h.screen,h.node,x,y};return true;}
std::optional<Json> Controller::command(Json body,FramePtr frame){
    if(!ready()||!frame)return {};
    require(outstanding_.size()<64,"UI reliable command queue overflow (64 pending); stop this visit");
    require(nextSeq_<MaxSequence,"UI command sequence exhausted");body["seq"]=nextSeq_+1;body["visitEpoch"]=epoch_;body["resourceRevision"]=resource_;body["frame"]=frame->identity.frame;body["viewportRevision"]=frame->identity.viewport;
    outstanding_.push_back(body);++nextSeq_;return Json{{"type","runtimeUICommand"},{"command",std::move(body)}};
}
std::optional<Json> Controller::pointerUp(double x,double y){auto press=std::move(press_);press_.reset();if(!press||!ready()||!displayed_||press->frame->phase!=displayed_->phase)return {};auto before=hit(press->frame->projections,x,y),now=hit(displayed_->projections,x,y);if(!before.active||!now.active||before.screen!=press->screen||now.screen!=press->screen||before.node!=press->node||now.node!=press->node)return {};return command({{"kind","activate"},{"screenId",press->screen},{"nodeId",press->node},{"x",x},{"y",y}},press->frame);}
std::optional<Json> Controller::intent(const std::string &name){require(choice(name,{"newGame","pause","resume","restart","returnToTitle"}),"UI intent");return command({{"kind","intent"},{"intent",name}},displayed_);}
bool Controller::ack(const Json &packet){
    fields(packet,{"type","visitEpoch","resourceRevision","ack"},{"type","visitEpoch","resourceRevision","ack"});require(packet.at("type")=="runtimeUIAck"&&packet.dump().size()<=8192,"UI ACK envelope");auto epoch=id(packet.at("visitEpoch"));auto resource=sequence(packet.at("resourceRevision"));auto a=receipt(packet.at("ack"));require(a.at("visitEpoch")==epoch,"UI ACK identity mismatch");if(!enabled_||epoch!=epoch_||resource!=resource_)return false;
    auto seq=sequence(a.at("seq"));if(seq==acked_){require(a==lastAck_,"Changed duplicate UI ACK");return false;}
    require(!outstanding_.empty()&&seq==outstanding_.front().at("seq").get<uint64_t>()&&seq==acked_+1,"UI ACK sequence gap or unsent command");outstanding_.pop_front();acked_=seq;lastAck_=a;
    auto next=text(a.at("phase"),16);if(next!=phase_)block();phase_=next;
    if(a.at("status")=="failed"||a.at("status")=="transition"){terminal_=true;block();}
    return true;
}
}
