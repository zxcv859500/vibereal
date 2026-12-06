// CPU-only test of the production macOS authoring core. No NSApplication,
// window, renderer, provider, or native helper is started.
#import "../native/desktop/macos/BehaviorValidation.h"
#import "../native/desktop/macos/ActorRequirements.h"
#import "../native/desktop/macos/PrefabEditor.h"
static NSUInteger checks;
static void check(BOOL ok,NSString *label) {checks++;if(!ok)@throw [NSException exceptionWithName:@"Assertion" reason:label userInfo:nil];}
static NSDictionary *actor(NSString *identifier){return @{@"kind":@"actor",@"actor":identifier};}
static NSDictionary *variable(NSString *identifier){return @{@"kind":@"variable",@"variable":identifier};}
static NSDictionary *parameter(NSString *identifier){return @{@"kind":@"parameter",@"parameter":identifier};}
static NSDictionary *operation(NSString *op,id a,id b){return @{@"kind":@"operation",@"op":op,@"args":@[a,b]};}
static BOOL accepts(id value,NSString *expected,NSDictionary *context){NSString *error=nil;NSString *type=VRExpressionType(value,context,&error);return !error && [type isEqual:expected];}
static BOOL actionOK(NSDictionary *value,NSDictionary *context){return !VRBehaviorActionError(value,context);}
int main(int argc,const char **argv){@autoreleasepool{@try{
    NSDictionary *catalog;
    if(argc==2){NSData *data=[NSData dataWithContentsOfFile:[NSString stringWithUTF8String:argv[1]]];catalog=[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingMutableContainers error:nil];check([catalog isKindOfClass:NSDictionary.class],@"catalog fixture missing");}
    else catalog=@{@"expressions":@{@"maxDepth":@8,@"maxNodes":@64,@"properties":@[@{@"id":@"physics.speed",@"type":@"number",@"requires":@"body"}],@"safeProperties":@[@{@"id":@"actor.exists",@"type":@"boolean"},@{@"id":@"actor.active",@"type":@"boolean"}],@"operators":@[@{@"id":@"eq",@"inputs":@[@"scalar",@"same"],@"result":@"boolean"},@{@"id":@"ne",@"inputs":@[@"scalar",@"same"],@"result":@"boolean"},@{@"id":@"add",@"inputs":@[@"number",@"number"],@"result":@"number"}],@"eventFields":@[@{@"id":@"other",@"label":@"상대",@"type":@"actor",@"events":@[@"contactBegin"]}]}};
    NSMutableDictionary *logic=VRBehaviorCopy(@{@"version":@3,@"variables":@[@{@"id":@"held",@"name":@"held",@"scope":@"level",@"type":@"actor",@"initial":NSNull.null},@{@"id":@"count",@"name":@"count",@"scope":@"level",@"type":@"number",@"initial":@0}],@"signals":@[],@"functions":@[],@"rules":@[]});
    NSMutableDictionary *scene=VRBehaviorCopy(@{@"objects":@[@{@"id":@"box",@"name":@"box",@"type":@"entity",@"components":@{@"collider":@{}}},@{@"id":@"plain",@"name":@"plain",@"type":@"entity"}]});
    NSMutableDictionary *c=[VRBehaviorContext(logic,scene,catalog,nil,@{@"type":@"contactBegin",@"source":@"box"}) mutableCopy];
    check(accepts(NSNull.null,@"actor",c),@"raw null actor");check(!accepts(NSNull.null,@"number",c),@"scalar null rejected");
    check(accepts(@{@"kind":@"literal",@"value":NSNull.null},@"actor",c),@"wrapped null actor");check(!accepts(@{@"kind":@"literal"},@"actor",c),@"missing literal is not null");
    check(!accepts(@{@"session":@"s",@"levelId":@"l",@"actorId":@"a",@"generation":@1},@"actor",c),@"weak runtime literal rejected");
    check(accepts(operation(@"eq",actor(@"box"),NSNull.null),@"boolean",c),@"actor equality");check(!accepts(operation(@"eq",actor(@"box"),@"box"),@"boolean",c),@"actor scalar equality rejected");check(!accepts(operation(@"add",NSNull.null,NSNull.null),@"number",c),@"actor arithmetic rejected");
    check(accepts(@{@"kind":@"property",@"property":@"actor.exists",@"target":NSNull.null},@"boolean",c),@"safe null query");check(!accepts(@{@"kind":@"property",@"property":@"physics.speed",@"target":NSNull.null},@"number",c),@"ordinary null query rejected");
    check(accepts(@{@"kind":@"property",@"property":@"physics.speed",@"target":variable(@"level:held")},@"number",c),@"unknown actor capability deferred");
    check(actionOK(@{@"type":@"collision",@"target":variable(@"level:held"),@"enabled":@YES},c),@"unknown collision deferred");check(!actionOK(@{@"type":@"collision",@"target":actor(@"plain"),@"enabled":@YES},c),@"known missing collision rejected");
    check(actionOK(@{@"type":@"collision",@"target":@{@"kind":@"event",@"field":@"other"},@"enabled":@YES},c),@"event other actor");
    NSMutableDictionary *f=VRBehaviorCopy(@{@"id":@"f",@"name":@"f",@"parameters":@[@{@"id":@"a",@"name":@"a",@"type":@"actor"},@{@"id":@"b",@"name":@"b",@"type":@"actor"}],@"locals":@[],@"returnType":@"boolean",@"actions":@[@{@"type":@"return",@"value":operation(@"eq",parameter(@"a"),parameter(@"b"))}]});
    NSDictionary *fc=VRBehaviorContext(logic,scene,catalog,f,nil);
    check(!actionOK(@{@"type":@"collision",@"target":parameter(@"a"),@"enabled":@YES},fc),@"static parameter capabilities retained");
    check(!accepts(@{@"kind":@"property",@"property":@"physics.speed",@"target":parameter(@"a")},@"number",fc),@"static parameter property capabilities retained");
    check(accepts(@{@"kind":@"property",@"property":@"actor.active",@"target":parameter(@"a")},@"boolean",fc),@"safe parameter query");
    NSMutableDictionary *versionLogic=VRBehaviorCopy(@{@"version":@3,@"variables":@[],@"signals":@[],@"functions":@[f],@"rules":@[]});
    check([VRBehaviorPromoteLogic(versionLogic)[@"version"] intValue]==7,@"typed actor parameter equality promotes");versionLogic[@"functions"][0][@"actions"][0][@"value"]=@YES;check([VRBehaviorPromoteLogic(versionLogic)[@"version"] intValue]==3,@"ordinary actor parameters stay legacy");
    NSMutableDictionary *inputs=VRBehaviorCopy(@{@"actors":@[@{@"id":@"owner",@"name":@"owner"}],@"variables":@[],@"signals":@[],@"portals":@[]});
    NSMutableDictionary *prefab=VRBehaviorCopy(@{@"id":@"enemy",@"name":@"enemy",@"rootId":@"root",@"objects":@[@{@"id":@"root"}],@"inputs":inputs});c[@"prefabs"]=@[prefab];
    NSMutableDictionary *spawn=VRBehaviorCopy(@{@"type":@"spawn",@"prefabId":@"enemy",@"bindings":@{@"actors":@{@"owner":NSNull.null},@"variables":@{},@"signals":@{},@"portals":@{}}});NSDictionary *original=VRBehaviorCopy(spawn);
    check(actionOK(spawn,c),@"typed prefab spawn");check([spawn isEqual:original],@"validation does not insert defaults");spawn[@"result"]=@"level:held";check(actionOK(spawn,c),@"actor spawn result");spawn[@"result"]=@"level:count";check(!actionOK(spawn,c),@"scalar spawn result rejected");spawn=VRBehaviorCopy(original);
    spawn[@"nodes"]=@[];check(!actionOK(spawn,c),@"internal spawn field rejected");spawn=VRBehaviorCopy(original);[spawn[@"bindings"] removeObjectForKey:@"signals"];check(!actionOK(spawn,c),@"missing binding map rejected");spawn=VRBehaviorCopy(original);
    spawn[@"transform"]=@{@"position":@[@0,@-1,@0]};check(!actionOK(spawn,c),@"negative root Y rejected");spawn[@"parent"]=actor(@"box");check(actionOK(spawn,c),@"parented negative local Y");spawn=VRBehaviorCopy(original);
    spawn[@"active"]=operation(@"eq",actor(@"box"),variable(@"level:held"));check(actionOK(spawn,c),@"boolean active expression");spawn=VRBehaviorCopy(original);
    NSMutableDictionary *shared=[VRBehaviorProjectContext(logic,scene,catalog,f,nil,@[],YES) mutableCopy];shared[@"prefabs"]=@[prefab];check(actionOK(spawn,shared),@"shared actor-only spawn");
    [prefab[@"inputs"][@"variables"] addObject:@{@"id":@"counter",@"name":@"counter",@"type":@"number"}];spawn[@"bindings"][@"variables"][@"counter"]=@"level:count";check(actionOK(spawn,c),@"persistent slot binding");check(!actionOK(spawn,shared),@"shared persistent capture rejected");spawn[@"bindings"][@"variables"][@"counter"]=@"local:count";check(!actionOK(spawn,c),@"local slot escape rejected");
    check(actionOK(@{@"type":@"destroy",@"target":NSNull.null},c),@"null destroy");check(!actionOK(@{@"type":@"active",@"target":NSNull.null,@"enabled":@YES},c),@"null active rejected");check(!actionOK(@{@"type":@"destroy"},c),@"missing destroy target rejected");
    check(!VRBehaviorProjectError(logic,catalog,scene,@[]),@"actor variable explicit null");[logic[@"variables"][0] removeObjectForKey:@"initial"];check(VRBehaviorProjectError(logic,catalog,scene,@[])!=nil,@"missing actor initial rejected");logic[@"variables"][0][@"initial"]=NSNull.null;
    f[@"locals"]=@[@{@"id":@"last",@"name":@"last",@"type":@"actor",@"initial":NSNull.null}];f[@"returnType"]=@"actor";f[@"actions"]=@[@{@"type":@"return",@"value":variable(@"local:last")}];check(!VRBehaviorFunctionError(f,VRBehaviorContext(logic,scene,catalog,f,nil)),@"actor local and return");
    versionLogic[@"functions"]=@[f];check([VRBehaviorPromoteLogic(versionLogic)[@"version"] intValue]==7,@"actor local return promotion");
    prefab[@"inputs"][@"variables"]=@[];spawn=VRBehaviorCopy(original);prefab[@"inputs"][@"signals"]=@[@{@"id":@"hit",@"name":@"hit",@"type":@"none"}];spawn[@"bindings"][@"signals"][@"hit"]=@"local:ping";check(actionOK(spawn,c),@"legacy scalarless signal channel");
    prefab[@"inputs"][@"portals"]=@[@{@"id":@"exit",@"name":@"exit"}];c[@"levels"]=@[@{@"id":@"b",@"gates":@[@{@"id":@"door"}]}];c[@"levelId"]=@"a";spawn[@"bindings"][@"portals"][@"exit"]=@{@"levelId":@"b",@"actorId":@"door"};check(actionOK(spawn,c),@"portal destination");spawn[@"bindings"][@"portals"][@"exit"]=@{@"levelId":@"b",@"actorId":@"gone"};check(!actionOK(spawn,c),@"missing portal gate rejected");
    c[@"prefabInputs"]=@{@"portals":@[@{@"id":@"out"}]};spawn[@"bindings"][@"portals"][@"exit"]=@{@"levelId":@"binding:out"};check(actionOK(spawn,c),@"nested portal alias");spawn[@"bindings"][@"portals"][@"exit"]=@{@"levelId":@"binding:out",@"actorId":@"door"};check(!actionOK(spawn,c),@"alias override rejected");
    NSMutableDictionary *metadata=[catalog mutableCopy];metadata[@"authoringPrefabs"]=@[prefab];metadata[@"authoringLevels"]=c[@"levels"];metadata[@"authoringLevelId"]=@"a";NSDictionary *lifted=VRBehaviorProjectContext(logic,scene,metadata,f,nil,@[],YES);
    check([lifted[@"prefabs"] isEqual:@[prefab]] && [lifted[@"levels"] isEqual:c[@"levels"]] && [lifted[@"levelId"] isEqual:@"a"] && ![lifted[@"scene"] count] && ![lifted[@"signals"] count],@"shared context retains metadata without scene capture");
    scene[@"prefabActorRequirements"]=@{@"plain":@[]};NSDictionary *external=VRBehaviorContext(logic,scene,catalog,nil,nil);check(!actionOK(@{@"type":@"collision",@"target":actor(@"plain"),@"enabled":@YES},external),@"external actor capabilities remain static");
    NSMutableDictionary *source=VRBehaviorCopy(@{@"id":@"source",@"name":@"Source",@"rootId":@"root",@"objects":@[@{@"id":@"root",@"type":@"entity"}],@"inputs":@{@"actors":@[],@"variables":@[@{@"id":@"a",@"name":@"a",@"type":@"actor"},@{@"id":@"n",@"name":@"n",@"type":@"number"},@{@"id":@"b",@"name":@"b",@"type":@"boolean"},@{@"id":@"s",@"name":@"s",@"type":@"string",@"options":@[@"first",@"second"]}],@"signals":@[],@"portals":@[]}});NSDictionary *savedSource=VRBehaviorCopy(source);
    NSDictionary *synthetic=VRPrefabEditorScene(source,@[]);NSArray *externalVariables=synthetic[@"prefabExternalVariables"];
    check(externalVariables.count==4 && externalVariables[0][@"initial"]==NSNull.null && [externalVariables[1][@"initial"] isEqual:@0] && [externalVariables[2][@"initial"] isEqual:@NO] && [externalVariables[3][@"initial"] isEqual:@"first"],@"source input context defaults are explicit and typed");
    check([source isEqual:savedSource],@"context defaults do not mutate prefab source");
    NSDictionary *syntheticContext=VRBehaviorContext(logic,synthetic,catalog,nil,nil);
    check(!VRBehaviorConditionError(@{@"variable":@"binding:a",@"op":@"eq",@"value":NSNull.null},syntheticContext),@"actor input condition null validates without nil placeholder");
    NSDictionary *bindingLogic=@{@"version":@6,@"variables":@[],@"signals":@[],@"functions":@[],@"rules":@[@{@"id":@"r",@"name":@"r",@"event":@{@"type":@"start"},@"conditions":@[],@"actions":@[@{@"type":@"if",@"condition":operation(@"eq",variable(@"binding:a"),variable(@"binding:a")),@"then":@[],@"else":@[]}]}]};
    check([VRBehaviorPromoteLogicInScene(bindingLogic,synthetic)[@"version"] intValue]==7,@"external actor equality promotion has scene input types");
    check([VRBehaviorPromoteLogic(bindingLogic)[@"version"] intValue]==6,@"legacy wrapper does not invent unknown external types");
    printf("{\"result\":\"PASS_CPU_PRODUCTION_MACOS_AUTHORING\",\"checks\":%lu}\n",(unsigned long)checks);return 0;
}@catch(NSException *exception){fprintf(stderr,"FAIL check %lu: %s\n",(unsigned long)checks,exception.reason.UTF8String);return 1;}}}
