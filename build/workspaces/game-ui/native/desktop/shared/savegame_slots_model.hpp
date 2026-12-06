#pragma once
// Shared native contract for the editor's four save slots. The Go host owns
// storage and restore; this model validates displayed revisions and receipts.
#include "../windows/vendor/json.hpp"
#include "project_save_model.hpp"
#include <array>
#include <cstdint>
#include <limits>
#include <stdexcept>
#include <string>
#include <utility>
#include <vector>

namespace savegameslots {
using Json = nlohmann::json;

inline const std::array<std::string,4> &slotIDs(){
    static const std::array<std::string,4> value={"manual-1","manual-2","manual-3","auto"};
    return value;
}
inline bool validID(const std::string &value){
    if(value.empty()||value.size()>64)return false;
    for(unsigned char c:value)if(!((c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='_'||c=='-'))return false;
    return true;
}
inline bool validRevision(const Json &value,bool empty=true){
    if(!value.is_string())return false;
    const auto text=value.get<std::string>();
    if(text.empty())return empty;
    if(text.size()!=64)return false;
    for(char c:text)if(!((c>='0'&&c<='9')||(c>='a'&&c<='f')))return false;
    return true;
}
inline bool allowedKeys(const Json &value,const std::vector<std::string> &allowed){
    if(!value.is_object())return false;
    for(auto it=value.begin();it!=value.end();++it){
        bool found=false;for(const auto &key:allowed)if(it.key()==key){found=true;break;}
        if(!found)return false;
    }
    return true;
}
inline bool validMetadata(const Json &value,const std::string &gameID,const std::string &slot){try{
    if(!value.is_object()||value.size()!=9||!allowedKeys(value,{"gameId","slot","label","savedAt","playTimeMs","levelId","contentHash","dataVersion","runtimeVersion"}))return false;
    if(!value.contains("gameId")||!value["gameId"].is_string()||value["gameId"].get<std::string>()!=gameID||
       !value.contains("slot")||!value["slot"].is_string()||value["slot"].get<std::string>()!=slot||
       !value.contains("label")||!value["label"].is_string()||value["label"].get<std::string>().size()>320||
       !value.contains("savedAt")||!value["savedAt"].is_string()||value["savedAt"].get<std::string>().size()>64||
       !value.contains("levelId")||!value["levelId"].is_string()||!validID(value["levelId"].get<std::string>())||
       !value.contains("contentHash")||!validRevision(value["contentHash"],false))return false;
    if(!projectsave::integer(value["playTimeMs"],0,(1ULL<<53)-1)||
       !projectsave::integer(value["dataVersion"],1,std::numeric_limits<uint32_t>::max())||
       !projectsave::integer(value["runtimeVersion"],1,std::numeric_limits<uint32_t>::max()))return false;
    return true;
}catch(...){return false;}}

struct Slot {
    std::string id,status,revision,currentRevision,previousRevision;
    Json current=nullptr,previous=nullptr;
    std::vector<std::string> problems;
};

inline bool parseSlots(const Json &value,const std::string &gameID,std::vector<Slot> &out){try{
    if(!value.is_array()||value.size()!=slotIDs().size())return false;
    std::vector<Slot> parsed;parsed.reserve(slotIDs().size());
    for(size_t i=0;i<slotIDs().size();++i){
        const auto &item=value[i];
        if(!allowedKeys(item,{"slot","status","revision","currentRevision","previousRevision","current","previous","problems"})||
           !item.contains("slot")||!item["slot"].is_string()||item["slot"].get<std::string>()!=slotIDs()[i]||
           !item.contains("status")||!item["status"].is_string()||
           !item.contains("revision")||!validRevision(item["revision"])||
           !item.contains("currentRevision")||!validRevision(item["currentRevision"])||
           !item.contains("previousRevision")||!validRevision(item["previousRevision"])||
           !item.contains("problems")||!item["problems"].is_array()||item["problems"].size()>16)return false;
        Slot slot;slot.id=item["slot"].get<std::string>();slot.status=item["status"].get<std::string>();
        if(slot.status!="empty"&&slot.status!="valid"&&slot.status!="corrupt"&&slot.status!="unverified")return false;
        slot.revision=item["revision"].get<std::string>();slot.currentRevision=item["currentRevision"].get<std::string>();slot.previousRevision=item["previousRevision"].get<std::string>();
        if(item.contains("current")){
            if(!validMetadata(item["current"],gameID,slot.id)||slot.currentRevision.empty())return false;
            slot.current=item["current"];
        }else if(!slot.currentRevision.empty())return false;
        if(item.contains("previous")){
            if(!validMetadata(item["previous"],gameID,slot.id)||slot.previousRevision.empty())return false;
            slot.previous=item["previous"];
        }else if(!slot.previousRevision.empty())return false;
        if(slot.status=="valid"&&(slot.current.is_null()||slot.revision.empty()))return false;
        if(slot.status=="empty"&&!slot.current.is_null())return false;
        for(const auto &problem:item["problems"]){if(!problem.is_string()||problem.get<std::string>().size()>512)return false;slot.problems.push_back(problem.get<std::string>());}
        parsed.push_back(std::move(slot));
    }
    out=std::move(parsed);return true;
}catch(...){return false;}}

class Model {
    Json projectSave_=nullptr,request_=nullptr;
    std::string gameID_,snapshotRequestID_,requestGameID_;
    std::vector<Slot> slots_;
    std::vector<std::string> warnings_;
    bool snapshotValid_=false,playing_=false,saveEnabled_=false,disconnected_=false,stale_=false;
    std::string message_;
    const Slot *find(const std::string &slot)const{
        for(const auto &candidate:slots_)if(candidate.id==slot)return &candidate;
        return nullptr;
    }
    bool ready()const{return snapshotValid_&&!stale_&&!disconnected_&&saveEnabled_&&!gameID_.empty();}
    void fail(const std::string &message,bool stale=false){request_=nullptr;requestGameID_.clear();stale_=stale;message_=message;}
    Json begin(const std::string &type,const std::string &requestID,const std::string &slot=""){
        if(!ready()||!request_.is_null())throw std::runtime_error("프로젝트 연결·슬롯 revision 또는 진행 중인 작업을 확인하세요.");
        if(!enginewireID(requestID))throw std::runtime_error("저장 슬롯 요청 번호가 잘못되었습니다.");
        Json command={{"type",type},{"saveRequestId",requestID}};
        if(!slot.empty())command["slot"]=slot;
        request_=command;requestGameID_=gameID_;message_="저장 슬롯 작업을 확인하고 있습니다…";return command;
    }
    bool receiveSnapshot(const Json &packet){
        if(!packet.contains("savegameSlotsRequestId")||!packet.contains("savegameSlotsGameId")||!packet.contains("savegameSlots"))return false;
        if(!packet["savegameSlotsRequestId"].is_string()||!enginewireID(packet["savegameSlotsRequestId"].get<std::string>())||
           !packet["savegameSlotsGameId"].is_string()||packet["savegameSlotsGameId"].get<std::string>()!=gameID_){
            snapshotValid_=false;stale_=true;message_="다른 게임 또는 잘못된 슬롯 응답입니다. 슬롯을 다시 조회하세요.";return false;
        }
        std::vector<Slot> parsed;
        if(!parseSlots(packet["savegameSlots"],gameID_,parsed)){
            snapshotValid_=false;stale_=true;message_="슬롯 목록 형식이 잘못되었습니다. 저장소를 다시 조회하세요.";return false;
        }
        snapshotRequestID_=packet["savegameSlotsRequestId"].get<std::string>();slots_=std::move(parsed);snapshotValid_=true;stale_=false;
        return true;
    }
    static bool enginewireID(const std::string &id){return !id.empty()&&id.size()<=64&&validID(id);}
    bool validReceipt(const Json &packet){try{
        const auto &receipt=packet.at("savegameSlotReceipt");
        const auto &type=request_.at("type");const auto &id=request_.at("saveRequestId");
        if(requestGameID_!=gameID_||!receipt.is_object()||receipt.value("requestId",Json())!=id||receipt.value("type",Json())!=type||
           receipt.value("slot",Json())!=request_.value("slot",Json()))return false;
        if(!receipt.contains("warnings")||!receipt["warnings"].is_array()||receipt["warnings"].size()>16)return false;
        for(const auto &warning:receipt["warnings"])if(!warning.is_string()||warning.get<std::string>().size()>512)return false;
        if(type=="savegameSlotLoad"){
            return receipt.value("loaded",false)&&receipt.value("indexRevision",Json())==request_.value("expectedRevision",Json())&&packet.value("playing",false);
        }
        const auto revision=receipt.value("indexRevision",Json());
        const auto *item=find(request_.at("slot").get<std::string>());
        return receipt.value("committed",false)&&validRevision(revision,false)&&snapshotRequestID_==id&&snapshotValid_&&
            item&&revision==item->revision;
    }catch(...){return false;}}
public:
    bool pending()const{return !request_.is_null();}
    bool disconnected()const{return disconnected_;}
    bool stale()const{return stale_;}
    bool playing()const{return playing_;}
    bool saveEnabled()const{return saveEnabled_;}
    bool hasSnapshot()const{return snapshotValid_&&!stale_;}
    const std::string &gameID()const{return gameID_;}
    const std::string &message()const{return message_;}
    const std::vector<std::string> &warnings()const{return warnings_;}
    const Json &request()const{return request_;}
    const std::vector<Slot> &slots()const{return slots_;}
    const Slot *slot(const std::string &id)const{return find(id);}

    bool receive(const Json &packet){try{
        const auto type=packet.value("type",std::string());
        if(type=="connectionError"){
            disconnected_=true;fail(packet.value("message",std::string("호스트 연결이 끊겼습니다.")));return false;
        }
        if(type=="notice"){
            if(pending()&&packet.value("saveRequestId",Json())==request_["saveRequestId"]&&!packet.value("pending",false))
                fail(packet.value("message",std::string("저장 슬롯 작업을 완료하지 못했습니다.")),true);
            return false;
        }
        if(type!="state")return false;
        const auto playing=packet.value("playing",Json());
        const auto projectSave=packet.value("projectSave",Json());
        if(!playing.is_boolean()||!projectsave::validSaved(projectSave)){
            snapshotValid_=false;stale_=true;fail("프로젝트 세이브 상태를 확인할 수 없습니다.",true);return false;
        }
        playing_=playing.get<bool>();projectSave_=projectSave;saveEnabled_=projectSave_["saveEnabled"].get<bool>();
        const auto nextGame=projectSave_["gameId"].get<std::string>();
        if(nextGame!=gameID_){
            const bool pendingForOldGame=pending();gameID_=nextGame;snapshotValid_=false;slots_.clear();snapshotRequestID_.clear();warnings_.clear();
            if(pendingForOldGame)fail("프로젝트의 게임 ID가 바뀌었습니다. 슬롯을 다시 조회하세요.",true);
        }
        if(packet.contains("savegameSlotsWarnings")){
            const auto &warnings=packet["savegameSlotsWarnings"];
            if(!warnings.is_array()||warnings.size()>16){snapshotValid_=false;fail("슬롯 저장소 경고 형식이 잘못되었습니다.",true);return false;}
            std::vector<std::string> parsedWarnings;
            for(const auto &warning:warnings){if(!warning.is_string()||warning.get<std::string>().size()>512){snapshotValid_=false;fail("슬롯 저장소 경고 형식이 잘못되었습니다.",true);return false;}parsedWarnings.push_back(warning.get<std::string>());}
            warnings_=std::move(parsedWarnings);
        }else warnings_.clear();
        if(receiveSnapshot(packet)){
            if(pending()&&request_["type"]=="savegameSlots"&&request_["saveRequestId"]==snapshotRequestID_){request_=nullptr;requestGameID_.clear();message_="저장 슬롯 목록을 새로 읽었습니다.";return true;}
        }else if(pending()&&request_["type"]=="savegameSlots"&&packet.value("savegameSlotsRequestId",Json())==request_["saveRequestId"]&&packet.contains("savegameSlots")){
            fail("슬롯 snapshot이 요청의 게임 ID·revision 형식과 일치하지 않습니다. 다시 조회하세요.",true);return false;
        }
        if(pending()&&packet.contains("savegameSlotReceipt")&&packet["savegameSlotReceipt"].is_object()&&
           packet["savegameSlotReceipt"].value("requestId",Json())==request_["saveRequestId"]){
            if(!validReceipt(packet)){fail("슬롯 작업 receipt가 요청 또는 index revision과 일치하지 않습니다. 슬롯을 다시 조회하세요.",true);return false;}
            const auto type=request_["type"].get<std::string>();
            request_=nullptr;requestGameID_.clear();message_=type=="savegameSlotLoad"?"저장 슬롯을 불러왔습니다.":"저장 슬롯 변경을 완료했습니다.";return true;
        }
        return false;
    }catch(...){snapshotValid_=false;fail("슬롯 응답을 확인할 수 없습니다. 입력을 보존했습니다.",true);return false;}}

    Json beginInspect(const std::string &requestID){
        if(disconnected_||!saveEnabled_||gameID_.empty()||pending())throw std::runtime_error("세이브가 활성화된 프로젝트와 연결 상태를 확인하세요.");
        if(!enginewireID(requestID))throw std::runtime_error("저장 슬롯 요청 번호가 잘못되었습니다.");
        request_={{"type","savegameSlots"},{"saveRequestId",requestID}};requestGameID_=gameID_;message_="저장 슬롯을 읽고 있습니다…";return request_;
    }
    bool canSave(const std::string &id)const{
        const auto *item=find(id);return ready()&&!pending()&&playing_&&id!="auto"&&item&&(item->status=="empty"||item->status=="valid");
    }
    bool canLoad(const std::string &id)const{
        const auto *item=find(id);return ready()&&!pending()&&!playing_&&item&&item->status=="valid"&&!item->current.is_null();
    }
    bool canRecover(const std::string &id)const{
        const auto *item=find(id);return id!="auto"&&ready()&&!pending()&&!playing_&&item&&!item->revision.empty()&&!item->previousRevision.empty();
    }
    bool canDelete(const std::string &id)const{
        const auto *item=find(id);return id!="auto"&&ready()&&!pending()&&!playing_&&item&&!item->revision.empty()&&(item->status!="empty"||!item->previousRevision.empty());
    }
    Json beginSave(const std::string &requestID,const std::string &id,const std::string &label){
        if(!canSave(id))throw std::runtime_error("플레이 중이고 유효한 수동 슬롯을 선택해야 저장할 수 있습니다.");
        if(label.size()>320)throw std::runtime_error("저장 이름이 너무 깁니다.");
        Json command=begin("savegameSlotSave",requestID,id);command["expectedRevision"]=find(id)->revision;command["label"]=label;request_=command;return command;
    }
    Json beginLoad(const std::string &requestID,const std::string &id){
        if(!canLoad(id))throw std::runtime_error("플레이를 중지하고 정상 슬롯을 선택해야 불러올 수 있습니다.");
        Json command=begin("savegameSlotLoad",requestID,id);command["expectedRevision"]=find(id)->revision;request_=command;return command;
    }
    Json beginRecover(const std::string &requestID,const std::string &id){
        if(!canRecover(id))throw std::runtime_error("중지 상태에서 이전 정상본이 있는 슬롯을 선택하세요.");
        Json command=begin("savegameSlotRecover",requestID,id);command["expectedRevision"]=find(id)->revision;command["backupRevision"]=find(id)->previousRevision;request_=command;return command;
    }
    Json beginDelete(const std::string &requestID,const std::string &id){
        if(!canDelete(id))throw std::runtime_error("중지 상태에서 데이터가 있는 슬롯을 선택하세요.");
        Json command=begin("savegameSlotDelete",requestID,id);command["expectedRevision"]=find(id)->revision;request_=command;return command;
    }
};
} // namespace savegameslots
