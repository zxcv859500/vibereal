// OS-independent production value validation, shared by Win32 and CPU tests.
#include "behavior_core.hpp"
#include "../shared/collection_action_model.hpp"
#include <algorithm>
#include <cmath>
#include <stdexcept>

namespace behaviorui::values {
namespace {
const Json *find(const Json &items,const std::string &id,const char *key="id") {
    for(const auto &item:items)if(item.value(key,"")==id)return &item;return nullptr;
}
std::string reference(const Json &v) {
    auto scope=v.value("scope","level");return scope+":"+(scope=="entity"?v.value("owner","")+":":"")+v.at("id").get<std::string>();
}
const Json *variable(const Context &c,const std::string &ref) {for(const auto &v:c.variables)if(reference(v)==ref)return &v;return nullptr;}
std::string stringField(const Json &v,const char *key){return v.is_object()&&v.contains(key)&&v.at(key).is_string()?v.at(key).get<std::string>():"";}
Json expressionCollectionSchema(const Json &value,const Context &c) {
    if(!value.is_object())return nullptr;
    const Json *source=nullptr;const auto kind=stringField(value,"kind");
    if(kind=="variable")source=variable(c,stringField(value,"variable"));
    else if(kind=="parameter")source=find(c.parameters,stringField(value,"parameter"));
    else if(kind=="operation"&&stringField(value,"op")=="get") {
        const auto args=value.value("args",Json::array());
        if(args.is_array()&&args.size()==2) {
            const auto collectionSchema=expressionCollectionSchema(args[0],c);
            if(collectionSchema.is_object()&&collectionSchema.contains("root")&&collectionSchema.at("root").is_object()) {
                const auto &root=collectionSchema.at("root");const auto rootKind=root.value("kind",std::string());
                if(rootKind=="array"||rootKind=="map") {
                    const auto key=rootKind=="array"?"items":"values";
                    if(root.contains(key)&&root.at(key).is_object()) {
                        const auto elementKind=root.at(key).value("kind",std::string());
                        if(elementKind=="array"||elementKind=="map"||elementKind=="record")return Json{{"version",1},{"root",root.at(key)}};
                    }
                }
            }
        }
    }
    else if(kind=="operation"&&(stringField(value,"op")=="sort"||stringField(value,"op")=="append"||stringField(value,"op")=="removeAt"||stringField(value,"op")=="put"||stringField(value,"op")=="delete")) {
        const auto args=value.value("args",Json::array());
        if(args.is_array()&&!args.empty())return expressionCollectionSchema(args[0],c);
    }
    return source&&source->contains("typeSchema")&&source->at("typeSchema").is_object()?source->at("typeSchema"):Json();
}
std::string propertyID(const Json &v){return stringField(v,"property");}
std::string scalar(const Json &v) {return v.is_boolean()?"boolean":v.is_number()?"number":v.is_string()?"string":v.is_null()?"actor":"";}
Json initial(const std::string &type) {return type=="boolean"?Json(false):type=="number"?Json(0):type=="actor"?Json():Json("");}
bool compatible(const std::string &actual,const std::string &expected) {return !actual.empty()&&((expected=="comparable"&&(actual=="actor"||actual=="number"||actual=="string"||actual=="boolean"))||(expected=="scalar"&&(actual=="number"||actual=="string"||actual=="boolean"))||(expected=="typedValue"&&(actual=="scalar"||actual=="actor"||actual=="boolean"||actual=="number"||actual=="string"||actual=="array"||actual=="map"||actual=="record"))||(expected=="collection"&&(actual=="array"||actual=="map"))||(expected=="collectionKey"&&(actual=="number"||actual=="string"))||(actual=="scalar"&&(expected=="number"||expected=="boolean"||expected=="string"||expected=="typedValue"))||actual==expected);}
std::string eventType(const Context &c,const std::string &id) {
    if(c.function||c.uiAction)return "";
    const auto &definitions=c.catalog.at("expressions").at("eventFields");
    const auto *f=find(definitions,id);if(!f)return "";
    const auto event=c.event.value("type","");
    if(std::find(f->at("events").begin(),f->at("events").end(),event)==f->at("events").end())return "";
    auto type=f->at("type").get<std::string>();
    if(type=="changedVariable") {auto v=variable(c,c.event.value("variable",""));return v?v->value("type",""):"";}
    if(type=="signalPayload") {auto s=find(c.signals,c.event.value("name",""),"name");return s&&s->value("type","")!="none"?s->value("type",""):"";}
    return type;
}
size_t codepoints(const std::string &value) {return std::count_if(value.begin(),value.end(),[](unsigned char c){return (c&0xc0)!=0x80;});}
void exact(const Json &v,std::initializer_list<const char*> fields) {
    if(!v.is_object()||v.size()!=fields.size())throw std::runtime_error("지원하지 않는 값 필드가 있습니다.");
    for(auto key:fields)if(!v.contains(key))throw std::runtime_error("값 필드가 빠졌습니다.");
}
std::string inspect(const Json &v,const Context &c,unsigned depth,unsigned &nodes,const std::string &path) {
    const auto &limits=c.catalog.at("expressions");
    if(depth>limits.value("maxDepth",8u)||++nodes>limits.value("maxNodes",64u))throw std::runtime_error(path+": 수식 깊이 또는 노드 수 한도를 넘었습니다.");
    auto type=scalar(v);
    if(!type.empty()) {
        if(type=="number"&&(!std::isfinite(v.get<double>())||std::abs(v.get<double>())>1e6))throw std::runtime_error(path+": 숫자는 -1000000~1000000이어야 합니다.");
        if(type=="string"&&codepoints(v.get<std::string>())>160)throw std::runtime_error(path+": 문자열은 160자 이하여야 합니다.");
        return type;
    }
    if(!v.is_object())throw std::runtime_error(path+": 참/거짓·숫자·문자열 값만 사용할 수 있습니다.");
    const auto kind=v.value("kind","");
    if(kind=="literal") {
        exact(v,{"kind","value"});auto t=scalar(v.at("value"));
        if(t.empty())throw std::runtime_error(path+": 직접 입력 값이 올바르지 않습니다.");
        // A literal object's scalar field belongs to the same AST node.
        unsigned ignored=0;return inspect(v.at("value"),c,1,ignored,path);
    }
    if(kind=="variable") {exact(v,{"kind","variable"});if(c.projectFunction && v.at("variable").get<std::string>().rfind("local:",0)!=0)throw std::runtime_error("공용 함수의 값은 인자·지역 변수로 전달하세요.");auto p=variable(c,v.at("variable"));if(!p)throw std::runtime_error(path+": 변수가 없거나 범위가 바뀌었습니다.");return p->at("type");}
    if(kind=="parameter") {exact(v,{"kind","parameter"});if(!c.function)throw std::runtime_error("함수 밖에서는 인자를 사용할 수 없습니다.");auto p=find(c.parameters,v.at("parameter"));if(!p)throw std::runtime_error("함수 인자를 찾을 수 없습니다.");return p->at("type");}
    if(kind=="actor") {exact(v,{"kind","actor"});if(c.projectFunction)throw std::runtime_error("공용 함수의 액터는 인자로 전달하세요.");if(!find(c.objects,v.at("actor")))throw std::runtime_error("대상 액터를 찾을 수 없습니다.");return "actor";}
    if(kind=="event") {exact(v,{"kind","field"});auto t=eventType(c,v.at("field"));if(t.empty())throw std::runtime_error(path+": 현재 이벤트에서 사용할 수 없는 이벤트 값입니다.");return t;}
    if(kind=="property") {
        exact(v,{"kind","property","target"});
        const auto *info=property(c,v.at("property"));
        if(!info)throw std::runtime_error(path+": 지원하지 않는 액터 속성입니다.");
        const auto &target=v.at("target");
        if(inspect(target,c,depth+1,nodes,path+" → 대상 액터")!="actor")throw std::runtime_error(path+": 대상 액터를 명시적으로 선택하세요.");
        auto required=Json::array();const auto capability=info->value("requires","");if(!capability.empty())required.push_back(capability);
        const bool safe=v.at("property")=="actor.exists"||v.at("property")=="actor.active";
        auto error=validateActor(target,c,false,required,safe);if(!error.empty())throw std::runtime_error(path+" → "+info->value("label",v.at("property").get<std::string>())+": "+error);
        return info->at("type");
    }
    if(kind!="operation")throw std::runtime_error(path+": 지원하지 않는 값 종류입니다.");
    exact(v,{"kind","op","args"});const auto operation=v.at("op").get<std::string>();
    if(operation=="length"||operation=="get"||operation=="contains"||operation=="hasKey"||operation=="sort"||operation=="append"||operation=="removeAt"||operation=="put"||operation=="delete") {
        const auto &args=v.at("args");const size_t expectedCount=operation=="length"||operation=="sort"?1:operation=="put"?3:2;
        if(!args.is_array()||args.size()!=expectedCount)throw std::runtime_error(path+": collection 연산의 피연산자 개수가 맞지 않습니다.");
        auto sourceType=inspect(args[0],c,depth+1,nodes,path+" → collection");
        const auto &sourceExpression=args[0];
        const auto computedSchema=expressionCollectionSchema(sourceExpression,c);
        const Json *element=nullptr;
        if(computedSchema.is_object()&&computedSchema.contains("root")&&computedSchema.at("root").is_object()) {
            const auto &root=computedSchema.at("root");const auto rootKind=root.value("kind",std::string());
            if(rootKind=="array"||rootKind=="map") {
                sourceType=rootKind;const auto key=rootKind=="array"?"items":"values";
                if(root.contains(key)&&root.at(key).is_object())element=&root.at(key);
            }
        }
        if(!element||(sourceType!="array"&&sourceType!="map"))throw std::runtime_error(path+": array/map descriptor를 확인하세요.");
        if(operation=="length")return "number";
        if(operation=="sort") {
            if(sourceType!="array"||!collectionaction::scalarKind(element->value("kind","")))throw std::runtime_error(path+": sort에는 기본형 원소 array가 필요합니다.");
            return "array";
        }
        auto second=inspect(args[1],c,depth+1,nodes,path+" → 값");
        if(operation=="get") {
            const auto elementType=element->value("kind","");
            const auto expectedKey=sourceType=="array"?"number":"string";
            if(second!=expectedKey)throw std::runtime_error(path+": array 인덱스·map 키 형식을 확인하세요.");
            if(collectionaction::scalarKind(elementType)||elementType=="actor"||elementType=="array"||elementType=="map"||elementType=="record")return elementType;
            throw std::runtime_error(path+": 지원하지 않는 get 원소 descriptor입니다.");
        }
        if(operation=="append") {
            const auto elementType=element->value("kind","");
            if(sourceType!="array"||second!=elementType)throw std::runtime_error(path+": append 값은 array 원소와 같은 자료형이어야 합니다.");
            if(elementType=="array"||elementType=="map"||elementType=="record") {
                const Json expected{{"version",1},{"root",*element}};
                if(expressionCollectionSchema(args[1],c)!=expected)throw std::runtime_error(path+": append 값의 typeSchema가 array 원소 descriptor와 다릅니다.");
            } else if(!collectionaction::scalarKind(elementType)&&elementType!="actor")throw std::runtime_error(path+": append 원소 descriptor를 확인하세요.");
            return "array";
        }
        if(operation=="removeAt") {
            if(sourceType!="array"||second!="number")throw std::runtime_error(path+": removeAt에는 array와 숫자 인덱스가 필요합니다.");
            return "array";
        }
        if(operation=="put") {
            const auto elementType=element->value("kind","");auto valueType=inspect(args[2],c,depth+1,nodes,path+" → 값");
            if(sourceType!="map"||second!="string"||valueType!=elementType)throw std::runtime_error(path+": put에는 문자열 키와 map 값의 자료형이 필요합니다.");
            if(elementType=="array"||elementType=="map"||elementType=="record") {
                const Json expected{{"version",1},{"root",*element}};
                if(expressionCollectionSchema(args[2],c)!=expected)throw std::runtime_error(path+": put 값의 typeSchema가 map 값 descriptor와 다릅니다.");
            } else if(!collectionaction::scalarKind(elementType)&&elementType!="actor")throw std::runtime_error(path+": put 값 descriptor를 확인하세요.");
            return "map";
        }
        if(operation=="delete") {
            if(sourceType!="map"||second!="string")throw std::runtime_error(path+": delete에는 문자열 키를 가진 map이 필요합니다.");
            return "map";
        }
        if(operation=="contains") {
            const auto elementType=element->value("kind","");
            if(sourceType!="array"||(!collectionaction::scalarKind(elementType)&&elementType!="actor")||second!=elementType)
                throw std::runtime_error(path+": contains는 같은 기본형 또는 actor 원소를 가진 array만 지원합니다.");
            return "boolean";
        }
        if(sourceType!="map"||second!="string")throw std::runtime_error(path+": hasKey에는 문자열 키를 가진 map이 필요합니다.");
        return "boolean";
    }
    const auto *op=find(c.catalog.at("expressions").at("operators"),v.at("op"));
    if(!op||!v.at("args").is_array()||v.at("args").size()!=op->at("inputs").size())throw std::runtime_error(path+": 연산이나 피연산자 개수가 맞지 않습니다.");
    std::string first;
    for(size_t i=0;i<v.at("args").size();++i) {
        auto actual=inspect(v.at("args")[i],c,depth+1,nodes,path+" → 피연산자 "+std::to_string(i+1));
        auto expected=op->at("inputs")[i].get<std::string>();if(expected=="same")expected=first;
        if(i==0&&(v.at("op")=="eq"||v.at("op")=="ne"))expected="comparable";
        if(!compatible(actual,expected))throw std::runtime_error(path+": 피연산자의 값 종류가 맞지 않습니다.");
        if(!i)first=actual;
    }
    return op->at("result");
}
}
Json properties(const Context &c) {auto out=c.catalog.at("expressions").at("properties");for(const auto &p:c.catalog.at("expressions").value("safeProperties",Json::array()))out.push_back(p);return out;}
const Json *property(const Context &c,const std::string &id) {const auto &e=c.catalog.at("expressions");if(auto p=find(e.at("properties"),id))return p;return e.contains("safeProperties")?find(e.at("safeProperties"),id):nullptr;}
std::string typeOf(const Json &value,const Context &context) {try {unsigned count=0;return inspect(value,context,1,count,"값");}catch(...){return "";}}
bool collectionDescriptorMatches(const Json &value,const Json &destination,const Context &context) {
    if(!destination.is_object()||!destination.contains("typeSchema")||!destination.at("typeSchema").is_object())return false;
    return expressionCollectionSchema(value,context)==destination.at("typeSchema");
}
std::string validate(const Json &value,const std::string &expected,const Context &context,const Json &options) {
    try {
        unsigned count=0;auto type=inspect(value,context,1,count,"값");
        if(!compatible(type,expected))return "값 종류가 목적지와 다릅니다. 기존 값은 보존했습니다.";
        const Json *literal=value.is_primitive()?&value:value.is_object()&&stringField(value,"kind")=="literal"?&value.at("value"):nullptr;
        if(literal&&!options.empty()&&std::find(options.begin(),options.end(),*literal)==options.end())return "허용 상태 목록에 없는 직접 입력 값입니다.";
        return "";
    }catch(const std::exception &e){return e.what();}
}
std::string validateRule(const Json &rule,const Context &context) {
    try {
        Context c=context;c.event=rule.at("event");
        for(const auto &condition:rule.at("conditions")) {
            auto v=variable(c,condition.at("variable"));if(!v)return "조건의 변수가 없습니다.";
            auto err=validate(condition.at("value"),v->at("type"),c,v->value("options",Json::array()));if(!err.empty())return "조건: "+err;
            if(v->contains("typeSchema")&&!collectionDescriptorMatches(condition.at("value"),*v,c))return "복합 조건 값의 typeSchema가 변수와 다릅니다.";
            if(v->at("type")!="number"&&condition.at("op")!="eq"&&condition.at("op")!="ne")return "숫자만 크기 비교를 사용할 수 있습니다.";
        }
        for(const auto &a:rule.at("actions")) {
            auto type=a.value("type","");
            if(type=="set"||type=="add") {
                auto v=variable(c,a.at("variable"));if(!v)return "행동의 변수가 없습니다.";
                auto err=validate(a.at("value"),type=="add"?"number":v->at("type").get<std::string>(),c,type=="set"?v->value("options",Json::array()):Json::array());
                if(!err.empty())return "행동: "+err;
            } else if(type=="emit") {
                auto s=find(c.signals,a.at("name").get<std::string>(),"name");
                if(s&&s->value("type","")=="none")s=nullptr;
                if(!s&&a.contains("payload"))return "선언하지 않은 신호의 데이터는 명시적으로 제거하세요.";
                if(s&&!a.contains("payload"))return "타입 있는 신호에는 데이터를 지정하세요.";
                if(s) {auto err=validate(a.at("payload"),s->at("type"),c);if(!err.empty())return "신호 데이터: "+err;}
            }
        }
        return "";
    }catch(const std::exception &e){return e.what();}
}
std::string validateRule(const Json &rule,const Json &variables,const Json &signals,const Json &catalog) {return validateRule(rule,Context{catalog,variables,signals,rule.at("event")});}
bool requiresV2(const Json &logic) {
    if(logic.value("version",1)>=2||!logic.value("signals",Json::array()).empty())return true;
    for(const auto &rule:logic.at("rules")) {
        for(const auto &c:rule.at("conditions"))if(c.at("value").is_object())return true;
        for(const auto &a:rule.at("actions"))if(a.contains("payload")||((a.value("type","")=="set"||a.value("type","")=="add")&&a.at("value").is_object()))return true;
    }
    return false;
}

}
