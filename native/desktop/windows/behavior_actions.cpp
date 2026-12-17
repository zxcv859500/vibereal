#include "behavior_actions.hpp"
#include "../shared/collection_action_model.hpp"

namespace behaviorui {
using namespace forms;
namespace {
Json initial(const std::string &type){return type=="boolean"?Json(false):type=="number"?Json(0):type=="actor"?Json():Json("");}
Json valueField(const std::string &type,const char *key="value",const char *label="값") {
    auto f=spec(key,label,type.c_str());f["expression"]=true;if(type=="string"){f["maxLength"]=160;f["allowEmpty"]=true;}return f;
}
void preserveOption(Json &options,const std::string &selected) {
    if(selected.empty())return;
    for(const auto &item:options)if((item.is_object()?item.value("value",std::string()):item.get<std::string>())==selected)return;
    options.push_back(option(selected,"확인 필요 · "+selected));
}
Json variableChoices(const Json &variables,const std::function<bool(const Json &)> &matches,const std::string &selected) {
    Json options=Json::array();
    for(const auto &v:variables)if(matches(v))options.push_back(option(variableRef(v),v.value("name",v.value("id",std::string()))+" · "+variableRef(v)));
    preserveOption(options,selected);return options;
}
bool editForEach(Environment &env,HWND owner,const values::Context &context,Json &item) {
    Json next=item.is_object()&&item.value("type","")=="forEach"?item:Json{{"type","forEach"},{"actions",Json::array()}};
    if(!next.contains("actions"))next["actions"]=Json::array();
    const auto current=next.value("variable",std::string());
    auto sources=variableChoices(context.variables,[](const Json &v){return v.value("type","")=="array"||v.value("type","")=="map";},current);
    if(sources.empty())throw std::runtime_error("먼저 descriptor가 있는 배열·맵 변수를 만드세요.");
    auto sourceField=spec("variable","순회 배열·맵 변수","enum");sourceField["options"]=sources;
    Json sourceValues=Json::object();if(!current.empty())sourceValues["variable"]=current;
    Properties sourceForm(env,owner,L"컬렉션 순회 대상",Json::array({sourceField}),sourceValues,
        L"값 변수는 원소 자료형과 같은 선언 변수를 사용합니다. 인덱스는 0부터 시작합니다.",L"다음");
    if(!sourceForm.run())return false;
    const auto sourceRef=sourceForm.result.at("variable").get<std::string>();
    const auto source=collectionaction::findVariable(context.variables,sourceRef);
    if(!source)throw std::runtime_error("순회할 배열·맵 변수를 찾을 수 없습니다.");
    const auto element=collectionaction::elementDescriptor(*source);
    if(!element)throw std::runtime_error("순회 대상의 typeSchema를 확인하세요.");
    auto itemOptions=variableChoices(context.variables,[&](const Json &v){return collectionaction::descriptorMatchesVariable(*element,v);},next.value("itemVariable",std::string()));
    auto indexOptions=variableChoices(context.variables,[](const Json &v){return v.value("type","")=="number"&&!v.contains("typeSchema");},next.value("indexVariable",std::string()));
    Json fields=Json::array();auto itemField=spec("itemVariable","원소 값 저장 변수","enum");itemField["options"]=itemOptions;fields.push_back(itemField);
    auto indexField=spec("indexVariable","0 기반 인덱스 저장 변수","enum");indexField["options"]=indexOptions;fields.push_back(indexField);
    auto firstOption=[](const Json &options){return options.empty()?std::string():options.front().value("value",std::string());};
    const auto currentItem=next.value("itemVariable",std::string()),currentIndex=next.value("indexVariable",std::string());
    Json selected={{"itemVariable",currentItem.empty()?firstOption(itemOptions):currentItem},
                   {"indexVariable",currentIndex.empty()?firstOption(indexOptions):currentIndex}};
    if(source->value("type","")=="map") {
        auto keyOptions=variableChoices(context.variables,[](const Json &v){return v.value("type","")=="string"&&!v.contains("typeSchema");},next.value("keyVariable",std::string()));
        if(keyOptions.empty())throw std::runtime_error("맵 순회에 사용할 문자열 key 변수를 먼저 선언하세요.");
        auto keyField=spec("keyVariable","맵 키 저장 변수","enum");keyField["options"]=keyOptions;fields.push_back(keyField);
        const auto currentKey=next.value("keyVariable",std::string());
        selected["keyVariable"]=currentKey.empty()?firstOption(keyOptions):currentKey;
    } else if(next.contains("keyVariable")) next.erase("keyVariable");
    if(itemOptions.empty()||indexOptions.empty())throw std::runtime_error("원소·인덱스 자료형과 맞는 변수를 먼저 선언하세요.");
    if(source->value("type","")=="map"&&!selected.contains("keyVariable"))selected["keyVariable"]="";
    Properties bindings(env,owner,L"컬렉션 순회 변수",fields,selected,
        source->value("type","")=="map"?L"map은 값·0 기반 순번과 문자열 키를 각 반복에서 갱신합니다.":L"array는 값과 0 기반 순번을 각 반복에서 갱신합니다.",L"적용");
    if(!bindings.run())return false;
    next["variable"]=sourceRef;next["itemVariable"]=bindings.result.at("itemVariable");next["indexVariable"]=bindings.result.at("indexVariable");
    if(source->value("type","")=="map")next["keyVariable"]=bindings.result.at("keyVariable");
    const auto issue=collectionaction::validateForEachBindings(next,context.variables);
    if(!issue.empty())throw std::runtime_error(issue);
    item=std::move(next);return true;
}
#include "behavior_spawn.inc"
class Call : public Modal {
    values::Context context;Json draft;bool task=false;HWND functionChoice,arguments,resultChoice=nullptr;int preservedChoice=-1;
    std::vector<std::pair<std::string,std::string>> functionIDs;std::vector<std::string> resultIDs;std::vector<std::pair<std::string,int>> rows;
    const Json *definition(){return values::resolveFunction(context,draft);}
    void refresh() {
        auto f=definition();rows.clear();SendMessageW(arguments,LB_RESETCONTENT,0,0);
        if(f)for(const auto &p:f->at("parameters")) {
            bool found=false;for(size_t i=0;i<draft["arguments"].size();++i)if(draft["arguments"][i].value("parameter","")==p.at("id")){rows.push_back({p.at("id"),int(i)});found=true;}
            if(!found)rows.push_back({p.at("id"),-1});
        }
        for(size_t i=0;i<draft["arguments"].size();++i)if(!f||!find(f->at("parameters"),draft["arguments"][i].value("parameter","")))rows.push_back({draft["arguments"][i].value("parameter",""),int(i)});
        for(const auto &[key,index]:rows) {
            auto p=f?find(f->at("parameters"),key):nullptr;
            auto label=p?wide(p->at("name"))+L" · "+typeLabel(env,p->at("type")):L"찾을 수 없는 인자 · "+wide(key);
            if(p&&p->value("requiresCollision",false))label+=L" · 충돌체 필요";
            if(p&&p->contains("requires"))label+=L" · 필요한 기능 "+display(p->at("requires"));
            label+=index<0?L" · 값 지정 필요":L" = "+values::summary(draft["arguments"][index].at("value"),context);
            SendMessageW(arguments,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));
        }
        if(!rows.empty())SendMessageW(arguments,LB_SETCURSEL,0,0);
        if(task)return;
        SendMessageW(resultChoice,CB_RESETCONTENT,0,0);resultIDs={""};SendMessageW(resultChoice,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(L"결과 버리기"));
        if(f&&f->at("returnType")!="void")for(const auto &v:context.variables)if(v.at("type")==f->at("returnType")){resultIDs.push_back(variableRef(v));auto label=wide(v.at("name"))+L" · "+wide(variableRef(v));SendMessageW(resultChoice,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));}
        auto current=draft.value("result","");auto found=std::find(resultIDs.begin(),resultIDs.end(),current);
        if(found==resultIDs.end()){resultIDs.push_back(current);auto label=L"확인 필요 · "+wide(current);SendMessageW(resultChoice,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));found=resultIDs.end()-1;}
        SendMessageW(resultChoice,CB_SETCURSEL,found-resultIDs.begin(),0);
    }
public:
    Call(Environment &env,HWND owner,values::Context c,Json value):Modal(env),context(std::move(c)),draft(std::move(value)) {
        task=draft.value("type","")=="startTask";draft["type"]=task?"startTask":"call";if(!draft.contains("arguments"))draft["arguments"]=Json::array();
        create(owner,task?L"작업 시작":L"함수 호출",780,task?680:640);
        label(L"호출할 함수",16,16,740);functionChoice=control(L"COMBOBOX",L"",CBS_DROPDOWNLIST|WS_VSCROLL|WS_TABSTOP,10,16,43,730,260);
        int selected=-1;
        auto addFunctions=[&](const Json &definitions,const std::string &scope){for(const auto &f:definitions){if(task&&f.at("returnType")!="void")continue;functionIDs.push_back({f.at("id"),scope});auto label=(scope=="project"?L"[프로젝트 공용] ":L"[현재 레벨] ")+wide(f.at("name"))+L" · "+typeLabel(env,f.at("returnType"));SendMessageW(functionChoice,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));if(f.at("id")==draft.value("function","")&&(scope=="project"?(draft.contains("scope")&&draft.at("scope")=="project"):!draft.contains("scope")))selected=int(functionIDs.size())-1;}};
        if(!context.projectFunction)addFunctions(context.functions,"");addFunctions(context.projectFunctions,"project");
        if(selected<0&&draft.contains("function")){functionIDs.push_back({draft.at("function"),""});preservedChoice=int(functionIDs.size())-1;auto label=L"확인 필요 · "+(draft.contains("scope")?display(draft.at("scope")):L"level")+L":"+wide(draft.at("function"));SendMessageW(functionChoice,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));selected=int(functionIDs.size())-1;}
        SendMessageW(functionChoice,CB_SETCURSEL,selected,0);
        label(L"인자 · 이름을 바꾸거나 순서를 바꿔도 ID 연결을 유지합니다.",16,86,730,42);arguments=list(20,16,132,730,225);
        button(L"값 편집…",30,16,370,120);button(L"선택 연결 제거",31,146,370,150);
        if(task){
            label(L"작업 이름: "+display(draft.value("name",Json()))+L" · 소유자: "+values::summary(draft.value("target",Json()),context),16,417,730,52);
            if(draft.contains("result"))button(L"잘못된 결과 연결 제거",32,16,466,220);
        }else{label(L"반환값 저장",16,419,730);resultChoice=control(L"COMBOBOX",L"",CBS_DROPDOWNLIST|WS_VSCROLL|WS_TABSTOP,21,16,446,730,220);}
        feedback=label(task?L"별도 실행을 예약하고 호출자는 계속합니다. 같은 소유자/이름은 이전 흐름을 취소합니다. 레벨 이탈·종료 시 취소되며 이미 적용한 값은 유지합니다. 인자 연결은 직접 수정할 때까지 보존합니다.":L"호출한 함수가 기다리면 이 호출 흐름도 기다립니다. 반환 후 결과를 한 번 저장합니다. 없는 인자 연결은 확인 후 직접 제거하세요.",16,task?510:490,730,task?64:54);
        button(L"취소",2,540,task?594:554);button(task?L"작업 적용":L"호출 적용",1,645,task?594:554,100);refresh();
    }
    void command(int id,int notice)override {
        if(id==2){close();return;}
        if(id==10&&notice==CBN_SELCHANGE){int index=int(SendMessageW(functionChoice,CB_GETCURSEL,0,0));if(index>=0&&index!=preservedChoice&&size_t(index)<functionIDs.size()){draft["function"]=functionIDs[index].first;if(functionIDs[index].second.empty())draft.erase("scope");else draft["scope"]=functionIDs[index].second;refresh();}return;}
        if(id==32&&task){draft.erase("result");ShowWindow(GetDlgItem(window,32),SW_HIDE);return;}
        if(id==21&&notice==CBN_SELCHANGE){int index=int(SendMessageW(resultChoice,CB_GETCURSEL,0,0));if(index>=0&&size_t(index)<resultIDs.size()){if(resultIDs[index].empty())draft.erase("result");else draft["result"]=resultIDs[index];}return;}
        if(id==30||id==31||(id==20&&notice==LBN_DBLCLK)) {
            int index=int(SendMessageW(arguments,LB_GETCURSEL,0,0));if(index<0||size_t(index)>=rows.size())return;auto [key,argIndex]=rows[index];
            if(id==31){if(argIndex>=0)draft["arguments"].erase(argIndex);refresh();return;}
            auto f=definition();auto p=f?find(f->at("parameters"),key):nullptr;if(!p)throw std::runtime_error("찾을 수 없는 인자 연결은 확인 후 제거하세요.");
            auto field=valueField(p->at("type"),"value","전달 값");if(p->at("type")=="actor"){field["options"]=context.projectFunction?Json::array():actorOptions(env,p->value("requiresCollision",false)?"collider":"");field["requiresCollision"]=p->value("requiresCollision",false);field["requires"]=p->value("requires",Json::array());field["strictActor"]=true;}
            Json value=argIndex>=0?draft["arguments"][argIndex].at("value"):initial(p->at("type"));
            // Actor arguments are typed ASTs, never legacy target strings.
            if(p->at("type")=="actor"&&value.is_null())field.erase("default");
            Properties form(env,window,wide(p->at("name")),Json::array({field}),Json{{"value",value}},L"함수 인자는 호출할 때 읽는 복사본이며 함수 안에서 수정하지 않습니다.",L"적용",&context);
            if(!form.run())return;value=form.result.at("value");if(p->at("type")=="actor"&&value.is_string())value={{"kind","actor"},{"actor",value}};
            Json entry={{"parameter",key},{"value",value}};if(argIndex>=0)draft["arguments"][argIndex]=entry;else draft["arguments"].push_back(entry);refresh();return;
        }
        if(id==1){auto issue=values::validateActions(Json::array({draft}),context);if(!issue.empty())throw std::runtime_error(issue);accepted=true;close();}
    }
    bool finish(Json &value){if(!run())return false;value=draft;return true;}
};
bool editCall(Environment &env,HWND owner,const values::Context &context,Json &item,Json value){Call form(env,owner,context,std::move(value));return form.finish(item);}
bool editReturn(Environment &env,HWND owner,const values::Context &context,Json &item,Json value) {
    if(!context.function)throw std::runtime_error("결과 반환은 함수 안에서만 사용할 수 있습니다.");
    if(context.returnType=="void"&&!value.contains("value")){item={{"type","return"}};return true;}
    auto type=context.returnType=="void"?values::typeOf(value.at("value"),context):context.returnType;if(type.empty())type="string";
    auto f=valueField(type,"value","반환할 값");if(context.returnType=="void")f["optional"]=true;
    if(value.empty()&&context.returnType!="void")value["value"]=initial(type);
    Properties form(env,owner,L"결과 반환",Json::array({f}),value,L"현재 함수만 끝냅니다. 반환값 없는 함수로 바꿨다면 기존 값을 명시적으로 제거하세요.",L"적용",&context);
    form.verify=[&](const Json &v){auto next=v;next["type"]="return";return values::validateActions(Json::array({next}),context);};
    if(!form.run())return false;auto next=form.result;next["type"]="return";
    auto issue=values::validateActions(Json::array({next}),context);if(!issue.empty())throw std::runtime_error(issue);item=next;return true;
}
}
bool editCatalogItem(Environment &env, HWND owner, const Json &definitions, const Json &variables, Json &item,
                 const wchar_t *title, const Json &signals, const Json &event, const values::Context *provided) {
    Json types = Json::array();
    for (const auto &d : definitions) if((!d.value("functionOnly",false)||(provided&&provided->function))&&(!(provided&&provided->projectFunction)||(d.at("id")!="emit"&&d.at("id")!="portal"&&d.at("id")!="impulse"&&d.at("id")!="applyForce"&&d.at("id")!="setVelocity"&&d.at("id")!="setAngularVelocity"&&d.at("id")!="respawn"&&d.at("id")!="setRespawnPoint"&&d.at("id")!="playAudio"&&d.at("id")!="stopAudio"&&d.at("id")!="navigate"))&&(!(provided&&provided->uiAction)||(d.at("id")!="stopAudio"&&d.at("id")!="navigate")))types.push_back(option(d.at("id"),d.at("label")));
    if(item.contains("type")&&!forms::find(types,item.at("type").get<std::string>(),"value"))types.push_back(option(item.at("type"),"확인 필요 · "+item.at("type").get<std::string>()));
    auto kind = spec("type","종류","enum"); kind["options"] = types;
    Properties choose(env,owner,title,Json::array({kind}),item,L"종류를 선택한 뒤 대상과 값을 설정합니다.",L"다음");
    if (!choose.run()) return false;
    const auto type = choose.result.at("type").get<std::string>();
    const auto definition = find(definitions,type);
    if (!definition) throw std::runtime_error("행동 카탈로그를 확인하세요.");
    values::Context context=provided?*provided:values::Context{env.catalog,variables,signals,event};if(!context.projectFunction&&!context.uiAction)context.objects=env.objects;
    context=authoredContext(std::move(context),env);
    Json values = item.value("type","") == type ? item : Json::object();
    if(type=="spawn"){Spawn form(env,owner,context,values);return form.finish(item);}
    if(type=="destroy"||type=="active"){
        auto target=valueField("actor","target","대상 액터");target["nullable"]=type=="destroy";target["strictActor"]=true;target["default"]=nullptr;
        Json fields=Json::array({target});if(type=="active"){auto enabled=valueField("boolean","enabled","활성 여부");enabled["default"]=true;fields.push_back(enabled);}
        Properties form(env,owner,type=="destroy"?L"대상 삭제":L"대상 활성 설정",fields,values,type=="destroy"?L"없음·이미 삭제된 대상은 무변경입니다. 자손과 관련 작업도 함께 제거합니다.":L"살아 있는 대상이 필요합니다. 부모의 활성도 반영하며 같은 값을 지정하면 무변경입니다.",L"적용",&context);
        form.verify=[&](const Json &v){auto next=values;for(auto i=v.begin();i!=v.end();++i)next[i.key()]=i.value();next["type"]=type;return values::validateActions(Json::array({next}),context);};
        if(!form.run())return false;for(auto i=form.result.begin();i!=form.result.end();++i)values[i.key()]=i.value();values["type"]=type;item=values;return true;
    }
    if(type=="startTask") {
        auto name=*find(definition->at("fields"),"name","key");name["literalString"]=true;
        auto target=*find(definition->at("fields"),"target","key");target["options"]=context.projectFunction?Json::array():actorOptions(env);
        Properties ownerForm(env,owner,L"작업 이름과 소유자",Json::array({name,target}),values,L"같은 소유자와 정확히 같은 이름의 작업을 교체합니다. 공백·대소문자도 구별하며 소유자는 직접 지정하세요.",L"다음",&context);
        if(!ownerForm.run())return false;values["name"]=ownerForm.result.at("name");values["target"]=ownerForm.result.at("target");values["type"]="startTask";
        return editCall(env,owner,context,item,values);
    }
    if(type=="call")return editCall(env,owner,context,item,values);
    if(type=="if") {
        auto f=spec("condition","조건","boolean",true);f["expression"]=true;
        Properties props(env,owner,L"조건에 따라 실행",Json::array({f}),values,L"참/거짓 갈래의 행동은 본문 트리에서 각각 편집합니다.",L"적용",&context);
        if(!props.run())return false;
        item={{"type","if"},{"condition",props.result.at("condition")},{"then",values.value("then",Json::array())},{"else",values.value("else",Json::array())}};return true;
    }
    if(type=="return")return editReturn(env,owner,context,item,values);
    std::vector<std::string> vectorKeys;
    const bool needsVariable = std::any_of(definition->at("fields").begin(),definition->at("fields").end(),[](const Json &f){ return f.value("type","") == "variable"; });
    if (needsVariable) {
        auto f = spec("variable","변수","variable");
        f["options"] = variableOptions(variables,type == "add" ? "number" : type == "toggle" ? "boolean" : "");
        Properties select(env,owner,L"변수 선택",Json::array({f}),values,L"값 종류에 맞는 변수만 선택할 수 있습니다.",L"다음");
        if (!select.run()) return false;
        values["variable"] = select.result.at("variable");
    }
    if (type == "signal" || type == "emit") {
        auto choice = spec("declared","신호","enum",""); choice["options"] = context.uiAction?Json::array():Json::array({option("","선언하지 않은 신호 · 이름 입력")});
        for (const auto &signal : signals) choice["options"].push_back(option(signal.at("name"),signal.at("name").get<std::string>()+" · "+narrow(typeLabel(env,signal.at("type")))));
        Json selected = {{"declared",find(signals,values.value("name",""),"name") ? values.value("name","") : ""}};
        Properties select(env,owner,L"신호 선택",Json::array({choice}),selected,context.uiAction?L"명시한 모든 적용 레벨에 선언된 같은 자료형의 공개 신호만 사용할 수 있습니다.":L"선언한 신호는 데이터를 전달합니다. 기존 신호는 이름만으로 보내고 받을 수 있습니다.",L"다음");
        if (!select.run()) return false;
        std::string name = select.result.at("declared");
        if (name.empty()) {
            auto f = spec("name","신호 이름","string","신호"); f["maxLength"]=80;
            Properties named(env,owner,L"신호 이름",Json::array({f}),values,L"선언하지 않은 신호에는 데이터를 붙일 수 없습니다.",L"다음");
            if (!named.run()) return false;
            name = named.result.at("name");
        }
        values["name"] = name;
    }
    if (type == "portal") {
        auto f = spec("levelId","목적지 레벨","level"); f["options"] = Json::array();
        for (const auto &level : context.uiAction?context.levels:env.state.at("levels"))
            if (context.uiAction || level.at("id") != env.state.at("activeLevelId")) f["options"].push_back(option(level.at("id"),level.value("name","레벨")));
        Properties select(env,owner,L"포탈 목적지",Json::array({f}),values,L"다른 레벨의 시작점 또는 관문으로 이동합니다.",L"다음");
        if (!select.run()) return false;
        if (values.value("levelId","") != select.result.at("levelId")) values.erase("actorId");
        values["levelId"] = select.result.at("levelId");
    }
    Json fields = Json::array();
    for (auto f : definition->at("fields")) {
        if(f.value("type","")=="vector"&&f.value("expression",false)) {
            auto key=f.at("key").get<std::string>();vectorKeys.push_back(key);
            auto original=values.value(key,f.value("default",Json::array({0,0,0})));
            if((type=="tweenMove"||type=="tweenRotate")&&values.contains(key)&&(!original.is_array()||original.size()!=3)) {
                Properties repair(env,owner,L"잘못된 XYZ 값 확인",Json::array({spec("reset","XYZ를 새로 지정","boolean",false)}),Json::object(),
                    L"기존 값이 XYZ 세 값의 배열이 아닙니다. 원본을 자동 변경하지 않습니다. 새로 지정하려면 체크한 뒤 각 축 값을 입력하세요.",L"다음");
                repair.verify=[](const Json &v){return v.at("reset")==true?std::string():"기존 값을 바꾸려면 새로 지정을 명시적으로 선택하세요.";};
                if(!repair.run())return false;original=Json::array({0,0,0});
            }
            for(int axis=0;axis<3;++axis){auto row=f;auto name=key+"_axis"+std::to_string(axis);row["key"]=name;row["type"]="number";row["label"]=f.at("label").get<std::string>()+" · "+std::string(1,"XYZ"[axis]);row["default"]=0;fields.push_back(row);if(original.is_array()&&original.size()==3)values[name]=original[axis];}
            continue;
        }
        const auto key = f.at("key").get<std::string>();
        if(type=="cancelTask"&&key=="name")f["literalString"]=true;
        if (type == "portal" && key == "actorId" && values.value("levelId","").rfind("binding:",0)==0) { values.erase("actorId"); continue; }
        if (type == "portal" && key == "actorId") f["type"] = "actor";
        const auto fieldType = f.value("type","string");
        if (fieldType == "variable" || (type == "portal" && key == "levelId") || ((type=="emit" || type=="signal") && key=="name")) continue;
        if(fieldType=="audioAsset") {
            f["type"]="enum";f["options"]=Json::array();
            const auto &assets=provided&&provided->uiAction?provided->audioAssetOptions:env.state.value("scene",Json::object()).value("assets",Json::array());
            for(const auto &asset:assets)
                if(asset.value("kind",std::string())=="audio")f["options"].push_back(option(asset.value("id",std::string()),asset.value("name",asset.value("id",std::string()))));
        }
        if (fieldType == "value") {
            const bool expression=f.value("expression",false);
            if (key=="payload") {
                auto signal=find(signals,values.value("name",""),"name");
                if(signal&&signal->value("type","")=="none")signal=nullptr;
                if (!signal && !values.contains("payload")) continue;
                std::string valueType=signal ? signal->at("type").get<std::string>() : values::typeOf(values.at("payload"),context);
                if (valueType.empty()) valueType="string";
                Json v={{"type",valueType},{"initial",valueType=="boolean"?Json(false):valueType=="number"?Json(0):Json("")}};
                f=typedValue(v,key.c_str(),signal ? "신호 데이터" : "미선언 데이터 · 제거 필요");
                f["optional"]=!signal;
            } else {
                auto v = variable(variables,values.value("variable",""));
                if (!v) throw std::runtime_error("먼저 참조할 변수를 추가하세요.");
                f = typedValue(*v,key.c_str(),f.value("label","값").c_str());
            }
            f["expression"]=expression;
        } else if (fieldType == "actor") {
            if(type=="collision"||type=="impulse"||type=="applyForce"||type=="setVelocity"||type=="setAngularVelocity")f["requiresCollision"]=true;
            if(type=="tweenMove"||type=="tweenRotate")f["requires"]=Json::array({"tween"});
            if (type == "portal" && key == "actorId") {
                f["options"] = Json::array({option("","플레이어 시작점")});
                auto level = find(context.uiAction?context.levels:env.state.at("levels"),values.value("levelId",""));
                if (level) for (const auto &gate : level->value("gates",Json::array())) f["options"].push_back(option(gate.at("id"),gate.value("name","관문")));
            } else if(context.projectFunction)f["options"]=Json::array();
            else f["options"] = actorOptions(env, type == "enter" || type == "exit" || type == "interact" ? "trigger" :
                type == "contactBegin" || type == "contactEnd" || type == "collision" ? "collider" : "", f.value("optional",false));
        }
        fields.push_back(f);
    }
    // Keep invalid fields visible to the validator when reopening the same
    // timeline action. Only an explicit kind change starts a new definition.
    const bool timeline=type=="wait"||type=="cancelTask"||type=="tweenMove"||type=="tweenRotate";
    Json next = timeline&&item.value("type","")==type?item:Json{{"type",type}};
    if (needsVariable) next["variable"] = values.at("variable");
    if (type == "portal") next["levelId"] = values.at("levelId");
    if (type == "emit" || type == "signal") next["name"] = values.at("name");
    if (!fields.empty()) {
        const bool tween=type=="tweenMove"||type=="tweenRotate";
        const auto hint=tween?L"현재 제작 로컬 값에서 보간하며 완료까지 호출 흐름이 기다립니다. 회전은 XYZ 수치 경로입니다. controller·player·crystal·hazard·동적 강체는 사용할 수 없습니다. 같은 채널의 새 변환은 이전 흐름을 취소합니다. 0초는 즉시 적용합니다.":type=="wait"?L"이 함수의 호출자까지 현재 흐름 전체가 기다립니다. 다른 규칙은 계속되며 0초도 다음 행동 틱에 재개합니다. 개별 취소가 필요하면 이름 작업으로 시작하세요. 일시 정지에는 시간이 흐르지 않고 레벨 이탈·종료 시 취소됩니다.":type=="cancelTask"?L"같은 소유자와 정확히 같은 이름의 흐름을 취소합니다. 아직 없는 작업은 아무 효과가 없습니다. 현재 변환은 유지하며 취소된 흐름의 뒤 행동·미완료 반환은 실행하지 않습니다.":L"위치·회전은 부모 기준의 절대값입니다. 부모가 없는 액터의 위치 Y는 0~12입니다. 행동은 목록 순서대로 실행합니다.";
        Properties props(env,owner,wide(definition->at("label")),fields,values,
            hint,L"적용",&context,(tween||type=="wait"||type=="cancelTask")?70:0);
        if(find(env.catalog.at("actions"),type))props.verify=[&](const Json &fields){
            auto action=next;for(auto it=fields.begin();it!=fields.end();++it)action[it.key()]=it.value();
            for(const auto &key:vectorKeys){Json axes=Json::array();for(int axis=0;axis<3;++axis){auto name=key+"_axis"+std::to_string(axis);axes.push_back(action.at(name));action.erase(name);}action[key]=axes;}
            return values::validateActions(Json::array({action}),context);
        };
        if (!props.run()) return false;
        for (auto it = props.result.begin(); it != props.result.end(); ++it) next[it.key()] = it.value();
    }
    for(const auto &key:vectorKeys){Json array=Json::array();for(int axis=0;axis<3;++axis){auto name=key+"_axis"+std::to_string(axis);array.push_back(next.at(name));next.erase(name);}next[key]=array;}
    item = std::move(next); return true;
}

bool editAction(Environment &env,HWND owner,const values::Context &context,Json &item) {
    if(item.is_object()&&item.value("type","")=="forEach")return editForEach(env,owner,context,item);
    auto next=item;
    if(!editCatalogItem(env,owner,env.catalog.at("actions"),context.variables,next,L"행동 선택",context.signals,context.event,&context))return false;
    if(next.is_object()&&next.value("type","")=="forEach")return editForEach(env,owner,context,next);
    item=std::move(next);return true;
}
struct ActionTree::Impl {
    Modal &form;Json &actions;values::Context context;HWND tree;std::vector<std::pair<std::string,bool>> nodes;std::string selected;
    Impl(Modal &owner,Json &list,values::Context c,int id,int x,int y,int w,int h):form(owner),actions(list),context(std::move(c)) {
        INITCOMMONCONTROLSEX init{sizeof(init),ICC_TREEVIEW_CLASSES};InitCommonControlsEx(&init);
        tree=form.control(WC_TREEVIEWW,L"",WS_BORDER|WS_TABSTOP|TVS_HASLINES|TVS_HASBUTTONS|TVS_LINESATROOT|TVS_SHOWSELALWAYS,id,x,y,w,h);
        TreeView_SetBkColor(tree,chrome::panel);TreeView_SetTextColor(tree,RGB(220,224,230));refresh();
    }
    std::wstring caption(const Json &action){if(action.value("type","")!="call"&&action.value("type","")!="startTask")return itemLabel(action,form.env.catalog.at("actions"));auto f=values::resolveFunction(context,action);return (action.value("type","")=="startTask"?L"작업 "+display(action.value("name",Json()))+L" · ":L"")+(action.contains("scope")?(action.at("scope")=="project"?L"[프로젝트 공용] ":L"[확인 필요 범위] "):L"[현재 레벨] ")+wide(f?f->value("name",action.value("function","")):"확인 필요 · "+action.value("function",""));}
    void insert(const std::wstring &caption,const std::string &path,bool group,HTREEITEM parent) {
        auto label=caption.substr(0,140);TVINSERTSTRUCTW item{};item.hParent=parent;item.hInsertAfter=TVI_LAST;item.item.mask=TVIF_TEXT|TVIF_PARAM;item.item.pszText=label.data();item.item.lParam=nodes.size();nodes.push_back({path,group});
        auto handle=TreeView_InsertItem(tree,&item);if(selected==path)TreeView_SelectItem(tree,handle);
        if(nodes.size()>170||std::count(path.begin(),path.end(),'/')>17)return;
        const auto &value=actions[Json::json_pointer(path)];
        if(group)for(size_t i=0;i<value.size();++i)insert(std::to_wstring(i+1)+L". "+this->caption(value[i]),path+"/"+std::to_string(i),false,handle);
        else if(value.value("type","")=="if"){insert(L"참이면",path+"/then",true,handle);insert(L"거짓이면",path+"/else",true,handle);}
        else if(value.value("type","")=="forEach")insert(L"각 원소에 대해",path+"/actions",true,handle);
        TreeView_Expand(tree,handle,TVE_EXPAND);
    }
    void refresh(){TreeView_DeleteAllItems(tree);nodes.clear();try{(void)actions.at(Json::json_pointer(selected));}catch(...){selected="";}insert(L"행동", "",true,TVI_ROOT);}
    void command(int operation) {
        auto item=TreeView_GetSelection(tree);TVITEMW info{};info.hItem=item;info.mask=TVIF_PARAM;if(!item||!TreeView_GetItem(tree,&info)||size_t(info.lParam)>=nodes.size())return;
        auto [path,group]=nodes[size_t(info.lParam)];selected=path;auto separator=path.find_last_of('/');auto parent=group?path:path.substr(0,separator);auto &list=actions[Json::json_pointer(parent)];int index=group?-1:std::stoi(path.substr(separator+1));
        if(operation<=1){if(operation==1&&group)return;const auto limit=context.uiAction&&parent.empty()?16u:32u;if(operation==0&&list.size()>=limit)throw std::runtime_error(limit==16?"UI 버튼의 최상위 행동은 16개까지입니다.":"같은 블록에는 행동을 32개까지 넣을 수 있습니다.");Json value=operation==0?Json::object():list[index];
            if(editAction(form.env,form.window,context,value)){if(operation==0){index=group?int(list.size()):index+1;list.insert(list.begin()+index,value);}else list[index]=value;selected=parent+"/"+std::to_string(index);refresh();}return;}
        if(group)return;
        if(operation==2){list.erase(index);selected=parent;}
        if(operation==3&&index>0){std::swap(list[index],list[index-1]);selected=parent+"/"+std::to_string(index-1);}
        if(operation==4&&size_t(index+1)<list.size()){std::swap(list[index],list[index+1]);selected=parent+"/"+std::to_string(index+1);}refresh();
    }
};
ActionTree::ActionTree(Modal &m,Json &a,values::Context c,int id,int x,int y,int w,int h):impl(std::make_unique<Impl>(m,a,std::move(c),id,x,y,w,h)){}
ActionTree::~ActionTree()=default;
void ActionTree::refresh(){impl->refresh();}
void ActionTree::context(values::Context value){impl->context=std::move(value);}
void ActionTree::command(int operation){impl->command(operation);}
HWND ActionTree::handle()const{return impl->tree;}
}
