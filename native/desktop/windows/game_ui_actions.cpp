#include "game_ui_actions.hpp"
#include "game_ui_action_model.hpp"
#include "behavior_actions.hpp"
namespace gameui {
namespace {
using namespace behaviorui::forms;
class ButtonActions final:public Modal {
    actions::Contexts contexts;
    Json list=Json::array(),original;
    std::unique_ptr<behaviorui::ActionTree> tree;
    HWND mode{},intent{},target{},promotion{};
    int beforeVersion,shownRequired=0;
    std::function<std::string()> current;
    void refresh(){
        const auto kind=SendMessageW(mode,CB_GETCURSEL,0,0);
        ShowWindow(intent,kind==1?SW_SHOW:SW_HIDE);ShowWindow(target,kind==3?SW_SHOW:SW_HIDE);ShowWindow(tree->handle(),kind==2?SW_SHOW:SW_HIDE);
        for(int id=30;id<35;++id)ShowWindow(GetDlgItem(window,id),kind==2?SW_SHOW:SW_HIDE);
        const int required=kind==3?4:2;ShowWindow(promotion,beforeVersion<required&&kind!=0?SW_SHOW:SW_HIDE);
        SetWindowTextW(promotion,kind==3?L"UI 형식 4로 승격하여 대화 페이지 이동을 저장합니다":L"UI 형식 2 이상으로 승격하여 버튼 동작을 저장합니다");
        if(beforeVersion>=required)SendMessageW(promotion,BM_SETCHECK,BST_CHECKED,0);
        else if(required>shownRequired)SendMessageW(promotion,BM_SETCHECK,BST_UNCHECKED,0);
        shownRequired=required;
    }
public:
    Json result;int version;
    ButtonActions(Environment &e,HWND owner,const Json &screen,Json click,int v,std::function<std::string()> check):Modal(e),contexts(actions::contexts(e.state,screen)),original(std::move(click)),beforeVersion(v),current(std::move(check)),version(v){
        env.catalog=contexts.choices.catalog;env.objects=contexts.choices.objects;env.preserveUnchanged=true;
        if(original.is_object()&&original.value("kind","")=="actions")list=original.at("actions");
        create(owner,L"버튼 클릭 동작",840,720);
        label(L"현재 화면의 모든 적용 레벨에서 사용할 수 있는 공개 참조를 선택합니다. 비운 적용 레벨은 전체 레벨이며 game 변수와 공용 함수만 참조할 수 있습니다.",16,16,794,50);
        mode=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,10,16,76,310,180);
        for(auto text:{L"무동작",L"게임 흐름",L"행동 목록",L"대화 페이지 이동"})SendMessageW(mode,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(text));
        const auto kind=original.is_object()?original.value("kind",""):"";SendMessageW(mode,CB_SETCURSEL,kind=="intent"?1:kind=="actions"?2:kind=="screen"?3:0,0);
        intent=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,11,344,76,466,200);int chosen=0;
        for(size_t i=0;i<actions::intents().size();++i){const auto &[id,name]=actions::intents()[i];auto text=wide(name);SendMessageW(intent,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(text.c_str()));if(original.is_object()&&original.value("intent","")==id)chosen=int(i);}
        SendMessageW(intent,CB_SETCURSEL,chosen,0);
        target=control(L"COMBOBOX",L"",WS_TABSTOP|CBS_DROPDOWNLIST,13,344,76,466,220);int selected=-1;
        for(size_t i=0;i<contexts.screenTargets.size();++i){const auto &item=contexts.screenTargets[i];auto label=wide(item.value("name",item.value("id",""))+" ("+item.value("id","")+")");SendMessageW(target,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));if(original.is_object()&&original.value("screenId","")==item.value("id",""))selected=int(i);}
        if(!contexts.screenTargets.empty())SendMessageW(target,CB_SETCURSEL,selected,0);
        tree=std::make_unique<behaviorui::ActionTree>(*this,list,contexts.choices,20,16,120,794,337);
        button(L"추가…",30,16,470,130);button(L"편집…",31,156,470,130);button(L"삭제",32,296,470,130);button(L"위로",33,436,470,130);button(L"아래로",34,576,470,130);
        promotion=control(L"BUTTON",L"UI 형식 2 이상으로 승격하여 버튼 동작을 저장합니다",BS_AUTOCHECKBOX|WS_TABSTOP,12,16,518,794,30);if(beforeVersion>=2)SendMessageW(promotion,BM_SETCHECK,BST_CHECKED,0);
        feedback=label(L"최상위 행동 1~16개 · 갈래 포함 128개 · 깊이 8단계. 무동작은 기본 UI1을 유지합니다. 적용은 화면 초안만 바꾸며 ‘화면 저장’이 필요합니다. 게임 UI 실행·내보내기는 아직 제한됩니다.",16,560,794,62);
        button(L"취소",2,580,644,100);button(L"초안에 적용",1,690,644,120);refresh();
    }
    void command(int id,int notice)override{
        if(id==2){close();return;}if(id==10&&notice==CBN_SELCHANGE){refresh();return;}
        if(id>=30&&id<35){tree->command(id-30);return;}
        if(id!=1)return;const auto issue=current?current():std::string();if(!issue.empty())throw std::runtime_error(issue);const auto kind=SendMessageW(mode,CB_GETCURSEL,0,0);Json value;
        if(kind==1){auto index=SendMessageW(intent,CB_GETCURSEL,0,0);if(index<0||size_t(index)>=actions::intents().size())throw std::runtime_error("게임 흐름 동작을 선택하세요.");value={{"kind","intent"},{"intent",actions::intents()[size_t(index)].first}};}
        else if(kind==3){auto index=SendMessageW(target,CB_GETCURSEL,0,0);if(index<0||size_t(index)>=contexts.screenTargets.size())throw std::runtime_error("적용 레벨에서 사용할 수 있는 모달 대화 페이지를 선택하세요.");value={{"kind","screen"},{"screenId",contexts.screenTargets[size_t(index)].at("id")}};}
        else if(kind==2)value={{"kind","actions"},{"actions",list}};
        else if(kind!=0)throw std::runtime_error("버튼 동작 종류를 선택하세요.");
        auto validation=actions::validate(value,contexts);if(!validation.empty())throw std::runtime_error(validation);
        const int required=kind==3?4:2;if(!value.is_null()&&beforeVersion<required&&SendMessageW(promotion,BM_GETCHECK,0,0)!=BST_CHECKED)throw std::runtime_error(required==4?"대화 페이지 이동을 저장하려면 UI 형식 4 승격을 명시적으로 선택하세요.":"버튼 동작을 추가하려면 UI 형식 2 승격을 명시적으로 선택하세요.");
        version=value.is_null()?beforeVersion:std::max(beforeVersion,required);result=std::move(value);accepted=true;close();
    }
};
}
bool editButtonActions(behaviorui::forms::Environment &environment,HWND owner,const Json &screen,Json &click,int &version,std::function<std::string()> current){
    auto env=environment;ButtonActions form(env,owner,screen,click,version,std::move(current));if(!form.run())return false;click=std::move(form.result);version=form.version;return true;
}
}
