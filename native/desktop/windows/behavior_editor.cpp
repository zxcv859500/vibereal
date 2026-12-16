#include "behavior_editor.hpp"
#include "behavior_values.hpp"
#include "behavior_forms.hpp"
#include "behavior_actions.hpp"
#include "behavior_functions.hpp"
#include "chrome.hpp"
#include "../shared/collection_action_model.hpp"
#include "../shared/state_machine_model.hpp"
#include <algorithm>
#include <cctype>
#include <cmath>
#include <cstdint>
#include <cwctype>
#include <map>
#include <set>
#include <sstream>
#include <stdexcept>
#include <utility>
#include <vector>

namespace behaviorui {
namespace {
using namespace forms;
class Manager;
Manager *active = nullptr;
class ComponentTypesEditor;
ComponentTypesEditor *typesActive = nullptr;
Json scalarCollectionDescriptor(const std::string &collection,const std::string &leaf) {
    if(collection=="record")return Json{{"version",1},{"root",{{"kind","record"},{"fields",Json::array({Json{{"name","value"},{"type",{{"kind","string"}}}}})}}}};
    Json root={{"kind",collection}};
    root[collection=="array"?"items":"values"]=Json{{"kind",leaf}};
    return Json{{"version",1},{"root",std::move(root)}};
}
class Manager : public Modal {
public:
    bool localOnly=false, componentsMode, rulesTab = false, signalsTab = false, functionsTab = false, stateMachinesTab = false, projectScope = false, pending = false, stale = false, latestPlaying = false;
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
            if(env.state.value("projectFormat",0)>=13)button(L"상태 머신",15,462,60,130);
            scopeChoice=control(L"COMBOBOX",L"",CBS_DROPDOWNLIST|WS_VSCROLL|WS_TABSTOP,14,602,60,170,180);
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
        if (stateMachinesTab && !draft.contains("stateMachines")) draft["stateMachines"] = Json::array();
        return draft[stateMachinesTab ? "stateMachines" : functionsTab ? "functions" : signalsTab ? "signals" : rulesTab ? "rules" : "variables"];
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
            if(env.state.value("projectFormat",0)>=17)for(const auto &definition:env.state.value("componentTypes",Json::array())) {
                auto identifier=definition.value("id","");if(!validID(identifier))continue;
                auto key="custom:"+identifier;const auto custom=draft.value("custom",Json::object());if(!custom.contains(identifier))continue;
                componentIDs.push_back(key);auto label=wide(definition.value("name",identifier)+" · 데이터");SendMessageW(items,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));
            }
        } else for (const auto &v : array()) {
            auto label = wide(v.value("name",v.value("id","")));
            if(functionsTab) label=(projectScope?L"[프로젝트 공용] ":L"[현재 레벨] ")+label+L" · 반환 "+typeLabel(env,v.value("returnType","void"));
            else if (signalsTab) label += L" · " + typeLabel(env,v.value("type",""));
            else if (stateMachinesTab) label += L" · 상태 "+std::to_wstring(v.value("states",Json::array()).size())+L" · 전이 "+std::to_wstring(v.value("transitions",Json::array()).size());
            else if (!rulesTab) label += L" · " + wide(v.value("scope","")) + L" / " + typeLabel(env,v.value("type",""));
            if(!localOnly){auto kind=stateMachinesTab?"stateMachines":functionsTab?"functions":signalsTab?"signals":rulesTab?"rules":"variables";auto owners=env.state.value("prefabOwners",Json::object()).value(kind,Json::object());auto key=signalsTab?v.value("name",""):!rulesTab&&!functionsTab&&!stateMachinesTab?variableRef(v):v.value("id","");if(owners.contains(key))label=L"[프리팹] "+label;}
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
            if(id.rfind("custom:", 0) == 0) {
                auto identifier=id.substr(7);auto customTypes=env.state.value("componentTypes",Json::array());auto definition=find(customTypes,identifier);
                if(definition)s=wide(definition->value("name",identifier))+L" · 사용자 데이터 컴포넌트\r\n"+L"기본값: "+wide(definition->value("initial",Json::object()).dump())+L"\r\n\r\n선언된 record 필드의 전체 값을 편집합니다. 저장 시 프로젝트의 descriptor로 검증합니다.";
                return;
            }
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
            } else if (stateMachinesTab) {
                s += L"상태 변수: "+wide(v.value("variable",""))+L"\r\n초기 leaf: "+wide(v.value("initial",""))+L"\r\n\r\nparentId가 상태 계층을 만들고 전이는 활성 leaf에서 평가됩니다. 적용할 때 변수의 초기값·선택지를 leaf 상태와 동기화합니다.";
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
        if(!localOnly){auto kind=componentsMode?"objects":stateMachinesTab?"stateMachines":functionsTab?"functions":signalsTab?"signals":rulesTab?"rules":"variables";auto owners=env.state.value("prefabOwners",Json::object()).value(kind,Json::object());std::string key;if(componentsMode)key=object.value("id","");else if(index>=0&&size_t(index)<array().size()){const auto &v=array()[index];key=signalsTab?v.value("name",""):!rulesTab&&!functionsTab&&!stateMachinesTab?variableRef(v):v.value("id","");}if(owners.contains(key))s=L"프리팹 인스턴스의 항목입니다. 이 창의 변경은 재정의로 기록합니다.\r\n원본·복원·연결 해제: 편집 > 선택 프리팹의 입력·재정의\r\n\r\n"+s;}
        SetWindowTextW(summary,s.c_str());
    }
    void editComponent(bool add);
    void editVariable(bool add);
    void editSignal(bool add);
    void editRule(bool add);
    void editFunctionEntry(bool add);
    void editStateMachine(bool add);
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
            if (!draft.contains(entry.at("id")) && (entry.value("id","")!="gameplay" || env.state.value("projectFormat",0)>=17)) options.push_back(option(entry.at("id"),entry.at("label")));
        if(env.state.value("projectFormat",0)>=17)for(const auto &definition:env.state.value("componentTypes",Json::array())) {
            auto identifier=definition.value("id","");if(!validID(identifier)||draft.value("custom",Json::object()).contains(identifier))continue;
            options.push_back(option("custom:"+identifier,definition.value("name",identifier)+" · 데이터"));
        }
        if (options.empty()) { error(L"추가할 컴포넌트가 없습니다."); return; }
        auto f = spec("component","컴포넌트","enum"); f["options"] = options;
        Properties chooser(env,window,L"컴포넌트 추가",Json::array({f}),Json::object(),L"목록에서 추가할 기능을 선택하세요.",L"다음");
        if (!chooser.run()) return; id = chooser.result.at("component");
    } else { int index = selected(); if (index < 0) return; id = componentIDs.at(index); }
    if(id.rfind("custom:", 0) == 0) {
        auto identifier=id.substr(7);auto customTypes=env.state.value("componentTypes",Json::array());auto definition=find(customTypes,identifier);
        if(!definition)throw std::runtime_error("사용자 컴포넌트 타입을 찾을 수 없습니다.");
        const auto custom=draft.value("custom",Json::object());const auto initial=custom.value(identifier,definition->value("initial",Json::object()));
        auto field=spec("json","Record 값 · JSON","string",initial.dump(2));field["multiline"]=true;field["maxLength"]=262144;
        Properties editor(env,window,wide(definition->value("name",identifier)),Json::array({field}),Json{{"json",initial.dump(2)}},L"선언된 record 필드 전체를 입력합니다. 저장 시 호스트가 타입·크기·필수 필드를 검증합니다.");
        if(editor.run()) {
            std::vector<std::set<std::string>> objectKeys;
            auto callback=[&](int,Json::parse_event_t event,Json &value){
                if(event==Json::parse_event_t::object_start)objectKeys.emplace_back();
                else if(event==Json::parse_event_t::key){if(objectKeys.empty()||!objectKeys.back().insert(value.get<std::string>()).second)throw std::runtime_error("JSON 객체에 중복된 필드가 있습니다.");}
                else if(event==Json::parse_event_t::object_end){if(!objectKeys.empty())objectKeys.pop_back();}
                return true;
            };
            const auto raw=editor.result.at("json").get<std::string>();if(raw.size()>(256u<<10))throw std::runtime_error("사용자 컴포넌트 값은 UTF-8 256 KiB 이하여야 합니다.");
            auto parsed=Json::parse(raw,callback);
            if(!parsed.is_object())throw std::runtime_error("사용자 컴포넌트 값은 record JSON 객체여야 합니다.");
            draft["custom"][identifier]=std::move(parsed);refresh();
        }
        return;
    }
    auto definition = find(env.catalog.at("components"),id);
    if (!definition) throw std::runtime_error("컴포넌트 카탈로그를 확인하세요.");
    Json initial=draft.value(id,Json::object()),fields=definition->at("fields");
    if(id=="collider") {
        const Json parts=initial.value("parts",Json::array());initial["parts"]=parts.dump(2);
        for(auto &field:fields)if(field.value("key",std::string())=="parts"){field["multiline"]=true;field["maxLength"]=12000;}
    }
    Properties editor(env,window,wide(definition->at("label")),fields,initial,
        L"벡터는 X·Y·Z 순서입니다. 충돌 크기는 전체 길이이며 단위는 미터입니다. 추가 충돌 형상은 JSON 배열로 최대 7개까지 입력합니다.");
    if (editor.run()) {
        Json value=editor.result;
        if(id=="collider") {
            const auto raw=value.value("parts",std::string("[]"));
            if(raw.size()>(12u<<10))throw std::runtime_error("추가 충돌 형상 JSON은 UTF-8 12 KiB 이하여야 합니다.");
            auto parts=Json::parse(raw);
            if(!parts.is_array()||parts.size()>7)throw std::runtime_error("추가 충돌 형상은 최대 7개까지의 JSON 배열이어야 합니다.");
            if(parts.empty())value.erase("parts");else value["parts"]=std::move(parts);
        }
        draft[id] = std::move(value); refresh();
    }
}

void Manager::editVariable(bool add) {
    int index = selected(); if (!add && index < 0) return;
    Json v = add ? Json{{"id",freshID(array(),"variable")},{"name","새 변수"},{"scope","level"},{"type","number"},{"initial",0}} : array()[index];
    auto id = spec("id","ID (영문·숫자·_·-)","string"); id["maxLength"] = 64; id["readOnly"] = !add;
    auto name = spec("name","이름","string"); name["maxLength"] = 80;
    auto scope = spec("scope","범위","enum"); scope["options"] = env.catalog.at("variableScopes");if(localOnly){scope["options"]=Json::array({option("level","프리팹 인스턴스"),option("entity","프리팹 액터")});}
    auto type = spec("type","값 종류","enum"); type["options"] = env.catalog.at("variableTypes");
    if(!localOnly) { type["options"].push_back(option("array","배열")); type["options"].push_back(option("map","맵")); type["options"].push_back(option("record","레코드")); }
    auto options = spec("optionsText","문자열 상태 목록\n한 줄에 하나 · 선택","string");
    options["optional"] = true; options["multiline"] = true; options["maxLength"] = 5500;
    Json values = v;
    if (v.contains("options")) { std::string s; for (const auto &o : v["options"]) { if (!s.empty()) s += "\r\n"; s += o.get<std::string>(); } values["optionsText"] = s; }
    Properties metadata(env,window,L"변수 정의",Json::array({id,name,scope,type,options}),values,
        L"문자열 상태 목록은 문자열 변수에만 사용합니다(최대 32개). 범위를 바꾸면 기존 규칙의 변수 참조도 함께 수정하세요.",L"다음");
    if (!metadata.run()) return;
    Json next = v;
    for(const auto *key:{"id","name","scope","type","optionsText"})if(metadata.result.contains(key))next[key]=metadata.result.at(key);
    if (!validID(next.at("id"))) throw std::runtime_error("ID는 영문·숫자·밑줄·하이픈 1~64자로 입력하세요.");
    const auto kind = next.at("type").get<std::string>();
    const auto oldType=v.value("type","");
    const bool collection=kind=="array"||kind=="map"||kind=="record";
    std::string optionText = next.value("optionsText",""); next.erase("optionsText");
    if(kind!="string") next.erase("options");
    if (kind=="string"&&!optionText.empty()) {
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
    if(collection) {
        if(kind!=oldType||!next.contains("typeSchema")) {
            next["typeSchema"]=scalarCollectionDescriptor(kind,"number");
            next["initial"]=kind=="array"?Json::array():kind=="record"?Json{{"value",""}}:Json::object();
        }
    } else {
        next.erase("typeSchema");
        next["initial"] = kind == oldType ? v.at("initial") : kind == "boolean" ? Json(false) : kind == "number" ? Json(0) : kind == "actor" ? Json() : Json("");
        if (next.contains("options") && kind=="string" && !next["options"].empty() && std::find(next["options"].begin(),next["options"].end(),next["initial"]) == next["options"].end()) next["initial"] = next["options"][0];
    }
    Json fields = Json::array();
    if(collection) {
        auto descriptor=next.at("typeSchema");auto root=descriptor.value("root",Json::object());
        const auto childKey=kind=="array"?"items":"values";
        std::string leaf;
        if((kind=="array"||kind=="map")&&root.contains(childKey)&&root.at(childKey).is_object())leaf=root.at(childKey).value("kind","");
        auto scalarLeaf=leaf=="boolean"||leaf=="number"||leaf=="string";
        if(scalarLeaf) {
            next["leafType"]=leaf;
            auto leafType=spec("leafType","원소·값 자료형","enum");leafType["options"]=Json::array({option("boolean","참/거짓"),option("number","숫자"),option("string","문자열")});
            fields.push_back(leafType);
        }
        auto descriptorText=spec("typeSchemaText","타입 구조(JSON · 중첩/레코드)","string",descriptor.dump(2));descriptorText["multiline"]=true;descriptorText["maxLength"]=16384;
        fields.push_back(descriptorText);
        auto initialText=spec("initialJSON","초기값(JSON)","string",next.at("initial").dump(2));initialText["multiline"]=true;initialText["maxLength"]=262144;
        fields.push_back(initialText);
    } else {
        auto initialField=typedValue(next,"initial","초기값");initialField["literalOnly"]=true;
        fields.push_back(initialField);
    }
    if (next.at("scope") == "entity") {
        auto owner = spec("owner","소유 엔티티 / 액터","actor"); owner["options"] = Json::array();for(const auto &object:env.objects)if(!object.value("_prefabInput",false))owner["options"].push_back(option(object.at("id"),object.value("name",object.at("id").get<std::string>()))); fields.push_back(owner);
        if (v.contains("owner")) next["owner"] = v["owner"];
    }
    auto initialContext=authoredContext(values::Context{env.catalog,draft.at("variables"),draft.value("signals",Json::array()),Json::object()},env);
    Properties initial(env,window,L"변수 초기값",fields,next,L"액터 초기값은 없음입니다. 플레이 값은 제작 원본과 분리되며 재시작하면 초기값으로 돌아갑니다.",L"적용",&initialContext);
    if (!initial.run()) return;
    if(collection) {
        Json descriptor=next.at("typeSchema");
        if(initial.result.contains("typeSchemaText")) {
            const auto &schemaText=initial.result.at("typeSchemaText").get_ref<const std::string&>();
            if(schemaText!=next.at("typeSchema").dump(2)) {
                try { descriptor=Json::parse(schemaText); } catch(...) { throw std::runtime_error("타입 구조 JSON을 확인하세요."); }
            } else if(initial.result.contains("leafType")) {
                const auto leaf=initial.result.at("leafType").get<std::string>();
                const auto root=descriptor.value("root",Json::object());
                const auto childKey=kind=="array"?"items":"values";
                if((kind=="array"||kind=="map")&&root.contains(childKey)&&root.at(childKey).value("kind",std::string())!=leaf)
                    descriptor=scalarCollectionDescriptor(kind,leaf);
            }
        } else if(initial.result.contains("leafType")) {
            const auto leaf=initial.result.at("leafType").get<std::string>();
            descriptor=scalarCollectionDescriptor(kind,leaf);
        }
        if(!descriptor.is_object()||collectionaction::validateDescriptor(descriptor,kind).size())throw std::runtime_error("복합 타입 descriptor의 구조·버전·크기를 확인하세요.");
        Json initialValue;
        try { initialValue=Json::parse(initial.result.at("initialJSON").get<std::string>()); } catch(...) { throw std::runtime_error("초기값 JSON을 확인하세요."); }
        if(auto issue=collectionaction::validateInitialValue(descriptor,initialValue,kind);!issue.empty())throw std::runtime_error("복합 변수 초기값을 확인하세요: "+issue);
        next["typeSchema"]=std::move(descriptor);next["initial"]=std::move(initialValue);
        next.erase("leafType");next.erase("typeSchemaText");next.erase("initialJSON");
    } else next["initial"] = initial.result.at("initial");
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

values::Context graphContext(Environment &env,const Json &logic,const Json &event) {
    values::Context context{env.catalog,logic.value("variables",Json::array()),logic.value("signals",Json::array()),event};
    context.objects=env.objects;context.functions=logic.value("functions",Json::array());
    context.projectFunctions=env.state.value("projectFunctions",Json::array());
    context=values::withPrefabInputs(std::move(context),env.state.value("prefabInputs",Json::object()));
    context=authoredContext(std::move(context),env);return context;
}

class StateActionsEditor : public Modal {
public:
    Json state,logic;std::unique_ptr<ActionTree> enter,exit;
    values::Context context()const{return graphContext(env,logic,Json{{"type","start"}});}
    StateActionsEditor(Environment &e,HWND owner,Json value,Json document):Modal(e),state(std::move(value)),logic(std::move(document)){
        if(!state.contains("onEnter"))state["onEnter"]=Json::array();if(!state.contains("onExit"))state["onExit"]=Json::array();
        create(owner,L"상태 행동 · 진입과 종료",900,690);
        label(L"상태 진입 행동",16,16,400);label(L"상태 종료 행동",460,16,400);
        enter=std::make_unique<ActionTree>(*this,state["onEnter"],context(),20,16,48,405,420);
        exit=std::make_unique<ActionTree>(*this,state["onExit"],context(),21,460,48,405,420);
        for(int operation=0;operation<5;++operation){static const wchar_t *names[]={L"추가…",L"편집…",L"삭제",L"위로",L"아래로"};button(names[operation],30+operation,16+operation*79,480,74);button(names[operation],40+operation,460+operation*79,480,74);}
        feedback=label(L"진입·종료 행동은 전이 이벤트의 값 문맥에서 실행됩니다. 저장 시 현재 전이와 실제 행동 규칙을 함께 검사합니다.",16,530,850,60);
        button(L"취소",2,688,610);button(L"상태 행동 저장",1,770,610,112);
    }
    void command(int id,int)override{
        if(id==2){close();return;}if(id==1){accepted=true;close();return;}
        if(id>=30&&id<=34){enter->command(id-30);return;}if(id>=40&&id<=44){exit->command(id-40);return;}
    }
};

bool editStateDefinition(Environment &env,HWND owner,const Json &logic,const Json &machine,Json &state,bool add){
    Json parent=spec("parentId","부모 상태","enum",state.value("parentId",std::string()));
    parent["options"]=Json::array({option("","최상위")});
    for(const auto &candidate:machine.at("states"))if(candidate.value("id",std::string())!=state.value("id",std::string()))
        parent["options"].push_back(option(candidate.at("id"),candidate.value("name",candidate.at("id").get<std::string>())));
    Json name=spec("name","상태 이름","string",state.value("name",std::string("새 상태")));name["maxLength"]=80;
    Json id=spec("id","상태 ID","string",state.value("id",std::string()));id["maxLength"]=16;id["readOnly"]=!add;
    Properties fields(env,owner,L"상태 · 이름과 계층",Json::array({id,name,parent}),state,
        L"상태 ID는 영문·숫자·밑줄·하이픈 1~16자입니다. 부모를 선택해 최대 8단계 계층을 만듭니다.",L"다음");
    if(!fields.run())return false;
    Json next=state;for(auto it=fields.result.begin();it!=fields.result.end();++it)next[it.key()]=it.value();
    if(!statemachine::validID(next.value("id",std::string())))throw std::runtime_error("상태 ID는 영문·숫자·밑줄·하이픈 1~16자여야 합니다.");
    if(add)next["id"]=fields.result.at("id");
    StateActionsEditor actions(env,owner,next,logic);if(!actions.run())return false;
    state=std::move(actions.state);return true;
}

class TransitionEditor : public Modal {
    Json logic,machine;HWND conditionList=nullptr,eventLabel=nullptr;
    std::unique_ptr<ActionTree> actions;
    values::Context context()const{return graphContext(env,logic,transition.at("event"));}
public:
    Json transition;
    TransitionEditor(Environment &e,HWND owner,Json value,Json document,Json chart):Modal(e),logic(std::move(document)),machine(std::move(chart)),transition(std::move(value)){
        if(!transition.contains("conditions"))transition["conditions"]=Json::array();if(!transition.contains("actions"))transition["actions"]=Json::array();
        if(!transition.contains("event"))transition["event"]={{"type","start"}};
        create(owner,L"상태 전이 · 이벤트와 조건",900,720);
        button(L"이름·방향·우선순위…",10,16,16,230);
        button(L"이벤트 편집…",11,260,16,150);eventLabel=label(L"",425,18,440,34);
        label(L"전이 조건 · 모두 만족",16,70,400);conditionList=list(20,16,100,405,250);
        button(L"추가…",30,16,365,78);button(L"편집…",31,102,365,78);button(L"삭제",32,188,365,78);button(L"위로",33,274,365,68);button(L"아래로",34,350,365,76);
        label(L"전이 행동 · 위에서 아래로",460,70,405);actions=std::make_unique<ActionTree>(*this,transition["actions"],context(),21,460,100,405,310);
        for(int operation=0;operation<5;++operation){static const wchar_t *names[]={L"추가…",L"편집…",L"삭제",L"위로",L"아래로"};button(names[operation],40+operation,460+operation*79,430,74);}
        feedback=label(L"우선순위가 높은 전이를 먼저 검사합니다. 전이 대상은 leaf 상태여야 합니다.",16,500,850,60);
        button(L"취소",2,688,620);button(L"전이 저장",1,785,620,96);refresh();
    }
    void refresh(){
        SetWindowTextW(eventLabel,itemLabel(transition.at("event"),env.catalog.at("events")).c_str());
        auto selected=int(SendMessageW(conditionList,LB_GETCURSEL,0,0));SendMessageW(conditionList,LB_RESETCONTENT,0,0);
        for(const auto &entry:transition.at("conditions")){auto line=wide(entry.value("variable",""))+L" "+wide(entry.value("op",""))+L" "+display(entry.value("value",Json()));SendMessageW(conditionList,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(line.c_str()));}
        auto count=int(SendMessageW(conditionList,LB_GETCOUNT,0,0));if(count)SendMessageW(conditionList,LB_SETCURSEL,std::clamp(selected,0,count-1),0);actions->context(context());actions->refresh();
    }
    void command(int id,int notification)override{
        if(id==2){close();return;}if(id==1){
            auto name=transition.value("name",std::string());if(name.empty())throw std::runtime_error("전이 이름을 입력하세요.");
            auto priority=transition.value("priority",Json(0));if(!priority.is_number()||std::floor(priority.get<double>())!=priority.get<double>()||priority.get<double>()<0||priority.get<double>()>32767)throw std::runtime_error("우선순위는 0~32767 정수여야 합니다.");
            accepted=true;close();return;
        }
        if(id==10){
            Json from=spec("from","시작 상태","enum",transition.value("from",std::string()));from["options"]=Json::array();
            Json to=spec("to","도착 leaf 상태","enum",transition.value("to",std::string()));to["options"]=Json::array();
            Json leaves=Json::array();try{for(const auto &leaf:statemachine::leafIDs(machine))leaves.push_back(leaf);}catch(...){}
            for(const auto &state:machine.at("states")){auto value=state.at("id");auto label=state.value("name",value.get<std::string>());from["options"].push_back(option(value.get<std::string>(),label));}
            for(const auto &leaf:leaves){const auto *state=find(machine.at("states"),leaf.get<std::string>());to["options"].push_back(option(leaf.get<std::string>(),state?state->value("name",leaf.get<std::string>()):leaf.get<std::string>()));}
            Json name=spec("name","전이 이름","string",transition.value("name",std::string("새 전이")));name["maxLength"]=80;
            Json idField=spec("id","전이 ID","string",transition.value("id",std::string()));idField["maxLength"]=16;idField["readOnly"]=true;
            Json priority=spec("priority","우선순위","number",transition.value("priority",0));
            Properties form(env,window,L"전이 설정",Json::array({idField,name,from,to,priority}),transition,L"우선순위가 높을수록 먼저 검사합니다. 같은 순위는 작성 순서가 유지됩니다.",L"적용");
            if(form.run()){
                for(auto it=form.result.begin();it!=form.result.end();++it)if(it.key()!="priority")transition[it.key()]=it.value();
                const auto value=form.result.at("priority").get<double>();if(std::floor(value)!=value||value<0||value>32767)throw std::runtime_error("우선순위는 0~32767 정수여야 합니다.");transition["priority"]=static_cast<int>(value);
            }
            return;
        }
        if(id==11){auto input=values::withPrefabInputs(values::Context{env.catalog,logic.value("variables",Json::array()),logic.value("signals",Json::array()),transition.at("event")},env.state.value("prefabInputs",Json::object()));auto event=transition.at("event");if(editCatalogItem(env,window,env.catalog.at("events"),input.variables,event,L"전이 이벤트",input.signals,transition.at("event"))){transition["event"]=event;refresh();}return;}
        if(id>=40&&id<=44){actions->command(id-40);return;}
        if(id==20&&notification==LBN_DBLCLK)id=31;
        int index=int(SendMessageW(conditionList,LB_GETCURSEL,0,0));auto &conditions=transition["conditions"];
        if(id==30||id==31){bool add=id==30;if(add&&conditions.size()>=16)throw std::runtime_error("전이 조건은 16개까지입니다.");if(!add&&index<0)return;Json next=add?Json::object():conditions[index];auto input=values::withPrefabInputs(values::Context{env.catalog,logic.value("variables",Json::array()),logic.value("signals",Json::array()),transition.at("event")},env.state.value("prefabInputs",Json::object()));if(condition(env,window,input.variables,next,input.signals,transition.at("event"))){if(add)conditions.push_back(next);else conditions[index]=next;refresh();}return;}
        if(id>=32&&id<=34&&index>=0){if(id==32)conditions.erase(index);if(id==33&&index>0)std::swap(conditions[index],conditions[index-1]);if(id==34&&size_t(index+1)<conditions.size())std::swap(conditions[index],conditions[index+1]);refresh();}
    }
};

class StateMachineEditor : public Modal {
public:
    Json logicDraft,machine;bool adding;HWND states=nullptr,transitions=nullptr;
    StateMachineEditor(Environment &e,HWND owner,Json document,Json chart,bool add):Modal(e),logicDraft(std::move(document)),machine(std::move(chart)),adding(add){
        create(owner,L"상태 머신 · 계층과 전이",930,700);
        label(L"상태와 계층",16,16,420);label(L"전이·조건·우선순위",480,16,420);
        states=list(20,16,45,420,390);transitions=list(21,480,45,420,390);
        button(L"상태 추가",30,16,450,94);button(L"상태 편집",31,118,450,94);button(L"상태 삭제",32,220,450,94);
        button(L"전이 추가",40,480,450,94);button(L"전이 편집",41,582,450,94);button(L"전이 삭제",42,684,450,94);
        button(L"머신 설정",10,16,515,120);feedback=label(L"상태 변수의 options/initial은 leaf 상태 ID와 자동으로 맞춥니다. 적용 전에 전체 그래프와 전개 규칙 수를 검사합니다.",150,515,750,70);
        button(L"취소",2,738,610);button(L"그래프 저장",1,830,610,100);refresh();
    }
    void refresh(){
        int selected=int(SendMessageW(states,LB_GETCURSEL,0,0));SendMessageW(states,LB_RESETCONTENT,0,0);
        for(const auto &state:machine.at("states")){std::wstring line=wide(state.value("parentId",std::string()).empty()?std::string():std::string("  "))+wide(state.value("name",state.value("id","")))+L" · "+wide(state.value("id",""));SendMessageW(states,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(line.c_str()));}
        auto stateCount=int(SendMessageW(states,LB_GETCOUNT,0,0));if(stateCount)SendMessageW(states,LB_SETCURSEL,std::clamp(selected,0,stateCount-1),0);
        selected=int(SendMessageW(transitions,LB_GETCURSEL,0,0));SendMessageW(transitions,LB_RESETCONTENT,0,0);
        for(const auto &entry:machine.at("transitions")){auto line=wide(entry.value("name",entry.value("id","")))+L" · "+wide(entry.value("from",""))+L" → "+wide(entry.value("to",""))+L" · "+std::to_wstring(entry.value("priority",0));SendMessageW(transitions,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(line.c_str()));}
        auto transitionCount=int(SendMessageW(transitions,LB_GETCOUNT,0,0));if(transitionCount)SendMessageW(transitions,LB_SETCURSEL,std::clamp(selected,0,transitionCount-1),0);
    }
    void settings(){
        Json fields=Json::array();Json id=spec("id","상태 머신 ID","string",machine.value("id",std::string()));id["maxLength"]=16;id["readOnly"]=true;fields.push_back(id);
        Json name=spec("name","이름","string",machine.value("name",std::string()));name["maxLength"]=80;fields.push_back(name);
        Json variable=spec("variable","문자열 상태 변수","enum",machine.value("variable",std::string()));variable["options"]=Json::array();
        for(const auto &candidate:logicDraft.at("variables"))if(candidate.value("type",std::string())=="string"&&!candidate.contains("typeSchema")){
            bool used=false;for(const auto &other:logicDraft.value("stateMachines",Json::array()))if(other.value("id",std::string())!=machine.value("id",std::string())&&other.value("variable",std::string())==statemachine::variableReference(candidate))used=true;
            if(!used||statemachine::variableReference(candidate)==machine.value("variable",std::string()))variable["options"].push_back(option(statemachine::variableReference(candidate),candidate.value("name",candidate.value("id",std::string()))));
        }fields.push_back(variable);
        Json initial=spec("initial","초기 leaf 상태","enum",machine.value("initial",std::string()));initial["options"]=Json::array();
        try{for(const auto &leaf:statemachine::leafIDs(machine)){const auto *state=find(machine.at("states"),leaf);initial["options"].push_back(option(leaf,state?state->value("name",leaf):leaf));}}catch(...){for(const auto &state:machine.at("states"))initial["options"].push_back(option(state.at("id").get<std::string>(),state.value("name",state.at("id").get<std::string>())));}fields.push_back(initial);
        Properties form(env,window,L"상태 머신 설정",fields,machine,L"상태 머신은 고유한 문자열 변수를 사용합니다. 변수 선택지는 leaf 상태 ID와 동기화됩니다.",L"적용");
        if(!form.run())return;for(auto it=form.result.begin();it!=form.result.end();++it)machine[it.key()]=it.value();
    }
    void command(int id,int notification)override{
        if(id==2){close();return;}
        if(id==10){settings();return;}
        if(id==1){
            if(!statemachine::validID(machine.value("id",std::string())))throw std::runtime_error("상태 머신 ID는 영문·숫자·밑줄·하이픈 1~16자여야 합니다.");
            statemachine::synchronizeVariable(logicDraft,machine);
            auto charts=logicDraft.value("stateMachines",Json::array());if(adding)charts.push_back(machine);else for(auto &item:charts)if(item.value("id",std::string())==machine.value("id",std::string()))item=machine;
            logicDraft["version"]=9;logicDraft["stateMachines"]=charts;if(!logicDraft.contains("signals"))logicDraft["signals"]=Json::array();if(!logicDraft.contains("functions"))logicDraft["functions"]=Json::array();if(!logicDraft.contains("rules"))logicDraft["rules"]=Json::array();
            auto context=graphContext(env,logicDraft,Json::object());auto issue=values::validateLogic(logicDraft,context);if(!issue.empty())throw std::runtime_error(issue);
            accepted=true;close();return;
        }
        if((id==20&&notification==LBN_DBLCLK)||id==31)id=31;
        if((id==21&&notification==LBN_DBLCLK)||id==41)id=41;
        if(id>=30&&id<=32){int index=int(SendMessageW(states,LB_GETCURSEL,0,0));bool add=id==30;if(add&&machine["states"].size()>=64)throw std::runtime_error("상태는 64개까지입니다.");if(!add&&(index<0||size_t(index)>=machine["states"].size()))return;
            Json state=add?Json{{"id",freshID(machine["states"],"state")},{"name","새 상태"},{"parentId",""},{"onEnter",Json::array()},{"onExit",Json::array()}}:machine["states"][index];
            if(id==32){for(const auto &entry:machine["states"])if(entry.value("parentId",std::string())==state.value("id",std::string()))throw std::runtime_error("자식 상태를 먼저 이동하거나 삭제하세요.");for(const auto &edge:machine["transitions"])if(edge.value("from",std::string())==state.value("id",std::string())||edge.value("to",std::string())==state.value("id",std::string()))throw std::runtime_error("이 상태를 참조하는 전이를 먼저 삭제하거나 수정하세요.");machine["states"].erase(index);refresh();return;}
            if(editStateDefinition(env,window,logicDraft,machine,state,add)){if(add)machine["states"].push_back(state);else machine["states"][index]=state;refresh();}return;
        }
        if(id>=40&&id<=42){int index=int(SendMessageW(transitions,LB_GETCURSEL,0,0));bool add=id==40;if(add&&machine["transitions"].size()>=128)throw std::runtime_error("전이는 128개까지입니다.");if(!add&&(index<0||size_t(index)>=machine["transitions"].size()))return;
            Json edge=add?Json{{"id",freshID(machine["transitions"],"transition")},{"name","새 전이"},{"from",machine.value("initial",std::string())},{"to",machine.value("initial",std::string())},{"priority",0},{"event",{{"type","start"}}},{"conditions",Json::array()},{"actions",Json::array()}}:machine["transitions"][index];
            if(id==42){machine["transitions"].erase(index);refresh();return;}TransitionEditor editor(env,window,edge,logicDraft,machine);if(editor.run()){if(add)machine["transitions"].push_back(editor.transition);else machine["transitions"][index]=editor.transition;refresh();}return;
        }
    }
};

void Manager::editStateMachine(bool add){
    int index=selected();if(!add&&(index<0||size_t(index)>=array().size()))return;
    Json candidate=draft;
    if(!candidate.contains("stateMachines"))candidate["stateMachines"]=Json::array();
    Json chart;
    if(add){
        const auto machineID=freshID(candidate["stateMachines"],"fsm"),variableID=freshID(candidate["variables"],"fsm-state");
        Json leaves=Json::array({"idle","active"});
        candidate["variables"].push_back(Json{{"id",variableID},{"name","새 상태 머신 상태"},{"scope","level"},{"type","string"},{"initial","idle"},{"options",leaves}});
        chart=Json{{"id",machineID},{"name","새 상태 머신"},{"variable","level:"+variableID},{"initial","idle"},
            {"states",Json::array({Json{{"id","idle"},{"name","대기"},{"parentId",""},{"onEnter",Json::array()},{"onExit",Json::array()}},Json{{"id","active"},{"name","활성"},{"parentId",""},{"onEnter",Json::array()},{"onExit",Json::array()}}})},{"transitions",Json::array()}};
    }else chart=array()[index];
    StateMachineEditor editor(env,window,candidate,chart,add);if(editor.run()){draft=std::move(editor.logicDraft);stateMachinesTab=true;refresh(add?int(draft["stateMachines"].size())-1:index);}
}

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
            if(version>=9){if(!expected.contains("stateMachines"))expected["stateMachines"]=Json::array();}else expected.erase("stateMachines");
        }
        if(localOnly){draft=expected;accepted=true;close();return;}
        Json request;
        if(componentsMode){
            auto revision=env.state.value("projectRevision","");if(revision.empty())throw std::runtime_error("프로젝트 수정 번호를 받지 못했습니다. 창을 다시 여세요.");
            request={{"type","componentsSet"},{"componentsJSON",draft.dump()},{"selection",object.at("id")},{"baseProjectRevision",revision}};
        }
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
    if (id == 10 || id == 11 || id == 12 || id == 13 || id == 15) { rulesTab = id == 11; signalsTab=id==12; functionsTab=id==13; stateMachinesTab=id==15; refresh(); return; }
    if (id == 20) { if (notification == LBN_DBLCLK) id = 31; else { describe(); return; } }
    int index = selected();
    if (id == 30 || id == 31) {
        if (id == 30 && !componentsMode && array().size() >= (stateMachinesTab?16u:functionsTab ? 32u : signalsTab ? env.catalog.at("limits").value("signals",32u) : 128u)) throw std::runtime_error("이 목록의 최대 항목 수에 도달했습니다.");
        if (componentsMode) editComponent(id == 30); else if(stateMachinesTab)editStateMachine(id==30); else if(functionsTab)editFunctionEntry(id==30); else if (signalsTab) editSignal(id==30); else if (rulesTab) editRule(id == 30); else editVariable(id == 30);
    } else if (index >= 0 && id >= 32 && id <= 34) {
        if (componentsMode) { if (id == 32) {auto key=componentIDs.at(index);if(key.rfind("custom:", 0) == 0){auto identifier=key.substr(7);draft["custom"].erase(identifier);if(draft["custom"].empty())draft.erase("custom");}else draft.erase(key);} }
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
    if (catalog.value("version",0) != 18) throw std::runtime_error("컴포넌트 카탈로그를 불러오지 못했습니다. 편집기를 다시 실행하세요.");
    Environment e{instance,font,dpi,state,catalog,state.at("scene").at("objects"),std::move(send)};
    const auto inputs=state.value("prefabInputs",Json::object());
    if(state.contains("prefabRootId"))for(auto &object:e.objects)if(object.at("id")==state.at("prefabRootId"))object["_prefabRoot"]=true;
    for(const auto &input:inputs.value("actors",Json::array())){Json actor={{"id","binding:"+input.at("id").get<std::string>()},{"name","입력 · "+input.at("name").get<std::string>()},{"type","actor"},{"_prefabInput",true}};if(input.contains("requires"))actor["requires"]=input.at("requires");e.objects.push_back(actor);}
    if(state.contains("prefabInputs")){e.state["levels"]=Json::array();for(const auto &input:inputs.value("portals",Json::array()))e.state["levels"].push_back(Json{{"id","binding:"+input.at("id").get<std::string>()},{"name","입력 · "+input.at("name").get<std::string>()},{"gates",Json::array()}});}
    return e;
}
std::vector<std::pair<std::string,std::string>> componentFieldKinds() {
    return {{"boolean","참/거짓"},{"number","숫자"},{"string","문자열"},
        {"array:boolean","참/거짓 배열"},{"array:number","숫자 배열"},{"array:string","문자열 배열"},
        {"map:boolean","참/거짓 맵"},{"map:number","숫자 맵"},{"map:string","문자열 맵"}};
}
Json componentFieldType(const std::string &kind) {
    const auto split=kind.find(':');
    if(split==std::string::npos)return Json{{"kind",kind}};
    const auto container=kind.substr(0,split),leaf=kind.substr(split+1);
    return Json{{"kind",container},{container=="array"?"items":"values",Json{{"kind",leaf}}}};
}
std::string componentFieldKind(const Json &type) {
    if(!type.is_object())return {};
    const auto kindValue=type.value("kind",Json());if(!kindValue.is_string())return {};const auto kind=kindValue.get<std::string>();
    if(kind=="array"||kind=="map") {
        const auto child=type.value(kind=="array"?"items":"values",Json::object());
        if(!child.is_object())return {};
        const auto leafValue=child.value("kind",Json());if(!leafValue.is_string())return {};const auto leaf=leafValue.get<std::string>();
        if(leaf=="boolean"||leaf=="number"||leaf=="string")return kind+":"+leaf;
        return {};
    }
    return kind=="boolean"||kind=="number"||kind=="string"?kind:std::string();
}
bool componentFieldValueMatches(const std::string &kind,const Json &value) {
    if(kind=="boolean")return value.is_boolean();
    if(kind=="number")return value.is_number();
    if(kind=="string")return value.is_string();
    const auto split=kind.find(':');if(split==std::string::npos)return false;
    const auto container=kind.substr(0,split),leaf=kind.substr(split+1);
    auto matches=[&](const Json &item){return leaf=="boolean"?item.is_boolean():leaf=="number"?item.is_number():item.is_string();};
    if(container=="array")return value.is_array()&&value.size()<=128&&std::all_of(value.begin(),value.end(),matches);
    return container=="map"&&value.is_object()&&value.size()<=128&&std::all_of(value.begin(),value.end(),[&](const auto &item){return matches(item);});
}
bool componentTypeHasSimpleFields(const Json &definition) {
    if(!definition.is_object())return false;
    const auto schema=definition.value("typeSchema",Json::object());
    if(!schema.is_object()||!schema.contains("version")||!schema.at("version").is_number_integer()||schema.at("version").get<int>()!=1||!schema.contains("root")||!schema.at("root").is_object())return false;
    const auto &root=schema.at("root");
    if(!root.contains("kind")||!root.at("kind").is_string()||root.at("kind").get<std::string>()!="record"||!root.contains("fields")||!root.at("fields").is_array()||root.at("fields").empty())return false;
    for(const auto &field:root.at("fields"))if(!field.is_object()||!field.contains("name")||!field.at("name").is_string()||!field.contains("type")||componentFieldKind(field.at("type")).empty())return false;
    return true;
}
class ComponentTypesEditor : public Modal {
    HWND typeList=nullptr,fieldList=nullptr,idInput=nullptr,nameInput=nullptr;
    std::string revision;
    Json definitions=Json::array(),expected=Json::array();
    bool pending=false,stale=false;
    int currentType=-1;
    int selectedType()const{return int(SendMessageW(typeList,LB_GETCURSEL,0,0));}
    void syncCurrent() {
        if(currentType<0||size_t(currentType)>=definitions.size())return;
        definitions[currentType]["id"]=narrowStrict(text(idInput));
        definitions[currentType]["name"]=narrowStrict(text(nameInput));
    }
    void loadSelected() {
        currentType=selectedType();SendMessageW(fieldList,LB_RESETCONTENT,0,0);
        if(currentType<0||size_t(currentType)>=definitions.size()){
            SetWindowTextW(idInput,L"");SetWindowTextW(nameInput,L"");
            for(int controlID:{24,25,30,31,32})EnableWindow(GetDlgItem(window,controlID),FALSE);
            return;
        }
        const auto &definition=definitions[currentType];SetWindowTextW(idInput,wide(definition.value("id","")).c_str());SetWindowTextW(nameInput,wide(definition.value("name","")).c_str());
        EnableWindow(GetDlgItem(window,24),TRUE);EnableWindow(GetDlgItem(window,25),TRUE);
        if(!componentTypeHasSimpleFields(definition)){
            SendMessageW(fieldList,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(L"중첩 record/복합 descriptor는 고급 JSON 편집에서 보존·수정합니다."));
            for(int controlID:{30,31,32})EnableWindow(GetDlgItem(window,controlID),FALSE);
            return;
        }
        for(int controlID:{30,31,32})EnableWindow(GetDlgItem(window,controlID),TRUE);
        auto initial=definition.value("initial",Json::object());if(!initial.is_object())initial=Json::object();
        for(const auto &field:definition.at("typeSchema").at("root").at("fields")) {
            const auto name=field.value("name","");const auto kind=componentFieldKind(field.at("type"));const auto value=initial.value(name,Json());
            const auto line=wide(name)+L" · "+wide(kind)+L" · "+display(value);SendMessageW(fieldList,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(line.c_str()));
        }
    }
    void refreshTypes(int select=-1) {
        SendMessageW(typeList,LB_RESETCONTENT,0,0);
        for(const auto &definition:definitions){auto title=wide(definition.value("name",definition.value("id",""))+" · "+definition.value("id",""));SendMessageW(typeList,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(title.c_str()));}
        const auto count=SendMessageW(typeList,LB_GETCOUNT,0,0);
        if(count){if(select<0)select=0;SendMessageW(typeList,LB_SETCURSEL,std::clamp(select,0,int(count)-1),0);}
        else SendMessageW(typeList,LB_SETCURSEL,-1,0);
        loadSelected();
    }
    void addType() {
        syncCurrent();std::string id;for(int n=1;;++n){id="component-"+std::to_string(n);if(!find(definitions,id))break;}
        if(definitions.size()>=32)throw std::runtime_error("사용자 컴포넌트 타입은 프로젝트당 32개까지입니다.");
        Json field={{"name","value"},{"type",{{"kind","string"}}}};
        definitions.push_back(Json{{"id",id},{"name","새 사용자 컴포넌트"},{"typeSchema",{{"version",1},{"root",{{"kind","record"},{"fields",Json::array({field})}}}}},{"initial",{{"value",""}}}});
        refreshTypes(int(definitions.size())-1);SetFocus(idInput);SendMessageW(idInput,EM_SETSEL,0,-1);
    }
    void editType() {
        syncCurrent();const int index=currentType;if(index<0||size_t(index)>=definitions.size())return;
        const auto &definition=definitions[index];Json fields=Json::array({spec("id","타입 ID","string",definition.value("id","")),spec("name","표시 이름","string",definition.value("name",""))});
        fields[0]["maxLength"]=64;fields[1]["maxLength"]=80;
        Properties form(env,window,L"사용자 컴포넌트 이름·ID",fields,Json{{"id",definition.value("id","")},{"name",definition.value("name","")}},L"타입 ID 변경은 기존 프로젝트 사용처와 호환될 때만 저장됩니다.");if(!form.run())return;
        const auto id=form.result.at("id").get<std::string>(),name=form.result.at("name").get<std::string>();if(!validID(id)||name.empty()||name.size()>320)throw std::runtime_error("타입 ID와 이름을 확인하세요.");
        for(size_t i=0;i<definitions.size();++i)if(int(i)!=index&&definitions[i].value("id","")==id)throw std::runtime_error("이미 사용 중인 타입 ID입니다.");
        definitions[index]["id"]=id;definitions[index]["name"]=name;refreshTypes(index);
    }
    void editField(bool add) {
        syncCurrent();const int index=currentType;if(index<0||size_t(index)>=definitions.size())return;
        if(!componentTypeHasSimpleFields(definitions[index]))throw std::runtime_error("중첩 schema는 고급 JSON 편집에서 수정하세요.");
        auto &fields=definitions[index]["typeSchema"]["root"]["fields"];const int selected=int(SendMessageW(fieldList,LB_GETCURSEL,0,0));
        if(!add&&(selected<0||size_t(selected)>=fields.size()))return;
        if(add&&fields.size()>=32)throw std::runtime_error("record 필드는 32개까지입니다.");
        const Json old=add?Json{{"name","field"},{"type",{{"kind","string"}}}}:fields[selected];const auto oldName=old.value("name","");
        const auto oldKind=componentFieldKind(old.value("type",Json::object()));auto initial=definitions[index].value("initial",Json::object());if(!initial.is_object())initial=Json::object();
        Json oldValue=initial.value(oldName,oldKind=="boolean"?Json(false):oldKind=="number"?Json(0):oldKind=="string"?Json(""):oldKind.rfind("array:",0)==0?Json::array():Json::object());
        Json kinds=Json::array();for(const auto &[value,title]:componentFieldKinds())kinds.push_back(option(value,title));
        Json fieldSpecs=Json::array({spec("name","필드 ID","string",oldName),spec("kind","데이터 종류","enum",oldKind),spec("initialJSON","초기값(JSON)","string",oldValue.dump())});
        fieldSpecs[0]["maxLength"]=64;fieldSpecs[1]["options"]=kinds;fieldSpecs[2]["multiline"]=true;fieldSpecs[2]["maxLength"]=256<<10;
        Properties form(env,window,add?L"필드 추가":L"필드 편집",fieldSpecs,Json{{"name",oldName},{"kind",oldKind},{"initialJSON",oldValue.dump()}},L"필드 하나의 이름·종류·초기값을 편집합니다. 배열·맵 초기값은 JSON 배열·객체로 입력하세요.");if(!form.run())return;
        const auto name=form.result.at("name").get<std::string>(),kind=form.result.at("kind").get<std::string>();if(!validID(name))throw std::runtime_error("필드 ID는 영문·숫자·밑줄·하이픈으로 지정하세요.");
        for(size_t i=0;i<fields.size();++i)if((add||int(i)!=selected)&&fields[i].value("name","")==name)throw std::runtime_error("중복된 필드 ID입니다.");
        Json value;try{value=Json::parse(form.result.at("initialJSON").get<std::string>());}catch(...){throw std::runtime_error("초기값 JSON을 확인하세요.");}
        if(!componentFieldValueMatches(kind,value))throw std::runtime_error("초기값 JSON과 선택한 데이터 종류가 맞지 않습니다.");
        Json field={{"name",name},{"type",componentFieldType(kind)}};Json nextInitial=initial.is_object()?initial:Json::object();if(oldName!=name)nextInitial.erase(oldName);nextInitial[name]=std::move(value);
        if(nextInitial.dump().size()>(256u<<10))throw std::runtime_error("record 초기 JSON은 256 KiB 이하여야 합니다.");
        if(add)fields.push_back(std::move(field));else fields[selected]=std::move(field);definitions[index]["initial"]=std::move(nextInitial);refreshTypes(index);
    }
    void removeField() {
        syncCurrent();if(currentType<0||size_t(currentType)>=definitions.size()||!componentTypeHasSimpleFields(definitions[currentType]))return;
        auto &fields=definitions[currentType]["typeSchema"]["root"]["fields"];const int selected=int(SendMessageW(fieldList,LB_GETCURSEL,0,0));
        if(selected<0||size_t(selected)>=fields.size())return;if(fields.size()<=1)throw std::runtime_error("record에는 필드가 하나 이상 있어야 합니다.");
        const auto name=fields[selected].value("name","");fields.erase(fields.begin()+selected);if(!definitions[currentType].contains("initial")||!definitions[currentType]["initial"].is_object())definitions[currentType]["initial"]=Json::object();definitions[currentType]["initial"].erase(name);refreshTypes(currentType);
    }
    void removeType() {
        syncCurrent();const int index=currentType;if(index<0||size_t(index)>=definitions.size())return;definitions.erase(definitions.begin()+index);refreshTypes(std::max(0,index-1));
    }
    void advancedJSON() {
        syncCurrent();Json fields=Json::array({spec("definitionsJSON","정의 배열(JSON)","string",definitions.dump(2))});fields[0]["multiline"]=true;fields[0]["maxLength"]=1<<20;
        Properties form(env,window,L"고급 사용자 컴포넌트 JSON",fields,Json{{"definitionsJSON",definitions.dump(2)}},L"중첩 record와 기존 복합 descriptor를 직접 편집할 때 사용합니다. 저장 시 호스트가 전체 사용처를 검사합니다.");if(!form.run())return;
        const auto raw=form.result.at("definitionsJSON").get<std::string>();if(raw.size()>(1u<<20))throw std::runtime_error("사용자 컴포넌트 정의는 UTF-8 1 MiB까지입니다.");
        std::vector<std::set<std::string>> objectKeys;auto callback=[&](int,Json::parse_event_t event,Json &value){if(event==Json::parse_event_t::object_start)objectKeys.emplace_back();else if(event==Json::parse_event_t::key){if(objectKeys.empty()||!objectKeys.back().insert(value.get<std::string>()).second)throw std::runtime_error("JSON 객체에 중복된 필드가 있습니다.");}else if(event==Json::parse_event_t::object_end&&!objectKeys.empty())objectKeys.pop_back();return true;};
        auto parsed=Json::parse(raw,callback);if(!parsed.is_array())throw std::runtime_error("사용자 컴포넌트 정의는 JSON 배열이어야 합니다.");
        for(const auto &definition:parsed)if(!definition.is_object()||!definition.contains("id")||!definition.at("id").is_string()||!definition.contains("name")||!definition.at("name").is_string())throw std::runtime_error("각 타입 정의에 문자열 ID와 표시 이름이 필요합니다.");
        definitions=std::move(parsed);refreshTypes();
    }
    void apply() {
        syncCurrent();if(stale)throw std::runtime_error("다른 작업이 프로젝트를 변경했습니다. 최신 프로젝트에서 다시 여세요.");
        if(env.state.value("playing",false))throw std::runtime_error("플레이를 중지한 뒤 적용하세요. 입력한 초안은 보존했습니다.");
        if(revision.empty())throw std::runtime_error("프로젝트 수정 번호를 받지 못했습니다. 창을 다시 여세요.");
        if(definitions.size()>32)throw std::runtime_error("사용자 컴포넌트 타입은 프로젝트당 32개까지입니다.");
        std::set<std::string> reserved{"render","collider","trigger","controller","gameplay","custom"};
        auto projectFormat=env.state.value("projectFormat",0);
        if(projectFormat>=30){reserved.insert("light");reserved.insert("animation");}
        std::set<std::string> ids;for(const auto &definition:definitions){const auto id=definition.value("id","");const auto name=definition.value("name","");const auto characters=std::count_if(name.begin(),name.end(),[](unsigned char byte){return(byte&0xc0)!=0x80;});auto lower=id;std::transform(lower.begin(),lower.end(),lower.begin(),[](unsigned char c){return char(std::tolower(c));});
            if(!validID(id)||name.empty()||characters>80||!ids.insert(id).second||reserved.find(lower)!=reserved.end())throw std::runtime_error("타입 ID·표시 이름의 형식과 중복을 확인하세요.");}
        expected=definitions;const auto raw=expected.dump();if(raw.size()>(1u<<20))throw std::runtime_error("사용자 컴포넌트 정의는 UTF-8 1 MiB까지입니다.");
        if(expected==env.state.value("componentTypes",Json::array())){accepted=true;close();return;}
        Json request={{"type","componentTypesSet"},{"componentTypesJSON",raw},{"baseProjectRevision",revision}};if(request.dump().size()>3145728)throw std::runtime_error("적용 요청은 UTF-8 3 MiB까지입니다.");
        pending=true;for(int controlID:{1,2,20,21,22,23,24,25,26,30,31,32,33})EnableWindow(GetDlgItem(window,controlID),FALSE);
        error(L"호스트가 사용자 컴포넌트 정의와 모든 사용처를 검증하고 저장하는 중입니다…");env.send(std::move(request));
    }
    void showAuthoringHelp() {
        static constexpr wchar_t help[] = LR"HELP(필드 작성
기본 폼은 참/거짓·숫자·문자열과 같은 종류의 값을 담는 배열·맵을 지원합니다. 배열 예: [1, 2]. 맵 예: {"left": 1}. 새 필드의 초기값은 타입 정의의 기본값이며 기존 값은 자동 변환되지 않습니다.

한도
타입은 프로젝트당 32개, 각 record는 1~32개 필드입니다. ID는 고유한 영문·숫자·밑줄·하이픈 1~64자입니다. 기본 폼 배열·맵은 128개 항목까지, 한 타입의 전체 초기 record는 256 KiB까지입니다. 전체 정의는 1 MiB까지입니다.

중첩 구조와 저장
중첩 record는 고급 JSON 편집을 사용하세요. 저장은 모든 엔티티와 프리팹 인스턴스를 검증한 뒤 원자 적용합니다. 기존 값이 새 타입과 맞지 않으면 기존 사용처의 필드/종류를 맞추거나 해당 사용자 컴포넌트를 제거한 뒤 다시 적용하세요. 프로젝트 revision이 오래됐다는 오류가 나면 창을 닫을 때 미적용 초안이 사라집니다. 필요한 초안을 별도 메모로 보관한 뒤 창을 닫고 최신 프로젝트에서 다시 여세요.)HELP";
        MessageBoxW(window,help,L"사용자 컴포넌트 작성 도움말",MB_OK|MB_ICONINFORMATION);
    }
public:
    ComponentTypesEditor(HWND owner,Environment &env) : Modal(env),revision(env.state.value("projectRevision","")),definitions(env.state.value("componentTypes",Json::array())) {
        create(owner,L"사용자 컴포넌트 정의",1040,760,L"Vibereal.ComponentTypes");
        label(L"record 필드를 이름·종류·초기값으로 작성합니다. scalar와 scalar 배열·맵을 지원합니다. 기존 중첩 schema는 고급 JSON에서 보존·수정할 수 있습니다.",16,16,990,52);
        label(L"컴포넌트 타입",16,82,290);typeList=list(20,16,110,310,500);
        button(L"추가",21,16,624,88);button(L"이름/ID 편집",22,112,624,120);button(L"삭제",23,240,624,86);
        label(L"타입 ID",350,82,250);idInput=control(L"EDIT",L"",WS_BORDER|WS_TABSTOP|ES_AUTOHSCROLL,24,350,108,280,28);
        label(L"표시 이름",650,82,250);nameInput=control(L"EDIT",L"",WS_BORDER|WS_TABSTOP|ES_AUTOHSCROLL,25,650,108,330,28);
        label(L"필드 · 초기값",350,152,500);fieldList=list(26,350,180,630,430);
        button(L"필드 추가",30,350,624,105);button(L"필드 편집",31,463,624,105);button(L"필드 삭제",32,576,624,105);button(L"고급 JSON…",33,690,624,150);button(L"작성 도움말",34,848,624,132);
        feedback=label(L"적용할 때 전체 프로젝트 revision과 인스턴스를 다시 검사합니다. 기존 값이 새 필드 형식과 맞지 않으면 변경은 저장되지 않습니다.",16,670,1000,38);
        button(L"취소",2,834,710,90);button(L"적용",1,930,710,90);refreshTypes();
    }
    void close() override {if(!pending)Modal::close();}
    void command(int id,int notice) override {
        if(id==2){close();return;}
        if(id==20&&notice==LBN_SELCHANGE){syncCurrent();loadSelected();return;}
        if(id==24&&notice==EN_CHANGE&&currentType>=0){definitions[currentType]["id"]=narrowStrict(text(idInput));return;}
        if(id==25&&notice==EN_CHANGE&&currentType>=0){definitions[currentType]["name"]=narrowStrict(text(nameInput));return;}
        if(id==34){showAuthoringHelp();return;}
        if(stale)throw std::runtime_error("다른 작업이 프로젝트를 변경했습니다. 초안은 보존했습니다. 창을 닫고 최신 프로젝트에서 다시 여세요.");
        if(id==21){addType();return;}if(id==22){editType();return;}if(id==23){removeType();return;}
        if(id==30){editField(true);return;}if(id==31){editField(false);return;}if(id==32){removeField();return;}if(id==33){advancedJSON();return;}if(id==1)apply();
    }
    void received(const Json &message) {
        const auto type=message.value("type","");
        if(type=="connectionError"){pending=false;stale=true;for(int controlID:{1,20,21,22,23,24,25,26,30,31,32,33})EnableWindow(GetDlgItem(window,controlID),FALSE);EnableWindow(GetDlgItem(window,2),TRUE);error(wide(message.value("message","호스트 연결이 끊겼습니다.")));return;}
        if(type=="notice"&&!message.value("pending",false)&&pending){pending=false;for(int controlID:{1,2,20,21,22,23,24,25,26,30,31,32,33})EnableWindow(GetDlgItem(window,controlID),TRUE);error(wide(message.value("message","사용자 컴포넌트 정의를 저장하지 못했습니다.")));return;}
        if(type!="state")return;const bool changed=message.value("projectRevision","")!=revision;if(!changed)return;
        if(pending&&message.value("componentTypes",Json::array())==expected){pending=false;accepted=true;close();return;}
        stale=true;if(!pending)error(L"다른 작업이 프로젝트를 변경했습니다. 초안은 보존했으며 최신 프로젝트에서 다시 여세요.");
    }
};
HWND runtimeWindow = nullptr, runtimeText = nullptr, runtimeBreakpointField = nullptr;
HWND runtimePauseButton = nullptr, runtimeResumeButton = nullptr, runtimeStepButton = nullptr, runtimeApplyButton = nullptr;
Json runtimeValues = Json::object();
Json runtimeRuleTrace = Json::array();
Json runtimeFunctionTrace = Json::array();
Json runtimeComponentTrace = Json::object();
Json runtimeDebuggerTrace = Json::object();
bool runtimeFunctionTraceTruncated = false;
std::uint64_t runtimeFunctionTraceOmitted = 0;
bool runtimePlaying = false;
Send runtimeSend;
std::vector<std::string> runtimeBreakpoints;
std::int64_t runtimeDebuggerSequence = 0;
constexpr int RuntimePauseCommand = 20, RuntimeResumeCommand = 21, RuntimeStepCommand = 22, RuntimeApplyCommand = 23;
void sendRuntimeDebuggerCommand(const std::string &command) {
    if(!runtimeSend||!runtimeBreakpointField)return;
    try {
        std::stringstream input(narrowStrict(forms::text(runtimeBreakpointField)));
        std::vector<std::string> breakpoints;std::string key;
        while(std::getline(input,key,',')) {
            auto first=key.find_first_not_of(" \t\r\n"),last=key.find_last_not_of(" \t\r\n");
            if(first==std::string::npos)continue;key=key.substr(first,last-first+1);
            const bool valid=!key.empty()&&key.size()<=256&&std::all_of(key.begin(),key.end(),[](unsigned char c){return (c>='A'&&c<='Z')||(c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='_'||c==':'||c=='/'||c=='#'||c=='.'||c=='['||c==']'||c=='-';});
            if(!valid||breakpoints.size()>=16||std::find(breakpoints.begin(),breakpoints.end(),key)!=breakpoints.end())throw std::runtime_error("중단점은 올바른 키 16개까지 설정할 수 있습니다.");
            breakpoints.push_back(key);
        }
        if(runtimeDebuggerSequence>=9007199254740990LL)throw std::runtime_error("디버거 명령 순서 한도에 도달했습니다. 플레이를 다시 시작하세요.");
        runtimeBreakpoints=std::move(breakpoints);++runtimeDebuggerSequence;
        runtimeSend(Json{{"type","input"},{"keys",Json::array()},{"jump",0},{"interact",0},{"paused",false},
            {"debugger",{{"sequence",runtimeDebuggerSequence},{"command",command},{"breakpoints",runtimeBreakpoints}}}});
    } catch(const std::exception &error) {
        MessageBoxW(runtimeWindow,wide(error.what()).c_str(),L"실행 디버거",MB_OK|MB_ICONINFORMATION);
    }
}
void refreshRuntime() {
    if (!runtimeText || !IsWindow(runtimeText)) return;
    std::wstring s = runtimePlaying ? L"플레이 중 값 · 읽기 전용\r\n제작 초기값과 분리된 실행 상태입니다. 속도는 월드 단위/초, 각속도·방향은 도 단위입니다.\r\n충돌 필터 사용은 접촉을 보장하지 않습니다.\r\n\r\n" : L"플레이를 시작하면 실행 변수와 컴포넌트·규칙·함수 진단을 표시합니다.\r\n";
    const auto reason=runtimeDebuggerTrace.value("reason",std::string{});
    const std::map<std::string,std::wstring> reasons{{"running",L"실행 중"},{"manual",L"일시 중단"},{"breakpoint",L"중단점"},{"step",L"한 단계"},{"waiting",L"대기 중"}};
    auto reasonLabel=reasons.find(reason);s+=L"\r\n디버거: "+(reasonLabel==reasons.end()?L"실행 전":reasonLabel->second);
    if(runtimeDebuggerTrace.contains("location")&&runtimeDebuggerTrace["location"].is_string())s+=L" · "+wide(runtimeDebuggerTrace["location"].get<std::string>());
    s+=L"\r\n";
    for(const auto &entry:runtimeDebuggerTrace.value("events",Json::array())) {
        s+=L"  "+display(entry.value("sequence",Json("?")))+L" "+wide(entry.value("kind",std::string("?")))+L" · "+wide(entry.value("key",std::string("?")));
        if(entry.contains("detail"))s+=L" · "+wide(entry.value("detail",std::string{}));
        if(entry.contains("eventType"))s+=L" · "+wide(entry.value("eventType",std::string{}));
        s+=L"\r\n";
    }
    if(runtimeDebuggerTrace.value("truncated",false))s+=L"  이전 추적 "+std::to_wstring(runtimeDebuggerTrace.value("omitted",std::uint64_t{}))+L"개 생략\r\n";
    s+=L"\r\n";
    for (auto it = runtimeValues.begin(); it != runtimeValues.end(); ++it) s += wide(it.key()) + L" = " + display(it.value()) + L"\r\n";
    s += L"\r\n현재 컴포넌트 상태 (최대 256개 액터)\r\n";
    const auto componentEntries=runtimeComponentTrace.value("entries",Json::array());
    for(const auto &entry:componentEntries) {
        s+=L"\r\n"+wide(entry.value("id",std::string("?")))+L" — "+(entry.value("active",false)?L"활성":L"비활성")+L" · "+(entry.value("visible",false)?L"표시":L"숨김")+(entry.value("renderPresent",false)?L"":L" · 렌더 컴포넌트 없음")+L"\r\n";
        if(entry.contains("body")&&entry["body"].is_object()) {
            const auto &body=entry["body"];
            s+=L"  물리 "+wide(body.value("kind",std::string("?")))+L" · "+(body.value("attached",false)?L"부착":L"분리")+L" · 충돌 그룹 "+display(body.value("collisionGroup",Json(0)))+L" · 마스크 "+display(body.value("collisionMask",Json(0)))+L" · 필터 "+(body.value("collisionEnabled",false)?L"사용":L"끔")+L"\r\n";
            s+=L"  선속도 = "+display(body.value("linearVelocity",Json(nullptr)))+L" · 각속도 = "+display(body.value("angularVelocityDegrees",Json(nullptr)))+L" 도/초\r\n";
        } else s+=L"  물리 본체 없음\r\n";
        if(entry.contains("controller")&&entry["controller"].is_object()) {
            const auto &controller=entry["controller"];const auto grounded=controller.value("grounded",Json(nullptr));const auto facing=controller.value("facingDegrees",Json(nullptr));
            const std::wstring groundText=grounded.is_null()?L"현재 없음":grounded.get<bool>()?L"예":L"아니요";
            const std::wstring facingText=facing.is_null()?L"현재 없음":display(facing)+L"°";
            s+=L"  controller 접지 = "+groundText+L" · 방향 = "+facingText+L"\r\n";
        }
    }
    if(componentEntries.empty())s+=L"  표시할 액터가 없습니다.\r\n";
    const auto omitted=runtimeComponentTrace.value("omitted",std::uint64_t{});
    if(runtimeComponentTrace.value("truncated",false))s+=L"  "+std::to_wstring(omitted)+L"개 액터를 한도 때문에 생략했습니다.\r\n";
    s += L"\r\n최근 규칙 조건 평가 (최대 16개)\r\n";
    const std::map<std::string,std::wstring> operators{{"eq",L"=="},{"ne",L"!="},{"lt",L"<"},{"lte",L"<="},{"gt",L">"},{"gte",L">="}};
    for (const auto &entry : runtimeRuleTrace) {
        const auto event = entry.value("event",Json::object());
        std::wstring eventName=wide(event.value("type",std::string("?")));
        if(event.contains("variable"))eventName+=L" "+wide(event.value("variable",std::string{}));
        if(event.contains("name"))eventName+=L" "+wide(event.value("name",std::string{}));
        if(entry.value("result",std::string{})=="event-mismatch") {
            const auto mismatch=entry.value("mismatch",Json::object());
            const std::map<std::string,std::wstring> labels{{"source",L"발생 액터"},{"variable",L"변수 주소"},{"name",L"신호 이름"}};
            const auto reason=mismatch.value("reason",std::string{});
            const auto label=labels.find(reason);
            const std::wstring labelText=label==labels.end()?L"이벤트 필터":label->second;
            s+=L"\r\n"+eventName+L" · 규칙 ";
            if(entry.contains("name"))s+=wide(entry.value("name",std::string{}))+L" · ";
            s+=wide(entry.value("ruleId",std::string("?")));
            if(entry.contains("owner"))s+=L" · 액터 "+wide(entry.value("owner",std::string{}));
            s+=L" — 이벤트 필터 불일치\r\n  "+labelText+L": "+wide(mismatch.value("actual",std::string("?")))+L" ≠ "+wide(mismatch.value("expected",std::string("?")))+L"\r\n";
            continue;
        }
        const bool passed=entry.value("result",std::string{})=="condition-pass";
        s+=L"\r\n"+eventName+L" · 규칙 ";
        if(entry.contains("name"))s+=wide(entry.value("name",std::string{}))+L" · ";
        s+=wide(entry.value("ruleId",std::string("?")));
        if(entry.contains("owner"))s+=L" · 액터 "+wide(entry.value("owner",std::string{}));
        s+=passed?L" — 조건 충족\r\n":L" — 조건 불일치\r\n";
        for(const auto &condition:entry.value("conditions",Json::array())) {
            const auto op=condition.value("op",std::string("?"));
            const auto label=operators.find(op);
            s+=L"  "+wide(condition.value("variable",std::string("?")))+L": "+
                wide(condition.value("actual",std::string("?")))+L" "+
                (label==operators.end()?L"?":label->second)+L" "+
                wide(condition.value("expected",std::string("?")))+
                (condition.value("passed",false)?L"  통과\r\n":L"  실패\r\n");
        }
        if(entry.value("truncated",false))s+=L"  나머지 조건은 생략했습니다.\r\n";
        if(entry.value("shortCircuited",false))s+=L"  실패한 조건 뒤는 평가하지 않았습니다.\r\n";
    }
    if(runtimeRuleTrace.empty())s+=L"  아직 평가된 규칙이 없습니다.\r\n";
    s+=L"\r\n최근 함수 호출 (최대 16개)\r\n";
    for(const auto &entry:runtimeFunctionTrace) {
        std::vector<std::wstring> path;
        for(const auto &function:entry.value("path",Json::array())) {
            const auto container=function.value("container",std::string("?"));
            auto owner=container;if(function.contains("containerId"))owner+="/"+function.value("containerId",std::string{});
            const auto instance=function.contains("instanceOwner")?" @"+function.value("instanceOwner",std::string{}):std::string{};
            path.push_back(wide(owner+":"+function.value("functionId",std::string("?"))+" ("+function.value("name",std::string("?"))+")"+instance));
        }
        std::wstring pathText;
        for(const auto &part:path){if(!pathText.empty())pathText+=L" → ";pathText+=part;}
        const auto origin=entry.value("origin",Json::object());std::wstring rootAddress=L"실행";
        if(origin.contains("root")){const auto root=origin.value("root",Json::object());const auto scope=root.contains("containerId")?root.value("container",std::string("?"))+"/"+root.value("containerId",std::string{})+"/":root.value("container",std::string{})+"/";rootAddress=wide(root.value("kind",std::string("실행"))+" "+scope+root.value("id",std::string("?")));}
        const auto source=origin.contains("taskName")?L"작업 "+wide(origin.value("taskName",std::string{}))+L" · 액터 "+wide(origin.value("owner",std::string("?")))+L" · 출처 "+rootAddress:rootAddress;
        const auto state=entry.value("status",std::string{})=="running"?(entry.value("suspended",false)?L"대기 중":L"실행 중"):L"반환";
        s+=L"\r\n"+source+L" — "+state+L" · "+pathText+L"\r\n";
        for(const auto &value:entry.value("parameters",Json::array()))s+=L"  인자 "+wide(value.value("name",std::string("?")))+L" ("+wide(value.value("id",std::string("?")))+L") = "+wide(value.value("value",std::string("?")))+L"\r\n";
        for(const auto &value:entry.value("locals",Json::array()))s+=L"  지역 변수 "+wide(value.value("name",std::string("?")))+L" ("+wide(value.value("id",std::string("?")))+L") = "+wide(value.value("value",std::string("?")))+L"\r\n";
        if(entry.contains("returnValue"))s+=L"  반환값 = "+wide(entry.value("returnValue",std::string{}))+L"\r\n";
    }
    if(runtimeFunctionTrace.empty())s+=L"  아직 호출된 함수가 없습니다.\r\n";
    if(runtimeFunctionTraceTruncated)s+=L"  이전 호출 "+std::to_wstring(runtimeFunctionTraceOmitted)+L"개를 한도 때문에 생략했습니다.\r\n";
    SetWindowTextW(runtimeText,s.c_str());
}
LRESULT CALLBACK runtimeProc(HWND w, UINT msg, WPARAM wp, LPARAM lp) {
    switch (msg) {
    case WM_SIZE:
        if(runtimeText)MoveWindow(runtimeText,10,82,std::max(1,int(LOWORD(lp))-20),std::max(1,int(HIWORD(lp))-92),TRUE);
        if(runtimeBreakpointField)MoveWindow(runtimeBreakpointField,10,45,std::max(1,int(LOWORD(lp))-158),27,TRUE);
        if(runtimeApplyButton)MoveWindow(runtimeApplyButton,std::max(10,int(LOWORD(lp))-140),45,130,27,TRUE);
        return 0;
    case WM_COMMAND:
        if(HIWORD(wp)==BN_CLICKED) {
            switch(LOWORD(wp)) {
            case RuntimePauseCommand:sendRuntimeDebuggerCommand("pause");return 0;
            case RuntimeResumeCommand:sendRuntimeDebuggerCommand("resume");return 0;
            case RuntimeStepCommand:sendRuntimeDebuggerCommand("step");return 0;
            case RuntimeApplyCommand:sendRuntimeDebuggerCommand("breakpoints");return 0;
            }
        }
        break;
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
void componentTypes(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Json &state,Send send) {
    try {
        auto env=environment(instance,font,dpi,state,std::move(send));
        if(env.state.value("playing",false)||env.state.value("projectRevision",std::string{}).empty())throw std::runtime_error("프로젝트를 편집할 수 있는 상태인지 확인하세요.");
        ComponentTypesEditor editor(owner,env);typesActive=&editor;editor.run();typesActive=nullptr;
    }catch(const std::exception &e){typesActive=nullptr;MessageBoxW(owner,wide(e.what()).c_str(),L"사용자 컴포넌트",MB_OK|MB_ICONINFORMATION);}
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
void runtime(HWND owner, HINSTANCE instance, HFONT font, int dpi, Send send) {
    runtimeSend=std::move(send);
    if (!runtimeWindow || !IsWindow(runtimeWindow)) {
        WNDCLASSEXW cls{sizeof(cls)}; cls.hInstance = instance; cls.lpfnWndProc = runtimeProc;
        cls.lpszClassName = L"Vibereal.RuntimeVariables"; cls.hCursor = LoadCursor(nullptr,IDC_ARROW); RegisterClassExW(&cls);
        runtimeWindow = CreateWindowExW(WS_EX_CONTROLPARENT,cls.lpszClassName,L"실행 변수 · 실행 진단",WS_OVERLAPPEDWINDOW,
            CW_USEDEFAULT,CW_USEDEFAULT,MulDiv(650,dpi,96),MulDiv(430,dpi,96),owner,nullptr,instance,nullptr);
        if (!runtimeWindow) return;
        chrome::darkTitle(runtimeWindow);
        runtimePauseButton=CreateWindowExW(0,L"BUTTON",L"일시 중단",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,10,10,110,27,runtimeWindow,reinterpret_cast<HMENU>(RuntimePauseCommand),instance,nullptr);
        runtimeResumeButton=CreateWindowExW(0,L"BUTTON",L"계속",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,126,10,110,27,runtimeWindow,reinterpret_cast<HMENU>(RuntimeResumeCommand),instance,nullptr);
        runtimeStepButton=CreateWindowExW(0,L"BUTTON",L"한 단계",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,242,10,110,27,runtimeWindow,reinterpret_cast<HMENU>(RuntimeStepCommand),instance,nullptr);
        runtimeBreakpointField=CreateWindowExW(WS_EX_CLIENTEDGE,L"EDIT",L"",WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_AUTOHSCROLL,10,45,480,27,runtimeWindow,nullptr,instance,nullptr);
        runtimeApplyButton=CreateWindowExW(0,L"BUTTON",L"중단점 적용",WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,500,45,130,27,runtimeWindow,reinterpret_cast<HMENU>(RuntimeApplyCommand),instance,nullptr);
        for(HWND control:{runtimePauseButton,runtimeResumeButton,runtimeStepButton,runtimeBreakpointField,runtimeApplyButton})SendMessageW(control,WM_SETFONT,reinterpret_cast<WPARAM>(font),TRUE);
        runtimeText = CreateWindowExW(0,L"EDIT",L"",WS_CHILD | WS_VISIBLE | WS_TABSTOP | ES_MULTILINE | ES_READONLY | WS_VSCROLL,
            10,82,600,320,runtimeWindow,nullptr,instance,nullptr);
        SendMessageW(runtimeText,WM_SETFONT,reinterpret_cast<WPARAM>(font),TRUE); chrome::styleText(runtimeText,chrome::Surface::Panel);
        RECT r;GetClientRect(runtimeWindow,&r);MoveWindow(runtimeText,10,82,r.right-20,r.bottom-92,TRUE);
    }
    std::wstring breakpointText;for(const auto &key:runtimeBreakpoints){if(!breakpointText.empty())breakpointText+=L", ";breakpointText+=wide(key);}if(runtimeBreakpointField)SetWindowTextW(runtimeBreakpointField,breakpointText.c_str());
    refreshRuntime(); ShowWindow(runtimeWindow,SW_SHOWNORMAL);SetForegroundWindow(runtimeWindow);
}
void packet(const Json &message) {
    if (active) active->received(message);
    if (typesActive) typesActive->received(message);
    if (message.value("type","") == "connectionError") {
        runtimePlaying = false; runtimeValues = Json::object(); runtimeRuleTrace=Json::array();runtimeFunctionTrace=Json::array();runtimeComponentTrace=Json::object();runtimeFunctionTraceTruncated=false;runtimeFunctionTraceOmitted=0; refreshRuntime();
    } else if (message.value("type","") == "state") {
        runtimePlaying = message.value("playing",false);
        if (!runtimePlaying) {runtimeValues = Json::object();runtimeRuleTrace=Json::array();runtimeFunctionTrace=Json::array();runtimeComponentTrace=Json::object();runtimeFunctionTraceTruncated=false;runtimeFunctionTraceOmitted=0;}
        refreshRuntime();
    } else if (message.value("type","") == "frame") {
        const auto &frame=message.at("frame");
        runtimeValues = frame.value("logic",Json::object()).value("variables",Json::object());
        runtimeRuleTrace=frame.value("ruleTrace",Json::object()).value("entries",Json::array());
        const auto functionTrace=frame.value("functionTrace",Json::object());
        runtimeComponentTrace=frame.value("componentTrace",Json::object());
        runtimeFunctionTrace=functionTrace.value("entries",Json::array());
        runtimeFunctionTraceTruncated=functionTrace.value("truncated",false);
        runtimeFunctionTraceOmitted=functionTrace.value("omitted",std::uint64_t{});
        runtimeDebuggerTrace=frame.value("debuggerTrace",Json::object());
        runtimeBreakpoints=runtimeDebuggerTrace.value("breakpoints",std::vector<std::string>{});
        if (runtimeWindow && IsWindowVisible(runtimeWindow)) refreshRuntime();
    }
}
} // namespace behaviorui
