#include "game_ui_action_model.hpp"
#include <algorithm>
#include <set>
#include <stdexcept>
namespace gameui::actions {
namespace {
using Context=behaviorui::values::Context;
const Json *find(const Json &list,const std::string &id,const char *key="id"){for(const auto &v:list)if(v.value(key,"")==id)return &v;return nullptr;}
void require(bool ok,const char *message){if(!ok)throw std::runtime_error(message);}
std::string variable(const Json &v){auto scope=v.value("scope","level");return scope+":"+(scope=="entity"?v.value("owner","")+":":"")+v.at("id").get<std::string>();}
Json signature(Json value){value.erase("name");value.erase("initial");value.erase("locals");value.erase("actions");if(value.contains("parameters"))for(auto &p:value["parameters"])p.erase("name");return value;}
template<class List,class Key>Json common(const std::vector<Context> &levels,List list,Key key){
    Json result=Json::array();for(const auto &v:list(levels.front())){
        bool ok=true;for(size_t i=1;i<levels.size()&&ok;++i){const Json *match=nullptr;for(const auto &other:list(levels[i]))if(key(other)==key(v)){match=&other;break;}ok=match&&signature(*match)==signature(v);}
        if(ok)result.push_back(v);
    }return result;
}
Json commonFunctions(const std::vector<Context> &levels){
    Json out=Json::array();for(auto f:levels.front().functions){bool ok=true;
        for(size_t i=1;i<levels.size()&&ok;++i){const auto *other=find(levels[i].functions,f.at("id"));if(!other||other->at("returnType")!=f.at("returnType")||other->at("parameters").size()!=f.at("parameters").size()){ok=false;break;}
            for(auto &p:f["parameters"]){const auto *q=find(other->at("parameters"),p.at("id"));if(!q||q->at("type")!=p.at("type")){ok=false;break;}
                std::set<std::string> requirements;for(const auto &v:p.value("requires",Json::array()))requirements.insert(v);for(const auto &v:q->value("requires",Json::array()))requirements.insert(v);
                if(!requirements.empty())p["requires"]=requirements;
                if(p.value("requiresCollision",false)||q->value("requiresCollision",false))p["requiresCollision"]=true;
            }
        }if(ok)out.push_back(std::move(f));
    }return out;
}
}
const std::vector<std::pair<std::string,std::string>> &intents(){static const std::vector<std::pair<std::string,std::string>> values={{"newGame","새 게임"},{"pause","일시 정지"},{"resume","재개"},{"restart","재시작"},{"returnToTitle","타이틀 복귀"}};return values;}
Contexts contexts(const Json &state,const Json &screen){
    const auto &data=state.at("gameUIActionContext");
    require(data.at("version")==1&&data.at("actionVersion")==7,"지원하지 않는 UI 행동 문맥입니다.");
    require(data.at("projectRevision")==state.at("projectRevision"),"행동 참조 목록이 오래되었습니다. 최신 상태를 불러오세요.");
    const auto &selected=screen.at("levels"),&all=data.at("levels");require(selected.is_array()&&all.is_array()&&!all.empty(),"적용 레벨 목록을 확인하세요.");
    std::set<std::string> ids;for(const auto &id:selected)require(id.is_string()&&ids.insert(id.get<std::string>()).second&&find(all,id),"화면 적용 레벨이 없거나 중복되었습니다.");
    Contexts out;Json sources=Json::array();for(const auto &l:all)if(ids.empty()||ids.count(l.at("id")))sources.push_back(l.at("id"));
    if(data.contains("uiScreens")&&data.at("uiScreens").is_array())for(const auto &target:data.at("uiScreens")){
        if(target.value("role","")!="pause"||!target.value("modal",false)||!target.contains("levels")||!target.at("levels").is_array())continue;
        const auto &targetLevels=target.at("levels");bool applies=true;
        if(ids.empty())applies=targetLevels.empty();
        else for(const auto &id:ids)if(!targetLevels.empty()&&std::find(targetLevels.begin(),targetLevels.end(),id)==targetLevels.end()){applies=false;break;}
        if(applies)out.screenTargets.push_back(target);
    }
    for(const auto &l:all){if(!ids.empty()&&!ids.count(l.at("id")))continue;
        Context c;c.uiAction=true;c.uiExplicitLevels=!ids.empty();c.uiSourceLevels=sources;c.catalog=data.at("catalog");c.event=Json::object();c.levelId=l.at("id");
        for(const auto &asset:data.value("audioAssets",Json::array()))if(asset.value("kind","")=="audio"){c.audioAssets.push_back(asset.value("id",""));c.audioAssetOptions.push_back(asset);}
        c.variables=Json::array();for(const auto &v:l.at("logic").at("variables"))if(c.uiExplicitLevels||v.at("scope")=="game")c.variables.push_back(v);
        c.signals=c.uiExplicitLevels?l.at("logic").at("signals"):Json::array();c.functions=c.uiExplicitLevels?l.at("logic").at("functions"):Json::array();c.objects=c.uiExplicitLevels?l.at("scene").at("objects"):Json::array();
        c.projectFunctions=data.at("projectFunctions");c.prefabs=data.at("prefabs");c.levels=Json::array();
        if(c.uiExplicitLevels)for(const auto &destination:all)if(std::find(sources.begin(),sources.end(),destination.at("id"))==sources.end())c.levels.push_back({{"id",destination.at("id")},{"name",destination.at("name")},{"gates",destination.at("gates")}});
        out.levels.push_back(std::move(c));out.names.push_back(l.value("name",l.at("id").get<std::string>()));
    }
    require(!out.levels.empty(),"화면 적용 레벨을 찾을 수 없습니다.");out.choices=out.levels.front();
    out.choices.variables=common(out.levels,[](const Context &c)->const Json&{return c.variables;},variable);
    out.choices.signals=common(out.levels,[](const Context &c)->const Json&{return c.signals;},[](const Json &v){return v.at("name").get<std::string>();});
    out.choices.functions=commonFunctions(out.levels);
    out.choices.objects=Json::array();
    for(const auto &o:out.levels.front().objects){
        auto id=o.at("id").get<std::string>();bool found=true;for(const auto &c:out.levels)found&=find(c.objects,id)!=nullptr;if(!found)continue;
        // Chooser-only capability intersection. The real public objects above
        // remain authoritative for final per-level validation (parent/ranges).
        Json caps=Json::array(),actor={{"kind","actor"},{"actor",id}};
        for(const auto *cap:{"body","render","collider","trigger","controller","tween"}){
            bool supported=true;for(const auto &c:out.levels)supported&=behaviorui::values::validateActor(actor,c,false,Json::array({cap})).empty();if(supported)caps.push_back(cap);
        }
        Json chooser={{"id",id},{"name",o.value("name",id)},{"type","actor"},{"_prefabInput",true}};if(!caps.empty())chooser["requires"]=caps;
        bool collision=true;for(const auto &c:out.levels)collision&=behaviorui::values::validateActor(actor,c,true).empty();
        // Collision and the collider capability are distinct for legacy bodies.
        chooser["_uiCollision"]=collision;
        out.choices.objects.push_back(std::move(chooser));
    }
    return out;
}
std::string validate(const Json &click,const Contexts &c){
    try{
        if(click.is_null())return {};
        require(click.is_object()&&(click.size()==2||(click.value("kind","")=="branch"&&click.size()==4)),"버튼은 전용 동작 또는 행동 목록 하나만 지정하세요.");
        const auto kind=click.at("kind").get<std::string>();
        if(kind=="intent"){require(click.contains("intent")&&click.at("intent").is_string(),"게임 흐름 동작을 선택하세요.");const auto id=click.at("intent").get<std::string>();require(std::any_of(intents().begin(),intents().end(),[&](const auto &v){return v.first==id;}),"지원하지 않는 게임 흐름 동작입니다.");return {};}
        if(kind=="screen"){require(click.size()==2&&click.contains("screenId")&&click.at("screenId").is_string(),"대화 페이지를 선택하세요.");const auto id=click.at("screenId").get<std::string>();require(std::any_of(c.screenTargets.begin(),c.screenTargets.end(),[&](const Json &v){return v.value("id","")==id;}),"적용 레벨에서 사용할 수 있는 모달 대화 페이지를 선택하세요.");return {};}
        if(kind=="branch"){
            require(click.size()==4&&click.contains("variable")&&click.at("variable").is_string()&&click.contains("trueScreenId")&&click.at("trueScreenId").is_string()&&click.contains("falseScreenId")&&click.at("falseScreenId").is_string(),"조건 분기 변수와 참·거짓 대화 페이지를 선택하세요.");
            const auto variableRef=click.at("variable").get<std::string>();
            const auto slot=std::find_if(c.choices.variables.begin(),c.choices.variables.end(),[&](const Json &value){return variable(value)==variableRef;});
            require(slot!=c.choices.variables.end()&&slot->value("type","")=="boolean"&&slot->value("scope","")!="entity","조건 분기에는 적용 레벨 모두에 선언된 boolean 변수가 필요합니다.");
            const auto yes=click.at("trueScreenId").get<std::string>(),no=click.at("falseScreenId").get<std::string>();
            require(yes!=no,"참·거짓 조건은 서로 다른 대화 페이지를 선택해야 합니다.");
            for(const auto &target:{yes,no})require(std::any_of(c.screenTargets.begin(),c.screenTargets.end(),[&](const Json &v){return v.value("id","")==target;}),"적용 레벨에서 사용할 수 있는 모달 대화 페이지를 선택하세요.");
            return {};
        }
        require(kind=="actions"&&click.contains("actions"),"버튼 동작 종류를 선택하세요.");
        for(size_t i=0;i<c.levels.size();++i){auto error=behaviorui::values::validateActions(click.at("actions"),c.levels[i]);if(!error.empty())return c.names[i]+": "+error;}
        return {};
    }catch(const std::exception &e){return e.what();}
}
std::string validateScreen(const Json &screen,const Json &state){
    try{bool has=false;for(const auto &node:screen.at("nodes"))has|=node.contains("onClick");if(!has)return {};auto c=contexts(state,screen);for(const auto &node:screen.at("nodes"))if(node.contains("onClick")){auto issue=validate(node.at("onClick"),c);if(!issue.empty())return node.value("name",node.at("id").get<std::string>())+": "+issue;}return {};}catch(const std::exception &e){return e.what();}
}
}
