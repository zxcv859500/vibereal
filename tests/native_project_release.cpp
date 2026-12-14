// The production draft shared by AppKit and Win32; no platform/window/GPU APIs.
#include "../native/desktop/shared/project_release_model.hpp"
#include <functional>
#include <iostream>
using namespace projectrelease;
static unsigned checks=0;
void check(bool ok,const char *why){++checks;if(!ok)throw std::runtime_error(why);}
void rejects(const std::function<void()> &f,const char *why){bool caught=false;try{f();}catch(const std::exception&){caught=true;}check(caught,why);}
Json icon(bool present=false){return {{"present",present},{"width",present?256:0},{"height",present?256:0},{"bytes",present?100:0},{"sha256",present?std::string(64,'a'):""}};}
Json state(std::string revision="r1"){return {{"type","state"},{"projectRevision",revision},{"playing",false},{"gameRelease",{{"configured",false},{"title",""},{"effectiveTitle","한글 프로젝트"},{"versionString","1.0.0"},{"build",1},{"windowPreset",0},{"windowMode",0},{"graphicsQuality",0},{"interactionKey","KeyE"},{"icon",icon()},{"support",{{"fileFormat",14}}}}}};}
Json ack(const Json &request,Json s){s["gameReleaseReceipt"]={{"requestId",request.at("releaseRequestId")},{"type",request.at("type")},{"projectRevision",s.at("projectRevision")}};return s;}
Draft fresh(){Draft d;d.receive(state());return d;}
int main(){try{
    auto d=fresh();check(d.supported&&d.canSave()&&!d.dirty(),"default open mutated draft");auto q=d.begin("same");check(q["type"]=="projectReleaseSet"&&q["title"]==""&&q["versionString"]=="1.0.0"&&q["build"]==1&&q["windowPreset"]==0&&q["windowMode"]==0&&q["graphicsQuality"]==0&&q["interactionKey"]=="KeyE"&&q["iconAction"]=="keep"&&!q.contains("iconPath"),"no-op request changed defaults");
    check(d.pending()&&!d.canSave(),"pending gate");check(!d.receive(state())&&d.pending(),"broadcast counted as ACK");check(!d.receive({{"type","notice"},{"releaseRequestId","other"},{"message","unrelated"}})&&d.pending(),"unrelated notice consumed request");check(d.receive(ack(q,state()))&&!d.pending()&&!d.dirty(),"same-revision no-op receipt rejected");check(!d.receive(ack(q,state())),"duplicate ACK accepted");
    d.title="출시 이름";d.windowPreset=2;q=d.begin("changed");auto next=state("r2");next["gameRelease"]["title"]="출시 이름";next["gameRelease"]["effectiveTitle"]="출시 이름";next["gameRelease"]["windowPreset"]=2;next["gameRelease"]["configured"]=true;check(d.receive(ack(q,next))&&d.baseRevision=="r2"&&!d.dirty(),"valid saved change");
    auto presetOnly=fresh();presetOnly.windowPreset=3;q=presetOnly.begin("preset-only");next=state("r2");next["gameRelease"]["windowPreset"]=3;next["gameRelease"]["configured"]=true;check(presetOnly.receive(ack(q,next))&&!presetOnly.dirty(),"window-only release setting was not accepted as configured");
    auto modeOnly=fresh();modeOnly.windowMode=VRPlayerWindowModeFullscreen;q=modeOnly.begin("mode-only");next=state("r2");next["gameRelease"]["windowMode"]=1;next["gameRelease"]["configured"]=true;check(modeOnly.receive(ack(q,next))&&!modeOnly.dirty(),"fullscreen-only release setting was not accepted as configured");
    auto qualityOnly=fresh();qualityOnly.graphicsQuality=VRPlayerGraphicsQualitySmooth;q=qualityOnly.begin("quality-only");next=state("r2");next["gameRelease"]["graphicsQuality"]=VRPlayerGraphicsQualitySmooth;next["gameRelease"]["configured"]=true;check(qualityOnly.receive(ack(q,next))&&!qualityOnly.dirty(),"graphics-quality-only setting was not accepted as configured");
    auto interactionOnly=fresh();interactionOnly.interactionKey="KeyQ";q=interactionOnly.begin("interaction-only");next=state("r2");next["gameRelease"]["interactionKey"]="KeyQ";next["gameRelease"]["configured"]=true;check(interactionOnly.receive(ack(q,next))&&!interactionOnly.dirty(),"interaction-key-only setting was not accepted as configured");
    auto modeInvalid=state();modeInvalid["gameRelease"]["windowMode"]=2;check(!validSaved(modeInvalid["gameRelease"]),"invalid saved window mode accepted");
    auto qualityInvalid=state();qualityInvalid["gameRelease"]["graphicsQuality"]=2;check(!validSaved(qualityInvalid["gameRelease"]),"invalid saved graphics quality accepted");
    auto interactionInvalid=state();interactionInvalid["gameRelease"]["interactionKey"]="KeyW";check(!validSaved(interactionInvalid["gameRelease"]),"reserved saved interaction key accepted");
    auto interactionTypeInvalid=state();interactionTypeInvalid["gameRelease"]["interactionKey"]=2;check(!validSaved(interactionTypeInvalid["gameRelease"]),"non-string saved interaction key accepted");
    d.title="남길 초안";q=d.begin("failure");check(!d.receive({{"type","notice"},{"releaseRequestId","failure"},{"message","디스크 저장 실패"}})&&!d.pending()&&d.title=="남길 초안"&&d.dirty(),"failure discarded draft");
    q=d.begin("stale");auto external=next;external["projectRevision"]="r3";external["gameRelease"]["title"]="외부 변경";check(!d.receive(external)&&d.pending()&&d.stale&&d.title=="남길 초안","external update overwrote draft");d.receive({{"type","notice"},{"releaseRequestId","stale"},{"message","revision changed"}});rejects([&]{d.begin("retry");},"stale save accepted");d.reload();check(d.title=="외부 변경"&&d.canSave()&&!d.dirty(),"reload did not resolve stale draft");
    for(const auto &field:{"requestId","type","projectRevision"}){auto x=fresh();x.title="draft";auto request=x.begin("check");auto s=state("r2");s["gameRelease"]["title"]="draft";s["gameRelease"]["configured"]=true;s=ack(request,s);s["gameReleaseReceipt"][field]="wrong";check(!x.receive(s)&&x.title=="draft"&&x.stale,"bad receipt applied");if(std::string(field)=="requestId")check(x.pending(),"unrelated receipt consumed pending");else check(!x.pending(),"invalid own receipt did not release pending");}
    for(const auto &field:{"title","versionString","build","graphicsQuality","interactionKey","icon"}){auto x=fresh();auto request=x.begin("value");auto s=ack(request,state());if(std::string(field)=="title")s["gameRelease"][field]="wrong";if(std::string(field)=="versionString")s["gameRelease"][field]="2.0.0";if(std::string(field)=="build")s["gameRelease"][field]=2;if(std::string(field)=="graphicsQuality")s["gameRelease"][field]=1;if(std::string(field)=="interactionKey")s["gameRelease"][field]="KeyQ";if(std::string(field)=="icon")s["gameRelease"][field]=icon(true);s["gameRelease"]["configured"]=true;check(!x.receive(s)&&!x.pending()&&x.stale,"mismatched saved result applied");}
    auto invalidDraft=fresh();invalidDraft.interactionKey="KeyW";rejects([&]{invalidDraft.begin("invalid-key");},"reserved creator interaction key accepted");
    auto imported=fresh();imported.chooseIcon("/tmp/한글 폴더/아이콘.png");check(imported.dirty()&&!imported.pending(),"selection mutated host state");q=imported.begin("icon");check(q["iconPath"]=="/tmp/한글 폴더/아이콘.png"&&q["iconAction"]=="import","icon path changed");next=state("r2");next["gameRelease"]["configured"]=true;next["gameRelease"]["icon"]=icon(true);check(imported.receive(ack(q,next)),"valid icon ACK rejected");
    imported.removeIcon();q=imported.begin("remove");check(q["iconAction"]=="remove"&&!q.contains("iconPath"),"remove sends file path");check(imported.receive(ack(q,state("r3"))),"default icon receipt rejected");
    d=fresh();d.title="local";d.defaults();check(d.dirty()&&d.title.empty()&&d.versionString=="1.0.0"&&d.buildText=="1","defaults are not local draft");q=d.begin("reset");check(q.size()==3&&q["type"]=="projectReleaseReset","reset packet shape");check(d.receive(ack(q,state()))&&!d.dirty(),"reset no-op receipt rejected");
    d=fresh();d.defaults();d.title="edited after reset";q=d.begin("reset-edit");check(q["type"]=="projectReleaseSet"&&q["title"]=="edited after reset"&&q["iconAction"]=="remove","post-reset edits lost");
    d=fresh();d.title="남길 입력";q=d.begin("disconnect");d.receive({{"type","connectionError"},{"message","closed"}});check(d.disconnected&&!d.pending()&&d.title=="남길 입력"&&!d.canSave(),"disconnect lost draft");rejects([&]{d.begin("retry");},"disconnected save");
    d=fresh();next=state();next["playing"]=true;d.receive(next);check(!d.canSave(),"playing save enabled");rejects([&]{d.begin("playing");},"playing save accepted");
    std::string eighty;for(int i=0;i<80;i++)eighty+="😀";check(titleValue(eighty)==eighty,"codepoint80 incorrectly counted bytes");rejects([&]{titleValue(eighty+"가");},"codepoint81 accepted");check(titleValue("한글 게임")=="한글 게임"&&titleValue("").empty(),"valid title rejected");
    for(const auto &bad:std::vector<std::string>{" leading","trailing ","\tname","name\n","　이름","이름 ",std::string("a\0b",3),std::string("a\xc2\x85" "b",4),std::string("\xed\xa0\x80",3),std::string("\xc0\x80",2),std::string("\xf4\x90\x80\x80",4)})rejects([&]{titleValue(bad);},"invalid/control/trim title accepted");
    for(const auto &ok:{"0.0.0","1.0.0","65535.65535.65535"}){version(ok);check(true,"version boundary");}
    for(const auto &bad:{"1.0","1.0.0.0","01.0.0","65536.0.0","1.-1.0","1.0.0 ","1.0.a","999999999999999999999.0.0"})rejects([&]{version(bad);},"invalid version");
    for(const auto &bad:{"0","10000","01","1.0","-1","1e2"})rejects([&]{decimal(bad,9999,1);},"invalid build");
    check(decimal("9999",9999,1)==9999,"build upper boundary");
    for(const auto &bad:std::vector<Json>{1.0,true,nullptr,"1"}){auto s=state();s["gameRelease"]["build"]=bad;auto x=fresh();x.title="keep";check(!x.receive(s)&&!x.supported&&x.title=="keep","malformed numeric state repaired");}
    for(const auto &field:{"width","height","bytes","sha256"}){auto v=icon(true);v[field]=nullptr;check(!validIcon(v),"malformed icon metadata accepted");}
    auto invalid=icon(true);invalid["height"]=512;check(!validIcon(invalid),"nonsquare icon metadata");invalid=icon(true);invalid["bytes"]=(4<<20)+1;check(!validIcon(invalid),"icon size excess");
    d=fresh();d.defaults();q=d.begin("badstate");check(!d.receive({{"type","state"}})&&!d.pending()&&!d.supported,"malformed state did not release pending safely");check(d.dirty(),"malformed state lost local reset dirty tracking");
    rejects([&]{titleValue("a\xe2\x80\xa8" "b");},"interior Unicode line separator accepted");
    rejects([&]{titleValue("a\xe2\x80\xa9" "b");},"interior Unicode paragraph separator accepted");
    for(const auto &legacy:std::vector<std::string>{" 기존 이름 ","a\nb","a\tb",std::string("a\0b",3)}){
        auto legacyState=state();legacyState["gameRelease"]["effectiveTitle"]=legacy;Draft override;override.receive(legacyState);
        check(override.supported&&override.canSave()&&override.title.empty(),"legacy inherited name blocked release override");
        override.title="새 출시 이름";auto request=override.begin("legacy_override");auto saved=state("r2");saved["gameRelease"]["title"]="새 출시 이름";saved["gameRelease"]["effectiveTitle"]="새 출시 이름";saved["gameRelease"]["configured"]=true;
        check(override.receive(ack(request,saved)),"legacy name override receipt rejected");
    }
    std::cout<<"PASS "<<checks<<" shared release draft checks\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL after "<<checks<<": "<<e.what()<<'\n';return 1;}}
