// Foundation/CoreText only: no NSApplication, NSView, device or graphics context.
#import "../native/desktop/macos/GameUIRuntime.h"
#import "../native/desktop/macos/RuntimeRender.h"
#include <cstdio>
#include <functional>
#include <stdexcept>
using Json=gameuiruntime::Json;
static unsigned checks=0;
static void check(bool value,const char *why){++checks;if(!value)throw std::runtime_error(why);}
static void pump(BOOL (^done)(void)){NSDate *end=[NSDate dateWithTimeIntervalSinceNow:4];while(!done()&&end.timeIntervalSinceNow>0)[NSRunLoop.currentRunLoop runMode:NSDefaultRunLoopMode beforeDate:[NSDate dateWithTimeIntervalSinceNow:.005]];check(done(),"async CPU completion deadline");}
static Json projection(unsigned width=100){return {{"screenId","hud"},{"modal",false},{"width",width},{"height",100},{"scale",1},{"nodes",Json::array({
    {{"id","root"},{"name","root"},{"type","container"},{"parent",""},{"rect",{0,0,100,100}},{"clip",{0,0,width,100}},{"visible",true},{"enabled",true},{"hitTest","none"},{"layout","canvas"},{"gap",0},{"padding",{0,0,0,0}},{"background","#00000000"}},
    {{"id","button"},{"name","button"},{"type","button"},{"parent","root"},{"rect",{0,0,80,30}},{"clip",{0,0,width,100}},{"visible",true},{"enabled",true},{"hitTest","auto"},{"text",std::string("start\0done",10)},{"resolvedText",std::string("start\0done",10)},{"fontSize",16},{"color","#ffffffff"},{"align","left"},{"wrap",false},{"background","#00000000"}}
})}};}
static NSDictionary *frame(unsigned number,unsigned viewport=1,unsigned width=100){
    Json j={{"visitEpoch","visit"},{"resourceRevision",1},{"poses",Json::array()},{"hidden",Json::array()},{"playTime",0},
        {"registry",{{"session","session"},{"levelId","level"},{"revision",0},{"nextGeneration",1},{"actors",Json::array()}}},
        {"camera",{{"controller",nullptr},{"focus",{0,0,0}}}},{"status",{{"mode","play"},{"collected",0},{"goal",0},{"remaining",nullptr},{"message",""}}},
        {"ui",{{"version",1},{"visitEpoch","visit"},{"resourceRevision",1},{"frame",number},{"viewportRevision",viewport},{"phase","playing"},{"processedSeq",0},{"transition",nullptr},{"failure",nullptr},{"blocksGameplay",false},{"projections",Json::array({projection(width)})}}}};
    return VRGameUINativeJSON(j);
}
static NSDictionary *prepare(void){const float triangle[]={-1,0,0,1,0,0,1,0,0,0,1,0,0,1,0,0,0,1};return @{
    @"type":@"runtimePrepare",@"visitEpoch":@"visit",@"resourceRevision":@1,
    @"registryConfig":@{@"session":@"session",@"levelId":@"level",@"catalog":@[],@"actors":@[]},@"theme":@"grove",@"environmentMeshKey":@"env",@"prototypeMeshes":@[],
    @"parts":@[@{@"id":@"env",@"bytes":[NSData dataWithBytes:triangle length:sizeof(triangle)]}],
    @"ui":@{@"version":@1,@"images":@[],@"referenceSize":@[@100,@100]}};}
int main(){@autoreleasepool {try {
    VRGameUIRuntime *ui=[VRGameUIRuntime new];NSMutableArray *sent=[NSMutableArray array];__block unsigned failures=0,prepared=0,worldPublishes=0;
    __block std::shared_ptr<VRGameUIPrepared> pixels;__block gameuiruntime::FramePtr ready;
    ui.send=^(NSDictionary *packet){[sent addObject:packet];};ui.failed=^(NSString *error){check(error.length>0,"failure has useful text");++failures;};
    ui.prepared=^(gameuiruntime::FramePtr f,std::shared_ptr<VRGameUIPrepared> p){check(NSThread.isMainThread,"prepared delivered on main");++prepared;ready=f;pixels=p;};
    VRRuntimeRender *world=[[VRRuntimeRender alloc] initWithUpload:^id(NSArray *parts,NSString **error){return [NSObject new];} release:^(id resources){} wait:^(void (^done)(BOOL,NSString *)){done(YES,nil);} publish:^{++worldPublishes;}];
    NSDictionary *packet=prepare();NSString *error=nil;
    for(NSString *key in @[@"visitEpoch",@"resourceRevision"]){NSMutableDictionary *missing=[packet mutableCopy];[missing removeObjectForKey:key];check(![ui prepare:missing width:100 height:100 error:&error]&&!ui.enabled,"missing UI identity returns error without Objective-C exception");[missing removeObjectForKey:@"ui"];check(![ui prepare:missing width:100 height:100 error:&error]&&!ui.enabled,"missing legacy identity returns error without Objective-C exception");}
    NSMutableDictionary *booleanRevision=[packet mutableCopy];booleanRevision[@"resourceRevision"]=@YES;check(![ui prepare:booleanRevision width:100 height:100 error:&error]&&!ui.enabled,"boolean identity revision is rejected");
    check([ui prepare:packet width:100 height:100 error:&error],"UI catalog prepared");
    check(ui.enabled&&ui.blocksGameplay&&[ui.viewportACK isEqual:@{@"width":@100,@"height":@100,@"revision":@1}],"catalog ACK is not display ready");
    check(!ui.ready&&[ui inputPausedForFocus:NO],"keyboard and focus events cannot unpause an unpresented UI");
    auto owner=[ui owner];check([ui prepare:packet width:100 height:100 error:&error]&&[ui owner].generation==owner.generation,"duplicate catalog keeps owner and sequence");
    NSMutableDictionary *changed=[packet mutableCopy];changed[@"ui"]=@{@"version":@1,@"images":@[],@"referenceSize":@[@200,@100]};
    check(![ui prepare:changed width:100 height:100 error:&error]&&[ui owner].generation==owner.generation,"changed catalog under same identity rejects without resetting current visit");
    NSMutableDictionary *worldCatalog=[packet mutableCopy];[worldCatalog removeObjectForKey:@"ui"];__block BOOL acknowledged=NO;
    check(![ui prepare:worldCatalog width:100 height:100 error:&error]&&ui.enabled&&[ui owner].generation==owner.generation,"same identity cannot remove UI presence");
    [world prepare:worldCatalog completion:^(BOOL ok,NSString *message){acknowledged=ok;}];check(acknowledged&&!world.hasPublishedFrame,"world catalog readiness is not publication");
    [ui pointerDownX:5 y:5];[ui pointerUpX:5 y:5];[ui intent:@"pause"];check(sent.count==0,"no command before a confirmed display");
    NSDictionary *first=frame(1);NSMutableDictionary *worldFirst=[first mutableCopy];[worldFirst removeObjectForKey:@"ui"];
    check([world validateFrame:worldFirst error:&error]==1&&!world.hasPublishedFrame,"world staging preserves prior publication");
    check([ui offer:first error:&error]==1,"first CPU frame accepted");check([ui offer:frame(2) error:&error]==1,"newer pending frame accepted without cancelling active");
    pump(^BOOL{return prepared==1;});check(ready->identity.frame==1&&pixels&&pixels->renderResources,"active frame finishes despite newer pending");
    check(gameuibudget::processLedger().snapshot().cpuBusy&&!world.hasPublishedFrame&&ui.blocksGameplay,"result retains admission and does not publish world or click token");
    check(!pixels->renderResources->pixels.empty()&&pixels->renderResources->plan->texts[0].text.find('\0')!=std::string::npos,"CoreText input preserves embedded NUL");
    bool ink=false,coverage=true;for(const auto &buffer:pixels->renderResources->pixels)for(size_t i=0;i<buffer.rgba.size();i+=4){auto a=buffer.rgba[i+3];coverage=coverage&&buffer.rgba[i]==a&&buffer.rgba[i+1]==a&&buffer.rgba[i+2]==a;ink=ink||a>0;}check(coverage,"text remains premultiplied white coverage");check(ink,"real CoreText produced coverage");
    check([world applyFrame:worldFirst error:&error]==1&&worldPublishes==1,"only promotion publishes validated world");
    auto firstReady=ready;[ui display:ready];check(!ui.blocksGameplay,"injected confirmed present enables UI");check(![ui inputPausedForFocus:NO]&&[ui inputPausedForFocus:YES],"confirmed UI resumes only when focused");[ui pointerDownX:5 y:5];
    pixels.reset();pump(^BOOL{return prepared==2;});check(ready->identity.frame==2,"latest pending begins after result consumed");
    [ui display:ready];[ui pointerUpX:5 y:5];check(sent.count==1&&[sent[0][@"command"][@"frame"] intValue]==1,"down token survives ordinary frame refresh");
    check(![ui display:firstReady]&&!ui.blocksGameplay,"late presentation callback cannot roll back a newer confirmed surface");
    NSDictionary *ack=@{@"type":@"runtimeUIAck",@"visitEpoch":@"visit",@"resourceRevision":@1,@"ack":@{@"seq":@1,@"visitEpoch":@"visit",@"status":@"applied",@"phase":@"playing"}};
    check([ui ack:ack error:&error]&&[ui ack:ack error:&error],"ordered ACK and exact duplicate accepted");
    [ui blockUntilFrame:3];check([ui display:ready]&&ui.blocksGameplay&&[ui inputPausedForFocus:NO],"old in-flight surface advances while resource barrier keeps input and rendering paused");
    pixels.reset();NSMutableDictionary *third=[frame(3) mutableCopy],*thirdUI=[third[@"ui"] mutableCopy];thirdUI[@"processedSeq"]=@1;third[@"ui"]=thirdUI;
    check([ui offer:third error:&error]==1,"resource barrier target accepted");pump(^BOOL{return prepared==3;});
    check([ui display:ready]&&!ui.blocksGameplay,"only replacement surface past barrier and ACK frontier rearms input");
    [ui pointerDownX:5 y:5];[ui resizeWidth:200 height:100];[ui pointerUpX:5 y:5];check(sent.count==2&&[sent[1][@"type"] isEqual:@"runtimeUIViewport"]&&[sent[1][@"viewportRevision"] intValue]==2,"resize cancels capture and sends ordered pixel viewport");
    check(![ui current:ready owner:owner]&&ui.blocksGameplay,"old result cannot be displayed after resize");
    check([ui prepare:packet width:200 height:100 error:&error]&&[ui.initialViewportACK isEqual:@{@"width":@100,@"height":@100,@"revision":@1}]&&[ui.viewportACK[@"revision"] intValue]==2,"duplicate prepare after resize preserves initial ACK independently of current viewport");
    pixels.reset();check([ui offer:frame(3) error:&error]==0,"old viewport frame ignored");
    NSMutableDictionary *fourth=[frame(4,2,200) mutableCopy],*fourthUI=[fourth[@"ui"] mutableCopy];fourthUI[@"processedSeq"]=@1;fourth[@"ui"]=fourthUI;
    check([ui offer:fourth error:&error]==1,"new viewport frame accepted with monotonic command frontier");[ui stop];pump(^BOOL{return !gameuibudget::processLedger().snapshot().cpuBusy;});
    check(!ui.enabled&&prepared==3,"close cancels active preparation without publishing stale result");
    auto other=gameuibudget::Owner{gameuischeduler::nextOwner(),1};auto t=gameuischeduler::processScheduler().request(other);auto admission=gameuischeduler::processScheduler().begin(t);check(bool(admission),"all result admission returned after close");admission.release();gameuischeduler::processScheduler().cancel(other);
    check([ui prepare:worldCatalog width:100 height:100 error:&error]&&!ui.enabled,"UI absent catalog preserves legacy path");
    check(![ui prepare:packet width:100 height:100 error:&error]&&!ui.enabled,"same identity cannot add UI presence");
    check(![ui inputPausedForFocus:NO],"UI absent input keeps legacy focus behavior");
    [ui stop];check([ui prepare:packet width:100 height:100 error:&error],"new owner can prepare modal fixture");
    NSMutableDictionary *modal=[frame(1) mutableCopy],*modalUI=[modal[@"ui"] mutableCopy],*modalProjection=[modalUI[@"projections"][0] mutableCopy];
    modalProjection[@"modal"]=@YES;modalUI[@"projections"]=@[modalProjection];modalUI[@"blocksGameplay"]=@YES;modal[@"ui"]=modalUI;
    check([ui offer:modal error:&error]==1,"modal HUD CPU frame accepted");pump(^BOOL{return prepared==4;});
    check([ui display:ready]&&ui.ready&&ui.blocksGameplay&&![ui inputPausedForFocus:NO],"presented modal HUD blocks keys without pausing world time");
    [ui stop];pixels.reset();pump(^BOOL{return !gameuibudget::processLedger().snapshot().cpuBusy;});
    [world clear];check(failures==0,"valid lifecycle emitted no error");
    printf("PASS %u Foundation UI runtime checks (CPU only; presentation injected)\n",checks);return 0;
}catch(const std::exception &e){fprintf(stderr,"FAIL %s\n",e.what());return 2;}}}
