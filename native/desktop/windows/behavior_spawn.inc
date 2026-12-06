// Included in the production action editor; no script/JSON authoring path.
class Spawn : public Modal {
    values::Context context;Json draft;HWND prefabs,items;
    std::vector<std::string> prefabIDs;
    std::vector<std::pair<std::string,std::string>> rows;
    const Json *definition(){return forms::find(context.prefabs,draft.value("prefabId",""));}
    const Json *input(const std::string &kind,const std::string &key){auto p=definition();return p?forms::find(p->at("inputs").at(kind),key):nullptr;}
    void refresh() {
        rows.clear();SendMessageW(items,LB_RESETCONTENT,0,0);auto p=definition();
        auto row=[&](const std::string &group,const std::string &key,const std::wstring &label){rows.push_back({group,key});SendMessageW(items,LB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));};
        for(const auto *kind:{"actors","variables","signals","portals"}) {
            const auto &bindings=draft.at("bindings").at(kind);
            if(p)for(const auto &d:p->at("inputs").at(kind)){auto key=d.at("id").get<std::string>();auto label=wide(d.at("name"))+L" · "+wide(kind)+L" · ";
                if(!bindings.contains(key))label+=L"연결 필요";
                else if(std::string(kind)=="portals"){const auto &v=bindings.at(key);label+=v.is_object()?wide(v.value("levelId","확인 필요")):L"확인 필요";}
                else label+=values::summary(bindings.at(key),context);
                row(kind,key,label);
            }
            for(auto it=bindings.begin();it!=bindings.end();++it)if(!input(kind,it.key()))row(kind,it.key(),L"찾을 수 없는 입력 · "+wide(kind)+L" / "+wide(it.key())+L" · 직접 제거 필요");
        }
        row("root","parent",L"부모 · "+(draft.contains("parent")?values::summary(draft.at("parent"),context):L"기본값: 없음"));
        row("root","active",L"활성 · "+(draft.contains("active")?values::summary(draft.at("active"),context):L"기본값: 켜짐"));
        for(const auto *key:{"position","rotation","scale","scale3"}) {
            bool set=draft.contains("transform")&&draft.at("transform").contains(key);
            row("transform",key,wide(key)+L" · "+(set?display(draft.at("transform").at(key)):L"기본 변환 사용"));
        }
        row("root","result",L"생성 결과 · "+(draft.contains("result")?wide(draft.at("result")):L"버리기"));
        if(!rows.empty())SendMessageW(items,LB_SETCURSEL,0,0);
        auto issue=values::validateSpawn(draft,context);error(wide(issue));
    }
    void editBinding(const std::string &kind,const std::string &key) {
        auto d=input(kind,key);if(!d)throw std::runtime_error("없는 입력의 연결은 확인 후 연결 제거를 선택하세요.");
        auto &bindings=draft["bindings"][kind];Json old=bindings.contains(key)?Json{{"value",bindings.at(key)}}:Json::object();
        if(kind=="actors") {
            auto f=valueField("actor");f["strictActor"]=true;f["nullable"]=d->value("requires",Json::array()).empty();f["requires"]=d->value("requires",Json::array());f["default"]=nullptr;
            Properties form(env,window,wide(d->at("name")),Json::array({f}),old,L"필요 기능: "+display(d->value("requires",Json::array()))+L"\r\n액터 값은 생성할 때 읽습니다. 조건 없는 입력은 없음·삭제된 참조도 보관할 수 있습니다.",L"연결",&context);
            if(form.run())bindings[key]=form.result.at("value");
        } else if(kind=="variables") {
            auto f=spec("value","지속 변수","enum");f["options"]=Json::array();
            for(const auto &v:context.variables)if(variableRef(v).rfind("local:",0)!=0&&v.at("type")==d->at("type")&&v.value("options",Json::array())==d->value("options",Json::array()))f["options"].push_back(option(variableRef(v),v.at("name")));
            Properties form(env,window,wide(d->at("name")),Json::array({f}),old,L"같은 타입과 문자열 선택지를 가진 지속 변수만 연결합니다. 함수 지역값은 연결할 수 없습니다.");if(form.run())bindings[key]=form.result.at("value");
        } else if(kind=="signals") {
            auto f=spec("value","신호 연결","enum");f["options"]=Json::array();
            for(const auto &s:context.signals)if(s.at("type")==d->at("type"))f["options"].push_back(option(s.at("name"),s.at("name")));
            const bool none=d->at("type")=="none";
            if(none&&!context.uiAction)f["options"].push_back(option("","데이터 없는 신호 · 이름 지정"));
            auto choice=old;if(none&&(!old.contains("value")||!forms::find(context.signals,old.at("value"),"name")))choice["value"]="";
            Properties form(env,window,wide(d->at("name")),Json::array({f}),choice,L"선언한 신호의 자료형을 맞춥니다. 데이터 없는 신호는 같은 이름을 연결해 공유할 수 있습니다.");if(!form.run())return;
            auto value=form.result.at("value");
            if(none&&value==""){auto name=spec("value","신호 이름","string");name["maxLength"]=80;Properties named(env,window,L"데이터 없는 신호 이름",Json::array({name}),old);if(!named.run())return;value=named.result.at("value");}
            bindings[key]=value;
        } else {
            auto before=bindings.value(key,Json::object());auto f=spec("levelId","목적지 레벨 / 입력","enum");f["options"]=Json::array();
            for(const auto &level:context.levels)if(level.at("id")!=context.levelId)f["options"].push_back(option(level.at("id"),level.at("name")));
            Properties destination(env,window,wide(d->at("name")),Json::array({f}),before,L"목적지와 도착 관문을 선택합니다. 프리팹 원본에서는 선언한 포탈 입력을 연결합니다.");if(!destination.run())return;
            Json value={{"levelId",destination.result.at("levelId")}};auto level=value.at("levelId").get<std::string>();
            if(level.rfind("binding:",0)!=0){auto gate=spec("actorId","도착 지점","enum");gate["options"]=Json::array({option("","플레이어 시작점")});if(auto l=forms::find(context.levels,level))for(const auto &g:l->value("gates",Json::array()))gate["options"].push_back(option(g.at("id"),g.at("name")));
                Properties arrival(env,window,L"도착 지점",Json::array({gate}),Json{{"actorId",before.value("levelId","")==level?before.value("actorId",""):""}});if(!arrival.run())return;if(arrival.result.at("actorId")!="")value["actorId"]=arrival.result.at("actorId");}
            bindings[key]=value;
        }
    }
    void editRoot(const std::string &group,const std::string &key) {
        if(key=="result") {auto f=spec("result","생성 결과 저장","enum");f["options"]=Json::array({option("","결과 버리기")});for(const auto &v:context.variables)if(v.at("type")=="actor")f["options"].push_back(option(variableRef(v),v.at("name")));Properties form(env,window,L"생성 결과",Json::array({f}),Json{{"result",draft.value("result","")}});if(form.run()){auto result=form.result.at("result");if(result=="")draft.erase("result");else draft["result"]=result;}return;}
        if(group=="root") {auto f=valueField(key=="parent"?"actor":"boolean",key.c_str(),key=="parent"?"부모 액터":"활성 여부");f["optional"]=true;f["default"]=key=="parent"?Json():Json(true);f["nullable"]=key=="parent";f["strictActor"]=true;Json old=draft.contains(key)?Json{{key,draft.at(key)}}:Json::object();Properties form(env,window,key=="parent"?L"생성 부모":L"생성 활성 여부",Json::array({f}),old,L"제거를 선택하면 기본값을 사용합니다. 다른 레벨·삭제된 부모는 생성할 수 없습니다.",L"적용",&context);if(form.run()){if(form.result.contains(key))draft[key]=form.result.at(key);else draft.erase(key);}return;}
        const bool present=draft.contains("transform")&&draft.at("transform").contains(key);auto mode=spec("mode","루트 변환","enum");mode["options"]=Json::array({option("default","기본 변환 사용"),option("override","직접 지정")});Properties choose(env,window,wide(key),Json::array({mode}),Json{{"mode",present?"override":"default"}},L"기본 루트 변환: 위치·회전 0, 배율 1입니다. 자손의 원본 로컬 배치는 유지합니다.");if(!choose.run())return;
        if(choose.result.at("mode")=="default"){if(draft.contains("transform")){draft["transform"].erase(key);if(draft["transform"].empty())draft.erase("transform");}return;}
        const bool single=key=="scale";const auto defaults=single?Json(1):key=="scale3"?Json::array({1,1,1}):Json::array({0,0,0});auto value=present?draft.at("transform").at(key):defaults;
        if(!single&&(!value.is_array()||value.size()!=3))throw std::runtime_error("기존 XYZ 값이 잘못되었습니다. 기본 변환 사용으로 명시적으로 제거한 뒤 다시 지정하세요.");
        Json fields=Json::array(),data=Json::object();for(int axis=0;axis<(single?1:3);++axis){auto name=single?"value":std::string(1,"XYZ"[axis]);auto f=valueField("number",name.c_str(),name.c_str());fields.push_back(f);data[name]=single?value:value[axis];}
        Properties form(env,window,L"생성 루트 변환",fields,data,L"수식을 사용할 수 있습니다. 부모를 포함한 좌표·깊이·생존 객체·표시 한도는 생성 시에도 검사합니다.",L"적용",&context);

        if(form.run())draft["transform"][key]=single?form.result.at("value"):Json::array({form.result.at("X"),form.result.at("Y"),form.result.at("Z")});
    }
public:
    Spawn(Environment &e,HWND owner,values::Context c,Json value):Modal(e),context(std::move(c)),draft(std::move(value)) {
        if(draft.empty())draft={{"type","spawn"},{"bindings",{{"actors",Json::object()},{"variables",Json::object()},{"signals",Json::object()},{"portals",Json::object()}}}};
        if(!draft.contains("bindings")||!draft.at("bindings").is_object())throw std::runtime_error("생성 입력 연결의 구조를 확인하세요. 기존 행동은 보존했습니다.");
        for(const auto *kind:{"actors","variables","signals","portals"})if(!draft["bindings"].contains(kind))draft["bindings"][kind]=Json::object();else if(!draft["bindings"][kind].is_object())throw std::runtime_error("생성 입력 연결의 구조를 확인하세요.");
        create(owner,L"프리팹 생성 · 입력 → 루트 → 결과",850,745);label(L"프로젝트 프리팹",16,16,810);prefabs=control(L"COMBOBOX",L"",CBS_DROPDOWNLIST|WS_VSCROLL|WS_TABSTOP,10,16,43,810,280);
        int selected=-1;for(const auto &p:context.prefabs){prefabIDs.push_back(p.at("id"));auto name=wide(p.at("name"));if(context.projectFunction&&(!p.at("inputs").at("variables").empty()||!p.at("inputs").at("signals").empty()||!p.at("inputs").at("portals").empty()))name+=L" · 공용 함수에서 연결 불가";SendMessageW(prefabs,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(name.c_str()));if(p.at("id")==draft.value("prefabId",""))selected=int(prefabIDs.size())-1;}
        if(selected<0&&draft.contains("prefabId")){prefabIDs.push_back(draft.at("prefabId"));auto label=L"찾을 수 없는 원본 · "+wide(draft.at("prefabId"));SendMessageW(prefabs,CB_ADDSTRING,0,reinterpret_cast<LPARAM>(label.c_str()));selected=int(prefabIDs.size())-1;}
        SendMessageW(prefabs,CB_SETCURSEL,selected,0);items=list(20,16,92,810,370);button(L"선택 값 편집…",30,16,477,160);button(L"입력 연결 제거",31,186,477,160);
        feedback=label(L"",16,526,810,88);label(L"생성 대상: 액터 64 · 전체 입력 32. 실행 전체: 생존 액터 256 · 변수/규칙 각각 128 · 함수/신호 각각 32. 한도 초과 시 전체 생성을 취소합니다.",16,616,810,46);button(L"취소",2,600,674,100);button(L"생성 행동 적용",1,710,674,120);refresh();
    }
    void command(int id,int notice)override {
        if(id==2){close();return;}if(id==10&&notice==CBN_SELCHANGE){auto selected=SendMessageW(prefabs,CB_GETCURSEL,0,0);if(selected>=0&&size_t(selected)<prefabIDs.size()){draft["prefabId"]=prefabIDs[selected];refresh();}return;}
        if(id==1){auto issue=values::validateSpawn(draft,context);if(!issue.empty())throw std::runtime_error(issue);accepted=true;close();return;}
        if(id!=30&&id!=31&&!(id==20&&notice==LBN_DBLCLK))return;auto index=SendMessageW(items,LB_GETCURSEL,0,0);if(index<0||size_t(index)>=rows.size())return;auto [group,key]=rows[index];
        if(group=="root"||group=="transform"){if(id==31)throw std::runtime_error("선택 값 편집에서 기본값 사용 또는 결과 버리기를 선택하세요.");editRoot(group,key);}else if(id==31)draft["bindings"][group].erase(key);else editBinding(group,key);refresh();
    }
    bool finish(Json &value){if(!run())return false;value=draft;return true;}
};
