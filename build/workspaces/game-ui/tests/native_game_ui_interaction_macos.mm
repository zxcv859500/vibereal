// Foundation/CoreText-linked CPU integration only. No NSApplication, window,
// graphics device, network, provider or credential access.
#import "../native/desktop/macos/GameUIDraft.h"
#import "../native/desktop/macos/GameUIRaster.h"
#include "../native/desktop/shared/game_ui_interaction.hpp"
#include <cmath>
#include <cstdio>

static unsigned checks=0;
static void check(bool value,const char *name) {if(!value){fprintf(stderr,"FAIL %s\n",name);exit(1);}++checks;}
static NSDictionary *object(const gameuipaint::Json &value) {
    auto bytes=value.dump();return [NSJSONSerialization JSONObjectWithData:[NSData dataWithBytes:bytes.data() length:bytes.size()] options:0 error:nil];
}
static NSDictionary *state(NSDictionary *screen,NSString *revision) {
    return @{@"type":@"state",@"projectRevision":revision,@"playing":@NO,@"levels":@[],@"gameUI":@{@"version":@1,@"referenceSize":@[@1280,@720],@"images":@[],@"screens":@[screen]}};
}
int main() {@autoreleasepool {
    NSMutableDictionary *screen=VRGameUICopy(VRGameUINewScreen(@"hud",@[@1280,@720]));
    NSMutableDictionary *node=VRGameUICopy(VRGameUINewNode(@"text",screen[@"root"],@[@1280,@720],nil));
    NSString *nodeID=node[@"id"];
    node[@"rect"][@"position"]=@[@40.125,@50.25];node[@"rect"][@"size"]=@[@240,@64];
    unichar chars[]={0xAC00,0,0xB098};node[@"text"]=[NSString stringWithCharacters:chars length:3];node[@"enabled"]=@NO;
    [screen[@"nodes"] addObject:node];
    NSDictionary *projection=@{@"screenId":screen[@"id"],@"width":@1280,@"height":@720,@"scale":@1,@"nodes":@[
        @{@"id":screen[@"root"],@"parent":@"",@"type":@"container",@"visible":@YES,@"rect":@[@0,@0,@1280,@720],@"clip":@[@0,@0,@1280,@720]},
        @{@"id":nodeID,@"parent":screen[@"root"],@"type":@"text",@"visible":@YES,@"rect":@[@40.125,@50.25,@240,@64],@"clip":@[@0,@0,@1280,@720]}]};
    const auto before=VRGameUIJSON(screen);gameuiedit::Interaction edit;
    edit.install(before,VRGameUIJSON(projection),{2560,1440,2},[screen[@"root"] UTF8String]);
    check(edit.begin(300,160),"body begins gesture on disabled decorative text");
    check(edit.selected()==nodeID.UTF8String,"reverse paint editor pick");
    edit.move(320,180);check(edit.active()&&edit.moved(),"gesture active ghost");
    check(edit.snapshot()==before,"moving does not mutate source snapshot");
    const auto after=edit.finish(320,180);check(after.is_object(),"release returns one changed screen");
    check(after["nodes"][1]["rect"]["position"]==gameuipaint::Json::array({50.125,60.25}),"physical total delta to authored coordinates");
    check(after["nodes"][1]["text"]==before["nodes"][1]["text"],"embedded NUL text preserved in core");
    check(after["nodes"][1]["enabled"].is_boolean()&&!after["nodes"][1]["enabled"].get<bool>(),"false remains JSON boolean");
    NSDictionary *candidate=object(after);check([candidate[@"nodes"][1][@"text"] isEqual:node[@"text"]],"UTF-8 JSON bridge retains embedded NUL");
    check(CFGetTypeID((__bridge CFTypeRef)candidate[@"modal"])==CFBooleanGetTypeID(),"modal remains CFBoolean");
    VRGameUIDraft *draft=[[VRGameUIDraft alloc] initWithState:state(screen,@"r1")];
    check(!draft.dirty,"loaded initial screen clean");NSString *issue=nil;
    check([draft acceptCanvasScreen:candidate replacing:screen projectRevision:@"r1" error:&issue],"actual local commit accepted");
    check(draft.dirty&&!draft.pending,"local commit dirty without host command");
    check([draft.library[@"screens"][0] isEqual:screen],"saved library unchanged");
    check([draft.screen isEqual:candidate],"draft matches complete candidate");
    gameuiedit::History history;check(history.push(before,after),"history accepted after local draft commit");
    check(history.canUndo(VRGameUIJSON(draft.screen)),"history snapshot matches current draft");
    auto undone=history.undo(VRGameUIJSON(draft.screen));
    check([draft acceptCanvasScreen:object(undone) replacing:candidate projectRevision:@"r1" error:&issue],"undo can commit without GPU Ready");
    history.acceptUndo(undone);check(!draft.dirty&&history.canRedo(VRGameUIJSON(draft.screen)),"undo returns to clean saved screen");
    auto redone=history.redo(VRGameUIJSON(draft.screen));
    check([draft acceptCanvasScreen:object(redone) replacing:screen projectRevision:@"r1" error:&issue],"redo local commit accepted");
    history.acceptRedo(redone);check(draft.dirty&&history.canUndo(VRGameUIJSON(draft.screen)),"redo history cursor advances only after acceptance");
    NSDictionary *request=[draft beginCommand:@{@"type":@"gameUIScreenSet",@"screen":draft.screen,@"mode":@"replace"} error:&issue];
    check(request&&draft.pending,"explicit screen save enters pending");
    check(![draft acceptCanvasScreen:screen replacing:candidate projectRevision:@"r1" error:&issue]&&[draft.screen isEqual:candidate],"pending save rejects local mutation unchanged");
    NSMutableDictionary *saved=[state(candidate,@"r2") mutableCopy];
    saved[@"gameUIReceipt"]=@{@"requestId":request[@"uiRequestId"],@"type":@"gameUIScreenSet",@"projectRevision":@"r2",@"screenId":screen[@"id"]};
    check([draft receive:saved]&&!draft.pending&&!draft.dirty,"correlated save receipt establishes clean saved candidate");
    check(history.canUndo(VRGameUIJSON(draft.screen)),"same screen save retains compatible local history");
    check([draft acceptCanvasScreen:screen replacing:candidate projectRevision:@"r2" error:&issue]&&draft.dirty,"undo after save creates unsaved draft");
    check([draft.library[@"screens"][0] isEqual:candidate],"undo after save leaves persisted library intact");
    check(![draft acceptCanvasScreen:candidate replacing:screen projectRevision:@"r1" error:&issue]&&[draft.screen isEqual:screen],"old project revision rejected unchanged");
    NSMutableDictionary *form=VRGameUICopy(screen);form[@"name"]=@"폼 변경";[draft replaceScreen:form];
    check(![draft acceptCanvasScreen:candidate replacing:screen projectRevision:@"r2" error:&issue]&&[draft.screen isEqual:form],"concurrent form snapshot prevents stale rect overwrite");
    NSMutableDictionary *wrong=VRGameUICopy(candidate);wrong[@"id"]=@"other";
    check(![draft acceptCanvasScreen:wrong replacing:form projectRevision:@"r2" error:&issue]&&[draft.screen isEqual:form],"cross-screen candidate rejected");
    [draft receive:state(candidate,@"r3")];
    check(draft.stale&&![draft acceptCanvasScreen:candidate replacing:form projectRevision:@"r3" error:&issue]&&[draft.screen isEqual:form],"external revision marks stale and preserves form draft");
    VRGameUIDraft *playing=[[VRGameUIDraft alloc] initWithState:state(screen,@"r1")];NSMutableDictionary *play=[state(screen,@"r1") mutableCopy];play[@"playing"]=@YES;[playing receive:play];
    check(![playing acceptCanvasScreen:candidate replacing:screen projectRevision:@"r1" error:&issue]&&[playing.screen isEqual:screen],"play state blocks local commit");
    VRGameUIDraft *offline=[[VRGameUIDraft alloc] initWithState:state(screen,@"r1")];[offline receive:@{@"type":@"connectionError"}];
    check(![offline acceptCanvasScreen:candidate replacing:screen projectRevision:@"r1" error:&issue]&&[offline.screen isEqual:screen],"disconnect blocks local commit");
    edit.install(before,VRGameUIJSON(projection),{2560,1440,2},nodeID.UTF8String);edit.begin(300,160);edit.move(320,180);edit.cancel();
    check(edit.finish(320,180).is_null()&&edit.snapshot()==before,"cancel has no draft candidate");
    edit.begin(300,160);check(edit.finish(306,160).is_null(),"exact three DIP remains click");
    edit.begin(300,160);check(edit.finish(1000000,160).is_null()&&!edit.valid(),"out-of-range release rejects without clamp");
    history.clear();check(!history.canUndo(after)&&!history.canRedo(before),"unrelated edit clears canvas-only history");
    printf("{\"passed\":%u,\"failed\":0,\"environment\":\"Foundation-only CPU; no GUI/GPU\"}\n",checks);
    return 0;
}}
