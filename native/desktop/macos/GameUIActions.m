#import "GameUIActions.h"
#import "BehaviorValidation.h"

static id match(NSArray *rows,id key,NSString *field) {
    for(NSDictionary *row in rows)if([row[field] isEqual:key])return row;return nil;
}
static NSDictionary *signature(NSDictionary *function) {
    NSMutableArray *parameters=[NSMutableArray array];
    for(NSDictionary *p in function[@"parameters"]) {
        [parameters addObject:@{@"id":p[@"id"],@"type":p[@"type"]}];
    }
    [parameters sortUsingDescriptors:@[[NSSortDescriptor sortDescriptorWithKey:@"id" ascending:YES]]];
    return @{@"parameters":parameters,@"returnType":function[@"returnType"] ?: @"void"};
}
static NSArray *intersection(NSArray *contexts,NSString *field) {
    NSMutableArray *out=[NSMutableArray array];
    for(NSDictionary *candidate in [contexts firstObject][field]) {
        BOOL common=YES;id key=[field isEqual:@"variables"]?VRVariableReference(candidate):candidate[[field isEqual:@"signals"]?@"name":@"id"];
        for(NSDictionary *context in contexts) {
            NSDictionary *other=nil;
            if([field isEqual:@"variables"])other=VRReferencedVariable(context[field],key);else other=match(context[field],key,[field isEqual:@"signals"]?@"name":@"id");
            if(!other){common=NO;break;}
            if([field isEqual:@"variables"] && (![candidate[@"type"] isEqual:other[@"type"]] || ![(candidate[@"options"] ?: @[]) isEqual:(other[@"options"] ?: @[])])){common=NO;break;}
            if([field isEqual:@"signals"] && ![candidate[@"type"] isEqual:other[@"type"]]){common=NO;break;}
            if([field isEqual:@"functions"] && ![signature(candidate) isEqual:signature(other)]){common=NO;break;}
        }
        if(common)[out addObject:candidate];
    }return out;
}
NSDictionary *VRGameUIActionContext(NSDictionary *host,NSDictionary *screen,NSString *revision,NSString **error) {
    if(![host isKindOfClass:NSDictionary.class] || ![host[@"version"] isEqual:@1] || ![host[@"actionVersion"] isEqual:@7] || !revision.length || ![host[@"projectRevision"] isEqual:revision] || ![host[@"levels"] isKindOfClass:NSArray.class]) {
        if(error)*error=@"버튼 행동 문맥이 없거나 프로젝트 버전이 바뀌었습니다. 초안을 보존한 뒤 최신 저장본을 확인하세요.";return nil;
    }
    NSArray *ids=screen[@"levels"] ?: @[];BOOL explicit=ids.count>0;
    NSMutableArray *selected=[NSMutableArray array],*contexts=[NSMutableArray array],*destinations=[NSMutableArray array];
    for(NSString *identifier in ids)if(!match(host[@"levels"],identifier,@"id")){if(error)*error=@"화면에 없는 적용 레벨이 있습니다. 적용 레벨을 수정하세요.";return nil;}
    for(NSDictionary *level in host[@"levels"])if(!explicit || [ids containsObject:level[@"id"]])[selected addObject:level];
    if(!selected.count){if(error)*error=@"버튼 행동에 적용할 실제 레벨이 없습니다.";return nil;}
    if(explicit)for(NSDictionary *level in host[@"levels"])if(![ids containsObject:level[@"id"]])[destinations addObject:level];
    NSMutableDictionary *catalog=[host[@"catalog"] mutableCopy] ?: [NSMutableDictionary dictionary];
    catalog[@"authoringPrefabs"]=host[@"prefabs"] ?: @[];catalog[@"authoringLevels"]=destinations;
    for(NSDictionary *level in selected) {
        NSMutableDictionary *logic=[level[@"logic"] mutableCopy] ?: [NSMutableDictionary dictionary];
        if(!explicit){NSMutableArray *game=[NSMutableArray array];for(NSDictionary *v in logic[@"variables"])if([v[@"scope"] isEqual:@"game"])[game addObject:v];logic[@"variables"]=game;logic[@"signals"]=@[];logic[@"functions"]=@[];}
        catalog[@"authoringLevelId"]=level[@"id"];
        NSMutableDictionary *context=[VRBehaviorProjectContext(logic,explicit?level[@"scene"]:@{},[catalog copy],nil,nil,host[@"projectFunctions"],NO) mutableCopy];
        NSMutableDictionary *scene=[context[@"scene"] mutableCopy] ?: [NSMutableDictionary dictionary];
        scene[@"assets"]=host[@"audioAssets"] ?: @[];context[@"scene"]=scene;
        context[@"uiAction"]=@YES;context[@"uiExplicitLevels"]=@(explicit);context[@"uiLevelName"]=level[@"name"] ?: level[@"id"];context[@"uiRevision"]=revision;
        context[@"objects"]=context[@"scene"][@"objects"] ?: @[];
        [contexts addObject:context];
    }
    NSMutableDictionary *common=[[contexts firstObject] mutableCopy];
    for(NSString *key in @[@"variables",@"signals",@"functions"])common[key]=intersection(contexts,key);
    common[@"scene"]=@{@"objects":intersection(contexts,@"objects"),@"assets":host[@"audioAssets"] ?: @[]};
    common[@"uiContexts"]=contexts;common[@"levels"]=destinations;
    NSMutableArray *screenTargets=[NSMutableArray array];
    for(NSDictionary *candidate in host[@"uiScreens"] ?: @[]) {
        if(![candidate[@"role"] isEqual:@"pause"] || ![candidate[@"modal"] boolValue])continue;
        NSArray *targetLevels=candidate[@"levels"] ?: @[];BOOL applies=YES;
        if(!explicit)applies=targetLevels.count==0;
        else for(NSString *identifier in ids)if(targetLevels.count && ![targetLevels containsObject:identifier]){applies=NO;break;}
        if(applies)[screenTargets addObject:@{@"id":candidate[@"id"] ?: @"",@"name":candidate[@"name"] ?: candidate[@"id"] ?: @""}];
    }
    common[@"screenTargets"]=screenTargets;
    return common;
}
NSString *VRGameUIConnectionError(id connection,NSDictionary *context) {
    if(!connection || connection==NSNull.null)return nil;
    if(![connection isKindOfClass:NSDictionary.class])return @"버튼 연결 객체가 필요합니다.";
    NSString *kind=connection[@"kind"];
    if([kind isEqual:@"intent"]){if([connection count]!=2 || ![@[@"newGame",@"pause",@"resume",@"restart",@"returnToTitle"] containsObject:connection[@"intent"]])return @"게임 동작은 새 게임·일시 정지·재개·재시작·타이틀 복귀 중 하나입니다.";return nil;}
    if([kind isEqual:@"screen"]){if([connection count]!=2 || ![connection[@"screenId"] isKindOfClass:NSString.class])return @"대화 페이지 이동에 대상 화면이 필요합니다.";for(NSDictionary *target in context[@"screenTargets"] ?: @[])if([target[@"id"] isEqual:connection[@"screenId"]])return nil;return @"적용 레벨에서 사용할 수 있는 모달 대화 페이지를 선택하세요.";}
    if([kind isEqual:@"branch"]){
        if([connection count]!=4 || ![connection[@"variable"] isKindOfClass:NSString.class] || ![connection[@"trueScreenId"] isKindOfClass:NSString.class] || ![connection[@"falseScreenId"] isKindOfClass:NSString.class])return @"조건 분기에는 boolean 변수와 참·거짓 대화 페이지가 필요합니다.";
        if(!context)return @"조건 변수 문맥을 확인하세요.";
        NSDictionary *variable=VRReferencedVariable(context[@"variables"],connection[@"variable"]);
        if(![variable[@"type"] isEqual:@"boolean"] || [variable[@"scope"] isEqual:@"entity"])return @"조건 분기에는 적용 레벨 모두에 선언된 boolean 변수가 필요합니다.";
        if([connection[@"trueScreenId"] isEqual:connection[@"falseScreenId"]])return @"참·거짓 조건은 서로 다른 대화 페이지를 선택해야 합니다.";
        for(NSString *field in @[@"trueScreenId",@"falseScreenId"]){BOOL found=NO;for(NSDictionary *target in context[@"screenTargets"] ?: @[])if([target[@"id"] isEqual:connection[field]]){found=YES;break;}if(!found)return @"적용 레벨에서 사용할 수 있는 모달 대화 페이지를 선택하세요.";}
        return nil;
    }
    if(![kind isEqual:@"actions"] || [connection count]!=2)return @"버튼 연결은 게임 동작, 대화 이동, 조건 분기 또는 행동 목록입니다.";
    if(!context)return @"버튼 행동 문맥을 확인하세요.";
    return VRBehaviorActionsError(connection[@"actions"],context,16);
}
NSString *VRGameUIScreenActionsError(NSDictionary *screen,NSDictionary *host,NSString *revision) {
    NSDictionary *context=nil;
    for(NSDictionary *node in screen[@"nodes"])if(node[@"onClick"]) {
        NSString *issue=nil;
        if(![node[@"onClick"][@"kind"] isEqual:@"intent"] && !context)context=VRGameUIActionContext(host,screen,revision,&issue);
        if(!issue)issue=VRGameUIConnectionError(node[@"onClick"],context);
        if(issue)return [NSString stringWithFormat:@"버튼 ‘%@’: %@",node[@"name"] ?: node[@"id"],issue];
    }return nil;
}
NSDictionary *VRGameUIConnectionDraft(id connection,NSInteger currentVersion,BOOL optIn,NSDictionary *context,NSString **error) {
    connection=connection ?: NSNull.null;NSString *issue=VRGameUIConnectionError(connection,context);
    if(issue){if(error)*error=issue;return nil;}
    // None cannot create a new format change, even if the checkbox was checked.
    // A prior accepted action or saved UI2–UI5 keeps its format until reset.
    NSInteger required=connection!=NSNull.null && [connection[@"kind"] isEqual:@"branch"]?5:connection!=NSNull.null && [connection[@"kind"] isEqual:@"screen"]?4:2;
    BOOL upgrade=currentVersion>=required || (connection!=NSNull.null && optIn);
    if(connection!=NSNull.null && !upgrade){if(error)*error=required==5?@"조건 대화 분기를 저장하려면 ‘UI 형식 5’ 승격을 선택하세요.":required==4?@"대화 페이지 이동을 저장하려면 ‘UI 형식 4’ 승격을 선택하세요.":@"버튼 동작을 저장하려면 ‘UI 형식 2’ 승격을 선택하세요.";return nil;}
    NSMutableDictionary *result=[@{@"onClick":connection} mutableCopy];if(upgrade)result[@"uiVersion"]=@(MAX(currentVersion,required));return result;
}
NSString *VRGameUIConnectionSummary(NSDictionary *connection) {
    if(!connection)return @"동작 없음";
    if([connection[@"kind"] isEqual:@"actions"])return [NSString stringWithFormat:@"행동 목록 · %lu개",(unsigned long)[connection[@"actions"] count]];
    if([connection[@"kind"] isEqual:@"screen"])return [NSString stringWithFormat:@"대화 페이지 이동 · %@",connection[@"screenId"] ?: @"?"];
    if([connection[@"kind"] isEqual:@"branch"])return [NSString stringWithFormat:@"조건 대화 분기 · %@",connection[@"variable"] ?: @"?"];
    NSDictionary *labels=@{@"newGame":@"새 게임",@"pause":@"일시 정지",@"resume":@"재개",@"restart":@"재시작",@"returnToTitle":@"타이틀 복귀"};
    return labels[connection[@"intent"]] ?: @"기존 연결 · 확인 필요";
}
