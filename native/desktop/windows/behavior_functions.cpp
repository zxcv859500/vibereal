#include "behavior_functions.hpp"
#include "behavior_actions.hpp"
#include "../shared/collection_action_model.hpp"

namespace behaviorui {
using namespace forms;
namespace {
const wchar_t *TerminalHint=L"기다리기·보간은 호출자까지 현재 흐름을 멈춥니다. 작업 시작은 별도 실행을 예약하고 호출자는 계속합니다. 레벨 이탈·종료 시 대기 작업은 취소됩니다. 행동 3 이상 관문 이동·승리·실패는 나머지 실행을 끝내고, 함수 반환은 현재 함수만 끝냅니다.";
bool compositeType(const std::string &type){return type=="array"||type=="map"||type=="record";}
Json defaultCompositeSchema(const std::string &type){Json root=type=="array"?Json{{"kind",type},{"items",{{"kind","number"}}}}:type=="map"?Json{{"kind",type},{"values",{{"kind","number"}}}}:Json{{"kind","record"},{"fields",Json::array({{{"name","value"},{"type",{{"kind","number"}}}}})}};return {{"version",1},{"root",std::move(root)}};}
Json defaultCompositeValue(const Json &type){auto kind=type.value("kind",std::string());if(kind=="boolean")return false;if(kind=="number")return 0;if(kind=="string")return "";if(kind=="array")return Json::array();if(kind=="map")return Json::object();if(kind=="record"){Json value=Json::object();for(const auto &field:type.at("fields"))value[field.at("name")]=defaultCompositeValue(field.at("type"));return value;}return nullptr;}
Json compositeInitialFields(const std::string &type,const Json &schema,const Json &initial,bool parameter){
    auto descriptor=spec("typeSchemaText","타입 구조(JSON · 중첩/레코드)","string",schema.dump(2));descriptor["multiline"]=true;descriptor["maxLength"]=16384;
    Json fields=Json::array({descriptor});if(!parameter){auto value=spec("initialJSON","초기값(JSON)","string",initial.dump(2));value["multiline"]=true;value["maxLength"]=262144;fields.push_back(value);}return fields;
}
std::pair<Json,Json> parseCompositeFields(const Json &result,const std::string &type,const Json &initial,bool parameter){
    Json descriptor;try{descriptor=Json::parse(result.at("typeSchemaText").get<std::string>());}catch(...){throw std::runtime_error("typeSchema JSON을 확인하세요.");}
    if(auto issue=collectionaction::validateDescriptor(descriptor,type);!issue.empty())throw std::runtime_error("복합 값 typeSchema를 확인하세요: "+issue);
    Json value=initial;if(!parameter){try{value=Json::parse(result.at("initialJSON").get<std::string>());}catch(...){throw std::runtime_error("지역 변수 초기값 JSON을 확인하세요.");}if(auto issue=collectionaction::validateInitialValue(descriptor,value,type);!issue.empty())throw std::runtime_error("복합 지역 변수 초기값을 확인하세요: "+issue);}
    return {std::move(descriptor),std::move(value)};
}
class ActorRequirements : public Modal {
    Json draft,definitions;std::vector<HWND> checks;HWND collision;bool changed=false,collisionChanged=false;
public:
    ActorRequirements(Environment &e,HWND owner,Json value):Modal(e),draft(std::move(value)),definitions(e.catalog.at("expressions").at("actorRequirements")) {
        const int extra=std::max(0,int(definitions.size())-5)*51;create(owner,L"액터 인자 조건",660,570+extra);
        label(L"필요한 기능 · 호출하는 쪽의 액터도 같은 조건을 만족해야 합니다.",16,16,620,45);
        collision=control(L"BUTTON",L"충돌체 필요 (기존 조건)",BS_AUTOCHECKBOX|WS_TABSTOP,200,16,66,620,26);
        SendMessageW(collision,BM_SETCHECK,draft.contains("requiresCollision")&&draft.at("requiresCollision").is_boolean()&&draft.at("requiresCollision").get<bool>()?BST_CHECKED:BST_UNCHECKED,0);
        for(size_t i=0;i<definitions.size();++i){const auto &d=definitions[i];auto w=control(L"BUTTON",wide(d.at("label")),BS_AUTOCHECKBOX|WS_TABSTOP,201+int(i),16,108+int(i)*51,620,25);checks.push_back(w);
            auto list=draft.value("requires",Json::array());bool selected=list.is_array()&&std::find(list.begin(),list.end(),d.at("id"))!=list.end();SendMessageW(w,BM_SETCHECK,selected?BST_CHECKED:BST_UNCHECKED,0);
            label(wide(d.at("description")),36,133+int(i)*51,600,24);
        }
        feedback=label(L"요구 없음은 모두 끄세요. collider/controller는 본체와 기존 충돌 조건을 보장하며 body만으로는 충돌 전환을 허용하지 않습니다. tween은 다른 기능을 보장하지 않으며 정적 대상만 허용합니다. has 조회로 분기해도 인자 조건은 필요합니다.",16,372+extra,620,90);
        auto issue=values::validateParameter(draft);if(!issue.empty())error(wide(issue));
        button(L"취소",2,424,484+extra,100);button(L"조건 적용",1,534,484+extra,100);
    }
    void command(int id,int notice)override {
        if(id==2){close();return;}
        if(id==200&&notice==BN_CLICKED){collisionChanged=true;return;}
        if(id>=201&&id<201+int(checks.size())&&notice==BN_CLICKED){changed=true;return;}
        if(id!=1)return;
        auto next=draft;
        if(collisionChanged){bool enabled=SendMessageW(collision,BM_GETCHECK,0,0)==BST_CHECKED;if(enabled||draft.contains("requiresCollision"))next["requiresCollision"]=enabled;else next.erase("requiresCollision");}
        if(changed){auto list=Json::array();for(size_t i=0;i<checks.size();++i)if(SendMessageW(checks[i],BM_GETCHECK,0,0)==BST_CHECKED)list.push_back(definitions[i].at("id"));if(list.empty())next.erase("requires");else next["requires"]=list;}
        auto issue=values::validateParameter(next);if(!issue.empty())throw std::runtime_error(issue);draft=std::move(next);accepted=true;close();
    }
    bool finish(Json &value){if(!run())return false;for(auto key:{"requires","requiresCollision"}){if(draft.contains(key))value[key]=draft.at(key);else value.erase(key);}return true;}
};
class FunctionEditor : public Modal {
    Json logic,draft,projectFunctions;bool project=false,localTab=false;HWND title,items,description;std::unique_ptr<ActionTree> actions;
    Json &array(){return draft[localTab?"locals":"parameters"];}
    values::Context context() {
        values::Context c{env.catalog,logic.at("variables"),logic.value("signals",Json::array()),Json::object()};c.objects=env.objects;c.functions=logic.value("functions",Json::array());c.projectFunctions=projectFunctions;
        auto &definitions=project?c.projectFunctions:c.functions;bool found=false;for(auto &f:definitions)if(f.at("id")==draft.at("id")){f=draft;found=true;}if(!found)definitions.push_back(draft);
        c=values::withPrefabInputs(std::move(c),env.state.value("prefabInputs",Json::object()));
        return values::functionContext(authoredContext(std::move(c),env),draft,project);
    }
    void refresh(int selected=0) {
        auto name=wide(draft.at("name"))+L" · "+wide(draft.at("id"))+L" · 반환 "+typeLabel(env,draft.at("returnType"));SetWindowTextW(title,name.c_str());
        SendMessageW(items,LB_RESETCONTENT,0,0);
        for(const auto &p:array()){auto label=wide(p.at("name"))+L" · "+typeLabel(env,p.at("type"));if(p.value("requiresCollision",false))label+=L" · 충돌체 필요";if(p.contains("requires"))label+=L" · 필요한 기능 "+display(p.at("requires"));SendMessageW(items,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));}
        if(!array().empty())SendMessageW(items,LB_SETCURSEL,std::clamp(selected,0,int(array().size())-1),0);
        describe();actions->context(context());actions->refresh();
    }
    void describe() {
        int i=int(SendMessageW(items,LB_GETCURSEL,0,0));std::wstring text=localTab?L"지역 변수는 호출마다 초기화하며 함수 밖에 저장하지 않습니다.":L"인자는 읽기 전용 복사입니다. 이벤트 값은 호출자가 인자로 전달하세요.";
        if(i>=0&&size_t(i)<array().size()){const auto &p=array()[i];text+=L"\r\n\r\nID: "+wide(p.at("id"))+L"\r\n"+wide(p.at("name"));if(localTab)text+=L"\r\n초기값: "+display(p.at("initial"));}
        SetWindowTextW(description,text.c_str());
    }
    void editEntry(bool add) {
        int index=int(SendMessageW(items,LB_GETCURSEL,0,0));if(!add&&index<0)return;
        if(add&&array().size()>=8)throw std::runtime_error("인자와 지역 변수는 각각 8개까지입니다.");
        Json original=add?Json{{"id",freshID(array(),localTab?"local":"parameter")},{"name",localTab?"새 지역 변수":"새 인자"},{"type","number"}}:array()[index];
        auto identifier=spec("id","ID","string");identifier["maxLength"]=64;identifier["readOnly"]=!add;
        auto name=spec("name","이름","string");name["maxLength"]=80;
        auto type=spec("type","값 종류","enum");type["options"]=env.catalog.at(localTab?"variableTypes":"parameterTypes");
        auto fields=Json::array({identifier,name,type});if(!localTab&&(original.contains("requires")||original.contains("requiresCollision")))fields.push_back(spec("clearActorRequirements","기존 액터 조건 제거","boolean",false));
        Properties form(env,window,localTab?L"지역 변수 정의":L"함수 인자 정의",fields,original,L"이름·순서를 바꿔도 ID 연결을 유지합니다. 종류를 바꾸면 기존 본문과 호출 값을 확인하세요.");
        form.verify=[&](const Json &v){if(!validID(v.at("id")))return std::string("ID 형식을 확인하세요.");for(size_t i=0;i<array().size();++i)if((add||int(i)!=index)&&array()[i].at("id")==v.at("id"))return std::string("같은 ID가 이미 있습니다.");return std::string();};
        if(!form.run())return;Json value=form.result;
        if(!localTab)for(auto key:{"requires","requiresCollision"})if(original.contains(key))value[key]=original.at(key);
        if(value.value("clearActorRequirements",false)){value.erase("requires");value.erase("requiresCollision");}value.erase("clearActorRequirements");
        if(compositeType(value.at("type").get<std::string>())){
            const auto kind=value.at("type").get<std::string>();const bool same=original.value("type",std::string())==kind;Json schema=same?original.value("typeSchema",defaultCompositeSchema(kind)):defaultCompositeSchema(kind);Json init=same?original.value("initial",defaultCompositeValue(schema.at("root"))):defaultCompositeValue(schema.at("root"));
            Properties formSchema(env,window,localTab?L"복합 지역 변수 typeSchema":L"복합 인자 typeSchema",compositeInitialFields(kind,schema,init,!localTab),Json{{"typeSchemaText",schema.dump(2)},{"initialJSON",init.dump(2)}},L"행동 형식 8의 descriptor version과 root.kind를 맞추세요. 배열·맵·레코드 초기값과 인자·호출 값을 같은 descriptor로 검증합니다.");if(!formSchema.run())return;auto parsed=parseCompositeFields(formSchema.result,kind,init,!localTab);value["typeSchema"]=std::move(parsed.first);if(localTab)value["initial"]=std::move(parsed.second);
        }else{value.erase("typeSchema");if(localTab){auto kind=value.at("type").get<std::string>();const bool same=original.value("type",std::string())==kind;Json init=same?original.value("initial",kind=="number"?Json(0):kind=="boolean"?Json(false):kind=="actor"?Json():Json("")):kind=="number"?Json(0):kind=="boolean"?Json(false):kind=="actor"?Json():Json("");Json v={{"type",kind},{"initial",init}};auto f=typedValue(v,"initial","호출마다 사용할 초기값");f["expression"]=true;f["literalOnly"]=true;
            auto c=context();Properties initial(env,window,L"지역 변수 초기값",Json::array({f}),Json{{"initial",init}},L"액터 초기값은 없음이며 다른 초기값은 숫자·참/거짓·문자열 상수입니다. 이전 타입의 값은 직접 수정할 때까지 보존합니다.",L"적용",&c);if(!initial.run())return;value["initial"]=initial.result.at("initial");
        }else if(value.at("type")=="actor"){
            ActorRequirements requirement(env,window,value);if(!requirement.finish(value))return;
        }}
        if(add)array().push_back(value);else array()[index]=value;refresh(add?int(array().size())-1:index);
    }
public:
    FunctionEditor(Environment &e,HWND owner,Json document,Json value,Json library,bool shared):Modal(e),logic(std::move(document)),draft(std::move(value)),projectFunctions(std::move(library)),project(shared) {
        create(owner,project?L"프로젝트 공용 함수 편집 · 인자 → 행동 → 반환":L"현재 레벨 함수 편집 · 인자 → 행동 → 반환",1000,project?855:780);title=label(L"",16,16,800,38);button(L"이름·반환 종류…",10,800,16,160);
        button(L"인자",11,16,62,100);button(L"지역 변수",12,126,62,110);
        items=list(20,16,108,295,250);description=control(L"EDIT",L"",WS_BORDER|ES_MULTILINE|ES_READONLY|WS_VSCROLL,21,16,412,295,120);
        button(L"추가…",30,16,370,85);button(L"편집…",31,111,370,85);button(L"삭제",32,206,370,85);
        button(L"위로",33,16,542,85);button(L"아래로",34,111,542,85);
        actions=std::make_unique<ActionTree>(*this,draft["actions"],context(),22,330,108,630,424);
        for(int i=0;i<5;++i)button(i==0?L"추가…":i==1?L"편집…":i==2?L"삭제":i==3?L"위로":L"아래로",40+i,330+126*i,542,115);
        feedback=label(project?L"적용하면 이 공용 정의를 사용하는 모든 레벨에 반영됩니다. 값·액터는 인자로 받고 결과를 반환하세요. 인자·지역값·공용 호출만 사용하며 직접 게임/레벨 변수·고정 액터·이벤트·신호·레벨 이동은 허용하지 않습니다. 생성은 지속 변수·신호·포탈 입력이 없는 프리팹만 가능합니다.\r\n호환되지 않는 서명은 새 ID로 복제 → 레벨별 호출 교체 → 이전 함수 삭제로 옮기세요.\r\n기다리기·보간은 호출자까지 멈추고 작업 시작은 별도로 실행합니다. 레벨 이탈·종료 시 모두 취소됩니다. 승리·실패는 남은 실행을 끝내고 반환은 현재 함수만 끝냅니다.":TerminalHint,16,590,944,project?185:110);button(L"취소",2,745,project?781:706,100);button(L"함수 저장",1,855,project?781:706,105);refresh();
    }
    LRESULT notify(NMHDR *notice)override {if(actions&&notice->hwndFrom==actions->handle()&&notice->code==NM_DBLCLK)try{actions->command(1);}catch(const std::exception &e){error(wide(e.what()));}return 0;}
    void command(int id,int notice)override {
        if(id==2){close();return;}
        if(id==1){for(const auto &p:draft.at("parameters")){auto error=values::validateParameter(p);if(!error.empty())throw std::runtime_error(error);}auto c=context();auto issue=values::validateActions(draft.at("actions"),c,c.returnType!="void");if(!issue.empty())throw std::runtime_error(issue);accepted=true;close();return;}
        if(id==10){auto name=spec("name","함수 이름","string");name["maxLength"]=80;auto returns=spec("returnType","반환 종류","enum");returns["options"]=env.catalog.at("returnTypes");Properties form(env,window,L"함수 이름·반환",Json::array({name,returns}),draft,L"반환 종류를 바꿔도 기존 반환 행동과 호출자의 저장 변수를 지우지 않습니다.");if(form.run()){draft["name"]=form.result.at("name");draft["returnType"]=form.result.at("returnType");const auto kind=draft.at("returnType").get<std::string>();if(compositeType(kind)){const bool same=draft.contains("returnSchema")&&draft.at("returnSchema").value("root",Json::object()).value("kind",std::string())==kind;Json schema=same?draft.at("returnSchema"):defaultCompositeSchema(kind),initial=defaultCompositeValue(schema.at("root"));Properties schemaForm(env,window,L"복합 함수 반환 typeSchema",compositeInitialFields(kind,schema,initial,true),Json{{"typeSchemaText",schema.dump(2)}},L"호출 결과 저장 변수는 이 typeSchema와 정확히 같아야 합니다.");if(!schemaForm.run())return;auto parsed=parseCompositeFields(schemaForm.result,kind,initial,true);draft["returnSchema"]=std::move(parsed.first);}else draft.erase("returnSchema");refresh();}return;}
        if(id==11||id==12){localTab=id==12;refresh();return;}
        if(id==20){if(notice==LBN_DBLCLK)editEntry(false);else describe();return;}
        if(id==30||id==31){editEntry(id==30);return;}
        if(id>=32&&id<=34){int i=int(SendMessageW(items,LB_GETCURSEL,0,0));if(i<0)return;if(id==32)array().erase(i);if(id==33&&i>0){std::swap(array()[i],array()[i-1]);--i;}if(id==34&&size_t(i+1)<array().size()){std::swap(array()[i],array()[i+1]);++i;}refresh(i);return;}
        if(id>=40&&id<=44)actions->command(id-40);
    }
    bool finish(Json &value){if(!run())return false;value=draft;return true;}
};
}
bool editFunction(Environment &env,HWND owner,const Json &logic,Json &definition,const Json &projectFunctions,bool project){FunctionEditor editor(env,owner,logic,definition,projectFunctions,project);return editor.finish(definition);}
}
