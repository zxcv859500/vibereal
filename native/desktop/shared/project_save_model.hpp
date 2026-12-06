#pragma once
// Native-only save-settings draft protocol. The Go host owns identity creation,
// project validation, and the commit boundary.
#include "../windows/vendor/json.hpp"
#include <cstdint>
#include <limits>
#include <stdexcept>
#include <string>
#include <utility>

namespace projectsave {
using Json = nlohmann::json;

inline bool validGameId(const std::string &value) {
    if(value.size()!=36)return false;
    for(size_t i=0;i<value.size();++i){
        if(i==8||i==13||i==18||i==23){if(value[i]!='-')return false;continue;}
        const char c=value[i];if(!((c>='0'&&c<='9')||(c>='a'&&c<='f')))return false;
    }
    return value[14]=='4'&&(value[19]=='8'||value[19]=='9'||value[19]=='a'||value[19]=='b');
}

inline bool unsigned32(const Json &value,uint32_t &out){
    if(!value.is_number_integer()||value.is_boolean())return false;
    if(value.is_number_unsigned()){
        const auto n=value.get<uint64_t>();if(n==0||n>std::numeric_limits<uint32_t>::max())return false;out=static_cast<uint32_t>(n);return true;
    }
    const auto n=value.get<int64_t>();if(n<1||static_cast<uint64_t>(n)>std::numeric_limits<uint32_t>::max())return false;out=static_cast<uint32_t>(n);return true;
}

inline bool integer(const Json &value,uint64_t minimum,uint64_t maximum){
    if(!value.is_number_integer()||value.is_boolean())return false;
    if(value.is_number_unsigned()){const auto n=value.get<uint64_t>();return n>=minimum&&n<=maximum;}
    const auto n=value.get<int64_t>();return n>=0&&static_cast<uint64_t>(n)>=minimum&&static_cast<uint64_t>(n)<=maximum;
}

inline bool validSaved(const Json &value){try{
    if(!value.is_object()||!value.contains("configured")||!value["configured"].is_boolean()||
       !value.contains("gameId")||!value["gameId"].is_string()||
       !value.contains("saveEnabled")||!value["saveEnabled"].is_boolean()||
       !value.contains("dataVersion")||!value.contains("migrations")||
       !(value["migrations"].is_null()||(value["migrations"].is_object()&&value["migrations"].contains("steps")&&value["migrations"]["steps"].is_array()))||
       value["migrations"].dump().size()>(1u<<20)||
       !value.contains("runtimeSupported")||!value["runtimeSupported"].is_boolean()||
       !value.contains("message")||!value["message"].is_string()||!value.contains("support")||!value["support"].is_object())return false;
    const auto configured=value["configured"].get<bool>();
    const auto gameId=value["gameId"].get<std::string>();
    const auto enabled=value["saveEnabled"].get<bool>();
    uint32_t dataVersion=0;if(!unsigned32(value["dataVersion"],dataVersion))return false;
    if(configured!=!gameId.empty()||(configured&&!validGameId(gameId))||(!configured&&(enabled||dataVersion!=1)))return false;
    const auto &support=value["support"];
    if(!support.contains("fileFormat")||!integer(support["fileFormat"],15,15)||
       !support.contains("settingsVersion")||!integer(support["settingsVersion"],1,1)||
       !support.contains("manualSlots")||!integer(support["manualSlots"],3,3)||
       !support.contains("automaticSlots")||!integer(support["automaticSlots"],1,1)||
       !support.contains("maxDataVersion")||!integer(support["maxDataVersion"],4294967295ULL,4294967295ULL))return false;
    return true;
}catch(...){return false;}}

class Draft {
    Json saved_=Json::object(),latest_=Json::object(),request_=nullptr;
    bool fork_=false;
    static Json authoredMigrations(const std::string &raw){
        if(raw.find_first_not_of(" \t\r\n")==std::string::npos)return nullptr;
        if(raw.size()>(1u<<20))throw std::runtime_error("세이브 변환표는 1 MiB까지 입력할 수 있습니다.");
        const auto value=Json::parse(raw);
        if(value.is_null())return value;
        if(!value.is_object()||!value.contains("steps")||!value["steps"].is_array())
            throw std::runtime_error("세이브 변환표는 steps 배열을 가진 JSON 객체여야 합니다.");
        return value;
    }
    void loadMigrations(){
        const auto value=saved_.is_object()&&saved_.contains("migrations")?saved_["migrations"]:Json(nullptr);
        migrationJSON=value.is_null()?std::string():value.dump(2);
    }
    bool matches(const Json &value)const{
        if(request_.is_null()||!validSaved(value))return false;
        if(request_["type"]=="projectSaveFork"){
            const auto oldId=saved_.value("gameId",std::string());
            return value["configured"]==true&&validGameId(value["gameId"].get<std::string>())&&
                value["gameId"]!=oldId&&value["saveEnabled"]==saved_["saveEnabled"]&&value["dataVersion"]==saved_["dataVersion"]&&
                value["migrations"]==saved_["migrations"];
        }
        if(value["saveEnabled"]!=request_["saveEnabled"]||value["dataVersion"]!=request_["dataVersion"]||
           value["migrations"]!=authoredMigrations(request_["migrationsJSON"].get<std::string>()))return false;
        if(saved_["configured"]==true)return value["configured"]==true&&value["gameId"]==saved_["gameId"];
        if(request_["saveEnabled"]==false&&request_["dataVersion"]==1)return value["configured"]==false&&value["gameId"]=="";
        return value["configured"]==true&&validGameId(value["gameId"].get<std::string>());
    }
public:
    std::string baseRevision,latestRevision,message;
    std::string migrationJSON;
    uint32_t dataVersion=1;
    bool saveEnabled=false,stale=false,disconnected=false,playing=false,supported=false;

    bool pending()const{return !request_.is_null();}
    bool editable()const{return !pending();}
    bool canSave()const{return supported&&!pending()&&!stale&&!disconnected&&!playing&&!baseRevision.empty()&&baseRevision==latestRevision;}
    bool dirty()const{
        if(baseRevision.empty())return false;
        try{return saveEnabled!=saved_.value("saveEnabled",false)||dataVersion!=saved_.value("dataVersion",1u)||
            authoredMigrations(migrationJSON)!=saved_.value("migrations",Json(nullptr))||fork_;}
        catch(...){return true;}
    }
    bool configured()const{return validSaved(saved_)&&saved_.value("configured",false);}
    const std::string gameId()const{return saved_.value("gameId",std::string());}
    const std::string &savedMessage()const{return saved_.is_object()&&saved_.contains("message")&&saved_["message"].is_string()?saved_["message"].get_ref<const std::string&>():message;}
    const Json &saved()const{return saved_;}
    const Json &request()const{return request_;}
    bool migrationsValid()const{try{(void)authoredMigrations(migrationJSON);return true;}catch(...){return false;}}
    std::string migrationError()const{try{(void)authoredMigrations(migrationJSON);return {};}catch(const std::exception &e){return e.what();}}
    std::string starterMigrationJSON()const{
        if(dataVersion<2)throw std::runtime_error("변환 경로 초안에는 현재 데이터 버전 2 이상이 필요합니다.");
        const uint32_t first=dataVersion>257?dataVersion-256:1;
        Json steps=Json::array();
        for(uint32_t from=first;from<dataVersion;++from)steps.push_back({{"fromVersion",from},{"toVersion",from+1},
            {"variableRenames",Json::array()},{"variableDefaults",Json::array()},{"enumMappings",Json::array()},
            {"levelFallbacks",Json::array()},{"continuationPolicy","cancel-pending-actions"}});
        return Json{{"steps",std::move(steps)}}.dump(2);
    }

    void reload(){
        if(pending()||disconnected||!validSaved(latest_))return;
        saved_=latest_;baseRevision=latestRevision;stale=false;supported=true;
        saveEnabled=saved_["saveEnabled"].get<bool>();dataVersion=saved_["dataVersion"].get<uint32_t>();fork_=false;message.clear();
        loadMigrations();
    }
    Json beginSet(const std::string &id){
        if(!canSave())throw std::runtime_error("저장·연결·플레이 상태 또는 다른 프로젝트 변경을 확인하세요. 입력은 보존했습니다.");
        if(id.empty())throw std::runtime_error("저장 요청을 식별할 수 없습니다.");
        if(dataVersion==0)throw std::runtime_error("세이브 데이터 버전은 1~4294967295여야 합니다.");
        if(!saved_["configured"].get<bool>()&&!saveEnabled&&dataVersion!=1)throw std::runtime_error("세이브를 처음 활성화할 때 데이터 버전을 설정하세요.");
        (void)authoredMigrations(migrationJSON);
        request_={{"type","projectSaveSet"},{"baseProjectRevision",baseRevision},{"saveRequestId",id},{"saveEnabled",saveEnabled},{"dataVersion",dataVersion},{"migrationsJSON",migrationJSON}};
        fork_=false;message="세이브게임 설정 저장을 확인하고 있습니다…";return request_;
    }
    Json beginFork(const std::string &id){
        if(!canSave())throw std::runtime_error("저장·연결·플레이 상태 또는 다른 프로젝트 변경을 확인하세요. 입력은 보존했습니다.");
        if(dirty())throw std::runtime_error("변경한 세이브 설정을 먼저 저장하거나 입력을 되돌린 뒤 분기하세요.");
        if(id.empty())throw std::runtime_error("게임 분기 요청을 식별할 수 없습니다.");
        request_={{"type","projectSaveFork"},{"baseProjectRevision",baseRevision},{"saveRequestId",id}};
        fork_=true;message="별도 게임 식별자 발급을 확인하고 있습니다…";return request_;
    }
    void fail(std::string text){request_=nullptr;fork_=false;message=std::move(text);}
    bool receive(const Json &packet){try{
        const auto type=packet.value("type",std::string());
        if(type=="connectionError"){disconnected=true;fail(packet.value("message",std::string("호스트 연결이 끊겼습니다. 입력을 보존했습니다.")));return false;}
        if(type=="notice"){
            if(pending()&&packet.value("saveRequestId",Json())==request_["saveRequestId"]&&!packet.value("pending",false))fail(packet.value("message",std::string("세이브게임 설정을 저장하지 못했습니다.")));
            return false;
        }
        if(type!="state")return false;
        playing=packet.value("playing",false);
        const auto revision=packet.value("projectRevision",Json());const auto value=packet.value("projectSave",Json());
        if(!revision.is_string()||revision.get<std::string>().empty()||!validSaved(value)){
            supported=false;stale=true;fail("호스트의 세이브게임 설정을 읽을 수 없습니다. 입력을 보존했습니다.");return false;
        }
        latest_=value;latestRevision=revision.get<std::string>();supported=true;
        const auto receipt=packet.value("projectSaveReceipt",Json());
        if(pending()&&receipt.is_object()&&receipt.value("requestId",Json())==request_["saveRequestId"]){
            if(receipt.value("type",Json())!=request_["type"]||receipt.value("projectRevision",Json())!=revision||!matches(value)){
                stale=true;fail("저장 확인 내용이 요청과 다릅니다. 입력을 보존했습니다. 저장본을 다시 확인하세요.");return false;
            }
            request_=nullptr;fork_=false;reload();message="세이브게임 설정을 저장했습니다.";return true;
        }
        if(baseRevision.empty()){reload();return false;}
        if(latestRevision!=baseRevision){stale=true;message="프로젝트가 다른 곳에서 변경되었습니다. 입력을 보존했습니다. 저장본을 다시 읽어 확인하세요.";}
        return false;
    }catch(...){supported=false;stale=true;fail("호스트의 세이브게임 응답을 읽지 못했습니다. 입력을 보존했습니다.");return false;}}
};
} // namespace projectsave
