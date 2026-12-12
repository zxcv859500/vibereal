#import "GameUIDraft.h"
#import "GameUIValues.h"

id VRGameUICopy(id value) {
    if (!value) return nil;
    NSData *bytes = [NSJSONSerialization dataWithJSONObject:value options:NSJSONWritingFragmentsAllowed error:nil];
    return bytes ? [NSJSONSerialization JSONObjectWithData:bytes options:NSJSONReadingMutableContainers | NSJSONReadingFragmentsAllowed error:nil] : nil;
}
NSString *VRGameUIID(NSString *prefix) {
    return [prefix stringByAppendingString:[NSUUID.UUID.UUIDString.lowercaseString stringByReplacingOccurrencesOfString:@"-" withString:@""]];
}
NSDictionary *VRGameUIFind(NSArray *rows, NSString *identifier) {
    for (NSDictionary *row in rows) if ([row[@"id"] isEqual:identifier]) return row;
    return nil;
}
NSDictionary *VRGameUINewNode(NSString *type, NSString *parent, NSArray *reference, NSString *imageID) {
    BOOL root = !parent.length;
    NSMutableDictionary *node = [@{@"id":VRGameUIID(@"node_"), @"name":root ? @"화면 루트" : @{@"text":@"텍스트",@"image":@"이미지",@"button":@"버튼",@"container":@"컨테이너"}[type],
        @"type":type, @"parent":parent ?: @"", @"visible":@YES, @"enabled":@YES,
        @"hitTest":[type isEqual:@"button"] ? @"auto" : @"none",
        @"rect":@{@"anchor":@[@0,@0], @"pivot":@[@0,@0], @"position":@[@0,@0], @"size":root ? reference : @[@240,@64]}} mutableCopy];
    if ([type isEqual:@"container"]) [node addEntriesFromDictionary:@{@"layout":@"canvas",@"gap":@8,@"padding":@[@0,@0,@0,@0],@"clip":@YES,@"background":@"#00000000"}];
    else if ([type isEqual:@"image"]) [node addEntriesFromDictionary:@{@"imageId":imageID ?: @"",@"fit":@"contain",@"tint":@"#FFFFFFFF"}];
    else {
        [node addEntriesFromDictionary:@{@"text":[type isEqual:@"button"] ? @"버튼" : @"텍스트",@"fontSize":@24,@"color":@"#FFFFFFFF",@"align":@"left",@"wrap":@YES}];
        if ([type isEqual:@"button"]) { node[@"background"]=@"#2875DFFF"; node[@"align"]=@"center"; }
    }
    return node;
}
NSDictionary *VRGameUINewScreen(NSString *role, NSArray *reference) {
    NSDictionary *root = VRGameUINewNode(@"container",@"",reference,nil);
    return @{@"id":VRGameUIID(@"screen_"),@"name":[@{@"title":@"타이틀",@"hud":@"HUD",@"pause":@"일시 정지",@"overlay":@"오버레이"} objectForKey:role] ?: @"화면",
        @"role":role,@"modal":VRGameUIBoolean([role isEqual:@"title"] || [role isEqual:@"pause"]),@"levels":@[],@"root":root[@"id"],@"nodes":@[root]};
}
NSArray *VRGameUIBindingChoices(NSDictionary *catalog, NSArray *levels, BOOL booleanOnly) {
    NSMutableArray *result=[NSMutableArray array];
    BOOL (^allowed)(NSDictionary *)=^BOOL(NSDictionary *v) { return [v[@"variable"] isKindOfClass:NSString.class] && (booleanOnly ? [v[@"type"] isEqual:@"boolean"] : [@[@"boolean",@"number",@"string",@"stringList"] containsObject:v[@"type"]]); };
    for (NSDictionary *v in catalog[@"game"]) if (allowed(v)) [result addObject:v];
    if (levels.count) for (NSDictionary *v in catalog[@"levels"][levels[0]]) {
        if (!allowed(v)) continue;
        BOOL shared=YES;
        for (NSString *level in levels) {
            BOOL found=NO;
            for (NSDictionary *other in catalog[@"levels"][level]) if ([other[@"variable"] isEqual:v[@"variable"]] && [other[@"type"] isEqual:v[@"type"]]) { found=YES; break; }
            if (!found) { shared=NO; break; }
        }
        if (shared) [result addObject:v];
    }
    return result;
}
static NSSet *descendants(NSDictionary *screen, NSString *identifier) {
    NSMutableSet *found=[NSMutableSet setWithObject:identifier]; BOOL changed=YES;
    while (changed) { changed=NO; for (NSDictionary *n in screen[@"nodes"]) if ([found containsObject:n[@"parent"]] && ![found containsObject:n[@"id"]]) { [found addObject:n[@"id"]]; changed=YES; } }
    return found;
}
// Root counts as depth one. Invalid draft ancestry has no usable depth; never
// offer a parent or append a child that the host's depth16 rule must reject.
static NSUInteger nodeDepth(NSDictionary *screen, NSString *identifier) {
    NSMutableSet *visited=[NSMutableSet set]; NSUInteger depth=0;
    while(identifier.length) {
        if(depth>=16 || [visited containsObject:identifier])return 0;
        NSDictionary *node=VRGameUIFind(screen[@"nodes"],identifier); if(!node)return 0;
        [visited addObject:identifier]; depth++;
        if([identifier isEqual:screen[@"root"]])return [node[@"parent"] length] ? 0 : depth;
        identifier=node[@"parent"];
    }
    return 0;
}
NSArray *VRGameUIParentChoices(NSDictionary *screen, NSString *nodeID) {
    NSSet *excluded=descendants(screen,nodeID); NSMutableArray *result=[NSMutableArray array];
    NSUInteger rootDepth=nodeDepth(screen,nodeID), height=1; if(!rootDepth)return result;
    for(NSDictionary *node in screen[@"nodes"])if([excluded containsObject:node[@"id"]]) {
        NSUInteger depth=nodeDepth(screen,node[@"id"]);if(depth<rootDepth)return result;
        height=MAX(height,depth-rootDepth+1);
    }
    for (NSDictionary *n in screen[@"nodes"]) if ([n[@"type"] isEqual:@"container"] && ![excluded containsObject:n[@"id"]]) {
        NSUInteger depth=nodeDepth(screen,n[@"id"]);
        if(depth && depth+height<=16)[result addObject:n];
    }
    return result;
}

@implementation VRGameUIDraft {
    NSDictionary *_savedScreen;
    NSArray *_questData;
    NSNumber *_requestedUIVersion;
    NSInteger _savedUIVersion;
    BOOL _promotingUI;
    BOOL _promotingStringListUI;
    BOOL _promotingScreenNavigationUI;
    BOOL _promotingConditionalNavigationUI;
}
- (instancetype)initWithState:(NSDictionary *)state {
    if ((self=[super init])) { [self receive:state]; [self reloadSaved]; }
    return self;
}
- (BOOL)pending { return _request != nil; }
- (BOOL)dirty { return _promotingUI || _promotingStringListUI || _promotingScreenNavigationUI || _promotingConditionalNavigationUI || _creating || (_screen && ![_screen isEqual:_savedScreen]); }
- (BOOL)promotingUI { return _promotingUI || _promotingStringListUI || _promotingScreenNavigationUI || _promotingConditionalNavigationUI; }
- (NSInteger)effectiveUIVersion {return _promotingConditionalNavigationUI?5:_promotingScreenNavigationUI?4:_promotingStringListUI?3:_promotingUI?2:_savedUIVersion;}
- (void)reloadSaved {
    if (self.pending || _disconnected) return;
    NSString *identifier=_screen[@"id"];
    _baseRevision=[_latestRevision copy]; _stale=NO; _message=@"저장본을 읽었습니다. 화면 변경은 ‘화면 적용’으로 프로젝트에 반영하세요.";
    if (!VRGameUIFind(_library[@"screens"],identifier)) identifier=[_library[@"screens"] firstObject][@"id"];
    [self selectScreen:identifier];
}
- (void)selectScreen:(NSString *)identifier {
    if (self.pending) return;
    _promotingUI=NO;
    _promotingStringListUI=NO;
    _promotingScreenNavigationUI=NO;
    _promotingConditionalNavigationUI=NO;
    _savedUIVersion=[_library[@"version"] integerValue];
    _screen=VRGameUICopy(VRGameUIFind(_library[@"screens"],identifier)); _savedScreen=VRGameUICopy(_screen); _creating=NO;
}
- (void)createScreen:(NSString *)role {
    if (self.pending) return;
    _promotingUI=NO;
    _promotingStringListUI=NO;
    _promotingScreenNavigationUI=NO;
    _promotingConditionalNavigationUI=NO;
    _savedUIVersion=[_library[@"version"] integerValue];
    _screen=VRGameUICopy(VRGameUINewScreen(role,_library[@"referenceSize"])); _savedScreen=nil; _creating=YES;
}
- (void)promoteStringListUI { _promotingStringListUI=YES; }
- (NSInteger)previewUIVersionForScreen:(NSDictionary *)screen {
    NSInteger version=self.effectiveUIVersion;
    NSArray *nodes=[screen[@"nodes"] isKindOfClass:NSArray.class] ? screen[@"nodes"] : @[];
    for(id rawNode in nodes) {
        if(![rawNode isKindOfClass:NSDictionary.class])continue;
        id rawBindings=[rawNode[@"bindings"] isKindOfClass:NSDictionary.class] ? rawNode[@"bindings"] : @{};
        for(id rawBinding in [rawBindings allValues])
            if([rawBinding isKindOfClass:NSDictionary.class] && [rawBinding[@"type"] isEqual:@"stringList"] && version<3)return 3;
    }
    return version;
}
- (void)duplicateScreen {
    if (self.pending || !_screen) return;
    NSMutableDictionary *copy=VRGameUICopy(_screen); copy[@"id"]=VRGameUIID(@"screen_");
    // Keep the existing valid name; the name field can rename the copy.
    _screen=copy; _savedScreen=nil; _creating=YES;
}
- (void)replaceScreen:(NSDictionary *)screen { if (!self.pending) _screen=VRGameUICopy(screen); }
- (BOOL)acceptButtonConnection:(NSDictionary *)connection node:(NSString *)nodeID replacing:(NSDictionary *)before projectRevision:(NSString *)revision error:(NSString **)error {
    NSDictionary *node=VRGameUIFind(_screen[@"nodes"],nodeID);NSString *issue=nil;
    if(self.pending || _disconnected || _playing || _stale || !revision.length || ![revision isEqual:_baseRevision] || ![revision isEqual:_latestRevision] || ![_screen isEqual:before])issue=@"프로젝트 또는 화면 초안이 바뀌었습니다. 버튼 초안을 보존했습니다.";
    else if(![node[@"type"] isEqual:@"button"] || !connection[@"onClick"])issue=@"편집할 버튼 연결을 찾을 수 없습니다.";
    else if(connection[@"uiVersion"] && ![@[@2,@3,@4,@5,@6] containsObject:connection[@"uiVersion"]])issue=@"버튼 연결에는 UI 형식 2~6 중 하나를 명시해야 합니다.";
    NSInteger requestedVersion=[connection[@"uiVersion"] integerValue];
    BOOL promote=requestedVersion>=2 && requestedVersion>_savedUIVersion;
    NSString *kind=[connection[@"onClick"] isKindOfClass:NSDictionary.class]?connection[@"onClick"][@"kind"]:@"";
    NSInteger required=[kind isEqual:@"branch"]?5:[kind isEqual:@"screen"]?4:2;
    if(!issue && connection[@"onClick"]!=NSNull.null && self.effectiveUIVersion<required && (!promote || requestedVersion<required))issue=required==5?@"조건 대화 분기를 쓰려면 UI 형식 5 승격을 명시적으로 선택하세요.":required==4?@"대화 페이지 이동을 쓰려면 UI 형식 4 승격을 명시적으로 선택하세요.":@"버튼 동작을 쓰려면 UI 형식 2 승격을 명시적으로 선택하세요.";
    if(issue){if(error)*error=issue;return NO;}
    NSMutableDictionary *copy=VRGameUICopy(_screen);NSMutableDictionary *edited=(NSMutableDictionary *)VRGameUIFind(copy[@"nodes"],nodeID);
    if(connection[@"onClick"]==NSNull.null)[edited removeObjectForKey:@"onClick"];else edited[@"onClick"]=VRGameUICopy(connection[@"onClick"]);
    _screen=copy;_promotingUI=_promotingUI || (promote && requestedVersion==2);_promotingStringListUI=_promotingStringListUI || (promote && requestedVersion==3);_promotingScreenNavigationUI=_promotingScreenNavigationUI || (promote && requestedVersion==4);_promotingConditionalNavigationUI=_promotingConditionalNavigationUI || (promote && requestedVersion==5);return YES;
}
- (BOOL)acceptCanvasScreen:(NSDictionary *)after replacing:(NSDictionary *)before projectRevision:(NSString *)revision error:(NSString **)error {
    NSString *issue=nil;
    if(self.pending || _disconnected || _playing || _stale || !revision.length || ![revision isEqual:_baseRevision] || ![revision isEqual:_latestRevision])
        issue=@"프로젝트 상태가 바뀌었습니다. 초안을 보존했습니다. 최신 미리보기를 확인하세요.";
    else if(!before || ![_screen isEqual:before] || ![after isKindOfClass:NSDictionary.class] || ![after[@"id"] isEqual:before[@"id"]] || ![after[@"root"] isEqual:before[@"root"]])
        issue=@"화면 초안이 바뀌었습니다. 조작을 취소하고 기존 초안을 보존했습니다.";
    NSDictionary *copy=issue ? nil : VRGameUICopy(after);
    if(!issue && !copy)issue=@"캔버스 변경을 읽지 못했습니다. 초안을 보존했습니다.";
    if(issue){if(error)*error=issue;return NO;}
    _screen=copy;return YES;
}
- (NSString *)addNode:(NSString *)type imageID:(NSString *)imageID parent:(NSString *)parent {
    if (self.pending || !_screen || [_screen[@"nodes"] count]>=256) return nil;
    NSDictionary *p=VRGameUIFind(_screen[@"nodes"],parent);
    if (![p[@"type"] isEqual:@"container"]) parent=_screen[@"root"];
    NSUInteger depth=nodeDepth(_screen,parent); if(!depth || depth>=16)return nil;
    NSMutableDictionary *copy=VRGameUICopy(_screen); NSMutableArray *nodes=copy[@"nodes"];
    NSDictionary *node=VRGameUINewNode(type,parent,_library[@"referenceSize"],imageID); [nodes addObject:node]; _screen=copy;
    return node[@"id"];
}
- (BOOL)deleteNode:(NSString *)identifier {
    if (self.pending || !_screen || [identifier isEqual:_screen[@"root"]]) return NO;
    NSSet *remove=descendants(_screen,identifier); NSMutableDictionary *copy=VRGameUICopy(_screen); NSMutableArray *keep=[NSMutableArray array];
    for (NSDictionary *n in copy[@"nodes"]) if (![remove containsObject:n[@"id"]]) [keep addObject:n];
    copy[@"nodes"]=keep; _screen=copy; return YES;
}
- (BOOL)moveNode:(NSString *)identifier offset:(NSInteger)offset {
    if (self.pending || !_screen || !identifier || (offset!=-1 && offset!=1) || [identifier isEqual:_screen[@"root"]]) return NO;
    NSMutableDictionary *copy=VRGameUICopy(_screen); NSMutableArray *nodes=copy[@"nodes"]; NSDictionary *node=VRGameUIFind(nodes,identifier);
    if (!node) return NO;
    NSInteger index=[nodes indexOfObject:node], adjacent=index+offset;
    while (adjacent>=0 && adjacent<(NSInteger)nodes.count && ![nodes[adjacent][@"parent"] isEqual:node[@"parent"]]) adjacent+=offset;
    if (adjacent<0 || adjacent>=(NSInteger)nodes.count) return NO;
    [nodes exchangeObjectAtIndex:index withObjectAtIndex:adjacent]; _screen=copy; return YES;
}
- (NSDictionary *)beginCommand:(NSDictionary *)command error:(NSString **)error {
    NSString *issue=nil;
    if (self.pending) issue=@"이전 작업의 저장 결과를 확인하고 있습니다.";
    else if (_disconnected) issue=@"호스트 연결이 끊겼습니다. 초안을 보존했습니다. 연결 복구 후 저장된 프로젝트를 확인하세요.";
    else if (_playing) issue=@"플레이를 중지한 뒤 게임 UI를 편집하세요.";
    else if (_stale || !_baseRevision.length || ![_baseRevision isEqual:_latestRevision]) issue=@"프로젝트가 외부에서 변경되었습니다. 초안을 보존했습니다. 내용을 확인한 뒤 ‘저장본 다시 읽기’를 선택하세요.";
    NSMutableDictionary *request=[command mutableCopy]; request[@"baseProjectRevision"]=_baseRevision ?: @""; request[@"uiRequestId"]=VRGameUIID(@"ui_");
    if(self.promotingUI && [command[@"type"] isEqual:@"gameUIScreenSet"])request[@"uiVersion"]=@(self.effectiveUIVersion);
    NSMutableDictionary *wire=[request mutableCopy]; wire[@"ipc"]=@{@"session":@"SSSSSSSSSSSSSSSSSSSSSSSSSS",@"seq":@9007199254740991ULL};
    NSData *bytes=[NSJSONSerialization dataWithJSONObject:wire options:NSJSONWritingWithoutEscapingSlashes error:nil];
    if (!issue && (!bytes || bytes.length>3*1024*1024)) issue=@"화면 변경이 3 MiB 전송 한도를 넘습니다. 초안을 보존했습니다. 변경 범위를 줄여 주세요.";
    if (issue) { if(error)*error=issue; return nil; }
    _request=VRGameUICopy(request);_requestedUIVersion=[request[@"type"] isEqual:@"gameUIScreenSet"]?(request[@"uiVersion"] ?: @(self.effectiveUIVersion)):nil; _message=@"저장 결과를 확인하고 있습니다…"; return request;
}
- (void)failRequest:(NSString *)message { _request=nil;_requestedUIVersion=nil; _message=[message copy] ?: @"변경을 적용하지 못했습니다. 초안을 보존했습니다."; }
- (BOOL)receive:(NSDictionary *)packet {
    NSString *type=packet[@"type"];
    if ([type isEqual:@"connectionError"]) { _disconnected=YES; [self failRequest:@"호스트 연결이 끊겼습니다. 저장 결과를 확인할 수 없습니다. 초안을 보존했습니다."]; return NO; }
    if ([type isEqual:@"notice"] && self.pending && [packet[@"uiRequestId"] isEqual:_request[@"uiRequestId"]] && ![packet[@"pending"] boolValue]) { [self failRequest:packet[@"message"]]; return NO; }
    if (![type isEqual:@"state"]) return NO;
    _latestRevision=[packet[@"projectRevision"] isKindOfClass:NSString.class] ? [packet[@"projectRevision"] copy] : @"";
    _playing=[packet[@"playing"] boolValue];
    _libraryExists=[packet[@"gameUI"] isKindOfClass:NSDictionary.class];
    _library=_libraryExists ? packet[@"gameUI"] : @{@"version":@1,@"referenceSize":@[@1280,@720],@"images":@[],@"screens":@[]};
    _levels=[packet[@"levels"] isKindOfClass:NSArray.class] ? packet[@"levels"] : @[];
    _bindingOptions=[packet[@"gameUIBindingOptions"] isKindOfClass:NSDictionary.class] ? packet[@"gameUIBindingOptions"] : @{};
    _questData=[packet[@"gameUIQuestData"] isKindOfClass:NSArray.class] ? packet[@"gameUIQuestData"] : @[];
    _actionContext=[packet[@"gameUIActionContext"] isKindOfClass:NSDictionary.class] ? packet[@"gameUIActionContext"] : @{};
    NSDictionary *receipt=packet[@"gameUIReceipt"];
    BOOL matching=self.pending && [receipt[@"requestId"] isEqual:_request[@"uiRequestId"]] && [receipt[@"type"] isEqual:_request[@"type"]] && [receipt[@"projectRevision"] isEqual:_latestRevision];
    NSString *operation=_request[@"type"];
    NSString *screenID=_request[@"screen"][@"id"] ?: _request[@"screenId"], *imageID=_request[@"imageId"];
    if([operation isEqual:@"gameUIQuestDataSet"] && ![packet[@"gameUIQuestData"] isEqual:_request[@"questData"]])matching=NO;
    if([operation isEqual:@"gameUIDialogueCreate"])screenID=receipt[@"screenId"];
    if (screenID && ![receipt[@"screenId"] isEqual:screenID]) matching=NO;
    if (imageID && ![receipt[@"imageId"] isEqual:imageID]) matching=NO;
    if(matching && [operation isEqual:@"gameUIDialogueCreate"] && !VRGameUIFind(_library[@"screens"],screenID)) {
        [self failRequest:@"대화 화면 작성 응답에 저장된 화면이 없습니다. 최신 저장본을 확인하세요."];_stale=YES;return NO;
    }
    if(self.pending && [operation isEqual:@"gameUIQuestDataSet"] && [receipt[@"requestId"] isEqual:_request[@"uiRequestId"]] && [receipt[@"type"] isEqual:operation] && [receipt[@"projectRevision"] isEqual:_latestRevision] && ![_questData isEqual:_request[@"questData"]]) {
        [self failRequest:@"퀘스트·보상 저장 응답이 요청 데이터와 다릅니다. 최신 프로젝트 상태를 확인하세요."];_stale=YES;return NO;
    }
    if(matching && [_request[@"type"] isEqual:@"gameUIScreenSet"] && (![VRGameUIFind(_library[@"screens"],screenID) isEqual:_request[@"screen"]] || ![_library[@"version"] isEqual:_requestedUIVersion])) {
        [self failRequest:@"저장 응답의 화면 또는 UI 형식이 요청과 다릅니다. 초안을 보존했습니다. 저장본을 확인하세요."];_stale=YES;return NO;
    }
    if (matching) {
        _baseRevision=[_latestRevision copy]; _stale=NO; _request=nil;_requestedUIVersion=nil;
        if ([operation isEqual:@"gameUIScreenSet"] || [operation isEqual:@"gameUIDialogueCreate"]) [self selectScreen:screenID];
        else if ([operation isEqual:@"gameUIScreenDelete"]) [self selectScreen:[_library[@"screens"] firstObject][@"id"]];
        else if ([operation isEqual:@"gameUIReferenceSet"] || [operation isEqual:@"gameUIInitialize"]) [self selectScreen:_screen[@"id"]];
        _message=@"프로젝트에 적용했습니다. 파일로 보관하려면 프로젝트 메뉴에서 저장하세요."; return YES;
    }
    if (_baseRevision.length && ![_baseRevision isEqual:_latestRevision]) {
        _stale=YES; _message=@"프로젝트가 외부에서 변경되었습니다. 초안은 유지됩니다. 확인 후 ‘저장본 다시 읽기’를 선택하세요.";
    }
    return NO;
}
@end
