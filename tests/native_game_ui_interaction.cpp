#include "../native/desktop/shared/game_ui_interaction.hpp"
#include <algorithm>
#include <fstream>
#include <iostream>
#include <limits>
#include <stdexcept>
using namespace gameuiedit;
unsigned checks=0;Json output=Json::array();
void check(bool x,const char *message){++checks;if(!x)throw std::runtime_error(message);}
const Json &node(const Json &screen,const std::string &id="target"){for(const auto &n:screen.at("nodes"))if(n.at("id")==id)return n;throw std::runtime_error("missing node");}
std::array<double,4> physical(const Json &f,const std::string &id="target") {auto p=node(Json{{"nodes",f.at("projection").at("nodes")}},id).at("rect");double d=std::min(1000.0/f.at("width").get<double>(),600.0/f.at("height").get<double>());return {(1000-f.at("width").get<double>()*d)/2+p[0].get<double>()*d,(600-f.at("height").get<double>()*d)/2+p[1].get<double>()*d,p[2].get<double>()*d,p[3].get<double>()*d};}
Interaction setup(const Json &f,std::string selected="target",double handleScale=1){Interaction i;i.install(f.at("screen"),f.at("projection"),{1000,600,handleScale},selected);return i;}
double factor(const Json &f){return f.at("projection").at("scale").get<double>()*std::min(1000.0/f.at("width").get<double>(),600.0/f.at("height").get<double>());}
void candidate(const Json &f,const Json &screen,const std::string &name,double dl,double dt,double dw,double dh){auto r=node(Json{{"nodes",f.at("projection").at("nodes")}}).at("rect");double s=f.at("projection").at("scale");output.push_back({{"fixture",f.at("name")},{"name",name},{"screen",screen},{"expected",Json::array({r[0].get<double>()+dl*s,r[1].get<double>()+dt*s,r[2].get<double>()+dw*s,r[3].get<double>()+dh*s})}});}
int main(int argc,char **argv){try{
 std::ifstream file(argv[1]);Json fixtures;file>>fixtures;const auto &f=fixtures[0];auto r=physical(f);double x=r[0]+r[2]/2,y=r[1]+r[3]/2;
 auto i=setup(f,"root");check(i.begin(x,y)&&i.selected()=="target"&&i.operation()==Operation::Move,"disabled decorative text picked independently of game hitTest");check(i.snapshot()==f.at("screen"),"picking preserves complete draft");
 i.move(x+3,y);check(!i.moved(),"exact 3 DIP is selection only");check(i.finish(x+3,y).is_null(),"threshold click does not edit");
 i=setup(f);check(!i.begin(1,1)&&i.selected()=="target","letterbox outside preserves selection");check(!i.begin(5,55)&&i.selected()=="root","root selectable but immutable");
 for(size_t index=0;index<2;++index){const auto &c=fixtures[index];auto b=physical(c);auto edit=setup(c);double cx=b[0]+b[2]/2,cy=b[1]+b[3]/2,s=factor(c);check(edit.begin(cx,cy),"begin move");edit.move(cx+13.25*s,cy-4.5*s);check(edit.snapshot()==c.at("screen"),"drag ghost never mutates snapshot");auto result=edit.finish(cx+13.25*s,cy-4.5*s);check(!result.is_null(),"move candidate");check(node(result).at("text")==node(c.at("screen")).at("text"),"NUL and Unicode retained");candidate(c,result,"move",13.25,-4.5,0,0);}
 struct Case{Operation op;double hx,hy,dl,dt,dw,dh;};
 for(auto c:std::vector<Case>{{Operation::NW,0,0,10,8,-10,-8},{Operation::N,.5,0,0,8,0,-8},{Operation::NE,1,0,0,8,10,-8},{Operation::E,1,.5,0,0,10,0},{Operation::SE,1,1,0,0,10,8},{Operation::S,.5,1,0,0,0,8},{Operation::SW,0,1,10,0,-10,8},{Operation::W,0,.5,10,0,-10,0}}){
  i=setup(f);double a=r[0]+r[2]*c.hx,b=r[1]+r[3]*c.hy,s=factor(f);check(i.begin(a,b)&&i.operation()==c.op,"resize handle selected");auto result=i.finish(a+10*s,b+8*s);check(!result.is_null(),"resize produces candidate");check(node(result).at("rect").at("anchor")==node(f.at("screen")).at("rect").at("anchor")&&node(result).at("rect").at("pivot")==node(f.at("screen")).at("rect").at("pivot"),"anchor/pivot preserved");candidate(f,result,"resize",c.dl,c.dt,c.dw,c.dh);
 }
 i=setup(f);i.begin(x,y);i.move(x+20,y);i.move(std::numeric_limits<double>::infinity(),y);check(!i.valid()&&i.finish(std::numeric_limits<double>::infinity(),y).is_null(),"invalid final pointer never applies last valid candidate");
 i=setup(f);i.begin(x,y);i.move(x+1e9,y);check(!i.valid(),"position limit explicit error");auto result=i.finish(x+20,y);check(i.valid()&&!result.is_null(),"invalid then valid pointer recovers");
 i=setup(f);i.begin(r[0],r[1]);check(i.finish(r[0]+r[2]+20,r[1]+20).is_null()&&!i.valid(),"negative resize rejected without flip");
 i=setup(f);i.begin(x,y);i.move(x+50,y);i.cancel();check(!i.active()&&i.finish(x+50,y).is_null()&&i.snapshot()==f.at("screen"),"capture/Escape cancellation preserves draft");
 i=setup(f);i.begin(x,y);i.move(x+50,y);check(i.finish(x,y).is_null(),"return to origin no edit");
 i=setup(f,"target",2);i.begin(x,y);check(i.finish(x+6,y).is_null(),"handle scale changes threshold only");
 for(size_t index=2;index<4;++index){const auto &c=fixtures[index];bool row=index==2;auto b=physical(c);double cx=b[0]+b[2]/2,cy=b[1]+b[3]/2;
  i=setup(c);check(i.begin(cx,cy)&&i.operation()==Operation::Reorder,"flow body uses reorder");check(i.finish(cx+(row?0:20),cy+(row?20:0)).is_null(),"orthogonal flow drag preserves entire global array");
  i=setup(c);i.begin(cx,cy);auto moved=i.finish(cx+(row?300:0),cy+(row?0:200));check(!moved.is_null(),"flow reorder candidate");check(node(moved).at("rect")==node(c.at("screen")).at("rect"),"flow reorder preserves rect");
  Json before=Json::array(),after=Json::array();for(const auto &n:c.at("screen").at("nodes"))if(n.at("id")!="target")before.push_back(n);for(const auto &n:moved.at("nodes"))if(n.at("id")!="target")after.push_back(n);check(before==after,"flow preserves all other node order and data including hidden descendants");candidate(c,moved,"reorder",row?114:0,row?0:64,0,0);
  i=setup(c);check(i.begin(b[0]+b[2],b[1]+b[3])&&i.operation()==Operation::SE,"flow SE size handle");auto resized=i.finish(b[0]+b[2]+10*factor(c),b[1]+b[3]+8*factor(c));check(node(resized).at("rect").at("position")==Json::array({0,0}),"flow resize keeps zero position");candidate(c,resized,"flow size",0,0,10,8);
 }
 const auto &z=fixtures[4];auto zr=physical(z);i=setup(z);check(i.begin(zr[0],zr[1])&&i.operation()==Operation::SE,"zero size recovers via deterministic SE handle");result=i.finish(zr[0]+20*factor(z),zr[1]+15*factor(z));check(!result.is_null(),"zero extent resize candidate");candidate(z,result,"zero extent",0,0,20,15);
 const auto &pick=fixtures[5];i=setup(pick,"root");check(i.begin(x,y)&&i.selected()=="covered","reverse editor order includes transparent disabled decorations and skips hidden ancestors");i.cancel();
 auto cp=physical(pick,"clipped");i=setup(pick,"root");check(i.begin(cp[0]+10,cp[1]+10)&&i.selected()=="clipped","partly clipped node selected within visible portion");i.cancel();check(i.begin((320.0/600)*1000,150)&&i.selected()=="parent","clipped-away node area selects parent instead");
 const auto &cf=fixtures[6];auto cfbox=physical(cf);i=setup(cf);check(i.begin(cfbox[0]+cfbox[2]/2,cfbox[1]+cfbox[3]/2),"flow drag starts in visible clipped element");auto cfresult=i.finish(cfbox[0]+cfbox[2]/2,cfbox[1]+300);check(!cfresult.is_null(),"resolved-visible clipped siblings participate in reorder");candidate(cf,cfresult,"clipped flow",0,64,0,0);
 i=setup(f);i.begin(r[0]+r[2],r[1]+r[3]/2);check(i.finish(r[0]+r[2]+8192*factor(f),r[1]+r[3]/2).is_null()&&!i.valid(),"size upper limit rejects entire edit");
 i=setup(f);auto guides=i.guides();check(!guides.empty(),"selected node has guides");for(const auto &g:guides)check(g.rect.width>0&&g.rect.height>0&&g.rect.x>=0&&g.rect.y>=0&&g.rect.x+g.rect.width<=1000&&g.rect.y+g.rect.height<=600,"guides clipped to canvas");check(i.overlayDraws().size()==guides.size(),"GPU solid draws match shared guide geometry");
 Json bad=f.at("projection");bad["screenId"]="other";bool rejected=false;try{i.install(f.at("screen"),bad,{1000,600,1},"root");}catch(const std::exception &){rejected=true;}check(rejected&&i.snapshot()==f.at("screen")&&i.selected()=="target"&&i.installed(),"invalid install is rejected and preserves complete old interaction");
 for(int fault=0;fault<7;++fault){Json screen=f.at("screen"),projection=f.at("projection");View view{1000,600,1};
  if(fault==0)screen["nodes"][2]["id"]="parent";
  if(fault==1)screen["nodes"][1]["parent"]="target";
  if(fault==2)projection["nodes"][2]["visible"]=1;
  if(fault==3)projection["nodes"][2]["rect"][2]=999;
  if(fault==4)projection["scale"]=2;
  if(fault==5)view.width=std::numeric_limits<double>::quiet_NaN();
  if(fault==6){screen=fixtures[2].at("screen");projection=fixtures[2].at("projection");screen["nodes"][2]["rect"]["position"][0]=1;}
  rejected=false;try{i.install(screen,projection,view,"root");}catch(const std::exception &){rejected=true;}check(rejected&&i.snapshot()==f.at("screen")&&i.selected()=="target","malformed replacement preserves installed state");
 }
 History h;Json a=f.at("screen"),b=a;b["name"]="b";check(h.push(a,b)&&h.canUndo(b)&&!h.canUndo(a),"history requires exact current screen");auto undo=h.undo(b);check(undo==a&&h.canUndo(b),"undo candidate does not move cursor");h.acceptUndo(undo);check(h.canRedo(a),"accepted undo exposes redo");check(h.redo(a)==b,"redo candidate");h.acceptRedo(b);check(h.canUndo(b),"accepted redo");Json unrelated=b;unrelated["name"]="unrelated";check(h.undo(unrelated).is_null(),"unrelated form edit cannot undo stale screen");h.clear();
 Json current=a;for(int n=0;n<40;++n){Json next=current;next["name"]=std::to_string(n);check(h.push(current,next),"bounded history push");current=next;}check(h.count()==32,"history retains newest32");size_t undone=0;while(h.canUndo(current)){current=h.undo(current);h.acceptUndo(current);++undone;}check(undone==32,"all retained undo entries are usable");Json branch=current;branch["name"]="branch";check(h.push(current,branch)&&!h.canRedo(branch),"new edit drops redo branch");
 Json large=a;large["name"]=std::string(5u*1024u*1024u,'x');check(!h.push(large,Json{{"id",large.at("id")},{"name",std::string(5u*1024u*1024u,'y')}})&&h.count()==0,"oversize history failure clears stale records without touching caller draft");check(large.at("name").get_ref<const std::string &>().size()==5u*1024u*1024u,"failed history does not modify applied screen");
 h.clear();Json previous=a;for(int n=0;n<6;++n){Json next=a;next["payload"]=std::string(1400000,char('a'+n));check(h.push(previous,next),"large bounded history entry");previous=next;}check(h.bytes()<=8u*1024u*1024u&&h.count()<6&&h.canUndo(previous),"byte budget prunes oldest entries and retains latest undo");
 Json invalid=a;invalid["name"]=std::string(1,char(0xff));check(!h.push(a,invalid)&&h.count()==0,"serialization failure clears history without throwing or editing caller");
 for(const auto &edit:output){const Json *base=nullptr;for(const auto &c:fixtures)if(c.at("name")==edit.at("fixture"))base=&c;Json original=base->at("screen"),changed=edit.at("screen");for(auto &n:original["nodes"])if(n["id"]=="target")n.erase("rect");for(auto &n:changed["nodes"])if(n["id"]=="target")n.erase("rect");auto sortNodes=[](Json &s){std::sort(s["nodes"].begin(),s["nodes"].end(),[](const Json&a,const Json&b){return a.at("id").get<std::string>()<b.at("id").get<std::string>();});};sortNodes(original);sortNodes(changed);check(original==changed,"gesture preserves every unrelated field and node");}
 std::ofstream out(argv[2]);out<<output.dump();std::cout<<"PASS "<<checks<<" native UI interaction assertions\n";return 0;
}catch(const std::exception &e){std::cerr<<e.what()<<'\n';return 1;}}
