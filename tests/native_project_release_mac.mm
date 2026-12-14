#import <Foundation/Foundation.h>
#import "../native/desktop/macos/ProjectReleaseDraft.h"
static unsigned checks;
static void check(BOOL yes,NSString *why){checks++;if(!yes)@throw [NSException exceptionWithName:@"Check" reason:why userInfo:nil];}
static NSDictionary *state(void){return @{@"type":@"state",@"projectRevision":@"r1",@"playing":@NO,@"gameRelease":@{@"configured":@NO,@"title":@"",@"effectiveTitle":@"한글 이름",@"versionString":@"1.0.0",@"build":@1,@"windowPreset":@0,@"icon":@{@"present":@NO,@"width":@0,@"height":@0,@"bytes":@0,@"sha256":@""},@"support":@{@"fileFormat":@14}}};}
int main(){@autoreleasepool{@try{
    VRProjectReleaseDraft *draft=[[VRProjectReleaseDraft alloc] initWithState:state()];check(draft.canSave&&!draft.dirty,@"initial metadata");NSString *error=nil;NSDictionary *request=[draft begin:&error];check(request&&!error&&[request[@"build"] isKindOfClass:NSNumber.class]&&[request[@"build"] integerValue]==1&&[request[@"windowPreset"] integerValue]==0,@"request bridge");
    NSMutableDictionary *reply=[state() mutableCopy];reply[@"gameReleaseReceipt"]=@{@"requestId":request[@"releaseRequestId"],@"type":request[@"type"],@"projectRevision":@"r1"};check([draft receive:reply]&&!draft.pending&&!draft.dirty,@"no-op exact ACK");
    check([draft updateTitle:@"한글😀" version:@"2.3.4" build:@"9999"]&&[draft updateWindowPreset:3],@"Unicode field bridge");request=[draft begin:&error];check([request[@"title"] isEqual:@"한글😀"]&&[request[@"build"] integerValue]==9999&&[request[@"windowPreset"] integerValue]==3,@"Unicode/numeric/window request preservation");
    [draft receive:@{@"type":@"notice",@"releaseRequestId":request[@"releaseRequestId"],@"message":@"디스크 오류"}];check(!draft.pending&&[draft.title isEqual:@"한글😀"]&&draft.dirty,@"failed ACK lost fields");
    [draft restoreDefaults];request=[draft begin:&error];check([request[@"type"] isEqual:@"projectReleaseReset"]&&request.count==3,@"reset exact shape");[draft fail:@"reset cancelled"];
    check([draft chooseIcon:@"/tmp/한글 폴더/아이콘.png" error:&error],@"path bridge");request=[draft begin:&error];check([request[@"iconPath"] isEqual:@"/tmp/한글 폴더/아이콘.png"]&&[request[@"iconAction"] isEqual:@"import"],@"PNG path preservation");[draft fail:@"cancelled"];
    unichar nulChars[]={'a',0,'b'};NSString *nul=[NSString stringWithCharacters:nulChars length:3];check([draft updateTitle:nul version:@"1.0.0" build:@"1"],@"NUL was silently truncated by bridge");check(![draft begin:&error]&&[draft.title length]==3,@"NUL accepted or discarded");
    for(id bad in @[@1.0,@YES,@"1",NSNull.null]){NSMutableDictionary *s=[state() mutableCopy],*release=[s[@"gameRelease"] mutableCopy];release[@"build"]=bad;s[@"gameRelease"]=release;VRProjectReleaseDraft *x=[[VRProjectReleaseDraft alloc] initWithState:s];check(!x.supported&&!x.canSave,@"bridge repaired malformed build type");}
    for(id bad in @[@1.0,@YES,@"1",NSNull.null,@4]){NSMutableDictionary *s=[state() mutableCopy],*release=[s[@"gameRelease"] mutableCopy];release[@"windowPreset"]=bad;s[@"gameRelease"]=release;VRProjectReleaseDraft *x=[[VRProjectReleaseDraft alloc] initWithState:s];check(!x.supported&&!x.canSave,@"bridge repaired malformed window default type/value");}
    [draft updateTitle:@" original" version:@"1.0.0" build:@"1"];check(![draft begin:&error]&&[draft.title isEqual:@" original"],@"title implicitly trimmed");
    [draft updateTitle:@"보존" version:@"1.0.0" build:@"1"];[draft receive:@{@"type":@"connectionError",@"message":@"closed"}];check(draft.disconnected&&[draft.title isEqual:@"보존"]&&!draft.canSave,@"disconnect bridge");
    printf("PASS %u Foundation release adapter checks\n",checks);return 0;
}@catch(NSException *e){fprintf(stderr,"FAIL after %u: %s\n",checks,e.reason.UTF8String);return 1;}}}
