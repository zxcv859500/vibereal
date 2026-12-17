#import "BehaviorValidation.h"
#import "ActorRequirements.h"
#include <math.h>

static BOOL scalar(NSString *type) { return [@[@"boolean",@"number",@"string"] containsObject:type]; }
static BOOL compositeType(id type) { return [type isKindOfClass:NSString.class] && [@[@"array",@"map",@"record"] containsObject:type]; }
static BOOL plain(id value) {return [value isKindOfClass:NSString.class] || [value isKindOfClass:NSNumber.class];}
static id literal(id value) {return plain(value) || value==NSNull.null?value:([value isKindOfClass:NSDictionary.class] && [value[@"kind"] isEqual:@"literal"]?value[@"value"]:nil);}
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
    context[@"prefabs"]=catalog[@"authoringPrefabs"] ?: @[];
    context[@"levels"]=catalog[@"authoringLevels"] ?: @[];
    context[@"levelId"]=catalog[@"authoringLevelId"] ?: @"";
    context[@"prefabInputs"]=scene[@"prefabInputs"] ?: catalog[@"authoringPrefabInputs"] ?: @{};
    if(!projectScope && scene[@"prefabExternalSignals"])context[@"signals"]=[(logic[@"signals"] ?: @[]) arrayByAddingObjectsFromArray:scene[@"prefabExternalSignals"]];
    if(projectScope){context[@"scene"]=@{};context[@"signals"]=@[];context[@"functions"]=@[];context[@"event"]=@{};}
    if(function)context[@"function"]=function;return context;
}
NSDictionary *VRBehaviorCalledFunction(NSDictionary *action,NSDictionary *context) {
    if(action[@"scope"] && ![action[@"scope"] isEqual:@"project"])return nil;
    return VRBehaviorDescriptor(context[[action[@"scope"] isEqual:@"project"]?@"projectFunctions":@"functions"],action[@"function"]);
}
static NSString *actorValueError(id value,NSDictionary *context,BOOL collision,NSArray *requirements,BOOL nullable) {
    if([context[@"projectFunction"] boolValue] && [value isKindOfClass:NSString.class])return @"공용 함수의 대상 액터는 인자·지역값으로 전달하세요.";
    if(![value isKindOfClass:NSString.class]) {NSString *error=typed(value,@"actor",context);if(error)return error;}
    if(literal(value)==NSNull.null)return nullable && !collision && !requirements.count?nil:@"이 대상에는 액터 없음(null)을 사용할 수 없습니다.";
    NSString *error=VRActorRequirementsError(requirements.count?requirements:nil);if(error)return error;
    if((error=VRActorRequirementError(value,context,@"",collision)))return error;
    for(NSString *requirement in requirements)if((error=VRActorRequirementError(value,context,requirement,NO)))return error;
    return nil;
}
static NSString *actorError(id value,NSDictionary *context,BOOL collision) {return actorValueError(value,context,collision,@[],NO);}
static NSString *spawnError(NSDictionary *a,NSDictionary *c) {
    NSString *error=timelineFields(a,@[@"type",@"prefabId",@"bindings"],@[@"parent",@"active",@"transform",@"result"]);if(error)return error;
    NSDictionary *prefab=VRBehaviorDescriptor(c[@"prefabs"],a[@"prefabId"]);if(!prefab)return @"생성할 프리팹 원본을 찾을 수 없습니다.";
    if([c[@"uiAction"] boolValue]) {
        id size=prefab[@"objectCount"];
        if(![size isKindOfClass:NSNumber.class] || CFGetTypeID((__bridge CFTypeRef)size)==CFBooleanGetTypeID() || !isfinite([size doubleValue]) || [size doubleValue]!=[size integerValue] || [size integerValue]<1 || [size integerValue]>64)return @"프리팹의 공개 객체 개수는 1~64여야 합니다. 작성 문맥을 확인하세요.";
    }
    NSDictionary *inputs=prefab[@"inputs"],*bindings=a[@"bindings"];
    NSArray *categories=@[@"actors",@"variables",@"signals",@"portals"];
    if(![inputs isKindOfClass:NSDictionary.class] || ![bindings isKindOfClass:NSDictionary.class] || ![[NSSet setWithArray:bindings.allKeys] isEqual:[NSSet setWithArray:categories]])return @"네 종류의 생성 입력 연결이 필요합니다.";
    NSUInteger total=0;
    for(NSString *category in categories) {
        NSArray *declared=inputs[category];NSDictionary *supplied=bindings[category];
        if(![declared isKindOfClass:NSArray.class] || ![supplied isKindOfClass:NSDictionary.class] || declared.count!=supplied.count)return @"생성 입력 연결 개수가 원본과 다릅니다.";
        total+=declared.count;
        if([c[@"projectFunction"] boolValue] && ![category isEqual:@"actors"] && declared.count)return @"공용 함수는 지속 변수·신호·포탈 입력이 없는 프리팹만 생성할 수 있습니다.";
        for(NSDictionary *entry in declared) {
            id binding=supplied[entry[@"id"]];if(!binding)return @"필수 생성 입력 연결이 없습니다.";
            if([category isEqual:@"actors"]) {
                if([binding isKindOfClass:NSString.class])return @"생성 액터 연결에는 액터 표현식을 사용하세요.";
                if((error=actorValueError(binding,c,NO,entry[@"requires"] ?: @[],![entry[@"requires"] count])))return error;
            } else if([category isEqual:@"variables"]) {
                if(![binding isKindOfClass:NSString.class] || [binding hasPrefix:@"local:"])return @"생성 변수 입력에는 지역값 대신 지속 변수를 연결하세요.";
                NSDictionary *slot=VRReferencedVariable(c[@"variables"],binding);
                if(!slot || ![slot[@"type"] isEqual:entry[@"type"]] || ![(slot[@"options"] ?: @[]) isEqual:(entry[@"options"] ?: @[])])return @"생성 변수 입력 타입·선택지가 다릅니다.";
            } else if([category isEqual:@"signals"]) {
                if(![binding isKindOfClass:NSString.class] || !taskNameValid(binding))return @"생성 신호는 공백이 아닌 1~80자 이름입니다.";
                NSDictionary *signal;for(NSDictionary *s in c[@"signals"])if([s[@"name"] isEqual:binding])signal=s;
                if(![(signal[@"type"] ?: @"none") isEqual:entry[@"type"]])return @"생성 신호 입력 타입이 다릅니다.";
                if(([c[@"uiAction"] boolValue] || ([binding hasPrefix:@"binding:"] && [c[@"prefabInputs"] count])) && !signal)return @"적용 레벨 모두에 선언한 공개 신호를 선택하세요.";
            } else {
                if(![binding isKindOfClass:NSDictionary.class] || (error=timelineFields(binding,@[@"levelId"],@[@"actorId"])))return @"포탈 입력 필드를 확인하세요.";
                NSString *level=binding[@"levelId"];
                if(![level isKindOfClass:NSString.class])return @"목적지 레벨을 선택하세요.";
                if([level hasPrefix:@"binding:"]) {
                    if(binding[@"actorId"] || !VRBehaviorDescriptor(c[@"prefabInputs"][@"portals"],[level substringFromIndex:8]))return @"선언한 포탈 입력을 선택하고 도착 액터를 덧붙이지 마세요.";
                } else {
                    if([c[@"prefabInputs"] count])return @"프리팹 원본은 선언한 포탈 입력만 연결할 수 있습니다.";
                    NSDictionary *destination=VRBehaviorDescriptor(c[@"levels"],level);
                    if(!destination || [level isEqual:c[@"levelId"]])return @"다른 목적지 레벨을 선택하세요.";
                    if(binding[@"actorId"] && !VRBehaviorDescriptor(destination[@"gates"],binding[@"actorId"]))return @"도착 관문을 찾을 수 없습니다.";
                }
            }
        }
    }
    if(total>32)return @"생성 대상 프리팹의 전체 입력은 32개까지입니다.";
    id parent=a[@"parent"] ?: NSNull.null;
    if([parent isKindOfClass:NSString.class])return @"생성 부모에는 액터 표현식 또는 없음(null)을 사용하세요.";
    if((error=actorValueError(parent,c,NO,@[],YES)))return error;
    if(a[@"active"] && (error=typed(a[@"active"],@"boolean",c)))return error;
    if(a[@"result"] && ![VRReferencedVariable(c[@"variables"],a[@"result"])[@"type"] isEqual:@"actor"])return @"생성 결과는 액터 변수·지역값에 저장하세요.";
    if(a[@"transform"]) {
        NSDictionary *transform=a[@"transform"];
        if(![transform isKindOfClass:NSDictionary.class] || (error=timelineFields(transform,@[],@[@"position",@"rotation",@"scale",@"scale3"])))return @"루트 변환 필드를 확인하세요.";
        for(NSString *field in transform) {
            NSArray *values=[field isEqual:@"scale"]?@[transform[field]]:transform[field];
            if(![values isKindOfClass:NSArray.class] || values.count!=([field isEqual:@"scale"]?1:3))return @"변환은 XYZ 세 값 또는 단일 배율입니다.";
            for(NSUInteger axis=0;axis<values.count;axis++) {
                if((error=typed(values[axis],@"number",c)))return error;
                double low=[field isEqual:@"position"]?-64:[field isEqual:@"rotation"]?-360:[field isEqual:@"scale"]?.2:.05;
                double high=[field isEqual:@"position"]?64:[field isEqual:@"rotation"]?360:[field isEqual:@"scale"]?4:20;
                if([field isEqual:@"position"] && axis==1 && literal(parent)==NSNull.null){low=0;high=12;}
                id raw=literal(values[axis]);if(raw && ([raw doubleValue]<low || [raw doubleValue]>high))return @"생성 루트 변환의 허용 범위를 확인하세요.";
            }
        }
    }
    return nil;
}
static NSDictionary *forEachElement(NSDictionary *source);
static NSDictionary *expressionCollectionSchema(id value,NSDictionary *context) {
    if(![value isKindOfClass:NSDictionary.class])return nil;
    NSString *kind=value[@"kind"],*operation=value[@"op"];NSDictionary *source=nil;
    if([kind isEqual:@"variable"])source=VRReferencedVariable(context[@"variables"],value[@"variable"]);
    else if([kind isEqual:@"parameter"])source=VRBehaviorDescriptor(context[@"function"][@"parameters"],value[@"parameter"]);
    else if([kind isEqual:@"operation"] && [operation isEqual:@"get"]) {
        NSArray *args=value[@"args"];if(![args isKindOfClass:NSArray.class]||args.count!=2)return nil;
        NSDictionary *parentSchema=expressionCollectionSchema(args[0],context),*root=parentSchema[@"root"];
        NSString *parentKind=root[@"kind"];
        if(![@[@"array",@"map"] containsObject:parentKind])return nil;
        NSDictionary *element=root[[parentKind isEqual:@"array"]?@"items":@"values"];
        if(compositeType(element[@"kind"]))return @{@"version":@1,@"root":element};
        return nil;
    } else if([kind isEqual:@"operation"] && [@[@"sort",@"append",@"removeAt",@"put",@"delete"] containsObject:operation]) {
        NSArray *args=value[@"args"];id first=[args isKindOfClass:NSArray.class]&&args.count?args[0]:nil;
        return [args isKindOfClass:NSArray.class]&&args.count?expressionCollectionSchema(first,context):nil;
    }
    id schema=source[@"typeSchema"];
    return [schema isKindOfClass:NSDictionary.class]?schema:nil;
}
static NSString *variableValue(NSDictionary *clause,NSDictionary *context,BOOL condition) {
    NSDictionary *v=VRReferencedVariable(context[@"variables"],clause[@"variable"]);NSString *kind=clause[@"type"],*expected=v[@"type"];
    if(!v)return @"참조할 변수가 없습니다.";
    if([kind isEqual:@"toggle"])return [expected isEqual:@"boolean"]?nil:@"반전에는 참/거짓 변수가 필요합니다.";
    if([kind isEqual:@"add"] && ![expected isEqual:@"number"])return @"더하기에는 숫자 변수가 필요합니다.";
    if(condition && ![expected isEqual:@"number"] && ![@[@"eq",@"ne"] containsObject:clause[@"op"]])return @"순서 비교는 숫자 변수에만 사용할 수 있습니다.";
    id value=clause[@"value"],raw=literal(value);
    if((condition || [kind isEqual:@"set"]) && [v[@"options"] count] && raw && ![v[@"options"] containsObject:raw])return @"허용 상태 목록에 없는 직접 입력 값입니다.";
    NSString *error=typed(value,expected,context);if(error)return error;
    if([@[@"array",@"map",@"record"] containsObject:expected]) {
        NSDictionary *schema=expressionCollectionSchema(value,context);
        if(![schema isEqual:v[@"typeSchema"]])return @"복합 값은 대상 변수와 같은 typeSchema여야 합니다.";
    }
    return nil;
}
static NSDictionary *forEachElement(NSDictionary *source) {
    NSString *type=source[@"type"];id rawSchema=source[@"typeSchema"];
    if(![rawSchema isKindOfClass:NSDictionary.class])return nil;
    NSDictionary *schema=rawSchema;id rawRoot=schema[@"root"];
    if(![rawRoot isKindOfClass:NSDictionary.class])return nil;
    NSDictionary *root=rawRoot;
    if(![@[@"array",@"map"] containsObject:type] || ![schema[@"version"] isEqual:@1] || ![root[@"kind"] isEqual:type])return nil;
    NSDictionary *element=root[[type isEqual:@"array"]?@"items":@"values"];
    return [element isKindOfClass:NSDictionary.class]?element:nil;
}
static BOOL forEachDescriptorMatches(NSDictionary *element,NSDictionary *variable) {
    NSString *kind=element[@"kind"];
    if(![kind isKindOfClass:NSString.class])return NO;
    if(scalar(kind)||[kind isEqual:@"actor"])return [variable[@"type"] isEqual:kind] && !variable[@"typeSchema"];
    NSDictionary *schema=variable[@"typeSchema"];
    return [variable[@"type"] isEqual:kind] && [schema[@"version"] isEqual:@1] && [schema[@"root"] isEqual:element];
}
static NSString *forEachError(NSDictionary *action,NSDictionary *context) {
    NSSet *required=[NSSet setWithArray:@[@"type",@"variable",@"itemVariable",@"indexVariable",@"actions"]];
    NSSet *allowed=[required setByAddingObject:@"keyVariable"];
    if(![[NSSet setWithArray:action.allKeys] isSubsetOfSet:allowed] || ![action.allKeys containsObject:@"actions"])
        return @"컬렉션 순회 필드를 확인하세요.";
    for(NSString *field in @[@"variable",@"itemVariable",@"indexVariable"])
        if(![action[field] isKindOfClass:NSString.class] || ![action[field] length])return @"순회에 필요한 변수 연결이 빠졌습니다.";
    if(action[@"keyVariable"] && ![action[@"keyVariable"] isKindOfClass:NSString.class])return @"순회 keyVariable 연결을 확인하세요.";
    if(![action[@"actions"] isKindOfClass:NSArray.class])return @"순회 본문 행동 목록이 필요합니다.";
    NSDictionary *source=VRReferencedVariable(context[@"variables"],action[@"variable"]);
    NSDictionary *item=VRReferencedVariable(context[@"variables"],action[@"itemVariable"]);
    NSDictionary *index=VRReferencedVariable(context[@"variables"],action[@"indexVariable"]);
    if(!source || !item || !index)return @"순회 변수 연결을 찾을 수 없습니다.";
    NSDictionary *element=forEachElement(source);NSString *type=source[@"type"];
    if(!element)return @"descriptor가 있는 배열 또는 맵 변수가 필요합니다.";
    if(!forEachDescriptorMatches(element,item))return @"원소 저장 변수의 자료형이 순회 원소와 다릅니다.";
    if(![index[@"type"] isEqual:@"number"] || index[@"typeSchema"])return @"순회 인덱스는 숫자 변수여야 합니다.";
    BOOL map=[type isEqual:@"map"],hasKey=[action[@"keyVariable"] length]>0;
    if(map!=hasKey)return map?@"맵 순회에는 문자열 keyVariable이 필요합니다.":@"배열 순회에는 keyVariable을 지정하지 않습니다.";
    NSMutableArray *references=[NSMutableArray arrayWithObjects:action[@"variable"],action[@"itemVariable"],action[@"indexVariable"],nil];
    if(map) {
        NSDictionary *key=VRReferencedVariable(context[@"variables"],action[@"keyVariable"]);
        if(!key || ![key[@"type"] isEqual:@"string"] || key[@"typeSchema"])return @"맵 순회 키 저장 변수는 문자열이어야 합니다.";
        [references addObject:action[@"keyVariable"]];
    }
    if([NSSet setWithArray:references].count!=references.count)return @"순회 대상·값·인덱스·키 변수는 서로 달라야 합니다.";
    return nil;
}
static BOOL containsLoopEscape(NSArray *actions) {
    if(![actions isKindOfClass:NSArray.class])return NO;
    for(NSDictionary *action in actions) {
        NSString *type=action[@"type"];
        if([@[@"wait",@"startTask",@"cancelTask",@"call",@"spawn",@"destroy",@"active",@"portal",@"win",@"lose",@"return"] containsObject:type])return YES;
        if([type isEqual:@"if"] && (containsLoopEscape(action[@"then"])||containsLoopEscape(action[@"else"])))return YES;
        if([type isEqual:@"forEach"] && containsLoopEscape(action[@"actions"]))return YES;
    }
    return NO;
}
static BOOL logicDescriptorNodeValid(NSDictionary *node,NSUInteger depth,NSUInteger *count) {
    if(![node isKindOfClass:NSDictionary.class] || node.count<1 || node.count>4 || depth>8 || ++*count>2048)return NO;
    NSSet *allowed=[NSSet setWithArray:@[@"kind",@"items",@"values",@"fields"]];
    if(![[NSSet setWithArray:node.allKeys] isSubsetOfSet:allowed])return NO;
    NSString *kind=node[@"kind"];if(![kind isKindOfClass:NSString.class])return NO;
    if(scalar(kind)||[kind isEqual:@"actor"])return node.count==1;
    if([kind isEqual:@"array"])return node.count==2 && node[@"items"] && logicDescriptorNodeValid(node[@"items"],depth+1,count);
    if([kind isEqual:@"map"])return node.count==2 && node[@"values"] && logicDescriptorNodeValid(node[@"values"],depth+1,count);
    if([kind isEqual:@"record"]) {
        NSArray *fields=node[@"fields"];if(node.count!=2 || ![fields isKindOfClass:NSArray.class] || fields.count<1 || fields.count>32)return NO;
        NSMutableSet *names=[NSMutableSet set];
        NSCharacterSet *invalid=[[NSCharacterSet characterSetWithCharactersInString:@"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"] invertedSet];
        for(NSDictionary *field in fields) {
            if(![field isKindOfClass:NSDictionary.class] || field.count!=2)return NO;
            NSString *name=field[@"name"];if(![name isKindOfClass:NSString.class] || !name.length || name.length>64 || [name rangeOfCharacterFromSet:invalid].location!=NSNotFound || [names containsObject:name] || !logicDescriptorNodeValid(field[@"type"],depth+1,count))return NO;
            [names addObject:name];
        }return YES;
    }
    return NO;
}
static BOOL logicDescriptorValueValid(NSDictionary *descriptor,id value,NSUInteger depth,NSUInteger *count) {
    if(depth>8 || ++*count>2048)return NO;
    NSString *kind=descriptor[@"kind"];
    if([kind isEqual:@"actor"]) {
        if(value==NSNull.null)return YES;
        if(![value isKindOfClass:NSDictionary.class] || [value count]!=4 || !value[@"session"] || !value[@"levelId"] || !value[@"actorId"] || !value[@"generation"])return NO;
        NSSet *allowed=[NSSet setWithArray:@[@"session",@"levelId",@"actorId",@"generation"]];
        if(![[NSSet setWithArray:[value allKeys]] isEqualToSet:allowed])return NO;
        NSCharacterSet *invalid=[[NSCharacterSet characterSetWithCharactersInString:@"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"] invertedSet];
        for(NSString *key in @[@"session",@"levelId",@"actorId"])if(![value[key] isKindOfClass:NSString.class] || ![value[key] length] || [value[key] length]>64 || [value[key] rangeOfCharacterFromSet:invalid].location!=NSNotFound)return NO;
        id generation=value[@"generation"];
        return [generation isKindOfClass:NSNumber.class] && CFGetTypeID((__bridge CFTypeRef)generation)!=CFBooleanGetTypeID() && floor([generation doubleValue])==[generation doubleValue] && [generation doubleValue]>=0 && [generation doubleValue]<=9007199254740991.0;
    }
    if([kind isEqual:@"boolean"])return [value isKindOfClass:NSNumber.class] && CFGetTypeID((__bridge CFTypeRef)value)==CFBooleanGetTypeID();
    if([kind isEqual:@"number"])return [value isKindOfClass:NSNumber.class] && CFGetTypeID((__bridge CFTypeRef)value)!=CFBooleanGetTypeID() && isfinite([value doubleValue]) && fabs([value doubleValue])<=1e6;
    if([kind isEqual:@"string"])return [value isKindOfClass:NSString.class] && [value lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4<=160;
    if([kind isEqual:@"array"]) {
        if(![value isKindOfClass:NSArray.class] || [value count]>128)return NO;
        for(id item in value)if(!logicDescriptorValueValid(descriptor[@"items"],item,depth+1,count))return NO;return YES;
    }
    if([kind isEqual:@"map"]) {
        if(![value isKindOfClass:NSDictionary.class] || [value count]>128)return NO;
        for(NSString *key in value)if(![key isKindOfClass:NSString.class] || ![key stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length || [key lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4>64 || !logicDescriptorValueValid(descriptor[@"values"],value[key],depth+1,count))return NO;return YES;
    }
    if([kind isEqual:@"record"]) {
        NSArray *fields=descriptor[@"fields"];if(![value isKindOfClass:NSDictionary.class] || [value count]!=fields.count)return NO;
        for(NSDictionary *field in fields)if(!value[field[@"name"]] || !logicDescriptorValueValid(field[@"type"],value[field[@"name"]],depth+1,count))return NO;return YES;
    }
    return NO;
}
static BOOL logicDescriptorInitialActorsNull(NSDictionary *descriptor,id value) {
    NSString *kind=descriptor[@"kind"];
    if([kind isEqual:@"actor"])return value==NSNull.null;
    if([kind isEqual:@"array"])for(id item in value)if(!logicDescriptorInitialActorsNull(descriptor[@"items"],item))return NO;
    if([kind isEqual:@"map"])for(id item in [value allValues])if(!logicDescriptorInitialActorsNull(descriptor[@"values"],item))return NO;
    if([kind isEqual:@"record"])for(NSDictionary *field in descriptor[@"fields"])if(!logicDescriptorInitialActorsNull(field[@"type"],value[field[@"name"]]))return NO;
    return YES;
}
static BOOL logicVariableCompositeValid(NSDictionary *variable) {
    NSString *type=variable[@"type"];id rawSchema=variable[@"typeSchema"];
    if(![rawSchema isKindOfClass:NSDictionary.class])return NO;
    NSDictionary *schema=rawSchema;id rawRoot=schema[@"root"];
    if(![rawRoot isKindOfClass:NSDictionary.class])return NO;
    NSDictionary *root=rawRoot;
    if(![@[@"array",@"map",@"record"] containsObject:type] || schema.count!=2 ||
       ![schema[@"version"] isKindOfClass:NSNumber.class] || CFGetTypeID((__bridge CFTypeRef)schema[@"version"])==CFBooleanGetTypeID() ||
       ![schema[@"version"] isEqual:@1] || ![root[@"kind"] isEqual:type])return NO;
    NSData *bytes=[NSJSONSerialization dataWithJSONObject:schema options:NSJSONWritingWithoutEscapingSlashes error:nil];
    if(!bytes || bytes.length>16*1024)return NO;
    NSUInteger nodes=0;return logicDescriptorNodeValid(root,1,&nodes) && variable[@"initial"] &&
        [NSJSONSerialization dataWithJSONObject:variable[@"initial"] options:NSJSONWritingWithoutEscapingSlashes error:nil].length<=256*1024 &&
        (nodes=0,logicDescriptorValueValid(root,variable[@"initial"],1,&nodes)) && logicDescriptorInitialActorsNull(root,variable[@"initial"]);
}
static id logicDescriptorDefaultValue(NSDictionary *descriptor) {
    NSString *kind=descriptor[@"kind"];
    if([kind isEqual:@"boolean"])return @NO;
    if([kind isEqual:@"number"])return @0;
    if([kind isEqual:@"string"])return @"";
    if([kind isEqual:@"array"])return @[];
    if([kind isEqual:@"map"])return @{};
    if([kind isEqual:@"record"]) {
        NSMutableDictionary *value=[NSMutableDictionary dictionary];
        for(NSDictionary *field in descriptor[@"fields"])value[field[@"name"]]=logicDescriptorDefaultValue(field[@"type"]);
        return value;
    }
    return NSNull.null;
}
static BOOL logicCompositeFunctionTypeValid(NSString *type,NSDictionary *schema,id initial) {
    NSDictionary *root=[schema[@"root"] isKindOfClass:NSDictionary.class]?schema[@"root"]:@{};
    id value=initial ?: logicDescriptorDefaultValue(root);
    return logicVariableCompositeValid(@{@"type":type ?: @"",@"typeSchema":schema ?: @{},@"initial":value});
}
NSString *VRBehaviorCompositeVariableError(NSDictionary *variable) {
    return logicVariableCompositeValid(variable)?nil:@"복합 변수 typeSchema 또는 초기 JSON 값이 잘못되었습니다.";
}
NSString *VRBehaviorConditionError(NSDictionary *condition,NSDictionary *context) {return variableValue(condition,context,YES);}
NSString *VRBehaviorActionError(NSDictionary *a,NSDictionary *c) {
    if(![a isKindOfClass:NSDictionary.class])return @"행동 객체가 필요합니다.";
    // UI bodies have no implicit event/function scope. Validate each actual
    // applicable level, not a synthetic actor assembled from mixed capabilities.
    for(NSDictionary *context in c[@"uiContexts"]) {
        NSString *issue=VRBehaviorActionError(a,context);
        if(issue)return [NSString stringWithFormat:@"레벨 ‘%@’: %@",context[@"uiLevelName"],issue];
    }
    NSString *kind=a[@"type"],*error;
    if([c[@"projectFunction"] boolValue] && ([kind isEqual:@"respawn"] || [kind isEqual:@"setRespawnPoint"]))return @"프로젝트 공용 함수에서는 액터 리스폰 지점을 변경할 수 없습니다.";
    if([c[@"projectFunction"] boolValue] && ([kind isEqual:@"playAudio"] || [kind isEqual:@"stopAudio"]))return @"프로젝트 공용 함수에서는 레벨 WAV 오디오를 재생하거나 정지할 수 없습니다.";
    if([c[@"uiAction"] boolValue] && [kind isEqual:@"stopAudio"])return @"게임 UI 버튼에서는 전체 오디오를 정지할 수 없습니다.";
    if([c[@"projectFunction"] boolValue] && [kind isEqual:@"navigate"])return @"경로 이동은 레벨 행동에서만 사용할 수 있습니다.";
    if([c[@"uiAction"] boolValue] && [kind isEqual:@"navigate"])return @"게임 UI 버튼에서는 경로 이동을 사용할 수 없습니다.";
    if([kind isEqual:@"playAudio"]) {
        if((error=timelineFields(a,@[@"type",@"audioAssetId"],@[@"loop",@"bus"])))return error;
        if(a[@"loop"] && (error=typed(a[@"loop"],@"boolean",c)))return error;
        NSString *bus=a[@"bus"];
        if(bus && (![bus isKindOfClass:NSString.class] || ![@[@"effects",@"music"] containsObject:bus]))return @"오디오 버스는 effects 또는 music이어야 합니다.";
        if([c[@"uiAction"] boolValue] && ([a[@"loop"] boolValue] || (bus && ![bus isEqual:@"effects"])))return @"게임 UI 버튼은 한 번 재생하는 effects WAV만 사용할 수 있습니다.";
        NSString *identifier=a[@"audioAssetId"];
        NSDictionary *asset=[identifier isKindOfClass:NSString.class]?VRBehaviorDescriptor(c[@"scene"][@"assets"],identifier):nil;
        if(!asset || ![asset[@"kind"] isEqual:@"audio"])return @"현재 레벨의 WAV 오디오 에셋을 선택하세요.";
        return nil;
    }
    if([kind isEqual:@"stopAudio"])return timelineFields(a,@[@"type"],@[]);
    if([kind isEqual:@"forEach"]) {
        NSString *issue=forEachError(a,c);if(issue)return issue;
        return containsLoopEscape(a[@"actions"])?@"컬렉션 순회 본문에는 대기·작업 제어·액터 수명 변경·함수 호출·레벨 이동·종료 행동을 넣을 수 없습니다.":nil;
    }
    if([c[@"uiAction"] boolValue]) {
        if([kind isEqual:@"return"])return @"버튼은 함수가 아니므로 반환 행동을 사용할 수 없습니다.";
        if([kind isEqual:@"portal"]) {
            NSDictionary *destination=VRBehaviorDescriptor(c[@"levels"],a[@"levelId"]);
            if(![c[@"uiExplicitLevels"] boolValue] || !destination)return @"적용 레벨을 명시하고 그 레벨들 밖의 목적지를 선택하세요.";
            if(a[@"actorId"] && !VRBehaviorDescriptor(destination[@"gates"],a[@"actorId"]))return @"목적지의 공개 도착 관문을 선택하세요.";
        }
    }
    if([kind isEqual:@"spawn"])return spawnError(a,c);
    if([kind isEqual:@"respawn"]) {
        if((error=timelineFields(a,@[@"type",@"target"],@[])))return error;
        return actorError(a[@"target"],c,NO);
    }
    if([kind isEqual:@"setRespawnPoint"]) {
        if((error=timelineFields(a,@[@"type",@"target"],@[])))return error;
        return actorError(a[@"target"],c,NO);
    }
    if([@[@"destroy",@"active"] containsObject:kind]) {
        if((error=timelineFields(a,[kind isEqual:@"active"]?@[@"type",@"target",@"enabled"]:@[@"type",@"target"],@[]))) {
            // destroy explicitly accepts null; a missing target remains invalid.
            if(!([kind isEqual:@"destroy"] && a[@"target"]==NSNull.null && a.count==2))return error;
        }
        if([a[@"target"] isKindOfClass:NSString.class])return @"액터 표현식으로 대상을 지정하세요.";
        if((error=actorValueError(a[@"target"],c,NO,@[],[kind isEqual:@"destroy"])))return error;
        return [kind isEqual:@"active"]?typed(a[@"enabled"],@"boolean",c):nil;
    }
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
    if([c[@"projectFunction"] boolValue] && [@[@"impulse",@"applyForce",@"setVelocity",@"setAngularVelocity"] containsObject:kind])return @"물리 제어는 프로젝트 공용 함수에서 사용할 수 없습니다.";
    if([@[@"set",@"add",@"toggle"] containsObject:kind])return variableValue(a,c,NO);
    if([kind isEqual:@"emit"]) {
        NSDictionary *signal;for(NSDictionary *s in c[@"signals"])if([s[@"name"] isEqual:a[@"name"]])signal=s;
        if([c[@"uiAction"] boolValue] && (!signal || ![c[@"uiExplicitLevels"] boolValue]))return @"적용 레벨을 명시하고 모든 레벨에 선언한 공개 신호를 선택하세요.";
        return signal && ![signal[@"type"] isEqual:@"none"]?typed(a[@"payload"],signal[@"type"],c):(a[@"payload"]?@"선언하지 않은 신호에는 전달값을 넣을 수 없습니다.":nil);
    }
    if([kind isEqual:@"navigate"]) {
        if((error=timelineFields(a,@[@"type",@"target",@"value"],@[])))return error;
        if((error=actorValueError(a[@"target"],c,YES,@[],NO)))return error;
        id targetNode=[a[@"target"] isKindOfClass:NSString.class]?@{@"kind":@"actor",@"actor":a[@"target"]}:a[@"target"];
        NSString *targetID=[targetNode[@"kind"] isEqual:@"actor"]?targetNode[@"actor"]:nil;
        NSDictionary *targetObject=targetID?VRBehaviorDescriptor(c[@"scene"][@"objects"],targetID):nil,*targetComponents=targetObject[@"components"];
        if(targetObject && !([targetObject[@"type"] isEqual:@"player"] || targetComponents[@"controller"] || [targetComponents[@"collider"][@"kind"] isEqual:@"dynamic"]))return @"경로 이동 대상에는 controller 또는 동적 collider가 필요합니다.";
        NSArray *value=a[@"value"];if(![value isKindOfClass:NSArray.class]||value.count!=3)return @"경로 목적지에는 숫자 XYZ 값 세 개가 필요합니다.";
        for(id axis in value){if((error=typed(axis,@"number",c)))return error;id number=literal(axis);if(number&&([number doubleValue]<-64||[number doubleValue]>64))return @"경로 목적지 XYZ는 각각 -64~64 범위여야 합니다.";}
        return nil;
    }
    if(tween || [@[@"move",@"rotate",@"visible",@"collision",@"impulse",@"applyForce",@"setVelocity",@"setAngularVelocity"] containsObject:kind]) {
        BOOL physical=[@[@"impulse",@"applyForce",@"setVelocity",@"setAngularVelocity"] containsObject:kind];NSString *physicalName=[kind isEqual:@"impulse"]?@"충격량":[kind isEqual:@"applyForce"]?@"힘 적용":[kind isEqual:@"setVelocity"]?@"선속도 설정":@"각속도 설정";
        if((error=actorError(a[@"target"],c,[kind isEqual:@"collision"])))return error;
        if([@[@"visible",@"collision"] containsObject:kind])return typed(a[@"enabled"],@"boolean",c);
        NSArray *v=a[@"value"];if(![v isKindOfClass:NSArray.class] || v.count!=3)return @"X·Y·Z 세 값이 필요합니다.";
        for(id axis in v)if((error=typed(axis,@"number",c)))return error;
        NSString *idValue=[a[@"target"] isKindOfClass:NSString.class]?a[@"target"]:([a[@"target"][@"kind"] isEqual:@"actor"]?a[@"target"][@"actor"]:nil);
        NSDictionary *object=VRBehaviorDescriptor(c[@"scene"][@"objects"],idValue);
        NSDictionary *targetNode=[a[@"target"] isKindOfClass:NSDictionary.class]?a[@"target"]:nil;
        NSDictionary *functionParameter=[targetNode[@"kind"] isEqual:@"parameter"]?VRBehaviorDescriptor(c[@"function"][@"parameters"],targetNode[@"parameter"]):nil;
        id inputRequirements=c[@"scene"][@"prefabActorRequirements"][idValue ?: @""];
        BOOL opaqueActor=functionParameter!=nil || inputRequirements!=nil;
        if(physical && opaqueActor) {
            if((error=actorValueError(a[@"target"],c,NO,@[@"body"],NO)))return error;
            if(VRActorRequirementError(a[@"target"],c,@"controller",NO)==nil)return [NSString stringWithFormat:@"%@ 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.",physicalName];
        }
        if(physical && object && !inputRequirements) {
            NSDictionary *body=object[@"components"][@"collider"] ?: object[@"body"];
            if(![body[@"kind"] isEqual:@"dynamic"] || object[@"components"][@"controller"] || [object[@"type"] isEqual:@"player"])
                return [NSString stringWithFormat:@"%@ 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.",physicalName];
        }
        for(NSUInteger i=0;i<3;i++) {id n=literal(v[i]);if(!n)continue;double low=-360,high=360;
            if([@[@"move",@"tweenMove"] containsObject:kind]) {low=-64;high=64;if(i==1 && object && !c[@"scene"][@"prefabActorRequirements"][idValue ?: @""] && ![c[@"scene"][@"prefabRootId"] isEqual:idValue] && ![object[@"parentId"] length]){low=0;high=12;}}
            if(physical) {low=[kind isEqual:@"setAngularVelocity"]?-720:-100;high=[kind isEqual:@"setAngularVelocity"]?720:100;}
            if([n doubleValue]<low || [n doubleValue]>high)return physical?[NSString stringWithFormat:@"%@ 각 축은 %.0f~%.0f 범위여야 합니다.",physicalName,low,high]:@"직접 지정한 위치·회전이 대상 액터의 허용 범위를 벗어납니다.";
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
        if([f[@"returnType"] isEqual:@"void"])return a[@"value"]?@"반환값 없는 함수에서 값을 반환할 수 없습니다.":nil;
        if((error=typed(a[@"value"],f[@"returnType"],c)))return error;
        if(f[@"returnSchema"] && ![expressionCollectionSchema(a[@"value"],c) isEqual:f[@"returnSchema"]])return @"함수 반환값의 typeSchema가 선언과 다릅니다.";
        return nil;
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
            if(p[@"typeSchema"] && ![expressionCollectionSchema(arg[@"value"],c) isEqual:p[@"typeSchema"]])return @"함수 인자 값의 typeSchema가 선언과 다릅니다.";
            if([p[@"type"] isEqual:@"actor"]) {
                if((error=VRActorRequirementsError(p[@"requires"])))return error;
                if((error=actorValueError(arg[@"value"],c,[p[@"requiresCollision"] boolValue],p[@"requires"] ?: @[],YES)))return error;
            }
        }
        if(seen.count!=[f[@"parameters"] count])return @"모든 함수 인자에 값을 연결하세요.";
        if(a[@"result"]) {
            if([f[@"returnType"] isEqual:@"void"])return @"반환값 없는 함수는 결과 저장을 지정할 수 없습니다.";
            NSDictionary *v=VRReferencedVariable(c[@"variables"],a[@"result"]);if(!v || ![v[@"type"] isEqual:f[@"returnType"]])return @"반환값과 같은 자료형의 저장 변수가 필요합니다.";
            if(f[@"returnSchema"] && ![v[@"typeSchema"] isEqual:f[@"returnSchema"]])return @"반환값과 저장 변수의 typeSchema가 다릅니다.";
        }return nil;
    }
    if(![kind isEqual:@"forEach"] && !VRBehaviorDescriptor(c[@"catalog"][@"actions"],kind))return @"지원하지 않는 행동입니다.";
    return nil;
}
static NSString *blockError(NSArray *actions,NSDictionary *c,NSUInteger depth,NSUInteger *count,BOOL top) {
    if(![actions isKindOfClass:NSArray.class] || actions.count>32 || (top && !actions.count))return @"최상위 행동은 1~32개, 갈래는 0~32개여야 합니다.";
    if(depth>8)return @"행동 블록 깊이는 최대 8입니다.";
    for(NSUInteger i=0;i<actions.count;i++) {
        if(++*count>128)return @"갈래를 포함한 전체 행동은 최대 128개입니다.";
        id raw=actions[i];if(![raw isKindOfClass:NSDictionary.class])return @"행동 항목은 객체여야 합니다.";
        NSDictionary *a=raw;NSString *e=VRBehaviorActionError(a,c);
        if(!e && [a[@"type"] isEqual:@"if"]) {e=blockError(a[@"then"],c,depth+1,count,NO);if(!e)e=blockError(a[@"else"],c,depth+1,count,NO);}
        if(!e && [a[@"type"] isEqual:@"forEach"])e=blockError(a[@"actions"],c,depth+1,count,NO);
        if(e)return [NSString stringWithFormat:@"행동 %lu: %@",(unsigned long)i+1,e];
    }return nil;
}
NSString *VRBehaviorActionsError(NSArray *actions,NSDictionary *context,NSUInteger topLimit) {
    if(![actions isKindOfClass:NSArray.class] || !actions.count || actions.count>topLimit)return [NSString stringWithFormat:@"최상위 행동은 1~%lu개여야 합니다.",(unsigned long)topLimit];
    NSUInteger count=0;return blockError(actions,context,1,&count,YES);
}
static BOOL ends(NSArray *actions) {
    for(NSDictionary *a in actions) {
        if([@[@"return",@"portal",@"win",@"lose"] containsObject:a[@"type"]])return YES;
        if([a[@"type"] isEqual:@"if"] && ends(a[@"then"]) && ends(a[@"else"]))return YES;
    }return NO;
}
NSString *VRBehaviorFunctionError(NSDictionary *f,NSDictionary *context) {
    NSString *returnType=f[@"returnType"];BOOL compositeReturn=[@[@"array",@"map",@"record"] containsObject:returnType];
    if(!named(f) || ![@[@"void",@"boolean",@"number",@"string",@"actor",@"array",@"map",@"record"] containsObject:returnType])return @"함수 이름·ID·반환 자료형을 확인하세요.";
    if(compositeReturn?!logicCompositeFunctionTypeValid(returnType,f[@"returnSchema"],nil):f[@"returnSchema"]!=nil)return @"함수 반환 typeSchema와 자료형을 확인하세요.";
    for(NSString *key in @[@"parameters",@"locals"]) {
        NSArray *rows=f[key];if(![rows isKindOfClass:NSArray.class] || rows.count>8)return @"인자와 지역 변수는 각각 최대 8개입니다.";
        NSMutableSet *ids=[NSMutableSet set];
        for(NSDictionary *v in rows) {
            BOOL parameter=[key isEqual:@"parameters"],actor=[v[@"type"] isEqual:@"actor"],composite=[@[@"array",@"map",@"record"] containsObject:v[@"type"]];
            if(!named(v) || [ids containsObject:v[@"id"]] || (!scalar(v[@"type"]) && !actor && !composite))return @"인자·지역 변수의 이름·ID·자료형을 확인하세요.";
            [ids addObject:v[@"id"]];
            if(composite?!logicCompositeFunctionTypeValid(v[@"type"],v[@"typeSchema"],parameter?nil:v[@"initial"]):v[@"typeSchema"]!=nil)return @"복합 함수 인자·지역 변수 typeSchema를 확인하세요.";
            if(v[@"requiresCollision"] && (!parameter || !actor || CFGetTypeID((__bridge CFTypeRef)v[@"requiresCollision"])!=CFBooleanGetTypeID()))return @"충돌체 필요는 액터 인자에서만 사용합니다.";
            if(v[@"requires"]) {if(!parameter || !actor)return @"필요한 기능은 액터 인자에서만 사용합니다.";NSString *e=VRActorRequirementsError(v[@"requires"]);if(e)return e;}
            if(!parameter) {if(actor?(v[@"initial"]!=NSNull.null || v[@"options"]):(!composite&&!plain(v[@"initial"])))return @"액터 지역 초기값은 명시적 없음(null), 다른 초기값은 직접 입력 상수여야 합니다.";if(!composite){NSString *e=typed(v[@"initial"],v[@"type"],context);if(e)return e;}}
        }
    }
    NSUInteger count=0;NSString *e=blockError(f[@"actions"],context,1,&count,YES);if(e)return e;
    return ![f[@"returnType"] isEqual:@"void"] && !ends(f[@"actions"])?@"모든 정상 종료 갈래에서 값을 반환해야 합니다.":nil;
}
static NSString *stateMachinesError(id rawMachines,NSDictionary *logic,NSDictionary *catalog,NSDictionary *scene,NSArray *projectFunctions);
NSString *VRBehaviorLogicErrorInScene(NSDictionary *logic,NSDictionary *catalog,NSDictionary *scene) {
    return VRBehaviorProjectError(logic,catalog,scene,@[]);
}
NSString *VRBehaviorProjectError(NSDictionary *logic,NSDictionary *catalog,NSDictionary *scene,NSArray *projectFunctions) {
    NSMutableSet *variableIDs=[NSMutableSet set];
    NSArray *variables=logic[@"variables"];
    if(![variables isKindOfClass:NSArray.class] || variables.count>128)return @"변수 목록은 128개까지입니다.";
    NSDictionary *variableContext=VRBehaviorContext(logic,scene,catalog,nil,nil);
    for(NSDictionary *v in variables) {
        NSString *ref=VRVariableReference(v),*type=v[@"type"];
        BOOL composite=[@[@"array",@"map",@"record"] containsObject:type];
        if(!named(v) || ![@[@"game",@"level",@"entity"] containsObject:v[@"scope"]] || [variableIDs containsObject:ref] || (!scalar(type) && ![type isEqual:@"actor"] && !composite))return @"변수 이름·ID·범위·자료형을 확인하세요.";
        [variableIDs addObject:ref];
        if(composite) {if(v[@"options"] || !logicVariableCompositeValid(v))return @"복합 변수 typeSchema 또는 초기 JSON 값이 잘못되었습니다.";}
        else {
            if(v[@"typeSchema"] || ([type isEqual:@"actor"]?(v[@"initial"]!=NSNull.null || v[@"options"]):!plain(v[@"initial"])))return @"변수 초기값과 typeSchema를 확인하세요.";
            NSString *e=typed(v[@"initial"],type,variableContext);if(e)return e;
        }
    }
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
    }
    if(logic[@"stateMachines"]) {NSString *issue=stateMachinesError(logic[@"stateMachines"],logic,catalog,scene,projectFunctions);if(issue)return issue;}
    return nil;
}
static BOOL stateMachineIDValid(id value) {
    if(![value isKindOfClass:NSString.class] || ![value length] || [value length]>16)return NO;
    NSCharacterSet *invalid=[[NSCharacterSet characterSetWithCharactersInString:@"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"] invertedSet];
    return [value rangeOfCharacterFromSet:invalid].location==NSNotFound;
}
static NSArray *stateMachinePath(NSString *target,NSDictionary *states,NSString **issue) {
    NSMutableArray *reverse=[NSMutableArray array];NSMutableSet *seen=[NSMutableSet set];NSString *cursor=target;
    while(cursor.length) {
        NSDictionary *state=states[cursor];
        if(!state || [seen containsObject:cursor]){if(issue)*issue=@"상태 계층에 없는 ID 또는 순환이 있습니다.";return nil;}
        [seen addObject:cursor];[reverse addObject:cursor];cursor=state[@"parentId"];
        if(reverse.count>8){if(issue)*issue=@"상태 계층은 8단계까지입니다.";return nil;}
    }
    return [[reverse reverseObjectEnumerator] allObjects];
}
static NSString *stateMachineRuleError(NSDictionary *event,NSArray *conditions,NSArray *actions,NSDictionary *logic,NSDictionary *catalog,NSDictionary *scene,NSArray *projectFunctions) {
    if(![event isKindOfClass:NSDictionary.class] || ![event[@"type"] isKindOfClass:NSString.class] || !VRBehaviorDescriptor(catalog[@"events"],event[@"type"]))return @"상태 머신 이벤트 종류를 찾을 수 없습니다.";
    NSDictionary *context=VRBehaviorProjectContext(logic,scene,catalog,nil,event,projectFunctions,NO);NSString *issue;
    for(id condition in conditions){if(![condition isKindOfClass:NSDictionary.class])return @"전이 조건 항목은 객체여야 합니다.";if((issue=VRBehaviorConditionError(condition,context)))return issue;}
    NSUInteger count=0;return blockError(actions,context,1,&count,YES);
}
static NSString *stateMachinesError(id rawMachines,NSDictionary *logic,NSDictionary *catalog,NSDictionary *scene,NSArray *projectFunctions) {
    if(![rawMachines isKindOfClass:NSArray.class] || [rawMachines count]>16)return @"상태 머신은 16개까지의 배열이어야 합니다.";
    NSMutableSet *machineIDs=[NSMutableSet set],*machineVariables=[NSMutableSet set];NSUInteger compiledRules=0;
    for(id rawMachine in rawMachines) {
        if(![rawMachine isKindOfClass:NSDictionary.class])return @"상태 머신 항목은 객체여야 합니다.";
        NSDictionary *machine=rawMachine;
        NSString *identifier=machine[@"id"],*name=machine[@"name"],*variableRef=machine[@"variable"],*initial=machine[@"initial"];
        if(!stateMachineIDValid(identifier) || !taskNameValid(name) || ![variableRef isKindOfClass:NSString.class] || ![initial isKindOfClass:NSString.class] || [machineIDs containsObject:identifier])return @"상태 머신 ID·이름·상태 변수를 확인하세요.";
        [machineIDs addObject:identifier];if([machineVariables containsObject:variableRef])return @"상태 변수를 여러 머신에서 공유할 수 없습니다.";[machineVariables addObject:variableRef];
        NSDictionary *stateVariable=VRReferencedVariable(logic[@"variables"],variableRef);
        NSArray *states=machine[@"states"],*transitions=machine[@"transitions"];
        if(!stateVariable || ![stateVariable[@"type"] isEqual:@"string"] || stateVariable[@"typeSchema"] || ![stateVariable[@"options"] isKindOfClass:NSArray.class] || ![stateVariable[@"options"] count])return @"상태 머신에는 문자열 선택 변수 하나가 필요합니다.";
        if(![states isKindOfClass:NSArray.class] || states.count<2 || states.count>64 || ![transitions isKindOfClass:NSArray.class] || transitions.count>128)return @"상태 머신은 상태 2~64개, 전이 0~128개여야 합니다.";
        NSMutableDictionary *byID=[NSMutableDictionary dictionary],*children=[NSMutableDictionary dictionary];
        for(id rawState in states) {
            if(![rawState isKindOfClass:NSDictionary.class])return @"상태 항목은 객체여야 합니다.";
            NSDictionary *state=rawState;
            NSString *stateID=state[@"id"],*stateName=state[@"name"],*parent=state[@"parentId"];
            if(!stateMachineIDValid(stateID) || !taskNameValid(stateName) || ![parent isKindOfClass:NSString.class] || ![state[@"onEnter"] isKindOfClass:NSArray.class] || [state[@"onEnter"] count]>32 || ![state[@"onExit"] isKindOfClass:NSArray.class] || [state[@"onExit"] count]>32 || byID[stateID])return @"상태 ID·이름·부모·진입·종료 행동을 확인하세요.";
            byID[stateID]=state;
        }
        for(NSString *stateID in byID) {
            NSString *parent=byID[stateID][@"parentId"];
            if(parent.length) {if(!byID[parent] || [parent isEqual:stateID])return @"상태 부모를 찾을 수 없습니다.";if(!children[parent])children[parent]=[NSMutableArray array];[children[parent] addObject:stateID];}
        }
        NSMutableArray *leaves=[NSMutableArray array];NSString *pathIssue;
        for(NSString *stateID in byID) {if(!stateMachinePath(stateID,byID,&pathIssue))return pathIssue;if(![children[stateID] count])[leaves addObject:stateID];}
        if(leaves.count<2 || ![leaves containsObject:initial])return @"초기 상태는 leaf여야 하며 leaf 상태는 두 개 이상이어야 합니다.";
        if(![stateVariable[@"initial"] isEqual:initial])return @"상태 변수 초기값은 머신의 초기 상태와 같아야 합니다.";
        NSArray *options=stateVariable[@"options"];
        if([NSSet setWithArray:options].count!=options.count || [NSSet setWithArray:options].count!=leaves.count || ![[NSSet setWithArray:options] isEqualToSet:[NSSet setWithArray:leaves]])return @"상태 변수 선택지는 leaf 상태 ID와 정확히 일치해야 합니다.";
        NSDictionary *(^conditionForState)(NSString *)=^NSDictionary *(NSString *stateID){return @{ @"variable":variableRef,@"op":@"eq",@"value":@{@"kind":@"literal",@"value":stateID} };};
        NSArray *initialPath=stateMachinePath(initial,byID,&pathIssue);NSMutableArray *initialActions=[NSMutableArray array];for(NSString *stateID in initialPath)[initialActions addObjectsFromArray:byID[stateID][@"onEnter"]];
        if(initialActions.count){compiledRules++;NSString *issue=stateMachineRuleError(@{@"type":@"start"},@[conditionForState(initial)],initialActions,logic,catalog,scene,projectFunctions);if(issue)return [NSString stringWithFormat:@"상태 머신 %@ 초기 진입 행동: %@",name,issue];}
        NSMutableSet *transitionIDs=[NSMutableSet set];
        for(id rawTransition in transitions) {
            if(![rawTransition isKindOfClass:NSDictionary.class])return @"전이 항목은 객체여야 합니다.";
            NSDictionary *transition=rawTransition;
            NSString *transitionID=transition[@"id"],*transitionName=transition[@"name"],*from=transition[@"from"],*to=transition[@"to"];
            id priority=transition[@"priority"];NSArray *conditions=transition[@"conditions"],*actions=transition[@"actions"];
            double priorityValue=[priority isKindOfClass:NSNumber.class]?[priority doubleValue]:-1;
            if(!stateMachineIDValid(transitionID) || [transitionID isEqual:@"initial"] || !taskNameValid(transitionName) || [transitionIDs containsObject:transitionID] || ![priority isKindOfClass:NSNumber.class] || CFGetTypeID((__bridge CFTypeRef)priority)==CFBooleanGetTypeID() || !isfinite(priorityValue) || floor(priorityValue)!=priorityValue || priorityValue<0 || priorityValue>32767 || ![from isKindOfClass:NSString.class] || ![to isKindOfClass:NSString.class] || !byID[from] || !byID[to] || [children[to] count] || ![conditions isKindOfClass:NSArray.class] || conditions.count>16 || ![actions isKindOfClass:NSArray.class] || actions.count>32 || ![transition[@"event"] isKindOfClass:NSDictionary.class])return @"전이 ID·이름·우선순위·이벤트·상태·조건·행동을 확인하세요.";
            [transitionIDs addObject:transitionID];
            for(NSString *leaf in leaves) {
                NSArray *fromPath=stateMachinePath(leaf,byID,&pathIssue);if(!fromPath)return pathIssue;
                if(![fromPath containsObject:from])continue;
                NSArray *toPath=stateMachinePath(to,byID,&pathIssue);if(!toPath)return pathIssue;NSUInteger common=0;
                while(common<fromPath.count&&common<toPath.count&&[fromPath[common] isEqual:toPath[common]])common++;
                if([leaf isEqual:to] && common>0)common--;
                NSMutableArray *compiledActions=[NSMutableArray array];for(NSUInteger i=fromPath.count;i>common;i--)[compiledActions addObjectsFromArray:byID[fromPath[i-1]][@"onExit"]];[compiledActions addObjectsFromArray:actions];
                [compiledActions addObject:@{@"type":@"set",@"variable":variableRef,@"value":@{@"kind":@"literal",@"value":to}}];
                for(NSUInteger i=common;i<toPath.count;i++)[compiledActions addObjectsFromArray:byID[toPath[i]][@"onEnter"]];
                NSMutableArray *compiledConditions=[NSMutableArray arrayWithObject:conditionForState(leaf)];[compiledConditions addObjectsFromArray:conditions];
                compiledRules++;NSString *issue=stateMachineRuleError(transition[@"event"],compiledConditions,compiledActions,logic,catalog,scene,projectFunctions);
                if(issue)return [NSString stringWithFormat:@"상태 머신 %@ 전이 %@: %@",name,transitionName,issue];
            }
        }
    }
    if(compiledRules+[logic[@"rules"] count]>128)return @"상태 머신 전개 후 규칙은 128개까지입니다.";
    return nil;
}
// Compatibility entry point for expression-only tests and legacy condition forms.
NSString *VRBehaviorLogicError(NSDictionary *logic,NSDictionary *catalog) {return VRBehaviorLogicErrorInScene(logic,catalog,nil);}
static BOOL actorExpression(id value,NSDictionary *context) {
    if(value==NSNull.null)return YES;
    if(![value isKindOfClass:NSDictionary.class])return NO;
    NSString *kind=value[@"kind"];
    if([kind isEqual:@"literal"])return value[@"value"]==NSNull.null;
    if([kind isEqual:@"actor"])return YES;
    if([kind isEqual:@"parameter"])return [VRBehaviorDescriptor(context[@"function"][@"parameters"],value[@"parameter"])[@"type"] isEqual:@"actor"];
    if([kind isEqual:@"variable"])return [VRReferencedVariable(context[@"variables"],value[@"variable"])[@"type"] isEqual:@"actor"];
    if([kind isEqual:@"event"])return [@[@"actor",@"other"] containsObject:value[@"field"]] || ([@[@"old",@"new"] containsObject:value[@"field"]] && [VRReferencedVariable(context[@"variables"],context[@"event"][@"variable"])[@"type"] isEqual:@"actor"]);
    return NO;
}
static NSInteger valueVersion(id value,NSDictionary *context) {
    if(value==NSNull.null)return 7;
    if([value isKindOfClass:NSArray.class]) {NSInteger version=1;for(id item in value)version=MAX(version,valueVersion(item,context));return version;}
    if(![value isKindOfClass:NSDictionary.class])return 1;
    NSString *kind=value[@"kind"];NSInteger version=2;
    if([kind isEqual:@"property"])version=5;
    else if([@[@"parameter",@"actor"] containsObject:kind] || ([kind isEqual:@"event"] && [value[@"field"] isEqual:@"actor"]))version=3;
    if([kind isEqual:@"operation"] && [value[@"op"] isEqual:@"hypot"])version=16;
    if([kind isEqual:@"operation"] && [@[@"length",@"get",@"contains",@"hasKey",@"sort",@"append",@"removeAt",@"put",@"delete"] containsObject:value[@"op"]])version=8;
    if([kind isEqual:@"operation"] && [value[@"op"] isEqual:@"overlaps"])version=10;
    if([kind isEqual:@"property"] && [value[@"property"] isEqual:@"navigation.status"])version=18;
    if(([kind isEqual:@"literal"] && value[@"value"]==NSNull.null) || ([kind isEqual:@"variable"] && actorExpression(value,context)) || ([kind isEqual:@"event"] && ![value[@"field"] isEqual:@"actor"] && actorExpression(value,context)) || ([kind isEqual:@"property"] && [@[@"actor.exists",@"actor.active"] containsObject:value[@"property"]]))version=7;
    if([kind isEqual:@"operation"] && [@[@"eq",@"ne"] containsObject:value[@"op"]])for(id argument in value[@"args"])if(actorExpression(argument,context))version=7;
    version=MAX(version,valueVersion(value[@"args"],context));
    if([kind isEqual:@"property"])version=MAX(version,valueVersion(value[@"target"],context));
    return version;
}
static NSInteger actionVersion(NSArray *actions,NSDictionary *context) {
    NSInteger version=1;
    for(NSDictionary *a in actions) {
        NSString *type=a[@"type"];
        if([@[@"call",@"if",@"return"] containsObject:type])version=MAX(version,3);
        if([@[@"wait",@"startTask",@"cancelTask",@"tweenMove",@"tweenRotate"] containsObject:type])version=MAX(version,6);
        if([@[@"spawn",@"destroy",@"active"] containsObject:type])version=7;
        if([type isEqual:@"forEach"])version=8;
        if([type isEqual:@"impulse"])version=11;
        if([type isEqual:@"setVelocity"])version=12;
        if([type isEqual:@"setAngularVelocity"])version=13;
        if([type isEqual:@"applyForce"])version=14;
        if([type isEqual:@"respawn"])version=15;
        if([type isEqual:@"setRespawnPoint"])version=16;
        if([@[@"playAudio",@"stopAudio"] containsObject:type])version=17;
        if([type isEqual:@"navigate"])version=18;
        if([type isEqual:@"call"] && [a[@"scope"] isEqual:@"project"])version=MAX(version,4);
        if(a[@"payload"])version=MAX(version,2);
        for(NSString *key in @[@"value",@"payload",@"condition",@"target",@"enabled",@"text",@"seconds"])
            version=MAX(version,valueVersion(a[key],context));
        // Dynamic action fields predate property reads and require logic3.
        for(NSString *key in @[@"target",@"enabled",@"text"])if([a[key] isKindOfClass:NSDictionary.class])version=MAX(version,3);
        if([a[@"value"] isKindOfClass:NSArray.class])for(id axis in a[@"value"])if([axis isKindOfClass:NSDictionary.class])version=MAX(version,3);
        for(NSDictionary *argument in a[@"arguments"])version=MAX(version,valueVersion(argument[@"value"],context));
        if([a[@"variable"] hasPrefix:@"local:"])version=MAX(version,3);
        if([type isEqual:@"if"])version=MAX(version,MAX(actionVersion(a[@"then"],context),actionVersion(a[@"else"],context)));
        if([type isEqual:@"forEach"])version=MAX(version,actionVersion(a[@"actions"],context));
    }return version;
}
NSDictionary *VRBehaviorPromoteLogic(NSDictionary *logic) {return VRBehaviorPromoteLogicInScene(logic,nil);}
NSDictionary *VRBehaviorPromoteLogicInScene(NSDictionary *logic,NSDictionary *scene) {
    NSMutableDictionary *out=VRBehaviorCopy(logic);NSInteger version=MAX(1,[logic[@"version"] integerValue]);
    if([logic[@"signals"] count])version=MAX(version,2);if([logic[@"functions"] count])version=MAX(version,3);
    for(NSDictionary *v in logic[@"variables"])if([v[@"type"] isEqual:@"actor"])version=7;else if([@[@"array",@"map",@"record"] containsObject:v[@"type"]])version=8;
    for(NSDictionary *f in logic[@"functions"]) {
        NSDictionary *context=VRBehaviorContext(logic,scene,nil,f,nil);
        version=MAX(version,actionVersion(f[@"actions"],context));
        if([f[@"returnType"] isEqual:@"actor"])version=7;
        if(f[@"returnSchema"])version=8;
        for(NSDictionary *local in f[@"locals"])if([local[@"type"] isEqual:@"actor"])version=7;else if(local[@"typeSchema"])version=8;
        for(NSDictionary *parameter in f[@"parameters"])if(parameter[@"typeSchema"])version=8;
        for(NSDictionary *parameter in f[@"parameters"])if(parameter[@"requires"])version=MAX(version,[parameter[@"requires"] containsObject:@"tween"]?6:5);
    }
    for(NSDictionary *r in logic[@"rules"]) {NSDictionary *event=r[@"event"];if([event[@"type"] isEqual:@"update"])version=MAX(version,14);NSDictionary *context=VRBehaviorContext(logic,scene,nil,nil,event);version=MAX(version,actionVersion(r[@"actions"],context));for(NSDictionary *c in r[@"conditions"])version=MAX(version,valueVersion(c[@"value"],context));}
    for(NSDictionary *machine in logic[@"stateMachines"]) {
        for(NSDictionary *state in machine[@"states"]) {
            NSDictionary *context=VRBehaviorContext(logic,scene,nil,nil,nil);
            version=MAX(version,actionVersion(state[@"onEnter"],context));
            version=MAX(version,actionVersion(state[@"onExit"],context));
        }
        for(NSDictionary *transition in machine[@"transitions"]) {
            if([transition[@"event"] isKindOfClass:NSDictionary.class] && [transition[@"event"][@"type"] isEqual:@"update"])version=MAX(version,14);
            NSDictionary *context=VRBehaviorContext(logic,scene,nil,nil,transition[@"event"]);
            version=MAX(version,actionVersion(transition[@"actions"],context));
            for(NSDictionary *condition in transition[@"conditions"])version=MAX(version,valueVersion(condition[@"value"],context));
        }
    }
    // Older value promotions assign their historical floor directly. Restore
    // the input format floor afterward, then apply the format-9 graph floor.
    version=MAX(version,[logic[@"version"] integerValue]);
    if(logic[@"stateMachines"])version=MAX(version,9);
    out[@"version"]=@(version);if(version>=2){if(!out[@"signals"])out[@"signals"]=@[];}else[out removeObjectForKey:@"signals"];
    if(version>=3){if(!out[@"functions"])out[@"functions"]=@[];}else[out removeObjectForKey:@"functions"];
    if(version>=9){if(!out[@"stateMachines"])out[@"stateMachines"]=@[];}else[out removeObjectForKey:@"stateMachines"];return out;
}

static void remapSelf(NSMutableArray *actions,NSString *oldID,NSString *newID,BOOL projectScope) {
    for(NSMutableDictionary *action in actions){
        if([@[@"call",@"startTask"] containsObject:action[@"type"]] && [action[@"function"] isEqual:oldID] && (projectScope?[action[@"scope"] isEqual:@"project"]:!action[@"scope"]))action[@"function"]=newID;
        if([action[@"type"] isEqual:@"if"]){remapSelf(action[@"then"],oldID,newID,projectScope);remapSelf(action[@"else"],oldID,newID,projectScope);}
        if([action[@"type"] isEqual:@"forEach"])remapSelf(action[@"actions"],oldID,newID,projectScope);
    }
}
NSDictionary *VRBehaviorDuplicateFunction(NSDictionary *function,BOOL projectScope) {
    NSMutableDictionary *copy=VRBehaviorCopy(function);NSString *identifier=VRBehaviorID(@"function_");
    copy[@"id"]=identifier;NSString *name=[function[@"name"] stringByAppendingString:@" 복사"];
    if([name lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4<=80)copy[@"name"]=name;
    remapSelf(copy[@"actions"],function[@"id"],identifier,projectScope);return copy;
}
