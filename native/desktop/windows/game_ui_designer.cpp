#include "game_ui_designer.hpp"
#include "game_ui_authoring_model.hpp"
#include "game_ui_actions.hpp"
#include "game_ui_action_model.hpp"
#include "game_ui_canvas.hpp"
#include "game_ui_canvas_history.hpp"
#include "../shared/game_ui_interaction.hpp"
#include "behavior_forms.hpp"
#include <shobjidl.h>
#include <wrl/client.h>
#include <memory>
#include <map>
#include <set>
#include <tuple>
#include <cmath>

namespace gameui {
namespace {
using namespace behaviorui::forms;
using Microsoft::WRL::ComPtr;
constexpr wchar_t ClassName[] = L"Vibereal.GameUIDesigner";
constexpr double FlowPi=3.14159265358979323846;
enum Control { Apply = 100, Reload, Reference, Screens, NewScreen, CopyScreen, DeleteScreen,
               ScreenProperties, ScreenLevels, Nodes, AddText, AddImage, AddButton, AddContainer,
               RemoveNode, ParentNode, UpNode, DownNode, NodeCommon, NodeRect, NodeStyle, NodeBindings, NodeActions,
               Images, ImportImage, ReplaceImage, RenameImage, DeleteImage, Preview, PreviewSize, CanvasUndo, CanvasRedo, CanvasHelp,
               NewDialogueScreen, DialogueFlow, QuestData };
Json latest = Json::object();
std::string requestID(const char *prefix) {
    static unsigned long long sequence = 0;
    return std::string(prefix) + "-" + std::to_string(GetCurrentProcessId()) + "-" + std::to_string(GetTickCount64()) + "-" + std::to_string(++sequence);
}
Json numeric(const char *key, const char *label, double min, double max) {
    auto f = spec(key, label, "number"); f["min"] = min; f["max"] = max; return f;
}
Json choice(const char *key, const char *label, Json choices) {
    auto f = spec(key, label, "enum"); f["options"] = std::move(choices); return f;
}
Json nameField() { auto f = spec("name", "이름", "string"); f["maxLength"] = 80; return f; }
std::wstring shown(const std::string &s) { return wide(s.find('\0')==std::string::npos?s:behaviorui::propertyvalue::showNul(s)); }
bool color(const Json &v) {
    if (!v.is_string()) return false; const auto s = v.get<std::string>();
    return s.size() == 9 && s[0] == '#' && std::all_of(s.begin() + 1, s.end(), [](unsigned char c) { return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'); });
}
bool sameZero(const Json &v) { return v == Json::array({0, 0}); }

struct DialogueFlowEdge { std::string source,target,kind; size_t count=0; std::set<std::string> variables; };
struct DialogueFlowEditableRoute { std::string source,target,kind,variable,buttonID,buttonName; };
struct DialogueFlowGraph { Json screens=Json::array();std::vector<DialogueFlowEdge> edges;std::vector<DialogueFlowEditableRoute> editableRoutes;std::string selected;double scale=1;HFONT font=nullptr; };
int dialogueFlowPx(const DialogueFlowGraph *graph,int value) { return std::max(1,int(std::lround(value*(graph?graph->scale:1.0)))); }
std::wstring dialogueFlowRouteLabel(const DialogueFlowEdge &edge) {
    std::string variables;for(const auto &name:edge.variables){if(!variables.empty())variables+=", ";variables+=name;}
    return wide(edge.kind+(variables.empty()?"":" "+variables)+" ×"+std::to_string(edge.count));
}
std::wstring dialogueFlowRouteDetails(const DialogueFlowGraph &graph) {
    std::map<std::string,std::string> names;for(const auto &screen:graph.screens){const auto id=screen.value("id","");names[id]=screen.value("name",id)+" ("+id+")";}
    std::wstring details;for(const auto &edge:graph.edges){if(!details.empty())details+=L"\r\n";details+=wide(names[edge.source])+L" → "+wide(names[edge.target])+L" · "+dialogueFlowRouteLabel(edge);}
    return details.empty()?L"표시할 화면 경로가 없습니다.":details;
}
std::wstring dialogueFlowSelfLoopLabel(const DialogueFlowGraph &graph,const std::string &screenID) {
    std::wstring label;for(const auto &edge:graph.edges)if(edge.source==screenID&&edge.target==screenID){if(!label.empty())label+=L" · ";label+=dialogueFlowRouteLabel(edge);}
    return label;
}
std::wstring dialogueFlowEditableRouteLabel(const DialogueFlowGraph &graph,const DialogueFlowEditableRoute &route) {
    std::map<std::string,std::string> names;for(const auto &screen:graph.screens){const auto id=screen.value("id","");names[id]=screen.value("name",id)+" ("+id+")";}
    auto title=names.find(route.source),target=names.find(route.target);const auto sourceName=title==names.end()?route.source:title->second,targetName=target==names.end()?route.target:target->second;
    return wide(sourceName+" · "+route.buttonName+" ("+route.buttonID+") → "+targetName+" · "+route.kind+(route.variable.empty()?"":" ("+route.variable+")"));
}
DialogueFlowGraph makeDialogueFlowGraph(const Json &screens,const std::string &selected) {
    using Key=std::tuple<std::string,std::string,std::string>;std::map<Key,DialogueFlowEdge> grouped;
    auto add=[&](const std::string &source,const std::string &target,const std::string &kind,const std::string &variable){
        if(source.empty()||target.empty())return;auto &edge=grouped[{source,target,kind}];edge.source=source;edge.target=target;edge.kind=kind;++edge.count;if(!variable.empty())edge.variables.insert(variable);
    };
    DialogueFlowGraph graph;graph.screens=screens;graph.selected=selected;
    for(const auto &screen:screens)for(const auto &node:screen.value("nodes",Json::array())){
        if(node.value("type","")!="button"||!node.contains("onClick")||!node.at("onClick").is_object())continue;
        const auto &click=node.at("onClick");const auto kind=click.value("kind","");const auto source=screen.value("id","");const auto buttonID=node.value("id","");const auto buttonName=node.value("name",buttonID);
        auto editable=[&](const std::string &target,const std::string &routeKind,const std::string &variable){if(!source.empty()&&!target.empty()&&!buttonID.empty())graph.editableRoutes.push_back({source,target,routeKind,variable,buttonID,buttonName});};
        if(kind=="screen"){const auto target=click.value("screenId","");add(source,target,"이동","");editable(target,"이동","");}
        else if(kind=="branch") {const auto variable=click.value("variable","");const auto yes=click.value("trueScreenId",""),no=click.value("falseScreenId","");add(source,yes,"참",variable);add(source,no,"거짓",variable);editable(yes,"참",variable);editable(no,"거짓",variable);}
    }
    for(auto &entry:grouped)graph.edges.push_back(std::move(entry.second));return graph;
}
void ensureDialogueFlowDiagram(HINSTANCE instance);
LRESULT CALLBACK dialogueFlowDiagramProc(HWND window,UINT message,WPARAM wParam,LPARAM lParam) {
    auto *graph=reinterpret_cast<DialogueFlowGraph *>(GetWindowLongPtrW(window,GWLP_USERDATA));
    if(message==WM_NCCREATE){graph=static_cast<DialogueFlowGraph *>(reinterpret_cast<CREATESTRUCTW *>(lParam)->lpCreateParams);SetWindowLongPtrW(window,GWLP_USERDATA,reinterpret_cast<LONG_PTR>(graph));}
    if(message==WM_ERASEBKGND)return 1;
    if(message==WM_PAINT){PAINTSTRUCT paint{};HDC dc=BeginPaint(window,&paint);RECT bounds{};GetClientRect(window,&bounds);HBRUSH background=CreateSolidBrush(chrome::panel);FillRect(dc,&bounds,background);DeleteObject(background);SetBkMode(dc,TRANSPARENT);HGDIOBJ oldFont=graph&&graph->font?SelectObject(dc,graph->font):nullptr;
        std::map<std::string,RECT> cards;std::map<std::string,size_t> outgoing;const int margin=dialogueFlowPx(graph,18),gap=dialogueFlowPx(graph,18),columns=4,cardHeight=dialogueFlowPx(graph,60),rowStride=dialogueFlowPx(graph,100),cardWidth=std::max(dialogueFlowPx(graph,120),int((bounds.right-margin*2-gap*(columns-1))/columns));
        if(graph)for(size_t i=0;i<graph->screens.size();++i){const auto &screen=graph->screens[i];const auto id=screen.value("id","");const int column=int(i%columns),row=int(i/columns),x=margin+column*(cardWidth+gap),y=margin+row*rowStride;cards[id]=RECT{x,y,x+cardWidth,y+cardHeight};outgoing[id]=0;}
        if(graph)for(const auto &edge:graph->edges){auto from=cards.find(edge.source),to=cards.find(edge.target);if(from==cards.end()||to==cards.end())continue;outgoing[edge.source]+=edge.count;if(edge.source==edge.target)continue;RECT a=from->second,b=to->second;int x1=(a.left+a.right)/2,y1=(a.top+a.bottom)/2,x2=(b.left+b.right)/2,y2=(b.top+b.bottom)/2;const int dx=x2-x1,dy=y2-y1;
            if(std::abs(dx)>=std::abs(dy)){x1=dx>=0?a.right:a.left;x2=dx>=0?b.left:b.right;}else{y1=dy>=0?a.bottom:a.top;y2=dy>=0?b.top:b.bottom;}
            const COLORREF color=edge.kind=="참"?RGB(48,145,88):edge.kind=="거짓"?RGB(190,82,82):RGB(74,128,200);const double angle=std::atan2(double(y2-y1),double(x2-x1));HPEN pen=CreatePen(PS_SOLID,dialogueFlowPx(graph,2),color);auto old=SelectObject(dc,pen);MoveToEx(dc,x1,y1,nullptr);LineTo(dc,x2,y2);const int ah=dialogueFlowPx(graph,7);MoveToEx(dc,x2-int(ah*std::cos(angle-FlowPi/6)),y2-int(ah*std::sin(angle-FlowPi/6)),nullptr);LineTo(dc,x2,y2);LineTo(dc,x2-int(ah*std::cos(angle+FlowPi/6)),y2-int(ah*std::sin(angle+FlowPi/6)));SelectObject(dc,old);DeleteObject(pen);
            const auto label=dialogueFlowRouteLabel(edge);RECT text{(x1+x2)/2-dialogueFlowPx(graph,72),(y1+y2)/2-dialogueFlowPx(graph,17),(x1+x2)/2+dialogueFlowPx(graph,76),(y1+y2)/2-dialogueFlowPx(graph,1)};SetTextColor(dc,color);DrawTextW(dc,label.c_str(),-1,&text,DT_CENTER|DT_SINGLELINE|DT_END_ELLIPSIS);
        }
        if(graph)for(size_t i=0;i<graph->screens.size();++i){const auto &screen=graph->screens[i];auto it=cards.find(screen.value("id",""));if(it==cards.end())continue;RECT r=it->second;const bool selected=screen.value("id","")==graph->selected;HBRUSH brush=CreateSolidBrush(selected?RGB(218,233,250):RGB(247,248,250));HPEN pen=CreatePen(PS_SOLID,dialogueFlowPx(graph,selected?2:1),selected?RGB(59,125,205):RGB(126,142,160));auto oldBrush=SelectObject(dc,brush);auto oldPen=SelectObject(dc,pen);RoundRect(dc,r.left,r.top,r.right,r.bottom,dialogueFlowPx(graph,12),dialogueFlowPx(graph,12));SelectObject(dc,oldBrush);SelectObject(dc,oldPen);DeleteObject(brush);DeleteObject(pen);
            SetTextColor(dc,RGB(35,44,56));RECT title=r;title.left+=dialogueFlowPx(graph,9);title.right-=dialogueFlowPx(graph,9);title.top+=dialogueFlowPx(graph,7);title.bottom=title.top+dialogueFlowPx(graph,23);auto heading=shown(screen.value("name",screen.value("id","화면")));DrawTextW(dc,heading.c_str(),-1,&title,DT_LEFT|DT_SINGLELINE|DT_END_ELLIPSIS);
            RECT detail=r;detail.left+=dialogueFlowPx(graph,9);detail.right-=dialogueFlowPx(graph,9);detail.top+=dialogueFlowPx(graph,35);detail.bottom-=dialogueFlowPx(graph,5);auto subtitle=wide(screen.value("id","")+" · "+screen.value("role","")+(screen.value("modal",false)?" · 모달":" · 비모달")+" · 연결 "+std::to_string(outgoing[screen.value("id","")])+"개");SetTextColor(dc,RGB(103,112,124));DrawTextW(dc,subtitle.c_str(),-1,&detail,DT_LEFT|DT_SINGLELINE|DT_END_ELLIPSIS);
        }
        if(graph)for(const auto &edge:graph->edges)if(edge.source==edge.target){auto it=cards.find(edge.source);if(it==cards.end())continue;const RECT r=it->second;POINT points[]={{r.right-dialogueFlowPx(graph,58),r.bottom},{r.right-dialogueFlowPx(graph,58),r.bottom+dialogueFlowPx(graph,22)},{r.right-dialogueFlowPx(graph,14),r.bottom+dialogueFlowPx(graph,22)},{r.right-dialogueFlowPx(graph,14),r.bottom}};const COLORREF color=edge.kind=="참"?RGB(48,145,88):edge.kind=="거짓"?RGB(190,82,82):RGB(74,128,200);HPEN pen=CreatePen(PS_SOLID,dialogueFlowPx(graph,2),color);auto old=SelectObject(dc,pen);PolyBezier(dc,points,4);const int x2=points[3].x,y2=points[3].y,ah=dialogueFlowPx(graph,7);const double angle=-FlowPi/2;MoveToEx(dc,x2-int(ah*std::cos(angle-FlowPi/6)),y2-int(ah*std::sin(angle-FlowPi/6)),nullptr);LineTo(dc,x2,y2);LineTo(dc,x2-int(ah*std::cos(angle+FlowPi/6)),y2-int(ah*std::sin(angle+FlowPi/6)));SelectObject(dc,old);DeleteObject(pen);}
        if(graph)for(const auto &screen:graph->screens){const auto id=screen.value("id","");const auto label=dialogueFlowSelfLoopLabel(*graph,id);if(label.empty())continue;auto it=cards.find(id);if(it==cards.end())continue;const RECT r=it->second;RECT text{r.left,r.bottom+dialogueFlowPx(graph,24),r.right,r.bottom+dialogueFlowPx(graph,39)};SetTextColor(dc,RGB(103,112,124));DrawTextW(dc,label.c_str(),-1,&text,DT_CENTER|DT_SINGLELINE|DT_END_ELLIPSIS);}
        if(oldFont)SelectObject(dc,oldFont);
        EndPaint(window,&paint);return 0;
    }
    return DefWindowProcW(window,message,wParam,lParam);
}
void ensureDialogueFlowDiagram(HINSTANCE instance) {static std::once_flag once;std::call_once(once,[&]{WNDCLASSEXW cls{sizeof(cls)};cls.hInstance=instance;cls.lpfnWndProc=dialogueFlowDiagramProc;cls.lpszClassName=L"Vibereal.GameUIDialogueFlowDiagram";cls.hCursor=LoadCursor(nullptr,IDC_ARROW);RegisterClassExW(&cls);});}

class DialogueFlowOverview final:public Modal {
    DialogueFlowGraph graph;HWND picker{},routePicker{},diagram{},editRouteButton{};std::vector<std::string> screenIDs;
    void refreshGraph(){const auto index=SendMessageW(picker,CB_GETCURSEL,0,0);if(index>=0&&size_t(index)<screenIDs.size())graph.selected=screenIDs[size_t(index)];if(diagram)InvalidateRect(diagram,nullptr,TRUE);}
public:
    std::string result,resultRouteScreenID,resultButtonID;
    DialogueFlowOverview(Environment &environment,HWND owner,const Json &ui,const std::string &selected):Modal(environment),graph(makeDialogueFlowGraph(ui.value("screens",Json::array()),selected)){
        create(owner,L"프로젝트 대화 흐름",1000,680);ensureDialogueFlowDiagram(env.instance);graph.scale=double(env.dpi)/96.0;graph.font=env.font;
        label(L"저장된 모든 화면의 버튼 경로를 표시합니다. 경로를 고르면 해당 버튼의 기존 동작 편집기를 엽니다. 적용한 변경은 화면 저장 전까지 초안에만 남습니다.",16,14,968,42);
        picker=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST|WS_VSCROLL,10,16,58,480,240);
        for(const auto &screen:graph.screens){const auto id=screen.value("id","");screenIDs.push_back(id);const auto title=shown(screen.value("name",id))+L" ("+wide(id)+L")";SendMessageW(picker,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(title.c_str()));if(id==selected)SendMessageW(picker,CB_SETCURSEL,screenIDs.size()-1,0);}
        if(SendMessageW(picker,CB_GETCURSEL,0,0)<0&&!screenIDs.empty())SendMessageW(picker,CB_SETCURSEL,0,0);refreshGraph();
        routePicker=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST|WS_VSCROLL,13,514,58,470,240);
        for(const auto &route:graph.editableRoutes){const auto label=dialogueFlowEditableRouteLabel(graph,route);SendMessageW(routePicker,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));}
        if(!graph.editableRoutes.empty())SendMessageW(routePicker,CB_SETCURSEL,0,0);
        diagram=CreateWindowExW(0,L"Vibereal.GameUIDialogueFlowDiagram",L"대화 흐름 그래프",WS_CHILD|WS_VISIBLE|WS_BORDER,env.px(16),env.px(104),env.px(968),env.px(420),window,nullptr,env.instance,&graph);if(!diagram)throw std::runtime_error("대화 흐름 그래프를 표시하지 못했습니다.");
        label(L"전체 경로 상세 · 분기 변수 이름",16,532,968,22);HWND details=control(L"EDIT",L"",WS_BORDER|WS_VSCROLL|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY|WS_TABSTOP,12,16,556,968,54);const auto detailText=dialogueFlowRouteDetails(graph);SetWindowTextW(details,detailText.c_str());SetWindowPos(details,nullptr,env.px(16),env.px(556),env.px(968),env.px(54),SWP_NOACTIVATE|SWP_NOZORDER);
        button(L"닫기",2,680,620,82);button(L"선택 화면 편집",1,768,620,104);editRouteButton=button(L"선택 경로 편집",3,878,620,106);EnableWindow(editRouteButton,!graph.editableRoutes.empty());
    }
    void command(int id,int notification)override{
        if(id==10&&notification==CBN_SELCHANGE){refreshGraph();return;}
        if(id==2){close();return;}
        if(id==3){const auto route=SendMessageW(routePicker,CB_GETCURSEL,0,0);if(route<0||size_t(route)>=graph.editableRoutes.size())throw std::runtime_error("편집할 경로를 선택하세요.");resultRouteScreenID=graph.editableRoutes[size_t(route)].source;resultButtonID=graph.editableRoutes[size_t(route)].buttonID;accepted=true;close();return;}
        if(id!=1)return;const auto index=SendMessageW(picker,CB_GETCURSEL,0,0);if(index<0||size_t(index)>=screenIDs.size())throw std::runtime_error("편집할 화면을 선택하세요.");result=screenIDs[size_t(index)];accepted=true;close();
    }
};

class LevelPicker : public Modal {
    HWND items; Json levels; std::vector<std::string> ids;
public:
    Json result;
    LevelPicker(Environment &e, HWND owner, const Json &selected) : Modal(e), levels(e.state.value("levels", Json::array())), result(selected) {
        create(owner, L"화면 적용 레벨", 570, 420);
        label(L"비워 두면 모든 레벨에 적용합니다. level 변수 바인딩에는 명시적인 레벨 선택이 필요합니다.", 16, 16, 530, 50);
        items = control(L"LISTBOX", L"", WS_BORDER | WS_VSCROLL | WS_TABSTOP | LBS_MULTIPLESEL | LBS_NOINTEGRALHEIGHT, 10, 16, 75, 530, 230);
        for (const auto &level : levels) {
            auto id = level.at("id").get<std::string>(); ids.push_back(id);
            auto label = shown(level.value("name", id)) + L" · " + wide(id);
            auto i = SendMessageW(items, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(label.c_str()));
            SendMessageW(items, LB_SETSEL, std::find(selected.begin(), selected.end(), id) != selected.end(), i);
        }
        feedback = label(L"현재 초안에만 반영합니다. 디자이너의 화면 저장으로 프로젝트에 적용하세요.", 16, 314, 530, 40);
        button(L"취소", 2, 340, 354); button(L"초안에 적용", 1, 445, 354);
    }
    void command(int id, int) override {
        if (id == 2) { close(); return; } if (id != 1) return;
        result = Json::array(); for (size_t i = 0; i < ids.size(); ++i) if (SendMessageW(items, LB_GETSEL, i, 0) > 0) result.push_back(ids[i]);
        accepted = true; close();
    }
};

class Designer {
    Environment env;
    model::Draft draft;
    HWND owner{}, screenList{}, nodeList{}, imageList{}, details{}, feedback{}, previewLabel{}, title{};
    std::vector<HWND> controls;
    std::vector<std::string> screenIDs, nodeIDs, imageIDs;
    std::string imageID;
    Json questDataDraft;
    std::string questDataDraftRevision;
    model::Preview previewState;
    std::unique_ptr<Canvas> canvas;
    std::string canvasBackend="auto";
    gameuiedit::History canvasHistory;
    Json observedDraft;
    int previewWidth = 1280, previewHeight = 720;
    bool childModal = false, refreshing = false;
    std::wstring message;
public:
    HWND window{};
    Designer(HWND parent, HINSTANCE instance, HFONT font, int dpi, const Json &state, behaviorui::Send send)
        : env{instance, font, dpi, state, Json::object(), Json::array(), std::move(send)}, owner(parent) {
        const auto ui = model::library(state); const auto &screens = ui.at("screens");
        draft.load(state, screens.empty() ? "" : screens[0].value("id", ""));
        observedDraft=draft.value;
        canvasBackend=state.value("backend",std::string("auto"));
        previewWidth = ui.at("referenceSize")[0]; previewHeight = ui.at("referenceSize")[1];
        WNDCLASSEXW cls{sizeof(cls)}; cls.hInstance = instance; cls.lpfnWndProc = proc; cls.lpszClassName = ClassName; cls.hCursor = LoadCursor(nullptr, IDC_ARROW);
        RegisterClassExW(&cls);
        RECT r; GetWindowRect(parent, &r);
        window = CreateWindowExW(WS_EX_CONTROLPARENT, ClassName, L"게임 UI 디자이너 · 개발 중", WS_OVERLAPPEDWINDOW,
            r.left + env.px(28), r.top + env.px(28), env.px(1130), env.px(790), parent, nullptr, instance, this);
        if (!window) throw std::runtime_error("게임 UI 디자이너 창을 열지 못했습니다.");
        try {
        chrome::darkTitle(window);
        title = label(L"게임 UI · 네이티브 작성", 0);
        button(L"화면 저장", Apply); button(L"최신 상태 불러오기", Reload); button(L"기준 크기…", Reference);
        screenList = list(Screens); button(L"새 화면", NewScreen); button(L"복제", CopyScreen); button(L"삭제", DeleteScreen);
        button(L"이름·역할…", ScreenProperties); button(L"적용 레벨…", ScreenLevels);
        button(L"대화 화면 템플릿 만들기", NewDialogueScreen);button(L"대화 흐름 보기",DialogueFlow);
        button(L"퀘스트·보상 데이터…",QuestData);
        nodeList = list(Nodes); button(L"Text", AddText); button(L"Image", AddImage); button(L"Button", AddButton); button(L"Container", AddContainer);
        button(L"요소 삭제", RemoveNode); button(L"부모 변경…", ParentNode); button(L"위로", UpNode); button(L"아래로", DownNode);
        details = control(L"EDIT", L"", WS_BORDER | WS_VSCROLL | ES_MULTILINE | ES_AUTOVSCROLL | ES_READONLY | WS_TABSTOP, 0);
        button(L"이름·표시·입력…", NodeCommon); button(L"위치·크기…", NodeRect); button(L"종류별 속성…", NodeStyle); button(L"변수 바인딩…", NodeBindings);
        button(L"클릭 동작…",NodeActions);
        imageList = list(Images); button(L"PNG 가져오기…", ImportImage); button(L"교체…", ReplaceImage); button(L"이름…", RenameImage); button(L"삭제", DeleteImage);
        previewLabel = label(L"GPU 캔버스 · 화면을 선택하세요.\r\nUI 프로젝트의 플레이·게임 내보내기는 아직 지원하지 않습니다.", 0);
        button(L"미리보기", Preview); button(L"미리보기 크기…", PreviewSize);
        button(L"캔버스 취소", CanvasUndo); button(L"다시 실행", CanvasRedo);button(L"조작 도움말",CanvasHelp);
        canvas=std::make_unique<Canvas>(window,instance,[this](const std::wstring &message){
            if(previewLabel)SetWindowTextW(previewLabel,(message+L"\r\n변수는 fallback 표시값을 사용합니다.").c_str());
        });
        canvas->handleScale(double(env.dpi)/96);
        canvas->editing({
            [this](const Json &snapshot){return !childModal&&draft.editable()&&draft.value==snapshot;},
            [this](const std::string &id){if(draft.value.is_object()&&model::find(draft.value.at("nodes"),id)){draft.selectedNode=id;refresh();}},
            [this](const Json &before,const Json &after){return canvasCommit(before,after);}
        });
        feedback = label(L"", 0); refresh(); layout();
        ShowWindow(window, SW_SHOW); SetForegroundWindow(window); SetFocus(screenList);
        SetTimer(window,1,250,nullptr);
        } catch (...) { canvas.reset(); if(window)DestroyWindow(window); window=nullptr; throw; }
    }
    ~Designer() { canvas.reset(); if (window && IsWindow(window)) DestroyWindow(window); }
    int px(int v) const { return env.px(v); }
    HWND control(const wchar_t *cls, const std::wstring &text, DWORD style, int id) {
        HWND c = CreateWindowExW(0, cls, text.c_str(), WS_CHILD | WS_VISIBLE | style, 0, 0, 1, 1, window, reinterpret_cast<HMENU>(INT_PTR(id)), env.instance, nullptr);
        if (!c) throw std::runtime_error("게임 UI 작성 컨트롤을 만들 수 없습니다.");
        SendMessageW(c, WM_SETFONT, reinterpret_cast<WPARAM>(env.font), TRUE); chrome::styleText(c, chrome::Surface::Panel); controls.push_back(c); return c;
    }
    HWND label(const std::wstring &s, int id) { return control(L"STATIC", s, SS_NOPREFIX, id); }
    HWND button(const wchar_t *s, int id) { auto c = control(L"BUTTON", s, BS_OWNERDRAW | WS_TABSTOP, id); chrome::styleButton(c, id == Apply ? chrome::Button::Apply : chrome::Button::Tool); return c; }
    HWND list(int id) { return control(L"LISTBOX", L"", WS_BORDER | WS_VSCROLL | WS_TABSTOP | LBS_NOTIFY | LBS_NOINTEGRALHEIGHT, id); }
    void place(HWND c, int x, int y, int w, int h) { SetWindowPos(c, nullptr, px(x), px(y), px(std::max(1, w)), px(std::max(1, h)), SWP_NOACTIVATE | SWP_NOZORDER); }
    void place(int id, int x, int y, int w, int h = 28) { place(GetDlgItem(window, id), x, y, w, h); }
    void layout() {
        if (!feedback) return;
        RECT r; GetClientRect(window, &r); const int w = MulDiv(r.right, 96, env.dpi), h = MulDiv(r.bottom, 96, env.dpi);
        const int left = 220, centerX=248, rightX=w-284, rightW=270, centerW=rightX-centerX-14;
        place(title, 14, 12, 280, 26); place(Apply, w - 422, 8, 110); place(Reload, w - 304, 8, 172); place(Reference, w - 124, 8, 110);
        place(screenList,14,48,left,100);place(NewScreen,14,155,74);place(CopyScreen,94,155,66);place(DeleteScreen,166,155,68);
        place(ScreenProperties,14,189,106);place(ScreenLevels,128,189,106);
        place(NewDialogueScreen,14,223,106,28);place(DialogueFlow,128,223,106,28);
        place(QuestData,14,253,left,28);place(nodeList,14,286,left,std::max(80,h-500));
        place(AddText,14,h-200,106);place(AddImage,128,h-200,106);place(AddButton,14,h-166,106);place(AddContainer,128,h-166,106);
        place(ParentNode,14,h-132,106);place(RemoveNode,128,h-132,106);place(UpNode,14,h-98,106);place(DownNode,128,h-98,106);
        if(canvas)place(canvas->window(),centerX,48,centerW,std::max(180,h-270));
        place(imageList,centerX,h-208,centerW,100);
        const int imageButton=(centerW-24)/4;
        place(ImportImage,centerX,h-98,imageButton);place(ReplaceImage,centerX+imageButton+8,h-98,imageButton);place(RenameImage,centerX+(imageButton+8)*2,h-98,imageButton);place(DeleteImage,centerX+(imageButton+8)*3,h-98,imageButton);
        place(details, rightX, 48, rightW, std::max(160, h - 410));
        const int y = h - 352, half = (rightW - 8) / 2;
        place(NodeCommon, rightX, y, half); place(NodeRect, rightX + half + 8, y, half);
        place(NodeStyle, rightX, y + 34, half); place(NodeBindings, rightX + half + 8, y + 34, half);
        place(NodeActions,rightX,y+68,rightW);
        place(previewLabel, rightX, y + 105, rightW, 122); place(Preview, rightX, h - 114, half); place(PreviewSize, rightX + half + 8, h - 114, half);
        const int third=(rightW-12)/3;
        place(CanvasUndo,rightX,h-80,third);place(CanvasRedo,rightX+third+6,h-80,third);place(CanvasHelp,rightX+2*(third+6),h-80,third);
        place(feedback, 14, h - 48, w - 28, 40);
    }
    void status(const std::wstring &s) { message = s; if (feedback) SetWindowTextW(feedback, s.c_str()); }
    Json *selected() {
        if (!draft.value.is_object()) return nullptr;
        for (auto &n : draft.value.at("nodes")) if (n.at("id") == draft.selectedNode) return &n;
        return nullptr;
    }
    void fillList(HWND list, const std::vector<std::pair<std::string, std::wstring>> &items, std::vector<std::string> &ids, const std::string &selection) {
        SendMessageW(list, WM_SETREDRAW, FALSE, 0); SendMessageW(list, LB_RESETCONTENT, 0, 0); ids.clear(); int selected = -1;
        for (const auto &[id, name] : items) { if (id == selection) selected = int(ids.size()); ids.push_back(id); SendMessageW(list, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(name.c_str())); }
        SendMessageW(list, LB_SETCURSEL, selected, 0); SendMessageW(list, WM_SETREDRAW, TRUE, 0); InvalidateRect(list, nullptr, TRUE);
    }
    void refresh() {
        refreshing = true; const auto ui = model::library(draft.state);
        std::vector<std::pair<std::string, std::wstring>> rows;
        const auto currentID = draft.value.is_object() ? draft.value.value("id", "") : "";
        for (const auto &s : ui.at("screens")) rows.emplace_back(s.at("id"), shown(s.value("name", "화면")) + L" · " + wide(s.value("role", "")));
        if (draft.create && draft.value.is_object()) rows.emplace_back(currentID, shown(draft.value.value("name", "새 화면")) + L" · 미저장");
        fillList(screenList, rows, screenIDs, currentID); rows.clear();
        for (const auto &[id, depth] : model::tree(draft.value)) if (const auto *n = model::find(draft.value.at("nodes"), id))
            rows.emplace_back(id, std::wstring(depth * 2, L' ') + shown(n->value("name", id)) + L" · " + wide(n->value("type", "")));
        fillList(nodeList, rows, nodeIDs, draft.selectedNode); rows.clear();
        for (const auto &i : ui.at("images")) rows.emplace_back(i.at("id"), shown(i.value("name", "이미지")));
        if (!model::find(ui.at("images"), imageID)) imageID = rows.empty() ? "" : rows[0].first;
        fillList(imageList, rows, imageIDs, imageID);
        std::wstring description = L"왼쪽에서 화면과 요소를 선택하세요.\r\n새 화면과 PNG를 만드는 시점에 프로젝트 형식 13으로 저장됩니다.";
        if (const auto *n = selected()) {
            description = L"화면 · " + shown(draft.value.value("name", "")) + L"\r\n역할 · " + wide(draft.value.value("role", "")) +
                L" / 모달 · " + (draft.value.value("modal", false) ? L"예" : L"아니오") + L"\r\n\r\n요소 · " + shown(n->value("name", "")) +
                L"\r\n종류 · " + wide(n->value("type", "")) + L"\r\nID · " + wide(n->value("id", "")) + L"\r\n부모 · " + wide(n->value("parent", ""));
            for (auto key : {"anchor", "pivot", "position", "size"}) description += L"\r\n" + wide(key) + L" · " + display(n->at("rect").at(key));
            description += L"\r\n표시 · " + std::wstring(n->value("visible", true) ? L"예" : L"아니오") + L" / 사용 · " + (n->value("enabled", true) ? L"예" : L"아니오");
            if (n->contains("text")) description += L"\r\n문구 · " + shown(n->at("text"));
            if (n->contains("layout")) description += L"\r\n배치 · " + wide(n->at("layout"));
            if (n->contains("imageId")) description += L"\r\n이미지 · " + wide(n->at("imageId"));
            const auto bindings = n->value("bindings", Json::object());
            for (auto it = bindings.begin(); it != bindings.end(); ++it) description += L"\r\n바인딩 " + wide(it.key()) + L" · " + wide(it.value().value("variable", ""));
            if(n->value("type","")=="button"){const auto click=n->value("onClick",Json());std::wstring action=L"무동작";if(click.is_object()&&click.value("kind","")=="intent")for(const auto &[id,name]:actions::intents())if(click.value("intent","")==id)action=wide(name);if(click.is_object()&&click.value("kind","")=="actions")action=L"행동 목록 · "+std::to_wstring(click.at("actions").size())+L"개";if(click.is_object()&&click.value("kind","")=="screen")action=L"대화 페이지 이동 · "+wide(click.value("screenId",""));description+=L"\r\n클릭 · "+action;}
            description+=L"\r\nUI 형식 · "+std::to_wstring(draft.uiVersion)+(draft.uiVersion!=draft.originalUIVersion?L" (승격 초안)":L"");
            description += L"\r\n\r\n속성 변경은 초안입니다. ‘화면 저장’으로 적용하세요.";
        }
        SetWindowTextW(details, description.c_str());
        const bool enabled = draft.editable(), hasScreen = draft.value.is_object(), hasNode = selected() != nullptr;
        for (auto c : controls) if (GetDlgCtrlID(c) != 0) EnableWindow(c, enabled);
        EnableWindow(GetDlgItem(window, Reload), !draft.pending() && !draft.disconnected);
        EnableWindow(GetDlgItem(window,DialogueFlow),enabled&&!model::library(draft.state).at("screens").empty());
        for (int id : {Apply, CopyScreen, ScreenProperties, ScreenLevels, AddText, AddImage, AddButton, AddContainer, Preview, PreviewSize}) EnableWindow(GetDlgItem(window, id), enabled && hasScreen);
        EnableWindow(GetDlgItem(window, DeleteScreen), enabled && hasScreen && !draft.create);
        for (int id : {NodeCommon, NodeRect, NodeStyle, NodeBindings, ParentNode, RemoveNode, UpNode, DownNode}) EnableWindow(GetDlgItem(window, id), enabled && hasNode);
        EnableWindow(GetDlgItem(window,NodeActions),enabled&&hasNode&&selected()->value("type","")=="button");
        for (int id : {ReplaceImage, RenameImage, DeleteImage}) EnableWindow(GetDlgItem(window, id), enabled && !imageID.empty());
        if (hasNode && draft.selectedNode == draft.value.at("root")) for (int id : {NodeRect, ParentNode, RemoveNode, UpNode, DownNode}) EnableWindow(GetDlgItem(window, id), FALSE);
        EnableWindow(GetDlgItem(window,CanvasUndo),enabled&&canvasHistory.canUndo(draft.value));
        EnableWindow(GetDlgItem(window,CanvasRedo),enabled&&canvasHistory.canRedo(draft.value));
        EnableWindow(GetDlgItem(window,CanvasHelp),TRUE);
        if(canvas)canvas->selection(draft.selectedNode);
        std::wstring label = L"게임 UI 디자이너 · 개발 중"; if (draft.dirty()) label += L" · 저장하지 않은 변경"; if (draft.stale) label += L" · 원본 변경됨";
        SetWindowTextW(window, label.c_str());
        if (!draft.error.empty()) status(wide(draft.error)); else if (draft.pending()) status(L"프로젝트에 저장하는 중입니다. 확인 응답을 기다립니다…");
        refreshing = false;
    }
    bool abandon(const wchar_t *reason) {
        if (!draft.dirty()) return true;
        return MessageBoxW(window, reason, L"저장하지 않은 UI 초안", MB_YESNO | MB_ICONWARNING | MB_DEFBUTTON2) == IDYES;
    }
    bool canClose() {
        if(canvas)canvas->cancel();
        if (childModal) { status(L"열린 속성 창을 먼저 적용하거나 취소하세요."); return false; }
        if (draft.pending()) { status(L"저장 결과를 확인한 뒤 닫을 수 있습니다."); return false; }
        if(questDataDraft.is_array()){
            const auto prompt=draft.dirty()?L"화면 초안과 퀘스트·보상 데이터 초안이 프로젝트에 적용되지 않았습니다. 둘 다 버리고 닫을까요?":L"퀘스트·보상 데이터 초안이 프로젝트에 적용되지 않았습니다. 버리고 닫을까요?";
            if(MessageBoxW(window,prompt,L"저장하지 않은 데이터",MB_YESNO|MB_ICONWARNING|MB_DEFBUTTON2)!=IDYES)return false;
            questDataDraft=Json();questDataDraftRevision.clear();return true;
        }
        return abandon(L"화면 초안을 저장하지 않고 디자이너를 닫을까요?");
    }
    void close() { if (canClose()) { canvas.reset(); DestroyWindow(window); } }
    bool edit(const std::wstring &title, Json fields, Json &value, const std::wstring &hint = L"현재 초안에만 반영합니다.", std::function<std::string(const Json &)> verify = {}, int moreHintHeight = 0) {
        if(canvas)canvas->cancel();
        for(auto &field:fields) {
            field["preserveUnchanged"]=true;
            if(field.contains("options"))for(auto &option:field["options"])if(option.is_object()&&option.contains("label")&&option["label"].is_string()) {
                auto label=option["label"].get<std::string>();if(label.find('\0')!=std::string::npos)option["label"]=behaviorui::propertyvalue::showNul(label);
            }
        }
        env.state = draft.state; Properties form(env, window, title, std::move(fields), value, hint, L"적용", nullptr, moreHintHeight); form.verify = std::move(verify);
        childModal = true; const bool ok = form.run(); childModal = false;
        if (ok) value = form.result; return ok;
    }
    void changed(bool canvasEdit=false) {
        if(!canvasEdit&&observedDraft!=draft.value)canvasHistory.clear();
        observedDraft=draft.value;
        if(!draft.stale&&!draft.disconnected)draft.error.clear();
        previewState.invalidate(); showPreview();
        status(draft.stale||draft.disconnected?L"원본 또는 연결이 변경되었습니다. 초안은 보존했으며 저장 전에 최신 상태 확인이 필요합니다.":L"초안을 변경했습니다. 화면 저장으로 프로젝트에 적용하세요."); refresh();
        SetTimer(window, 1, 250, nullptr);
    }
    void submit(Json request) {
        if(canvas)canvas->cancel();
        if(request.value("type","")=="gameUIScreenSet"){auto issue=actions::validateScreen(draft.value,draft.state);if(!issue.empty())throw std::runtime_error(issue);}
        env.send(draft.begin(std::move(request), requestID("ui"))); refresh();
    }
    bool canvasCommit(const Json &before,const Json &after) {
        if(childModal||!draft.applyCanvas(before,after))return false;
        const bool recorded=canvasHistory.push(before,draft.value);
        changed(true);
        if(!recorded)status(L"변경은 초안에 반영됐지만 캔버스 취소 기록을 보관하지 못했습니다. 화면 저장으로 적용하세요.");
        return true;
    }
    void canvasUndo(bool redo) {
        const auto result=applyCanvasHistory(draft,canvasHistory,redo,childModal,[this]{return cancelCanvas();});
        if(result==CanvasHistoryResult::GestureCancelled){status(L"진행 중인 드래그를 취소했습니다. 다시 누르면 캔버스 변경 이력을 적용합니다.");return;}
        if(result==CanvasHistoryResult::Blocked){status(L"현재 상태에서는 캔버스 변경 이력을 적용할 수 없습니다.");return;}
        if(result==CanvasHistoryResult::Empty){status(redo?L"다시 실행할 캔버스 변경이 없습니다.":L"취소할 캔버스 변경이 없습니다. 프로젝트 실행 취소와는 별개입니다.");return;}
        changed(true);status(L"캔버스 변경 이력을 초안에 적용했습니다. 프로젝트 저장본은 ‘화면 저장’ 전까지 바뀌지 않습니다.");
    }
    void editSelectedButtonActions() {
        auto *node=selected();if(!node||node->value("type","")!="button")return;
        const auto nodeID=draft.selectedNode,revision=draft.baseRevision;const auto before=draft.value;Json click=node->value("onClick",Json());int version=draft.uiVersion;env.state=draft.state;
        childModal=true;bool ok=false;try{ok=editButtonActions(env,window,before,nodeID,click,version,[&]{return draft.acceptsButton(before,revision)?std::string():"프로젝트 또는 화면 초안이 바뀌었습니다. 버튼 초안을 보존했습니다. 취소 후 최신 상태를 확인하세요.";});}catch(...){childModal=false;throw;}childModal=false;
        if(ok){const int oldVersion=draft.uiVersion;if(!draft.applyButton(before,revision,nodeID,click,version))throw std::runtime_error("버튼 초안을 적용할 수 없습니다. 프로젝트와 화면 상태를 확인하세요.");if(before!=draft.value||oldVersion!=version){canvasHistory.clear();changed();}}
    }
    bool cancelCanvas(){return canvas&&canvas->cancel();}
    bool canvasFocused()const{return canvas&&GetFocus()==canvas->window();}
    void properties() {
        Json value = {{"name", draft.value.at("name")}, {"role", draft.value.at("role")}, {"modal", draft.value.at("modal")}};
        auto roles = Json::array({option("title", "타이틀"), option("hud", "HUD"), option("pause", "일시 정지"), option("overlay", "오버레이")});
        if (edit(L"화면 이름·역할", Json::array({nameField(), choice("role", "역할", roles), spec("modal", "게임 입력 차단", "boolean")}), value,
                 L"title/pause의 새 화면은 기본적으로 게임 입력을 차단합니다. 역할 변경 시 원하는 모달 값을 명시하세요.")) { draft.value.update(value); changed(); }
    }
    void questData() {
        if(draft.pending()||draft.disconnected||draft.stale||draft.state.value("playing",false)){status(L"최신 저장 상태를 읽고 편집 모드를 확인한 뒤 열어 주세요.");return;}
        if(!abandon(L"화면 초안을 버리고 최신 퀘스트·보상 데이터를 편집할까요?"))return;
        const auto selectedID=draft.value.is_object()?draft.value.value("id",""):std::string();draft.load(latest,selectedID);canvasHistory.clear();observedDraft=draft.value;previewState.invalidate();showPreview();refresh();
        Json data=questDataDraft.is_array()?questDataDraft:model::questData(draft.state);
        if(questDataDraft.is_array()&&questDataDraftRevision!=draft.baseRevision){
            const int choice=MessageBoxW(window,L"저장 실패 뒤 프로젝트가 바뀌었습니다. 보존한 전체 변수 목록을 계속 편집·적용하면 이후 다른 편집에서 추가한 변수를 덮어쓸 수 있습니다.\r\n\r\n예: 보존 초안 계속 편집\r\n아니요: 최신 저장 데이터 다시 읽기\r\n취소: 돌아가기",L"퀘스트 데이터 초안",MB_YESNOCANCEL|MB_ICONWARNING|MB_DEFBUTTON3);
            if(choice==IDNO){questDataDraft=Json();questDataDraftRevision.clear();data=model::questData(draft.state);}else if(choice!=IDYES)return;
        }
        const auto dataRevision=draft.baseRevision;
        auto editVariable=[&](Json value)->bool {
            auto type=choice("type","자료형",Json::array({option("boolean","참/거짓"),option("number","숫자"),option("string","문자열·상태"),option("stringList","문자열 목록")}));
            auto initial=spec("initialJson","초기 JSON 값","string");initial["multiline"]=true;initial["maxLength"]=65536;
            auto states=spec("optionsJson","문자열 상태 선택지 JSON","string");states["multiline"]=true;states["maxLength"]=32768;
            Json fields=Json::array({nameField(),spec("id","변수 ID · 영문/숫자/_/-","string"),type,initial,states});
            auto verify=[](const Json &v){try{(void)Json::parse(v.at("initialJson").get<std::string>());auto options=Json::parse(v.at("optionsJson").get<std::string>());if(!options.is_array())return std::string("상태 선택지는 JSON 문자열 배열이어야 합니다.");return std::string();}catch(...){return std::string("초기값과 상태 선택지는 유효한 JSON이어야 합니다.");}};
            if(!edit(L"퀘스트·보상 변수",fields,value,L"초기값 예: false · 0 · \"미수락\" · []  /  상태 선택지 예: [\"미수락\",\"진행\",\"완료\"]",verify))return false;
            try{value["initial"]=Json::parse(value.at("initialJson").get<std::string>());value["options"]=Json::parse(value.at("optionsJson").get<std::string>());value.erase("initialJson");value.erase("optionsJson");}catch(...){throw std::runtime_error("초기값과 상태 선택지는 유효한 JSON이어야 합니다.");}
            return true;
        };
        for(;;){
            Json actions=Json::array({option("add","새 변수 추가"),option("edit","선택 변수 수정"),option("delete","선택 변수 삭제"),option("starter","기본 퀘스트 데이터 추가"),option("apply","프로젝트에 적용")});
            Json action={{"action","add"}};
            if(!edit(L"퀘스트·보상 데이터",Json::array({choice("action","작업",actions)}),action,
                L"추가·수정·삭제를 초안에 여러 번 반영한 뒤 프로젝트에 적용하세요. 적용할 때 모든 레벨 선언을 함께 검증합니다. 취소하면 초안을 버립니다. 규칙·행동은 기존 편집기에서 연결하며 지원하지 않는 복합 변수는 보존됩니다.")){questDataDraft=Json();questDataDraftRevision.clear();return;}
            const auto kind=action.at("action").get<std::string>();
            if(kind=="apply"){
                if(draft.pending()||draft.disconnected||draft.stale||draft.state.value("playing",false)||draft.baseRevision!=dataRevision){questDataDraft=model::sortedQuestData(data);questDataDraftRevision=dataRevision;status(L"프로젝트가 편집 중 변경되었습니다. 퀘스트 데이터 초안을 보존했습니다. 최신 상태를 확인한 뒤 다시 적용하세요.");return;}
                if(!model::validQuestData(data)){status(L"퀘스트·보상 변수 ID·이름·초기값·자료형을 확인하세요. 초안은 보존했습니다.");continue;}
                questDataDraft=model::sortedQuestData(data);questDataDraftRevision=draft.baseRevision;submit({{"type","gameUIQuestDataSet"},{"questData",questDataDraft}});return;
            }
            if(kind=="starter") {
                const Json recipe=Json::array({Json{{"id","questStatus"},{"name","퀘스트 상태"},{"type","string"},{"initial","미수락"},{"options",Json::array({"미수락","진행","완료","거절"})}},Json{{"id","questLog"},{"name","퀘스트 일지"},{"type","stringList"},{"initial",Json::array()}},Json{{"id","coins"},{"name","코인"},{"type","number"},{"initial",0}}});bool conflict=false;
                for(const auto &item:recipe){for(const auto &old:data)if(old.value("id","")==item.at("id")&&old!=item){conflict=true;break;}if(conflict)break;}
                if(conflict){MessageBoxW(window,L"기본 데이터 ID가 기존 변수와 충돌합니다. 기존 값을 바꾸지 않았습니다.",L"퀘스트·보상 데이터",MB_OK|MB_ICONWARNING);continue;}
                for(const auto &item:recipe){bool found=false;for(const auto &old:data)if(old.value("id","")==item.at("id")){found=true;break;}if(!found)data.push_back(item);}continue;
            }
            if(kind=="add") {
                Json value={{"id","questStatus"},{"name","퀘스트 상태"},{"type","string"},{"initialJson","\"미수락\""},{"optionsJson","[]"}};if(!editVariable(value))continue;
                bool duplicate=false;for(const auto &old:data)if(old.value("id","")==value.at("id")){duplicate=true;break;}
                if(duplicate){MessageBoxW(window,L"같은 ID의 게임 변수가 이미 있습니다. 초안에서 기존 변수를 수정하세요.",L"퀘스트·보상 데이터",MB_OK|MB_ICONWARNING);continue;}
                data.push_back({{"id",value.at("id")},{"name",value.at("name")},{"type",value.at("type")},{"initial",value.at("initial")},{"options",value.at("options")}});continue;
            }
            if(data.empty()){status(L"수정하거나 삭제할 편집 가능한 게임 변수가 없습니다.");continue;}
            Json choices=Json::array();for(const auto &item:data)choices.push_back(option(item.at("id"),item.at("name").get<std::string>()+" · "+item.at("type").get<std::string>()));
            Json selected={{"id",data.front().at("id")}};if(!edit(L"퀘스트·보상 변수 선택",Json::array({choice("id","게임 변수",choices)}),selected))continue;
            const auto id=selected.at("id").get<std::string>();auto found=std::find_if(data.begin(),data.end(),[&](const Json &item){return item.value("id","")==id;});if(found==data.end()){status(L"선택한 게임 변수를 찾을 수 없습니다.");continue;}
            if(kind=="delete") {if(MessageBoxW(window,L"선택 변수를 초안에서 삭제할까요? 규칙·화면이 참조 중이면 프로젝트에 적용할 때 거부됩니다.",L"퀘스트·보상 변수 삭제",MB_YESNO|MB_ICONWARNING|MB_DEFBUTTON2)==IDYES)data.erase(found);continue;}
            Json value={{"id",found->at("id")},{"name",found->at("name")},{"type",found->at("type")},{"initialJson",found->at("initial").dump()},{"optionsJson",found->value("options",Json::array()).dump()}};if(!editVariable(value))continue;
            bool duplicate=false;for(const auto &old:data)if(old.value("id","")==value.at("id")&&old.at("id")!=found->at("id")){duplicate=true;break;}
            if(duplicate){MessageBoxW(window,L"같은 ID의 게임 변수가 이미 있습니다. ID를 고친 뒤 다시 시도하세요.",L"퀘스트·보상 데이터",MB_OK|MB_ICONWARNING);continue;}
            *found={{"id",value.at("id")},{"name",value.at("name")},{"type",value.at("type")},{"initial",value.at("initial")},{"options",value.at("options")}};
        }
    }
    void common() {
        auto *n = selected(); if (!n) return;
        Json value = {{"name", n->at("name")}, {"visible", n->at("visible")}, {"enabled", n->at("enabled")}, {"hitTest", n->at("hitTest")}};
        if (edit(L"요소 이름·표시·입력", Json::array({nameField(), spec("visible", "표시", "boolean"), spec("enabled", "사용", "boolean"), choice("hitTest", "포인터 판정", Json::array({option("none", "장식 · 통과"), option("auto", "영역 판정")}))}), value)) { n->update(value); changed(); }
    }
    void rect() {
        auto *n = selected(); if (!n || n->at("id") == draft.value.at("root")) return;
        Json fields = Json::array(), values = Json::object();
        for (auto key : {"anchor", "pivot", "position", "size"}) for (int axis = 0; axis < 2; ++axis) {
            auto name = std::string(key) + (axis ? "Y" : "X"); double lo = std::string(key) == "position" ? -16384 : 0;
            double hi = std::string(key) == "position" ? 16384 : std::string(key) == "size" ? 8192 : 1;
            fields.push_back(numeric(name.c_str(), name.c_str(), lo, hi)); values[name] = n->at("rect").at(key).at(axis);
        }
        const auto *parent = model::find(draft.value.at("nodes"), n->at("parent")); const bool flow = parent && parent->value("layout", "canvas") != "canvas";
        if (edit(L"위치·크기", fields, values, L"row/column 자식의 anchor·pivot·position은 0이어야 합니다. size는 기준 해상도 단위입니다.", [flow](const Json &v) {
            if (flow) for (auto key : {"anchorX", "anchorY", "pivotX", "pivotY", "positionX", "positionY"}) if (v.at(key) != 0) return std::string("흐름 배치 자식의 anchor·pivot·position은 0이어야 합니다.");
            return std::string();
        })) {
            for (auto key : {"anchor", "pivot", "position", "size"}) n->at("rect")[key] = Json::array({values[std::string(key) + "X"], values[std::string(key) + "Y"]}); changed();
        }
    }
    void style() {
        auto *n = selected(); if (!n) return; const auto type = n->value("type", "");
        Json fields = Json::array(), values = Json::object();
        if (type == "text" || type == "button") {
            auto textField = spec("text", "문구", "string"); textField["multiline"] = true; textField["allowEmpty"] = true; textField["maxLength"] = 1024;
            fields = Json::array({textField, numeric("fontSize", "글자 크기", 8, 96), spec("color", "글자 색 #RRGGBBAA", "string"), choice("align", "정렬", Json::array({"left", "center", "right"})), spec("wrap", "자동 줄바꿈", "boolean")});
            if (type == "button") fields.push_back(spec("background", "배경 #RRGGBBAA", "string"));
        } else if (type == "container") {
            fields = Json::array({choice("layout", "배치", Json::array({"canvas", "row", "column"})), numeric("gap", "요소 간격", 0, 1024), spec("clip", "영역 밖 자르기", "boolean"), spec("background", "배경 #RRGGBBAA", "string")});
            for (auto key : model::paddingKeys) fields.push_back(numeric(key, key, 0, 1024));
        } else if (type == "image") {
            const auto ui = model::library(draft.state); Json options = Json::array(); for (const auto &i : ui.at("images")) options.push_back(option(i.at("id"), i.at("name")));
            fields = Json::array({choice("imageId", "공용 이미지", options), choice("fit", "맞춤", Json::array({"contain", "cover", "stretch"})), spec("tint", "곱할 색 #RRGGBBAA", "string")});
        }
        for (const auto &f : fields) { auto key = f.at("key").get<std::string>(); if (n->contains(key)) values[key] = n->at(key); }
        if (type == "container") values.update(model::paddingFields(*n));
        if (edit(L"종류별 속성", fields, values, L"색은 알파를 포함한 #RRGGBBAA입니다. 배치를 row/column으로 바꾸면 자식 위치는 자동으로 지우지 않습니다.", [](const Json &v) {
            for (auto key : {"color", "background", "tint"}) if (v.contains(key) && !color(v.at(key))) return std::string("색을 #RRGGBBAA 형식으로 입력하세요.");
            if (v.contains("fontSize") && std::floor(v.at("fontSize").get<double>()) != v.at("fontSize").get<double>()) return std::string("글자 크기는 정수여야 합니다.");
            return std::string();
        })) {
            if (type == "container") {
                if (values.at("layout") != "canvas") {
                    bool displaced = false; for (const auto &child : draft.value.at("nodes")) if (child.at("parent") == n->at("id"))
                        for (auto key : {"anchor", "pivot", "position"}) displaced |= !sameZero(child.at("rect").at(key));
                    if (displaced && MessageBoxW(window, L"row/column 배치에 맞게 직계 자식의 위치·앵커·피벗을 0으로 초기화할까요?", L"흐름 배치로 변경", MB_YESNO | MB_ICONQUESTION | MB_DEFBUTTON2) != IDYES) return;
                    if (displaced) for (auto &child : draft.value.at("nodes")) if (child.at("parent") == n->at("id")) for (auto key : {"anchor", "pivot", "position"}) child["rect"][key] = Json::array({0, 0});
                }
                model::applyPadding(*n, values);
                for (auto key : model::paddingKeys) values.erase(key);
            }
            if (values.contains("fontSize")) values["fontSize"] = values["fontSize"].get<int>();
            n->update(values); changed();
        }
    }
    void bindings() {
        auto *n = selected(); if (!n) return;
        Json slots = Json::array({option("visible", "표시"), option("enabled", "사용")});
        if (n->at("type") == "text" || n->at("type") == "button") slots.push_back(option("text", "문구"));
        Json selection = {{"slot", "visible"}, {"action", "set"}};
        if (!edit(L"변수 바인딩 대상", Json::array({choice("slot", "속성", slots), choice("action", "동작", Json::array({option("set", "연결 / 수정"), option("remove", "연결 제거")}))}), selection)) return;
        auto slot = selection.at("slot").get<std::string>();
        if (selection.at("action") == "remove") { if (n->contains("bindings")) { (*n)["bindings"].erase(slot); if ((*n)["bindings"].empty()) n->erase("bindings"); } changed(); return; }
        const auto options = model::bindingOptions(draft.state, draft.value, slot != "text"); Json choices = Json::array();
        for (const auto &v : options) choices.push_back(option(v.at("variable"), v.value("name", v.at("variable").get<std::string>()) + " · " + v.at("variable").get<std::string>() + " · " + v.at("type").get<std::string>()));
        if (choices.empty()) throw std::runtime_error("연결할 공개 변수가 없습니다. 게임 행동에서 변수를 만들고, level 변수는 적용 레벨을 명시하세요.");
        const auto old = n->value("bindings", Json::object()).value(slot, Json::object());
        Json variable = {{"variable", old.value("variable", choices[0].at("value").get<std::string>())}};
        if (!edit(L"공개 변수 선택", Json::array({choice("variable", "변수", choices)}), variable, L"선언의 기본값은 현재 플레이 값과 다릅니다. 모든 적용 레벨에서 같은 타입으로 선언된 변수만 표시합니다.")) return;
        Json definition; for (const auto &v : options) if (v.at("variable") == variable.at("variable")) definition = v;
        if (definition.is_null()) throw std::runtime_error("선택한 변수를 다시 확인하세요.");
        auto type = definition.at("type").get<std::string>(); Json fallbackValue = definition.at("initial");
        if (old.value("type", "") == type && old.value("variable", "") == variable.at("variable")) fallbackValue = old.at("fallback");
        const bool stringList = type == "stringList";
        Json fallback = {{"fallback", stringList ? Json(fallbackValue.dump(2)) : fallbackValue}};
        auto f = spec("fallback", stringList ? "목록 기본값 (JSON 배열)" : "값이 없을 때", stringList ? "string" : type.c_str());
        f["allowEmpty"] = true;
        if (type == "string") f["maxLength"] = 160;
        if (type == "number") f["fullFiniteRange"] = true;
        if (stringList) { f["multiline"] = true; f["maxLength"] = 8192; }
        const auto guidance = stringList
            ? L"문자열 배열 JSON입니다. 예: [\"열쇠를 찾으세요\", \"유적을 확인하세요\"] (최대 8개, 각 120자)."
            : L"변수 값이 없을 때만 사용합니다. 잘못된 타입의 현재 값을 덮어쓰지 않습니다.";
        if (!edit(L"바인딩 기본 표시값", Json::array({f}), fallback, guidance)) return;
        if (stringList) {
            try { fallbackValue = Json::parse(fallback.at("fallback").get<std::string>()); }
            catch (...) { throw std::runtime_error("목록 기본값은 문자열 배열 JSON이어야 합니다."); }
            size_t total = 0;
            const auto scalars = [](const std::string &value) {
                return static_cast<size_t>(std::count_if(value.begin(), value.end(), [](unsigned char c) { return (c & 0xc0) != 0x80; }));
            };
            const bool itemsValid = fallbackValue.is_array() && fallbackValue.size() <= 8 && std::all_of(fallbackValue.begin(), fallbackValue.end(), [&](const Json &v) {
                if (!v.is_string()) return false;
                const auto count = scalars(v.get<std::string>());
                total += count;
                return count <= 120;
            });
            if (!itemsValid || total + (fallbackValue.empty() ? 0 : fallbackValue.size() - 1) > 1024)
                throw std::runtime_error("목록 기본값은 UTF-8 문자열 8개까지, 항목당 120자까지입니다.");
            if (draft.uiVersion < 3) {
                if (MessageBoxW(window, L"문자열 목록 바인딩을 저장하려면 UI 형식 3으로 올려야 합니다. 이 화면에 버튼 동작이 있으면 함께 보존됩니다. 승격할까요?", L"UI 형식 3", MB_YESNO | MB_ICONQUESTION | MB_DEFBUTTON2) != IDYES) return;
                draft.uiVersion = 3;
            }
        } else fallbackValue = fallback.at("fallback");
        (*n)["bindings"][slot] = {{"variable", variable.at("variable")}, {"type", type}, {"fallback", fallbackValue}}; changed();
    }
    void imageCommand(int id) {
        const auto ui = model::library(draft.state); const auto *image = model::find(ui.at("images"), imageID);
        if (id != ImportImage && !image) return;
        if (id == DeleteImage) {
            if (draft.value.is_object()) for (const auto &n : draft.value.at("nodes")) if (n.value("imageId", "") == imageID) throw std::runtime_error("현재 초안에서 이 이미지를 사용합니다. 요소의 이미지를 바꾼 뒤 삭제하세요.");
            if (MessageBoxW(window, L"선택한 공용 이미지를 삭제할까요? 저장된 화면에서 사용 중이면 호스트가 삭제를 거절합니다.", L"공용 이미지 삭제", MB_YESNO | MB_DEFBUTTON2 | MB_ICONWARNING) == IDYES) submit({{"type", "gameUIImageDelete"}, {"imageId", imageID}});
            return;
        }
        if (id == RenameImage) {
            Json value = {{"name", image->at("name")}}; if (edit(L"공용 이미지 이름", Json::array({nameField()}), value, L"프로젝트의 모든 UI 화면에서 공유하는 이름입니다.")) submit({{"type", "gameUIImageRename"}, {"imageId", imageID}, {"name", value.at("name")}}); return;
        }
        ComPtr<IFileOpenDialog> dialog; if (FAILED(CoCreateInstance(CLSID_FileOpenDialog, nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(dialog.GetAddressOf())))) throw std::runtime_error("PNG 파일 선택기를 열지 못했습니다.");
        COMDLG_FILTERSPEC filters[] = {{L"PNG 이미지", L"*.png"}}; dialog->SetFileTypes(1, filters); dialog->SetOptions(FOS_FORCEFILESYSTEM | FOS_FILEMUSTEXIST | FOS_PATHMUSTEXIST | FOS_NOCHANGEDIR);
        dialog->SetTitle(id == ImportImage ? L"공용 UI PNG 가져오기 · 원본 합계 4 MiB" : L"공용 UI PNG 교체");
        childModal = true; auto shown = dialog->Show(window); childModal = false;
        if (shown == HRESULT_FROM_WIN32(ERROR_CANCELLED)) return;
        if (FAILED(shown)) throw std::runtime_error("PNG 파일 선택에 실패했습니다.");
        ComPtr<IShellItem> item; PWSTR raw = nullptr;
        if (FAILED(dialog->GetResult(&item)) || FAILED(item->GetDisplayName(SIGDN_FILESYSPATH, &raw))) throw std::runtime_error("PNG 파일의 경로를 읽지 못했습니다.");
        std::wstring path(raw); CoTaskMemFree(raw); Json request = {{"type", id == ImportImage ? "gameUIImageImport" : "gameUIImageReplace"}, {"path", narrowStrict(path)}};
        if (id == ReplaceImage) request["imageId"] = imageID;
        else {
            auto filename = path.substr(path.find_last_of(L"/\\") + 1); auto dot = filename.find_last_of(L'.'); if (dot != std::wstring::npos) filename.resize(dot);
            Json name = {{"name", narrow(filename)}};
            if (!edit(L"공용 이미지 가져오기", Json::array({nameField()}), name, L"PNG 원본 합계 4 MiB, RGBA 합계 32 MiB까지 지원합니다. 선택한 파일은 프로젝트 안에 복사됩니다.")) return;
            request["name"] = name.at("name");
        }
        submit(std::move(request));
    }
    void showPreview() {
        if(canvas&&previewState.status!=model::Preview::Status::Valid)canvas->invalidate();
        std::wstring text;
        switch (previewState.status) {
        case model::Preview::Status::Unchecked:
            text = L"현재 초안은 미리보기를 다시 실행해야 합니다. 이전 결과는 표시하지 않습니다."; break;
        case model::Preview::Status::Pending:
            text = L"분리된 엔진 작업에서 초안 배치를 검사하는 중…"; break;
        case model::Preview::Status::Error:
            text = L"초안 배치 오류 · " + wide(previewState.error) + L"\r\n초안은 보존했습니다."; break;
        case model::Preview::Status::Valid:
            text = L"초안 배치 검사 통과 · " + std::to_wstring(previewState.projection.at("nodes").size()) + L"개 요소\r\n" +
                std::to_wstring(previewState.width) + L" × " + std::to_wstring(previewState.height) + L" · 변수는 fallback 표시값 사용"; break;
        }
        text += L"\r\n드래그 중 안내선만 이동하며 놓을 때 초안에 반영합니다. 게임 UI 실행·내보내기는 아직 미지원입니다.";
        SetWindowTextW(previewLabel, text.c_str());
    }
    void preview() {
        if (!draft.editable() || !draft.value.is_object()) return;
        auto issue=actions::validateScreen(draft.value,draft.state);if(!issue.empty()){previewState.invalidate();previewState.status=model::Preview::Status::Error;previewState.error=issue;showPreview();return;}
        env.send(previewState.begin(draft.value, draft.baseRevision, requestID("preview"), requestID("draft"), previewWidth, previewHeight,draft.uiVersion));
        showPreview();
    }
    void receive(const Json &m) {
        // Packet-format errors use correlated notice packets, while worker
        // errors use gameUIPreview. Both terminate this matching preview.
        if (previewState.receive(m)) {
            showPreview();
            if(canvas&&previewState.status==model::Preview::Status::Valid)
                canvas->submit(draft.value,previewState.projection,model::library(draft.state).at("images"),canvasBackend);
            return;
        }
        const auto type = m.value("type", "");
        if (type == "gameUIPreview") return;
        const bool ownQuestDataSave=draft.pending()&&draft.pendingRequest.value("type","")=="gameUIQuestDataSet";
        const bool ownScreenSave=draft.pending()&&draft.pendingRequest.value("type","")=="gameUIScreenSet";
        const auto before=draft.value;
        const bool accepted = draft.receive(m);
        if(type=="state") { canvasBackend=m.value("backend",canvasBackend);if(canvas)canvas->backend(canvasBackend); }
        if (accepted) {
            if(ownQuestDataSave){questDataDraft=Json();questDataDraftRevision.clear();}
            if(!ownScreenSave||before!=draft.value)canvasHistory.clear();
            observedDraft=draft.value;
            status(L"프로젝트 저장을 확인했습니다."); previewState.invalidate(); showPreview(); SetTimer(window, 1, 250, nullptr);
        } else if (draft.stale || draft.disconnected || draft.state.value("playing", false)) {
            previewState.invalidate(); showPreview();
        }
        if (type == "state" || type == "notice" || type == "connectionError" || type == "closed") refresh();
    }
    void command(int id, int notification) {
        if (refreshing) return;
        // Keep active gesture state until the common history boundary consumes
        // it, including direct WM_COMMAND/accessibility activation.
        if((id==CanvasUndo||id==CanvasRedo)&&notification==BN_CLICKED){canvasUndo(id==CanvasRedo);return;}
        if(id==Apply&&canvas&&canvas->active()){status(L"드래그를 놓거나 Esc로 취소한 뒤 화면을 저장하세요.");return;}
        if(canvas)canvas->cancel();
        if(id==CanvasHelp){MessageBoxW(window,
            L"표시된 요소를 클릭해 선택합니다. ‘사용’·게임 포인터 판정 설정은 편집기 선택에 영향을 주지 않습니다. 숨겨지거나 잘린 부분은 선택되지 않습니다.\r\n\r\n"
            L"Canvas 부모: 몸체를 끌어 이동하고 8개 핸들로 크기를 조절합니다. row/column 부모: 몸체 드래그로 같은 부모 안에서 순서를 바꾸고 오른쪽·아래·오른쪽 아래 핸들로 크기만 바꿉니다. 루트는 선택만 가능하며 ‘기준 크기’에서 바꿉니다.\r\n\r\n"
            L"3 DIP보다 멀리 끌면 안내선만 바뀝니다. 놓으면 한 번 초안에 적용한 뒤 새 미리보기를 준비합니다. 위치 ±16384·크기 0~8192를 넘으면 변경하지 않습니다. Esc·포커스 상실·창 크기 변경은 드래그를 취소합니다.\r\n\r\n"
            L"캔버스에 포커스가 있을 때 Ctrl+Z / Ctrl+Shift+Z 또는 버튼으로 초안 변경을 취소·다시 실행합니다. 드래그 중 첫 취소·다시 실행 요청은 드래그만 취소합니다. 이력은 최대 32회·8 MiB이며 일반 속성·계층 변경, 다른 화면, 다시 불러오기, 이미지·기준 크기 저장 시 초기화됩니다.\r\n\r\n"
            L"자기 화면 저장 후에도 같은 내용의 캔버스 이력과 선택을 유지합니다. 취소 결과도 미저장 초안이며 ‘화면 저장’ 전까지 프로젝트 저장본은 바뀌지 않습니다. 게임 UI 실행·내보내기는 아직 지원하지 않습니다.",L"캔버스 초안 편집",MB_OK|MB_ICONINFORMATION);return;}
        if (id == Reload) {
            if (draft.pending() || draft.disconnected || !abandon(L"저장하지 않은 초안을 버리고 최신 프로젝트 상태를 불러올까요?")) return;
            const auto selectedID = draft.value.is_object() ? draft.value.value("id", "") : ""; draft.load(latest, selectedID); canvasHistory.clear(); changed(); status(L"최신 저장 상태를 불러왔습니다."); return;
        }
        if (!draft.editable()) return;
        if (id == Screens && notification == LBN_SELCHANGE) {
            auto index = SendMessageW(screenList, LB_GETCURSEL, 0, 0); if (index < 0 || size_t(index) >= screenIDs.size()) return;
            const auto selectedID = screenIDs[index]; if (draft.value.is_object() && selectedID == draft.value.at("id")) return;
            if (!abandon(L"저장하지 않은 화면 초안을 버리고 다른 화면을 열까요?")) { refresh(); return; }
            draft.load(draft.state, selectedID); changed(); status(L"화면을 열었습니다."); return;
        }
        if (id == Nodes && notification == LBN_SELCHANGE) { auto i = SendMessageW(nodeList, LB_GETCURSEL, 0, 0); if (i >= 0 && size_t(i) < nodeIDs.size()) draft.selectedNode = nodeIDs[i]; refresh(); return; }
        if (id == Images && notification == LBN_SELCHANGE) { auto i = SendMessageW(imageList, LB_GETCURSEL, 0, 0); if (i >= 0 && size_t(i) < imageIDs.size()) imageID = imageIDs[i]; refresh(); return; }
        if (notification != BN_CLICKED) return;
        if(id==DialogueFlow){const auto ui=model::library(draft.state);if(ui.at("screens").empty()){status(L"표시할 저장된 Game UI 화면이 없습니다.");return;}if(!abandon(L"저장하지 않은 화면 초안을 버리고 저장된 대화 흐름을 볼까요?"))return;const auto requested=draft.value.is_object()?draft.value.value("id",""):std::string();const auto &savedScreens=ui.at("screens");const auto found=std::find_if(savedScreens.begin(),savedScreens.end(),[&](const Json &screen){return screen.value("id","")==requested;});const auto current=found==savedScreens.end()?savedScreens.front().value("id",""):requested;const auto state=draft.state;draft.load(state,current);canvasHistory.clear();observedDraft=draft.value;previewState.invalidate();showPreview();refresh();status(L"저장된 화면을 기준으로 대화 흐름을 엽니다.");const auto overviewRevision=draft.baseRevision;DialogueFlowOverview overview(env,window,ui,current);childModal=true;bool ok=false;try{ok=overview.run();}catch(...){childModal=false;throw;}childModal=false;if(ok&&(!draft.editable()||draft.baseRevision!=overviewRevision)){status(L"프로젝트가 흐름 지도를 여는 동안 변경되어 경로를 편집하지 않았습니다. 최신 상태를 불러오세요.");return;}if(ok&&!overview.resultButtonID.empty()){draft.load(state,overview.resultRouteScreenID);if(!model::find(draft.value.at("nodes"),overview.resultButtonID)){status(L"선택한 버튼이 저장 화면에서 변경되어 경로 편집을 열 수 없습니다.");return;}draft.selectedNode=overview.resultButtonID;changed();status(L"대화 흐름에서 선택한 경로의 버튼 편집기를 열었습니다. 적용한 변경은 ‘화면 저장’ 전까지 초안에만 남습니다.");editSelectedButtonActions();}else if(ok&&overview.result!=current){draft.load(state,overview.result);changed();status(L"대화 흐름에서 선택한 저장 화면을 열었습니다. 버튼 클릭 동작에서 경로를 편집할 수 있습니다.");}return;}
        if (id == NewDialogueScreen) {
            if (model::library(draft.state).at("screens").size() >= 16) throw std::runtime_error("UI 화면은 프로젝트당 16개까지입니다.");
            if (!abandon(L"현재 미저장 초안 대신 대화 화면 템플릿을 만들까요?")) return;
            submit({{"type", "gameUIDialogueCreate"}}); return;
        }
        if(id==QuestData){questData();return;}
        if (id == NewScreen || id == CopyScreen) {
            if (model::library(draft.state).at("screens").size() >= 16) throw std::runtime_error("UI 화면은 프로젝트당 16개까지입니다.");
            if (!abandon(L"현재 미저장 초안 대신 새 화면을 만들까요? 복제는 현재 초안의 내용을 복사합니다.")) return;
            if (id == NewScreen) {
                Json initial = {{"role", "title"}};
                if (!edit(L"새 UI 화면", Json::array({choice("role", "역할", Json::array({option("title", "타이틀"), option("hud", "HUD"), option("pause", "일시 정지"), option("overlay", "오버레이")}))}), initial,
                          L"역할에 맞는 이름으로 시작합니다. 타이틀과 일시 정지 화면은 기본적으로 모달입니다. 생성 후 이름·역할에서 변경할 수 있습니다.")) return;
                draft.beginScreen(false); draft.value["name"] = model::roleName(initial.at("role")); draft.value["role"] = initial.at("role");
                draft.value["modal"] = initial.at("role") == "title" || initial.at("role") == "pause";
            } else draft.beginScreen(true);
            changed(); return;
        }
        if (id == Apply && draft.value.is_object()) { submit({{"type", "gameUIScreenSet"}, {"mode", draft.create ? "create" : "replace"}, {"screen", draft.value}}); return; }
        if (id == DeleteScreen && draft.value.is_object() && !draft.create) {
            if (MessageBoxW(window, L"이 화면과 모든 요소를 삭제할까요? 미저장 초안도 버립니다. 실행 취소는 저장된 원본만 복원합니다.", L"UI 화면 삭제", MB_YESNO | MB_DEFBUTTON2 | MB_ICONWARNING) == IDYES) submit({{"type", "gameUIScreenDelete"}, {"screenId", draft.value.at("id")}}); return;
        }
        if (id == ScreenProperties) { properties(); return; }
        if (id == ScreenLevels) { env.state = draft.state; LevelPicker picker(env, window, draft.value.at("levels")); childModal = true; bool ok = picker.run(); childModal = false; if (ok) { draft.value["levels"] = picker.result; changed(); } return; }
        if (id == Reference) {
            if (draft.dirty()) throw std::runtime_error("화면 초안을 먼저 저장하세요. 기준 크기는 모든 저장 화면의 루트 크기를 함께 변경합니다.");
            const auto ui = model::library(draft.state); Json value = {{"width", ui.at("referenceSize")[0]}, {"height", ui.at("referenceSize")[1]}};
            if (edit(L"프로젝트 UI 기준 크기", Json::array({numeric("width", "너비", 1, 4096), numeric("height", "높이", 1, 4096)}), value, L"모든 루트 크기를 함께 변경합니다. 자식 위치와 크기를 자동 비례 확대하지 않습니다.", [](const Json &v) { for (auto key : {"width", "height"}) if (std::floor(v.at(key).get<double>()) != v.at(key).get<double>()) return std::string("기준 크기는 정수여야 합니다."); return std::string(); }))
                submit({{"type", draft.state.contains("gameUI") && draft.state.at("gameUI").is_object() ? "gameUIReferenceSet" : "gameUIInitialize"}, {"referenceSize", {value["width"].get<int>(), value["height"].get<int>()}}}); return;
        }
        if (id >= AddText && id <= AddContainer) {
            if (!draft.value.is_object()) return;
            const char *types[] = {"text", "image", "button", "container"}; auto parent = draft.value.at("root").get<std::string>();
            if (auto *n = selected()) parent = n->at("type") == "container" ? n->at("id").get<std::string>() : n->at("parent").get<std::string>();
            draft.selectedNode = model::addNode(draft.value, types[id - AddText], parent, imageID); changed(); return;
        }
        if (id == RemoveNode && selected()) { const auto count = model::subtree(draft.value, draft.selectedNode).size(); if (MessageBoxW(window, (L"선택한 요소와 자손 " + std::to_wstring(count) + L"개를 초안에서 삭제할까요?").c_str(), L"UI 요소 삭제", MB_YESNO | MB_DEFBUTTON2 | MB_ICONWARNING) == IDYES) { model::eraseNode(draft.value, draft.selectedNode); draft.selectedNode = draft.value.at("root"); changed(); } return; }
        if (id == UpNode || id == DownNode) { model::reorder(draft.value, draft.selectedNode, id == UpNode ? -1 : 1); changed(); return; }
        if (id == ParentNode && selected()) {
            const auto descendants = model::subtree(draft.value, draft.selectedNode); Json options = Json::array();
            for (const auto &n : draft.value.at("nodes")) if (n.at("type") == "container" && !descendants.count(n.at("id"))) options.push_back(option(n.at("id"), n.at("name")));
            Json value = {{"parent", selected()->at("parent")}, {"resetFlow", false}};
            if (edit(L"부모 Container 변경", Json::array({choice("parent", "부모", options), spec("resetFlow", "흐름 부모에 맞춰 위치 초기화", "boolean")}), value, L"row/column으로 옮길 때만 직계 요소의 위치·앵커·피벗을 0으로 초기화합니다. 자손과 바인딩은 유지합니다.")) { model::reparent(draft.value, draft.selectedNode, value.at("parent"), value.at("resetFlow")); changed(); } return;
        }
        if (id == NodeCommon) { common(); return; } if (id == NodeRect) { rect(); return; } if (id == NodeStyle) { style(); return; } if (id == NodeBindings) { bindings(); return; }
        if(id==NodeActions&&selected()&&selected()->value("type","")=="button"){editSelectedButtonActions();return;}
        if (id >= ImportImage && id <= DeleteImage) { imageCommand(id); return; }
        if (id == Preview) { preview(); return; }
        if (id == PreviewSize) { Json value = {{"width", previewWidth}, {"height", previewHeight}}; if (edit(L"미리보기 크기", Json::array({numeric("width", "너비", 1, 16384), numeric("height", "높이", 1, 16384)}), value, L"논리 해상도의 비율을 유지해 창에 맞춥니다. 이미지·글자 텍스처는 패딩 포함 총 32 MiB, 준비 메모리는 128 MiB, 최종 글자 크기는 4096픽셀까지 지원합니다.\r\nPNG 색 프로파일 보정은 적용하지 않습니다. 한도를 넘으면 오류를 표시하고 초안을 보존합니다. 게임 UI 실행·내보내기는 후속 기능입니다.", [](const Json &v) { for (auto key : {"width", "height"}) if (std::floor(v.at(key).get<double>()) != v.at(key).get<double>()) return std::string("크기는 정수여야 합니다."); return std::string(); }, 64)) { previewWidth = value["width"].get<int>(); previewHeight = value["height"].get<int>(); preview(); } return; }
    }
    static LRESULT CALLBACK proc(HWND w, UINT msg, WPARAM wp, LPARAM lp) {
        auto self = reinterpret_cast<Designer *>(GetWindowLongPtrW(w, GWLP_USERDATA));
        if (msg == WM_NCCREATE) { self = static_cast<Designer *>(reinterpret_cast<CREATESTRUCTW *>(lp)->lpCreateParams); self->window = w; SetWindowLongPtrW(w, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(self)); }
        if (!self) return DefWindowProcW(w, msg, wp, lp);
        switch (msg) {
        case WM_GETMINMAXINFO: { auto m = reinterpret_cast<MINMAXINFO *>(lp); m->ptMinTrackSize = {self->px(1000), self->px(700)}; return 0; }
        case WM_SIZE: self->layout(); return 0;
        case WM_DPICHANGED: { self->cancelCanvas();self->env.dpi = HIWORD(wp);if(self->canvas)self->canvas->handleScale(double(self->env.dpi)/96);auto r = reinterpret_cast<RECT *>(lp); SetWindowPos(w, nullptr, r->left, r->top, r->right - r->left, r->bottom - r->top, SWP_NOZORDER | SWP_NOACTIVATE); self->layout(); return 0; }
        case WM_ACTIVATE:if(LOWORD(wp)==WA_INACTIVE)self->cancelCanvas();break;
        case WM_CANCELMODE:self->cancelCanvas();break;
        case WM_COMMAND: try { self->command(LOWORD(wp), HIWORD(wp)); } catch (const std::exception &e) { self->status(wide(e.what())); } return 0;
        case WM_TIMER: if (wp == 1) { KillTimer(w, 1); try { self->preview(); } catch (const std::exception &e) { self->status(wide(e.what())); } } return 0;
        case WM_CLOSE: self->close(); return 0;
        case WM_DESTROY: KillTimer(w, 1); self->window = nullptr; SetWindowLongPtrW(w, GWLP_USERDATA, 0); return 0;
        case WM_CTLCOLORSTATIC: case WM_CTLCOLOREDIT: case WM_CTLCOLORLISTBOX: case WM_CTLCOLORBTN: return chrome::colorControl(reinterpret_cast<HDC>(wp), reinterpret_cast<HWND>(lp), msg);
        case WM_DRAWITEM: if (chrome::drawButton(*reinterpret_cast<DRAWITEMSTRUCT *>(lp))) return TRUE; break;
        case WM_ERASEBKGND: { RECT r; GetClientRect(w, &r); chrome::fill(reinterpret_cast<HDC>(wp), r, chrome::panel); return 1; }
        }
        return DefWindowProcW(w, msg, wp, lp);
    }
};
std::unique_ptr<Designer> designer;
} // namespace
void open(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Json &state, behaviorui::Send send) {
    if (designer && designer->window) { ShowWindow(designer->window, SW_RESTORE); SetForegroundWindow(designer->window); return; }
    if (!state.value("gameUISupport", Json::object()).value("screenEditing", false)) throw std::runtime_error("이 호스트는 게임 UI 제작 명령을 지원하지 않습니다. 일치하는 개발 앱이 필요합니다.");
    if (state.value("playing", false)) throw std::runtime_error("플레이를 중지한 뒤 UI 디자이너를 여세요.");
    latest = state; designer.reset(); designer = std::make_unique<Designer>(owner, instance, font, dpi, state, std::move(send));
}
void packet(const Json &message) {
    if (message.value("type", "") == "state") latest = message;
    if (designer && designer->window) designer->receive(message);
}
bool translate(MSG &message) {
    if (!designer || !designer->window || (message.hwnd != designer->window && !IsChild(designer->window, message.hwnd))) return false;
    if (message.message == WM_KEYDOWN && message.wParam == VK_ESCAPE) { if(!(message.lParam&(LPARAM(1)<<30))&&!designer->cancelCanvas())SendMessageW(designer->window, WM_CLOSE, 0, 0); return true; }
    if (message.message == WM_KEYDOWN && message.wParam == 'Z' && (GetKeyState(VK_CONTROL) & 0x8000) && designer->canvasFocused()) { SendMessageW(designer->window,WM_COMMAND,(GetKeyState(VK_SHIFT)&0x8000)?CanvasRedo:CanvasUndo,0);return true; }
    if (message.message == WM_KEYDOWN && message.wParam == 'S' && (GetKeyState(VK_CONTROL) & 0x8000)) { SendMessageW(designer->window, WM_COMMAND, Apply, 0); return true; }
    if (!IsDialogMessageW(designer->window, &message)) { TranslateMessage(&message); DispatchMessageW(&message); }
    return true;
}
bool confirmClose() { return !designer || !designer->window || designer->canClose(); }
void shutdown() { designer.reset(); latest = Json::object(); }
} // namespace gameui
