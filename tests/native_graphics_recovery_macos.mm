// Foundation only: production recovery policy plus catalog transaction bridge.
// Device recreation and transport sends are injected; no AppKit/GPU context.
#import "../native/desktop/macos/GraphicsRecovery.h"
#import "../native/desktop/macos/RuntimeRender.h"
#import <OpenGL/gl3.h>
#include <cstdio>
#include <cstdlib>
static NSUInteger checks=0;
static void check(BOOL ok,const char *why){++checks;if(!ok){fprintf(stderr,"FAIL %s\n",why);exit(2);}}
static NSDictionary *prepare(NSUInteger revision) {
    const float triangle[]={-1,0,0,1,0,0,1,0,0,0,1,0,0,1,0,0,0,1};
    return @{@"type":@"runtimePrepare",@"visitEpoch":[NSString stringWithFormat:@"visit%lu",(unsigned long)revision],@"resourceRevision":@(revision),
        @"registryConfig":@{@"session":@"session",@"levelId":@"level",@"catalog":@[],@"actors":@[]},@"theme":@"grove",
        @"environmentMeshKey":@"env",@"prototypeMeshes":@[],@"parts":@[@{@"id":@"env",@"bytes":[NSData dataWithBytes:triangle length:sizeof(triangle)]}]};
}
static void next(NSMutableArray *jobs){check(jobs.count>0,"recovery scheduled");void(^job)(void)=jobs[0];[jobs removeObjectAtIndex:0];job();}
int main(){@autoreleasepool{
    check(VRGraphicsFenceAllowsRecreation(GL_ALREADY_SIGNALED),"already-signaled GL fence permits recreation");
    check(VRGraphicsFenceAllowsRecreation(GL_CONDITION_SATISFIED),"completed GL fence permits recreation");
    check(!VRGraphicsFenceAllowsRecreation(GL_TIMEOUT_EXPIRED),"pending GL fence blocks recreation");
    check(!VRGraphicsFenceAllowsRecreation(GL_WAIT_FAILED),"failed GL query is not completion evidence");
    check(!VRGraphicsFenceAllowsRecreation(0xdead),"unknown GL query result blocks recreation");
    NSMutableArray *jobs=[NSMutableArray array],*events=[NSMutableArray array],*delays=[NSMutableArray array];
    __block BOOL recreateOK=YES;
    __block NSUInteger recreations=0;
    void(^schedule)(NSTimeInterval,void(^)(void))=^(NSTimeInterval delay,void(^job)(void)){[delays addObject:@(delay)];[jobs addObject:[job copy]];};
    VRGraphicsRecovery *editor=[[VRGraphicsRecovery alloc] initAutomatic:YES recover:^BOOL(NSString **error){
        ++recreations;[events addObject:@"recreate"];if(!recreateOK&&error)*error=@"injected device failure";return recreateOK;
    } ready:^{[events addObject:@"ready"];} restart:^{[events addObject:@"playGame"];} stop:^{[events addObject:@"stop"];}
      status:^(NSString *message){check(message.length>0,"failure explained");} schedule:schedule];
    [editor didFail:@"initial legacy mesh failed before the first state"];
    check(jobs.count==0&&[events isEqual:@[@"stop"]],"unknown host state requires stop and authoritative idle confirmation");
    editor.playing=YES;[editor didFail:@"draw failed"];[editor didFail:@"duplicate device failure"];
    check(jobs.count==0&&[events isEqual:@[@"stop"]],"failure stops once and waits authoritative false state");
    editor.playing=NO;editor.playing=NO;check(jobs.count==1,"duplicate idle states coalesce recovery");next(jobs);
    check(!editor.faulted&&[events isEqual:@[@"stop",@"recreate",@"ready"]],"idle editor recreates then resyncs without playing");
    [events removeAllObjects];recreateOK=NO;[editor didFail:@"known idle legacy upload fault before delayed playing state"];
    check(jobs.count==0&&[events isEqual:@[@"stop"]],"known idle before new play still requires a fresh stop response");
    editor.playing=NO;[editor didFail:@"cached legacy upload also failed"];
    check(jobs.count==1&&[events isEqual:@[@"stop"]],"cached legacy failure after false state does not create a stop feedback loop");
    next(jobs);
    check(editor.faulted&&jobs.count==1&&[delays.lastObject doubleValue]==1&&[events isEqual:@[@"stop",@"recreate"]],"failed recreation emits no ready and schedules bounded retry");
    recreateOK=YES;next(jobs);check(!editor.faulted&&[events.lastObject isEqual:@"ready"],"successful retry resyncs");
    [editor didFail:@"stale scheduled fault"];editor.playing=NO;editor.playing=YES;next(jobs);
    check(editor.faulted&&jobs.count==0,"playing state cancels scheduled idle recreation");
    editor.playing=NO;[editor close];next(jobs);NSUInteger closedCount=recreations;
    [editor didFail:@"closed"];[editor requestRestart];check(recreations==closedCount&&jobs.count==0,"closed transport cancels all future work");

    [events removeAllObjects];
    VRGraphicsRecovery *player=[[VRGraphicsRecovery alloc] initAutomatic:NO recover:^BOOL(NSString **error){
        [events addObject:@"recreate"];if(!recreateOK&&error)*error=@"injected failure";return recreateOK;
    } ready:^{[events addObject:@"ready"];} restart:^{[events addObject:@"playGame"];} stop:^{[events addObject:@"stop"];}
      status:^(NSString *message){} schedule:schedule];
    player.playing=YES;[player didFail:@"prepare failed while view hidden"];player.playing=NO;
    check(jobs.count==0&&[events isEqual:@[@"stop"]],"hidden prepare failure never automatically restarts player");
    [player requestRestart];next(jobs);
    check([events isEqual:@[@"stop",@"recreate",@"ready",@"playGame"]],"explicit player restart recreates and sends ready before playGame");
    [events removeAllObjects];player.playing=NO;[player didFail:@"legacy no token failure before delayed playing state"];
    player.playing=YES;[player requestRestart];[player requestRestart];
    check(jobs.count==0&&[events isEqual:@[@"stop",@"stop"]],"delayed playing state requires stop and early repeated user intent stays queued");
    player.playing=NO;next(jobs);check([events isEqual:@[@"stop",@"stop",@"recreate",@"ready",@"playGame"]],"queued user intent starts exactly once after stop");
    [events removeAllObjects];player.playing=NO;recreateOK=NO;[player didFail:@"device lost"];[player requestRestart];
    check(jobs.count==0,"known idle player still waits for fresh false state");player.playing=NO;next(jobs);
    check(player.faulted&&jobs.count==0&&[events isEqual:@[@"stop",@"recreate"]],"failed player recovery never schedules a future automatic game restart");
    recreateOK=YES;[player requestRestart];next(jobs);check([events isEqual:@[@"stop",@"recreate",@"recreate",@"ready",@"playGame"]],"new explicit intent retries failed device");
    [events removeAllObjects];[player requestRestart];check([events isEqual:@[@"playGame"]],"healthy user restart preserves normal path");
    [player close];

    // Integrate the production catalog bridge: malformed packets never reach
    // the device callback; actual allocation failure consumes its revision;
    // recreation clears resources but keeps the same bridge/IPC frontier.
    __block VRRuntimeRender *runtime=nil;
    __block VRGraphicsRecovery *integrated=nil;
    __block BOOL failGPU=NO;
    __block NSUInteger uploads=0,failedACK=0,readyCount=0,live=0;
    integrated=[[VRGraphicsRecovery alloc] initAutomatic:YES recover:^BOOL(NSString **error){
        [runtime clear];failGPU=NO;return YES;
    } ready:^{readyCount++;} restart:nil stop:^{} status:^(NSString *message){} schedule:schedule];
    runtime=[[VRRuntimeRender alloc] initWithUpload:^id(NSArray *parts,NSString **error){
        uploads++;if(failGPU){if(error)*error=@"injected allocation failure";[integrated didFail:@"allocation failed"];return nil;}
        live++;return [NSObject new];
    } release:^(id resources){check(live>0,"resource released once");live--;}
      wait:^(void(^ready)(BOOL,NSString *)){ready(YES,nil);} publish:^{}];
    void(^ack)(BOOL,NSString *)=^(BOOL ok,NSString *message){if(!ok)failedACK++;};
    integrated.playing=YES;
    NSMutableDictionary *invalid=[prepare(1) mutableCopy];invalid[@"unexpected"]=@YES;[runtime prepare:invalid completion:ack];
    check(failedACK==1&&uploads==0&&!integrated.faulted&&jobs.count==0,"validation failure has no driver fault or recreation");
    failGPU=YES;[runtime prepare:prepare(2) completion:ack];
    check(failedACK==2&&uploads==1&&integrated.faulted&&jobs.count==0,"actual prepare allocation failure signals recovery while stopped state is pending");
    integrated.playing=NO;next(jobs);
    check(readyCount==1&&!integrated.faulted&&live==0,"same-IPC resource reset precedes ready");
    [runtime prepare:prepare(2) completion:ack];
    check(failedACK==3&&uploads==1&&!integrated.faulted,"device reset preserves global resource revision frontier");
    [runtime prepare:prepare(3) completion:ack];
    check(uploads==2&&live==1,"new revision uploads after same-IPC recovery");
    [runtime clear];[integrated close];runtime=nil;integrated=nil;
    check(live==0,"all injected resources released");
    printf("PASS %lu Foundation recovery checks: hidden prepare, validation separation, editor resync, explicit player restart, stale jobs, retries and same-IPC high-water preservation; no GPU execution\n",(unsigned long)checks);
}}
