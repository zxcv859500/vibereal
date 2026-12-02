#include "game_ui_interaction.hpp"
#include <algorithm>
#include <cmath>
#include <functional>
#include <map>
#include <set>
#include <stdexcept>

namespace gameuiedit {
namespace {
void require(bool v,const char *message) { if(!v) throw std::runtime_error(message); }
double number(const Json &j,double lo,double hi) {
    require(j.is_number(),"캔버스 좌표는 숫자여야 합니다.");double v=j.get<double>();
    require(std::isfinite(v)&&v>=lo&&v<=hi,"캔버스 좌표가 허용 범위를 벗어났습니다.");return v;
}
std::string id(const Json &j) {
    require(j.is_string(),"캔버스 요소 ID가 필요합니다.");auto s=j.get<std::string>();
    require(!s.empty()&&s.size()<=64,"캔버스 요소 ID 길이 오류입니다.");
    for(unsigned char c:s) require((c>='A'&&c<='Z')||(c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='_'||c=='-',"캔버스 요소 ID 오류입니다.");return s;
}
void pair(const Json &j,double lo,double hi) {require(j.is_array()&&j.size()==2,"캔버스 좌표 쌍이 필요합니다.");number(j[0],lo,hi);number(j[1],lo,hi);}
Rect rectangle(const Json &j) {
    require(j.is_array()&&j.size()==4,"캔버스 배치 사각형 오류입니다.");
    return {number(j[0],-1e12,1e12),number(j[1],-1e12,1e12),number(j[2],0,1e12),number(j[3],0,1e12)};
}
Rect intersect(Rect a,Rect b) {
    double x=std::max(a.x,b.x),y=std::max(a.y,b.y);
    return {x,y,std::max(0.0,std::min(a.x+a.width,b.x+b.width)-x),std::max(0.0,std::min(a.y+a.height,b.y+b.height)-y)};
}
bool contains(Rect r,double x,double y) {return r.width>0&&r.height>0&&x>=r.x&&y>=r.y&&x<r.x+r.width&&y<r.y+r.height;}
bool close(double a,double b) {return std::abs(a-b)<=1e-9*std::max({1.0,std::abs(a),std::abs(b)});}
bool zeroPair(const Json &j) {return j[0]==0&&j[1]==0;}
bool west(Operation op){return op==Operation::NW||op==Operation::W||op==Operation::SW;}
bool east(Operation op){return op==Operation::NE||op==Operation::E||op==Operation::SE;}
bool north(Operation op){return op==Operation::NW||op==Operation::N||op==Operation::NE;}
bool south(Operation op){return op==Operation::SW||op==Operation::S||op==Operation::SE;}
}
const Interaction::Node *Interaction::projected(const std::string &name) const {
    for(const auto &n:nodes_)if(n.id==name)return &n;return nullptr;
}
const Json *Interaction::authored(const std::string &name) const {
    if(screen_.is_object())for(const auto &n:screen_.at("nodes"))if(n.at("id")==name)return &n;return nullptr;
}
Rect Interaction::physical(Rect r) const {return {viewport_.x+r.x*density_,viewport_.y+r.y*density_,r.width*density_,r.height*density_};}
Rect Interaction::visibleClip(const Node &n) const {return intersect(physical(n.clip),viewport_);}
void Interaction::install(const Json &screen,const Json &projection,View view,const std::string &selected) {
    Interaction next;next.screen_=screen;next.projection_=projection;next.view_=view;
    require(std::isfinite(view.width)&&std::isfinite(view.height)&&view.width>=1&&view.width<=16384&&view.height>=1&&view.height<=16384,"캔버스 표시 크기 오류입니다.");
    require(std::isfinite(view.handleScale)&&view.handleScale>0&&view.handleScale<=16,"캔버스 배율 오류입니다.");
    require(screen.is_object()&&projection.is_object(),"캔버스 화면과 배치가 필요합니다.");
    require(id(screen.at("id"))==id(projection.at("screenId")),"다른 화면의 배치는 편집할 수 없습니다.");
    auto root=id(screen.at("root"));const auto &nodes=screen.at("nodes");const auto &paints=projection.at("nodes");
    require(nodes.is_array()&&!nodes.empty()&&nodes.size()<=256&&paints.is_array()&&paints.size()==nodes.size(),"캔버스 요소 개수가 일치하지 않습니다.");
    double w=number(projection.at("width"),1,16384),h=number(projection.at("height"),1,16384);
    next.scale_=number(projection.at("scale"),1.0/4096,16384);next.density_=std::min(view.width/w,view.height/h);
    next.viewport_={(view.width-w*next.density_)/2,(view.height-h*next.density_)/2,w*next.density_,h*next.density_};
    std::map<std::string,const Json *> byID;std::map<std::string,std::vector<std::string>> children;
    for(const auto &n:nodes) {
        auto name=id(n.at("id"));require(byID.emplace(name,&n).second,"중복 캔버스 요소 ID입니다.");
        auto type=n.at("type").get<std::string>();require(type=="container"||type=="text"||type=="image"||type=="button","캔버스 요소 종류 오류입니다.");
        if(type=="container"){auto layout=n.at("layout").get<std::string>();require(layout=="canvas"||layout=="row"||layout=="column","캔버스 배치 종류 오류입니다.");}
        require(n.at("parent").is_string(),"캔버스 부모 ID 오류입니다.");auto parent=n.at("parent").get<std::string>();
        if(!parent.empty())id(n.at("parent"));children[parent].push_back(name);
        const auto &r=n.at("rect");require(r.is_object(),"캔버스 원본 사각형 오류입니다.");
        pair(r.at("anchor"),0,1);pair(r.at("pivot"),0,1);pair(r.at("position"),-16384,16384);pair(r.at("size"),0,8192);
    }
    require(byID.count(root)&&children[""].size()==1&&children[""][0]==root,"캔버스 루트 오류입니다.");
    const auto &rn=*byID.at(root);const auto &rr=rn.at("rect");
    require(rn.at("type")=="container"&&zeroPair(rr.at("anchor"))&&zeroPair(rr.at("pivot"))&&zeroPair(rr.at("position")),"화면 루트는 기준 크기에서 변경하세요.");
    double rw=number(rr.at("size")[0],1,4096),rh=number(rr.at("size")[1],1,4096);
    require(close(next.scale_,std::min(w/rw,h/rh)),"캔버스 원본과 배치 배율이 다릅니다.");
    for(const auto &n:nodes)if(n.at("id")!=root) {
        auto parent=n.at("parent").get<std::string>();require(byID.count(parent)&&byID.at(parent)->at("type")=="container","캔버스 부모가 없습니다.");
        const auto &p=*byID.at(parent);auto layout=p.at("layout").get<std::string>();require(layout=="canvas"||layout=="row"||layout=="column","캔버스 부모 배치 오류입니다.");
        const auto &r=n.at("rect");if(layout!="canvas")require(zeroPair(r.at("anchor"))&&zeroPair(r.at("pivot"))&&zeroPair(r.at("position")),"자동 배치 요소의 위치·앵커·피벗은 0이어야 합니다.");
    }
    std::vector<std::string> order;std::set<std::string> visited;
    std::function<void(const std::string &,size_t)> visit=[&](const std::string &name,size_t depth){require(depth<=16&&visited.insert(name).second,"캔버스 계층 오류입니다.");order.push_back(name);for(const auto &child:children[name])visit(child,depth+1);};
    visit(root,1);require(order.size()==nodes.size(),"캔버스 계층이 연결되지 않았습니다.");
    for(size_t i=0;i<paints.size();++i) {
        const auto &p=paints[i];auto name=id(p.at("id"));require(name==order[i],"캔버스 배치 순서가 원본과 다릅니다.");const auto &n=*byID.at(name);
        require(p.at("parent")==n.at("parent")&&p.at("type")==n.at("type")&&p.at("visible").is_boolean(),"캔버스 배치 요소가 원본과 다릅니다.");
        Rect rect=rectangle(p.at("rect")),clip=rectangle(p.at("clip"));
        if(name==root)require(close(rect.x,0)&&close(rect.y,0)&&close(rect.width,w)&&close(rect.height,h),"캔버스 루트 배치 오류입니다.");
        else require(close(rect.width,n.at("rect").at("size")[0].get<double>()*next.scale_)&&close(rect.height,n.at("rect").at("size")[1].get<double>()*next.scale_),"캔버스 크기가 원본과 다릅니다.");
        next.nodes_.push_back({name,n.at("parent").get<std::string>(),rect,clip,p.at("visible").get<bool>()});
    }
    next.selected_=byID.count(selected)?selected:root;next.installed_=true;*this=std::move(next);
}
void Interaction::clear(){*this=Interaction{};}
void Interaction::select(const std::string &name){cancel();if(authored(name))selected_=name;}
void Interaction::cancel(){active_=moved_=false;operation_=Operation::None;candidate_=nullptr;marker_={};error_.clear();}
std::vector<std::pair<Operation,Rect>> Interaction::handles() const {
    std::vector<std::pair<Operation,Rect>> result;if(!installed_)return result;const auto *n=projected(selected_);const auto *a=authored(selected_);
    if(!n||!a||!n->visible||n->parent.empty())return result;const auto *parent=authored(n->parent);if(!parent)return result;
    Rect r=physical(n->rect),clip=visibleClip(*n);double size=8*view_.handleScale;
    bool flow=parent->at("layout")!="canvas";
    // SE first makes a zero-width/height element recoverable at coincident handles.
    for(auto v:std::vector<std::pair<Operation,std::array<double,2>>>{{Operation::SE,{1,1}},{Operation::E,{1,.5}},{Operation::S,{.5,1}},{Operation::NW,{0,0}},{Operation::N,{.5,0}},{Operation::NE,{1,0}},{Operation::SW,{0,1}},{Operation::W,{0,.5}}}) {
        if(flow&&v.first!=Operation::SE&&v.first!=Operation::E&&v.first!=Operation::S)continue;
        double x=r.x+r.width*v.second[0],y=r.y+r.height*v.second[1];
        // A handle on a right/bottom clip boundary remains visible inward.
        if(clip.width<=0||clip.height<=0||x<clip.x||y<clip.y||x>clip.x+clip.width||y>clip.y+clip.height)continue;
        Rect box=intersect({x-size/2,y-size/2,size,size},clip);if(box.width>0&&box.height>0)result.push_back({v.first,box});
    }
    return result;
}
bool Interaction::begin(double x,double y) {
    cancel();if(!installed_||!std::isfinite(x)||!std::isfinite(y)||!contains(viewport_,x,y))return false;
    for(const auto &h:handles())if(contains(h.second,x,y)){operation_=h.first;break;}
    if(operation_==Operation::None) {
        const Node *picked=nullptr;
        for(auto i=nodes_.rbegin();i!=nodes_.rend();++i)if(i->visible&&contains(intersect(physical(i->rect),visibleClip(*i)),x,y)){picked=&*i;break;}
        if(!picked)return false;selected_=picked->id;
        if(picked->parent.empty())return false;
        operation_=authored(picked->parent)->at("layout")=="canvas"?Operation::Move:Operation::Reorder;
    }
    const auto *n=projected(selected_);startX_=x;startY_=y;ghost_=physical(n->rect);candidate_=screen_;active_=true;return true;
}
void Interaction::move(double x,double y) {
    if(!active_)return;error_.clear();marker_={};candidate_=nullptr;
    if(!std::isfinite(x)||!std::isfinite(y)){error_="포인터 좌표가 올바르지 않습니다. 초안을 보존했습니다.";return;}
    double dx=x-startX_,dy=y-startY_;
    if(!moved_&&std::hypot(dx,dy)<=3*view_.handleScale){candidate_=screen_;return;}
    moved_=true;const auto *n=projected(selected_);const auto *a=authored(selected_);const auto *parent=authored(n->parent);
    ghost_=physical(n->rect);
    if(operation_==Operation::Reorder) {
        ghost_.x+=dx;ghost_.y+=dy;bool row=parent->at("layout")=="row";std::vector<const Node *> others;
        for(const auto &other:nodes_)if(other.parent==n->parent&&other.id!=selected_&&other.visible)others.push_back(&other);
        candidate_=screen_;if(others.empty())return;
        double center=row?ghost_.x+ghost_.width/2:ghost_.y+ghost_.height/2;const Node *before=nullptr;
        for(const auto *other:others){auto r=physical(other->rect);if(center<(row?r.x+r.width/2:r.y+r.height/2)){before=other;break;}}
        std::vector<std::string> originalOrder,newOrder;
        for(const auto &other:nodes_)if(other.parent==n->parent&&other.visible)originalOrder.push_back(other.id);
        for(const auto *other:others){if(other==before)newOrder.push_back(selected_);newOrder.push_back(other->id);}if(!before)newOrder.push_back(selected_);
        auto target=before?before:others.back();
        if(originalOrder!=newOrder) {
            auto &array=candidate_["nodes"];Json moving;for(auto i=array.begin();i!=array.end();++i)if(i->at("id")==selected_){moving=*i;array.erase(i);break;}
            for(auto i=array.begin();i!=array.end();++i)if(i->at("id")==target->id){array.insert(before?i:std::next(i),moving);break;}
        }
        Rect edge=physical(target->rect);double thickness=2*view_.handleScale;
        marker_=row?Rect{(before?edge.x:edge.x+edge.width)-thickness/2,edge.y,thickness,std::max(edge.height,ghost_.height)}:Rect{edge.x,(before?edge.y:edge.y+edge.height)-thickness/2,std::max(edge.width,ghost_.width),thickness};return;
    }
    dx/=density_*scale_;dy/=density_*scale_;Json rect=a->at("rect");
    double pw=rect.at("size")[0],ph=rect.at("size")[1],px=rect.at("position")[0],py=rect.at("position")[1];
    double dl=0,dt=0,dw=0,dh=0;
    if(operation_==Operation::Move){dl=dx;dt=dy;}else{
        if(west(operation_)){dl=dx;dw=-dx;}if(east(operation_))dw=dx;if(north(operation_)){dt=dy;dh=-dy;}if(south(operation_))dh=dy;
    }
    double nw=pw+dw,nh=ph+dh,nx=px+dl+rect.at("pivot")[0].get<double>()*dw,ny=py+dt+rect.at("pivot")[1].get<double>()*dh;
    if(!std::isfinite(nx)||!std::isfinite(ny)||!std::isfinite(nw)||!std::isfinite(nh)||nx< -16384||nx>16384||ny< -16384||ny>16384||nw<0||nw>8192||nh<0||nh>8192){error_="위치는 ±16384, 크기는 0~8192 범위여야 합니다. 초안을 보존했습니다.";return;}
    // Unchanged numbers retain their original JSON representation and precision.
    if(nx!=px)rect["position"][0]=nx;if(ny!=py)rect["position"][1]=ny;if(nw!=pw)rect["size"][0]=nw;if(nh!=ph)rect["size"][1]=nh;
    candidate_=screen_;for(auto &item:candidate_["nodes"])if(item.at("id")==selected_){item["rect"]=rect;break;}
    ghost_.x+=dl*density_*scale_;ghost_.y+=dt*density_*scale_;ghost_.width=nw*density_*scale_;ghost_.height=nh*density_*scale_;
}
Json Interaction::finish(double x,double y) {
    if(!active_)return nullptr;move(x,y);Json result;
    if(moved_&&error_.empty()&&candidate_.is_object()&&candidate_!=screen_)result=candidate_;
    active_=false;operation_=Operation::None;marker_={};candidate_=nullptr;return result;
}
std::vector<Guide> Interaction::guides() const {
    std::vector<Guide> out;if(!installed_)return out;const auto *n=projected(selected_);if(!n||!n->visible)return out;
    Rect clip=visibleClip(*n);std::array<float,4> blue={.25f,.63f,1,1},white={1,1,1,1},ghost=error_.empty()?std::array<float,4>{1,.7f,.15f,1}:std::array<float,4>{1,.2f,.2f,1};
    auto add=[&](Rect r,std::array<float,4> color){r=intersect(r,clip);if(r.width>0&&r.height>0)out.push_back({r,color});};
    double t=std::max(1.0,view_.handleScale);
    auto border=[&](Rect r,std::array<float,4> color){add({r.x,r.y,r.width,t},color);add({r.x,r.y+r.height-t,r.width,t},color);add({r.x,r.y,t,r.height},color);add({r.x+r.width-t,r.y,t,r.height},color);};
    border(physical(n->rect),blue);
    if(active_&&moved_){border(ghost_,ghost);add(marker_,ghost);}
    else for(const auto &h:handles()){add(h.second,blue);auto r=h.second;r.x+=2*t;r.y+=2*t;r.width-=4*t;r.height-=4*t;add(r,white);}
    return out;
}
std::vector<gameuipaint::Draw> Interaction::overlayDraws() const {
    std::vector<gameuipaint::Draw> out;for(const auto &g:guides()) {
        auto vertex=[&](double x,double y){return gameuipaint::Vertex{float(x/view_.width*2-1),float(1-y/view_.height*2),0,0,g.color[0],g.color[1],g.color[2],g.color[3]};};
        auto a=vertex(g.rect.x,g.rect.y),b=vertex(g.rect.x+g.rect.width,g.rect.y),c=vertex(g.rect.x+g.rect.width,g.rect.y+g.rect.height),d=vertex(g.rect.x,g.rect.y+g.rect.height);out.push_back({"",{a,b,c,a,c,d}});
    }return out;
}
void History::clear(){entries_.clear();cursor_=bytes_=0;}
bool History::push(const Json &before,const Json &after) noexcept {
    try {
    if(before==after)return true;require(before.is_object()&&after.is_object()&&before.at("id")==after.at("id"),"다른 화면의 캔버스 변경은 기록할 수 없습니다.");
    size_t size=before.dump().size()+after.dump().size();require(size<=8u*1024u*1024u,"캔버스 취소 기록이 8 MiB 한도를 넘습니다.");
    // A caller's unrelated edit cannot be joined onto stale undo entries.
    if(cursor_&&entries_[cursor_-1].after!=before)clear();
    while(entries_.size()>cursor_){bytes_-=entries_.back().bytes;entries_.pop_back();}
    entries_.push_back({before,after,size});++cursor_;bytes_+=size;
    while(entries_.size()>32||bytes_>8u*1024u*1024u){bytes_-=entries_.front().bytes;entries_.pop_front();--cursor_;}
    return true;
    } catch(...) {clear();return false;}
}
bool History::canUndo(const Json &v) const{return cursor_>0&&entries_[cursor_-1].after==v;}
bool History::canRedo(const Json &v) const{return cursor_<entries_.size()&&entries_[cursor_].before==v;}
Json History::undo(const Json &v) const{return canUndo(v)?entries_[cursor_-1].before:Json();}
Json History::redo(const Json &v) const{return canRedo(v)?entries_[cursor_].after:Json();}
void History::acceptUndo(const Json &v){require(cursor_>0&&entries_[cursor_-1].before==v,"캔버스 취소 결과가 일치하지 않습니다.");--cursor_;}
void History::acceptRedo(const Json &v){require(cursor_<entries_.size()&&entries_[cursor_].after==v,"캔버스 다시 실행 결과가 일치하지 않습니다.");++cursor_;}
} // namespace gameuiedit
