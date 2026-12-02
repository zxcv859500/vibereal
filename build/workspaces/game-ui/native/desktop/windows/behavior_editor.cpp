#include "behavior_editor.hpp"
#include "behavior_values.hpp"
#include "behavior_forms.hpp"
#include "behavior_actions.hpp"
#include "behavior_functions.hpp"
#include "chrome.hpp"
#include <algorithm>
#include <cmath>
#include <cwctype>
#include <set>
#include <sstream>
#include <stdexcept>

namespace behaviorui {
namespace {
using namespace forms;
class Manager;
Manager *active = nullptr;
class Manager : public Modal {
public:
    bool localOnly=false, componentsMode, rulesTab = false, signalsTab = false, functionsTab = false, projectScope = false, pending = false, stale = false, latestPlaying = false;
    Json draft, object, expected, projectFunctions, expectedProjectFunctions;
    HWND items = nullptr, summary = nullptr, scopeChoice = nullptr, copyButton = nullptr;
    std::vector<std::string> componentIDs;
    Manager(Environment &e, HWND owner, bool components, Json value, bool local=false) : Modal(e), localOnly(local), componentsMode(components) {
        latestPlaying=e.state.value("playing",false);projectFunctions=e.state.value("projectFunctions",Json::array());
        if (components) { object = std::move(value); draft = object.value("components", Json::object()); }
        else draft = std::move(value);
        create(owner, components ? L"컴포넌트" : localOnly ? L"프리팹 행동 초안" : L"게임 행동", 810, components ? 660 : 760, L"Vibereal.Behavior");
        label(components ? L"컴포넌트를 조합해 이 엔티티의 표시·충돌·조작을 구성합니다." : localOnly ? L"프리팹 원본의 변수와 이벤트 → 조건 → 행동을 편집합니다. 외부 연결은 입력으로 선택합니다." : L"현재 레벨의 변수와 이벤트 → 조건 → 행동을 편집합니다. 적용 전에는 제작 원본을 바꾸지 않습니다.",16,16,765,44);
        if (!components) { button(L"변수",10,16,60,100); button(L"규칙",11,126,60,100); button(L"신호",12,236,60,100); button(L"함수",13,346,60,100);
            scopeChoice=control(L"COMBOBOX",L"",CBS_DROPDOWNLIST|WS_VSCROLL|WS_TABSTOP,14,462,60,310,180);
            for(auto text:{L"현재 레벨",L"프로젝트 공용"})SendMessageW(scopeChoice,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(text));SendMessageW(scopeChoice,CB_SETCURSEL,0,0);if(localOnly)EnableWindow(scopeChoice,FALSE);
        }
        items = list(20,16,components ? 65 : 100,310,components ? 410 : 375);
        summary = control(L"EDIT",L"",WS_BORDER | WS_VSCROLL | ES_MULTILINE | ES_READONLY,21,342,components ? 65 : 100,430,components ? 410 : 375);
        button(L"추가…",30,16,485); button(L"편집…",31,116,485); button(L"삭제",32,216,485);
        if (!components) { button(L"위로",33,342,485); button(L"아래로",34,442,485); copyButton=button(L"복제",35,542,485); }
        feedback = label(components ? L"컨트롤러와 충돌을 함께 쓰면 동적 충돌이어야 합니다. 형식 5로 저장합니다." : L"게임 변수 정의는 해당 변수를 선언한 모든 레벨에 함께 적용됩니다. 변수와 한 번 실행 기록은 재방문에도 유지되며 전체 재시작 때 초기화됩니다.\r\n사용자 정의 모드는 수정·가시·관문 포탈의 자동 동작을 끕니다. 이동·승패는 행동으로 지정하세요.\r\n행동 3의 함수·분기·동적 속성을 사용하면 관문 이동·승리·실패에서 이번 틱의 남은 실행을 끝냅니다. 기존 행동 1·2의 순서는 유지합니다.",16,525,750,components ? 48 : 146);
        if(localOnly)SetWindowTextW(feedback,components?L"프리팹 원본의 컴포넌트 초안입니다. 컨트롤러와 충돌을 함께 쓰면 동적 충돌이어야 합니다. 원본 창에서 저장할 때 모든 사용처를 검증합니다.":L"원본 소유 변수·규칙·신호·함수는 인스턴스마다 독립적으로 실행됩니다. 외부 상태·액터·신호·포탈은 선언한 입력으로 연결하세요. 프로젝트 공용 함수는 호출만 가능합니다.\r\n여기의 적용은 초안만 바꿉니다. 원본 창에서 저장하면 모든 사용처의 재정의와 연결을 함께 검증하며, 오류 시 초안을 보존합니다.");
        const int buttonsY = components ? 578 : 678;
        button(L"취소",2,570,buttonsY); button(L"적용",1,678,buttonsY);
        refresh();
    }
    int selected() const { return int(SendMessageW(items,LB_GETCURSEL,0,0)); }
    Json &array() {
        if(functionsTab&&projectScope)return projectFunctions;
        if (signalsTab && !draft.contains("signals")) draft["signals"] = Json::array();
        if (functionsTab && !draft.contains("functions")) draft["functions"] = Json::array();
        return draft[functionsTab ? "functions" : signalsTab ? "signals" : rulesTab ? "rules" : "variables"];
    }
    void refresh(int select = -1) {
        if(scopeChoice)ShowWindow(scopeChoice,functionsTab?SW_SHOW:SW_HIDE);if(copyButton)ShowWindow(copyButton,functionsTab?SW_SHOW:SW_HIDE);
        SendMessageW(items,LB_RESETCONTENT,0,0); componentIDs.clear();
        if (componentsMode) {
            for (const auto &entry : env.catalog.value("components",Json::array())) {
                auto id = entry.at("id").get<std::string>();
                if (!draft.contains(id)) continue;
                componentIDs.push_back(id);
                auto label = wide(entry.value("label",id));
                SendMessageW(items,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));
            }
        } else for (const auto &v : array()) {
            auto label = wide(v.value("name",v.value("id","")));
            if(functionsTab) label=(projectScope?L"[프로젝트 공용] ":L"[현재 레벨] ")+label+L" · 반환 "+typeLabel(env,v.value("returnType","void"));
            else if (signalsTab) label += L" · " + typeLabel(env,v.value("type",""));
            else if (!rulesTab) label += L" · " + wide(v.value("scope","")) + L" / " + wide(v.value("type",""));
            if(!localOnly){auto kind=functionsTab?"functions":signalsTab?"signals":rulesTab?"rules":"variables";auto owners=env.state.value("prefabOwners",Json::object()).value(kind,Json::object());auto key=signalsTab?v.value("name",""):!rulesTab&&!functionsTab?variableRef(v):v.value("id","");if(owners.contains(key))label=L"[프리팹] "+label;}
            SendMessageW(items,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));
        }
        const auto count = SendMessageW(items,LB_GETCOUNT,0,0);
        if (count) SendMessageW(items,LB_SETCURSEL,std::clamp(select,0,int(count)-1),0);
        describe();
    }
    void describe() {
        std::wstring s;
        if(functionsTab&&projectScope)s=L"프로젝트 공용 함수는 모든 레벨에서 호출합니다. 범위별 32개, 공용 목록 UTF-8 512 KiB까지입니다. 인자·지역값·공용 호출만 사용합니다. 적용할 때 모든 레벨의 호출을 함께 검사합니다.";
        int index = selected();
        if (index >= 0 && componentsMode && size_t(index) < componentIDs.size()) {
            auto id = componentIDs[index];
            auto definition = find(env.catalog.at("components"),id);
            if (definition) for (const auto &field : definition->at("fields")) {
                auto key = field.at("key").get<std::string>();
                s += wide(field.value("label",key)) + L": " + display(draft[id].value(key,field.value("default",Json()))) + L"\r\n";
            }
        } else if (index >= 0 && size_t(index) < array().size()) {
            const auto &v = array()[index];
            s = wide(v.value("name","")) + L"\r\nID: " + wide(v.value("id","")) + L"\r\n\r\n";
            if(functionsTab) {
                s+=(projectScope?L"범위: 프로젝트 공용\r\n":L"범위: 현재 레벨\r\n")+std::wstring(L"반환: ")+typeLabel(env,v.at("returnType"))+L"\r\n\r\n인자:\r\n";
                for(const auto &p:v.at("parameters"))s+=wide(p.at("name"))+L" · "+typeLabel(env,p.at("type"))+(p.value("requiresCollision",false)?L" · 충돌체 필요":L"")+L"\r\n";
                s+=L"\r\n지역 변수: "+std::to_wstring(v.at("locals").size())+L"개\r\n본문은 함수 편집 창의 행동 트리에서 편집합니다.";
                if(projectScope){s+=L"\r\n\r\n적용하면 모든 사용 레벨에 반영됩니다. 공용 함수 32개·512 KiB 한도입니다.\r\n저장된 프로젝트 기준 사용처 (초안과 다를 수 있음):\r\n";const Json emptyUsage=Json::array();const auto &uses=env.state.contains("projectFunctionUsage")?env.state.at("projectFunctionUsage"):emptyUsage;auto usage=forms::find(uses,v.at("id").get<std::string>(),"functionId");
                    if(!usage)s+=L"저장된 사용처 없음";
                    else {for(const auto &level:usage->value("levels",Json::array()))s+=L"레벨: "+wide(level.at("name"))+L" ("+wide(level.at("id"))+L")\r\n";for(const auto &ref:usage->value("references",Json::array()))s+=(ref.value("scope","")=="project"?L"[프로젝트 공용] ":ref.value("scope","")=="prefab"?L"프리팹 · "+wide(ref.value("prefabName",ref.value("prefabId","")))+L" / ":wide(ref.value("levelName",""))+L" / ")+wide(ref.value("ownerName",ref.value("ownerId","")))+L" · "+wide(ref.value("path",""))+L"\r\n";}
                    s+=L"\r\n삭제해도 호출은 지우지 않습니다. 다른 레벨의 연결이 깨지면 전체 적용을 거부합니다. 서명 변경은 복제 → 호출 교체 → 이전 함수 삭제로 옮길 수 있습니다.";
                }
            } else if (signalsTab) {
                s = wide(v.at("name")) + L"\r\n데이터 종류: " + typeLabel(env,v.at("type")) + L"\r\n\r\n현재 레벨의 신호 선언입니다. 보내는 순간의 데이터가 수신 규칙에 전달됩니다. 이름·종류를 바꾸면 관련 규칙도 수정하세요.";
            } else if (!rulesTab) {
                s += L"참조: " + wide(variableRef(v)) + L"\r\n초기값: " + display(v.at("initial"));
                if (v.contains("options")) s += L"\r\n허용 상태: " + display(v.at("options"));
            } else {
                s += L"이벤트: " + itemLabel(v.at("event"),env.catalog.at("events"));
                s += v.value("once",false) ? L"\r\n한 번만 실행" : L"\r\n이벤트마다 실행";
                s += L"\r\n\r\n조건 (모두 만족):\r\n";
                for (const auto &c : v.at("conditions")) s += wide(c.at("variable")) + L" " + wide(c.at("op")) + L" " + display(c.at("value")) + L"\r\n";
                s += L"\r\n행동 (위에서 아래로):\r\n";
                for (const auto &a : v.at("actions")) s += itemLabel(a,env.catalog.at("actions")) + L"\r\n";
            }
        }
        if(!localOnly){auto kind=componentsMode?"objects":functionsTab?"functions":signalsTab?"signals":rulesTab?"rules":"variables";auto owners=env.state.value("prefabOwners",Json::object()).value(kind,Json::object());std::string key;if(componentsMode)key=object.value("id","");else if(index>=0&&size_t(index)<array().size()){const auto &v=array()[index];key=signalsTab?v.value("name",""):!rulesTab&&!functionsTab?variableRef(v):v.value("id","");}if(owners.contains(key))s=L"프리팹 인스턴스의 항목입니다. 이 창의 변경은 재정의로 기록합니다.\r\n원본·복원·연결 해제: 편집 > 선택 프리팹의 입력·재정의\r\n\r\n"+s;}
        SetWindowTextW(summary,s.c_str());
    }
    void editComponent(bool add);
    void editVariable(bool add);
    void editSignal(bool add);
    void editRule(bool add);
    void editFunctionEntry(bool add);
    void command(int id, int notification) override;
    void close() override { if (!pending) Modal::close(); }
    void received(const Json &message) {
        const auto type = message.value("type","");
        if (type == "connectionError") {
            stale = true; pending = false;
            EnableWindow(GetDlgItem(window,1),FALSE); EnableWindow(GetDlgItem(window,2),TRUE);
            error(wide(message.value("message","호스트 연결이 끊겼습니다.")));
            return;
        }
        const auto originalLevel=env.state.value("editLevelId",env.state.value("activeLevelId",""));
        const bool sameLevel=type!="state"||message.value("editLevelId",message.value("activeLevelId",""))==originalLevel;
        if(type=="state"){
            latestPlaying=message.value("playing",false);
            if(!sameLevel||message.value("projectRevision","")!=env.state.value("projectRevision","")){
                stale=true;if(!pending)error(L"다른 작업이 프로젝트를 변경했습니다. 초안은 보존했으며 최신 프로젝트를 다시 열어 적용하세요.");
            }
        }
        if (!pending) return;
        if (type == "notice" && !message.value("pending",false)) {
            pending = false; EnableWindow(GetDlgItem(window,1),TRUE); EnableWindow(GetDlgItem(window,2),TRUE);
            error(wide(message.value("message","변경을 적용하지 못했습니다.")));
        } else if (type == "state" && sameLevel && !message.value("projectRevision","").empty() && message.value("projectRevision","") != env.state.value("projectRevision","")) {
            const auto &s = message.at("scene"); bool match = false;
            if (componentsMode) {
                const auto obj = find(s.at("objects"),object.at("id"));
                match = obj && obj->value("components",Json::object()) == expected;
            } else {
                const Json emptyLogic={{"version",1},{"variables",Json::array()},{"rules",Json::array()}};
                const bool preservedAbsent=!env.state.at("scene").contains("logic") && !s.contains("logic") && expected==emptyLogic;
                match=(s.value("logic",Json::object())==expected || preservedAbsent) && message.value("projectFunctions",Json::array())==expectedProjectFunctions;
            }
            if (match) { pending = false; accepted = true; close(); }
        }
    }
};

void Manager::editComponent(bool add) {
    std::string id;
    if (add) {
        Json options = Json::array();
        for (const auto &entry : env.catalog.at("components"))
            if (!draft.contains(entry.at("id"))) options.push_back(option(entry.at("id"),entry.at("label")));
        if (options.empty()) { error(L"추가할 컴포넌트가 없습니다."); return; }
        auto f = spec("component","컴포넌트","enum"); f["options"] = options;
        Properties chooser(env,window,L"컴포넌트 추가",Json::array({f}),Json::object(),L"목록에서 추가할 기능을 선택하세요.",L"다음");
        if (!chooser.run()) return; id = chooser.result.at("component");
    } else { int index = selected(); if (index < 0) return; id = componentIDs.at(index); }
    auto definition = find(env.catalog.at("components"),id);
    if (!definition) throw std::runtime_error("컴포넌트 카탈로그를 확인하세요.");
    Properties editor(env,window,wide(definition->at("label")),definition->at("fields"),draft.value(id,Json::object()),
        L"벡터는 X·Y·Z 순서입니다. 충돌 크기는 전체 길이이며 단위는 미터입니다.");
    if (editor.run()) { draft[id] = editor.result; refresh(); }
}

void Manager::editVariable(bool add) {
    int index = selected(); if (!add && index < 0) return;
    Json v = add ? Json{{"id",freshID(array(),"variable")},{"name","새 변수"},{"scope","level"},{"type","number"},{"initial",0}} : array()[index];
    auto id = spec("id","ID (영문·숫자·_·-)","string"); id["maxLength"] = 64; id["readOnly"] = !add;
    auto name = spec("name","이름","string"); name["maxLength"] = 80;
    auto scope = spec("scope","범위","enum"); scope["options"] = env.catalog.at("variableScopes");if(localOnly){scope["options"]=Json::array({option("level","프리팹 인스턴스"),option("entity","프리팹 액터")});}
    auto type = spec("type","값 종류","enum"); type["options"] = env.catalog.at("variableTypes");
    auto options = spec("optionsText","문자열 상태 목록\n한 줄에 하나 · 선택","string");
    options["optional"] = true; options["multiline"] = true; options["maxLength"] = 5500;
    Json values = v;
    if (v.contains("options")) { std::string s; for (const auto &o : v["options"]) { if (!s.empty()) s += "\r\n"; s += o.get<std::string>(); } values["optionsText"] = s; }
    Properties metadata(env,window,L"변수 정의",Json::array({id,name,scope,type,options}),values,
        L"문자열 상태 목록은 문자열 변수에만 사용합니다(최대 32개). 범위를 바꾸면 기존 규칙의 변수 참조도 함께 수정하세요.",L"다음");
    if (!metadata.run()) return;
    Json next = metadata.result;
    if (!validID(next.at("id"))) throw std::runtime_error("ID는 영문·숫자·밑줄·하이픈 1~64자로 입력하세요.");
    std::string optionText = next.value("optionsText",""); next.erase("optionsText");
    if (!optionText.empty()) {
        if (next.at("type") != "string") throw std::runtime_error("문자열 상태 목록은 문자열 변수에만 사용할 수 있습니다.");
        Json list = Json::array(); std::set<std::string> seen; std::istringstream lines(optionText); std::string line;
        while (std::getline(lines,line)) {
            if (!line.empty() && line.back() == '\r') line.pop_back();
            if (line.empty() || wide(line).size() > 160 || !seen.insert(line).second)
                throw std::runtime_error("상태는 빈 줄·중복 없이 160자 이내로 입력하세요.");
            list.push_back(line);
        }
        if (list.empty() || list.size() > 32) throw std::runtime_error("문자열 상태는 1~32개까지 입력하세요.");
        next["options"] = list;
    }
    const auto kind = next.at("type").get<std::string>();
    next["initial"] = kind == v.value("type","") ? v.at("initial") : kind == "boolean" ? Json(false) : kind == "number" ? Json(0) : kind == "actor" ? Json() : Json("");
    if (next.contains("options") && std::find(next["options"].begin(),next["options"].end(),next["initial"]) == next["options"].end()) next["initial"] = next["options"][0];
    auto initialField=typedValue(next,"initial","초기값");initialField["literalOnly"]=true;
    Json fields = Json::array({initialField});
    if (next.at("scope") == "entity") {
        auto owner = spec("owner","소유 엔티티 / 액터","actor"); owner["options"] = Json::array();for(const auto &object:env.objects)if(!object.value("_prefabInput",false))owner["options"].push_back(option(object.at("id"),object.value("name",object.at("id").get<std::string>()))); fields.push_back(owner);
        if (v.contains("owner")) next["owner"] = v["owner"];
    }
    auto initialContext=authoredContext(values::Context{env.catalog,draft.at("variables"),draft.value("signals",Json::array()),Json::object()},env);
    Properties initial(env,window,L"변수 초기값",fields,next,L"액터 초기값은 없음입니다. 플레이 값은 제작 원본과 분리되며 재시작하면 초기값으로 돌아갑니다.",L"적용",&initialContext);
    if (!initial.run()) return;
    next["initial"] = initial.result.at("initial");
    if (next.at("scope") == "entity") next["owner"] = initial.result.at("owner");
    if(!add&&(localOnly||env.state.value("prefabOwners",Json::object()).value("variables",Json::object()).contains(variableRef(v)))&&variableRef(next)!=variableRef(v))throw std::runtime_error("프리팹 변수의 범위·소유자·ID는 유지해야 합니다. 새 변수를 만든 뒤 참조를 옮기세요.");
    for (size_t i = 0; i < array().size(); ++i)
        if ((add || int(i) != index) && variableRef(array()[i]) == variableRef(next))
            throw std::runtime_error("같은 범위·소유자의 변수 ID가 이미 있습니다.");
    if (add) array().push_back(next); else array()[index] = next;
    refresh(add ? int(array().size())-1 : index);
}

void Manager::editSignal(bool add) {
    int index = selected(); if (!add && index < 0) return;
    Json value = add ? Json{{"name","새 신호"},{"type","number"}} : array()[index];
    auto name = spec("name","신호 이름","string"); name["maxLength"] = 80;name["readOnly"]=!add&&(localOnly||env.state.value("prefabOwners",Json::object()).value("signals",Json::object()).contains(value.at("name")));
    auto type = spec("type","데이터 종류","enum"); type["options"] = env.catalog.at("signalTypes");
    Properties editor(env,window,L"신호 정의",Json::array({name,type}),value,
        L"현재 레벨에 선언합니다. 타입 있는 신호를 보낼 때는 데이터를 지정해야 합니다. 이름·종류 변경은 기존 수식을 지우지 않습니다.");
    if (!editor.run()) return;
    if(!add&&(localOnly||env.state.value("prefabOwners",Json::object()).value("signals",Json::object()).contains(value.at("name")))&&editor.result.at("name")!=value.at("name"))throw std::runtime_error("프리팹 신호 이름은 식별자입니다. 새 신호를 만들고 참조를 옮긴 뒤 기존 항목을 삭제하세요.");
    for (size_t i=0;i<array().size();++i)
        if ((add || int(i)!=index) && array()[i].at("name")==editor.result.at("name"))
            throw std::runtime_error("같은 이름의 신호가 이미 있습니다.");
    if (add) array().push_back(editor.result); else array()[index]=editor.result;
    refresh(add ? int(array().size())-1 : index);
}


bool condition(Environment &env, HWND owner, const Json &variables, Json &value, const Json &signals, const Json &event) {
    auto f = spec("variable","변수","variable"); f["options"] = variableOptions(variables);
    Properties choose(env,owner,L"조건의 변수",Json::array({f}),value,L"모든 조건을 만족할 때만 규칙의 행동을 실행합니다.",L"다음");
    if (!choose.run()) return false;
    const auto ref = choose.result.at("variable").get<std::string>();
    auto v = variable(variables,ref); if (!v) throw std::runtime_error("조건에 사용할 변수가 없습니다.");
    auto op = spec("op","비교","enum","eq"); op["options"] = Json::array();
    for (const auto &o : env.catalog.at("operators")) {
        auto id = o.at("value").get<std::string>();
        if (v->at("type") == "number" || id == "eq" || id == "ne") op["options"].push_back(o);
    }
    Json old = value;
    auto field=typedValue(*v); field["expression"]=true;
    values::Context context{env.catalog,variables,signals,event};context.objects=env.objects;context=authoredContext(std::move(context),env);
    Properties props(env,owner,L"조건 비교",Json::array({op,field}),old,L"숫자만 크기 비교를 사용할 수 있습니다.",L"적용",&context);
    if (!props.run()) return false;
    value = props.result; value["variable"] = ref; return true;
}

class RuleEditor : public Modal {
public:
    Json rule, variables, signals, functions, projectFunctions;
    HWND eventText, conditions;std::unique_ptr<ActionTree> actions;
    values::Context context(){values::Context c{env.catalog,variables,signals,rule.at("event")};c.objects=env.objects;c.functions=functions;c.projectFunctions=projectFunctions;return authoredContext(std::move(c),env);}
    RuleEditor(Environment &e, HWND owner, Json value, Json vars, Json signalDefinitions,Json functionDefinitions,Json library) : Modal(e), rule(std::move(value)), variables(std::move(vars)), signals(std::move(signalDefinitions)),functions(std::move(functionDefinitions)),projectFunctions(std::move(library)) {
        create(owner,L"규칙 편집 · 이벤트 → 조건 → 행동",850,750);
        button(L"이름·실행 설정…",10,16,16,160); button(L"이벤트 편집…",11,190,16,145);
        eventText = label(L"",16,58,800,70);
        label(L"조건 · 모두 만족",16,135,390); label(L"행동 · 위에서 아래로 실행",435,135,390);
        conditions = list(20,16,166,390,298); actions = std::make_unique<ActionTree>(*this,rule["actions"],context(),21,435,166,380,298);
        for (int side = 0; side < 2; ++side) {
            int x = side ? 435 : 16, base = side ? 40 : 30;
            button(L"추가…",base,x,478,76); button(L"편집…",base+1,x+83,478,76); button(L"삭제",base+2,x+166,478,66);
            button(L"위로",base+3,x+239,478,62); button(L"아래로",base+4,x+308,478,72);
        }
        feedback = label(L"조건은 최대 16개, 블록마다 행동은 최대 32개입니다. 참/거짓 갈래는 트리에서 고릅니다.\r\n행동 3 이상 관문 이동·승리·실패는 남은 실행을 끝냅니다. 기다리기·보간은 현재 흐름과 호출자를 멈추고 작업 시작은 독립 실행합니다. 레벨 이탈 시 취소되고 한 번만 실행은 취소해도 다시 시작하지 않습니다.",16,522,800,130);
        button(L"취소",2,610,668); button(L"규칙 저장",1,710,668,105); refresh();
    }
    void refresh() {
        auto s = wide(rule.at("name")) + (rule.value("once",false) ? L" · 한 번만 실행" : L" · 이벤트마다 실행") + L"\r\n" + itemLabel(rule.at("event"),env.catalog.at("events"));
        SetWindowTextW(eventText,s.c_str());
        SendMessageW(conditions,LB_RESETCONTENT,0,0); actions->context(context());actions->refresh();
        for (const auto &c : rule.at("conditions")) {
            auto line = wide(c.at("variable")) + L" " + wide(c.at("op")) + L" " + values::summary(c.at("value"),context());
            SendMessageW(conditions,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(line.c_str()));
        }

    }
    LRESULT notify(NMHDR *notice)override {if(actions&&notice->hwndFrom==actions->handle()&&notice->code==NM_DBLCLK)try{actions->command(1);}catch(const std::exception &e){error(wide(e.what()));}return 0;}
    void command(int id, int notification) override {
        if (id == 2) { close(); return; }
        if (id == 1) {
            if (rule["actions"].empty()) throw std::runtime_error("행동을 하나 이상 추가하세요.");
            auto issue=values::validateRule(rule,context());
            if (!issue.empty()) throw std::runtime_error(issue);
            issue=values::validateActions(rule.at("actions"),context());if(!issue.empty())throw std::runtime_error(issue);
            accepted = true; close(); return;
        }
        if (id == 10) {
            auto name = spec("name","이름","string"); name["maxLength"] = 80;
            Properties props(env,window,L"규칙 설정",Json::array({name,spec("once","전체 게임에서 한 번","boolean",false)}),rule,
                L"한 번 실행한 기록은 레벨 재방문에도 유지되며 전체 게임 재시작 때 초기화됩니다.");
            if (props.run()) { rule["name"] = props.result.at("name"); rule["once"] = props.result.at("once"); refresh(); }
            return;
        }
        if (id == 11) {
            auto event = rule.at("event");
            if (editCatalogItem(env,window,env.catalog.at("events"),variables,event,L"이벤트 선택",signals,rule.at("event"))) {
                rule["event"] = event; refresh();
                error(wide(values::validateRule(rule,context())));
            }
            return;
        }
        if(id>=40&&id<=44){actions->command(id-40);return;}
        if(id==20&&notification==LBN_DBLCLK)id=31;
        if(id<30||id>34)return;int operation=id-30;
        auto &array=rule["conditions"];int index=int(SendMessageW(conditions,LB_GETCURSEL,0,0));
        if(operation<=1){if(operation==1&&index<0)return;if(operation==0&&array.size()>=16)throw std::runtime_error("조건은 최대 16개입니다.");
            Json item=operation==0?Json::object():array[index];
            if(condition(env,window,variables,item,signals,rule.at("event"))){if(operation==0){array.push_back(item);index=int(array.size())-1;}else array[index]=item;refresh();SendMessageW(conditions,LB_SETCURSEL,index,0);}
        }else if(index>=0){if(operation==2)array.erase(index);if(operation==3&&index>0){std::swap(array[index],array[index-1]);--index;}if(operation==4&&size_t(index+1)<array.size()){std::swap(array[index],array[index+1]);++index;}refresh();if(!array.empty())SendMessageW(conditions,LB_SETCURSEL,std::min(index,int(array.size())-1),0);}

    }
};

void Manager::editRule(bool add) {
    int index = selected(); if (!add && index < 0) return;
    Json rule = add ? Json{{"id",freshID(array(),"rule")},{"name","새 규칙"},{"once",false},
        {"event",{{"type","start"}}},{"conditions",Json::array()},{"actions",Json::array()}} : array()[index];
    auto inputContext=values::withPrefabInputs(values::Context{env.catalog,draft.at("variables"),draft.value("signals",Json::array()),Json::object()},env.state.value("prefabInputs",Json::object()));
    RuleEditor editor(env,window,rule,inputContext.variables,inputContext.signals,draft.value("functions",Json::array()),projectFunctions);
    if (editor.run()) { if (add) array().push_back(editor.rule); else array()[index] = editor.rule; refresh(add ? int(array().size())-1 : index); }
}

void Manager::editFunctionEntry(bool add) {
    int index=selected();if(!add&&index<0)return;
    Json value=add?Json{{"id",freshID(array(),"function")},{"name","새 함수"},{"parameters",Json::array()},{"locals",Json::array()},{"returnType","void"},{"actions",Json::array()}}:array()[index];
    if(editFunction(env,window,draft,value,projectFunctions,projectScope)){if(add)array().push_back(value);else array()[index]=value;refresh(add?int(array().size())-1:index);}
}

void Manager::command(int id, int notification) {
    if (pending) return;
    if (id == 2) { close(); return; }
    if (id == 1) {
        if (stale) { error(L"다른 작업이 프로젝트를 변경했습니다. 최신 결과를 보존하기 위해 적용할 수 없습니다. 창을 닫고 다시 여세요."); return; }
        if(latestPlaying){error(L"플레이를 중지한 뒤 적용하세요. 입력한 초안은 보존했습니다.");return;}
        expected = draft;expectedProjectFunctions=projectFunctions;
        if (!componentsMode) {
            values::Context context{env.catalog,expected.at("variables"),expected.value("signals",Json::array()),Json::object()};context.objects=env.objects;context=authoredContext(std::move(context),env);context.projectFunctions=projectFunctions;
            context.prefabInputs=env.state.value("prefabInputs",Json::object());
            auto issue=values::validateLogic(expected,context);if(!issue.empty())throw std::runtime_error(issue);
            int version=values::minimumVersion(expected,context);expected["version"]=version;
            if(version>=2){if(!expected.contains("signals"))expected["signals"]=Json::array();}else expected.erase("signals");
            if(version>=3){if(!expected.contains("functions"))expected["functions"]=Json::array();}else expected.erase("functions");
        }
        if(localOnly){draft=expected;accepted=true;close();return;}
        Json request;
        if(componentsMode){Json next=object;next["components"]=draft;request={{"type","update"},{"object",next}};}
        else {
            auto revision=env.state.value("projectRevision","");if(revision.empty())throw std::runtime_error("프로젝트 변경 토큰을 받지 못했습니다. 창을 다시 여세요.");
            request={{"type","logicSet"},{"logic",expected},{"projectFunctions",expectedProjectFunctions},{"baseProjectRevision",revision},{"levelId",env.state.value("editLevelId",env.state.value("activeLevelId",""))}};
        }
        auto wire=request;wire["ipc"]={{"session",std::string(26,'S')},{"seq",9007199254740991ULL}};
        if(wire.dump().size()>3145728)throw std::runtime_error("적용 요청은 UTF-8 3 MiB까지입니다. 초안을 줄여 다시 적용하세요.");
        pending = true;
        EnableWindow(GetDlgItem(window,1),FALSE); EnableWindow(GetDlgItem(window,2),FALSE);
        error(L"호스트가 값을 검증하고 저장하는 중입니다…");
        env.send(request);
        return;
    }
    if(id==14&&notification==CBN_SELCHANGE){projectScope=SendMessageW(scopeChoice,CB_GETCURSEL,0,0)==1;refresh();return;}
    if(id==35&&functionsTab){int i=selected();if(i<0)return;if(array().size()>=32)throw std::runtime_error("함수는 범위별 32개까지입니다.");auto copy=values::duplicateFunction(array()[i],freshID(array(),"function"),projectScope);array().push_back(copy);refresh(int(array().size())-1);error(L"같은 범위에 새 ID로 복제했습니다. 자기 재귀만 새 ID로 바꾸고 다른 호출은 유지했습니다.");return;}
    if (id == 10 || id == 11 || id == 12 || id == 13) { rulesTab = id == 11; signalsTab=id==12; functionsTab=id==13; refresh(); return; }
    if (id == 20) { if (notification == LBN_DBLCLK) id = 31; else { describe(); return; } }
    int index = selected();
    if (id == 30 || id == 31) {
        if (id == 30 && !componentsMode && array().size() >= (functionsTab ? 32u : signalsTab ? env.catalog.at("limits").value("signals",32u) : 128u)) throw std::runtime_error("이 목록의 최대 항목 수에 도달했습니다.");
        if (componentsMode) editComponent(id == 30); else if(functionsTab)editFunctionEntry(id==30); else if (signalsTab) editSignal(id==30); else if (rulesTab) editRule(id == 30); else editVariable(id == 30);
    } else if (index >= 0 && id >= 32 && id <= 34) {
        if (componentsMode) { if (id == 32) draft.erase(componentIDs.at(index)); }
        else {
            if (id == 32) array().erase(index);
            if (id == 33 && index > 0) { std::swap(array()[index],array()[index-1]); --index; }
            if (id == 34 && size_t(index+1) < array().size()) { std::swap(array()[index],array()[index+1]); ++index; }
        }
        refresh(index);
    }
}
Environment environment(HINSTANCE instance, HFONT font, int dpi, const Json &state, Send send) {
    auto catalog = state.value("componentCatalog",Json::object());
    if (catalog.value("version",0) != 7) throw std::runtime_error("컴포넌트 카탈로그를 불러오지 못했습니다. 편집기를 다시 실행하세요.");
    Environment e{instance,font,dpi,state,catalog,state.at("scene").at("objects"),std::move(send)};
    const auto inputs=state.value("prefabInputs",Json::object());
    if(state.contains("prefabRootId"))for(auto &object:e.objects)if(object.at("id")==state.at("prefabRootId"))object["_prefabRoot"]=true;
    for(const auto &input:inputs.value("actors",Json::array())){Json actor={{"id","binding:"+input.at("id").get<std::string>()},{"name","입력 · "+input.at("name").get<std::string>()},{"type","actor"},{"_prefabInput",true}};if(input.contains("requires"))actor["requires"]=input.at("requires");e.objects.push_back(actor);}
    if(state.contains("prefabInputs")){e.state["levels"]=Json::array();for(const auto &input:inputs.value("portals",Json::array()))e.state["levels"].push_back(Json{{"id","binding:"+input.at("id").get<std::string>()},{"name","입력 · "+input.at("name").get<std::string>()},{"gates",Json::array()}});}
    return e;
}
HWND runtimeWindow = nullptr, runtimeText = nullptr;
Json runtimeValues = Json::object();
bool runtimePlaying = false;
void refreshRuntime() {
    if (!runtimeText || !IsWindow(runtimeText)) return;
    std::wstring s = runtimePlaying ? L"플레이 중 값 · 읽기 전용\r\n제작 초기값과 분리된 실행 상태입니다.\r\n\r\n" : L"플레이를 시작하면 실행 중 변수를 표시합니다.\r\n";
    for (auto it = runtimeValues.begin(); it != runtimeValues.end(); ++it) s += wide(it.key()) + L" = " + display(it.value()) + L"\r\n";
    SetWindowTextW(runtimeText,s.c_str());
}
LRESULT CALLBACK runtimeProc(HWND w, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_SIZE: if (runtimeText) MoveWindow(runtimeText,10,10,std::max(1,int(LOWORD(lp))-20),std::max(1,int(HIWORD(lp))-20),TRUE); return 0;
    case WM_CLOSE: ShowWindow(w,SW_HIDE); return 0;
    case WM_CTLCOLORSTATIC: case WM_CTLCOLOREDIT: return chrome::colorControl(reinterpret_cast<HDC>(wp),reinterpret_cast<HWND>(lp),msg);
    case WM_ERASEBKGND: { RECT r; GetClientRect(w,&r); chrome::fill(reinterpret_cast<HDC>(wp),r,chrome::panel); return 1; }
    }
    return DefWindowProcW(w,msg,wp,lp);
}
} // namespace

void components(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state,
                const std::string &actor, Send send) {
    try {
        auto env = environment(instance,font,dpi,state,std::move(send));
        auto obj = find(env.objects,actor);
        if (!obj || obj->value("type","") != "entity") throw std::runtime_error("일반 엔티티를 선택하세요. 기존 플레이어는 편집 메뉴에서 일반 엔티티로 변환할 수 있습니다.");
        Manager editor(env,owner,true,*obj); active = &editor; editor.run(); active = nullptr;
    } catch (const std::exception &e) { active = nullptr; MessageBoxW(owner,wide(e.what()).c_str(),L"컴포넌트",MB_OK|MB_ICONINFORMATION); }
}
void logic(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state, Send send) {
    try {
        auto env = environment(instance,font,dpi,state,std::move(send));
        auto data = state.at("scene").value("logic",Json{{"version",1},{"variables",Json::array()},{"rules",Json::array()}});
        Manager editor(env,owner,false,data); active = &editor; editor.run(); active = nullptr;
    } catch (const std::exception &e) { active = nullptr; MessageBoxW(owner,wide(e.what()).c_str(),L"게임 행동",MB_OK|MB_ICONINFORMATION); }
}
bool componentsDraft(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,Json &object) {
    auto env=environment(instance,font,dpi,state,{});Manager editor(env,owner,true,object,true);
    if(!editor.run())return false;object["components"]=editor.draft;return true;
}
bool logicDraft(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,Json &logic) {
    auto env=environment(instance,font,dpi,state,{});Manager editor(env,owner,false,logic,true);
    if(!editor.run())return false;logic=editor.draft;return true;
}
void runtime(HWND owner, HINSTANCE instance, HFONT font, int dpi) {
    if (!runtimeWindow || !IsWindow(runtimeWindow)) {
        WNDCLASSEXW cls{sizeof(cls)}; cls.hInstance = instance; cls.lpfnWndProc = runtimeProc;
        cls.lpszClassName = L"Vibereal.RuntimeVariables"; cls.hCursor = LoadCursor(nullptr,IDC_ARROW); RegisterClassExW(&cls);
        runtimeWindow = CreateWindowExW(WS_EX_CONTROLPARENT,cls.lpszClassName,L"실행 변수 · 읽기 전용",WS_OVERLAPPEDWINDOW,
            CW_USEDEFAULT,CW_USEDEFAULT,MulDiv(650,dpi,96),MulDiv(430,dpi,96),owner,nullptr,instance,nullptr);
        if (!runtimeWindow) return;
        chrome::darkTitle(runtimeWindow);
        runtimeText = CreateWindowExW(0,L"EDIT",L"",WS_CHILD | WS_VISIBLE | WS_TABSTOP | ES_MULTILINE | ES_READONLY | WS_VSCROLL,
            10,10,600,360,runtimeWindow,nullptr,instance,nullptr);
        SendMessageW(runtimeText,WM_SETFONT,reinterpret_cast<WPARAM>(font),TRUE); chrome::styleText(runtimeText,chrome::Surface::Panel);
        RECT r;GetClientRect(runtimeWindow,&r);MoveWindow(runtimeText,10,10,r.right-20,r.bottom-20,TRUE);
    }
    refreshRuntime(); ShowWindow(runtimeWindow,SW_SHOWNORMAL);SetForegroundWindow(runtimeWindow);
}
void packet(const Json &message) {
    if (active) active->received(message);
    if (message.value("type","") == "connectionError") {
        runtimePlaying = false; runtimeValues = Json::object(); refreshRuntime();
    } else if (message.value("type","") == "state") {
        runtimePlaying = message.value("playing",false);
        if (!runtimePlaying) runtimeValues = Json::object();
        refreshRuntime();
    } else if (message.value("type","") == "frame") {
        runtimeValues = message.at("frame").value("logic",Json::object()).value("variables",Json::object());
        if (runtimeWindow && IsWindowVisible(runtimeWindow)) refreshRuntime();
    }
}
} // namespace behaviorui
