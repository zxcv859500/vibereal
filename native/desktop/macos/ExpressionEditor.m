#import "ExpressionEditor.h"
#import "ActorRequirements.h"
#import "WorkspaceChrome.h"
#include <math.h>

static NSString *scalarType(id value) {
    if ([value isKindOfClass:NSString.class]) return @"string";
    if ([value isKindOfClass:NSNumber.class])
        return CFGetTypeID((__bridge CFTypeRef)value)==CFBooleanGetTypeID()?@"boolean":@"number";
    return nil;
}
static id initial(NSString *type) { if([type isEqual:@"actor"])return NSNull.null;return [type isEqual:@"boolean"]?@NO:[type isEqual:@"string"]?@"":@0; }
static BOOL nullActor(id value) {return value==NSNull.null || ([value isKindOfClass:NSDictionary.class] && [value[@"kind"] isEqual:@"literal"] && value[@"value"]==NSNull.null);}
static NSString *displayKind(id value) {return nullActor(value)?@"none":[value isKindOfClass:NSDictionary.class]?value[@"kind"]:@"literal";}
static NSString *typeLabel(NSString *type) {
    return [type isEqual:@"number"]?@"숫자":[type isEqual:@"boolean"]?@"참/거짓":[type isEqual:@"string"]?@"문자열":[type isEqual:@"actor"]?@"액터":[type isEqual:@"typedValue"]?@"같은 원소 자료형·descriptor 값":[type isEqual:@"collection"]?@"배열·맵":[type isEqual:@"collectionKey"]?@"배열 인덱스·맵 키":@"값";
}
static BOOL accepts(NSString *expected,NSString *actual) { return ([expected isEqual:@"scalar"] && [@[@"boolean",@"number",@"string"] containsObject:actual]) || ([expected isEqual:@"typedValue"] && ([actual isEqual:@"scalar"] || [@[@"boolean",@"number",@"string",@"actor",@"array",@"map",@"record"] containsObject:actual])) || ([expected isEqual:@"comparable"] && [@[@"boolean",@"number",@"string",@"actor"] containsObject:actual]) || ([expected isEqual:@"collection"] && [@[@"array",@"map"] containsObject:actual]) || ([expected isEqual:@"collectionKey"] && [@[@"number",@"string"] containsObject:actual]) || ([actual isEqual:@"scalar"] && [@[@"number",@"boolean",@"string",@"typedValue"] containsObject:expected]) || [expected isEqual:actual]; }
static BOOL compositeType(NSString *type) {return [@[@"array",@"map",@"record"] containsObject:type];}
static BOOL operationResultAccepts(NSString *expected,NSDictionary *operation) {
    return ([operation[@"id"] isEqual:@"get"]&&compositeType(expected)) || accepts(expected,operation[@"result"]);
}
static BOOL fail(NSString **error,NSString *message) { if(error)*error=message;return NO; }
static NSArray *operators(NSDictionary *context) { return context[@"catalog"][@"expressions"][@"operators"] ?: @[]; }
static NSArray *properties(NSDictionary *context) { return [(context[@"catalog"][@"expressions"][@"properties"] ?: @[]) arrayByAddingObjectsFromArray:context[@"catalog"][@"expressions"][@"safeProperties"] ?: @[]]; }
static NSDictionary *collectionElementDescriptor(NSDictionary *variable) {
    NSString *type=variable[@"type"];id raw=variable[@"typeSchema"];
    if(![@[@"array",@"map"] containsObject:type] || ![raw isKindOfClass:NSDictionary.class])return nil;
    NSDictionary *schema=raw;id rawRoot=schema[@"root"];
    if(![schema[@"version"] isEqual:@1] || ![rawRoot isKindOfClass:NSDictionary.class])return nil;
    NSDictionary *root=rawRoot;if(![root[@"kind"] isEqual:type])return nil;
    NSDictionary *element=root[[type isEqual:@"array"]?@"items":@"values"];
    return [element isKindOfClass:NSDictionary.class]?element:nil;
}
static NSDictionary *directCollectionSource(id expression,NSDictionary *context,NSString *expected) {
    if(![expression isKindOfClass:NSDictionary.class] || ![expression[@"kind"] isEqual:@"variable"] || ![expression[@"variable"] isKindOfClass:NSString.class])return nil;
    NSDictionary *source=VRReferencedVariable(context[@"variables"],expression[@"variable"]);
    NSString *type=source[@"type"];
    if(!source || ![expected isEqual:@"collection"] && ![type isEqual:expected] || !collectionElementDescriptor(source))return nil;
    return source;
}
static id initialOperationOperand(NSString *type,NSDictionary *context) {
    if([@[@"collection",@"array",@"map"] containsObject:type]) {
        for(NSDictionary *variable in context[@"variables"]) {
            NSString *kind=variable[@"type"];
            if(([type isEqual:@"collection"] && [@[@"array",@"map"] containsObject:kind]) || [kind isEqual:type])
                if(collectionElementDescriptor(variable))return @{ @"kind":@"variable",@"variable":VRVariableReference(variable) };
        }
        return @{ @"kind":@"variable",@"variable":@"" };
    }
    return initial([@[@"scalar",@"collectionKey"] containsObject:type]?@"number":type);
}
static NSDictionary *expressionCollectionSchema(id value,NSDictionary *context) {
    if(![value isKindOfClass:NSDictionary.class])return nil;
    NSDictionary *source=nil;NSString *kind=value[@"kind"],*operation=value[@"op"];
    if([kind isEqual:@"variable"])source=VRReferencedVariable(context[@"variables"],value[@"variable"]);
    else if([kind isEqual:@"operation"]&&[operation isEqual:@"get"]) {
        NSArray *args=value[@"args"];if(![args isKindOfClass:NSArray.class]||args.count!=2)return nil;
        NSDictionary *parentSchema=expressionCollectionSchema(args[0],context),*root=parentSchema[@"root"];
        NSString *parentKind=root[@"kind"];
        if(![@[@"array",@"map"] containsObject:parentKind])return nil;
        NSDictionary *element=root[[parentKind isEqual:@"array"]?@"items":@"values"];
        if(compositeType(element[@"kind"]))return @{@"version":@1,@"root":element};
        return nil;
    }
    else if([kind isEqual:@"operation"]&&[@[@"sort",@"append",@"removeAt",@"put",@"delete"] containsObject:operation]) {
        NSArray *args=value[@"args"];id first=[args isKindOfClass:NSArray.class]&&args.count?args[0]:nil;
        return [args isKindOfClass:NSArray.class]&&args.count?expressionCollectionSchema(first,context):nil;
    }
    return [source[@"typeSchema"] isKindOfClass:NSDictionary.class]?source[@"typeSchema"]:nil;
}
static NSDictionary *signalNamed(NSArray *signals,NSString *name) {
    for(NSDictionary *s in signals)if([s[@"name"] isEqual:name])return s;return nil;
}
NSArray *VRExpressionEventChoices(NSDictionary *context) {
    NSMutableArray *out=[NSMutableArray array];if(context[@"function"])return out;NSDictionary *event=context[@"event"];
    for(NSDictionary *field in context[@"catalog"][@"expressions"][@"eventFields"]) {
        if(![field[@"events"] containsObject:event[@"type"]])continue;
        NSString *type=field[@"type"];
        if([type isEqual:@"changedVariable"])type=VRReferencedVariable(context[@"variables"],event[@"variable"])[@"type"];
        if([type isEqual:@"signalPayload"])type=signalNamed(context[@"signals"],event[@"name"])[@"type"];
        if(type && ![type isEqual:@"none"])[out addObject:@{@"value":field[@"id"],@"label":[NSString stringWithFormat:@"%@ · %@",field[@"label"],typeLabel(type)],@"type":type}];
    }
    return out;
}
static NSString *infer(id value,NSDictionary *context,NSUInteger depth,NSUInteger *count,NSString **error) {
    NSDictionary *limits=context[@"catalog"][@"expressions"];
    if(depth>[(limits[@"maxDepth"] ?: @8) unsignedIntegerValue] || ++*count>[(limits[@"maxNodes"] ?: @64) unsignedIntegerValue]) {
        fail(error,@"수식은 깊이 8, 노드 64개 이하여야 합니다.");return nil;
    }
    NSString *type=scalarType(value);
    if(value==NSNull.null)return @"actor";
    if(type) {
        if([type isEqual:@"number"] && (!isfinite([value doubleValue]) || fabs([value doubleValue])>1e6)) {
            fail(error,@"숫자는 −1000000~1000000의 유한한 값이어야 합니다.");return nil;
        }
        if([type isEqual:@"string"] && [value lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4>160) {
            fail(error,@"문자열은 160자 이하여야 합니다.");return nil;
        }
        return type;
    }
    if(![value isKindOfClass:NSDictionary.class]){fail(error,@"지원하지 않는 값 표현입니다.");return nil;}
    NSString *kind=value[@"kind"];NSArray *keys;
    if([context[@"uiAction"] boolValue] && ([@[@"event",@"parameter"] containsObject:kind] || ([kind isEqual:@"variable"] && [value[@"variable"] hasPrefix:@"local:"]))){fail(error,@"버튼 행동에는 이벤트·함수 인자·지역값이 없습니다.");return nil;}
    if([context[@"projectFunction"] boolValue] && ([kind isEqual:@"actor"] || [kind isEqual:@"event"] || ([kind isEqual:@"variable"] && ![value[@"variable"] hasPrefix:@"local:"]))){fail(error,@"공용 함수는 인자·지역값만 읽습니다. 액터·이벤트·일반 변수는 호출자가 인자로 전달하세요.");return nil;}
    if([kind isEqual:@"literal"])keys=@[@"kind",@"value"];
    else if([kind isEqual:@"variable"])keys=@[@"kind",@"variable"];
    else if([kind isEqual:@"parameter"])keys=@[@"kind",@"parameter"];
    else if([kind isEqual:@"actor"])keys=@[@"kind",@"actor"];
    else if([kind isEqual:@"event"])keys=@[@"kind",@"field"];
    else if([kind isEqual:@"operation"])keys=@[@"kind",@"op",@"args"];
    else if([kind isEqual:@"property"])keys=@[@"kind",@"property",@"target"];
    else{fail(error,@"지원하지 않는 수식 종류입니다. 기존 값은 보존했습니다.");return nil;}
    if(![[NSSet setWithArray:[value allKeys]] isEqual:[NSSet setWithArray:keys]]){fail(error,@"수식의 필수 속성 또는 알 수 없는 속성을 확인하세요.");return nil;}
    if([kind isEqual:@"literal"]) {
        if(!scalarType(value[@"value"]) && value[@"value"]!=NSNull.null){fail(error,@"직접 입력에는 참/거짓·숫자·문자열 또는 액터 없음(null)을 사용하세요.");return nil;}
        // A literal wrapper is one node, not an extra nested expression.
        NSUInteger ignored=0;return infer(value[@"value"],context,1,&ignored,error);
    }
    if([kind isEqual:@"variable"]) {
        type=VRReferencedVariable(context[@"variables"],value[@"variable"])[@"type"];
        if(!type)fail(error,@"참조 변수가 없습니다. 변수 선택을 확인하세요.");return type;
    }
    if([kind isEqual:@"parameter"]) {
        type=VRBehaviorDescriptor(context[@"function"][@"parameters"],value[@"parameter"])[@"type"];
        if(!type)fail(error,@"현재 함수에 없는 인자입니다.");return type;
    }
    if([kind isEqual:@"actor"]) {
        if(VRBehaviorDescriptor(context[@"scene"][@"objects"],value[@"actor"]))return @"actor";
        fail(error,@"현재 레벨에 없는 액터입니다.");return nil;
    }
    if([kind isEqual:@"event"]) {
        for(NSDictionary *f in VRExpressionEventChoices(context))if([f[@"value"] isEqual:value[@"field"]])return f[@"type"];
        fail(error,@"현재 규칙 이벤트에서 사용할 수 없는 이벤트 값입니다.");return nil;
    }
    if([kind isEqual:@"property"]) {
        NSDictionary *property=VRBehaviorDescriptor(properties(context),value[@"property"]);id target=value[@"target"];
        if(!property){fail(error,@"지원하지 않는 액터 속성입니다. 기존 속성과 대상은 보존했습니다.");return nil;}
        NSString *targetType=infer(target,context,depth+1,count,error);if(!targetType)return nil;
        if(![targetType isEqual:@"actor"]){fail(error,@"속성의 대상은 액터 자료형이어야 합니다.");return nil;}
        if([@[@"actor.exists",@"actor.active"] containsObject:value[@"property"]])return property[@"type"];
        if(nullActor(target)){fail(error,@"일반 속성에는 액터 없음(null)을 사용할 수 없습니다.");return nil;}
        NSString *issue=VRActorRequirementError(target,context,property[@"requires"],NO);
        if(issue){fail(error,issue);return nil;}return property[@"type"];
    }
    NSDictionary *op=VRBehaviorDescriptor(operators(context),value[@"op"]);NSArray *args=value[@"args"],*inputs=op[@"inputs"];
    if(!op || ![args isKindOfClass:NSArray.class] || args.count!=inputs.count){fail(error,@"계산 종류와 입력 개수를 확인하세요.");return nil;}
    NSString *operation=value[@"op"];
    if([@[@"length",@"get",@"contains",@"hasKey",@"sort",@"append",@"removeAt",@"put",@"delete"] containsObject:operation]) {
        NSString *sourceType=infer(args[0],context,depth+1,count,error);if(!sourceType)return nil;
        NSDictionary *source=nil,*schema=nil,*root=nil,*element=nil;
        schema=expressionCollectionSchema(args[0],context);root=schema[@"root"];
        NSString *rootKind=root[@"kind"];
        if(![@[@"array",@"map"] containsObject:rootKind]||![sourceType isEqual:rootKind]){fail(error,@"배열·맵 descriptor가 있는 수식이 필요합니다.");return nil;}
        element=root[[rootKind isEqual:@"array"]?@"items":@"values"];
        if([operation isEqual:@"length"])return @"number";
        if([operation isEqual:@"get"]) {
            NSString *elementType=element[@"kind"];
            NSString *keyType=infer(args[1],context,depth+1,count,error);
            NSString *expectedKey=[sourceType isEqual:@"array"]?@"number":@"string";
            if(![keyType isEqual:expectedKey]){fail(error,@"배열에는 숫자 인덱스, 맵에는 문자열 키가 필요합니다.");return nil;}
            if(![@[@"boolean",@"number",@"string"] containsObject:elementType]&&!compositeType(elementType)){fail(error,@"지원하지 않는 중첩 원소 형식입니다.");return nil;}
            return elementType;
        }
        if([operation isEqual:@"sort"]) {
            if(![@[@"boolean",@"number",@"string"] containsObject:element[@"kind"]]){fail(error,@"네이티브 sort 편집은 기본형 원소 배열만 지원합니다.");return nil;}
            return @"array";
        }
        if([operation isEqual:@"append"]) {
            NSString *elementType=element[@"kind"];
            NSString *actual=infer(args[1],context,depth+1,count,error);
            if(![actual isEqual:elementType]){fail(error,@"추가할 값은 배열 원소와 같은 자료형이어야 합니다.");return nil;}
            if(compositeType(elementType)) {
                NSDictionary *expected=@{@"version":@1,@"root":element},*actualSchema=expressionCollectionSchema(args[1],context);
                if(![actualSchema isEqual:expected]){fail(error,@"추가할 값의 typeSchema가 배열 원소 descriptor와 다릅니다.");return nil;}
            } else if(![@[@"boolean",@"number",@"string",@"actor"] containsObject:elementType]){fail(error,@"배열 원소 descriptor를 확인하세요.");return nil;}
            return @"array";
        }
        if([operation isEqual:@"removeAt"]) {
            NSString *indexType=infer(args[1],context,depth+1,count,error);
            if(![indexType isEqual:@"number"]){fail(error,@"배열 인덱스는 숫자여야 합니다.");return nil;}
            return @"array";
        }
        if([operation isEqual:@"put"]) {
            NSString *elementType=element[@"kind"];
            NSString *keyType=infer(args[1],context,depth+1,count,error),*actual=infer(args[2],context,depth+1,count,error);
            if(![keyType isEqual:@"string"]||![actual isEqual:elementType]){fail(error,@"맵에는 문자열 키와 같은 자료형의 값이 필요합니다.");return nil;}
            if(compositeType(elementType)) {
                NSDictionary *expected=@{@"version":@1,@"root":element},*actualSchema=expressionCollectionSchema(args[2],context);
                if(![actualSchema isEqual:expected]){fail(error,@"맵 값의 typeSchema와 일치하는 복합 값을 선택하세요.");return nil;}
            } else if(![@[@"boolean",@"number",@"string",@"actor"] containsObject:elementType]){fail(error,@"맵 값 descriptor를 확인하세요.");return nil;}
            return @"map";
        }
        if([operation isEqual:@"delete"]) {
            NSString *keyType=infer(args[1],context,depth+1,count,error);
            if(![keyType isEqual:@"string"]){fail(error,@"맵 키는 문자열이어야 합니다.");return nil;}
            return @"map";
        }
        if([operation isEqual:@"contains"]) {
            NSString *elementType=element[@"kind"];
            if(![@[@"boolean",@"number",@"string"] containsObject:elementType]){fail(error,@"contains는 기본형 원소 배열만 지원합니다.");return nil;}
            NSString *actual=infer(args[1],context,depth+1,count,error);
            if(!actual)return nil;
            if(![actual isEqual:elementType]){fail(error,@"배열 원소와 같은 자료형의 값이 필요합니다.");return nil;}
            return @"boolean";
        }
        NSString *keyType=infer(args[1],context,depth+1,count,error);
        if(![keyType isEqual:@"string"]){fail(error,@"맵 키는 문자열이어야 합니다.");return nil;}
        return @"boolean";
    }
    NSString *first;
    for(NSUInteger i=0;i<args.count;i++) {
        NSString *actual=infer(args[i],context,depth+1,count,error);if(!actual)return nil;
        NSString *expected=[inputs[i] isEqual:@"same"]?first:inputs[i];
        BOOL actorEquality=i==0 && [@[@"eq",@"ne"] containsObject:value[@"op"]] && [actual isEqual:@"actor"];
        if(!actorEquality && !accepts(expected,actual)){fail(error,[NSString stringWithFormat:@"%@의 %lu번째 입력은 %@이어야 합니다.",op[@"label"],(unsigned long)i+1,typeLabel(expected)]);return nil;}
        if(i==0)first=actual;
    }
    return op[@"result"];
}
NSString *VRExpressionType(id value,NSDictionary *context,NSString **error) { NSUInteger count=0;return infer(value,context,1,&count,error); }
NSString *VRExpressionSummary(id value,NSDictionary *context) {
    if(nullActor(value))return @"액터 없음";
    if(scalarType(value))return [value isKindOfClass:NSString.class]?[NSString stringWithFormat:@"“%@”",value]:[value description];
    if(![value isKindOfClass:NSDictionary.class])return @"확인 필요";
    NSString *kind=value[@"kind"];
    if([kind isEqual:@"literal"])return VRExpressionSummary(value[@"value"],context);
    if([kind isEqual:@"variable"])return [NSString stringWithFormat:@"변수 %@",VRReferencedVariable(context[@"variables"],value[@"variable"])[@"name"] ?: value[@"variable"] ?: @"없음"];
    if([kind isEqual:@"event"]) {
        for(NSDictionary *f in VRExpressionEventChoices(context))if([f[@"value"] isEqual:value[@"field"]])return [@"이벤트 " stringByAppendingString:f[@"label"]];
        return [NSString stringWithFormat:@"확인 필요 · 이벤트 %@",value[@"field"] ?: @"없음"];
    }
    if([kind isEqual:@"parameter"])return [@"인자 " stringByAppendingString:VRBehaviorDescriptor(context[@"function"][@"parameters"],value[@"parameter"])[@"name"] ?: value[@"parameter"] ?: @"없음"];
    if([kind isEqual:@"actor"])return [@"액터 " stringByAppendingString:VRBehaviorDescriptor(context[@"scene"][@"objects"],value[@"actor"])[@"name"] ?: value[@"actor"] ?: @"없음"];
    if([kind isEqual:@"property"]) {
        NSDictionary *property=VRBehaviorDescriptor(properties(context),value[@"property"]);
        return [NSString stringWithFormat:@"%@ · %@",property[@"label"] ?: [@"확인 필요 · " stringByAppendingString:[value[@"property"] description] ?: @"속성"],VRExpressionSummary(value[@"target"],context)];
    }
    NSDictionary *op=VRBehaviorDescriptor(operators(context),value[@"op"]);
    return [NSString stringWithFormat:@"%@ · 입력 %lu개",op[@"label"] ?: @"확인 필요",(unsigned long)[value[@"args"] count]];
}
static BOOL typedValue(id value,NSString *expected,NSDictionary *context,NSString **error) {
    if([expected isEqual:@"string"] && [value isKindOfClass:NSString.class] && context[@"directTextMaxLength"]) {
        if([value lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4>[context[@"directTextMaxLength"] unsignedIntegerValue] || ![value stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length)return fail(error,@"직접 문구는 공백이 아닌 1~240자여야 합니다.");return YES;
    }
    NSString *actual=VRExpressionType(value,context,error);if(!actual)return NO;
    return accepts(expected,actual) || fail(error,[NSString stringWithFormat:@"%@ 결과가 필요하지만 현재 수식은 %@입니다.",typeLabel(expected),typeLabel(actual)]);
}
@implementation VRExpressionInput {
    id _value;NSString *_expected;NSArray *_options;NSDictionary *_context;BOOL _nodeMode,_wrapped;
    NSPopUpButton *_mode,*_choice,*_literalType;NSControl *_literalControl;
    NSStackView *_content;VRExpressionEditor *_editor;
}
- (instancetype)initWithValue:(id)value expectedType:(NSString *)type options:(NSArray *)options context:(NSDictionary *)context nodeMode:(BOOL)nodeMode {
    if((self=[super initWithFrame:NSZeroRect])) {
        self.orientation=NSUserInterfaceLayoutOrientationVertical;self.alignment=NSLayoutAttributeLeading;self.spacing=6;
        _value=VRBehaviorCopy(value ?: initial(type));_expected=type ?: @"scalar";_options=options;_context=context;_nodeMode=nodeMode;
        NSString *kind=displayKind(_value);
        NSMutableArray *modes=[NSMutableArray array];
        if(![type isEqual:@"actor"])[modes addObjectsFromArray:@[@{@"value":@"literal",@"label":@"직접 입력"},@{@"value":@"variable",@"label":@"변수·지역값"},@{@"value":@"operation",@"label":@"계산"}]];
        else [modes addObject:@{@"value":@"variable",@"label":@"변수·지역값"}];
        if([type isEqual:@"actor"] || [type isEqual:@"comparable"])[modes addObject:@{@"value":@"none",@"label":@"없음 (null)"}];
        if(![type isEqual:@"actor"] && properties(context).count)[modes addObject:@{@"value":@"property",@"label":@"액터 속성"}];
        if(!context[@"function"] && ![context[@"uiAction"] boolValue])[modes addObject:@{@"value":@"event",@"label":@"이벤트 값"}];
        if(context[@"function"])[modes addObject:@{@"value":@"parameter",@"label":@"함수 인자"}];
        if(([type isEqual:@"actor"] || [type isEqual:@"comparable"]) && ![context[@"projectFunction"] boolValue])[modes addObject:@{@"value":@"actor",@"label":@"액터 선택"}];
        if(![modes filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"value == %@",kind]].count)[modes addObject:@{@"value":kind ?: @"invalid",@"label":@"확인 필요 · 기존 값"}];
        if([context[@"literalOnly"] boolValue])modes=[NSMutableArray arrayWithObject:[type isEqual:@"actor"]?@{@"value":@"none",@"label":@"없음 (null)"}:@{@"value":@"literal",@"label":@"직접 입력"}];
        _mode=VRBehaviorChoices(modes,kind);
        _mode.identifier=@"expression-kind";_mode.target=self;_mode.action=@selector(changeMode:);[self addArrangedSubview:_mode];VRFullWidth(_mode,self);
        _content=VRStack(NSUserInterfaceLayoutOrientationVertical,6);[self addArrangedSubview:_content];VRFullWidth(_content,self);[self render];
    }return self;
}
- (void)render {
    for(NSView *view in _content.arrangedSubviews.copy)[view removeFromSuperview];_choice=nil;_literalControl=nil;_literalType=nil;
    NSString *kind=displayKind(_value);
    [_mode selectItemAtIndex:[_mode indexOfItemWithRepresentedObject:kind]];
    if([kind isEqual:@"none"]) {
        [_content addArrangedSubview:[NSTextField wrappingLabelWithString:@"액터를 참조하지 않는 값입니다. 대상이 꼭 필요한 행동에는 사용할 수 없습니다."]];
    } else if([kind isEqual:@"literal"]) {
        _wrapped=[_value isKindOfClass:NSDictionary.class];id value=_wrapped?_value[@"value"]:_value;
        NSString *type=scalarType(value) ?: _expected;
        if([_expected isEqual:@"scalar"] || [_expected isEqual:@"comparable"] || !accepts(_expected,type)) {
            _literalType=VRBehaviorChoices(@[@{@"value":@"number",@"label":@"숫자"},@{@"value":@"boolean",@"label":@"참/거짓"},@{@"value":@"string",@"label":@"문자열"}],type);
            _literalType.identifier=@"expression-literal-type";_literalType.target=self;_literalType.action=@selector(changeLiteralType:);[_content addArrangedSubview:_literalType];
        }
        if(_options && [type isEqual:@"string"]) {
            NSMutableArray *choices=[_options mutableCopy];if(value && ![choices containsObject:value])[choices addObject:value];_literalControl=VRBehaviorChoices(choices,value);
        } else if([type isEqual:@"boolean"]) {
            NSButton *check=[NSButton checkboxWithTitle:@"참" target:nil action:nil];check.state=[value boolValue]?NSControlStateValueOn:NSControlStateValueOff;_literalControl=check;
        } else _literalControl=[NSTextField textFieldWithString:[value description] ?: @""];
        _literalControl.identifier=@"expression-literal";[_literalControl setAccessibilityLabel:[@"직접 입력 · " stringByAppendingString:typeLabel(type)]];
        [_content addArrangedSubview:_literalControl];VRFullWidth(_literalControl,_content);
    } else if(_nodeMode && [kind isEqual:@"property"]) {
        NSMutableArray *choices=[NSMutableArray array];id selected=_value[@"property"];
        for(NSDictionary *property in properties(_context))if(accepts(_expected,property[@"type"])) {
            NSString *unit=[property[@"unit"] length]?[NSString stringWithFormat:@" · %@",property[@"unit"]]:@"";
            [choices addObject:@{@"value":property[@"id"],@"label":[NSString stringWithFormat:@"%@ · %@%@",property[@"label"],typeLabel(property[@"type"]),unit]}];
        }
        if(selected && ![choices filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"value == %@",selected]].count)
            [choices addObject:@{@"value":selected,@"label":[NSString stringWithFormat:@"확인 필요 · %@",selected]}];
        _choice=VRBehaviorChoices(choices,selected);_choice.identifier=@"expression-property";_choice.target=self;_choice.action=@selector(changeChoice:);
        [_content addArrangedSubview:_choice];VRFullWidth(_choice,_content);
        NSDictionary *property=VRBehaviorDescriptor(properties(_context),selected);
        if(property[@"description"])[_content addArrangedSubview:[NSTextField wrappingLabelWithString:property[@"description"]]];
        if([property[@"requires"] length]) {
            NSDictionary *requirement=VRBehaviorDescriptor(_context[@"catalog"][@"expressions"][@"actorRequirements"],property[@"requires"]);
            [_content addArrangedSubview:[NSTextField wrappingLabelWithString:[NSString stringWithFormat:@"필요한 기능: %@. 함수 인자는 인자 편집에서 이 기능을 요구하세요.",requirement[@"label"] ?: property[@"requires"]]]];
        }
        [_content addArrangedSubview:[NSTextField wrappingLabelWithString:@"트리의 ‘대상 액터’를 선택하세요. 속성은 플레이 중 평가 시점의 현재 값을 읽습니다. 속성을 바꿔도 대상은 유지합니다."]];
        if(!_value[@"target"])[_content addArrangedSubview:VRBehaviorButton(@"빠진 대상 액터 연결 추가",self,@selector(addPropertyTarget:))];
    } else if([kind isEqual:@"variable"] || [kind isEqual:@"event"] || [kind isEqual:@"parameter"] || [kind isEqual:@"actor"] || (_nodeMode && [kind isEqual:@"operation"])) {
        NSMutableArray *choices=[NSMutableArray array];id selected;
        if([kind isEqual:@"variable"]) {
            selected=_value[@"variable"];
            for(NSDictionary *v in _context[@"variables"])if(accepts(_expected,v[@"type"]))[choices addObject:@{@"value":VRVariableReference(v),@"label":[NSString stringWithFormat:@"%@ · %@ · %@",v[@"name"],VRVariableReference(v),typeLabel(v[@"type"])]}];
        } else if([kind isEqual:@"parameter"]) {
            selected=_value[@"parameter"];for(NSDictionary *p in _context[@"function"][@"parameters"])if(accepts(_expected,p[@"type"]))[choices addObject:@{@"value":p[@"id"],@"label":p[@"name"]}];
        } else if([kind isEqual:@"actor"]) {
            selected=_value[@"actor"];[choices addObjectsFromArray:VRBehaviorActorChoices(_context[@"scene"])];
        } else if([kind isEqual:@"event"]) {
            selected=_value[@"field"];for(NSDictionary *f in VRExpressionEventChoices(_context))if(accepts(_expected,f[@"type"]))[choices addObject:f];
        } else {
            selected=_value[@"op"];for(NSDictionary *op in operators(_context))if(operationResultAccepts(_expected,op))[choices addObject:@{@"value":op[@"id"],@"label":op[@"label"]}];
        }
        if(selected && ![choices filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSDictionary *o,NSDictionary *b){return [o[@"value"] isEqual:selected];}]].count)[choices addObject:@{@"value":selected,@"label":[NSString stringWithFormat:@"확인 필요 · %@",selected]}];
        _choice=VRBehaviorChoices(choices,selected);_choice.identifier=@"expression-reference";_choice.target=self;_choice.action=@selector(changeChoice:);
        [_content addArrangedSubview:_choice];VRFullWidth(_choice,_content);
        if(!choices.count)[_content addArrangedSubview:[NSTextField wrappingLabelWithString:@"현재 문맥과 자료형에 맞는 항목이 없습니다."]];
    } else {
        [_content addArrangedSubview:[NSTextField wrappingLabelWithString:VRExpressionSummary(_value,_context)]];
        if(!_nodeMode)[_content addArrangedSubview:VRBehaviorButton(@"수식 편집…",self,@selector(editExpression:))];
    }
    NSString *error;if(!typedValue(_value,_expected,_context,&error))[_content addArrangedSubview:[NSTextField wrappingLabelWithString:[@"확인 필요: " stringByAppendingString:error ?: @"값을 확인하세요."]]];
    if(_options && ![kind isEqual:@"literal"] && [_context[@"stateAssignment"] boolValue])[_content addArrangedSubview:[NSTextField wrappingLabelWithString:@"실행 결과가 허용 상태 목록에 있는지 플레이 중 다시 검사합니다."]];
}
- (void)changeLiteralType:(id)sender {
    if([_literalType.selectedItem.representedObject isEqual:scalarType(_wrapped?_value[@"value"]:_value)])return;
    _value=initial(_literalType.selectedItem.representedObject);[self render];if(self.changed)self.changed();
}
- (id)operation:(NSString *)identifier {
    NSDictionary *op=VRBehaviorDescriptor(operators(_context),identifier);NSMutableArray *args=[NSMutableArray array];
    NSArray *previous=[_value isKindOfClass:NSDictionary.class] && [_value[@"kind"] isEqual:@"operation"]?_value[@"args"]:nil;
    for(NSString *type in op[@"inputs"]) {
        // Changing the operator preserves existing inputs. Any newly incompatible
        // type remains visible and is rejected when applying the expression.
        id operand=args.count<previous.count?VRBehaviorCopy(previous[args.count]):initialOperationOperand(type,_context);
        if([identifier isEqual:@"get"] && args.count==0 && compositeType(_expected)) {
            for(NSDictionary *variable in _context[@"variables"]) {
                NSDictionary *element=collectionElementDescriptor(variable);
                if([element[@"kind"] isEqual:_expected]){operand=@{@"kind":@"variable",@"variable":VRVariableReference(variable)};break;}
            }
        }
        if([identifier isEqual:@"get"] && args.count==1 && !previous.count) {
            NSDictionary *schema=expressionCollectionSchema(args[0],_context),*root=schema[@"root"];
            NSString *sourceType=root[@"kind"];
            if([@[@"array",@"map"] containsObject:sourceType])operand=initial([sourceType isEqual:@"array"]?@"number":@"string");
        }
        if(([identifier isEqual:@"append"] && args.count==1 || [identifier isEqual:@"put"] && args.count==2) && !previous.count) {
            NSString *expectedKind=[identifier isEqual:@"append"]?@"array":@"map";
            NSDictionary *source=directCollectionSource(args[0],_context,expectedKind),*element=collectionElementDescriptor(source);
            NSString *elementKind=element[@"kind"];
            if([@[@"boolean",@"number",@"string"] containsObject:elementKind])operand=initial(elementKind);
            else if([elementKind isEqual:@"actor"])operand=NSNull.null;
            else if(compositeType(elementKind)) {
                NSDictionary *expectedSchema=@{@"version":@1,@"root":element};
                for(NSDictionary *candidate in _context[@"variables"])if([candidate[@"type"] isEqual:elementKind] && [candidate[@"typeSchema"] isEqual:expectedSchema]) {
                    operand=@{@"kind":@"variable",@"variable":VRVariableReference(candidate)};break;
                }
            }
        }
        if([identifier isEqual:@"contains"] && args.count==1 && !previous.count) {
            NSDictionary *source=directCollectionSource(operand,_context,@"array"),*element=collectionElementDescriptor(source);
            if([@[@"boolean",@"number",@"string"] containsObject:element[@"kind"]])operand=initial(element[@"kind"]);
        }
        [args addObject:operand];
    }
    return [@{@"kind":@"operation",@"op":identifier ?: @"add",@"args":args} mutableCopy];
}
- (void)changeMode:(id)sender {
    NSString *kind=_mode.selectedItem.representedObject;
    NSString *current=displayKind(_value);
    if([kind isEqual:current])return;
    if([kind isEqual:@"none"])_value=NSNull.null;
    else if([kind isEqual:@"literal"])_value=initial(_expected);
    else if([kind isEqual:@"variable"])_value=@{@"kind":kind,@"variable":@""};
    else if([kind isEqual:@"parameter"])_value=@{@"kind":kind,@"parameter":@""};
    else if([kind isEqual:@"actor"])_value=@{@"kind":kind,@"actor":@""};
    else if([kind isEqual:@"event"])_value=@{@"kind":kind,@"field":@""};
    else if([kind isEqual:@"property"]) {
        NSString *identifier=@"";for(NSDictionary *property in properties(_context))if(accepts(_expected,property[@"type"])){identifier=property[@"id"];break;}
        id target=[_context[@"projectFunction"] boolValue]?@{@"kind":@"parameter",@"parameter":@""}:initial(@"actor");
        _value=@{@"kind":kind,@"property":identifier,@"target":target};
    }
    else {NSString *identifier;for(NSDictionary *op in operators(_context))if(operationResultAccepts(_expected,op)){identifier=op[@"id"];break;}_value=[self operation:identifier];}
    [self render];if(self.changed)self.changed();
}
- (void)changeChoice:(id)sender {
    NSString *kind=_value[@"kind"];id selected=_choice.selectedItem.representedObject;
    if([kind isEqual:@"property"]) {
        NSMutableDictionary *next=VRBehaviorCopy(_value);if(selected)next[@"property"]=selected;_value=next;
    }
    else if([kind isEqual:@"operation"] && ![selected isEqual:_value[@"op"]])_value=[self operation:selected];
    else if(selected && ![kind isEqual:@"operation"])_value=@{@"kind":kind,([kind isEqual:@"variable"]?@"variable":[kind isEqual:@"parameter"]?@"parameter":[kind isEqual:@"actor"]?@"actor":@"field"):selected};
    if(self.changed)self.changed();
}
- (void)addPropertyTarget:(id)sender {
    NSMutableDictionary *next=VRBehaviorCopy(_value);
    next[@"target"]=[_context[@"projectFunction"] boolValue]?@{@"kind":@"parameter",@"parameter":@""}:initial(@"actor");
    _value=next;[self render];if(self.changed)self.changed();
}
- (id)draftValueWithError:(NSString **)error {
    NSString *kind=displayKind(_value);
    if(![kind isEqual:@"literal"])return VRBehaviorCopy(_value);
    id value;
    if([_literalControl isKindOfClass:NSPopUpButton.class])value=[(NSPopUpButton *)_literalControl selectedItem].representedObject;
    else if([_literalControl isKindOfClass:NSButton.class])value=[(NSButton *)_literalControl state]==NSControlStateValueOn?@YES:@NO;
    else {
        NSString *type=scalarType(_wrapped?_value[@"value"]:_value) ?: _expected;NSString *text=_literalControl.stringValue;
        if([type isEqual:@"number"]) {
            NSScanner *scanner=[NSScanner scannerWithString:text];scanner.locale=[NSLocale localeWithLocaleIdentifier:@"en_US_POSIX"];double n;
            if(![scanner scanDouble:&n] || !scanner.isAtEnd || !isfinite(n) || fabs(n)>1e6){fail(error,@"−1000000~1000000의 숫자를 입력하세요.");return nil;}value=@(n);
        } else value=text;
    }
    return _wrapped?@{@"kind":@"literal",@"value":value ?: @""}:value;
}
- (id)valueWithError:(NSString **)error {id value=[self draftValueWithError:error];return value && typedValue(value,_expected,_context,error)?value:nil;}
- (void)editExpression:(id)sender {
    _editor=[[VRExpressionEditor alloc] initWithValue:_value expectedType:_expected context:_context];
    __weak VRExpressionInput *weak=self;
    _editor.submit=^NSString *(NSDictionary *value){VRExpressionInput *self=weak;if(!self)return @"편집기가 닫혔습니다.";self->_value=VRBehaviorCopy(value[@"value"]);[self render];[self->_editor finish];if(self.changed)self.changed();return nil;};
    [self.window beginSheet:_editor.window completionHandler:nil];
}
@end

@interface VRExpressionNode:NSObject
@property NSArray *path;
@property NSString *edgeLabel;
@property NSString *expected;
@property id value;
@property NSArray *children;
@end
@implementation VRExpressionNode
@end

@implementation VRExpressionEditor {
    id _root;NSDictionary *_context;NSString *_expected;NSOutlineView *_tree;VRExpressionNode *_treeRoot,*_selected;
    NSStackView *_properties;VRExpressionInput *_input;BOOL _refreshing;
}
- (instancetype)initWithValue:(id)value expectedType:(NSString *)type context:(NSDictionary *)context {
    if((self=[super initWithTitle:@"값과 계산 편집" size:NSMakeSize(780,530)])) {
        _root=VRBehaviorCopy(value);_expected=type;_context=context;
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:@"왼쪽에서 계산이나 입력을 선택하고 오른쪽 속성을 편집하세요. 결과 자료형을 맞춰야 하며 깊이는 8, 값과 계산은 합계 64개까지입니다. 취소하면 이 수식의 변경을 버립니다."]];
        NSStackView *row=VRStack(NSUserInterfaceLayoutOrientationHorizontal,14);[self.body addArrangedSubview:row];VRFullWidth(row,self.body);
        _tree=[[NSOutlineView alloc] initWithFrame:NSMakeRect(0,0,320,350)];NSTableColumn *column=[[NSTableColumn alloc] initWithIdentifier:@"expression-tree"];
        column.width=320;[_tree addTableColumn:column];_tree.outlineTableColumn=column;_tree.headerView=nil;_tree.rowHeight=24;_tree.delegate=(id)self;_tree.dataSource=(id)self;_tree.identifier=@"expression-tree";
        NSScrollView *scroll=[NSScrollView new];scroll.documentView=_tree;scroll.hasVerticalScroller=YES;scroll.hasHorizontalScroller=YES;[row addArrangedSubview:scroll];[scroll.widthAnchor constraintEqualToConstant:330].active=YES;[scroll.heightAnchor constraintEqualToConstant:350].active=YES;
        _properties=VRStack(NSUserInterfaceLayoutOrientationVertical,8);NSScrollView *propertyScroll=VRBehaviorScroll(_properties);[row addArrangedSubview:propertyScroll];[propertyScroll.widthAnchor constraintGreaterThanOrEqualToConstant:360].active=YES;[propertyScroll.heightAnchor constraintEqualToConstant:350].active=YES;
        [self reloadPath:@[]];
    }return self;
}
- (VRExpressionNode *)node:(id)value path:(NSArray *)path expected:(NSString *)expected {
    VRExpressionNode *node=[VRExpressionNode new];node.path=path;node.expected=expected;node.value=value;NSMutableArray *children=[NSMutableArray array];
    if([value isKindOfClass:NSDictionary.class] && [value[@"kind"] isEqual:@"operation"] && [value[@"args"] isKindOfClass:NSArray.class]) {
        NSArray *inputs=VRBehaviorDescriptor(operators(_context),value[@"op"])[@"inputs"];
        for(NSUInteger i=0;i<[value[@"args"] count];i++) {
            NSString *type=i<inputs.count?inputs[i]:@"scalar";
            if(i==0 && [@[@"eq",@"ne"] containsObject:value[@"op"]])type=@"comparable";
            if([type isEqual:@"same"])type=VRExpressionType(value[@"args"][0],_context,nil) ?: @"scalar";
            [children addObject:[self node:value[@"args"][i] path:[path arrayByAddingObjectsFromArray:@[@"args",@(i)]] expected:type]];
        }
    } else if([value isKindOfClass:NSDictionary.class] && [value[@"kind"] isEqual:@"property"] && value[@"target"]) {
        [children addObject:[self node:value[@"target"] path:[path arrayByAddingObject:@"target"] expected:@"actor"]];
    }
    if([path.lastObject isEqual:@"target"])node.edgeLabel=@"대상 액터 · ";
    else if([path.lastObject isKindOfClass:NSNumber.class])node.edgeLabel=[NSString stringWithFormat:@"입력 %lu · ",(unsigned long)[path.lastObject unsignedIntegerValue]+1];
    else node.edgeLabel=@"결과 · ";
    node.children=children;return node;
}
- (void)reloadPath:(NSArray *)path {
    _refreshing=YES;_treeRoot=[self node:_root path:@[] expected:_expected];[_tree reloadData];[_tree expandItem:nil expandChildren:YES];NSInteger selected=0;
    for(NSInteger row=0;row<_tree.numberOfRows;row++)if([[(VRExpressionNode *)[_tree itemAtRow:row] path] isEqual:path]){selected=row;break;}
    [_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:selected] byExtendingSelection:NO];_refreshing=NO;[self showNode];
}
- (void)replace:(id)value path:(NSArray *)path {
    if(!path.count){_root=VRBehaviorCopy(value);return;}id parent=_root;
    for(NSUInteger i=0;i+1<path.count;i++)parent=[path[i] isKindOfClass:NSNumber.class]?parent[[path[i] unsignedIntegerValue]]:parent[path[i]];
    if([path.lastObject isKindOfClass:NSNumber.class])parent[[path.lastObject unsignedIntegerValue]]=VRBehaviorCopy(value);
    else parent[path.lastObject]=VRBehaviorCopy(value);
}
- (BOOL)commitNode {
    if(!_input || !_selected)return YES;NSString *error;id value=[_input draftValueWithError:&error];
    if(!value){[self showError:error];return NO;}[self replace:value path:_selected.path];_selected.value=VRBehaviorCopy(value);[_tree reloadItem:_selected];return YES;
}
- (void)showNode {
    [_input removeFromSuperview];_selected=[_tree itemAtRow:_tree.selectedRow];if(!_selected)return;
    _input=[[VRExpressionInput alloc] initWithValue:_selected.value expectedType:_selected.expected options:nil context:_context nodeMode:YES];
    [_properties addArrangedSubview:_input];VRFullWidth(_input,_properties);
    __weak VRExpressionEditor *weak=self;_input.changed=^{VRExpressionEditor *self=weak;if(!self)return;NSArray *path=self->_selected.path;if([self commitNode])[self reloadPath:path];};
}
- (NSInteger)outlineView:(NSOutlineView *)view numberOfChildrenOfItem:(id)item {return item?[(VRExpressionNode *)item children].count:1;}
- (id)outlineView:(NSOutlineView *)view child:(NSInteger)index ofItem:(id)item{return item?[(VRExpressionNode *)item children][index]:_treeRoot;}
- (BOOL)outlineView:(NSOutlineView *)view isItemExpandable:(id)item{return [(VRExpressionNode *)item children].count>0;}
- (id)outlineView:(NSOutlineView *)view objectValueForTableColumn:(NSTableColumn *)column byItem:(VRExpressionNode *)item{return [NSString stringWithFormat:@"%@%@",item.edgeLabel,VRExpressionSummary(item.value,_context)];}
- (BOOL)outlineView:(NSOutlineView *)view shouldSelectItem:(id)item{return YES;}
- (void)outlineViewSelectionDidChange:(NSNotification *)note {
    if(_refreshing)return;
    if(![self commitNode]) {
        NSInteger row=[_tree rowForItem:_selected];_refreshing=YES;
        if(row>=0)[_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];
        _refreshing=NO;return;
    }
    [self showNode];
}
- (NSDictionary *)draftWithError:(NSString **)error {if(![self commitNode]){if(error)*error=@"선택한 입력을 확인하세요.";return nil;}return typedValue(_root,_expected,_context,error)?@{@"value":VRBehaviorCopy(_root)}:nil;}
@end
