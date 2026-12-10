// Foundation/model/validator only: never instantiate NSApplication or controls.
#import "../native/desktop/macos/GameUIActions.h"
#import "../native/desktop/macos/GameUIDraft.h"
#import "../native/desktop/macos/BehaviorValidation.h"
#include <stdio.h>
static unsigned checks;
static void check(BOOL value,const char *name){if(!value){fprintf(stderr,"FAIL %u %s\n",checks+1,name);exit(2);}checks++;}
static NSDictionary *variable(NSString *scope,NSString *identifier,NSString *type) {return @{@"id":identifier,@"name":identifier,@"scope":scope,@"type":type,@"initial":[type isEqual:@"actor"]?NSNull.null:[type isEqual:@"boolean"]?@NO:@0};}
static NSDictionary *function(NSArray *parameters) {return @{@"id":@"f",@"name":@"함수",@"parameters":parameters,@"returnType":@"void",@"locals":@[],@"actions":@[]};}
static NSDictionary *actor(NSString *identifier,BOOL collision) {return @{@"id":identifier,@"name":identifier,@"type":@"entity",@"components":collision?@{@"collider":@{@"kind":@"static"}}:@{}};}
static NSMutableDictionary *level(NSString *identifier) {
    return [@{@"id":identifier,@"name":identifier,@"gates":@[@{@"id":@"gate",@"name":@"관문"}],@"scene":@{@"objects":@[actor(@"object",YES)]},@"logic":@{@"version":@7,@"variables":@[variable(@"game",@"score",@"number"),variable(@"game",@"spawned",@"actor"),variable(@"game",@"questAccepted",@"boolean"),variable(@"level",@"count",@"number")],@"signals":@[@{@"name":@"ping",@"type":@"none"}],@"functions":@[function(@[@{@"id":@"target",@"name":@"대상",@"type":@"actor",@"requires":@[@"collider"]}])]} } mutableCopy];
}
static NSDictionary *actions(NSArray *list){return @{@"kind":@"actions",@"actions":list};}
static NSDictionary *intent(NSString *name){return @{@"kind":@"intent",@"intent":name};}
static NSDictionary *literalActor(void){return @{@"kind":@"actor",@"actor":@"object"};}
static NSDictionary *state(NSDictionary *screen,NSInteger version,NSString *revision,NSDictionary *host){return @{@"type":@"state",@"projectRevision":revision,@"levels":@[@{@"id":@"a",@"name":@"a"}],@"gameUI":@{@"version":@(version),@"referenceSize":@[@1280,@720],@"images":@[],@"screens":@[screen]},@"gameUIActionContext":host};}
int main(int argc,char **argv) {@autoreleasepool {
    NSDictionary *catalog=@{@"actions":@[@{@"id":@"portal"},@{@"id":@"message"}],@"expressions":@{}};
    NSMutableDictionary *a=level(@"a"),*b=level(@"b"),*c=level(@"c");
    NSMutableDictionary *host=VRGameUICopy(@{@"version":@1,@"actionVersion":@7,@"projectRevision":@"r1",@"catalog":catalog,@"levels":@[a,b,c],@"uiScreens":@[@{@"id":@"dialogue",@"name":@"대화",@"role":@"pause",@"modal":@YES,@"levels":@[]},@{@"id":@"dialogue-alt",@"name":@"다른 대화",@"role":@"pause",@"modal":@YES,@"levels":@[]},@{@"id":@"partial-dialogue",@"name":@"부분 대화",@"role":@"pause",@"modal":@YES,@"levels":@[@"a"]},@{@"id":@"title",@"name":@"제목",@"role":@"title",@"modal":@YES,@"levels":@[]}],@"projectFunctions":@[function(@[])],@"prefabs":@[@{@"id":@"simple",@"name":@"프리팹",@"objectCount":@1,@"inputs":@{@"actors":@[],@"variables":@[],@"signals":@[],@"portals":@[]}}]});
    NSMutableDictionary *screen=VRGameUICopy(VRGameUINewScreen(@"hud",@[@1280,@720]));screen[@"levels"]=@[@"a",@"b"];
    NSString *buttonID=@"button";NSMutableDictionary *button=VRGameUICopy(VRGameUINewNode(@"button",screen[@"root"],@[@1280,@720],nil));button[@"id"]=buttonID;[screen[@"nodes"] addObject:button];
    NSString *error=nil;NSDictionary *context=VRGameUIActionContext(host,screen,@"r1",&error);
    check(context && [context[@"uiContexts"] count]==2,"actual applicable contexts");
    check([context[@"screenTargets"] count]==2 && [context[@"screenTargets"][0][@"id"] isEqual:@"dialogue"],"compatible modal pause targets only");
    check([context[@"levels"] count]==1 && [context[@"levels"][0][@"id"] isEqual:@"c"],"portal excludes every source");
    check([context[@"scene"][@"objects"] count]==1,"public actor common ID");
    check(!VRGameUIConnectionError(nil,context),"none");
    check(!VRGameUIConnectionDraft(NSNull.null,1,YES,context,NULL)[@"uiVersion"],"sheet None checked never promotes UI1");
    check(!VRGameUIConnectionDraft(NSNull.null,1,NO,context,NULL)[@"uiVersion"],"sheet None unchecked stays UI1");
    check([VRGameUIConnectionDraft(NSNull.null,2,NO,context,NULL)[@"uiVersion"] isEqual:@2],"sheet None retains existing UI2 or promoted draft");
    check(!VRGameUIConnectionDraft(intent(@"pause"),1,NO,context,NULL),"sheet action requires explicit opt-in");
    check([VRGameUIConnectionDraft(intent(@"pause"),1,YES,context,NULL)[@"uiVersion"] isEqual:@2],"sheet explicit action promotes");
    check([VRGameUIConnectionDraft(intent(@"pause"),3,NO,context,NULL)[@"uiVersion"] isEqual:@3],"sheet retains UI3 while editing a button action");
    NSDictionary *route=@{@"kind":@"screen",@"screenId":@"dialogue"};
    check(!VRGameUIConnectionError(route,context),"compatible dialogue route");
    check(!VRGameUIConnectionDraft(@{@"kind":@"screen",@"screenId":@""},3,YES,context,NULL),"missing dialogue target requires an explicit selection");
    check(!VRGameUIConnectionDraft(route,3,NO,context,NULL),"dialogue route requires UI4 opt-in");
    check([VRGameUIConnectionDraft(route,3,YES,context,NULL)[@"uiVersion"] isEqual:@4],"dialogue route explicitly promotes to UI4");
    NSDictionary *branch=@{@"kind":@"branch",@"variable":@"game:questAccepted",@"trueScreenId":@"dialogue",@"falseScreenId":@"dialogue-alt"};
    check(!VRGameUIConnectionError(branch,context),"compatible boolean branch");
    check(!VRGameUIConnectionDraft(branch,4,NO,context,NULL),"branch requires explicit UI5 opt-in");
    check([VRGameUIConnectionDraft(branch,4,YES,context,NULL)[@"uiVersion"] isEqual:@5],"branch explicitly promotes to UI5");
    NSMutableDictionary *badBranch=[branch mutableCopy];badBranch[@"variable"]=@"game:score";check(VRGameUIConnectionError(badBranch,context)!=nil,"non-boolean condition rejected");badBranch=[branch mutableCopy];badBranch[@"falseScreenId"]=@"dialogue";check(VRGameUIConnectionError(badBranch,context)!=nil,"same branch destinations rejected");
    NSMutableDictionary *partialOnly=VRGameUICopy(host);partialOnly[@"uiScreens"]=@[@{@"id":@"partial-dialogue",@"name":@"부분 대화",@"role":@"pause",@"modal":@YES,@"levels":@[@"a"]}];
    NSDictionary *partialContext=VRGameUIActionContext(partialOnly,screen,@"r1",nil);
    check([partialContext[@"screenTargets"] count]==0 && VRGameUIConnectionError(@{@"kind":@"screen",@"screenId":@"partial-dialogue"},partialContext)!=nil,"partially applicable dialogue route rejected");
    for(NSString *name in @[@"newGame",@"pause",@"resume",@"restart",@"returnToTitle"])check(!VRGameUIConnectionError(intent(name),context),"five intents");
    check(VRGameUIConnectionError(intent(@"quit"),context)!=nil,"unknown intent");
    check(VRGameUIConnectionError(@{@"kind":@"intent",@"intent":@"pause",@"actions":@[]},context)!=nil,"strict union");
    check(VRGameUIConnectionError(actions(@[]),context)!=nil,"empty actions");
    NSMutableArray *list=[NSMutableArray array];for(int i=0;i<16;i++)[list addObject:@{@"type":@"message",@"text":@"내용"}];
    check(!VRGameUIConnectionError(actions(list),context),"16 top actions");[list addObject:list[0]];check(VRGameUIConnectionError(actions(list),context)!=nil,"17 top actions");
    check(!VRBehaviorActionsError(list,VRBehaviorContext(@{},@{},catalog,nil,nil),32),"ordinary32 preserved");
    check(!VRBehaviorActionError(@{@"type":@"emit",@"name":@"undeclared"},VRBehaviorContext(@{},@{},catalog,nil,nil)),"ordinary undeclared signal preserved");
    check(VRBehaviorActionError(@{@"type":@"emit",@"name":@"undeclared"},context)!=nil,"UI undeclared signal rejected");
    check(!VRBehaviorActionError(@{@"type":@"emit",@"name":@"ping"},context),"UI public signal");
    check(!VRBehaviorActionError(@{@"type":@"portal",@"levelId":@"c",@"actorId":@"gate"},context),"public portal");
    check(VRBehaviorActionError(@{@"type":@"portal",@"levelId":@"b"},context)!=nil,"any-source portal rejected");
    check(VRBehaviorActionError(@{@"type":@"portal",@"levelId":@"c",@"actorId":@"private"},context)!=nil,"private gate rejected");
    check(VRBehaviorActionError(@{@"type":@"return"},context)!=nil,"no function return");
    check(!VRExpressionType(@{@"kind":@"event",@"field":@"actor"},context,&error),"no UI event");
    check(!VRExpressionType(@{@"kind":@"parameter",@"parameter":@"target"},context,&error),"no UI parameter");
    check(!VRExpressionType(@{@"kind":@"variable",@"variable":@"local:x"},context,&error),"no UI local");
    check(!VRBehaviorActionError(@{@"type":@"collision",@"target":literalActor(),@"enabled":@YES},context),"actor requirements all valid");
    NSMutableDictionary *different=VRGameUICopy(host);different[@"levels"][1][@"scene"][@"objects"]=@[actor(@"object",NO)];
    NSDictionary *mixed=VRGameUIActionContext(different,screen,@"r1",nil);
    check([mixed[@"scene"][@"objects"] count]==1,"capability difference retains chooser");
    check(VRBehaviorActionError(@{@"type":@"collision",@"target":literalActor(),@"enabled":@YES},mixed)!=nil,"second context capability rejected");
    NSDictionary *call=@{@"type":@"call",@"function":@"f",@"arguments":@[@{@"parameter":@"target",@"value":literalActor()}]};
    check(!VRBehaviorActionError(call,context),"level call typed args");check(VRBehaviorActionError(call,mixed)!=nil,"callee requirement each context");
    different=VRGameUICopy(host);different[@"levels"][1][@"logic"][@"functions"][0][@"name"]=@"다른 이름";different[@"levels"][1][@"logic"][@"functions"][0][@"parameters"][0][@"name"]=@"다른 매개변수";different[@"levels"][1][@"logic"][@"functions"][0][@"parameters"][0][@"requires"]=@[@"tween"];
    mixed=VRGameUIActionContext(different,screen,@"r1",nil);check([mixed[@"functions"] count]==1,"name and requirement differences do not hide function");
    different[@"levels"][1][@"logic"][@"functions"][0][@"returnType"]=@"number";mixed=VRGameUIActionContext(different,screen,@"r1",nil);check([mixed[@"functions"] count]==0,"incompatible return excludes chooser");
    different=VRGameUICopy(host);NSArray *xy=@[@{@"id":@"x",@"name":@"첫 값",@"type":@"number"},@{@"id":@"y",@"name":@"둘째 값",@"type":@"number"}];
    different[@"levels"][0][@"logic"][@"functions"][0][@"parameters"]=xy;different[@"levels"][1][@"logic"][@"functions"][0][@"parameters"]=@[xy[1],xy[0]];
    mixed=VRGameUIActionContext(different,screen,@"r1",nil);check([mixed[@"functions"] count]==1,"parameter order does not hide same contract");
    check(!VRBehaviorActionError(@{@"type":@"call",@"function":@"f",@"arguments":@[@{@"parameter":@"y",@"value":@2},@{@"parameter":@"x",@"value":@1}]},mixed),"parameter bindings validated by ID across order");
    NSMutableDictionary *all=VRGameUICopy(screen);all[@"levels"]=@[];NSDictionary *global=VRGameUIActionContext(host,all,@"r1",nil);
    check([global[@"variables"] count]==3 && [global[@"functions"] count]==0 && [global[@"scene"][@"objects"] count]==0,"all-level only game declarations");
    check(!VRBehaviorActionError(@{@"type":@"set",@"variable":@"game:score",@"value":@2},global),"game declaration every level");
    check(VRBehaviorActionError(@{@"type":@"set",@"variable":@"level:count",@"value":@2},global)!=nil,"all-level local declaration hidden");
    check(!VRBehaviorActionError(@{@"type":@"call",@"scope":@"project",@"function":@"f",@"arguments":@[]},global),"all-level shared call");
    check(VRBehaviorActionError(@{@"type":@"emit",@"name":@"ping"},global)!=nil,"all-level signals prohibited");
    different=VRGameUICopy(host);different[@"levels"][2][@"logic"][@"variables"]=@[];mixed=VRGameUIActionContext(different,all,@"r1",nil);
    check([mixed[@"variables"] count]==0 && VRBehaviorActionError(@{@"type":@"set",@"variable":@"game:score",@"value":@2},mixed)!=nil,"game union cannot create slot");
    check(!VRGameUIActionContext(host,screen,@"r2",nil),"stale context revision");all[@"levels"]=@[@"missing"];check(!VRGameUIActionContext(host,all,@"r1",nil),"missing applied level");
    NSDictionary *spawn=@{@"type":@"spawn",@"prefabId":@"simple",@"bindings":@{@"actors":@{},@"variables":@{},@"signals":@{},@"portals":@{}},@"result":@"game:spawned"};check(!VRBehaviorActionError(spawn,global),"public spawn signature");
    different=VRGameUICopy(host);different[@"prefabs"][0][@"objectCount"]=@0;check(VRBehaviorActionError(spawn,VRGameUIActionContext(different,@{@"levels":@[]},@"r1",nil))!=nil,"empty prefab metadata rejected");
    different[@"prefabs"][0][@"objectCount"]=@65;check(VRBehaviorActionError(spawn,VRGameUIActionContext(different,@{@"levels":@[]},@"r1",nil))!=nil,"oversized prefab metadata rejected");
    NSDictionary *nested=@{@"type":@"if",@"condition":@YES,@"then":@[@{@"type":@"wait",@"seconds":@0}],@"else":@[]};check(!VRGameUIConnectionError(actions(@[nested]),context),"nested action7 wait");
    for(int i=0;i<8;i++)nested=@{@"type":@"if",@"condition":@YES,@"then":@[nested],@"else":@[]};check(VRGameUIConnectionError(actions(@[nested]),context)!=nil,"depth limit");
    VRGameUIDraft *draft=[[VRGameUIDraft alloc] initWithState:state(screen,1,@"r1",host)];NSDictionary *before=draft.screen;
    check(draft.effectiveUIVersion==1 && !draft.dirty,"UI1 starts clean");
    unichar chars[]={0xAC00,0,0xD83C,0xDF1F};NSString *nul=[[NSString alloc] initWithCharacters:chars length:4];
    NSDictionary *preserved=actions(@[@{@"type":@"message",@"text":nul},@{@"type":@"wait",@"seconds":@0.1234567890123456}]);
    check(!VRGameUIConnectionError(preserved,context) && [VRGameUICopy(preserved) isEqual:preserved],"NUL Unicode full precision actions preserved");
    check([draft acceptButtonConnection:@{@"onClick":NSNull.null} node:buttonID replacing:before projectRevision:@"r1" error:nil] && !draft.dirty && draft.effectiveUIVersion==1,"None no promotion");
    check(![draft acceptButtonConnection:@{@"onClick":intent(@"pause")} node:buttonID replacing:before projectRevision:@"r1" error:nil] && [draft.screen isEqual:before],"implicit promotion fails unchanged");
    VRGameUIDraft *routeDraft=[[VRGameUIDraft alloc] initWithState:state(screen,3,@"r1",host)];NSDictionary *routeBefore=routeDraft.screen;
    NSDictionary *routeCandidate=VRGameUIConnectionDraft(route,3,YES,context,NULL);
    check([routeDraft acceptButtonConnection:routeCandidate node:buttonID replacing:routeBefore projectRevision:@"r1" error:nil] && routeDraft.effectiveUIVersion==4 && routeDraft.dirty,"UI4 route draft promotion");
    check([routeDraft previewUIVersionForScreen:routeDraft.screen]==4,"UI4 route preview version");
    NSDictionary *routeRequest=[routeDraft beginCommand:@{@"type":@"gameUIScreenSet",@"screen":routeDraft.screen,@"mode":@"replace"} error:nil];
    check([routeRequest[@"uiVersion"] isEqual:@4],"UI4 route save version");
    VRGameUIDraft *branchDraft=[[VRGameUIDraft alloc] initWithState:state(screen,4,@"r1",host)];NSDictionary *branchBefore=branchDraft.screen;NSDictionary *branchCandidate=VRGameUIConnectionDraft(branch,4,YES,context,NULL);
    check([branchDraft acceptButtonConnection:branchCandidate node:buttonID replacing:branchBefore projectRevision:@"r1" error:nil] && branchDraft.effectiveUIVersion==5 && branchDraft.promotingUI,"UI5 conditional route draft promotion");
    check([branchDraft previewUIVersionForScreen:branchDraft.screen]==5,"UI5 conditional route preview version");
    NSDictionary *branchRequest=[branchDraft beginCommand:@{@"type":@"gameUIScreenSet",@"screen":branchDraft.screen,@"mode":@"replace"} error:nil];check([branchRequest[@"uiVersion"] isEqual:@5],"UI5 conditional route save version");
    check([draft acceptButtonConnection:@{@"onClick":intent(@"pause"),@"uiVersion":@2} node:buttonID replacing:before projectRevision:@"r1" error:nil] && draft.promotingUI && draft.dirty,"explicit UI2 local draft");
    check([draft acceptButtonConnection:VRGameUIConnectionDraft(NSNull.null,draft.effectiveUIVersion,NO,context,NULL) node:buttonID replacing:draft.screen projectRevision:@"r1" error:nil] && draft.promotingUI && draft.effectiveUIVersion==2,"None retains previously promoted unsaved draft");
    check([draft acceptButtonConnection:@{@"onClick":intent(@"pause"),@"uiVersion":@2} node:buttonID replacing:draft.screen projectRevision:@"r1" error:nil],"restore accepted action before save");
    check(!VRGameUIFind(screen[@"nodes"],buttonID)[@"onClick"],"no source alias");
    NSDictionary *request=[draft beginCommand:@{@"type":@"gameUIScreenSet",@"screen":draft.screen,@"mode":@"replace"} error:nil];check([request[@"uiVersion"] isEqual:@2] && draft.pending,"save promotion attached");
    [draft failRequest:@"rejected"];check(draft.promotingUI && draft.dirty && !draft.pending,"save error retains promotion");
    request=[draft beginCommand:@{@"type":@"gameUIScreenSet",@"screen":draft.screen,@"mode":@"replace"} error:nil];
    NSMutableDictionary *receipt=[state(draft.screen,2,@"r2",host) mutableCopy];receipt[@"gameUIReceipt"]=@{@"requestId":request[@"uiRequestId"],@"type":request[@"type"],@"projectRevision":@"r2",@"screenId":screen[@"id"]};
    check([draft receive:receipt] && !draft.dirty && !draft.promotingUI && draft.effectiveUIVersion==2,"matching saved receipt clears promotion");
    VRGameUIDraft *listDraft=[[VRGameUIDraft alloc] initWithState:state(screen,2,@"r2",host)];NSMutableDictionary *listScreen=VRGameUICopy(listDraft.screen);NSMutableDictionary *journal=VRGameUICopy(VRGameUINewNode(@"text",listScreen[@"root"],@[@1280,@720],nil));journal[@"id"]=@"journal";journal[@"bindings"]=@{@"text":@{@"variable":@"game:questLog",@"type":@"stringList",@"fallback":@[@"Find the key"]}};[listScreen[@"nodes"] addObject:journal];[listDraft replaceScreen:listScreen];check([listDraft previewUIVersionForScreen:listDraft.screen]==3&&listDraft.effectiveUIVersion==2&&!listDraft.promotingUI,@"string-list preview validates as UI3 without mutating the saved draft version");[listDraft promoteStringListUI];request=[listDraft beginCommand:@{@"type":@"gameUIScreenSet",@"screen":listDraft.screen,@"mode":@"replace"} error:nil];check([request[@"uiVersion"] isEqual:@3]&&listDraft.effectiveUIVersion==3,@"string-list save did not promote to UI3");receipt=[state(listDraft.screen,3,@"r3",host) mutableCopy];receipt[@"gameUIReceipt"]=@{@"requestId":request[@"uiRequestId"],@"type":request[@"type"],@"projectRevision":@"r3",@"screenId":screen[@"id"]};check([listDraft receive:receipt]&&!listDraft.dirty&&listDraft.effectiveUIVersion==3,@"matching UI3 receipt failed");
    before=draft.screen;check([draft acceptButtonConnection:@{@"onClick":NSNull.null} node:buttonID replacing:before projectRevision:@"r2" error:nil] && draft.effectiveUIVersion==2,"None never downgrades UI2");
    [draft reloadSaved];check(VRGameUIFind(draft.screen[@"nodes"],buttonID)[@"onClick"]!=nil,"reload restores saved action");
    before=draft.screen;[draft receive:state(screen,1,@"r3",host)];check(draft.stale && ![draft acceptButtonConnection:@{@"onClick":NSNull.null} node:buttonID replacing:before projectRevision:@"r2" error:nil] && [before isEqual:draft.screen],"external undo leaves stale draft until reload");
    [draft reloadSaved];check(draft.effectiveUIVersion==1 && !VRGameUIFind(draft.screen[@"nodes"],buttonID)[@"onClick"],"reload external undo restores UI1");
    before=draft.screen;check([draft acceptButtonConnection:@{@"onClick":NSNull.null,@"uiVersion":@2} node:buttonID replacing:before projectRevision:@"r3" error:nil] && !draft.dirty && draft.effectiveUIVersion==1,"None alone cannot promote draft");
    [draft reloadSaved];check(!draft.dirty && !draft.promotingUI,"discard clears version-only draft");
    before=draft.screen;[draft acceptButtonConnection:@{@"onClick":intent(@"pause"),@"uiVersion":@2} node:buttonID replacing:before projectRevision:@"r3" error:nil];request=[draft beginCommand:@{@"type":@"gameUIScreenSet",@"screen":draft.screen,@"mode":@"replace"} error:nil];
    receipt=[state(draft.screen,1,@"r4",host) mutableCopy];receipt[@"gameUIReceipt"]=@{@"requestId":request[@"uiRequestId"],@"type":request[@"type"],@"projectRevision":@"r4",@"screenId":screen[@"id"]};check(![draft receive:receipt] && draft.dirty && draft.promotingUI && draft.stale,"wrong saved version retains draft");
    for(NSInteger savedVersion=1;savedVersion<=2;savedVersion++) {
        VRGameUIDraft *mismatch=[[VRGameUIDraft alloc] initWithState:state(screen,savedVersion,@"r1",host)];NSDictionary *preservedScreen=mismatch.screen;
        NSDictionary *req=[mismatch beginCommand:@{@"type":@"gameUIScreenSet",@"screen":mismatch.screen,@"mode":@"replace"} error:nil];
        NSMutableDictionary *reply=[state(screen,savedVersion==1?2:1,@"r2",host) mutableCopy];reply[@"gameUIReceipt"]=@{@"requestId":req[@"uiRequestId"],@"type":@"gameUIScreenSet",@"projectRevision":@"r2",@"screenId":screen[@"id"]};
        check(![mismatch receive:reply] && mismatch.stale && !mismatch.pending && [mismatch.screen isEqual:preservedScreen] && [mismatch.baseRevision isEqual:@"r1"] && mismatch.effectiveUIVersion==savedVersion,"implicit-version wrong ACK preserves original draft and version");
    }
    for(int file=1;file<argc;file++) {
        NSData *data=[NSData dataWithContentsOfFile:[NSString stringWithUTF8String:argv[file]]];NSDictionary *actual=[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingMutableContainers error:nil];check([actual isKindOfClass:NSDictionary.class],"actual host fixture");
        NSDictionary *one=VRGameUIActionContext(actual,@{@"levels":@[@"a"]},actual[@"projectRevision"],nil);
        NSDictionary *every=VRGameUIActionContext(actual,@{@"levels":@[]},actual[@"projectRevision"],nil);
        check(one && every && [every[@"uiContexts"] count]==2,"Go context both native policies");
        check([one[@"catalog"][@"actions"] count]>16,"actual typed action catalog");
        if([actual[@"prefabs"] count]) {
            NSDictionary *spawned=@{@"type":@"spawn",@"prefabId":@"door-kit",@"bindings":@{@"actors":@{@"hero":@{@"kind":@"actor",@"actor":@"player"}},@"variables":@{@"score":@"game:score"},@"signals":@{@"notify":@"external"},@"portals":@{@"exit":@{@"levelId":@"b",@"actorId":@"arrival"}}}};
            check(!VRBehaviorActionError(spawned,one),"Go public prefab signature and all four bindings");
            check(VRBehaviorActionError(spawned,every)!=nil,"Go all-level forbids direct prefab bindings");
        } else {
            check(!VRBehaviorActionError(@{@"type":@"add",@"variable":@"game:coins",@"value":@1},one),"Go declared game slot single level");
            check(VRBehaviorActionError(@{@"type":@"add",@"variable":@"game:coins",@"value":@1},every)!=nil,"Go display union not runtime slot");
        }
    }
    printf("PASS %u Mac button action model/validation checks\n",checks);
}return 0;}
