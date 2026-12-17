#include "behavior_core.hpp"
#include "../shared/collection_action_model.hpp"
#include <algorithm>
#include <cmath>
#include <functional>
#include <map>
#include <set>
#include <stdexcept>

namespace behaviorui::values {
namespace {
const Json *lookup(const Json &items,const std::string &id,const char *key="id") {for(const auto &item:items)if(item.value(key,"")==id)return &item;return nullptr;}
std::string ref(const Json &v){auto scope=v.value("scope","level");return scope+":"+(scope=="entity"?v.value("owner","")+":":"")+v.at("id").get<std::string>();}
const Json *variable(const Context &c,const std::string &id){for(const auto &v:c.variables)if(ref(v)==id)return &v;return nullptr;}
const Json *literal(const Json &v){return v.is_primitive()?&v:v.is_object()&&v.value("kind","")=="literal"?&v.at("value"):nullptr;}
size_t length(const std::string &s){return std::count_if(s.begin(),s.end(),[](unsigned char ch){return (ch&0xc0)!=0x80;});}
bool nonblank(const std::string &s) {
    // Match Unicode White_Space (Go strings.TrimSpace), without normalizing
    // the task name that is used as the exact runtime identity.
    for(size_t i=0;i<s.size();) {
        unsigned char first=s[i++];unsigned cp=first;
        unsigned continuation=first<0x80?0:(first&0xe0)==0xc0?1:(first&0xf0)==0xe0?2:3;
        if(continuation)cp=first&((1u<<(6-continuation))-1);
        while(continuation--&&i<s.size())cp=(cp<<6)|(static_cast<unsigned char>(s[i++])&0x3f);
        const bool space=(cp>=9&&cp<=13)||cp==0x20||cp==0x85||cp==0xa0||cp==0x1680||
            (cp>=0x2000&&cp<=0x200a)||cp==0x2028||cp==0x2029||cp==0x202f||cp==0x205f||cp==0x3000;
        if(!space)return true;
    }
    return false;
}
bool collision(const Json &o){if(o.contains("_uiCollision"))return o.at("_uiCollision").get<bool>();if(o.value("_prefabInput",false)){auto r=o.value("requires",Json::array());return std::find(r.begin(),r.end(),"collider")!=r.end()||std::find(r.begin(),r.end(),"controller")!=r.end();}auto c=o.value("components",Json::object());return c.contains("collider")||c.contains("controller")||o.contains("body")||o.value("type","")=="player";}
void check(bool ok,const std::string &message){if(!ok)throw std::runtime_error(message);}
const std::set<std::string> Requirements={"body","render","collider","trigger","controller","tween"};
bool tweenable(const Json &o) {
    const auto type=o.value("type","");
    if(type!="tree"&&type!="rock"&&type!="lamp"&&type!="platform"&&type!="gate"&&type!="entity")return false;
    const auto c=o.value("components",Json::object());
    return !c.contains("controller")&&(!o.contains("body")||o.at("body").value("kind","")=="static")&&
        (!c.contains("collider")||c.at("collider").value("kind","")=="static"||c.at("collider").value("kind","")=="kinematic");
}
std::set<std::string> requirements(const Json &p) {
    std::set<std::string> out;
    if(p.contains("requires")) {
        const auto &list=p.at("requires");
        check(p.at("type")=="actor"&&list.is_array()&&!list.empty()&&list.size()<=6,"필요한 기능은 액터 인자의 중복 없는 1~6개 목록입니다. 요구 없음은 목록을 생략하세요.");
        for(const auto &item:list){check(item.is_string(),"필요한 기능 이름을 확인하세요.");auto name=item.get<std::string>();check(Requirements.count(name)&&out.insert(name).second,"필요한 기능이 없거나 중복됐습니다.");}
    }
    return out;
}
std::set<std::string> capabilities(const Json &p,bool parameter) {
    parameter=parameter||p.value("_prefabInput",false);
    auto out=parameter?requirements(p):std::set<std::string>{};
    if(!parameter) {
        auto c=p.value("components",Json::object());
        for(const auto &key:Requirements)if(key!="body"&&key!="tween"&&c.contains(key))out.insert(key);
        if(tweenable(p))out.insert("tween");
        const auto type=p.value("type","");
        if(type=="player"||type=="tree"||type=="rock"||type=="lamp"||type=="platform")out.insert("body");
    }
    if(out.count("collider")||out.count("controller")||(parameter&&p.value("requiresCollision",false)))out.insert("body");
    return out;
}
bool parameterCollision(const Json &p){auto caps=capabilities(p,true);return p.value("requiresCollision",false)||caps.count("collider")||caps.count("controller");}

void valid(std::string message){if(!message.empty())throw std::runtime_error(message);}
bool id(const std::string &s){return !s.empty()&&s.size()<=64&&std::all_of(s.begin(),s.end(),[](unsigned char c){return(c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='_'||c=='-';});}
void named(const Json &v){check(id(v.at("id")),"ID는 영문·숫자·밑줄·하이픈 1~64자로 지정하세요.");auto name=v.at("name").get<std::string>();check(length(name)<=80&&name.find_first_not_of(" \t\r\n")!=std::string::npos,"이름은 공백이 아닌 1~80자로 지정하세요.");}
Json actorValue(const Json &v){return v.is_string()?Json{{"kind","actor"},{"actor",v}}:v;}
void timelineFields(const Json &a,const std::string &type) {
    std::set<std::string> fields;
    if(type=="wait")fields={"type","seconds"};
    else if(type=="cancelTask")fields={"type","name","target"};
    else if(type=="startTask")fields={"type","name","target","function","arguments"};
    else if(type=="tweenMove"||type=="tweenRotate")fields={"type","target","value","seconds","easing"};
    else return;
    for(const auto &key:fields)check(a.contains(key)&&!a.at(key).is_null(),"대기·작업·보간 필드가 빠졌거나 null입니다: "+key);
    if(type=="startTask"&&a.contains("scope"))fields.insert("scope");
    for(auto i=a.begin();i!=a.end();++i)check(fields.count(i.key())!=0,"지원하지 않는 대기·작업·보간 필드입니다: "+i.key());
}
void exactFields(const Json &a,const std::set<std::string> &allowed,const std::set<std::string> &required) {
    check(a.is_object(),"행동 객체가 필요합니다.");
    for(const auto &key:required)check(a.contains(key)&&!a.at(key).is_null(),"필수 행동 필드가 빠졌거나 null입니다: "+key);
    for(auto i=a.begin();i!=a.end();++i)check(allowed.count(i.key())!=0,"지원하지 않는 오디오 행동 필드입니다: "+i.key());
}
bool loopEscape(const Json &block) {
    if(!block.is_array())return false;
    for(const auto &action:block) {
        const auto type=action.value("type","");
        if(type=="wait"||type=="startTask"||type=="cancelTask"||type=="call"||type=="spawn"||
           type=="destroy"||type=="active"||type=="portal"||type=="win"||type=="lose"||type=="return")return true;
        if(type=="if"&&(loopEscape(action.value("then",Json::array()))||loopEscape(action.value("else",Json::array()))))return true;
        if(type=="forEach"&&loopEscape(action.value("actions",Json::array())))return true;
    }
    return false;
}
bool actions(const Json &list,const Context &c,unsigned depth,unsigned &count,bool top) {
    check(list.is_array()&&list.size()<=32&&(!top||!list.empty()),"최상위 행동은 1~32개, 분기 행동은 0~32개입니다.");
    check(!c.uiAction||!top||list.size()<=16,"UI 버튼의 최상위 행동은 1~16개입니다.");
    check(depth<=8,"행동 블록 깊이는 8단계까지입니다.");bool ends=false;
    for(size_t i=0;i<list.size();++i)try {
        check(++count<=128,"갈래를 포함한 행동은 128개까지입니다.");const auto &a=list[i];const auto type=a.at("type").get<std::string>();bool terminal=false;
        timelineFields(a,type);
        check(!c.projectFunction||(type!="respawn"&&type!="setRespawnPoint"),"프로젝트 공용 함수에서는 액터 리스폰 지점을 변경할 수 없습니다.");
        check(!c.projectFunction||(type!="playAudio"&&type!="stopAudio"),"프로젝트 공용 함수에서는 레벨 WAV 오디오를 재생하거나 정지할 수 없습니다.");
        check(!c.uiAction||type!="stopAudio","게임 UI 버튼에서는 전체 오디오를 정지할 수 없습니다.");
        check(!c.projectFunction||type!="navigate","경로 이동은 레벨 행동에서만 사용할 수 있습니다.");
        check(!c.uiAction||type!="navigate","게임 UI 버튼에서는 경로 이동을 사용할 수 없습니다.");
        check(!c.projectFunction||(type!="emit"&&type!="portal"),"공용 함수의 신호·레벨 이동은 호출한 곳에서 실행하세요.");
        if(type=="playAudio") {
            exactFields(a,{"type","audioAssetId","loop","bus"},{"type","audioAssetId"});
            check(a.at("type")=="playAudio"&&a.at("audioAssetId").is_string(),"재생할 WAV 오디오 에셋 ID를 지정하세요.");
            const auto assetID=a.at("audioAssetId").get<std::string>();check(id(assetID)&&std::find(c.audioAssets.begin(),c.audioAssets.end(),Json(assetID))!=c.audioAssets.end(),"현재 레벨의 WAV 오디오 에셋을 선택하세요.");
            if(a.contains("loop"))valid(validate(a.at("loop"),"boolean",c));
            if(a.contains("bus"))check(a.at("bus").is_string()&&(a.at("bus")=="effects"||a.at("bus")=="music"),"오디오 버스는 effects 또는 music이어야 합니다.");
            check(!c.uiAction||(!a.value("loop",false)&&(!a.contains("bus")||a.at("bus")=="effects")),"게임 UI 버튼은 한 번 재생하는 effects WAV만 사용할 수 있습니다.");
        } else if(type=="stopAudio")exactFields(a,{"type"},{"type"});
        else if(type=="spawn")valid(validateSpawn(a,c));
        else if(type=="respawn") {
            check(a.size()==2&&a.contains("target"),"리스폰 행동은 target 액터만 필요합니다.");
            valid(validateActor(actorValue(a.at("target")),c));
        } else if(type=="navigate") {
            exactFields(a,{"type","target","value"},{"type","target","value"});
            const auto target=actorValue(a.at("target"));valid(validateActor(target,c,true));
            if(target.is_object()&&target.value("kind","")=="actor")if(const auto *object=lookup(c.objects,target.value("actor",""))){const auto components=object->value("components",Json::object());const bool controller=object->value("type","")=="player"||components.contains("controller");const bool dynamic=components.contains("collider")&&components.at("collider").value("kind","")=="dynamic";check(controller||dynamic,"경로 이동 대상에는 controller 또는 동적 collider가 필요합니다.");}
            check(a.at("value").is_array()&&a.at("value").size()==3,"경로 목적지에는 숫자 XYZ 값 세 개가 필요합니다.");
            for(const auto &axis:a.at("value")){valid(validate(axis,"number",c));auto n=literal(axis);if(n)check(n->is_number()&&n->get<double>()>=-64&&n->get<double>()<=64,"경로 목적지 XYZ는 각각 -64~64 범위여야 합니다.");}
        } else if(type=="setRespawnPoint") {
            check(a.size()==2&&a.contains("target"),"리스폰 지점 설정에는 target 액터만 필요합니다.");
            valid(validateActor(actorValue(a.at("target")),c));
        }
        else if(type=="destroy"||type=="active") {
            check(a.size()==(type=="destroy"?2:3)&&a.contains("target")&&(type=="destroy"||a.contains("enabled")),"삭제·활성 행동 필드를 확인하세요.");
            valid(validateActor(a.at("target"),c,false,Json::array(),type=="destroy"));
            if(type=="active")valid(validate(a.at("enabled"),"boolean",c));
        } else if(type=="if") {
            valid(validate(a.at("condition"),"boolean",c));bool yes=actions(a.at("then"),c,depth+1,count,false),no=actions(a.at("else"),c,depth+1,count,false);terminal=yes&&no;
        } else if(type=="forEach") {
            const auto issue=collectionaction::validateForEachBindings(a,c.variables);valid(issue);
            const bool bodyEnds=actions(a.at("actions"),c,depth+1,count,false);
            check(!bodyEnds&&!loopEscape(a.at("actions")),"컬렉션 순회 본문에는 대기·작업 제어·액터 수명 변경·함수 호출·레벨 이동·종료 행동을 넣을 수 없습니다.");
        } else if(type=="return") {
            check(c.function,"결과 반환은 함수 안에서만 사용할 수 있습니다.");
            if(c.returnType=="void")check(!a.contains("value"),"반환값 없는 함수는 값을 반환할 수 없습니다.");
            else {check(a.contains("value"),"반환할 값을 지정하세요.");valid(validate(a.at("value"),c.returnType,c));if(c.returnSchema.is_object())check(collectionDescriptorMatches(a.at("value"),Json{{"typeSchema",c.returnSchema}},c),"함수 반환값의 typeSchema가 선언과 다릅니다.");}terminal=true;
        } else if(type=="call"||type=="startTask") {
            check(!a.contains("scope")||a.at("scope")=="project","호출 범위는 현재 레벨 또는 프로젝트 공용입니다.");
            check(!c.projectFunction||a.value("scope","")=="project","공용 함수는 다른 공용 함수만 호출할 수 있습니다.");
            auto f=resolveFunction(c,a);check(f!=nullptr,"지정한 범위에서 호출할 함수를 찾을 수 없습니다.");
            if(type=="startTask") {
                check(f->at("returnType")=="void"&&!a.contains("result"),"작업 시작은 결과 없는 함수만 사용하며 결과를 저장하지 않습니다.");
                check(a.at("name").is_string()&&length(a.at("name").get<std::string>())<=80&&nonblank(a.at("name").get<std::string>()),"작업 이름은 공백이 아닌 1~80자 상수입니다.");
                valid(validateActor(actorValue(a.at("target")),c));
            }
            const auto &args=a.at("arguments");check(args.is_array(),"함수 인자 목록을 확인하세요.");std::set<std::string> seen;
            for(const auto &arg:args){auto key=arg.at("parameter").get<std::string>();check(seen.insert(key).second,"함수 인자를 중복 지정했습니다.");auto p=lookup(f->at("parameters"),key);check(p!=nullptr,"더 이상 없는 함수 인자입니다. 값을 확인하고 명시적으로 제거하세요.");auto t=p->at("type").get<std::string>();valid(t=="actor"?validateActor(arg.at("value"),c,p->value("requiresCollision",false),p->value("requires",Json::array()),!p->value("requiresCollision",false)&&p->value("requires",Json::array()).empty()):validate(arg.at("value"),t,c));if(p->contains("typeSchema"))check(collectionDescriptorMatches(arg.at("value"),*p,c),"함수 인자 값의 typeSchema가 선언과 다릅니다.");}
            check(args.size()==f->at("parameters").size(),"함수에 필요한 인자 값을 모두 지정하세요.");
            if(a.contains("result")){auto result=variable(c,a.at("result"));check(result!=nullptr,"결과를 저장할 변수가 없습니다.");check(f->at("returnType")!="void"&&result->at("type")==f->at("returnType"),"함수 반환값과 저장 변수의 종류가 다릅니다.");if(f->contains("returnSchema"))check(result->value("typeSchema",Json())==f->at("returnSchema"),"함수 반환값과 저장 변수의 typeSchema가 다릅니다.");}
        } else if(type=="wait") {
            valid(validateField(a.at("seconds"),Json{{"type","number"},{"min",0},{"max",600}},c));
        } else if(type=="cancelTask") {
            check(a.at("name").is_string()&&length(a.at("name").get<std::string>())<=80&&nonblank(a.at("name").get<std::string>()),"작업 이름은 공백이 아닌 1~80자 상수입니다.");
            valid(validateActor(actorValue(a.at("target")),c));
        } else if(type=="set"||type=="add"||type=="toggle") {
            auto v=variable(c,a.at("variable"));check(v!=nullptr,"행동의 변수가 없습니다.");
            if(type=="toggle")check(v->at("type")=="boolean","참/거짓 변수만 반전할 수 있습니다.");
            else {
                check(type!="add"||v->at("type")=="number","더하기에는 숫자 변수가 필요합니다.");
                if(type=="set"&&(v->at("type")=="array"||v->at("type")=="map"||v->at("type")=="record"))
                    check(collectionDescriptorMatches(a.at("value"),*v,c),"복합 값은 대상 변수와 같은 typeSchema여야 합니다.");
                valid(validate(a.at("value"),v->at("type"),c,type=="set"?v->value("options",Json::array()):Json::array()));
            }
        } else if(type=="emit") {
            check(!c.uiAction||(c.uiExplicitLevels&&lookup(c.signals,a.at("name"),"name")),"UI 신호는 명시한 모든 적용 레벨에 공개 선언이 필요합니다.");
            auto signal=lookup(c.signals,a.at("name"),"name");check(signal||!a.contains("payload"),"선언하지 않은 신호의 데이터를 명시적으로 제거하세요.");
            if(signal&&signal->value("type","")=="none"){check(!a.contains("payload"),"무타입 신호에는 데이터를 붙일 수 없습니다.");signal=nullptr;}
            if(signal){check(a.contains("payload"),"타입 있는 신호에는 데이터를 지정하세요.");valid(validate(a.at("payload"),signal->at("type"),c));}
        } else if(type=="visible"||type=="collision"||type=="move"||type=="rotate"||type=="tweenMove"||type=="tweenRotate"||type=="impulse"||type=="applyForce"||type=="setVelocity"||type=="setAngularVelocity") {
            const bool physical=type=="impulse"||type=="applyForce"||type=="setVelocity"||type=="setAngularVelocity";const auto physicalName=type=="impulse"?"충격량":type=="applyForce"?"힘 적용":type=="setVelocity"?"선속도 설정":"각속도 설정";
            check(!c.projectFunction||!physical,"물리 제어는 프로젝트 공용 함수에서 사용할 수 없습니다.");
            const auto target=actorValue(a.at("target"));valid(validateActor(target,c,type=="collision"));
            if(physical) {
                const Json *opaque=nullptr;
                if(target.value("kind","")=="parameter")opaque=lookup(c.parameters,target.value("parameter",""));
                else if(target.value("kind","")=="actor")opaque=lookup(c.objects,target.value("actor",""));
                if(opaque&&(target.value("kind","")=="parameter"||opaque->value("_prefabInput",false))) {
                    valid(validateActor(target,c,false,Json::array({"body"})));
                    check(!capabilities(*opaque,true).count("controller"),std::string(physicalName)+" 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.");
                }
            }
            if(physical&&target.value("kind","")=="actor")if(auto o=lookup(c.objects,target.at("actor"));o&&!o->value("_prefabInput",false)){const auto components=o->value("components",Json::object());auto body=components.value("collider",o->value("body",Json::object()));check(body.value("kind","")=="dynamic"&&!components.contains("controller")&&o->value("type","")!="player",std::string(physicalName)+" 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.");}
            const bool tween=type=="tweenMove"||type=="tweenRotate",move=type=="move"||type=="tweenMove";
            if(tween){valid(validateActor(target,c,false,Json::array({"tween"})));valid(validateField(a.at("seconds"),Json{{"type","number"},{"min",0},{"max",600}},c));check(a.at("easing").is_string()&&(a.at("easing")=="linear"||a.at("easing")=="easeIn"||a.at("easing")=="easeOut"||a.at("easing")=="easeInOut"),"보간 방식은 linear/easeIn/easeOut/easeInOut 중 하나입니다.");}
            if(type=="visible"||type=="collision")valid(validate(a.at("enabled"),"boolean",c));
            else {
                check(a.at("value").is_array()&&a.at("value").size()==3,"XYZ 세 값을 지정하세요.");
                for(size_t axis=0;axis<3;++axis){const auto &value=a.at("value")[axis];valid(validate(value,"number",c));auto n=literal(value);double low=type=="setAngularVelocity"?-720:physical?-100:move?-64:-360,high=type=="setAngularVelocity"?720:physical?100:move?64:360;
                    if(move&&axis==1&&target.value("kind","")=="actor"){auto o=lookup(c.objects,target.at("actor"));if(o&&!o->value("_prefabInput",false)&&!o->value("_prefabRoot",false)&&o->value("parentId","").empty()){low=0;high=12;}}
                    if(n)check(n->is_number()&&n->get<double>()>=low&&n->get<double>()<=high,"직접 입력한 축 값의 허용 범위를 확인하세요.");}
            }
        } else if(type=="message"||type=="win"||type=="lose") {
            valid(validateField(a.at("text"),Json{{"type","string"},{"key","text"},{"maxLength",240}},c));terminal=type!="message";
        } else if(type=="portal") {
            if(c.uiAction){auto destination=lookup(c.levels,a.at("levelId"));check(c.uiExplicitLevels&&destination&&std::find(c.uiSourceLevels.begin(),c.uiSourceLevels.end(),a.at("levelId"))==c.uiSourceLevels.end(),"UI 포탈은 모든 적용 레벨과 다른 목적지가 필요합니다. 적용 레벨을 명시하세요.");if(a.contains("actorId"))check(lookup(destination->at("gates"),a.at("actorId")),"도착 관문을 찾을 수 없습니다.");}
            terminal=true;
        }
        else check(false,"지원하지 않는 행동입니다.");
        ends=ends||terminal;
    }catch(const std::exception &e){throw std::runtime_error("행동 "+std::to_string(i+1)+": "+e.what());}
    return ends;
}
bool actorExpression(const Json &v,const Context &c){
    if(v.is_null())return true;if(!v.is_object())return false;auto k=v.value("kind","");
    if(k=="literal")return v.contains("value")&&v.at("value").is_null();if(k=="actor")return true;
    if(k=="parameter"){auto p=lookup(c.parameters,v.value("parameter",""));return p&&p->at("type")=="actor";}
    if(k=="variable"){auto p=variable(c,v.value("variable",""));return p&&p->at("type")=="actor";}
    if(k=="event"){auto n=v.value("field","");if(n=="actor"||n=="other")return true;if(n=="old"||n=="new"){auto p=variable(c,c.event.value("variable",""));return p&&p->at("type")=="actor";}}
    return false;
}
int expressionVersion(const Json &v,const Context &c) {
    if(v.is_null())return 7;if(!v.is_object())return 1;
    auto kind=v.value("kind","");const auto op=v.value("op","");int version=kind=="operation"&&op=="hypot"?16:kind=="operation"&&op=="overlaps"?10:kind=="operation"&&(op=="length"||op=="get"||op=="contains"||op=="hasKey"||op=="sort"||op=="append"||op=="removeAt"||op=="put"||op=="delete")?8:kind=="property"?5:(kind=="parameter"||kind=="actor"||(kind=="event"&&v.value("field","")=="actor"))?3:2;
    if(kind=="property"&&v.value("property","")=="navigation.status")version=18;
    if((kind=="literal"&&v.contains("value")&&v.at("value").is_null())||(kind=="property"&&(v.value("property","")=="actor.exists"||v.value("property","")=="actor.active"))||(kind=="event"&&v.value("field","")=="other"))version=7;
    if(kind=="operation"&&(v.value("op","")=="eq"||v.value("op","")=="ne")&&v.contains("args"))for(const auto &x:v.at("args"))if(actorExpression(x,c))version=7;
    if(v.contains("target"))version=std::max(version,expressionVersion(v.at("target"),c));
    if(v.contains("args")&&v.at("args").is_array())for(const auto &child:v.at("args"))version=std::max(version,expressionVersion(child,c));
    return version;
}
int actionVersion(const Json &a,const Context &c) {
    const auto type=a.value("type","");int version=type=="navigate"?18:(type=="playAudio"||type=="stopAudio")?17:type=="setRespawnPoint"?16:type=="respawn"?15:type=="applyForce"?14:type=="setAngularVelocity"?13:type=="setVelocity"?12:type=="impulse"?11:type=="forEach"?8:(type=="spawn"||type=="destroy"||type=="active")?7:(type=="wait"||type=="startTask"||type=="cancelTask"||type=="tweenMove"||type=="tweenRotate")?6:(type=="call"&&a.value("scope","")=="project")?4:(type=="call"||type=="if"||type=="return")?3:1;
    for(const char *key:{"target","enabled","text","condition","value","payload","seconds"})if(a.contains(key)) {
        const auto &value=a.at(key);int required=1;
        if(value.is_array())for(const auto &axis:value)required=std::max(required,expressionVersion(axis,c));else required=expressionVersion(value,c);
        if((std::string(key)=="target"||std::string(key)=="enabled"||std::string(key)=="text"||type=="move"||type=="rotate")&&required>=2)required=std::max(required,3);
        if(std::string(key)=="payload")required=std::max(required,2);version=std::max(version,required);
    }
    if(type=="call"||type=="startTask")for(const auto &argument:a.at("arguments"))version=std::max(version,expressionVersion(argument.at("value"),c));
    if(type=="if")for(const char *key:{"then","else"})for(const auto &child:a.at(key))version=std::max(version,actionVersion(child,c));
    if(type=="forEach")for(const auto &child:a.at("actions"))version=std::max(version,actionVersion(child,c));return version;
}
bool stateMachineID(const std::string &value) {
    return !value.empty()&&value.size()<=16&&std::all_of(value.begin(),value.end(),[](unsigned char c){return (c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='_'||c=='-';});
}
void validateStateMachineRule(const Json &event,const Json &conditions,const Json &actions,const Context &base) {
    check(event.is_object()&&event.contains("type")&&event.at("type").is_string(),"상태 머신 이벤트를 확인하세요.");
    check(lookup(base.catalog.value("events",Json::array()),event.at("type")),"상태 머신 이벤트 종류를 찾을 수 없습니다.");
    Json rule={{"event",event},{"conditions",conditions},{"actions",actions}};
    Context context=base;context.event=event;
    valid(validateRule(rule,context));
    valid(validateActions(actions,context));
}
void validateStateMachines(const Json &machines,const Context &base,size_t authoredRuleCount) {
    check(machines.is_array()&&machines.size()<=16,"상태 머신은 16개까지입니다.");
    std::set<std::string> machineIDs,variables;size_t compiledRules=0;
    for(const auto &machine:machines) {
        check(machine.is_object()&&machine.contains("id")&&machine.at("id").is_string()&&stateMachineID(machine.at("id")),"상태 머신 ID는 영문·숫자·밑줄·하이픈 1~16자여야 합니다.");
        const auto id=machine.at("id").get<std::string>();
        check(machineIDs.insert(id).second,"상태 머신 ID가 중복됐습니다.");
        check(machine.contains("name")&&machine.at("name").is_string()&&length(machine.at("name"))<=80&&nonblank(machine.at("name")),"상태 머신 이름은 공백이 아닌 1~80자여야 합니다.");
        check(machine.contains("variable")&&machine.at("variable").is_string(),"상태 머신 상태 변수를 지정하세요.");
        const auto variableID=machine.at("variable").get<std::string>();const auto *stateVariable=variable(base,variableID);
        check(stateVariable&&stateVariable->value("type","")=="string"&&!stateVariable->contains("typeSchema")&&stateVariable->value("options",Json::array()).is_array()&&!stateVariable->value("options",Json::array()).empty(),"상태 머신에는 문자열 선택 변수 하나가 필요합니다.");
        check(variables.insert(variableID).second,"상태 변수를 여러 상태 머신에서 공유할 수 없습니다.");
        check(machine.contains("states")&&machine.at("states").is_array()&&machine.at("states").size()>=2&&machine.at("states").size()<=64,"상태 머신은 상태 2~64개가 필요합니다.");
        check(machine.contains("transitions")&&machine.at("transitions").is_array()&&machine.at("transitions").size()<=128,"상태 머신 전이는 128개까지입니다.");
        check(machine.contains("initial")&&machine.at("initial").is_string(),"초기 leaf 상태를 지정하세요.");
        std::map<std::string,Json> states;std::map<std::string,std::vector<std::string>> children;
        for(const auto &state:machine.at("states")) {
            check(state.is_object()&&state.contains("id")&&state.at("id").is_string()&&stateMachineID(state.at("id"))&&state.contains("name")&&state.at("name").is_string()&&length(state.at("name"))<=80&&nonblank(state.at("name")),"상태 ID·이름을 확인하세요.");
            const auto stateID=state.at("id").get<std::string>();
            check(!states.count(stateID),"상태 ID가 중복됐습니다.");
            check(state.contains("parentId")&&state.at("parentId").is_string()&&state.contains("onEnter")&&state.at("onEnter").is_array()&&state.at("onEnter").size()<=32&&state.contains("onExit")&&state.at("onExit").is_array()&&state.at("onExit").size()<=32,"상태 부모·진입·종료 행동을 확인하세요.");
            states.emplace(stateID,state);
        }
        for(const auto &[stateID,state]:states) {
            const auto parent=state.at("parentId").get<std::string>();
            if(!parent.empty()) {check(states.count(parent)&&parent!=stateID,"상태 부모를 찾을 수 없습니다.");children[parent].push_back(stateID);}
        }
        auto path=[&](const std::string &target) {
            std::vector<std::string> result;std::set<std::string> visited;std::string cursor=target;
            while(!cursor.empty()) {
                check(states.count(cursor)&&visited.insert(cursor).second,"상태 계층에 순환 또는 없는 ID가 있습니다.");
                result.push_back(cursor);check(result.size()<=8,"상태 계층은 8단계까지입니다.");
                cursor=states.at(cursor).at("parentId").get<std::string>();
            }
            std::reverse(result.begin(),result.end());return result;
        };
        std::vector<std::string> leaves;
        for(const auto &[stateID,state]:states) {path(stateID);if(children[stateID].empty())leaves.push_back(stateID);}
        const auto initial=machine.at("initial").get<std::string>();
        check(leaves.size()>=2&&std::find(leaves.begin(),leaves.end(),initial)!=leaves.end(),"초기 상태는 leaf여야 하며 leaf 상태는 두 개 이상이어야 합니다.");
        check(stateVariable->at("initial").is_string()&&stateVariable->at("initial")==initial,"상태 변수 초기값은 머신의 초기 상태와 같아야 합니다.");
        std::set<std::string> optionSet;
        for(const auto &option:stateVariable->at("options")){check(option.is_string()&&optionSet.insert(option.get<std::string>()).second,"상태 변수 선택지는 중복 없는 문자열이어야 합니다.");}
        check(optionSet.size()==leaves.size()&&std::all_of(leaves.begin(),leaves.end(),[&](const auto &leaf){return optionSet.count(leaf);}),"상태 변수 선택지는 leaf 상태 ID와 정확히 일치해야 합니다.");

        auto stateCondition=[&](const std::string &leaf){return Json{{"variable",variableID},{"op","eq"},{"value",{{"kind","literal"},{"value",leaf}}}};};
        Json initialActions=Json::array();for(const auto &stateID:path(initial))for(const auto &action:states.at(stateID).at("onEnter"))initialActions.push_back(action);
        if(!initialActions.empty()) {++compiledRules;validateStateMachineRule(Json{{"type","start"}},Json::array({stateCondition(initial)}),initialActions,base);}
        std::set<std::string> transitionIDs;
        for(const auto &transition:machine.at("transitions")) {
            check(transition.is_object()&&transition.contains("id")&&transition.at("id").is_string()&&stateMachineID(transition.at("id"))&&transition.at("id")!="initial"&&transition.contains("name")&&transition.at("name").is_string()&&length(transition.at("name"))<=80&&nonblank(transition.at("name")),"전이 ID·이름을 확인하세요.");
            check(transitionIDs.insert(transition.at("id").get<std::string>()).second,"전이 ID가 중복됐습니다.");
            check(transition.contains("priority")&&transition.at("priority").is_number_integer(),"전이 우선순위는 정수여야 합니다.");
            const double priority=transition.at("priority").get<double>();check(std::isfinite(priority)&&priority>=0&&priority<=32767,"전이 우선순위는 0~32767이어야 합니다.");
            check(transition.contains("from")&&transition.at("from").is_string()&&states.count(transition.at("from"))&&transition.contains("to")&&transition.at("to").is_string()&&states.count(transition.at("to"))&&children[transition.at("to")].empty(),"전이 from/to 상태를 확인하세요. to는 leaf여야 합니다.");
            check(transition.contains("event")&&transition.at("event").is_object()&&transition.contains("conditions")&&transition.at("conditions").is_array()&&transition.at("conditions").size()<=16&&transition.contains("actions")&&transition.at("actions").is_array()&&transition.at("actions").size()<=32,"전이 이벤트·조건·행동을 확인하세요.");
            for(const auto &leaf:leaves) {
                const auto from=transition.at("from").get<std::string>();bool included=false;for(const auto &ancestor:path(leaf))if(ancestor==from){included=true;break;}if(!included)continue;
                const auto fromPath=path(leaf),toPath=path(transition.at("to"));size_t common=0;while(common<fromPath.size()&&common<toPath.size()&&fromPath[common]==toPath[common])++common;if(leaf==transition.at("to")&&common>0)--common;
                Json actions=Json::array();for(size_t i=fromPath.size();i>common;--i)for(const auto &action:states.at(fromPath[i-1]).at("onExit"))actions.push_back(action);
                for(const auto &action:transition.at("actions"))actions.push_back(action);
                actions.push_back(Json{{"type","set"},{"variable",variableID},{"value",{{"kind","literal"},{"value",transition.at("to")}}}});
                for(size_t i=common;i<toPath.size();++i)for(const auto &action:states.at(toPath[i]).at("onEnter"))actions.push_back(action);
                Json conditions=Json::array({stateCondition(leaf)});for(const auto &condition:transition.at("conditions"))conditions.push_back(condition);
                ++compiledRules;validateStateMachineRule(transition.at("event"),conditions,actions,base);
            }
        }
    }
    check(compiledRules+authoredRuleCount<=128,"상태 머신 전개 후 규칙은 128개까지입니다.");
}
}
Context withPrefabInputs(Context c,const Json &inputs) {
    c.prefabInputs=inputs;if(c.projectFunction)return c;
    for(auto v:inputs.value("variables",Json::array())) {v["scope"]="binding";v["initial"]=v.at("type")=="number"?Json(0):v.at("type")=="boolean"?Json(false):v.at("type")=="actor"?Json():Json("");if(!variable(c,"binding:"+v.at("id").get<std::string>()))c.variables.push_back(v);}
    for(const auto &input:inputs.value("signals",Json::array())){auto name="binding:"+input.at("id").get<std::string>();if(!lookup(c.signals,name,"name"))c.signals.push_back(Json{{"name",name},{"type",input.at("type")}});}
    return c;
}
const Json *resolveFunction(const Context &c,const Json &call){if(call.contains("scope")&&call.at("scope")!="project")return nullptr;return lookup(call.contains("scope")?c.projectFunctions:c.functions,call.value("function",""));}
Context functionContext(Context c,const Json &f,bool project){c.projectFunction=project;if(project){c.variables=Json::array();c.signals=Json::array();c.objects=Json::array();c.functions=Json::array();c.prefabInputs=Json::object();}c.function=true;c.event=Json::object();c.parameters=f.at("parameters");c.returnType=f.at("returnType");c.returnSchema=f.value("returnSchema",Json());for(auto v:f.at("locals")){v["scope"]="local";c.variables.push_back(v);}return c;}
std::string validateParameter(const Json &p) {
    try {auto type=p.at("type").get<std::string>();check(type=="number"||type=="boolean"||type=="string"||type=="actor"||type=="array"||type=="map"||type=="record","지원하지 않는 인자 종류입니다.");if(type=="array"||type=="map"||type=="record"){check(p.contains("typeSchema"),"복합 인자에는 typeSchema가 필요합니다.");valid(collectionaction::validateDescriptor(p.at("typeSchema"),type));}else check(!p.contains("typeSchema"),"typeSchema는 복합 인자에만 지정할 수 있습니다.");
        check(!p.contains("requiresCollision")||(type=="actor"&&p.at("requiresCollision").is_boolean()),"충돌체 필요 옵션은 액터 인자의 참/거짓 값입니다.");requirements(p);return "";
    }catch(const std::exception &e){return e.what();}
}
std::string validateActor(const Json &v,const Context &c,bool requireCollision,const Json &required,bool nullable) {
    try {valid(validate(v,"actor",c));
        if(v.is_null()||(v.is_object()&&v.value("kind","")=="literal"&&v.at("value").is_null())){check(nullable&&!requireCollision&&required.empty(),"이 대상에는 살아 있는 액터가 필요합니다. 없음은 사용할 수 없습니다.");return "";}
        if(v.value("kind","")=="variable"||(v.value("kind","")=="event"&&(v.value("field","")=="other"||v.value("field","")=="old"||v.value("field","")=="new")))return "";
        auto kind=v.at("kind").get<std::string>();const Json *source=nullptr;bool parameter=kind=="parameter";
        if(parameter)source=lookup(c.parameters,v.at("parameter"));
        else {check(kind=="actor"||(kind=="event"&&v.at("field")=="actor"),"대상 액터 값을 선택하세요.");std::string target=kind=="actor"?v.at("actor").get<std::string>():c.event.value("source","");source=lookup(c.objects,target);}
        check(source!=nullptr,"대상 액터를 찾을 수 없습니다.");
        check(!requireCollision||(parameter?parameterCollision(*source):collision(*source)),"이 인자 또는 행동에는 충돌체가 있는 액터가 필요합니다. 인자의 충돌체 필요 또는 collider/controller 조건을 확인하세요.");
        auto available=capabilities(*source,parameter);check(required.is_array(),"필요한 기능 목록을 확인하세요.");
        for(const auto &item:required){auto name=item.get<std::string>();check(Requirements.count(name)&&available.count(name),"대상 액터에 필요한 기능을 보장해야 합니다: "+name);}
        return "";
    }catch(const std::exception &e){return e.what();}
}
std::string validateField(const Json &v,const Json &f,const Context &c) {
    try {auto type=f.value("type","string");if(type=="enum")type="string";
        if(f.value("literalOnly",false))check(type=="actor"?v.is_null():(v.is_boolean()||v.is_number()||v.is_string()),"액터 초기값은 없음(null), 다른 초기값은 직접 입력 상수여야 합니다.");
        if(type=="actor")return validateActor(f.value("strictActor",false)?v:actorValue(v),c,f.value("requiresCollision",false),f.value("requires",Json::array()),f.value("nullable",f.value("key","")!="target"));
        const bool text=f.value("key","")=="text"&&f.value("maxLength",160)>160;
        if(text&&v.is_string()){auto s=v.get<std::string>();check(length(s)<=240&&s.find_first_not_of(" \r\n\t")!=std::string::npos,"직접 문구는 공백이 아닌 1~240자입니다.");return "";}
        valid(validate(v,type,c,f.value("options",Json::array())));auto n=literal(v);
        if(text&&n&&n->is_string())check(n->get<std::string>().find_first_not_of(" \r\n\t")!=std::string::npos,"표시할 계산 문구는 공백만일 수 없습니다.");
        if(n&&n->is_number())check(n->get<double>()>=f.value("min",-1e6)&&n->get<double>()<=f.value("max",1e6),"직접 값의 허용 숫자 범위를 확인하세요.");return "";
    }catch(const std::exception &e){return e.what();}
}
std::string validateSpawn(const Json &a,const Context &c) {
    try {
        const std::set<std::string> fields={"type","prefabId","bindings","parent","active","transform","result"};
        check(a.is_object()&&a.at("type")=="spawn","프리팹 생성 행동을 확인하세요.");
        for(auto it=a.begin();it!=a.end();++it)check(fields.count(it.key()),"공개 생성에서 지원하지 않는 필드입니다: "+it.key());
        auto prefab=lookup(c.prefabs,a.at("prefabId"));check(prefab,"생성할 프리팹 원본을 찾을 수 없습니다.");
        const auto objectCount=c.uiAction?prefab->at("objectCount").get<size_t>():prefab->at("objects").size();
        check(objectCount>=1&&objectCount<=64,"생성 원본은 1~64개 액터입니다.");
        const auto &inputs=prefab->at("inputs"),&bindings=a.at("bindings");check(bindings.is_object()&&bindings.size()==4,"네 종류의 생성 입력 연결이 필요합니다.");
        size_t count=0;
        for(const auto *kind:{"actors","variables","signals","portals"}) {
            const auto &declared=inputs.at(kind),&supplied=bindings.at(kind);count+=declared.size();
            check(supplied.is_object()&&supplied.size()==declared.size(),std::string(kind)+" 입력 개수가 원본과 다릅니다. 기존 연결을 확인하세요.");
            check(!c.projectFunction||std::string(kind)=="actors"||declared.empty(),"공용 함수는 지속 변수·신호·포탈 입력이 없는 프리팹만 생성할 수 있습니다.");
            for(const auto &d:declared) {
                const auto key=d.at("id").get<std::string>();check(supplied.contains(key),"필수 생성 입력이 없습니다: "+key);const auto &v=supplied.at(key);
                if(std::string(kind)=="actors")valid(validateActor(v,c,false,d.value("requires",Json::array()),d.value("requires",Json::array()).empty()));
                else if(std::string(kind)=="variables") {
                    check(v.is_string()&&v.get<std::string>().rfind("local:",0)!=0,"변수 입력에는 함수 지역값 대신 지속 변수를 연결하세요.");auto target=variable(c,v);check(target,"연결할 지속 변수가 없습니다.");
                    check(target->at("type")==d.at("type")&&target->value("options",Json::array())==d.value("options",Json::array()),"변수 입력의 타입·문자열 선택지가 다릅니다.");
                } else if(std::string(kind)=="signals") {
                    check(v.is_string()&&length(v.get<std::string>())<=80&&nonblank(v),"신호 연결은 공백이 아닌 1~80자 이름입니다.");auto target=lookup(c.signals,v,"name");
                    check((target?target->value("type",""):"none")==d.at("type"),"신호 입력의 데이터 종류가 다릅니다.");
                    check(!c.uiAction||(c.uiExplicitLevels&&target),"UI 생성 신호는 명시한 모든 적용 레벨에 공개 선언이 필요합니다.");
                    if(v.get<std::string>().rfind("binding:",0)==0&&!c.prefabInputs.empty())check(target,"선언하지 않은 외부 신호 입력입니다.");
                } else {
                    check(v.is_object()&&v.contains("levelId")&&v.size()==(v.contains("actorId")?2:1),"포탈 입력 필드를 확인하세요.");
                    auto level=v.at("levelId").get<std::string>();
                    check(!c.uiAction||(c.uiExplicitLevels&&std::find(c.uiSourceLevels.begin(),c.uiSourceLevels.end(),level)==c.uiSourceLevels.end()),"UI 생성 포탈은 모든 적용 레벨과 다른 목적지가 필요합니다. 적용 레벨을 명시하세요.");
                    if(level.rfind("binding:",0)==0){check(c.prefabInputs.contains("portals")&&lookup(c.prefabInputs.at("portals"),level.substr(8)),"선언한 포탈 입력을 선택하세요.");check(!v.contains("actorId"),"포탈 입력에는 도착 액터를 덧붙일 수 없습니다.");}
                    else {check(c.prefabInputs.empty(),"프리팹 원본은 선언한 포탈 입력만 연결할 수 있습니다.");auto destination=lookup(c.levels,level);check(destination&&level!=c.levelId,"다른 목적지 레벨을 선택하세요.");if(v.contains("actorId"))check(lookup(destination->at("gates"),v.at("actorId")),"도착 관문을 찾을 수 없습니다.");}
                }
            }
        }
        check(count<=32,"생성 대상 프리팹의 전체 입력은 32개까지입니다. 정적 배치 원본은 종류별 한도를 유지합니다.");
        auto parent=a.value("parent",Json());valid(validateActor(parent,c,false,Json::array(),true));
        if(a.contains("active"))valid(validate(a.at("active"),"boolean",c));
        if(a.contains("result")){auto slot=variable(c,a.at("result"));check(slot&&slot->at("type")=="actor","생성 결과는 액터 변수·지역값에 저장하세요.");}
        if(a.contains("transform")) {
            const auto &t=a.at("transform");check(t.is_object(),"루트 변환을 확인하세요.");
            for(auto it=t.begin();it!=t.end();++it) {
                auto key=it.key();check(key=="position"||key=="rotation"||key=="scale"||key=="scale3","지원하지 않는 루트 변환입니다.");
                auto list=key=="scale"?Json::array({it.value()}):it.value();check(list.is_array()&&list.size()==(key=="scale"?1:3),"변환은 XYZ 세 값 또는 단일 배율입니다.");
                for(size_t axis=0;axis<list.size();++axis) {double low=key=="position"?-64:key=="rotation"?-360:key=="scale"?.2:.05,high=key=="position"?64:key=="rotation"?360:key=="scale"?4:20;
                    auto constant=literal(parent);if(key=="position"&&axis==1&&constant&&constant->is_null()){low=0;high=12;}
                    valid(validateField(list[axis],Json{{"type","number"},{"min",low},{"max",high}},c));
                }
            }
        }
        return "";
    }catch(const std::exception &e){return e.what();}
}
std::string validateActions(const Json &list,const Context &c,bool requireReturn){try{unsigned count=0;bool ends=actions(list,c,1,count,true);check(!requireReturn||ends,"반환값 있는 함수는 모든 정상 종료 경로에 결과 반환이 필요합니다.");return "";}catch(const std::exception &e){return e.what();}}
std::string validateLogic(const Json &logic,const Context &base) {
    try {
        Context c=base;c.variables=logic.at("variables");c.signals=logic.value("signals",Json::array());c.functions=logic.value("functions",Json::array());c.function=false;c.projectFunction=false;c.parameters=Json::array();
        check(c.variables.is_array()&&c.variables.size()<=128,"변수는 128개까지입니다.");std::set<std::string> variableIDs;
        for(const auto &v:c.variables){named(v);auto scope=v.at("scope").get<std::string>(),type=v.at("type").get<std::string>();check(scope=="game"||scope=="level"||scope=="entity","변수 범위를 확인하세요.");check(type=="actor"||type=="number"||type=="boolean"||type=="string"||type=="array"||type=="map"||type=="record","변수 자료형을 확인하세요.");check(variableIDs.insert(ref(v)).second,"변수 ID가 중복됩니다.");check(v.contains("initial"),"변수 초기값을 명시하세요.");if(type=="actor"){check(v.at("initial").is_null()&&!v.contains("options")&&!v.contains("typeSchema"),"액터 초기값은 없음이며 문자열 선택지를 가질 수 없습니다.");}else if(type=="array"||type=="map"||type=="record"){check(v.contains("typeSchema")&&!v.contains("options"),"복합 변수에는 typeSchema가 필요하며 상태 선택지는 사용할 수 없습니다.");valid(collectionaction::validateInitialValue(v.at("typeSchema"),v.at("initial"),type));}else{check(!v.contains("typeSchema")&&v.at("initial").is_primitive()&&!v.at("initial").is_null(),"변수 초기값은 직접 입력 상수이며 typeSchema는 복합 변수에서만 사용합니다.");valid(validate(v.at("initial"),type,c,v.value("options",Json::array())));}}
        check(c.signals.size()<=32,"신호는 32개까지입니다.");std::set<std::string> signalNames;
        for(const auto &signal:c.signals){auto name=signal.at("name").get<std::string>();auto type=signal.at("type").get<std::string>();check(length(name)<=80&&name.find_first_not_of(" \t\r\n")!=std::string::npos&&signalNames.insert(name).second,"신호 이름은 중복 없이 공백이 아닌 1~80자입니다.");check(type=="number"||type=="string"||type=="boolean","신호 자료형을 확인하세요.");}
        c=withPrefabInputs(std::move(c),base.prefabInputs);
        check(c.projectFunctions.is_array()&&c.projectFunctions.dump().size()<=512*1024,"프로젝트 공용 함수는 UTF-8 512 KiB까지입니다.");
        for(const auto *definitions:{&c.functions,&c.projectFunctions}){
        check(definitions->is_array()&&definitions->size()<=32,"함수는 범위별 32개까지입니다.");std::set<std::string> ids;
        for(const auto &f:*definitions){named(f);check(ids.insert(f.at("id")).second,"함수 ID가 중복됐습니다.");check(f.at("parameters").size()<=8&&f.at("locals").size()<=8,"함수 인자와 지역 변수는 각각 8개까지입니다.");
            for(auto key:{"parameters","locals"}){std::set<std::string> names;for(const auto &p:f.at(key)){named(p);check(names.insert(p.at("id")).second,"인자 또는 지역 변수 ID가 중복됐습니다.");auto t=p.at("type").get<std::string>();const bool composite=t=="array"||t=="map"||t=="record";check(t=="number"||t=="boolean"||t=="string"||t=="actor"||composite,"지원하지 않는 값 종류입니다.");if(std::string(key)=="locals"){check(!p.contains("requires")&&!p.contains("requiresCollision"),"지역 변수에는 액터 인자 조건을 지정할 수 없습니다.");if(composite){check(p.contains("typeSchema"),"복합 지역 변수에는 typeSchema가 필요합니다.");valid(collectionaction::validateInitialValue(p.at("typeSchema"),p.at("initial"),t));}else{check(!p.contains("typeSchema"),"typeSchema는 복합 지역 변수에만 지정합니다.");auto initial=p.at("initial");check(t=="actor"?initial.is_null():(initial.is_number()||initial.is_string()||initial.is_boolean()),"액터 지역 초기값은 명시적 없음이며 다른 초기값은 상수입니다.");valid(validate(initial,t,c));}}else valid(validateParameter(p));}}
            auto returns=f.at("returnType").get<std::string>();const bool compositeReturn=returns=="array"||returns=="map"||returns=="record";check(returns=="void"||returns=="number"||returns=="boolean"||returns=="string"||returns=="actor"||compositeReturn,"반환 종류를 확인하세요.");if(compositeReturn){check(f.contains("returnSchema"),"복합 반환값에는 returnSchema가 필요합니다.");valid(collectionaction::validateDescriptor(f.at("returnSchema"),returns));}else check(!f.contains("returnSchema"),"returnSchema는 복합 반환값에만 지정합니다.");}}
        for(const auto &f:c.projectFunctions){auto fc=functionContext(c,f,true);auto issue=validateActions(f.at("actions"),fc,fc.returnType!="void");check(issue.empty(),"프로젝트 공용 "+f.at("name").get<std::string>()+": "+issue);}
        for(const auto &f:c.functions){auto fc=functionContext(c,f);auto issue=validateActions(f.at("actions"),fc,fc.returnType!="void");check(issue.empty(),f.at("name").get<std::string>()+": "+issue);}
        for(const auto &rule:logic.at("rules")){c.event=rule.at("event");auto issue=validateRule(rule,c);check(issue.empty(),rule.at("name").get<std::string>()+": "+issue);valid(validateActions(rule.at("actions"),c));}
        if(logic.contains("stateMachines"))validateStateMachines(logic.at("stateMachines"),c,logic.at("rules").size());
        return "";
    }catch(const std::exception &e){return e.what();}
}
int minimumVersion(const Json &logic,const Context &base) {
    int version=logic.value("version",1);Context c=base;c.variables=logic.at("variables");
    if(!logic.value("functions",Json::array()).empty())version=std::max(version,3);
    if(!logic.value("signals",Json::array()).empty())version=std::max(version,2);
    for(const auto &v:c.variables)if(v.at("type")=="actor")version=7;else if(v.at("type")=="array"||v.at("type")=="map"||v.at("type")=="record")version=8;
    for(const auto &f:logic.value("functions",Json::array())) {
        auto fc=functionContext(c,f);if(f.at("returnType")=="actor")version=7;if(f.contains("returnSchema"))version=8;
        for(const auto &v:f.at("locals"))if(v.at("type")=="actor")version=7;else if(v.contains("typeSchema"))version=8;
        for(const auto &p:f.at("parameters"))if(p.contains("typeSchema"))version=8;
        for(const auto &p:f.at("parameters"))if(p.contains("requires"))version=std::max(version,std::find(p.at("requires").begin(),p.at("requires").end(),"tween")!=p.at("requires").end()?6:5);
        for(const auto &a:f.at("actions"))version=std::max(version,actionVersion(a,fc));
    }
    for(const auto &r:logic.at("rules")) {c.event=r.at("event");if(c.event.value("type","")=="update")version=std::max(version,14);
        for(const auto &condition:r.at("conditions")){auto v=variable(c,condition.at("variable"));if(v&&v->at("type")=="actor")version=7;version=std::max(version,expressionVersion(condition.at("value"),c));}
        for(const auto &a:r.at("actions"))version=std::max(version,actionVersion(a,c));
    }
    for(const auto &machine:logic.value("stateMachines",Json::array())) {
        for(const auto &state:machine.value("states",Json::array())) {
            c.event=Json::object();
            for(const char *key:{"onEnter","onExit"})for(const auto &a:state.value(key,Json::array()))version=std::max(version,actionVersion(a,c));
        }
        for(const auto &transition:machine.value("transitions",Json::array())) {
            c.event=transition.value("event",Json::object());if(c.event.value("type","")=="update")version=std::max(version,14);
            for(const auto &condition:transition.value("conditions",Json::array()))version=std::max(version,expressionVersion(condition.at("value"),c));
            for(const auto &a:transition.value("actions",Json::array()))version=std::max(version,actionVersion(a,c));
        }
    }
    // Older value promotions assign their historical floor directly. Restore
    // the input format floor afterward, then apply the format-9 graph floor.
    version=std::max(version,logic.value("version",1));
    if(logic.contains("stateMachines"))version=std::max(version,9);
    return version;
}
Json duplicateFunction(const Json &original,const std::string &newID,bool project) {
    auto copy=original;copy["id"]=newID;copy["name"]="함수 복사";
    std::function<void(Json&)> rewrite=[&](Json&actions){for(auto &a:actions){if((a.value("type","")=="call"||a.value("type","")=="startTask")&&a.value("function","")==original.at("id")&&(project?(a.contains("scope")&&a.at("scope")=="project"):!a.contains("scope")))a["function"]=newID;if(a.value("type","")=="if"){rewrite(a["then"]);rewrite(a["else"]);}if(a.value("type","")=="forEach")rewrite(a["actions"]);}};rewrite(copy["actions"]);return copy;
}
}
