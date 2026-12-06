#pragma once
#include <algorithm>
#include <set>
#include <stdexcept>
#include <string>
#include <vector>
#include "../windows/vendor/json.hpp"

namespace behaviorui::statemachine {
using Json = nlohmann::json;

inline std::string variableReference(const Json &value) {
    const auto scope=value.value("scope",std::string());
    const auto id=value.value("id",std::string());
    if(scope=="entity")return "entity:"+value.value("owner",std::string())+":"+id;
    return scope+":"+id;
}

inline bool validID(const std::string &value) {
    return !value.empty()&&value.size()<=16&&std::all_of(value.begin(),value.end(),[](unsigned char ch){
        return (ch>='a'&&ch<='z')||(ch>='A'&&ch<='Z')||(ch>='0'&&ch<='9')||ch=='_'||ch=='-';
    });
}

inline std::vector<std::string> leafIDs(const Json &machine) {
    if(!machine.contains("states")||!machine.at("states").is_array())throw std::runtime_error("상태 목록이 필요합니다.");
    const auto &states=machine.at("states");
    if(states.size()<2||states.size()>64)throw std::runtime_error("상태는 2~64개까지 만들 수 있습니다.");
    std::set<std::string> ids,parents;
    for(const auto &state:states){
        if(!state.is_object()||!state.contains("id")||!state.at("id").is_string())throw std::runtime_error("상태 ID를 확인하세요.");
        const auto id=state.at("id").get<std::string>();
        if(!validID(id)||!ids.insert(id).second)throw std::runtime_error("상태 ID는 고유한 영문·숫자·밑줄·하이픈 1~16자여야 합니다.");
    }
    for(const auto &state:states){
        const auto parent=state.value("parentId",std::string());
        if(!parent.empty()&&!ids.count(parent))throw std::runtime_error("상태 부모를 찾을 수 없습니다.");
        if(!parent.empty())parents.insert(parent);
    }
    for(const auto &state:states){
        std::set<std::string> seen;std::string id=state.at("id").get<std::string>();unsigned depth=0;
        while(!id.empty()){
            if(!seen.insert(id).second)throw std::runtime_error("상태 계층에 순환이 있습니다.");
            if(++depth>8)throw std::runtime_error("상태 계층은 8단계까지입니다.");
            const Json *current=nullptr;
            for(const auto &candidate:states)if(candidate.at("id")==id){current=&candidate;break;}
            if(!current)throw std::runtime_error("상태 부모를 찾을 수 없습니다.");
            id=current->value("parentId",std::string());
        }
    }
    std::vector<std::string> result;result.reserve(states.size()-parents.size());
    for(const auto &state:states){const auto id=state.at("id").get<std::string>();if(!parents.count(id))result.push_back(id);}
    if(result.size()<2)throw std::runtime_error("상태 머신에는 leaf 상태가 2개 이상 필요합니다.");
    return result;
}

inline void synchronizeVariable(Json &logic,Json &machine) {
    const auto leaves=leafIDs(machine);
    const auto reference=machine.value("variable",std::string());
    Json *variable=nullptr;
    for(auto &candidate:logic.at("variables"))if(variableReference(candidate)==reference){variable=&candidate;break;}
    if(!variable)throw std::runtime_error("상태 머신의 문자열 변수를 찾을 수 없습니다.");
    if(variable->value("type",std::string())!="string")throw std::runtime_error("상태 머신은 문자열 변수만 사용할 수 있습니다.");
    auto initial=machine.value("initial",std::string());
    if(std::find(leaves.begin(),leaves.end(),initial)==leaves.end())initial=leaves.front();
    machine["initial"]=initial;variable->at("initial")=initial;variable->at("options")=leaves;
}
}
