#pragma once
// Native-only draft protocol. The host remains authoritative for project/file/PNG validation.
#include "player_window_settings.hpp"
#include "player_graphics_quality.hpp"
#include "interaction_key.hpp"
#include "../windows/vendor/json.hpp"
#include <cstdint>
#include <stdexcept>
#include <string>
#include <vector>

namespace projectrelease {
using Json = nlohmann::json;
struct Scalar { uint32_t value; size_t begin, end; };
inline std::vector<Scalar> scalars(const std::string &s) {
    std::vector<Scalar> result;
    for (size_t i=0;i<s.size();) {
        const size_t start=i; unsigned char c=s[i++]; uint32_t value=c; unsigned count=0;
        if(c<0x80){} else if(c>=0xc2&&c<=0xdf){value=c&31;count=1;}
        else if(c>=0xe0&&c<=0xef){value=c&15;count=2;} else if(c>=0xf0&&c<=0xf4){value=c&7;count=3;}
        else throw std::runtime_error("완성되지 않은 Unicode 문자가 있습니다.");
        for(unsigned n=0;n<count;++n){if(i>=s.size()||(static_cast<unsigned char>(s[i])&0xc0)!=0x80)throw std::runtime_error("잘못된 Unicode 문자입니다.");value=(value<<6)|(static_cast<unsigned char>(s[i++])&63);}
        if((count==1&&value<0x80)||(count==2&&value<0x800)||(count==3&&value<0x10000)||value>0x10ffff||(value>=0xd800&&value<=0xdfff))throw std::runtime_error("잘못된 Unicode 문자입니다.");
        result.push_back({value,start,i});
    }
    return result;
}
inline bool space(uint32_t c){return (c>=9&&c<=13)||c==32||c==0x85||c==0xa0||c==0x1680||(c>=0x2000&&c<=0x200a)||c==0x2028||c==0x2029||c==0x202f||c==0x205f||c==0x3000;}
inline std::string titleValue(const std::string &raw) {
    auto chars=scalars(raw);size_t first=0,last=chars.size();while(first<last&&space(chars[first].value))++first;while(last>first&&space(chars[last-1].value))--last;
    if(first!=0||last!=chars.size())throw std::runtime_error("출시 이름의 앞뒤 공백을 지워 주세요. 프로젝트 이름을 사용하려면 비워 두세요.");
    if(last-first>80)throw std::runtime_error("출시 이름은 80자까지입니다.");
    for(size_t i=first;i<last;++i)if(chars[i].value<32||(chars[i].value>=127&&chars[i].value<=159)||chars[i].value==0x2028||chars[i].value==0x2029)throw std::runtime_error("출시 이름에는 줄바꿈이나 제어 문자를 사용할 수 없습니다.");
    return first==last?std::string():raw.substr(chars[first].begin,chars[last-1].end-chars[first].begin);
}
inline unsigned decimal(const std::string &s,unsigned maximum,unsigned minimum=0){
    if(s.empty()||(s.size()>1&&s[0]=='0'))throw std::runtime_error("버전과 빌드는 앞에 0이 없는 정수로 입력하세요.");
    unsigned n=0;for(unsigned char c:s){if(c<'0'||c>'9'||n>maximum/10||(n==maximum/10&&unsigned(c-'0')>maximum%10))throw std::runtime_error("버전 또는 빌드 번호 범위를 확인하세요.");n=n*10+c-'0';}
    if(n<minimum)throw std::runtime_error("빌드 번호는 1부터 9999까지입니다.");
    return n;
}
inline void version(const std::string &s){size_t start=0;for(unsigned i=0;i<3;++i){size_t end=s.find('.',start);if((i<2&&end==std::string::npos)||(i==2&&end!=std::string::npos))throw std::runtime_error("버전은 1.0.0처럼 세 정수로 입력하세요. 각 숫자는 0부터 65535까지입니다.");decimal(s.substr(start,end==std::string::npos?end:end-start),65535);start=end+1;}}
inline bool integer(const Json &v,unsigned min,unsigned max){return v.is_number_integer()&&!v.is_boolean()&&v>=min&&v<=max;}
inline bool validIcon(const Json &v){
    if(!v.is_object()||!v.contains("present")||!v["present"].is_boolean())return false;
    if(!v.value("present",false))return v.contains("width")&&integer(v["width"],0,0)&&v.contains("height")&&integer(v["height"],0,0)&&v.contains("bytes")&&integer(v["bytes"],0,0)&&v.value("sha256",Json())=="";
    if(!v.contains("width")||!integer(v["width"],256,1024)||!v.contains("height")||v["width"]!=v["height"]||!integer(v["height"],256,1024)||!v.contains("bytes")||!integer(v["bytes"],1,4u<<20)||!v.contains("sha256")||!v["sha256"].is_string())return false;
    const auto hash=v["sha256"].get<std::string>();if(hash.size()!=64)return false;for(char c:hash)if(!((c>='0'&&c<='9')||(c>='a'&&c<='f')))return false;return true;
}
inline bool validSaveLocation(const Json &v){return v.is_string()&&(v.get<std::string>()=="user-data"||v.get<std::string>()=="portable");}
inline bool validSaved(const Json &v){try{
    if(!v.is_object()||!v.contains("configured")||!v["configured"].is_boolean()||!v.contains("title")||!v["title"].is_string()||!v.contains("effectiveTitle")||!v["effectiveTitle"].is_string()||!v.contains("versionString")||!v["versionString"].is_string()||!v.contains("build")||!integer(v["build"],1,9999)||(v.contains("windowPreset")&&!integer(v["windowPreset"],0,3))||(v.contains("windowMode")&&!integer(v["windowMode"],0,1))||(v.contains("graphicsQuality")&&!integer(v["graphicsQuality"],0,1))||(v.contains("interactionKey")&&(!v["interactionKey"].is_string()||!interactionkey::valid(v["interactionKey"].get<std::string>())))||(v.contains("saveLocation")&&!validSaveLocation(v["saveLocation"]))||!v.contains("icon")||!validIcon(v["icon"])||!v.contains("support")||!v["support"].is_object()||!v["support"].contains("fileFormat")||!integer(v["support"]["fileFormat"],14,14))return false;
    const auto title=v["title"].get<std::string>();if(titleValue(title)!=title)return false;scalars(v["effectiveTitle"].get<std::string>());version(v["versionString"]);
    return v["configured"]==true||(title.empty()&&v["versionString"]=="1.0.0"&&v["build"]==1&&v.value("windowPreset",0)==0&&v.value("windowMode",0)==0&&v.value("graphicsQuality",0)==0&&v.value("interactionKey",std::string("KeyE"))=="KeyE"&&v.value("saveLocation",std::string("user-data"))=="user-data"&&v["icon"]["present"]==false);
}catch(...){return false;}}

class Draft {
    Json saved_=Json::object(),latest_=Json::object(),request_=nullptr;
    bool reset_=false;
    bool matches(const Json &saved) const {
        if(request_["type"]=="projectReleaseReset")return saved["configured"]==false;
        if(saved["title"]!=titleValue(request_["title"])||saved["versionString"]!=request_["versionString"]||saved["build"]!=request_["build"]||saved.value("windowPreset",0)!=request_["windowPreset"]||saved.value("windowMode",0)!=request_["windowMode"]||saved.value("graphicsQuality",0)!=request_["graphicsQuality"]||saved.value("interactionKey",std::string("KeyE"))!=request_["interactionKey"]||saved.value("saveLocation",std::string("user-data"))!=request_["saveLocation"])return false;
        const auto action=request_["iconAction"].get<std::string>();
        if(action=="keep"&&saved["icon"]!=saved_["icon"])return false;
        if(action=="remove"&&saved["icon"]["present"]!=false)return false;
        if(action=="import"&&saved["icon"]["present"]!=true)return false;
        return saved["configured"]==(saved["title"]!=""||saved["versionString"]!="1.0.0"||saved["build"]!=1||saved.value("windowPreset",0)!=0||saved.value("windowMode",0)!=0||saved.value("graphicsQuality",0)!=0||saved.value("interactionKey",std::string("KeyE"))!="KeyE"||saved.value("saveLocation",std::string("user-data"))!="user-data"||saved["icon"]["present"]==true);
    }
public:
    std::string title,versionString="1.0.0",buildText="1",interactionKey="KeyE",saveLocation="user-data",iconAction="keep",iconPath,baseRevision,latestRevision,message;
    uint32_t windowPreset=0,windowMode=VRPlayerWindowModeWindowed,graphicsQuality=VRPlayerGraphicsQualityStandard;
    bool stale=false,disconnected=false,playing=false,supported=false;
    bool pending()const{return !request_.is_null();}
    bool editable()const{return !pending();}
    bool canSave()const{return supported&&!pending()&&!stale&&!disconnected&&!playing&&!baseRevision.empty()&&baseRevision==latestRevision;}
    const Json &saved()const{return saved_;}
    const Json &request()const{return request_;}
    bool dirty()const{return !baseRevision.empty()&&(title!=saved_.value("title","")||versionString!=saved_.value("versionString","1.0.0")||buildText!=std::to_string(saved_.value("build",1))||windowPreset!=saved_.value("windowPreset",0u)||windowMode!=saved_.value("windowMode",0u)||graphicsQuality!=saved_.value("graphicsQuality",0u)||interactionKey!=saved_.value("interactionKey",std::string("KeyE"))||saveLocation!=saved_.value("saveLocation",std::string("user-data"))||iconAction!="keep"||reset_);}
    void reload(){if(pending()||disconnected||!validSaved(latest_))return;saved_=latest_;baseRevision=latestRevision;stale=false;supported=true;title=saved_["title"];versionString=saved_["versionString"];buildText=std::to_string(saved_["build"].get<unsigned>());windowPreset=saved_.value("windowPreset",0u);windowMode=saved_.value("windowMode",0u);graphicsQuality=saved_.value("graphicsQuality",0u);interactionKey=saved_.value("interactionKey",std::string("KeyE"));saveLocation=saved_.value("saveLocation",std::string("user-data"));iconAction="keep";iconPath.clear();reset_=false;message.clear();}
    void defaults(){if(pending())return;title.clear();versionString="1.0.0";buildText="1";windowPreset=0;windowMode=VRPlayerWindowModeWindowed;graphicsQuality=VRPlayerGraphicsQualityStandard;interactionKey="KeyE";saveLocation="user-data";iconAction="remove";iconPath.clear();reset_=true;message="기본값은 아직 저장되지 않았습니다. 저장을 눌러 적용하세요.";}
    bool updateSaveLocation(std::string value){if(pending()||(value!="user-data"&&value!="portable"))return false;saveLocation=std::move(value);return true;}
    void chooseIcon(std::string path){if(pending())return;scalars(path);if(path.empty()||path.find('\0')!=std::string::npos)throw std::runtime_error("PNG 파일 경로를 확인하세요.");iconPath=std::move(path);iconAction="import";reset_=false;}
    void removeIcon(){if(pending())return;iconAction="remove";iconPath.clear();}
    Json begin(const std::string &id){
        if(!canSave())throw std::runtime_error("저장·연결·플레이 상태 또는 다른 프로젝트 변경을 확인하세요. 입력은 보존했습니다.");
        if(id.empty())throw std::runtime_error("저장 요청을 식별할 수 없습니다.");
        titleValue(title);version(versionString);auto build=decimal(buildText,9999,1);
        Json next={{"type","projectReleaseSet"},{"baseProjectRevision",baseRevision},{"releaseRequestId",id}};
        if(reset_&&title.empty()&&versionString=="1.0.0"&&build==1&&windowPreset==0&&windowMode==VRPlayerWindowModeWindowed&&graphicsQuality==VRPlayerGraphicsQualityStandard&&interactionKey=="KeyE"&&saveLocation=="user-data"&&iconAction=="remove")next["type"]="projectReleaseReset";
        else{if(windowPreset>3)throw std::runtime_error("게임 기본 창 크기를 확인하세요.");if(!vrPlayerWindowValidMode(windowMode))throw std::runtime_error("게임 기본 창 모드를 확인하세요.");if(!vrPlayerGraphicsQualityValid(graphicsQuality))throw std::runtime_error("게임 기본 그래픽 품질을 확인하세요.");if(!interactionkey::valid(interactionKey))throw std::runtime_error("상호작용 키를 확인하세요.");if(saveLocation!="user-data"&&saveLocation!="portable")throw std::runtime_error("게임 저장 위치를 확인하세요.");next.update({{"title",title},{"versionString",versionString},{"build",build},{"windowPreset",windowPreset},{"windowMode",windowMode},{"graphicsQuality",graphicsQuality},{"interactionKey",interactionKey},{"saveLocation",saveLocation},{"iconAction",iconAction}});if(iconAction=="import"){if(iconPath.empty())throw std::runtime_error("PNG 파일을 선택하세요.");next["iconPath"]=iconPath;}else if(iconAction!="keep"&&iconAction!="remove")throw std::runtime_error("아이콘 변경을 확인하세요.");}
        request_=next;message="저장 결과를 확인하고 있습니다…";return next;
    }
    void fail(std::string text){request_=nullptr;message=std::move(text);}
    bool receive(const Json &packet){try{
        const auto type=packet.value("type",std::string());
        if(type=="connectionError"){disconnected=true;fail(packet.value("message",std::string("호스트 연결이 끊겼습니다. 입력을 보존했습니다.")));return false;}
        if(type=="notice"){if(pending()&&packet.value("releaseRequestId",Json())==request_["releaseRequestId"]&&!packet.value("pending",false))fail(packet.value("message",std::string("저장하지 못했습니다.")));return false;}
        if(type!="state")return false;
        playing=packet.value("playing",false);
        const auto revision=packet.value("projectRevision",Json());const auto value=packet.value("gameRelease",Json());
        if(!revision.is_string()||revision.get<std::string>().empty()||!validSaved(value)){supported=false;stale=true;fail("호스트의 배포 설정을 읽을 수 없습니다. 입력을 보존했습니다.");return false;}
        latest_=value;latestRevision=revision; supported=true;
        const auto receipt=packet.value("gameReleaseReceipt",Json());
        if(pending()&&receipt.is_object()&&receipt.value("requestId",Json())==request_["releaseRequestId"]){
            if(receipt.value("type",Json())!=request_["type"]||receipt.value("projectRevision",Json())!=revision||!matches(value)){stale=true;fail("저장 확인 내용이 요청과 다릅니다. 입력을 보존했습니다. 저장본을 다시 확인하세요.");return false;}
            request_=nullptr;reload();message="게임 배포 설정을 저장했습니다.";return true;
        }
        if(baseRevision.empty()){reload();return false;}
        if(latestRevision!=baseRevision){stale=true;message="프로젝트가 다른 곳에서 변경되었습니다. 입력을 보존했습니다. 저장본을 다시 읽어 확인하세요.";}
        return false;
    }catch(...){supported=false;stale=true;fail("호스트의 배포 설정 응답을 읽지 못했습니다. 입력을 보존했습니다.");return false;}}
};
} // namespace projectrelease
