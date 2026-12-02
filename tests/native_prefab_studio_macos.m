// Real Studio controls -> desktop pipe -> engine, driven by the Python companion.
#import "../native/desktop/macos/StudioInternal.h"
#include <signal.h>
@interface Studio (PrefabIntegration)
- (void)receive:(NSDictionary *)packet;
- (void)apply:(id)sender;
- (void)play:(id)sender;
- (void)plan:(id)sender;
- (void)undo:(id)sender;
- (void)redo:(id)sender;
@end
@interface NSObject (PrefabIntegrationForms)
- (void)edit:(id)sender;
- (void)all:(id)sender;
@end
static void check(BOOL ok,const char *reason){if(!ok){fprintf(stderr,"FAIL %s\n",reason);exit(2);}}
static void choose(NSPopUpButton *menu,id value){NSInteger i=[menu indexOfItemWithRepresentedObject:value];check(i>=0,"native choice present");[menu selectItemAtIndex:i];if(menu.action)[menu sendAction:menu.action to:menu.target];}
static NSDictionary *row(NSArray *rows,NSString *identifier){return VRBehaviorDescriptor(rows,identifier);}
static NSString *artifactDirectory,*projectDirectory,*requestedBackend;
@interface PrefabIntegrationDriver : Studio
@end
@implementation PrefabIntegrationDriver {
    NSInteger _stage;
    NSString *_sourceID,*_firstInstanceID,*_placedID,*_placedRoot,*_bindRevision,*_playRevision;
    NSDictionary *_firstBindings,*_placedBindings;
    NSData *_beforePlay;
    BOOL _pixels;
    VRBehaviorWindow *_rejectedEditor;
}
- (HostBridge *)host{return [self valueForKey:@"_host"];}
- (VRViewport *)viewport{return [self valueForKey:@"_viewport"];}
- (VRBehaviorWindow *)editor{return [self valueForKey:@"prefabEditor"];}
- (void)later:(void (^)(void))work {dispatch_after(dispatch_time(DISPATCH_TIME_NOW,.25*NSEC_PER_SEC),dispatch_get_main_queue(),work);}
- (void)stage:(NSInteger)value {_stage=value;fprintf(stderr,"STAGE %ld\n",(long)value);}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [super applicationDidFinishLaunching:note];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,100*NSEC_PER_SEC),dispatch_get_main_queue(),^{fprintf(stderr,"FAIL prefab integration timeout at %ld\n",(long)self->_stage);exit(2);});
}
- (void)console:(NSString *)text {[(NSTextField *)[self valueForKey:@"prompt"] setStringValue:text];[self plan:nil];}
- (void)submit:(VRBehaviorWindow *)editor {check(editor!=nil,"native prefab form opened");NSString *error;check([editor draftWithError:&error]!=nil,error.UTF8String ?: "valid prefab draft");[editor applyDraft:nil];check(editor.pending,"request submitted through form");}
- (void)changeColor:(NSString *)color {NSDictionary *fields=[self valueForKey:@"fields"];check(fields[@"color"]!=nil,"inspector color field exists");[fields[@"color"] setStringValue:color];[self apply:nil];}
- (void)sourceColor:(NSString *)color {
    [self editSelectedPrefab:nil];VRBehaviorWindow *editor=self.editor;check([editor isKindOfClass:VRPrefabEditor.class],"source editor opened");
    NSPopUpButton *list=[editor valueForKey:@"list"];[list selectItemAtIndex:0];[editor edit:nil];VRBehaviorWindow *child=[editor valueForKey:@"child"];
    [[(VRBehaviorForm *)[child valueForKey:@"form"] controlForKey:@"color"] setStringValue:color];[child applyDraft:nil];
    [self later:^{[self submit:editor];}];
}
- (void)level:(NSString *)identifier {choose([self valueForKey:@"levelSwitch"],identifier);}
- (NSEvent *)key:(NSEventType)type {return [NSEvent keyEventWithType:type location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:[[self valueForKey:@"window"] windowNumber] context:nil characters:@"e" charactersIgnoringModifiers:@"e" isARepeat:NO keyCode:14];}
- (void)tap { [self.viewport keyDown:[self key:NSEventTypeKeyDown]];dispatch_after(dispatch_time(DISPATCH_TIME_NOW,.08*NSEC_PER_SEC),dispatch_get_main_queue(),^{[self.viewport keyUp:[self key:NSEventTypeKeyUp]];}); }
- (NSData *)saved {NSData *data=[NSData dataWithContentsOfFile:[projectDirectory stringByAppendingPathComponent:@"project.json"]];check(data!=nil,"autosave project exists");return data;}
- (void)receive:(NSDictionary *)packet {
    [super receive:packet];NSString *type=packet[@"type"];
    if([type isEqual:@"connectionError"]){fprintf(stderr,"FAIL connection %s\n",[packet.description UTF8String]);exit(2);}
    if([type isEqual:@"notice"] && ![packet[@"pending"] boolValue]) {
        fprintf(stderr,"NOTICE stage %ld: %s\n",(long)_stage,[packet[@"message"] UTF8String]);
        if(_stage==23 && packet[@"prefabRequestId"]){check([packet[@"message"] containsString:@"인스턴스"],"host rejected used source deletion, not malformed request");check(self.editor==_rejectedEditor && !self.editor.pending,"host rejection keeps same editable deletion draft");[self stage:24];[(NSButton *)[self.editor valueForKey:@"unpack"] setState:NSControlStateValueOn];[self later:^{[self submit:self.editor];}];}
        return;
    }
    if([type isEqual:@"prefabPrompt"]) {
        fprintf(stderr,"PROMPT stage %ld: %s\n",(long)_stage,[packet[@"action"] UTF8String]);
        if(_stage==1){check([self.editor isKindOfClass:VRPrefabCaptureEditor.class],"natural create opens explicit capture form");check([[(NSTextField *)[self.editor valueForKey:@"name"] stringValue] isEqual:@"문과 행동"],"natural name reaches form");for(NSButton *button in [self.editor valueForKey:@"ruleChecks"])button.state=[@[@"travel",@"interact",@"pulse"] containsObject:button.identifier]?NSControlStateValueOn:NSControlStateValueOff;[self stage:2];[self later:^{[self submit:self.editor];}];}
        else if(_stage==5){check([self.editor isKindOfClass:VRPrefabOperationEditor.class],"natural apply opens confirmation");[self stage:6];[self later:^{[self submit:self.editor];}];}
        else if(_stage==8){check([self.editor isKindOfClass:VRPrefabOverridesEditor.class],"natural revert opens selected override list");[self.editor all:nil];[self stage:9];[self later:^{[self submit:self.editor];}];}
        else if(_stage==11){check([self.editor isKindOfClass:VRPrefabBindingsEditor.class],"natural place opens explicit bindings");VRBehaviorWindow *editor=self.editor;NSString *error;check([editor draftWithError:&error]==nil,"new placement never guesses required bindings");NSDictionary *controls=[editor valueForKey:@"controls"],*portals=[editor valueForKey:@"portalActors"];
            for(NSString *key in controls){NSArray *parts=[key componentsSeparatedByString:@":"];NSString *group=parts[0],*input=parts[1];if([group isEqual:@"portals"]){choose(controls[key],@"a");choose(portals[key],@"arrival");}else choose(controls[key],self->_firstBindings[group][input]);}
            [[(VRBehaviorForm *)[editor valueForKey:@"placement"] controlForKey:@"x"] setStringValue:@"20"];[self stage:12];[self later:^{[self submit:self.editor];}];}
        else if(_stage==21){check([self.editor isKindOfClass:VRPrefabOperationEditor.class],"natural unpack opens confirmation");[self stage:22];[self later:^{[self submit:self.editor];}];}
        return;
    }
    if([type isEqual:@"frame"]) {
        NSDictionary *logic=packet[@"frame"][@"logic"],*variables=logic[@"variables"];
        if(_stage==16 && [variables[@"entity:door:opens"] integerValue]==0){[self stage:17];[self tap];}
        else if(_stage==17 && [variables[@"entity:door:opens"] integerValue]==1 && [variables[@"level:pulseCount"] integerValue]==1){check([logic[@"transforms"][@"door"][@"rotation"] isEqual:@[@0,@90,@0]],"real engine completed prefab tween and wait task");[self stage:18];[self later:^{[self tap];}];}
        return;
    }
    if(![type isEqual:@"state"])return;
    NSDictionary *scene=packet[@"scene"],*door=row(scene[@"objects"],@"door"),*receipt=packet[@"prefabReceipt"];
    NSArray *definitions=packet[@"prefabs"],*instances=packet[@"prefabInstances"];
    fprintf(stderr,"STATE stage %ld rev %s receipt %s level %s playing %d\n",(long)_stage,[packet[@"projectRevision"] UTF8String],[receipt[@"type"] UTF8String],[packet[@"activeLevelId"] UTF8String],[packet[@"playing"] boolValue]);
    if(_stage==0 && packet[@"componentCatalog"]){check([packet[@"projectName"] isEqual:@"프리팹 통합 실험"],"real fixture loaded");check([self.viewport.backend isEqual:requestedBackend],"requested graphics API is active");fprintf(stderr,"GPU requested=%s actual=%s\n",requestedBackend.UTF8String,self.viewport.backend.UTF8String);check([(NSSegmentedControl *)[self valueForKey:@"assetSource"] segmentCount]==4,"discoverable fourth project drawer tab");[self showPrefabs:nil];[self select:@"door"];
        [self receivePrefabPacket:@{@"type":@"prefabPrompt",@"action":@"create",@"selection":@"door",@"levelId":@"a",@"projectRevision":@"stale"}];check(self.editor==nil,"stale prompt opens no form");
        [self receivePrefabPacket:@{@"type":@"prefabPrompt",@"action":@"create",@"selection":@"door",@"levelId":@"b",@"projectRevision":packet[@"projectRevision"]}];check(self.editor==nil,"wrong-level prompt opens no form");
        self.viewport.probeScene=YES;__weak PrefabIntegrationDriver *weak=self;self.viewport.probe=^(BOOL drawn){check(drawn,"real prefab scene GPU pixels");PrefabIntegrationDriver *driver=weak;if(driver)driver->_pixels=YES;};
        [self stage:1];[self later:^{[self console:@"문과 행동 프리팹으로 저장"];}];
    } else if(_stage==2 && [receipt[@"type"] isEqual:@"prefabCreate"]){check(definitions.count==1 && instances.count==1,"capture created source and first linked instance");_sourceID=definitions[0][@"id"];_firstInstanceID=instances[0][@"id"];_firstBindings=instances[0][@"bindings"];
        check([packet[@"selection"] isEqual:@"door"] && row(scene[@"objects"],@"sensor")!=nil,"first capture preserves original hierarchy IDs");check([[scene[@"logic"][@"rules"] valueForKey:@"id"] isEqual:@[@"travel",@"interact",@"publicListener",@"pulse"]],"capture preserves interleaved behavior order");[self stage:3];[self later:^{[self sourceColor:@"#0000ff"];}];
    } else if(_stage==3 && [receipt[@"type"] isEqual:@"prefabUpdate"]){check([door[@"color"] isEqual:@"#0000ff"],"source edit reaches first instance");[self stage:4];[self later:^{[self changeColor:@"#00ff00"];}];
    } else if(_stage==4 && [door[@"color"] isEqual:@"#00ff00"]){check([row(instances,_firstInstanceID)[@"overrides"] count]==1,"inspector change is explicit instance override");[self stage:5];[self later:^{[self console:@"프리팹 원본 적용"];}];
    } else if(_stage==6 && [receipt[@"type"] isEqual:@"prefabApply"]){check([row(instances,_firstInstanceID)[@"overrides"] count]==0,"apply clears selected instance overrides");[self stage:7];[self later:^{[self changeColor:@"#ff00ff"];}];
    } else if(_stage==7 && [door[@"color"] isEqual:@"#ff00ff"]){[self stage:8];[self later:^{[self console:@"프리팹 재정의 복원"];}];
    } else if(_stage==9 && [receipt[@"type"] isEqual:@"prefabRevert"]){check([door[@"color"] isEqual:@"#00ff00"] && [row(instances,_firstInstanceID)[@"overrides"] count]==0,"selected revert restores inherited source");[self stage:10];[self later:^{[self level:@"b"];}];
    } else if(_stage==10 && [packet[@"editLevelId"] isEqual:@"b"]){[self stage:11];[self later:^{[self console:@"문과 행동 프리팹 배치"];}];
    } else if(_stage==12 && [receipt[@"type"] isEqual:@"prefabPlace"]){check(instances.count==2,"source shared by two levels");_placedRoot=packet[@"selection"];check(_placedRoot.length && ![_placedRoot isEqual:@"door"],"host allocates new root and selects it");_placedID=packet[@"prefabOwners"][@"objects"][_placedRoot][@"instanceId"];check([row(scene[@"objects"],_placedRoot)[@"x"] doubleValue]==20,"placement uses native form position");_placedBindings=row(instances,_placedID)[@"bindings"];_bindRevision=packet[@"projectRevision"];[self stage:120];[self later:^{[self bindSelectedPrefab:nil];NSDictionary *controls=[self.editor valueForKey:@"controls"];NSString *input=[[self->_placedBindings[@"variables"] allKeys] firstObject];choose(controls[[@"variables:" stringByAppendingString:input]],@"game:spareKey");[self submit:self.editor];}];
    } else if(_stage==120 && [receipt[@"type"] isEqual:@"prefabBind"]){check(![packet[@"projectRevision"] isEqual:_bindRevision],"changed binding commits a new revision");NSString *input=[[_placedBindings[@"variables"] allKeys] firstObject];check([row(instances,_placedID)[@"bindings"][@"variables"][input] isEqual:@"game:spareKey"],"native external variable selection reaches instance");BOOL used=NO;for(NSDictionary *rule in scene[@"logic"][@"rules"])for(NSDictionary *condition in rule[@"conditions"])if([condition[@"variable"] isEqual:@"game:spareKey"])used=YES;check(used,"resolved behavior uses changed binding");[self stage:121];[self later:^{[self undo:nil];}];
    } else if(_stage==121 && [row(instances,_placedID)[@"bindings"] isEqual:_placedBindings]){_bindRevision=packet[@"projectRevision"];[self stage:13];[self later:^{[self select:self->_placedRoot];[self bindSelectedPrefab:nil];[self submit:self.editor];}];
    } else if(_stage==13 && [receipt[@"type"] isEqual:@"prefabBind"]){check([packet[@"projectRevision"] isEqual:_bindRevision],"no-op bind acknowledges without revision mutation");[self stage:14];[self later:^{[self sourceColor:@"#336699"];}];
    } else if(_stage==14 && [receipt[@"type"] isEqual:@"prefabUpdate"]){check([row(scene[@"objects"],_placedRoot)[@"color"] isEqual:@"#336699"],"source change reaches second level");[self stage:15];[self later:^{[self level:@"a"];}];
    } else if(_stage==15 && [packet[@"editLevelId"] isEqual:@"a"]){check([door[@"color"] isEqual:@"#336699"] && [door[@"x"] doubleValue]==4 && [door[@"z"] doubleValue]==-1.4,"source propagates across levels while placement survives");_playRevision=packet[@"projectRevision"];_beforePlay=[self saved];[self stage:16];[self later:^{[self play:nil];}];
    } else if(_stage==18 && [packet[@"playing"] boolValue] && [packet[@"activeLevelId"] isEqual:@"b"]){check([packet[@"editLevelId"] isEqual:@"a"],"portal keeps editing level separate from runtime");[self stage:19];[self.viewport clearKeys:YES];[self later:^{[self play:nil];}];
    } else if(_stage==19 && ![packet[@"playing"] boolValue]){check([packet[@"editLevelId"] isEqual:@"a"] && [packet[@"projectRevision"] isEqual:_playRevision],"stop restores authoring level and revision");check([[self saved] isEqual:_beforePlay],"runtime prefab task and portal never alter autosave authoring");check(_pixels,"GPU pixel probe completed");[self stage:20];[self later:^{[self level:@"b"];}];
    } else if(_stage==20 && [packet[@"editLevelId"] isEqual:@"b"]){[self select:_placedRoot];[self stage:21];[self later:^{[self console:@"프리팹 연결 해제"];}];
    } else if(_stage==22 && [receipt[@"type"] isEqual:@"prefabUnpack"]){check(instances.count==1 && !packet[@"prefabOwners"][@"objects"][_placedRoot] && row(scene[@"objects"],_placedRoot),"unpack preserves actual ID and leaves first instance linked");[self stage:23];[self later:^{[self managePrefab:@"prefabDelete" prefabID:self->_sourceID];self->_rejectedEditor=self.editor;[self submit:self.editor];}];
    } else if(_stage==24 && [receipt[@"type"] isEqual:@"prefabDelete"]){check(definitions.count==0 && instances.count==0,"delete with explicit unpack removes source atomically");[self stage:25];[self later:^{[self undo:nil];}];
    } else if(_stage==25 && definitions.count==1 && instances.count==1){check(row(instances,_firstInstanceID)!=nil,"whole-project undo restores source and first instance");[self stage:26];[self later:^{[self redo:nil];}];
    } else if(_stage==26 && definitions.count==0 && instances.count==0){[self stage:27];[self later:^{[self undo:nil];}];
    } else if(_stage==27 && definitions.count==1 && instances.count==1){[self stage:28];check(row(instances,_firstInstanceID)!=nil && !row(instances,_placedID),"final undo restores only transaction-owned instance");
        NSData *json=[NSJSONSerialization dataWithJSONObject:packet options:NSJSONWritingPrettyPrinted error:nil];[json writeToFile:[artifactDirectory stringByAppendingPathComponent:[NSString stringWithFormat:@"studio-%@-state.json",self.viewport.backend]] atomically:YES];
        NSDictionary *saved=[NSJSONSerialization JSONObjectWithData:[self saved] options:0 error:nil];check([saved[@"game"][@"version"] integerValue]==11,"autosave authored project version is 11");[self showPrefabs:nil];
        [self later:^{NSView *view=[[self valueForKey:@"window"] contentView];NSBitmapImageRep *rep=[view bitmapImageRepForCachingDisplayInRect:view.bounds];[view cacheDisplayInRect:view.bounds toBitmapImageRep:rep];[[rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:[artifactDirectory stringByAppendingPathComponent:[NSString stringWithFormat:@"studio-%@.png",self.viewport.backend]] atomically:YES];fprintf(stderr,"PASS Studio prefab all eight commands, five natural prompts, two-level propagation, no-op receipt, rejected draft retry, autosave, undo/redo, real KeyE wait/tween/signal/shared function/portal and %s GPU\n",self.viewport.backend.UTF8String);[self.host send:@{@"type":@"quit"}];}];
    }
}
@end
int main(int argc,char **argv){@autoreleasepool{signal(SIGPIPE,SIG_IGN);check(argc==4,"backend project artifacts arguments");requestedBackend=@(argv[1]);projectDirectory=@(argv[2]);artifactDirectory=@(argv[3]);NSApplication *app=NSApplication.sharedApplication;[app setActivationPolicy:NSApplicationActivationPolicyRegular];__attribute__((objc_precise_lifetime)) PrefabIntegrationDriver *driver=[[PrefabIntegrationDriver alloc] initWithBackend:requestedBackend smoke:NO];app.delegate=driver;[app run];}return 0;}
