#include "../native/desktop/windows/runtime_stage.hpp"
#include "../native/desktop/shared/runtime_catalog.hpp"
#include <iostream>
#include <stdexcept>
#include <vector>
using namespace runtimegpu;
using runtimecatalog::Json;
static unsigned checks=0,scenarios=0;
static void check(bool value,const char *why){++checks;if(!value)throw std::runtime_error(why);}
static Json prepare(const char *epoch,uint64_t revision){
 return {{"type","runtimePrepare"},{"visitEpoch",epoch},{"resourceRevision",revision},{"theme","grove"},
  {"registryConfig",{{"session","run"},{"levelId","room"},{"catalog",Json::array()},{"actors",Json::array()}}},
  {"environmentMeshKey","env"},{"prototypeMeshes",Json::array()}};
}
static Json frame(const char *epoch,uint64_t revision){
 return {{"visitEpoch",epoch},{"resourceRevision",revision},{"playTime",0},
  {"registry",{{"session","run"},{"levelId","room"},{"revision",0},{"nextGeneration",1},{"actors",Json::array()}}},
  {"status",{{"mode","play"},{"collected",0},{"goal",0},{"remaining",nullptr},{"message",""}}},
  {"poses",Json::array()},{"hidden",Json::array()},{"camera",{{"controller",nullptr},{"focus",{0,0,0}}}}};
}
int main(){try{
 std::vector<float> triangle(18,0);std::vector<runtimecatalog::ResourceView> resources{{"env",triangle.data(),3}};
 // The very same gate drives main.cpp/player.cpp. There is no window or paint
 // callback in these scenarios: failed hidden preparation must still recover.
 for(auto client:{Client::Editor,Client::Player})for(bool hadPublished:{false,true})for(unsigned failure=0;failure<4;++failure){
  ++scenarios;RecoveryGate recovery;StageGate stage;runtimecatalog::State runtime;
  recovery.hostState(true);
  if(hadPublished){
   auto catalog=runtime.planPrepare(prepare("old",1),resources);runtime.beginPrepare(catalog);runtime.acceptPrepared(catalog);
   runtime.commitFrame(runtime.planFrame(frame("old",1)));
  }
  const auto published=runtime.published();
  auto pending=runtime.planPrepare(prepare("broken",2),resources);runtime.beginPrepare(pending);
  const auto ticket=stage.begin(100);bool gpuFailure=false;
  if(failure==0){gpuFailure=true;stage.cancel();} // unavailable device / CreateQuery / timer creation
  if(failure==1)gpuFailure=stage.poll(ticket,Query::Failed,101)==Poll::Failed;
  if(failure==2)gpuFailure=stage.poll(ticket,Query::Pending,10100)==Poll::Failed;
  if(failure==3){check(stage.poll(ticket,Query::Complete,101)==Poll::Ready,"upload starts after completion");gpuFailure=true;} // upload rejects
  check(gpuFailure,"injected GPU failure reached callback");
  runtime.rejectPrepare("broken",2);
  std::vector<std::string> events;
  recovery.prepared(false,gpuFailure,[&]{check(recovery.faulted(),"fault published before ACK");events.push_back("falseACK:broken:2");});
  check(!recovery.takeStopRequest(),"matching false ACK already requested host stop");
  auto rebuild=[&]{events.push_back("rebuild");return true;};
  auto ready=[&]{events.push_back("ready");};auto start=[&]{events.push_back("playGame");};
  check(recovery.advance(client,true,false,rebuild,ready,start)==Recovery::Waiting,"no rebuild until host stopped");
  check(events.size()==1&&runtime.published()==published,"failed prepare retains published frame");
  runtime.stop();recovery.hostState(false);check(runtime.published()==published&&!runtime.receiving(),"state false retains published resources");
  if(client==Client::Player){
   check(recovery.advance(client,false,false,rebuild,ready,start)==Recovery::Waiting,"idle player never auto restarts");
   check(events.size()==1,"no hidden player rebuild without user R");recovery.requestRestart();
  }
  check(recovery.advance(client,false,true,rebuild,ready,start)==Recovery::Waiting,"pending legacy restore prevents backend teardown");
  check(recovery.advance(client,false,false,rebuild,ready,start)==(client==Client::Player?Recovery::Restarted:Recovery::Restored),"idle rebuild succeeds");
  const std::vector<std::string> expected=client==Client::Player?
   std::vector<std::string>{"falseACK:broken:2","rebuild","ready","playGame"}:
   std::vector<std::string>{"falseACK:broken:2","rebuild","ready"};
  check(events==expected&&!recovery.faulted(),"rebuild ready restart order");
  check(recovery.advance(client,false,false,rebuild,ready,start)==Recovery::Idle,"late duplicate state never restarts twice");
  bool rejected=false;try{runtime.planPrepare(prepare("broken",2),resources);}catch(const std::exception&){rejected=true;}
  check(rejected,"recovery retains failed epoch/revision frontier");
  auto next=runtime.planPrepare(prepare("new",3),resources);runtime.beginPrepare(next);runtime.acceptPrepared(next);
  runtime.commitFrame(runtime.planFrame(frame("new",3)));check(runtime.frame()->draws.size()==1,"fresh empty-world visit publishes after recovery");
 }
 {
  ++scenarios;RecoveryGate recovery;unsigned acks=0,rebuilds=0,ready=0,plays=0;
  recovery.prepared(false,false,[&]{++acks;});
  check(!recovery.faulted()&&acks==1,"invalid catalog false ACK is not a GPU fault");
  auto rebuild=[&]{++rebuilds;return true;};auto sendReady=[&]{++ready;};auto play=[&]{++plays;};
  check(recovery.advance(Client::Editor,false,false,rebuild,sendReady,play)==Recovery::Idle&&rebuilds==0,"validation failure does not recreate device");
  recovery.requestRestart();check(recovery.advance(Client::Player,true,false,rebuild,sendReady,play)==Recovery::Restarted,"healthy manual restart still works while playing");
  check(plays==1&&ready==0&&rebuilds==0,"healthy restart does not reconnect");
 }
 {
  ++scenarios;RecoveryGate recovery;unsigned rebuilds=0,ready=0,plays=0;
  recovery.backendResult(false); // failed initial backend, before any WM_PAINT
  check(recovery.takeStopRequest()&&!recovery.takeStopRequest(),"tokenless initial failure sends stop once");
  recovery.fail();check(!recovery.takeStopRequest(),"failed cached legacy restore cannot create stop feedback loop");
  recovery.requestRestart();
  auto failed=[&]{++rebuilds;return false;};auto sendReady=[&]{++ready;};auto play=[&]{++plays;};
  check(recovery.advance(Client::Player,false,false,failed,sendReady,play)==Recovery::Waiting,"unknown host state cannot acknowledge stop");
  check(recovery.advance(Client::Player,true,false,failed,sendReady,play)==Recovery::Waiting,"early R waits for stop response");
  recovery.hostState(false);
  check(recovery.advance(Client::Player,false,false,failed,sendReady,play)==Recovery::Failed,"failed rebuild remains faulted");
  check(recovery.advance(Client::Player,false,false,failed,sendReady,play)==Recovery::Waiting,"failed manual rebuild consumes intent");
  check(rebuilds==1&&ready==0&&plays==0&&recovery.faulted(),"no automatic retry or play after failed manual rebuild");
  recovery.requestRestart();recovery.cancelRestart();
  check(recovery.advance(Client::Player,false,false,failed,sendReady,play)==Recovery::Waiting&&rebuilds==1,"connection shutdown cancels queued R");
  recovery.requestRestart();auto success=[&]{++rebuilds;return true;};
  check(recovery.advance(Client::Player,false,false,success,sendReady,play)==Recovery::Restarted,"new explicit R can recover");
  check(rebuilds==2&&ready==1&&plays==1,"exactly one ready and play on successful retry");
  recovery.fail();check(recovery.takeStopRequest(),"new backend failure gets new stop request");
 }
 {
  ++scenarios;RecoveryGate recovery;unsigned rebuilds=0,ready=0,plays=0;
  recovery.fail();recovery.hostState(false);auto sendReady=[&]{++ready;};auto play=[&]{++plays;};
  auto failed=[&]{++rebuilds;return false;};auto success=[&]{++rebuilds;return true;};
  check(recovery.advance(Client::Editor,false,false,failed,sendReady,play)==Recovery::Failed,"editor failed attempt stays faulted");
  check(recovery.advance(Client::Editor,true,false,success,sendReady,play)==Recovery::Waiting,"editor retry waits if host starts playing");
  check(recovery.advance(Client::Editor,false,false,success,sendReady,play)==Recovery::Restored,"later editor timer retries while idle");
  check(rebuilds==2&&ready==1&&plays==0,"editor retry sends ready once and never plays");
 }
 {
  ++scenarios;RecoveryGate recovery;unsigned rebuilds=0;
  recovery.prepared(false,true,[]{});
  auto rebuild=[&]{++rebuilds;return true;};auto ignore=[]{};
  check(recovery.advance(Client::Editor,false,false,rebuild,ignore,ignore)==Recovery::Waiting,"initial modern false ACK waits for authoritative idle");
  recovery.hostState(true);check(!recovery.takeStopRequest(),"delayed initial playing state does not duplicate acknowledged stop");
  recovery.hostState(false);recovery.hostState(true);
  check(recovery.takeStopRequest(),"later playing transition while faulted requests stop again");
  check(recovery.advance(Client::Editor,false,false,rebuild,ignore,ignore)==Recovery::Waiting,"pending stop blocks even false caller flag");
  recovery.hostState(false);
  check(recovery.advance(Client::Editor,false,false,rebuild,ignore,ignore)==Recovery::Restored&&rebuilds==1,"actual state false permits one editor rebuild");
 }
 {
  ++scenarios;unsigned allocations=0;
  for(auto query:{Query::Pending,Query::Failed}){
   if(mayRecreateDevice(false,query))++allocations;
   check(allocations==0,"unknown or failed retirement query is not completion");
  }
  check(mayRecreateDevice(false,Query::Complete),"completed live device can be replaced");
  for(auto query:{Query::Pending,Query::Failed,Query::Complete})
   check(mayRecreateDevice(true,query),"confirmed device removal terminates old GPU work");
 }
 {
  ++scenarios;StageGate stage;RecoveryGate recovery;auto old=stage.begin(10);stage.cancel();
  check(stage.poll(old,Query::Failed,11)==Poll::Ignore&&!recovery.faulted(),"cancelled late query cannot fault replacement");
 }
 std::cout<<Json({{"result","PASS"},{"checks",checks},{"scenarios",scenarios},{"scope","actual editor/player RecoveryGate with injected stage/rebuild failures and shared catalog; no Win32/GPU execution"}}).dump()<<"\n";
 return 0;
}catch(const std::exception&e){std::cerr<<e.what()<<"\n";return 1;}}
