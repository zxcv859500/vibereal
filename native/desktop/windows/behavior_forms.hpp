#pragma once
// Shared native behavior forms. Form drafts remain local until their owner applies.
#include "behavior_editor.hpp"
#include "behavior_values.hpp"
#include "chrome.hpp"
#include "property_value_policy.hpp"
#include <commctrl.h>
#include <algorithm>
#include <cmath>
#include <cwctype>
#include <set>
#include <sstream>

namespace behaviorui::forms {
inline std::wstring wide(const std::string &s) {
    int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), int(s.size()), nullptr, 0);
    std::wstring result(n, 0);
    MultiByteToWideChar(CP_UTF8, 0, s.data(), int(s.size()), result.data(), n);
    return result;
}
inline std::string narrow(const std::wstring &s) {
    int n = WideCharToMultiByte(CP_UTF8, 0, s.data(), int(s.size()), nullptr, 0, nullptr, nullptr);
    std::string result(n, 0);
    WideCharToMultiByte(CP_UTF8, 0, s.data(), int(s.size()), result.data(), n, nullptr, nullptr);
    return result;
}
inline std::string narrowStrict(const std::wstring &s) {
    if(s.empty())return {};
    int n=WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,s.data(),int(s.size()),nullptr,0,nullptr,nullptr);
    if(!n)throw std::runtime_error("완성되지 않은 Unicode 문자가 있습니다. 입력한 내용을 확인하세요.");
    std::string result(n,0);WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,s.data(),int(s.size()),result.data(),n,nullptr,nullptr);return result;
}
inline std::wstring text(HWND w) {
    std::wstring s(GetWindowTextLengthW(w) + 1, 0);
    GetWindowTextW(w, s.data(), int(s.size()));
    s.resize(wcslen(s.c_str()));
    return s;
}
inline std::wstring display(const Json &j) {
    if (j.is_object()) return values::summary(j);
    if (j.is_string()) return wide(j.get<std::string>());
    if (j.is_boolean()) return j.get<bool>() ? L"예" : L"아니오";
    if (j.is_array()) {
        std::wstring s;
        for (const auto &v : j) { if (!s.empty()) s += L", "; s += display(v); }
        return s;
    }
    return wide(j.dump());
}
inline Json spec(const char *key, const char *label, const char *type, Json initial = nullptr) {
    Json j = {{"key", key}, {"label", label}, {"type", type}};
    if (!initial.is_null()) j["default"] = initial;
    return j;
}
inline Json option(const std::string &value, const std::string &label) { return {{"value", value}, {"label", label}}; }
inline const Json *find(const Json &array, const std::string &id, const char *key = "id") {
    for (const auto &item : array) if (item.value(key, "") == id) return &item;
    return nullptr;
}
inline std::string freshID(const Json &items, const char *prefix) {
    for (int n = 1;; ++n) {
        auto id = std::string(prefix) + "-" + std::to_string(n);
        if (!find(items, id)) return id;
    }
}
inline bool validID(const std::string &id) {
    if (id.empty() || id.size() > 64) return false;
    return std::all_of(id.begin(), id.end(), [](unsigned char c) {
        return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-';
    });
}

struct Environment {
    HINSTANCE instance;
    HFONT font;
    int dpi;
    Json state, catalog, objects;
    Send send;
    bool preserveUnchanged = false;
    int px(int value) const { return MulDiv(value, dpi, 96); }
};
inline values::Context authoredContext(values::Context c,const Environment &e) {
    if(c.uiAction)return c;
    c.audioAssets=Json::array();
    for(const auto &asset:e.state.value("scene",Json::object()).value("assets",Json::array()))
        if(asset.value("kind",std::string())=="audio")c.audioAssets.push_back(asset.value("id",std::string()));
    c.prefabs=e.state.value("prefabs",Json::array());c.levels=e.state.value("levels",Json::array());
    c.levelId=e.state.value("editLevelId",e.state.value("activeLevelId",""));if(!c.projectFunction)c.prefabInputs=e.state.value("prefabInputs",Json::object());return c;
}
inline std::wstring typeLabel(const Environment &e,const std::string &type) {
    if(type=="array")return L"배열";
    if(type=="map")return L"맵";
    if(type=="record")return L"레코드";
    for(auto key:{"variableTypes","parameterTypes","returnTypes"})if(e.catalog.contains(key))if(auto entry=find(e.catalog.at(key),type,"value"))return wide(entry->value("label",type));
    return wide(type);
}

class Modal {
public:
    Environment &env;
    HWND window = nullptr, owner = nullptr, feedback = nullptr;
    bool accepted = false, closed = false;
    explicit Modal(Environment &e) : env(e) {}
    virtual ~Modal() { if (window && IsWindow(window)) DestroyWindow(window); }
    virtual void command(int, int) {}
    virtual LRESULT notify(NMHDR *) { return 0; }
    virtual void close() { closed = true; DestroyWindow(window); }
    static LRESULT CALLBACK proc(HWND w, UINT msg, WPARAM wp, LPARAM lp) {
        auto self = reinterpret_cast<Modal *>(GetWindowLongPtrW(w, GWLP_USERDATA));
        if (msg == WM_NCCREATE) {
            self = static_cast<Modal *>(reinterpret_cast<CREATESTRUCTW *>(lp)->lpCreateParams);
            SetWindowLongPtrW(w, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(self));
        }
        if (self) {
            switch (msg) {
            case WM_CTLCOLORSTATIC: case WM_CTLCOLOREDIT: case WM_CTLCOLORLISTBOX: case WM_CTLCOLORBTN:
                return chrome::colorControl(reinterpret_cast<HDC>(wp), reinterpret_cast<HWND>(lp), msg);
            case WM_DRAWITEM: if (chrome::drawButton(*reinterpret_cast<DRAWITEMSTRUCT *>(lp))) return TRUE; break;
            case WM_ERASEBKGND: { RECT r; GetClientRect(w, &r); chrome::fill(reinterpret_cast<HDC>(wp), r, chrome::panel); return 1; }
            case WM_COMMAND:
                try { self->command(LOWORD(wp), HIWORD(wp)); }
                catch (const std::exception &e) { self->error(wide(e.what())); }
                return 0;
            case WM_NOTIFY: return self->notify(reinterpret_cast<NMHDR *>(lp));
            case WM_CLOSE: self->close(); return 0;
            case WM_DESTROY: self->closed = true; return 0;
            }
        }
        return DefWindowProcW(w, msg, wp, lp);
    }
    void create(HWND parent, const wchar_t *title, int width, int height, const wchar_t *className = L"Vibereal.BehaviorForm") {
        owner = parent;
        WNDCLASSEXW cls{sizeof(cls)};
        cls.hInstance = env.instance; cls.lpfnWndProc = proc; cls.lpszClassName = className;
        cls.hCursor = LoadCursor(nullptr, IDC_ARROW);
        RegisterClassExW(&cls);
        RECT r; GetWindowRect(owner, &r);
        window = CreateWindowExW(WS_EX_CONTROLPARENT, className, title, WS_POPUP | WS_CAPTION | WS_SYSMENU,
            r.left + (r.right-r.left-env.px(width))/2, std::max(0L, r.top + (r.bottom-r.top-env.px(height))/2),
            env.px(width), env.px(height), owner, nullptr, env.instance, this);
        if (!window) throw std::runtime_error("편집 창을 열 수 없습니다.");
        chrome::darkTitle(window);
    }
    HWND control(const wchar_t *cls, const std::wstring &label, DWORD style, int id, int x, int y, int width, int height) {
        HWND w = CreateWindowExW(0, cls, label.c_str(), WS_CHILD | WS_VISIBLE | style,
            env.px(x), env.px(y), env.px(width), env.px(height), window, reinterpret_cast<HMENU>(INT_PTR(id)), env.instance, nullptr);
        SendMessageW(w, WM_SETFONT, reinterpret_cast<WPARAM>(env.font), TRUE);
        chrome::styleText(w, chrome::Surface::Panel);
        return w;
    }
    HWND label(const std::wstring &s, int x, int y, int width, int height=24) { return control(L"STATIC", s, SS_NOPREFIX, 0, x,y,width,height); }
    HWND button(const wchar_t *s, int id, int x, int y, int width=90) {
        auto w = control(L"BUTTON", s, WS_TABSTOP | BS_OWNERDRAW, id, x,y,width,30);
        chrome::styleButton(w, chrome::Button::Tool); return w;
    }
    HWND list(int id, int x, int y, int width, int height) {
        return control(L"LISTBOX", L"", WS_BORDER | WS_VSCROLL | WS_TABSTOP | LBS_NOTIFY | LBS_NOINTEGRALHEIGHT,
                       id, x,y,width,height);
    }
    void error(const std::wstring &s) { if (feedback) SetWindowTextW(feedback, s.c_str()); }
    bool run() {
        EnableWindow(owner, FALSE); ShowWindow(window, SW_SHOW); SetForegroundWindow(window);
        HWND first = GetNextDlgTabItem(window, nullptr, FALSE); if (first) SetFocus(first);
        MSG msg;
        while (!closed && GetMessageW(&msg, nullptr, 0, 0) > 0) {
            if (msg.message == WM_KEYDOWN && msg.wParam == VK_ESCAPE &&
                (msg.hwnd == window || IsChild(window,msg.hwnd))) { close(); continue; }
            if (!IsDialogMessageW(window, &msg)) { TranslateMessage(&msg); DispatchMessageW(&msg); }
        }
        EnableWindow(owner, TRUE); SetActiveWindow(owner);
        return accepted;
    }
};

struct Input {
    Json field; std::vector<HWND> controls; Json options = Json::array();
    Json saved; HWND preview=nullptr; bool stored=false, omitted=false, invalidLiteral=false;
    bool touched=false, escapedNul=false;
    HWND caption=nullptr;std::wstring captionText;
};
class Properties : public Modal {
    std::vector<Input> inputs;
    values::Context expressionContext;
    static std::string expected(const Json &f) {auto type=f.value("type","string");return type=="enum"?"string":type;}
    void present(Input &input) {
        const bool preview=input.stored||input.omitted;
        for(auto w:input.controls)ShowWindow(w,preview?SW_HIDE:SW_SHOW);
        if(input.preview) {
            SetWindowTextW(input.preview,input.omitted?L"데이터 없음":values::summary(input.saved,expressionContext).c_str());
            ShowWindow(input.preview,preview?SW_SHOW:SW_HIDE);
        }
    }
    void setLiteral(Input &input,const Json &value) {
        input.escapedNul=input.field.value("preserveUnchanged",false)&&value.is_string()&&value.get_ref<const std::string&>().find('\0')!=std::string::npos;
        if(input.caption)SetWindowTextW(input.caption,(input.captionText+(input.escapedNul?L"\nNUL: \\0 / 역슬래시: \\\\":L"")).c_str());
        if(!input.options.empty()) {
            int selected=-1;
            for(size_t i=0;i<input.options.size();++i) {
                const auto &item=input.options[i];if((item.is_object()?item.at("value"):item)==value)selected=int(i);
            }
            SendMessageW(input.controls[0],CB_SETCURSEL,selected,0);
        } else if(input.field.value("type","")=="boolean")SendMessageW(input.controls[0],BM_SETCHECK,value.is_boolean()&&value.get<bool>()?BST_CHECKED:BST_UNCHECKED,0);
        else SetWindowTextW(input.controls[0],value.is_string()?wide(input.escapedNul?propertyvalue::showNul(value.get<std::string>()):value.get<std::string>()).c_str():display(value).c_str());
    }
    Json readInput(const Input &input) {
        const auto &f=input.field;const auto type=f.value("type","string");Json value;
        if(propertyvalue::preserve(f,input.touched,result.contains(f.at("key").get<std::string>())))return input.saved;
        if(input.invalidLiteral)throw std::runtime_error(f.value("label","값")+"은 문자열 상수여야 합니다. 기존 값을 확인하고 직접 다시 입력하세요.");
        if(input.stored)value=input.saved;
        else if(!input.options.empty()) {
            auto index=SendMessageW(input.controls[0],CB_GETCURSEL,0,0);
            if(index<0||size_t(index)>=input.options.size())throw std::runtime_error("목록에서 값을 선택하세요.");
            const auto &item=input.options[index];value=item.is_object()?item.at("value"):item;
        } else if(type=="enum"||type=="actor"||type=="variable"||type=="level")throw std::runtime_error(f.value("label","목록")+"에 선택할 항목이 없습니다. 먼저 필요한 항목을 추가하세요.");
        else if(type=="boolean")value=SendMessageW(input.controls[0],BM_GETCHECK,0,0)==BST_CHECKED;
        else if(type=="number")value=number(input.controls[0],f);
        else if(type=="vector") {value=Json::array();for(auto w:input.controls)value.push_back(number(w,f));}
        else {
            auto s=text(input.controls[0]);
            if(!f.value("optional",false)&&!f.value("allowEmpty",false)&&s.find_first_not_of(L" \r\n\t")==std::wstring::npos)throw std::runtime_error(f.value("label","값")+"을 입력하세요.");
            auto utf8=f.value("preserveUnchanged",false)?narrowStrict(s):narrow(s);
            if(input.escapedNul)utf8=propertyvalue::readNul(utf8);
            if(f.contains("maxLength")&&std::count_if(utf8.begin(),utf8.end(),[](unsigned char ch){return(ch&0xc0)!=0x80;})>f.at("maxLength").get<size_t>())throw std::runtime_error(f.value("label","값")+"의 글자 수를 줄이세요.");
            value=std::move(utf8);
        }
        if(f.value("expression",false)) {
            auto message=values::validateField(value,f,expressionContext);
            if(!message.empty())throw std::runtime_error(message);
        }
        return value;
    }
public:
    Json result;
    std::function<std::string(const Json &)> verify;
    Properties(Environment &e,HWND owner,const std::wstring &title,Json fields,Json initial,
               const std::wstring &hint=L"",const wchar_t *apply=L"적용",const values::Context *context=nullptr,int moreHintHeight=0):Modal(e),result(std::move(initial)) {
        if(e.preserveUnchanged)for(auto &f:fields)f["preserveUnchanged"]=true;
        expressionContext=context?*context:values::Context{e.catalog,Json::array(),Json::array(),Json{{"type","start"}}};
        int rows=0;bool expressions=false;
        for(const auto &f:fields){rows+=f.value("multiline",false)?3:1;expressions|=f.value("expression",false);}
        const int extra=expressions?34:0;
        create(owner,title.c_str(),570,155+rows*40+extra+moreHintHeight);
        int row=0;
        for(auto field:fields) {
            const auto key=field.at("key").get<std::string>(),type=field.value("type","string");
            const Json value=result.contains(key)?result[key]:field.value("default",Json());
            const bool expression=field.value("expression",false),optional=field.value("optional",false);
            const int y=16+row*40,width=expression?(optional?171:222):354;
            auto caption=wide(field.value("label",key));
            if(field.contains("min")&&field.contains("max"))caption+=L"\n("+display(field["min"])+L" ~ "+display(field["max"])+L")";
            else if(field.contains("maxLength")&&!field.value("multiline",false))caption+=L" ("+display(field["maxLength"])+L"자)";
            Input input{field,{}};input.saved=value;input.omitted=expression&&optional&&!result.contains(key);
            input.captionText=caption;
            input.escapedNul=field.value("preserveUnchanged",false)&&value.is_string()&&value.get_ref<const std::string&>().find('\0')!=std::string::npos;
            if(input.escapedNul)caption+=L"\nNUL: \\0 / 역슬래시: \\\\";
            input.caption=label(caption,16,y+1,165,36);
            input.invalidLiteral=field.value("literalString",false)&&result.contains(key)&&!value.is_string();
            input.stored=expression&&(value.is_object()||value.is_null()||!values::validateField(value,field,expressionContext).empty());
            int id=1000+int(inputs.size())*3;
            if(type=="enum"||type=="actor"||type=="variable"||type=="level") {
                input.options=field.value("options",Json::array());
                auto w=control(L"COMBOBOX",L"",CBS_DROPDOWNLIST|WS_VSCROLL|WS_TABSTOP,id,183,y,width,250);
                int selected=result.contains(key)?-1:0,index=0;
                for(const auto &o:input.options) {
                    const auto optionValue=o.is_object()?o.at("value"):o;
                    auto name=o.is_object()?(o.contains("label")?wide(o.at("label").get<std::string>()):display(optionValue)):display(o);
                    SendMessageW(w,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(name.c_str()));if(optionValue==value)selected=index;++index;
                }
                SendMessageW(w,CB_SETCURSEL,selected,0);input.controls.push_back(w);
            } else if(type=="boolean") {
                auto w=control(L"BUTTON",L"사용 / 예",BS_AUTOCHECKBOX|WS_TABSTOP,id,183,y,width,27);
                SendMessageW(w,BM_SETCHECK,value.is_boolean()&&value.get<bool>()?BST_CHECKED:BST_UNCHECKED,0);input.controls.push_back(w);
            } else if(type=="vector") {
                for(int i=0;i<3;++i) {
                    label(std::wstring(1,L"XYZ"[i]),183+i*118,y+3,18);
                    auto v=value.is_array()&&value.size()==3?display(value[i]):L"0";
                    input.controls.push_back(control(L"EDIT",v,WS_BORDER|WS_TABSTOP|ES_AUTOHSCROLL,id+i,202+i*118,y,96,27));
                }
            } else {
                bool multiline=field.value("multiline",false);
                auto shown=input.escapedNul?wide(propertyvalue::showNul(value.get<std::string>())):display(value);
                auto w=control(L"EDIT",value.is_null()||input.stored?L"":shown,WS_BORDER|WS_TABSTOP|(multiline?ES_MULTILINE|ES_AUTOVSCROLL|WS_VSCROLL:ES_AUTOHSCROLL),id,183,y,width,multiline?107:27);
                SendMessageW(w,EM_SETLIMITTEXT,field.value("maxLength",multiline?6000:240)*2,0);input.controls.push_back(w);
            }
            if(expression) {
                input.preview=control(L"EDIT",L"",WS_BORDER|WS_TABSTOP|ES_READONLY|ES_AUTOHSCROLL,4000+int(inputs.size()),183,y,width,27);
                button(L"값 선택…",id+1,optional?362:413,y,optional?104:124);
                if(optional)button(L"제거",id+2,474,y,63);
                present(input);
            }
            if(field.value("readOnly",false))for(auto w:input.controls)EnableWindow(w,FALSE);
            inputs.push_back(std::move(input));row+=field.value("multiline",false)?3:1;
        }
        auto explanation=hint;
        if(expressions)explanation+=L"\r\n계산 결과의 범위·대상은 실행할 때도 검사합니다. 문구는 직접 240자·계산 160자, 상태 대입은 허용 목록을 따릅니다.";
        feedback=label(explanation,16,20+rows*40,520,56+extra+moreHintHeight);
        button(L"취소",2,340,80+rows*40+extra+moreHintHeight);button(apply,1,445,80+rows*40+extra+moreHintHeight);
    }
    static double number(HWND w,const Json &f) {
        if(f.value("fullFiniteRange",false))return propertyvalue::finiteNumber(text(w));
        auto s=text(w);size_t end=0;double value;
        try {value=std::stod(s,&end);}catch(...){throw std::runtime_error("숫자 형식을 확인하세요.");}
        while(end<s.size()&&iswspace(s[end]))++end;
        if(end!=s.size()||!std::isfinite(value)||(f.value("integer",false)&&std::trunc(value)!=value)||value<f.value("min",-1e6)||value>f.value("max",1e6))throw std::runtime_error(f.value("label","값")+"의 허용 정수/숫자 범위를 확인하세요.");
        return value;
    }
    void command(int id,int notice)override {
        if(id==2){close();return;}
        if(id>=1000) {
            auto index=size_t((id-1000)/3);auto action=(id-1000)%3;
            if(index<inputs.size()&&(notice==EN_CHANGE||notice==CBN_SELCHANGE||notice==BN_CLICKED)&&
               (!inputs[index].field.value("expression",false)||action==0||action==2))inputs[index].touched=true;
            if(index<inputs.size()&&action==0&&notice==EN_CHANGE&&inputs[index].field.value("literalString",false))inputs[index].invalidLiteral=false;
            if(index>=inputs.size()||!inputs[index].field.value("expression",false))return;
            auto &input=inputs[index];
            if(action==2&&input.field.value("optional",false)){input.omitted=true;present(input);return;}
            if(action!=1)return;
            Json value=input.saved;
            if(input.omitted)value=input.field.value("default",Json(""));
            else if(!input.stored){try{value=readInput(input);}catch(...){/* The picker can repair an invalid text value. */}}
            if(values::edit(window,env.instance,env.font,env.dpi,expressionContext,input.field,value)) {
                input.touched=true;
                input.saved=value;input.omitted=false;input.stored=value.is_object()||value.is_null();
                if(!input.stored)setLiteral(input,value);present(input);
            }
            return;
        }
        if(id!=1)return;
        Json next=Json::object();
        for(const auto &input:inputs) {
            if(input.omitted)continue;
            auto value=readInput(input);const auto &f=input.field;
            if(f.value("optional",false)&&!f.value("expression",false)&&value=="")continue;
            next[f.at("key").get<std::string>()]=std::move(value);
        }
        if(verify){auto message=verify(next);if(!message.empty())throw std::runtime_error(message);}
        result=std::move(next);accepted=true;close();
    }
};

inline Json actorOptions(Environment &e, const std::string &component = "", bool optional = false) {
    Json options = Json::array();
    if (optional) options.push_back(option("", "시작점 / 없음"));
    for (const auto &o : e.objects) {
        const auto components = o.value("components",Json::object());
        if(o.value("_prefabInput",false)){auto requirements=o.value("requires",Json::array());if(!component.empty()&&std::find(requirements.begin(),requirements.end(),component)==requirements.end()&&!(component=="collider"&&(o.value("_uiCollision",false)||std::find(requirements.begin(),requirements.end(),"controller")!=requirements.end())))continue;options.push_back(option(o.at("id"),o.at("name")));continue;}
        if (!component.empty() && !components.contains(component) &&
            !(component == "collider" && (o.contains("body") || o.value("type","") == "player" || components.contains("controller")))) continue;
        options.push_back(option(o.at("id"), o.value("name", o.at("id").get<std::string>()) + " (" + o.at("id").get<std::string>() + ")"));
    }
    return options;
}
inline std::string variableRef(const Json &v) {
    auto scope = v.value("scope", "level");
    return scope + ":" + (scope == "entity" ? v.value("owner", "") + ":" : "") + v.at("id").get<std::string>();
}
inline Json variableOptions(const Json &variables, const std::string &type = "") {
    Json options = Json::array();
    for (const auto &v : variables) if (type.empty() || v.value("type", "") == type)
        options.push_back(option(variableRef(v), v.value("name", v.at("id").get<std::string>()) + " · " + variableRef(v)));
    return options;
}
inline const Json *variable(const Json &variables, const std::string &ref) {
    for (const auto &v : variables) if (variableRef(v) == ref) return &v;
    return nullptr;
}
inline Json typedValue(const Json &v, const char *key = "value", const char *label = "값") {
    const auto type = v.value("type", "string");
    Json f = spec(key,label,type.c_str(),v.at("initial"));
    if(type=="actor"){f["default"]=nullptr;f["nullable"]=true;f["expression"]=true;f["strictActor"]=true;}
    if (v.contains("options")) { f["type"] = "enum"; f["options"] = v.at("options"); }
    if (type == "number") { f["min"] = -1e6; f["max"] = 1e6; }
    if (type == "string") { f["maxLength"] = 160; f["allowEmpty"] = true; }
    return f;
}
inline std::wstring itemLabel(const Json &item, const Json &catalog) {
    const auto type = item.value("type", "");
    auto definition = find(catalog, type);
    std::wstring s = definition ? wide(definition->value("label", type)) : wide(type);
    for (auto it = item.begin(); it != item.end(); ++it) if (it.key() != "type") {
        s += L" · " + display(it.value());
    }
    return s;
}

}
