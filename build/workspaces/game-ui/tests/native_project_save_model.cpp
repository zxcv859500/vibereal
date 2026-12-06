// Platform-neutral draft model shared by the macOS and Windows save settings UI.
#include "../native/desktop/shared/project_save_model.hpp"
#include <functional>
#include <iostream>
#include <vector>
using namespace projectsave;

static unsigned checks=0;
void check(bool ok,const char *why){++checks;if(!ok)throw std::runtime_error(why);}
void rejects(const std::function<void()> &f,const char *why){bool caught=false;try{f();}catch(const std::exception&){caught=true;}check(caught,why);}

const std::string gameA="11111111-2222-4333-8444-555555555555";
const std::string gameB="aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee";

Json support(){return {{"fileFormat",15},{"settingsVersion",1},{"manualSlots",3},{"automaticSlots",1},{"maxDataVersion",4294967295ULL}};}
Json save(bool configured=false,std::string id="",bool enabled=false,uint32_t version=1){
    return {{"configured",configured},{"gameId",std::move(id)},{"saveEnabled",enabled},{"dataVersion",version},
        {"migrations",nullptr},{"runtimeSupported",false},{"message","런타임 저장은 아직 지원하지 않습니다."},{"support",support()}};
}
Json state(std::string revision="r1",Json value=save(),bool playing=false){
    return {{"type","state"},{"projectRevision",std::move(revision)},{"playing",playing},{"projectSave",std::move(value)}};
}
Json ack(const Json &request,std::string revision,Json value){
    auto packet=state(std::move(revision),std::move(value));
    packet["projectSaveReceipt"]={{"requestId",request.at("saveRequestId")},{"type",request.at("type")},{"projectRevision",packet.at("projectRevision")}};
    return packet;
}
Draft fresh(){Draft d;d.receive(state());return d;}

int main(){try{
    check(validGameId(gameA)&&validGameId(gameB),"valid UUIDv4 rejected");
    for(const auto &bad:{"","11111111-2222-1333-8444-555555555555","11111111-2222-4333-7444-555555555555","11111111-2222-4333-8444-55555555555Z"})
        check(!validGameId(bad),"invalid game ID accepted");
    check(validSaved(save()),"legacy default state rejected");
    check(validSaved(save(true,gameA,false,4294967295u)),"maximum data version rejected");
    for(Json bad:std::vector<Json>{0,-1,1.5,true,"1",4294967296ULL}){
        auto candidate=save(true,gameA,false,1);candidate["dataVersion"]=bad;
        check(!validSaved(candidate),"invalid data version accepted");
    }
    auto invalid=save();invalid["support"]["manualSlots"]=4;check(!validSaved(invalid),"unexpected slot contract accepted");
    invalid=save();invalid["configured"]=true;check(!validSaved(invalid),"configured state without ID accepted");
    invalid=save();invalid["runtimeSupported"]=nullptr;check(!validSaved(invalid),"malformed runtime status accepted");

    auto starter=fresh();starter.dataVersion=3;auto starterRaw=starter.starterMigrationJSON();auto starterPlan=Json::parse(starterRaw);
    check(starterPlan["steps"].size()==2&&starterPlan["steps"][0]["fromVersion"]==1&&
        starterPlan["steps"][1]["toVersion"]==3&&starterPlan["steps"][1]["continuationPolicy"]=="cancel-pending-actions",
        "starter migration path is not contiguous");
    starter.migrationJSON=starterRaw;check(starter.migrationsValid(),"generated migration path failed local shape validation");
    starter.dataVersion=258;auto bounded=Json::parse(starter.starterMigrationJSON());
    check(bounded["steps"].size()==256&&bounded["steps"][0]["fromVersion"]==2&&bounded["steps"][255]["toVersion"]==258,
        "starter path did not stay within the 256-step bound");
    starter.dataVersion=1;rejects([&]{(void)starter.starterMigrationJSON();},"version one generated an empty migration path");

    auto d=fresh();
    check(d.supported&&d.canSave()&&!d.dirty()&&!d.configured(),"default open mutated the draft");
    d.saveEnabled=true;auto q=d.beginSet("enable-1");
    check(q.size()==6&&q["type"]=="projectSaveSet"&&q["baseProjectRevision"]=="r1"&&q["saveRequestId"]=="enable-1"&&q["saveEnabled"]==true&&q["dataVersion"]==1&&q["migrationsJSON"]=="","enable request shape changed");
    check(d.pending()&&!d.canSave()&&d.dirty(),"pending request gate or dirty state missing");
    check(!d.receive(state())&&d.pending(),"unmatched broadcast acknowledged request");
    check(!d.receive({{"type","notice"},{"saveRequestId","other"},{"pending",false}})&&d.pending(),"unrelated notice consumed request");
    auto result=ack(q,"r2",save(true,gameA,true,1));
    check(d.receive(result)&&!d.pending()&&!d.dirty()&&d.configured()&&d.gameId()==gameA&&d.baseRevision=="r2","valid enable receipt rejected");

    d.saveEnabled=false;d.dataVersion=7;q=d.beginSet("change-1");
    check(q["saveEnabled"]==false&&q["dataVersion"]==7,"configured settings request lost values");
    auto changed=ack(q,"r3",save(true,gameA,false,7));
    check(d.receive(changed)&&!d.dirty()&&!d.saveEnabled&&d.dataVersion==7,"valid update receipt rejected");

    const Json plan={{"steps",Json::array({{{"fromVersion",1},{"toVersion",2},{"variableRenames",Json::array({})},
        {"variableDefaults",Json::array({})},{"enumMappings",Json::array({})},{"levelFallbacks",Json::array({})},
        {"continuationPolicy","preserve-compatible"}}})}};
    d.migrationJSON=plan.dump(2);check(d.dirty(),"migration table edit was not dirty");
    q=d.beginSet("migration-1");check(q["migrationsJSON"]==d.migrationJSON&&q["dataVersion"]==7,"migration plan was not sent with settings");
    auto migrated=save(true,gameA,false,7);migrated["migrations"]=plan;
    check(d.receive(ack(q,"r4",migrated))&&!d.dirty()&&d.migrationJSON==plan.dump(2),"migration table receipt did not round-trip");
    d.migrationJSON="{\"steps\":[";check(!d.migrationsValid()&&!d.migrationError().empty(),"malformed JSON draft did not explain why saving is disabled");
    rejects([&]{d.beginSet("malformed-migration");},"malformed JSON migration draft was submitted");
    d.migrationJSON="[]";rejects([&]{d.beginSet("wrong-migration-shape");},"non-object migration draft was submitted");
    d.migrationJSON="";

    d.saveEnabled=true;d.dataVersion=9;q=d.beginSet("failure-1");
    check(!d.receive({{"type","notice"},{"saveRequestId","failure-1"},{"pending",false},{"message","disk full"}})&&
        !d.pending()&&d.saveEnabled&&d.dataVersion==9&&d.dirty(),"failed save discarded the draft");

    auto legacy=fresh();q=legacy.beginSet("noop-legacy");
    check(legacy.receive(ack(q,"r1",save()))&&!legacy.dirty()&&!legacy.configured(),"legacy no-op receipt rejected");
    legacy.dataVersion=2;legacy.saveEnabled=false;
    rejects([&]{legacy.beginSet("invalid-legacy");},"legacy version changed without enabling save");
    legacy.saveEnabled=true;q=legacy.beginSet("first-version");
    check(q["dataVersion"]==2,"first enable could not choose data version");
    check(legacy.receive(ack(q,"r2",save(true,gameB,true,2))),"first enable with chosen version rejected");

    auto dirtyFork=fresh();dirtyFork.saveEnabled=true;dirtyFork.dataVersion=42;
    rejects([&]{dirtyFork.beginFork("fork-1");},"fork discarded unsaved settings");
    Draft fork;fork.receive(state("r1",save(true,gameA,true,42)));
    auto forkRequest=fork.beginFork("fork-1");
    check(forkRequest.size()==3&&forkRequest["type"]=="projectSaveFork"&&forkRequest["baseProjectRevision"]=="r1"&&forkRequest["saveRequestId"]=="fork-1","fork request shape changed");
    check(fork.receive(ack(forkRequest,"r2",save(true,gameB,true,42)))&&fork.gameId()==gameB&&fork.saveEnabled&&fork.dataVersion==42&&!fork.dirty(),"valid fork receipt rejected");

    auto stale=fresh();stale.saveEnabled=true;auto pending=stale.beginSet("stale-1");
    check(!stale.receive(state("r2",save(),false))&&stale.pending()&&stale.stale&&stale.saveEnabled,"external update overwrote draft");
    rejects([&]{stale.beginSet("retry-stale");},"stale draft was saved");
    check(!stale.receive({{"type","notice"},{"saveRequestId","stale-1"},{"pending",false},{"message","revision changed"}})&&stale.saveEnabled,"stale failure discarded draft");
    stale.reload();check(!stale.stale&&stale.baseRevision=="r2"&&!stale.dirty()&&!stale.saveEnabled,"reload failed to accept current host state");

    for(const auto &field:{"requestId","type","projectRevision"}){
        auto x=fresh();x.saveEnabled=true;auto request=x.beginSet("receipt-check");auto packet=ack(request,"r2",save(true,gameA,true,1));
        packet["projectSaveReceipt"][field]="wrong";
        check(!x.receive(packet)&&x.pending()==(std::string(field)=="requestId")&&x.stale&&x.saveEnabled,"invalid receipt applied or lost draft");
    }
    auto mismatch=fresh();mismatch.saveEnabled=true;auto request=mismatch.beginSet("value-check");
    check(!mismatch.receive(ack(request,"r2",save(true,gameA,false,1)))&&!mismatch.pending()&&mismatch.stale&&mismatch.saveEnabled,"receipt with different saved value accepted");

    auto playing=fresh();playing.receive(state("r1",save(),true));check(!playing.canSave(),"playing state allowed save");
    rejects([&]{playing.beginSet("playing");},"save started while playing");
    auto disconnected=fresh();disconnected.saveEnabled=true;disconnected.receive({{"type","connectionError"},{"message","closed"}});
    check(disconnected.disconnected&&!disconnected.pending()&&disconnected.saveEnabled&&!disconnected.canSave(),"disconnect lost draft or enabled save");
    auto badState=fresh();badState.saveEnabled=true;check(!badState.receive({{"type","state"}})&&!badState.supported&&badState.saveEnabled&&badState.dirty(),"malformed host state repaired or erased draft");
    rejects([&]{fresh().beginSet("");},"empty request ID accepted");
    std::cout<<"PASS "<<checks<<" shared save settings draft checks\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL after "<<checks<<": "<<e.what()<<'\n';return 1;}}
