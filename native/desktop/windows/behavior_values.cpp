#include "behavior_values.hpp"
#include "chrome.hpp"
#include <commctrl.h>
#include <algorithm>
#include <cmath>
#include <cwctype>
#include <set>
#include <stdexcept>

namespace behaviorui::values {
namespace {
std::wstring wide(const std::string &s) {
    int n=MultiByteToWideChar(CP_UTF8,0,s.data(),int(s.size()),nullptr,0);std::wstring out(n,0);
    MultiByteToWideChar(CP_UTF8,0,s.data(),int(s.size()),out.data(),n);return out;
}
std::string narrow(const std::wstring &s) {
    int n=WideCharToMultiByte(CP_UTF8,0,s.data(),int(s.size()),nullptr,0,nullptr,nullptr);std::string out(n,0);
    WideCharToMultiByte(CP_UTF8,0,s.data(),int(s.size()),out.data(),n,nullptr,nullptr);return out;
}
std::wstring text(HWND w) {std::wstring s(GetWindowTextLengthW(w)+1,0);GetWindowTextW(w,s.data(),int(s.size()));s.resize(wcslen(s.c_str()));return s;}
const Json *find(const Json &items,const std::string &id,const char *key="id") {
    for(const auto &item:items)if(item.value(key,"")==id)return &item;return nullptr;
}
std::string reference(const Json &v) {
    auto scope=v.value("scope","level");return scope+":"+(scope=="entity"?v.value("owner","")+":":"")+v.at("id").get<std::string>();
}
const Json *variable(const Context &c,const std::string &ref) {for(const auto &v:c.variables)if(reference(v)==ref)return &v;return nullptr;}
std::string stringField(const Json &v,const char *key){return v.is_object()&&v.contains(key)&&v.at(key).is_string()?v.at(key).get<std::string>():"";}
std::string propertyID(const Json &v){return stringField(v,"property");}
std::string scalar(const Json &v) {return v.is_boolean()?"boolean":v.is_number()?"number":v.is_string()?"string":"";}
Json initial(const std::string &type) {return type=="boolean"?Json(false):type=="number"?Json(0):Json("");}
bool compatible(const std::string &actual,const std::string &expected) {return !actual.empty()&&((expected=="scalar"&&(actual=="number"||actual=="string"||actual=="boolean"))||actual==expected);}
std::string eventType(const Context &c,const std::string &id) {
    if(c.function)return "";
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
        const auto *property=find(c.catalog.at("expressions").at("properties"),v.at("property"));
        if(!property)throw std::runtime_error(path+": 지원하지 않는 액터 속성입니다.");
        const auto &target=v.at("target");
        if(!target.is_object()||inspect(target,c,depth+1,nodes,path+" → 대상 액터")!="actor")throw std::runtime_error(path+": 대상 액터를 명시적으로 선택하세요.");
        auto required=Json::array();const auto capability=property->value("requires","");if(!capability.empty())required.push_back(capability);
        auto error=validateActor(target,c,false,required);if(!error.empty())throw std::runtime_error(path+" → "+property->value("label",v.at("property").get<std::string>())+": "+error);
        return property->at("type");
    }
    if(kind!="operation")throw std::runtime_error(path+": 지원하지 않는 값 종류입니다.");
    exact(v,{"kind","op","args"});const auto *op=find(c.catalog.at("expressions").at("operators"),v.at("op"));
    if(!op||!v.at("args").is_array()||v.at("args").size()!=op->at("inputs").size())throw std::runtime_error(path+": 연산이나 피연산자 개수가 맞지 않습니다.");
    std::string first;
    for(size_t i=0;i<v.at("args").size();++i) {
        auto actual=inspect(v.at("args")[i],c,depth+1,nodes,path+" → 피연산자 "+std::to_string(i+1));
        auto expected=op->at("inputs")[i].get<std::string>();if(expected=="same")expected=first;
        if(!compatible(actual,expected))throw std::runtime_error(path+": 피연산자의 값 종류가 맞지 않습니다.");
        if(!i)first=actual;
    }
    return op->at("result");
}
std::wstring describe(const Json &v,unsigned depth,const Context *context=nullptr) {
    if(depth>8)return L"…";
    if(v.is_string())return L"“"+wide(v.get<std::string>())+L"”";
    if(v.is_boolean())return v.get<bool>()?L"예":L"아니오";
    if(v.is_number())return wide(v.dump());
    if(!v.is_object())return L"확인 필요한 값";
    auto kind=stringField(v,"kind");
    if(kind=="literal")return L"직접 입력 "+describe(v.value("value",Json()),depth+1,context);
    if(kind=="variable")return L"변수 "+wide(stringField(v,"variable"));
    if(kind=="parameter")return L"함수 인자 "+wide(stringField(v,"parameter"));
    if(kind=="actor")return L"액터 "+wide(stringField(v,"actor"));
    if(kind=="event")return L"이벤트 값 "+wide(stringField(v,"field"));
    if(kind=="property"){auto id=propertyID(v);const Json *p=context?find(context->catalog.at("expressions").at("properties"),id):nullptr;return L"액터 속성 "+wide(p?p->value("label",id):id)+L" ← "+describe(v.value("target",Json()),depth+1,context);}
    if(kind=="operation") {
        auto result=wide(stringField(v,"op"))+L"(";bool first=true;
        if(v.contains("args")&&v["args"].is_array())for(const auto &a:v["args"]) {if(!first)result+=L", ";first=false;result+=describe(a,depth+1,context);}
        return result+L")";
    }
    return L"지원하지 않는 값 · 내용을 보존했습니다";
}
}

std::wstring summary(const Json &value) {return describe(value,1);}
std::wstring summary(const Json &value,const Context &context) {return describe(value,1,&context);}
std::string typeOf(const Json &value,const Context &context) {try {unsigned count=0;return inspect(value,context,1,count,"값");}catch(...){return "";}}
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

namespace {
class Editor {
    HWND owner,window=nullptr,tree=nullptr,source=nullptr,kind=nullptr,choice=nullptr,input=nullptr,check=nullptr,feedback=nullptr,details=nullptr;
    HINSTANCE instance;HFONT font;int dpi;
    Context context;Json field,draft,beforeNode;
    std::vector<std::vector<int>> paths;
    std::vector<int> selected;
    std::vector<std::string> choices, sources;
    bool accepted=false,closed=false,building=false,dirty=false;
    int px(int value)const{return MulDiv(value,dpi,96);}
    std::string expected()const {auto type=field.value("type","string");return type=="enum"?"string":type;}
    Json &node(const std::vector<int> &path) {Json *n=&draft;for(auto index:path)n=index<0?&n->at("target"):&n->at("args").at(index);return *n;}
    std::string nodeExpected() {
        if(selected.empty())return expected();
        auto parent=selected;auto index=parent.back();parent.pop_back();if(index<0)return "actor";auto &value=node(parent);
        const auto *op=find(context.catalog.at("expressions").at("operators"),stringField(value,"op"));
        if(!op||index>=op->at("inputs").size())return "scalar";
        std::string type=op->at("inputs")[index];
        if(type=="same") {type=typeOf(value.at("args")[0],context);if(type.empty())type="scalar";}
        return type;
    }
    HWND control(const wchar_t *cls,const std::wstring &caption,DWORD style,int id,int x,int y,int w,int h) {
        auto result=CreateWindowExW(0,cls,caption.c_str(),WS_CHILD|WS_VISIBLE|style,px(x),px(y),px(w),px(h),window,reinterpret_cast<HMENU>(INT_PTR(id)),instance,nullptr);
        SendMessageW(result,WM_SETFONT,reinterpret_cast<WPARAM>(font),TRUE);chrome::styleText(result,chrome::Surface::Panel);return result;
    }
    void button(const wchar_t *label,int id,int x,int y,int width) {auto w=control(L"BUTTON",label,WS_TABSTOP|BS_OWNERDRAW,id,x,y,width,30);chrome::styleButton(w,chrome::Button::Tool);}
    void error(const std::string &value) {SetWindowTextW(feedback,wide(value).c_str());}
    static int selection(HWND w) {return int(SendMessageW(w,CB_GETCURSEL,0,0));}
    std::string mode()const {int i=selection(source);return i>=0&&size_t(i)<sources.size()?sources[i]:"";}
    void option(HWND w,const std::wstring &label) {SendMessageW(w,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));}
    void addTree(const Json &value,HTREEITEM parent,std::vector<int> path) {
        std::wstring label=(path.empty()?L"결과":path.back()<0?L"대상 액터":L"피연산자 "+std::to_wstring(path.back()+1))+L" · "+summary(value,context);
        if(label.size()>130)label=label.substr(0,127)+L"…";
        const auto id=paths.size();paths.push_back(path);
        TVINSERTSTRUCTW item{};item.hParent=parent;item.hInsertAfter=TVI_LAST;item.item.mask=TVIF_TEXT|TVIF_PARAM;
        item.item.pszText=label.data();item.item.lParam=LPARAM(id);
        auto handle=TreeView_InsertItem(tree,&item);
        if(path==selected)TreeView_SelectItem(tree,handle);
        if(path.size()<8&&value.is_object()&&stringField(value,"kind")=="operation"&&value.contains("args")&&value["args"].is_array()) {
            for(size_t i=0;i<value["args"].size()&&paths.size()<65;++i){auto child=path;child.push_back(int(i));addTree(value["args"][i],handle,std::move(child));}
        }
        if(path.size()<8&&value.is_object()&&stringField(value,"kind")=="property"&&value.contains("target")&&paths.size()<65){auto child=path;child.push_back(-1);addTree(value.at("target"),handle,std::move(child));}
        TreeView_Expand(tree,handle,TVE_EXPAND);
    }
    void rebuild(bool preserveBaseline=false) {
        building=true;TreeView_DeleteAllItems(tree);paths.clear();addTree(draft,TVI_ROOT,{});building=false;
        if(!preserveBaseline)beforeNode=node(selected);
        showNode();
    }
    void showNode() {
        building=true;
        auto &value=node(selected);std::string nodeKind=value.is_object()?stringField(value,"kind"):"literal";
        if(selected.empty()&&expected()=="actor"&&value.is_string())nodeKind="actor";
        auto found=std::find(sources.begin(),sources.end(),nodeKind);SendMessageW(source,CB_SETCURSEL,found==sources.end()?-1:found-sources.begin(),0);
        auto literal=value.is_object()&&nodeKind=="literal"?value.value("value",Json()):value;
        auto type=scalar(literal);if(type.empty())type=nodeExpected();if(type=="scalar"||type.empty())type="number";
        SendMessageW(kind,CB_SETCURSEL,type=="boolean"?0:type=="number"?1:2,0);
        SetWindowTextW(input,literal.is_string()?wide(literal.get<std::string>()).c_str():literal.is_number()?wide(literal.dump()).c_str():L"");
        SendMessageW(check,BM_SETCHECK,literal.is_boolean()&&literal.get<bool>()?BST_CHECKED:BST_UNCHECKED,0);
        refreshChoices();dirty=false;building=false;
        error(validateField(draft,field,context));
    }
    Json actorRequirements() {
        if(selected.empty())return field.value("requires",Json::array());
        if(selected.back()!=-1)return Json::array();
        auto parent=selected;parent.pop_back();auto &value=node(parent);
        if(auto p=find(context.catalog.at("expressions").at("properties"),propertyID(value))){auto key=p->value("requires","");if(!key.empty())return Json::array({key});}
        return Json::array();
    }
    void refreshChoices() {
        const auto sourceKind=mode();auto wanted=nodeExpected();auto &value=node(selected);
        ShowWindow(GetDlgItem(window,212),sourceKind=="property"&&value.is_object()&&!value.contains("target")?SW_SHOW:SW_HIDE);
        if(details){std::wstring hint=L"대상 액터는 왼쪽 트리에서 선택합니다. 현재 실행 값을 읽습니다. 회전은 기울어짐을 제외한 표시 방향이며 크기는 행렬 축 길이입니다. 속도는 물리 본체 중심의 월드 속도입니다.\r\n문자열 상태 대입은 허용 목록을 따릅니다.";if(sourceKind=="property"&&value.is_object())if(auto p=find(context.catalog.at("expressions").at("properties"),propertyID(value)))hint=wide(p->value("description",""))+L"\r\n단위: "+wide(p->value("unit",""))+L" · 필요한 기능: "+wide(p->value("requires","").empty()?"없음":p->value("requires",""))+L"\r\n"+hint;SetWindowTextW(details,hint.c_str());}
        ShowWindow(kind,sourceKind=="literal"?SW_SHOW:SW_HIDE);ShowWindow(input,sourceKind=="literal"&&selection(kind)!=0?SW_SHOW:SW_HIDE);
        ShowWindow(check,sourceKind=="literal"&&selection(kind)==0?SW_SHOW:SW_HIDE);ShowWindow(choice,sourceKind!="literal"?SW_SHOW:SW_HIDE);
        EnableWindow(kind,wanted=="scalar");
        if(sourceKind=="literal"&&wanted!="scalar")SendMessageW(kind,CB_SETCURSEL,wanted=="boolean"?0:wanted=="number"?1:2,0);
        if(sourceKind=="literal") {ShowWindow(input,selection(kind)!=0?SW_SHOW:SW_HIDE);ShowWindow(check,selection(kind)==0?SW_SHOW:SW_HIDE);return;}
        choices.clear();SendMessageW(choice,CB_RESETCONTENT,0,0);std::string current;
        auto add=[&](const std::string &id,const std::string &label){choices.push_back(id);option(choice,wide(label));};
        if(sourceKind=="variable") {
            if(value.is_object())current=stringField(value,"variable");
            for(const auto &v:context.variables)if(compatible(v.at("type"),wanted))add(reference(v),v.value("name",v.at("id").get<std::string>())+" · "+reference(v));
        } else if(sourceKind=="event") {
            if(value.is_object())current=stringField(value,"field");
            for(const auto &v:context.catalog.at("expressions").at("eventFields"))if(compatible(eventType(context,v.at("id")),wanted)) {Json ref={{"kind","event"},{"field",v.at("id")}};if(wanted!="actor"||validateActor(ref,context,selected.empty()&&field.value("requiresCollision",false),actorRequirements()).empty())add(v.at("id"),v.at("label"));}
        } else if(sourceKind=="property") {
            if(value.is_object())current=propertyID(value);
            for(const auto &v:context.catalog.at("expressions").at("properties"))if(compatible(v.at("type"),wanted))add(v.at("id"),v.at("label"));
        } else if(sourceKind=="operation") {
            if(value.is_object())current=stringField(value,"op");
            for(const auto &v:context.catalog.at("expressions").at("operators"))if(compatible(v.at("result"),wanted))add(v.at("id"),v.at("label"));
        }
        if(sourceKind=="parameter") {
            if(value.is_object())current=stringField(value,"parameter");
            for(const auto &p:context.parameters)if(compatible(p.at("type"),wanted)) {
                Json ref={{"kind","parameter"},{"parameter",p.at("id")}};
                if(wanted!="actor"||validateActor(ref,context,selected.empty()&&field.value("requiresCollision",false),actorRequirements()).empty())add(p.at("id"),p.at("name"));
            }
        } else if(sourceKind=="actor") {
            current=value.is_string()?value.get<std::string>():value.is_object()?stringField(value,"actor"):"";
            if(wanted=="actor")for(const auto &o:context.objects) {
                Json ref={{"kind","actor"},{"actor",o.at("id")}};
                if(validateActor(ref,context,selected.empty()&&field.value("requiresCollision",false),actorRequirements()).empty())add(o.at("id"),o.value("name",o.at("id").get<std::string>()));
            }
        }
        auto found=std::find(choices.begin(),choices.end(),current);
        // Never replace an invalid existing reference with the first choice.
        if(sourceKind=="property"&&found==choices.end()&&!current.empty()){choices.push_back(current);option(choice,L"확인 필요 · "+wide(current));found=choices.end()-1;}
        SendMessageW(choice,CB_SETCURSEL,found==choices.end()?-1:found-choices.begin(),0);
    }
    bool commit() {
        if(!dirty)return true;
        try {
            Json next;const auto sourceKind=mode();
            if(sourceKind=="literal") {
                auto t=selection(kind);
                if(t==0)next=SendMessageW(check,BM_GETCHECK,0,0)==BST_CHECKED;
                else if(t==1) {auto s=text(input);size_t end=0;double value=std::stod(s,&end);while(end<s.size()&&iswspace(s[end]))++end;if(end!=s.size())throw std::runtime_error("숫자 형식을 확인하세요.");next=value;}
                else next=narrow(text(input));
                if(node(selected).is_object()&&node(selected).value("kind","")=="literal")next=Json{{"kind","literal"},{"value",next}};
            } else {
                const auto index=selection(choice);if(index<0||size_t(index)>=choices.size())throw std::runtime_error("목록에서 유효한 값을 선택하세요.");
                const auto id=choices[index];
                if(sourceKind=="variable")next={{"kind","variable"},{"variable",id}};
                else if(sourceKind=="event")next={{"kind","event"},{"field",id}};
                else if(sourceKind=="parameter")next={{"kind","parameter"},{"parameter",id}};
                else if(sourceKind=="actor")next={{"kind","actor"},{"actor",id}};
                else if(sourceKind=="property") {
                    const auto &old=node(selected);Json target=old.is_object()&&old.value("kind","")=="property"?old.value("target",Json()):Json();
                    next={{"kind","property"},{"property",id},{"target",target}};
                }
                else if(sourceKind=="operation") {
                    auto op=find(context.catalog.at("expressions").at("operators"),id);Json args=Json::array();auto &old=node(selected);
                    for(size_t i=0;i<op->at("inputs").size();++i) {
                        if(old.is_object()&&old.value("kind","")=="operation"&&old.contains("args")&&old["args"].is_array()&&i<old["args"].size())args.push_back(old["args"][i]);
                        else {std::string t=op->at("inputs")[i];if(t=="same")t=args.empty()?"number":typeOf(args[0],context);if(t=="scalar"||t.empty())t="number";args.push_back(initial(t));}
                    }
                    next={{"kind","operation"},{"op",id},{"args",args}};
                } else throw std::runtime_error("값 종류를 선택하세요.");
            }
            // Keep invalid child expressions for repair after changing an
            // operator; the whole expression is validated before final apply.
            node(selected)=std::move(next);dirty=false;rebuild(true);return true;
        }catch(const std::exception &e){error(e.what());return false;}
    }
    void close() {closed=true;DestroyWindow(window);}
    void command(int id,int notification) {
        if(building)return;
        if(id==2){close();return;}
        if(id==210){commit();return;}
        if(id==211){node(selected)=beforeNode;dirty=false;rebuild(true);return;}
        if(id==212){auto &value=node(selected);if(value.is_object()&&stringField(value,"kind")=="property"&&!value.contains("target")){value["target"]=nullptr;dirty=false;rebuild(true);}return;}
        if(id==1) {
            if(!commit())return;
            auto message=validateField(draft,field,context);
            if(!message.empty()){error(message);return;}accepted=true;close();return;
        }
        if(id>=201&&id<=205&&(notification==CBN_SELCHANGE||notification==EN_CHANGE||notification==BN_CLICKED)) {
            dirty=true;if(id==201||id==202){building=true;refreshChoices();building=false;}
        }
    }
    static LRESULT CALLBACK proc(HWND w,UINT msg,WPARAM wp,LPARAM lp) {
        auto self=reinterpret_cast<Editor*>(GetWindowLongPtrW(w,GWLP_USERDATA));
        if(msg==WM_NCCREATE){self=static_cast<Editor*>(reinterpret_cast<CREATESTRUCTW*>(lp)->lpCreateParams);SetWindowLongPtrW(w,GWLP_USERDATA,reinterpret_cast<LONG_PTR>(self));}
        if(self)try {
            if(msg==WM_COMMAND){self->command(LOWORD(wp),HIWORD(wp));return 0;}
            if(msg==WM_NOTIFY&&reinterpret_cast<NMHDR*>(lp)->hwndFrom==self->tree&&!self->building) {
                auto notice=reinterpret_cast<NMTREEVIEWW*>(lp);
                if(notice->hdr.code==TVN_SELCHANGINGW&&self->dirty){self->error("노드 적용 또는 노드 취소 후 다른 값을 선택하세요.");return TRUE;}
                if(notice->hdr.code==TVN_SELCHANGEDW) {auto index=size_t(notice->itemNew.lParam);if(index<self->paths.size()){self->selected=self->paths[index];self->beforeNode=self->node(self->selected);self->showNode();}return 0;}
            }
            if(msg==WM_CTLCOLORSTATIC||msg==WM_CTLCOLOREDIT||msg==WM_CTLCOLORLISTBOX||msg==WM_CTLCOLORBTN)return chrome::colorControl(reinterpret_cast<HDC>(wp),reinterpret_cast<HWND>(lp),msg);
            if(msg==WM_DRAWITEM&&chrome::drawButton(*reinterpret_cast<DRAWITEMSTRUCT*>(lp)))return TRUE;
            if(msg==WM_ERASEBKGND){RECT r;GetClientRect(w,&r);chrome::fill(reinterpret_cast<HDC>(wp),r,chrome::panel);return 1;}
            if(msg==WM_CLOSE){self->close();return 0;}
            if(msg==WM_DESTROY){self->closed=true;return 0;}
        }catch(const std::exception &e){self->error(e.what());return 0;}
        return DefWindowProcW(w,msg,wp,lp);
    }
public:
    Editor(HWND parent,HINSTANCE app,HFONT typeface,int scale,const Context &c,const Json &f,const Json &value):owner(parent),instance(app),font(typeface),dpi(scale),context(c),field(f),draft(value),beforeNode(value) {
        INITCOMMONCONTROLSEX init{sizeof(init),ICC_TREEVIEW_CLASSES};InitCommonControlsEx(&init);
        WNDCLASSW cls{};cls.hInstance=instance;cls.lpfnWndProc=proc;cls.lpszClassName=L"Vibereal.ValueEditor";cls.hCursor=LoadCursor(nullptr,IDC_ARROW);RegisterClassW(&cls);
        RECT r;GetWindowRect(owner,&r);
        window=CreateWindowExW(WS_EX_CONTROLPARENT,cls.lpszClassName,L"값 선택 · 수식 편집",WS_POPUP|WS_CAPTION|WS_SYSMENU,
            std::max(0L,r.left),std::max(0L,r.top),px(870),px(635),owner,nullptr,instance,this);
        if(!window)throw std::runtime_error("값 편집 창을 열 수 없습니다.");chrome::darkTitle(window);
        control(L"STATIC",L"왼쪽에서 값을 선택하고 오른쪽에서 편집합니다. 노드 적용 후 다른 피연산자를 선택하세요.",SS_NOPREFIX,0,16,16,820,40);
        tree=control(WC_TREEVIEWW,L"",WS_BORDER|WS_TABSTOP|TVS_HASLINES|TVS_HASBUTTONS|TVS_LINESATROOT|TVS_SHOWSELALWAYS,100,16,62,330,405);
        TreeView_SetBkColor(tree,chrome::panel);TreeView_SetTextColor(tree,RGB(220,224,230));
        control(L"STATIC",L"값 종류",0,0,366,65,450,24);
        source=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST|WS_VSCROLL,201,366,92,450,240);
        sources={"literal"};option(source,L"직접 입력");
        if(!field.value("literalOnly",false)) {
            sources.push_back("variable");option(source,L"변수");
            if(!context.function){sources.push_back("event");option(source,L"이벤트 값");}
            sources.push_back("operation");option(source,L"계산");
            sources.push_back("property");option(source,L"액터 속성");
            if(context.function){sources.push_back("parameter");option(source,L"함수 인자");}
            if(!context.projectFunction){sources.push_back("actor");option(source,L"액터");}
        }
        kind=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,202,366,142,450,160);
        for(auto label:{L"참/거짓",L"숫자",L"문자열"})option(kind,label);
        choice=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST|WS_VSCROLL,203,366,142,450,300);
        input=control(L"EDIT",L"",WS_TABSTOP|WS_BORDER|ES_AUTOHSCROLL,204,366,192,450,28);SendMessageW(input,EM_SETLIMITTEXT,std::max(320,field.value("maxLength",160)*2),0);
        check=control(L"BUTTON",L"사용 / 예",WS_TABSTOP|BS_AUTOCHECKBOX,205,366,192,450,28);
        button(L"노드 적용",210,366,245,120);button(L"노드 취소",211,496,245,120);button(L"대상 액터 추가",212,626,245,190);
        details=control(L"EDIT",L"",ES_MULTILINE|ES_READONLY|WS_VSCROLL,206,366,300,450,160);
        feedback=control(L"STATIC",L"",SS_NOPREFIX,0,16,485,810,58);
        button(L"취소",2,600,555,100);button(L"값 적용",1,710,555,110);rebuild();
    }
    ~Editor(){if(window&&IsWindow(window))DestroyWindow(window);}
    bool run(Json &value) {
        EnableWindow(owner,FALSE);ShowWindow(window,SW_SHOW);SetForegroundWindow(window);SetFocus(tree);
        MSG msg{};int status=1;
        while(!closed&&(status=GetMessageW(&msg,nullptr,0,0))>0) {
            if(msg.message==WM_KEYDOWN&&msg.wParam==VK_ESCAPE&&(msg.hwnd==window||IsChild(window,msg.hwnd))){close();continue;}
            if(!IsDialogMessageW(window,&msg)){TranslateMessage(&msg);DispatchMessageW(&msg);}
        }
        if(status==0)PostQuitMessage(int(msg.wParam));
        EnableWindow(owner,TRUE);SetActiveWindow(owner);if(accepted)value=draft;return accepted;
    }
};
}
bool edit(HWND owner,HINSTANCE instance,HFONT font,int dpi,const Context &context,const Json &field,Json &value) {
    Editor editor(owner,instance,font,dpi,context,field,value);return editor.run(value);
}
}
