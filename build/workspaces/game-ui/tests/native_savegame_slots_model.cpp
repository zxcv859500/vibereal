#include "../native/desktop/shared/savegame_slots_model.hpp"
#include <functional>
#include <iostream>

using namespace savegameslots;
static unsigned checks=0;
void check(bool ok,const char *why){++checks;if(!ok)throw std::runtime_error(why);}
void rejects(const std::function<void()> &run,const char *why){bool caught=false;try{run();}catch(const std::exception &){caught=true;}check(caught,why);}

const std::string gameID="11111111-2222-4333-8444-555555555555";
std::string hash(char digit){return std::string(64,digit);}
Json support(){return {{"fileFormat",15},{"settingsVersion",1},{"manualSlots",3},{"automaticSlots",1},{"maxDataVersion",4294967295ULL}};}
Json saveState(){return {{"configured",true},{"gameId",gameID},{"saveEnabled",true},{"dataVersion",1},
    {"migrations",nullptr},{"runtimeSupported",false},{"message","editor test play only"},{"support",support()}};}
Json metadata(const std::string &slot,std::string label="checkpoint"){
    return {{"gameId",gameID},{"slot",slot},{"label",std::move(label)},{"savedAt","2026-12-04T00:00:00Z"},
        {"playTimeMs",1234},{"levelId","start_1"},{"contentHash",hash('a')},{"dataVersion",1},{"runtimeVersion",1}};
}
Json item(const std::string &slot,std::string status="empty",std::string revision="",Json current=nullptr,std::string currentRevision="",Json previous=nullptr,std::string previousRevision=""){
    Json value={{"slot",slot},{"status",status},{"revision",std::move(revision)},{"currentRevision",std::move(currentRevision)},
        {"previousRevision",std::move(previousRevision)},{"problems",Json::array()}};
    if(!current.is_null())value["current"]=std::move(current);
    if(!previous.is_null())value["previous"]=std::move(previous);
    return value;
}
Json slots(bool recoverable=true){
    auto previous=recoverable?metadata("manual-1","previous"):Json(nullptr);
    return Json::array({item("manual-1","valid",hash('1'),metadata("manual-1"),hash('2'),previous,recoverable?hash('3'):""),
        item("manual-2"),item("manual-3"),item("auto")});
}
Json corruptSlotsWithRecovery(){
    auto values=slots(false);
    values[0]=item("manual-1","corrupt",hash('1'),nullptr,"",metadata("manual-1","previous"),hash('3'));
    values[0]["problems"]={"current container"};
    return values;
}
Json slotsAfterSave(){
    return Json::array({item("manual-1","valid",hash('4'),metadata("manual-1","new checkpoint"),hash('5'),metadata("manual-1"),hash('2')),
        item("manual-2"),item("manual-3"),item("auto")});
}
Json state(std::string requestID="snapshot-1",bool playing=false,Json values=slots()){
    Json packet={{"type","state"},{"projectRevision","project-revision"},{"playing",playing},{"projectSave",saveState()}};
    if(!requestID.empty()){
        packet["savegameSlotsRequestId"]=std::move(requestID);packet["savegameSlotsGameId"]=gameID;packet["savegameSlots"]=std::move(values);
    }
    return packet;
}
Json receipt(const Json &request,std::string revision,bool loaded=false){
    return {{"requestId",request.at("saveRequestId")},{"type",request.at("type")},
        {"slot",request.value("slot",Json())},{"indexRevision",std::move(revision)},
        {"committed",!loaded},{"durable",!loaded},{"loaded",loaded},{"warnings",Json::array()}};
}

int main(){try{
    check(validID("start_1")&&!validID("")&&!validID("a/b"),"level id validation changed");
    check(validRevision(Json(""))&&validRevision(Json(hash('a')),false)&&!validRevision(Json(std::string(64,'A')),false),"revision validation changed");
    std::vector<Slot> parsed;check(parseSlots(slots(),gameID,parsed)&&parsed.size()==4,"valid slot snapshot rejected");
    auto bad=slots();bad[2]["slot"]="auto";check(!parseSlots(bad,gameID,parsed),"slot order mismatch accepted");
    bad=slots();bad[0]["revision"]=std::string(64,'A');check(!parseSlots(bad,gameID,parsed),"uppercase CAS revision accepted");
    bad=slots();bad[0]["current"]["slot"]="manual-2";check(!parseSlots(bad,gameID,parsed),"metadata from another slot accepted");
    bad=slots();bad[0]["current"]["contentHash"]="wrong";check(!parseSlots(bad,gameID,parsed),"invalid content hash accepted");
    auto damagedSlots=corruptSlotsWithRecovery();
    check(parseSlots(damagedSlots,gameID,parsed)&&parsed[0].status=="corrupt"&&parsed[0].current.is_null()&&
        parsed[0].previous.value("label",std::string())=="previous"&&parsed[0].problems.size()==1,
        "corrupt current slot with previous recovery candidate was not represented");
    Model damaged;damaged.receive(state("damaged-snapshot",false,damagedSlots));
    check(damaged.hasSnapshot(),"corrupt slot snapshot was not accepted");
    check(damaged.canRecover("manual-1"),"corrupt slot with a valid previous revision could not be recovered");
    check(!damaged.canLoad("manual-1")&&!damaged.canSave("manual-1"),"corrupt current slot remained loadable or saveable");
    check(damaged.canDelete("manual-1"),"corrupt current slot could not be deleted");
    auto damagedRecovery=damaged.beginRecover("recover_damaged","manual-1");
    check(damagedRecovery["expectedRevision"]==hash('1')&&damagedRecovery["backupRevision"]==hash('3'),
        "corrupt slot recovery did not bind the displayed index and previous revisions");

    Model model;model.receive(state("",false,Json::array()));
    auto inspect=model.beginInspect("inspect_1");
    check(inspect["type"]=="savegameSlots"&&inspect["saveRequestId"]=="inspect_1"&&model.pending(),"inspect request shape changed");
    auto unmatched=state("another_request");check(!model.receive(unmatched)&&model.pending(),"unmatched snapshot completed inspect");
    check(model.receive(state("inspect_1"))&&!model.pending()&&model.hasSnapshot(),"matching slot snapshot did not complete inspect");
    check(model.canLoad("manual-1")&&!model.canLoad("manual-2"),"valid/empty load eligibility changed");

    Model malformed;malformed.receive(state("",false,Json::array()));malformed.beginInspect("inspect_bad");
    auto badSnapshot=state("inspect_bad");badSnapshot["savegameSlots"][0]["revision"]=std::string(64,'A');
    check(!malformed.receive(badSnapshot)&&!malformed.pending()&&malformed.stale(),"malformed matching snapshot left the dialog permanently pending");
    auto withAuto=slots();withAuto[3]=item("auto","valid",hash('7'),metadata("auto","automatic checkpoint"),hash('8'),metadata("auto","previous automatic checkpoint"),hash('9'));
    Model automatic;automatic.receive(state("auto-snapshot",false,withAuto));
    check(automatic.canLoad("auto")&&!automatic.canSave("auto")&&!automatic.canRecover("auto")&&!automatic.canDelete("auto"),"automatic slot is not restricted to load-only access");

    auto playState=state("snapshot-1",true);model.receive(playState);
    check(model.canSave("manual-1")&&!model.canSave("auto")&&!model.canLoad("manual-1"),"play-state action gates changed");
    check(!model.canRecover("auto")&&!model.canDelete("auto"),"automatic slot became mutable");
    rejects([&]{model.beginLoad("load_while_playing","manual-1");},"load began while play was active");
    auto save=model.beginSave("save_1","manual-1","new checkpoint");
    check(save["type"]=="savegameSlotSave"&&save["expectedRevision"]==hash('1')&&save["label"]=="new checkpoint","save did not use displayed index revision");
    rejects([&]{model.beginDelete("delete_during_save","manual-1");},"second slot operation overlapped pending save");
    auto savedState=state("save_1",true,slotsAfterSave());
    savedState["savegameSlotReceipt"]=receipt(save,hash('4'));
    check(model.receive(savedState)&&!model.pending()&&model.hasSnapshot(),"committed save receipt and refreshed snapshot rejected");

    auto stopState=state("snapshot-2",false,slotsAfterSave());model.receive(stopState);
    auto load=model.beginLoad("load_1","manual-1");
    check(load["expectedRevision"]==hash('4'),"load did not retain displayed revision");
    auto loadedState=state("snapshot-2",true);loadedState["savegameSlotReceipt"]=receipt(load,load["expectedRevision"].get<std::string>(),true);
    check(model.receive(loadedState)&&!model.pending()&&model.playing(),"load completion was not correlated to a playing host state");
    check(!model.canLoad("manual-1"),"loaded slot remained actionable while playing");

    Model repair;repair.receive(state("snapshot-1"));
    auto recovery=repair.beginRecover("recover_1","manual-1");
    check(recovery["expectedRevision"]==hash('1')&&recovery["backupRevision"]==hash('3'),"recovery request lost displayed revisions");
    auto invalidAck=state("recover_1");invalidAck["savegameSlotReceipt"]=receipt(repair.request(),hash('9'));
    invalidAck["savegameSlotReceipt"]["committed"]=false;
    check(!repair.receive(invalidAck)&&!repair.pending()&&repair.stale(),"uncommitted recovery receipt accepted");

    Model notices;notices.receive(state("snapshot-1"));auto deletion=notices.beginDelete("delete_1","manual-1");
    check(deletion["expectedRevision"]==hash('1'),"delete request lost displayed index revision");
    check(!notices.receive({{"type","notice"},{"saveRequestId","unrelated"},{"pending",false},{"message","unrelated"}})&&notices.pending(),"unrelated notice consumed slot request");
    check(!notices.receive({{"type","notice"},{"saveRequestId","delete_1"},{"pending",false},{"message","cancelled"}})&&!notices.pending()&&notices.stale()&&notices.message()=="cancelled","correlated cancellation notice did not finish operation and require a fresh snapshot");
    std::cout<<"PASS "<<checks<<" shared savegame slot model checks\n";return 0;
}catch(const std::exception &error){std::cerr<<"FAIL after "<<checks<<": "<<error.what()<<'\n';return 1;}}
