// Production expression editor and validator regression. Real Win32 controls;
// no injected product code or user windows. Pass the host's catalog JSON file.
#include "../native/desktop/windows/behavior_values.hpp"
#include "../native/desktop/windows/chrome.hpp"
#include <commctrl.h>
#include <fstream>
#include <filesystem>
#include <thread>
#include <cstdio>
#include <stdexcept>

using namespace behaviorui;
HWND owner;HINSTANCE instance;HFONT font;
void require(bool value,const char *message){if(!value)throw std::runtime_error(message);}
std::wstring wide(const std::string &s){int n=MultiByteToWideChar(CP_UTF8,0,s.data(),int(s.size()),nullptr,0);std::wstring v(n,0);MultiByteToWideChar(CP_UTF8,0,s.data(),int(s.size()),v.data(),n);return v;}
std::wstring text(HWND w){std::wstring s(GetWindowTextLengthW(w)+1,0);GetWindowTextW(w,s.data(),int(s.size()));s.resize(wcslen(s.c_str()));return s;}
HWND ownedDialog() {
    HWND found=nullptr;
    EnumWindows([](HWND w,LPARAM p)->BOOL {
        DWORD pid=0;GetWindowThreadProcessId(w,&pid);
        if(pid!=GetCurrentProcessId()||!IsWindowVisible(w)||GetWindow(w,GW_OWNER)!=owner)return TRUE;
        wchar_t cls[128]{};GetClassNameW(w,cls,128);
        if(std::wstring(cls)==L"Vibereal.ValueEditor"){*reinterpret_cast<HWND*>(p)=w;return FALSE;}return TRUE;
    },reinterpret_cast<LPARAM>(&found));
    return found;
}
HWND dialog() {
    for(int i=0;i<400;++i){if(auto found=ownedDialog())return found;Sleep(10);}
    throw std::runtime_error("owned value editor missing");
}
void click(HWND w,int id){SendMessageW(w,WM_COMMAND,id,0);}
void choose(HWND w,int id,int value){auto c=GetDlgItem(w,id);require(c!=nullptr,"missing choice");SendMessageW(c,CB_SETCURSEL,value,0);SendMessageW(w,WM_COMMAND,MAKEWPARAM(id,CBN_SELCHANGE),reinterpret_cast<LPARAM>(c));}
void chooseLabel(HWND w,int id,const std::wstring &label){auto c=GetDlgItem(w,id);auto index=SendMessageW(c,CB_FINDSTRINGEXACT,-1,reinterpret_cast<LPARAM>(label.c_str()));require(index>=0,"choice label missing");choose(w,id,int(index));}
void setText(HWND w,int id,const wchar_t *value){require(SetWindowTextW(GetDlgItem(w,id),value)!=0,"text rejected");}
void selectNode(HWND w,std::initializer_list<int> path) {
    auto tree=GetDlgItem(w,100);auto item=TreeView_GetRoot(tree);
    for(auto index:path){item=TreeView_GetChild(tree,item);while(index-->0&&item)item=TreeView_GetNextSibling(tree,item);}
    require(item!=nullptr,"operand missing");require(TreeView_SelectItem(tree,item)!=FALSE,"tree selection failed");
}
void contains(HWND w,const wchar_t *needle) {
    struct Search{const wchar_t *text;bool found=false;}s{needle};
    EnumChildWindows(w,[](HWND child,LPARAM p)->BOOL{auto &s=*reinterpret_cast<Search*>(p);if(text(child).find(s.text)!=std::wstring::npos)s.found=true;return TRUE;},reinterpret_cast<LPARAM>(&s));
    require(s.found,"expected explanation missing");
}
bool edit(Json &value,const values::Context &context,const std::string &type,const std::function<void(HWND)> &drive) {
    static unsigned count=0;std::fprintf(stderr,"UI case %u\n",++count);std::fflush(stderr);
    std::exception_ptr failure;
    std::thread controller([&]{try{auto w=dialog();drive(w);PostMessageW(owner,WM_NULL,0,0);}catch(...){failure=std::current_exception();if(auto w=ownedDialog())PostMessageW(w,WM_CLOSE,0,0);PostMessageW(owner,WM_NULL,0,0);}});
    bool accepted=values::edit(owner,instance,font,96,context,Json{{"type",type}},value);controller.join();
    if(failure)std::rethrow_exception(failure);return accepted;
}
Json op(const char *name,Json args){return {{"kind","operation"},{"op",name},{"args",args}};}
Json ref(const char *name){return {{"kind","variable"},{"variable",name}};}
Json event(const char *field){return {{"kind","event"},{"field",field}};}
std::wstring operationLabel(const Json &catalog,const char *id){for(const auto &v:catalog.at("expressions").at("operators"))if(v.at("id")==id)return wide(v.at("label"));throw std::runtime_error("operator missing");}

int wmain(int argc,wchar_t **argv) {
    try {
        require(argc==2,"catalog argument required");std::ifstream file{std::filesystem::path(argv[1])};Json catalog;file>>catalog;
        require(catalog.at("version")==17&&catalog.at("expressions").at("version")==6&&catalog.at("expressions").at("operators").size()==32,"catalog contract mismatch");
        Json variables=Json::array({
            Json{{"id","a"},{"name","체력"},{"scope","level"},{"type","number"},{"initial",3}},
            Json{{"id","b"},{"name","한도"},{"scope","level"},{"type","number"},{"initial",10}},
            Json{{"id","flag"},{"name","완료"},{"scope","level"},{"type","boolean"},{"initial",false}},
            Json{{"id","label"},{"name","문구"},{"scope","level"},{"type","string"},{"initial","닫힘"},{"options",Json::array({"닫힘","열림"})}}
        });
        values::Context context{catalog,variables,Json::array({Json{{"name","damage"},{"type","number"}}}),Json{{"type","change"},{"variable","level:a"}}};
        Json rayVariables=variables;rayVariables.push_back(Json{{"id","target"},{"name","대상 액터"},{"scope","level"},{"type","actor"},{"initial",nullptr}});
        values::Context rayContext{catalog,rayVariables,Json::array(),Json{{"type","start"}}};
        require(values::validate(op("raycast",Json::array({ref("level:target"),1,0,0,12})),"actor",rayContext).empty(),"raycast signature rejected");
        auto hypot=op("hypot",Json::array({3,4}));
        require(values::validate(hypot,"number",context).empty(),"hypot signature rejected");
        Json hypotLogic={{"version",1},{"variables",variables},{"signals",Json::array()},{"functions",Json::array()},{"rules",Json::array({Json{{"event",Json{{"type","start"}}},{"conditions",Json::array()},{"actions",Json::array({Json{{"type","set"},{"variable","level:a"},{"value",hypot}}})}}})}};
        require(values::minimumVersion(hypotLogic,context)==16,"hypot did not promote behavior to version 16");
        require(!values::validate(op("raycast",Json::array({ref("level:a"),1,0,0,12})),"actor",rayContext).empty(),"numeric raycast origin accepted");
        require(values::validate(op("overlaps",Json::array({ref("level:target"),ref("level:target")})),"boolean",rayContext).empty(),"shape overlap signature rejected");
        auto nested=op("add",Json::array({ref("level:a"),op("multiply",Json::array({2,event("old")}))}));
        require(values::validate(nested,"number",context).empty(),"valid nested arithmetic rejected");
        require(values::validate(op("and",Json::array({op("lt",Json::array({ref("level:a"),ref("level:b")})),ref("level:flag")})),"boolean",context).empty(),"typed boolean rejected");
        require(!values::validate(op("eq",Json::array({1,"1"})),"boolean",context).empty(),"mixed-type equality accepted");
        require(!values::validate(ref("level:missing"),"number",context).empty(),"missing variable accepted");
        auto start=context;start.event={{"type","start"}};require(!values::validate(event("old"),"number",start).empty(),"old allowed for start");
        auto signal=context;signal.event={{"type","signal"},{"name","damage"}};require(values::validate(event("payload"),"number",signal).empty(),"declared payload missing");
        signal.event["name"]="unknown";require(!values::validate(event("payload"),"number",signal).empty(),"undeclared payload accepted");
        require(!values::validate("other","string",context,Json::array({"open","closed"})).empty(),"literal enum bypass");
        require(values::validate(op("concat",Json::array({"o","pen"})),"string",context,Json::array({"open","closed"})).empty(),"computed enum should defer result check");
        Json depth=0;for(int i=0;i<7;++i)depth=op("negate",Json::array({depth}));require(values::validate(depth,"number",context).empty(),"depth8 rejected");
        depth=op("negate",Json::array({depth}));require(!values::validate(depth,"number",context).empty(),"depth9 accepted");
        Json tree=0;for(int i=0;i<5;++i)tree=op("add",Json::array({tree,tree}));tree=op("negate",Json::array({tree}));
        require(values::validate(tree,"number",context).empty(),"64 nodes rejected");tree=op("negate",Json::array({tree}));require(!values::validate(tree,"number",context).empty(),"65 nodes accepted");
        Json rule={{"id","r"},{"name","규칙"},{"event",Json{{"type","start"}}},{"conditions",Json::array()},
                   {"actions",Json::array({Json{{"type","set"},{"variable","level:a"},{"value",37}}})}};
        auto enumRule=rule;enumRule["conditions"]=Json::array({Json{{"variable","level:label"},{"op","eq"},{"value","wrong"}}});
        require(!values::validateRule(enumRule,variables,context.signals,catalog).empty(),"raw enum condition bypass");
        enumRule["conditions"][0]["value"]={{"kind","literal"},{"value","wrong"}};
        require(!values::validateRule(enumRule,variables,context.signals,catalog).empty(),"wrapped enum condition bypass");
        enumRule["conditions"][0]["value"]=op("concat",Json::array({"wrong",""}));
        require(values::validateRule(enumRule,variables,context.signals,catalog).empty(),"computed enum condition wrongly restricted");
        Json logic={{"version",1},{"variables",variables},{"rules",Json::array({rule})}};
        require(!values::requiresV2(logic),"literal logic promoted");logic["signals"]=Json::array();require(!values::requiresV2(logic),"empty signal tab promoted");logic["rules"][0]["actions"][0]["value"]=ref("level:b");require(values::requiresV2(logic),"expression not promoted");
        std::puts("PASS expression type/event/enum/depth/node validation and legacy promotion");std::fflush(stdout);

        instance=GetModuleHandleW(nullptr);chrome::setup(96);font=CreateFontW(-14,0,0,0,400,FALSE,FALSE,FALSE,DEFAULT_CHARSET,0,0,0,0,L"Arial");
        WNDCLASSW cls{};cls.hInstance=instance;cls.lpfnWndProc=DefWindowProcW;cls.lpszClassName=L"Vibereal.ExpressionTestOwner";RegisterClassW(&cls);
        owner=CreateWindowW(cls.lpszClassName,L"Expression regression",WS_OVERLAPPEDWINDOW,30,30,900,700,nullptr,nullptr,instance,nullptr);ShowWindow(owner,SW_SHOW);
        Json value=nested;
        require(edit(value,context,"number",[](HWND w){click(w,1);})&&value==nested,"no-op AST round trip lost data");
        Json wrapped={{"kind","literal"},{"value",true}};auto before=wrapped;
        require(values::validate(wrapped,"boolean",context).empty(),"literal wrapper rejected by validator");
        require(edit(wrapped,context,"boolean",[](HWND w){click(w,1);require(!IsWindow(w),"literal wrapper dialog rejected");})&&wrapped==before,"literal wrapper was rewritten");
        Json boolTree=op("and",Json::array({op("lt",Json::array({ref("level:a"),ref("level:b")})),ref("level:flag")}));before=boolTree;
        require(edit(boolTree,context,"boolean",[](HWND w){selectNode(w,{0,0});click(w,1);})&&boolTree==before,"boolean nested tree changed on reopen");
        Json stringTree=op("concat",Json::array({"상태: ",op("concat",Json::array({ref("level:label"),"!"}))}));before=stringTree;
        require(edit(stringTree,context,"string",[](HWND w){selectNode(w,{1,0});click(w,1);})&&stringTree==before,"string nested tree changed on reopen");

        require(edit(value,context,"number",[](HWND w){selectNode(w,{1,0});setText(w,204,L"7");click(w,210);click(w,211);click(w,1);})&&value==nested,"subtree cancel changed AST");
        require(!edit(value,context,"number",[](HWND w){selectNode(w,{1,0});setText(w,204,L"7");click(w,210);click(w,2);})&&value==nested,"whole dialog cancel changed AST");
        Json invalid=ref("level:label");before=invalid;
        require(!edit(invalid,context,"number",[](HWND w){require(SendMessageW(GetDlgItem(w,203),CB_GETCOUNT,0,0)==2,"variable filter leaked incompatible type");click(w,1);require(IsWindow(w),"invalid AST accepted");contains(w,L"값 종류");click(w,2);})&&invalid==before,"invalid variable reference lost");
        invalid=event("old");before=invalid;
        require(!edit(invalid,start,"number",[](HWND w){require(SendMessageW(GetDlgItem(w,203),CB_GETCOUNT,0,0)==0,"invalid event field listed");click(w,1);require(IsWindow(w),"invalid event accepted");click(w,2);})&&invalid==before,"invalid event lost");
        Json fresh=0;
        require(edit(fresh,context,"number",[&](HWND w){
            choose(w,201,3);chooseLabel(w,203,operationLabel(catalog,"add"));click(w,210);
            selectNode(w,{0});choose(w,201,1);choose(w,203,1);click(w,210);
            selectNode(w,{1});choose(w,201,2);chooseLabel(w,203,L"변경 전 값");click(w,210);click(w,1);
        }),"cannot construct reference + event value");
        require(fresh==op("add",Json::array({ref("level:b"),event("old")})),"constructed AST mismatch");
        std::puts("PASS real Win32 AST round trip, subtree/global cancel, invalid-context preservation, filtered references and construction");
        DestroyWindow(owner);DeleteObject(font);chrome::shutdown();return 0;
    }catch(const std::exception &e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}
}
