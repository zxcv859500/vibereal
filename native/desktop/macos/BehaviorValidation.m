#import "BehaviorValidation.h"
#import "ActorRequirements.h"

static BOOL scalar(NSString *type) { return [@[@"boolean",@"number",@"string"] containsObject:type]; }
static BOOL plain(id value) {return [value isKindOfClass:NSString.class] || [value isKindOfClass:NSNumber.class];}
static id literal(id value) {return plain(value)?value:([value isKindOfClass:NSDictionary.class] && [value[@"kind"] isEqual:@"literal"]?value[@"value"]:nil);}
static BOOL taskNameValid(id name) {
    if(![name isKindOfClass:NSString.class] || [name lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4>80)return NO;
    // Match Go's Unicode White_Space; Cocoa also trims U+200B, which is a
    // valid literal task-name character. Never normalize the task identity.
    for(NSUInteger i=0;i<[name length];i++) {
        unichar ch=[name characterAtIndex:i];
        BOOL space=(ch>=9 && ch<=13) || ch==0x20 || ch==0x85 || ch==0xa0 || ch==0x1680 ||
            (ch>=0x2000 && ch<=0x200a) || ch==0x2028 || ch==0x2029 || ch==0x202f || ch==0x205f || ch==0x3000;
        if(!space)return YES;
    }return NO;
}
static NSString *timelineFields(NSDictionary *action,NSArray *required,NSArray *optional) {
    for(NSString *key in required)if(!action[key] || action[key]==NSNull.null)return @"대기·작업·보간 행동에 필요한 값이 없습니다.";
    for(NSString *key in action)if(![required containsObject:key] && ![optional containsObject:key])return @"대기·작업·보간 행동에 지원하지 않는 필드가 있습니다.";
    return nil;
}
static NSString *typed(id value,NSString *expected,NSDictionary *context) {
    NSString *error;NSString *actual=VRExpressionType(value,context,&error);
    if(error)return error;
    if(![actual isEqual:expected])return [NSString stringWithFormat:@"필요한 자료형 %@와 현재 값 %@가 다릅니다.",expected ?: @"없음",actual ?: @"없음"];
    return nil;
}
static BOOL named(NSDictionary *v) {
    NSString *identifier=v[@"id"],*name=v[@"name"];
    NSCharacterSet *invalid=[[NSCharacterSet characterSetWithCharactersInString:@"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"] invertedSet];
    return [identifier isKindOfClass:NSString.class] && identifier.length>0 && identifier.length<=64 && [identifier rangeOfCharacterFromSet:invalid].location==NSNotFound && [name isKindOfClass:NSString.class] && [name stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length>0 && [name lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4<=80;
}
NSDictionary *VRBehaviorContext(NSDictionary *logic,NSDictionary *scene,NSDictionary *catalog,NSDictionary *function,NSDictionary *event) {
    return VRBehaviorProjectContext(logic,scene,catalog,function,event,@[],NO);
}
NSDictionary *VRBehaviorProjectContext(NSDictionary *logic,NSDictionary *scene,NSDictionary *catalog,NSDictionary *function,NSDictionary *event,NSArray *projectFunctions,BOOL projectScope) {
    NSMutableArray *variables=[projectScope?@[]:(logic[@"variables"] ?: @[]) mutableCopy];
    if(!projectScope)[variables addObjectsFromArray:scene[@"prefabExternalVariables"] ?: @[]];
    for(NSDictionary *local in function[@"locals"]) {NSMutableDictionary *v=[local mutableCopy];v[@"scope"]=@"local";[variables addObject:v];}
    NSMutableDictionary *context=[@{@"variables":variables,@"signals":logic[@"signals"] ?: @[],@"functions":logic[@"functions"] ?: @[],@"catalog":catalog ?: @{},@"scene":scene ?: @{},@"event":event ?: @{}} mutableCopy];
    context[@"projectFunctions"]=projectFunctions ?: @[];
    context[@"projectFunction"]=@(projectScope);
    if(!projectScope && scene[@"prefabExternalSignals"])context[@"signals"]=[(logic[@"signals"] ?: @[]) arrayByAddingObjectsFromArray:scene[@"prefabExternalSignals"]];
    if(projectScope){context[@"scene"]=@{};context[@"signals"]=@[];context[@"functions"]=@[];context[@"event"]=@{};}
    if(function)context[@"function"]=function;return context;
}
NSDictionary *VRBehaviorCalledFunction(NSDictionary *action,NSDictionary *context) {
    if(action[@"scope"] && ![action[@"scope"] isEqual:@"project"])return nil;
    return VRBehaviorDescriptor(context[[action[@"scope"] isEqual:@"project"]?@"projectFunctions":@"functions"],action[@"function"]);
}
static NSString *actorError(id value,NSDictionary *context,BOOL collision) {
    if([context[@"projectFunction"] boolValue] && (![value isKindOfClass:NSDictionary.class] || ![value[@"kind"] isEqual:@"parameter"]))return @"공용 함수의 대상 액터는 함수 인자로 전달하세요.";
    if(![value isKindOfClass:NSString.class]) {NSString *error=typed(value,@"actor",context);if(error)return error;}
    return VRActorRequirementError(value,context,@"",collision);
}
static NSString *variableValue(NSDictionary *clause,NSDictionary *context,BOOL condition) {
    NSDictionary *v=VRReferencedVariable(context[@"variables"],clause[@"variable"]);NSString *kind=clause[@"type"],*expected=v[@"type"];
    if(!v)return @"참조할 변수가 없습니다.";
    if([kind isEqual:@"toggle"])return [expected isEqual:@"boolean"]?nil:@"반전에는 참/거짓 변수가 필요합니다.";
    if([kind isEqual:@"add"] && ![expected isEqual:@"number"])return @"더하기에는 숫자 변수가 필요합니다.";
    if(condition && ![expected isEqual:@"number"] && ![@[@"eq",@"ne"] containsObject:clause[@"op"]])return @"순서 비교는 숫자 변수에만 사용할 수 있습니다.";
    id value=clause[@"value"],raw=literal(value);
    if((condition || [kind isEqual:@"set"]) && [v[@"options"] count] && raw && ![v[@"options"] containsObject:raw])return @"허용 상태 목록에 없는 직접 입력 값입니다.";
    return typed(value,expected,context);
}
NSString *VRBehaviorConditionError(NSDictionary *condition,NSDictionary *context) {return variableValue(condition,context,YES);}
NSString *VRBehaviorActionError(NSDictionary *a,NSDictionary *c) {
    NSString *kind=a[@"type"],*error;
    BOOL task=[kind isEqual:@"startTask"],tween=[@[@"tweenMove",@"tweenRotate"] containsObject:kind];
    if(task || [kind isEqual:@"cancelTask"] || [kind isEqual:@"wait"] || tween) {
        NSArray *required=task?@[@"type",@"name",@"target",@"function",@"arguments"]:[kind isEqual:@"cancelTask"]?@[@"type",@"name",@"target"]:tween?@[@"type",@"target",@"value",@"seconds",@"easing"]:@[@"type",@"seconds"];
        if((error=timelineFields(a,required,task?@[@"scope"]:@[])))return error;
        if(task || [kind isEqual:@"cancelTask"]) {
            if(!taskNameValid(a[@"name"]))return @"작업 이름은 공백이 아닌 1~80자 직접 문자열이어야 합니다. 공백과 대소문자는 그대로 구분합니다.";
            if((error=actorError(a[@"target"],c,NO)))return error;
            if(!task)return nil;
        } else {
            if((error=typed(a[@"seconds"],@"number",c)))return error;
            id seconds=literal(a[@"seconds"]);if(seconds && ([seconds doubleValue]<0 || [seconds doubleValue]>600))return @"대기·보간 시간은 0~600초여야 합니다.";
            if(!tween)return nil;
            if(![@[@"linear",@"easeIn",@"easeOut",@"easeInOut"] containsObject:a[@"easing"]])return @"보간 방식은 목록의 네 가지 방식 중에서 선택하세요.";
            if((error=actorError(a[@"target"],c,NO)))return error;
            if((error=VRActorRequirementError(a[@"target"],c,@"tween",NO)))return error;
        }
    }
    if([c[@"projectFunction"] boolValue] && [@[@"emit",@"portal"] containsObject:kind])return @"공용 함수에서 신호·레벨 이동은 사용할 수 없습니다. 호출자가 반환값을 받은 뒤 수행하세요.";
    if([@[@"set",@"add",@"toggle"] containsObject:kind])return variableValue(a,c,NO);
    if([kind isEqual:@"emit"]) {
        NSDictionary *signal;for(NSDictionary *s in c[@"signals"])if([s[@"name"] isEqual:a[@"name"]])signal=s;
        return signal && ![signal[@"type"] isEqual:@"none"]?typed(a[@"payload"],signal[@"type"],c):(a[@"payload"]?@"선언하지 않은 신호에는 전달값을 넣을 수 없습니다.":nil);
    }
    if(tween || [@[@"move",@"rotate",@"visible",@"collision"] containsObject:kind]) {
        if((error=actorError(a[@"target"],c,[kind isEqual:@"collision"])))return error;
        if([@[@"visible",@"collision"] containsObject:kind])return typed(a[@"enabled"],@"boolean",c);
        NSArray *v=a[@"value"];if(![v isKindOfClass:NSArray.class] || v.count!=3)return @"X·Y·Z 세 값이 필요합니다.";
        for(id axis in v)if((error=typed(axis,@"number",c)))return error;
        NSString *idValue=[a[@"target"] isKindOfClass:NSString.class]?a[@"target"]:([a[@"target"][@"kind"] isEqual:@"actor"]?a[@"target"][@"actor"]:nil);
        NSDictionary *object=VRBehaviorDescriptor(c[@"scene"][@"objects"],idValue);
        for(NSUInteger i=0;i<3;i++) {id n=literal(v[i]);if(!n)continue;double low=-360,high=360;
            if([@[@"move",@"tweenMove"] containsObject:kind]) {low=-64;high=64;if(i==1 && object && !c[@"scene"][@"prefabActorRequirements"][idValue ?: @""] && ![c[@"scene"][@"prefabRootId"] isEqual:idValue] && ![object[@"parentId"] length]){low=0;high=12;}}
            if([n doubleValue]<low || [n doubleValue]>high)return @"직접 지정한 위치·회전이 대상 액터의 허용 범위를 벗어납니다.";
        }return nil;
    }
    if([@[@"message",@"win",@"lose"] containsObject:kind]) {
        id text=a[@"text"];
        if([text isKindOfClass:NSString.class]) {
            if(![text stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length || [text lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4>240)return @"직접 문구는 공백이 아닌 1~240자여야 합니다.";return nil;
        }
        if((error=typed(text,@"string",c)))return error;
        id raw=literal(text);if(raw && ![raw stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length)return @"게임 문구는 공백만일 수 없습니다.";return nil;
    }
    if([kind isEqual:@"if"])return typed(a[@"condition"],@"boolean",c);
    if([kind isEqual:@"return"]) {
        NSDictionary *f=c[@"function"];if(!f)return @"반환은 함수 안에서만 사용할 수 있습니다.";
        return [f[@"returnType"] isEqual:@"void"]?(a[@"value"]?@"반환값 없는 함수에서 값을 반환할 수 없습니다.":nil):typed(a[@"value"],f[@"returnType"],c);
    }
    if(task || [kind isEqual:@"call"]) {
        if([c[@"projectFunction"] boolValue] && ![a[@"scope"] isEqual:@"project"])return @"공용 함수에서는 프로젝트 공용 함수만 호출할 수 있습니다.";
        NSDictionary *f=VRBehaviorCalledFunction(a,c);if(!f)return @"선택한 범위에 호출할 함수가 없습니다.";
        if(task && ![f[@"returnType"] isEqual:@"void"])return @"작업 시작은 반환값 없는 함수만 사용할 수 있습니다. 결과가 필요하면 일반 함수 실행을 사용하세요.";
        NSArray *args=a[@"arguments"];if(![args isKindOfClass:NSArray.class])return @"함수 인자 목록이 필요합니다.";
        NSMutableSet *seen=[NSMutableSet set];
        for(NSDictionary *arg in args) {
            NSString *key=arg[@"parameter"];NSDictionary *p=VRBehaviorDescriptor(f[@"parameters"],key);
            if(!p || !key || [seen containsObject:key])return @"없거나 중복된 인자 연결을 수정하거나 명시적으로 제거하세요.";
            [seen addObject:key];if((error=typed(arg[@"value"],p[@"type"],c)))return error;
            if([p[@"type"] isEqual:@"actor"]) {
                if((error=VRActorRequirementsError(p[@"requires"])))return error;
                if((error=actorError(arg[@"value"],c,[p[@"requiresCollision"] boolValue])))return error;
                for(NSString *requirement in p[@"requires"])if((error=VRActorRequirementError(arg[@"value"],c,requirement,NO)))return error;
            }
        }
        if(seen.count!=[f[@"parameters"] count])return @"모든 함수 인자에 값을 연결하세요.";
        if(a[@"result"]) {
            if([f[@"returnType"] isEqual:@"void"])return @"반환값 없는 함수는 결과 저장을 지정할 수 없습니다.";
            NSDictionary *v=VRReferencedVariable(c[@"variables"],a[@"result"]);if(!v || ![v[@"type"] isEqual:f[@"returnType"]])return @"반환값과 같은 자료형의 저장 변수가 필요합니다.";
        }return nil;
    }
    if(!VRBehaviorDescriptor(c[@"catalog"][@"actions"],kind))return @"지원하지 않는 행동입니다.";
    return nil;
}
static NSString *blockError(NSArray *actions,NSDictionary *c,NSUInteger depth,NSUInteger *count,BOOL top) {
    if(![actions isKindOfClass:NSArray.class] || actions.count>32 || (top && !actions.count))return @"최상위 행동은 1~32개, 갈래는 0~32개여야 합니다.";
    if(depth>8)return @"행동 블록 깊이는 최대 8입니다.";
    for(NSUInteger i=0;i<actions.count;i++) {
        if(++*count>128)return @"갈래를 포함한 전체 행동은 최대 128개입니다.";
        NSDictionary *a=actions[i];NSString *e=VRBehaviorActionError(a,c);
        if(!e && [a[@"type"] isEqual:@"if"]) {e=blockError(a[@"then"],c,depth+1,count,NO);if(!e)e=blockError(a[@"else"],c,depth+1,count,NO);}
        if(e)return [NSString stringWithFormat:@"행동 %lu: %@",(unsigned long)i+1,e];
    }return nil;
}
static BOOL ends(NSArray *actions) {
    for(NSDictionary *a in actions) {
        if([@[@"return",@"portal",@"win",@"lose"] containsObject:a[@"type"]])return YES;
        if([a[@"type"] isEqual:@"if"] && ends(a[@"then"]) && ends(a[@"else"]))return YES;
    }return NO;
}
NSString *VRBehaviorFunctionError(NSDictionary *f,NSDictionary *context) {
    if(!named(f) || ![@[@"void",@"boolean",@"number",@"string"] containsObject:f[@"returnType"]])return @"함수 이름·ID·반환 자료형을 확인하세요.";
    for(NSString *key in @[@"parameters",@"locals"]) {
        NSArray *rows=f[key];if(![rows isKindOfClass:NSArray.class] || rows.count>8)return @"인자와 지역 변수는 각각 최대 8개입니다.";
        NSMutableSet *ids=[NSMutableSet set];
        for(NSDictionary *v in rows) {
            BOOL parameter=[key isEqual:@"parameters"],actor=[v[@"type"] isEqual:@"actor"];
            if(!named(v) || [ids containsObject:v[@"id"]] || (!scalar(v[@"type"]) && !(parameter&&actor)))return @"인자·지역 변수의 이름·ID·자료형을 확인하세요.";
            [ids addObject:v[@"id"]];
            if(v[@"requiresCollision"] && (!parameter || !actor || CFGetTypeID((__bridge CFTypeRef)v[@"requiresCollision"])!=CFBooleanGetTypeID()))return @"충돌체 필요는 액터 인자에서만 사용합니다.";
            if(v[@"requires"]) {if(!parameter || !actor)return @"필요한 기능은 액터 인자에서만 사용합니다.";NSString *e=VRActorRequirementsError(v[@"requires"]);if(e)return e;}
            if(!parameter) {if(!plain(v[@"initial"]))return @"지역 초기값은 직접 입력한 상수여야 합니다.";NSString *e=typed(v[@"initial"],v[@"type"],context);if(e)return e;}
        }
    }
    NSUInteger count=0;NSString *e=blockError(f[@"actions"],context,1,&count,YES);if(e)return e;
    return ![f[@"returnType"] isEqual:@"void"] && !ends(f[@"actions"])?@"모든 정상 종료 갈래에서 값을 반환해야 합니다.":nil;
}
NSString *VRBehaviorLogicErrorInScene(NSDictionary *logic,NSDictionary *catalog,NSDictionary *scene) {
    return VRBehaviorProjectError(logic,catalog,scene,@[]);
}
NSString *VRBehaviorProjectError(NSDictionary *logic,NSDictionary *catalog,NSDictionary *scene,NSArray *projectFunctions) {
    NSData *bytes=[NSJSONSerialization dataWithJSONObject:projectFunctions ?: @[] options:NSJSONWritingWithoutEscapingSlashes error:nil];
    if(!bytes || bytes.length>512*1024 || projectFunctions.count>32)return @"프로젝트 공용 함수는 최대 32개, JSON 크기 512 KiB입니다.";
    NSMutableSet *sharedIDs=[NSMutableSet set];
    for(NSDictionary *f in projectFunctions){if(!f[@"id"] || [sharedIDs containsObject:f[@"id"]])return @"공용 함수 ID가 없거나 중복됩니다.";[sharedIDs addObject:f[@"id"]];}
    for(NSDictionary *f in projectFunctions){NSString *e=VRBehaviorFunctionError(f,VRBehaviorProjectContext(logic,scene,catalog,f,nil,projectFunctions,YES));if(e)return [NSString stringWithFormat:@"프로젝트 공용 함수 ‘%@’: %@",f[@"name"],e];}
    NSArray *signals=logic[@"signals"] ?: @[],*functions=logic[@"functions"] ?: @[];NSMutableSet *names=[NSMutableSet set];
    if(signals.count>32 || functions.count>32)return @"신호와 함수는 각각 최대 32개입니다.";
    for(NSDictionary *s in signals) {NSString *name=s[@"name"];
        if(![name isKindOfClass:NSString.class] || ![name stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length || [name lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4>80 || [names containsObject:name] || !scalar(s[@"type"]))return @"신호 이름은 중복 없이 1~80자이며 자료형이 필요합니다.";[names addObject:name];}
    [names removeAllObjects];
    for(NSDictionary *f in functions) {if(!f[@"id"] || [names containsObject:f[@"id"]])return @"함수 ID가 없거나 중복됩니다.";[names addObject:f[@"id"]];}
    for(NSDictionary *f in functions) {NSString *e=VRBehaviorFunctionError(f,VRBehaviorProjectContext(logic,scene,catalog,f,nil,projectFunctions,NO));if(e)return [NSString stringWithFormat:@"함수 ‘%@’: %@",f[@"name"],e];}
    for(NSDictionary *r in logic[@"rules"]) {
        NSDictionary *c=VRBehaviorProjectContext(logic,scene,catalog,nil,r[@"event"],projectFunctions,NO);NSString *e;
        for(NSDictionary *condition in r[@"conditions"])if((e=VRBehaviorConditionError(condition,c)))return [NSString stringWithFormat:@"규칙 ‘%@’ 조건: %@",r[@"name"],e];
        NSUInteger count=0;e=blockError(r[@"actions"],c,1,&count,YES);if(e)return [NSString stringWithFormat:@"규칙 ‘%@’: %@",r[@"name"],e];
    }return nil;
}
// Compatibility entry point for expression-only tests and legacy condition forms.
NSString *VRBehaviorLogicError(NSDictionary *logic,NSDictionary *catalog) {return VRBehaviorLogicErrorInScene(logic,catalog,nil);}
static NSInteger valueVersion(id value) {
    if([value isKindOfClass:NSArray.class]) {NSInteger version=1;for(id item in value)version=MAX(version,valueVersion(item));return version;}
    if(![value isKindOfClass:NSDictionary.class])return 1;
    NSString *kind=value[@"kind"];NSInteger version=2;
    if([kind isEqual:@"property"])version=5;
    else if([@[@"parameter",@"actor"] containsObject:kind] || ([kind isEqual:@"event"] && [value[@"field"] isEqual:@"actor"]))version=3;
    version=MAX(version,valueVersion(value[@"args"]));
    if([kind isEqual:@"property"])version=MAX(version,valueVersion(value[@"target"]));
    return version;
}
static NSInteger actionVersion(NSArray *actions) {
    NSInteger version=1;
    for(NSDictionary *a in actions) {
        NSString *type=a[@"type"];
        if([@[@"call",@"if",@"return"] containsObject:type])version=MAX(version,3);
        if([@[@"wait",@"startTask",@"cancelTask",@"tweenMove",@"tweenRotate"] containsObject:type])version=MAX(version,6);
        if([type isEqual:@"call"] && [a[@"scope"] isEqual:@"project"])version=MAX(version,4);
        if(a[@"payload"])version=MAX(version,2);
        for(NSString *key in @[@"value",@"payload",@"condition",@"target",@"enabled",@"text",@"seconds"])
            version=MAX(version,valueVersion(a[key]));
        // Dynamic action fields predate property reads and require logic3.
        for(NSString *key in @[@"target",@"enabled",@"text"])if([a[key] isKindOfClass:NSDictionary.class])version=MAX(version,3);
        if([a[@"value"] isKindOfClass:NSArray.class])for(id axis in a[@"value"])if([axis isKindOfClass:NSDictionary.class])version=MAX(version,3);
        for(NSDictionary *argument in a[@"arguments"])version=MAX(version,valueVersion(argument[@"value"]));
        if([a[@"variable"] hasPrefix:@"local:"])version=MAX(version,3);
        if([type isEqual:@"if"])version=MAX(version,MAX(actionVersion(a[@"then"]),actionVersion(a[@"else"])));
    }return version;
}
NSDictionary *VRBehaviorPromoteLogic(NSDictionary *logic) {
    NSMutableDictionary *out=VRBehaviorCopy(logic);NSInteger version=MAX(1,[logic[@"version"] integerValue]);
    if([logic[@"signals"] count])version=MAX(version,2);if([logic[@"functions"] count])version=MAX(version,3);
    for(NSDictionary *f in logic[@"functions"]) {
        version=MAX(version,actionVersion(f[@"actions"]));
        for(NSDictionary *parameter in f[@"parameters"])if(parameter[@"requires"])version=MAX(version,[parameter[@"requires"] containsObject:@"tween"]?6:5);
    }
    for(NSDictionary *r in logic[@"rules"]) {version=MAX(version,actionVersion(r[@"actions"]));for(NSDictionary *c in r[@"conditions"])version=MAX(version,valueVersion(c[@"value"]));}
    out[@"version"]=@(version);if(version>=2){if(!out[@"signals"])out[@"signals"]=@[];}else[out removeObjectForKey:@"signals"];
    if(version>=3){if(!out[@"functions"])out[@"functions"]=@[];}else[out removeObjectForKey:@"functions"];return out;
}

static void remapSelf(NSMutableArray *actions,NSString *oldID,NSString *newID,BOOL projectScope) {
    for(NSMutableDictionary *action in actions){
        if([@[@"call",@"startTask"] containsObject:action[@"type"]] && [action[@"function"] isEqual:oldID] && (projectScope?[action[@"scope"] isEqual:@"project"]:!action[@"scope"]))action[@"function"]=newID;
        if([action[@"type"] isEqual:@"if"]){remapSelf(action[@"then"],oldID,newID,projectScope);remapSelf(action[@"else"],oldID,newID,projectScope);}
    }
}
NSDictionary *VRBehaviorDuplicateFunction(NSDictionary *function,BOOL projectScope) {
    NSMutableDictionary *copy=VRBehaviorCopy(function);NSString *identifier=VRBehaviorID(@"function_");
    copy[@"id"]=identifier;NSString *name=[function[@"name"] stringByAppendingString:@" 복사"];
    if([name lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4<=80)copy[@"name"]=name;
    remapSelf(copy[@"actions"],function[@"id"],identifier,projectScope);return copy;
}
