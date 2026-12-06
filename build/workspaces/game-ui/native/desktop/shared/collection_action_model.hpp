#pragma once

#include "../windows/vendor/json.hpp"
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <set>
#include <string>
#include <vector>

namespace collectionaction {
using Json = nlohmann::json;

inline bool scalarKind(const std::string &kind) {
    return kind == "boolean" || kind == "number" || kind == "string";
}
inline bool actorReferenceValue(const Json &value) {
    if(value.is_null())return true;
    if(!value.is_object()||value.size()!=4||!value.contains("session")||!value.contains("levelId")||!value.contains("actorId")||!value.contains("generation"))return false;
    for(auto it=value.begin();it!=value.end();++it)if(it.key()!="session"&&it.key()!="levelId"&&it.key()!="actorId"&&it.key()!="generation")return false;
    for(const auto *key:{"session","levelId","actorId"}) {
        if(!value[key].is_string())return false;
        const auto id=value[key].get<std::string>();
        if(id.empty()||id.size()>64||!std::all_of(id.begin(),id.end(),[](unsigned char c){return(c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='_'||c=='-';}))return false;
    }
    const auto &generation=value["generation"];
    return generation.is_number_integer()&&generation.get<double>()>=0&&generation.get<double>()<=9007199254740991.0;
}

inline std::string validateDescriptorNode(const Json &node,unsigned depth,unsigned &count) {
    if(!node.is_object()||node.empty()||node.size()>4||depth>8||++count>2048)return "복합 타입 descriptor 깊이·크기·속성을 확인하세요.";
    for(auto it=node.begin();it!=node.end();++it)if(it.key()!="kind"&&it.key()!="items"&&it.key()!="values"&&it.key()!="fields")return "알 수 없는 타입 descriptor 속성이 있습니다.";
    if(!node.contains("kind")||!node["kind"].is_string())return "타입 descriptor kind가 필요합니다.";
    const auto kind=node["kind"].get<std::string>();
    if(scalarKind(kind)||kind=="actor")return node.size()==1?"":"기본 타입 descriptor에 하위 항목이 있습니다.";
    if(kind=="array") {
        if(node.size()!=2||!node.contains("items"))return "array descriptor에는 items 하나가 필요합니다.";
        return validateDescriptorNode(node["items"],depth+1,count);
    }
    if(kind=="map") {
        if(node.size()!=2||!node.contains("values"))return "map descriptor에는 values 하나가 필요합니다.";
        return validateDescriptorNode(node["values"],depth+1,count);
    }
    if(kind=="record") {
        if(node.size()!=2||!node.contains("fields")||!node["fields"].is_array()||node["fields"].empty()||node["fields"].size()>32)return "record descriptor에는 1~32개 fields가 필요합니다.";
        std::set<std::string> names;
        for(const auto &field:node["fields"]) {
            if(!field.is_object()||field.size()!=2||!field.contains("name")||!field["name"].is_string()||!field.contains("type"))return "record field에는 name과 type만 필요합니다.";
            const auto name=field["name"].get<std::string>();
            if(name.empty()||name.size()>64||!std::all_of(name.begin(),name.end(),[](unsigned char c){return(c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='_'||c=='-';})||!names.insert(name).second)return "record field ID가 잘못되었거나 중복되었습니다.";
            if(auto issue=validateDescriptorNode(field["type"],depth+1,count);!issue.empty())return issue;
        }
        return {};
    }
    return "지원하지 않는 타입 descriptor kind입니다.";
}

inline std::string validateDescriptor(const Json &schema,const std::string &expectedKind) {
    if(!schema.is_object()||schema.size()!=2||!schema.contains("version")||!schema["version"].is_number_integer()||
       schema["version"]!=1||!schema.contains("root")||!schema["root"].is_object()||
       !schema["root"].contains("kind")||!schema["root"]["kind"].is_string()||schema["root"]["kind"]!=expectedKind)return "복합 변수 typeSchema를 확인하세요.";
    if(schema.dump().size()>16*1024)return "복합 변수 typeSchema는 16 KiB 이하여야 합니다.";
    unsigned count=0;return validateDescriptorNode(schema["root"],1,count);
}

inline size_t utf8Characters(const std::string &value) {
    size_t count=0;for(unsigned char c:value)if((c&0xc0)!=0x80)++count;return count;
}

inline bool unicodeWhitespace(uint32_t codepoint) {
    return (codepoint>=0x09&&codepoint<=0x0d)||codepoint==0x20||codepoint==0x85||codepoint==0xa0||
           codepoint==0x1680||(codepoint>=0x2000&&codepoint<=0x200a)||codepoint==0x2028||
           codepoint==0x2029||codepoint==0x202f||codepoint==0x205f||codepoint==0x3000;
}

inline bool onlyUnicodeWhitespace(const std::string &value) {
    if(value.empty())return true;
    for(size_t i=0;i<value.size();) {
        const auto first=static_cast<unsigned char>(value[i]);uint32_t codepoint=0;size_t width=0;
        if(first<0x80){codepoint=first;width=1;}
        else if(first>=0xc2&&first<=0xdf){codepoint=first&0x1f;width=2;}
        else if(first>=0xe0&&first<=0xef){codepoint=first&0x0f;width=3;}
        else if(first>=0xf0&&first<=0xf4){codepoint=first&0x07;width=4;}
        else return false;
        if(i+width>value.size())return false;
        for(size_t offset=1;offset<width;++offset) {
            const auto continuation=static_cast<unsigned char>(value[i+offset]);
            if((continuation&0xc0)!=0x80)return false;
            codepoint=(codepoint<<6)|(continuation&0x3f);
        }
        if((width==3&&codepoint<0x800)||(width==4&&codepoint<0x10000)||
           (codepoint>=0xd800&&codepoint<=0xdfff)||codepoint>0x10ffff||!unicodeWhitespace(codepoint))return false;
        i+=width;
    }
    return true;
}

inline std::string validateTypedValue(const Json &descriptor,const Json &value,unsigned depth,unsigned &count) {
    if(depth>8||++count>2048)return "복합 변수 초기값의 깊이·항목 수가 한도를 넘었습니다.";
    const auto kind=descriptor.value("kind","");
    if(kind=="actor")return actorReferenceValue(value)?"":"actor 값은 null 또는 유효한 액터 참조여야 합니다.";
    if(kind=="boolean")return value.is_boolean()?"":"boolean 값이 필요합니다.";
    if(kind=="number")return value.is_number()&&std::isfinite(value.get<double>())&&std::abs(value.get<double>())<=1e6?"":"number 값은 유한한 ±1000000 범위여야 합니다.";
    if(kind=="string")return value.is_string()&&utf8Characters(value.get<std::string>())<=160?"":"string 값은 160자 이하여야 합니다.";
    if(kind=="array") {
        if(!value.is_array()||value.size()>128)return "array 초기값은 128개 이하 배열이어야 합니다.";
        for(const auto &item:value)if(auto issue=validateTypedValue(descriptor["items"],item,depth+1,count);!issue.empty())return issue;
        return {};
    }
    if(kind=="map") {
        if(!value.is_object()||value.size()>128)return "map 초기값은 128개 이하 객체여야 합니다.";
        for(auto it=value.begin();it!=value.end();++it) {
            const auto &key=it.key();if(key.size()>256||utf8Characters(key)>64||onlyUnicodeWhitespace(key))return "map key는 공백이 아닌 64자 이하여야 합니다.";
            if(auto issue=validateTypedValue(descriptor["values"],it.value(),depth+1,count);!issue.empty())return issue;
        }
        return {};
    }
    if(kind=="record") {
        const auto &fields=descriptor["fields"];if(!value.is_object()||value.size()!=fields.size())return "record 초기값의 필드 구성이 descriptor와 다릅니다.";
        for(const auto &field:fields) {
            const auto key=field["name"].get<std::string>();if(!value.contains(key))return "record 초기값에 필드가 없습니다.";
            if(auto issue=validateTypedValue(field["type"],value[key],depth+1,count);!issue.empty())return issue;
        }
        return {};
    }
    return "지원하지 않는 타입 descriptor입니다.";
}

inline std::string validateInitialValue(const Json &schema,const Json &initial,const std::string &kind) {
    if(auto issue=validateDescriptor(schema,kind);!issue.empty())return issue;
    if(initial.dump().size()>256*1024)return "복합 변수 JSON은 256 KiB 이하여야 합니다.";
    unsigned count=0;if(auto issue=validateTypedValue(schema["root"],initial,1,count);!issue.empty())return issue;
    const auto actorsNull=[&](const auto &self,const Json &descriptor,const Json &value)->bool {
        const auto type=descriptor.value("kind","");
        if(type=="actor")return value.is_null();
        if(type=="array") {for(const auto &item:value)if(!self(self,descriptor["items"],item))return false;}
        else if(type=="map") {for(auto it=value.begin();it!=value.end();++it)if(!self(self,descriptor["values"],it.value()))return false;}
        else if(type=="record") {for(const auto &field:descriptor["fields"])if(!self(self,field["type"],value[field["name"].get<std::string>()]))return false;}
        return true;
    };
    return actorsNull(actorsNull,schema["root"],initial)?"":"복합 초기값의 actor 참조는 null이어야 합니다.";
}

inline std::string variableReference(const Json &variable) {
    const auto scope = variable.value("scope", "level");
    return scope + ":" + (scope == "entity" ? variable.value("owner", "") + ":" : "") +
           variable.value("id", "");
}

inline const Json *findVariable(const Json &variables, const std::string &reference) {
    if (!variables.is_array()) return nullptr;
    for (const auto &variable : variables)
        if (variable.is_object() && variableReference(variable) == reference) return &variable;
    return nullptr;
}

inline const Json *elementDescriptor(const Json &source) {
    if (!source.is_object() || !source.contains("typeSchema") || !source["typeSchema"].is_object()) return nullptr;
    const auto &schema = source["typeSchema"];
    const auto type=source.value("type", "");
    if(validateDescriptor(schema,type).size() || !schema["root"].is_object()) return nullptr;
    if (type != "array" && type != "map") return nullptr;
    const auto key = type == "array" ? "items" : "values";
    return schema["root"].contains(key) ? &schema["root"][key] : nullptr;
}

inline bool descriptorMatchesVariable(const Json &descriptor, const Json &variable) {
    if (!descriptor.is_object() || !descriptor.contains("kind") || !descriptor["kind"].is_string()) return false;
    const auto kind = descriptor["kind"].get<std::string>();
    if (kind == "boolean" || kind == "number" || kind == "string" || kind=="actor")
        return variable.value("type", "") == kind && !variable.contains("typeSchema");
    if (variable.value("type", "") != kind || !variable.contains("typeSchema") || !variable["typeSchema"].is_object()) return false;
    const auto &schema = variable["typeSchema"];
    return schema.value("version", 0) == 1 && schema.value("root", Json()) == descriptor;
}

inline std::string validateForEachBindings(const Json &action, const Json &variables) {
    if (!action.is_object() || action.value("type", "") != "forEach") return "forEach 행동을 확인하세요.";
    for (const auto *field : {"variable", "itemVariable", "indexVariable"})
        if (!action.contains(field) || !action[field].is_string() || action[field].get<std::string>().empty())
            return "순회에 필요한 변수 연결이 빠졌습니다.";
    if (!action.contains("actions") || !action["actions"].is_array()) return "순회 본문 행동 목록이 필요합니다.";
    for (auto it = action.begin(); it != action.end(); ++it) {
        const auto key = it.key();
        if (key != "type" && key != "variable" && key != "itemVariable" && key != "indexVariable" &&
            key != "keyVariable" && key != "actions") return "forEach에서 지원하지 않는 필드가 있습니다.";
    }

    const auto sourceRef = action["variable"].get<std::string>();
    const auto itemRef = action["itemVariable"].get<std::string>();
    const auto indexRef = action["indexVariable"].get<std::string>();
    const auto source = findVariable(variables, sourceRef);
    const auto item = findVariable(variables, itemRef);
    const auto index = findVariable(variables, indexRef);
    if (!source || !item || !index) return "순회 변수 연결을 찾을 수 없습니다.";
    const auto sourceType = source->value("type", "");
    if (sourceType != "array" && sourceType != "map") return "순회 대상은 배열 또는 맵이어야 합니다.";
    const auto element = elementDescriptor(*source);
    if (!element || !descriptorMatchesVariable(*element, *item)) return "순회 값 변수의 자료형이 원소 자료형과 다릅니다.";
    if (index->value("type", "") != "number" || index->contains("typeSchema")) return "순회 인덱스는 숫자 변수여야 합니다.";

    if(action.contains("keyVariable")&&!action["keyVariable"].is_string())return "순회 keyVariable 연결을 확인하세요.";
    const bool hasKey = action.contains("keyVariable")&&!action["keyVariable"].get<std::string>().empty();
    if (sourceType == "array" && hasKey) return "배열 순회에는 keyVariable을 지정하지 않습니다.";
    if (sourceType == "map" && !hasKey) return "맵 순회에는 문자열 keyVariable이 필요합니다.";
    std::set<std::string> references{sourceRef, itemRef, indexRef};
    if (references.size() != 3) return "순회 대상·값·인덱스 변수는 서로 달라야 합니다.";
    if (hasKey) {
        if (!action["keyVariable"].is_string()) return "순회 keyVariable 연결을 확인하세요.";
        const auto keyRef = action["keyVariable"].get<std::string>();
        const auto key = findVariable(variables, keyRef);
        if (!key || key->value("type", "") != "string" || key->contains("typeSchema")) return "맵 순회 keyVariable은 문자열 변수여야 합니다.";
        references.insert(keyRef);
        if (references.size() != 4) return "순회 대상·값·인덱스·키 변수는 서로 달라야 합니다.";
    }
    return {};
}
} // namespace collectionaction
