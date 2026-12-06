// Foundation-only transaction bridge test. Uploads use opaque CPU stand-ins;
// this does not create an application, a GPU context or assert rendered pixels.
#import "../native/desktop/macos/RuntimeRender.h"
#include <cstdio>
#include <cstdlib>
static void check(BOOL ok, const char *why) { if (!ok) { fprintf(stderr,"FAIL %s\n",why); exit(2); } }
static NSDictionary *prepare(NSString *epoch, NSUInteger revision, NSString *theme=@"grove") {
    const float triangle[] = {-1,0,0,1,0,0, 1,0,0,0,1,0, 0,1,0,0,0,1};
    return @{@"type":@"runtimePrepare", @"visitEpoch":epoch, @"resourceRevision":@(revision),
      @"registryConfig":@{@"session":@"session",@"levelId":@"level",@"catalog":@[],@"actors":@[]},
      @"theme":theme,@"environmentMeshKey":@"env",@"prototypeMeshes":@[],
      @"parts":@[@{@"id":@"env",@"bytes":[NSData dataWithBytes:triangle length:sizeof(triangle)]}]};
}
static NSDictionary *frame(NSString *epoch, NSUInteger revision) {
    return @{@"visitEpoch":epoch,@"resourceRevision":@(revision),@"poses":@[],@"hidden":@[],@"playTime":@0,
      @"registry":@{@"session":@"session",@"levelId":@"level",@"revision":@0,@"nextGeneration":@1,@"actors":@[]},
      @"camera":@{@"controller":NSNull.null,@"focus":@[@0,@0,@0]},
      @"status":@{@"mode":@"play",@"collected":@0,@"goal":@0,@"remaining":NSNull.null,@"message":@""}};
}
int main() {
    @autoreleasepool {
        NSMutableArray *waits=[NSMutableArray array];
        NSMutableSet *live=[NSMutableSet set];
        __block NSUInteger uploads=0,acks=0,failures=0,publishes=0,maximum=0;
        __block BOOL failUpload=NO,failWait=NO;
        VRRuntimeRender *runtime=[[VRRuntimeRender alloc]
          initWithUpload:^id(NSArray *parts, NSString **error) {
            if(failUpload){if(error)*error=@"injected upload failure";return nil;}
            check(parts.count==1,"upload owns exact decoded resource set");
            NSObject *bundle=[NSObject new];[live addObject:bundle];uploads++;maximum=MAX(maximum,live.count);
            return bundle;
          } release:^(id bundle) {check([live containsObject:bundle],"release exactly once");[live removeObject:bundle];}
          wait:^(void (^ready)(BOOL,NSString *)){[waits addObject:[ready copy]];}
          publish:^{publishes++;}];
        void (^ack)(BOOL,NSString *)=^(BOOL ok,NSString *why){acks++;if(!ok){failures++;check(why.length>0,"failure message");}};
        void (^drain)(void)=^{while(waits.count){void (^job)(BOOL,NSString *)=waits[0];[waits removeObjectAtIndex:0];job(!failWait,failWait?@"injected retirement failure":nil);}};
        NSString *error=nil;
        [runtime prepare:prepare(@"a",1) completion:ack];
        check(runtime.hasCatalog&&!runtime.hasPublishedFrame&&acks==0&&uploads==0,"deferred GPU preparation is not ready or published");
        [runtime prepare:prepare(@"a",1) completion:ack];
        check(waits.count==1&&acks==0,"exact in-flight duplicate shares original preparation");
        check([runtime applyFrame:frame(@"a",1) error:&error]==0,"frame before GPU readiness ignored");
        drain();check(uploads==1&&acks==1&&!runtime.hasPublishedFrame,"ACK after preparation only");
        check([runtime applyFrame:frame(@"a",1) error:&error]==1,"zero-actor full frame accepted");
        check(runtime.draws.count==1&&runtime.hasPublishedFrame&&[runtime.theme isEqual:@"grove"],"environment and empty-registry publication");
        id original=runtime.resources;
        [runtime prepare:prepare(@"a",1) completion:ack];
        check(acks==2&&uploads==1,"published exact duplicate reACK without upload");
        [runtime prepare:prepare(@"b",2,@"dusk") completion:ack];
        [runtime prepare:prepare(@"c",3,@"frost") completion:ack];
        check(runtime.resources==original&&[runtime.theme isEqual:@"grove"],"staging keeps published geometry and theme");
        drain();check(uploads==2&&acks==3&&live.count==2,"superseded deferred upload never allocates a third bundle");
        check([runtime applyFrame:frame(@"c",99) error:&error]==-1&&runtime.resources==original,"wrong resource revision preserves publication");
        NSMutableDictionary *old=[frame(@"a",999) mutableCopy];old[@"poses"]=NSNull.null;
        check([runtime applyFrame:old error:&error]==0&&runtime.resources==original,"old epoch ignored before malformed old body");
        check([runtime applyFrame:frame(@"c",3) error:&error]==1&&live.count==1&&[runtime.theme isEqual:@"frost"],"matching frame atomically swaps and releases old bundle");
        check([runtime cancel:@{@"type":@"runtimeCancel",@"visitEpoch":@"c",@"resourceRevision":@3} error:&error],"cancel accepted");
        check([runtime applyFrame:frame(@"c",3) error:&error]==0&&runtime.hasPublishedFrame,"cancel closes gate and preserves last image");
        [runtime prepare:prepare(@"a",1) completion:ack];check(failures==1,"old prepare cannot reopen cancelled visit");
        [runtime prepare:prepare(@"c",3) completion:ack];check(failures==2,"cancelled token cannot reopen itself");
        id published=runtime.resources;
        failUpload=YES;[runtime prepare:prepare(@"d",4) completion:ack];drain();
        check(failures==3&&runtime.resources==published&&live.count==1,"upload failure preserves publication and frees stage");
        failUpload=NO;
        NSMutableDictionary *bad=[prepare(@"e",5) mutableCopy];bad[@"extra"]=@YES;
        [runtime prepare:bad completion:ack];check(failures==4,"semantic prepare failure reported");
        [runtime prepare:prepare(@"e",5) completion:ack];check(failures==5,"failed prepare consumes revision");
        [runtime prepare:prepare(@"f",6) completion:ack];drain();
        check([runtime applyFrame:frame(@"f",6) error:&error]==1,"new revision recovers after rejected preparation");
        [runtime clear];check(!runtime.hasCatalog&&!runtime.hasPublishedFrame&&live.count==0,"legacy replacement clears runtime resources");
        [runtime prepare:prepare(@"g",5) completion:ack];check(failures==6,"legacy clear retains connection high-water mark");
        [runtime prepare:prepare(@"h",7) completion:ack];
        [runtime invalidate];drain();
        check(live.count==0&&!runtime.hasCatalog,"invalidation prevents deferred upload and ACK");
        check(maximum==2&&publishes==3,"active plus staged resource count stays at two");
        [runtime prepare:prepare(@"i",8) completion:ack];drain();
        check([runtime applyFrame:frame(@"i",8) error:&error]==1,"prepare after cancelled stage");
        published=runtime.resources;
        NSUInteger beforeUploads=uploads,beforeFailures=failures;
        failWait=YES;[runtime prepare:prepare(@"j",9) completion:ack];drain();failWait=NO;
        check(uploads==beforeUploads&&failures==beforeFailures+1&&runtime.resources==published,"retirement failure rejects ACK before GPU allocation and keeps publication");
        [runtime prepare:prepare(@"j",9) completion:ack];
        check(failures==beforeFailures+2,"retirement failure consumes revision");
        __block id legacy=nil;
        __block NSUInteger legacyCompletions=0;
        void (^legacyDone)(id,NSString *)=^(id resources,NSString *why){legacyCompletions++;legacy=resources;check(resources!=nil&&!why,"legacy upload succeeded");};
        NSArray *parts=prepare(@"unused",1)[@"parts"];
        [runtime installLegacyParts:parts completion:legacyDone];
        [runtime invalidate];
        check([runtime cancel:@{@"type":@"runtimeCancel",@"visitEpoch":@"i",@"resourceRevision":@8} error:&error],"stale cancel while legacy restoration waits");
        drain();
        check(legacyCompletions==1&&legacy&&!runtime.hasCatalog&&live.count==1,"mesh then state false preserves delayed legacy restoration");
        [live removeObject:legacy];legacy=nil;
        [runtime installLegacyParts:parts completion:legacyDone];
        [runtime prepare:prepare(@"k",10) completion:ack];drain();
        check(legacyCompletions==1&&live.count==1,"new runtime prepare replaces delayed legacy upload");
        check([runtime applyFrame:frame(@"k",10) error:&error]==1,"replacement runtime frame publishes");
        [runtime installLegacyParts:parts completion:legacyDone];
        [runtime invalidateAll];drain();
        check(legacyCompletions==1&&runtime.hasPublishedFrame&&live.count==1,"connection shutdown cancels pending legacy but preserves last published resource");
        [runtime clear];
        check(live.count==0&&maximum==2,"final cleanup releases every resource with at most two live bundles");
        printf("PASS Foundation runtime catalog async prepare, duplicate, zero actors, atomic publication, cancellation, retirement failure, delayed legacy restore, shutdown and two-bundle lifetime\n");
    }
}
