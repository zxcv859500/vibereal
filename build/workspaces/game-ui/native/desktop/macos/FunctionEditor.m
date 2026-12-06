#import "FunctionEditor.h"
#import "ActorRequirements.h"
#import "WorkspaceChrome.h"
#import "BehaviorValidation.h"
static NSDictionary *field(NSString *key,NSString *label,NSString *type){return @{@"key":key,@"label":label,@"type":type};}
static NSDictionary *choice(NSString *key,NSString *label,NSArray *options){return @{@"key":key,@"label":label,@"type":@"enum",@"options":options ?: @[]};}
static BOOL compositeType(NSString *type){return [@[@"array",@"map",@"record"] containsObject:type];}
static id compositeDefaultValue(NSDictionary *type){NSString *kind=type[@"kind"];if([kind isEqual:@"boolean"])return @NO;if([kind isEqual:@"number"])return @0;if([kind isEqual:@"string"])return @"";if([kind isEqual:@"array"])return @[];if([kind isEqual:@"map"])return @{};if([kind isEqual:@"record"]){NSMutableDictionary *value=[NSMutableDictionary dictionary];for(NSDictionary *field in type[@"fields"])value[field[@"name"]]=compositeDefaultValue(field[@"type"]);return value;}return NSNull.null;}
static NSDictionary *defaultCompositeSchema(NSString *type){NSDictionary *root=[type isEqual:@"array"]?@{@"kind":type,@"items":@{@"kind":@"number"}}:[type isEqual:@"map"]?@{@"kind":type,@"values":@{@"kind":@"number"}}:@{@"kind":@"record",@"fields":@[@{@"name":@"value",@"type":@{@"kind":@"number"}}]};return @{@"version":@1,@"root":root};}
static NSString *jsonText(id value){NSData *data=value?[NSJSONSerialization dataWithJSONObject:value options:NSJSONWritingPrettyPrinted error:nil]:nil;return data?[[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding]:@"";}
static id parseJSONText(NSString *text){NSData *data=[text dataUsingEncoding:NSUTF8StringEncoding];return data?[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:nil]:nil;}
@interface VRFunctionMember:VRBehaviorWindow
- (instancetype)initWithValue:(NSDictionary *)value parameter:(BOOL)parameter catalog:(NSDictionary *)catalog;
@end
@implementation VRFunctionMember {
    NSMutableDictionary *_value;NSDictionary *_catalog;BOOL _parameter,_requiresChanged;VRBehaviorForm *_form;VRExpressionInput *_initial;NSMutableArray<NSButton *> *_requirements;
}
- (instancetype)initWithValue:(NSDictionary *)value parameter:(BOOL)parameter catalog:(NSDictionary *)catalog {
    if((self=[super initWithTitle:parameter?@"함수 인자":@"지역 변수" size:NSMakeSize(620,parameter?720:440)])) {_value=VRBehaviorCopy(value);_parameter=parameter;_catalog=catalog;[self rebuild];}return self;
}
- (void)rebuild {
    for(NSView *v in self.body.arrangedSubviews.copy)[v removeFromSuperview];_initial=nil;_requirements=[NSMutableArray array];_requiresChanged=NO;
    [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:_parameter?@"인자는 호출 시 복사한 읽기 전용 값입니다. 액터 속성을 읽으려면 필요한 기능을 요구하세요. 액터는 ID를 전달하므로 함수 안의 조회도 실행 시 현재 값을 읽습니다.":@"지역 변수는 호출마다 초기화됩니다. 외부에 저장하려면 일반 변수에 명시적으로 복사하세요."]];
    NSMutableArray *fields=[@[field(@"name",@"이름",@"string"),choice(@"type",@"자료형",_parameter?_catalog[@"parameterTypes"]:_catalog[@"variableTypes"])] mutableCopy];
    NSMutableDictionary *formValues=VRBehaviorCopy(_value);NSString *type=_value[@"type"];
    if(compositeType(type)){
        NSDictionary *schema=[_value[@"typeSchema"] isKindOfClass:NSDictionary.class]?_value[@"typeSchema"]:defaultCompositeSchema(type);
        NSMutableDictionary *schemaField=[field(@"typeSchemaText",@"typeSchema (JSON · nested/record)",@"lines") mutableCopy];schemaField[@"maxLength"]=@(16*1024);[fields addObject:schemaField];formValues[@"typeSchemaText"]=jsonText(schema);
        if(!_parameter){NSMutableDictionary *initialField=[field(@"initialJSON",@"초기값(JSON)",@"lines") mutableCopy];initialField[@"maxLength"]=@(256*1024);[fields addObject:initialField];formValues[@"initialJSON"]=jsonText(_value[@"initial"] ?: compositeDefaultValue(schema[@"root"]));}
    }
    if(_parameter && ([_value[@"type"] isEqual:@"actor"] || _value[@"requiresCollision"]))[fields addObject:field(@"requiresCollision",@"충돌체 필요",@"boolean")];
    _form=[[VRBehaviorForm alloc] initWithFields:fields values:formValues scene:nil levels:nil variables:nil];__weak VRFunctionMember *weak=self;_form.changed=^(NSString *key){if([key isEqual:@"type"])[weak changedType];};[self.body addArrangedSubview:_form];VRFullWidth(_form,self.body);
    if(!_parameter&&!compositeType(type)){_initial=[[VRExpressionInput alloc] initWithValue:_value[@"initial"] expectedType:type options:nil context:@{@"catalog":_catalog,@"literalOnly":@YES} nodeMode:NO];[self.body addArrangedSubview:VRLabel(@"초기값 · 직접 입력",12,NSFontWeightMedium)];[self.body addArrangedSubview:_initial];VRFullWidth(_initial,self.body);}
    if(_parameter && [_value[@"type"] isEqual:@"actor"]) {
        [self.body addArrangedSubview:VRLabel(@"필요한 기능 · 기본값은 요구 없음",12,NSFontWeightMedium)];
        id previous=_value[@"requires"];
        for(NSDictionary *requirement in _catalog[@"expressions"][@"actorRequirements"]) {
            NSButton *check=[NSButton checkboxWithTitle:requirement[@"label"] target:self action:@selector(requirementsChanged:)];
            check.identifier=[@"actor-requires:" stringByAppendingString:requirement[@"id"]];check.toolTip=requirement[@"description"];
            check.state=[previous isKindOfClass:NSArray.class] && [previous containsObject:requirement[@"id"]]?NSControlStateValueOn:NSControlStateValueOff;
            [_requirements addObject:check];[self.body addArrangedSubview:check];
        }
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:@"충돌체·플레이어 조작은 물리 본체도 보장합니다. 물리 본체만 요구하면 기존 충돌 전환 조건을 대신하지 않습니다. 조건 분기의 has 조회는 필요한 기능을 자동 보장하지 않습니다. 변환 보간 가능은 다른 기능을 보장하지 않으며 조작·동적 강체·자동 움직임 대상에는 사용할 수 없습니다."]];
        NSString *issue=VRActorRequirementsError(previous);if(issue)[self.body addArrangedSubview:[NSTextField wrappingLabelWithString:[@"확인 필요: " stringByAppendingString:issue]]];
    }
    if(_value[@"requires"])[self.body addArrangedSubview:VRBehaviorButton(@"기존 필요 기능 명시적으로 해제",self,@selector(removeRequirements:))];
    if(_value[@"requiresCollision"] && ![_value[@"type"] isEqual:@"actor"])[self.body addArrangedSubview:VRBehaviorButton(@"액터 전용 충돌 조건 제거",self,@selector(removeCollision:))];
}
- (NSDictionary *)capture:(NSString **)error {
    NSDictionary *fields=[_form valuesWithError:error];if(!fields)return nil;NSMutableDictionary *out=VRBehaviorCopy(_value);[out addEntriesFromDictionary:fields];
    // Showing the optional checkbox must not add a false field to an untouched
    // parameter, including when changing from actor to a scalar type.
    if(!_value[@"requiresCollision"] && ![fields[@"requiresCollision"] boolValue])[out removeObjectForKey:@"requiresCollision"];
    NSString *type=out[@"type"];
    if(compositeType(type)){
        BOOL changedType=![_value[@"type"] isEqual:type];id schema=fields[@"typeSchemaText"]?parseJSONText(fields[@"typeSchemaText"]):(changedType?defaultCompositeSchema(type):nil);if(![schema isKindOfClass:NSDictionary.class]){if(error)*error=@"함수 typeSchema JSON을 확인하세요.";return nil;}out[@"typeSchema"]=schema;
        if(!_parameter){id initial=fields[@"initialJSON"]?parseJSONText(fields[@"initialJSON"]):(changedType?compositeDefaultValue(schema[@"root"]):nil);if(!initial){if(error)*error=@"지역 변수 초기값 JSON을 확인하세요.";return nil;}out[@"initial"]=initial;}
    }else{[out removeObjectForKey:@"typeSchema"];if(_initial){id v=[_initial draftValueWithError:error];if(!v)return nil;out[@"initial"]=v;}}
    [out removeObjectForKey:@"typeSchemaText"];[out removeObjectForKey:@"initialJSON"];
    if(_requiresChanged) {
        NSMutableArray *requirements=[NSMutableArray array];for(NSButton *check in _requirements)if(check.state==NSControlStateValueOn)[requirements addObject:[check.identifier substringFromIndex:@"actor-requires:".length]];
        if(requirements.count)out[@"requires"]=requirements;else[out removeObjectForKey:@"requires"];
    }
    return out;
}
- (void)requirementsChanged:(id)sender {_requiresChanged=YES;}
- (void)removeRequirements:(id)sender {NSString *error;NSDictionary *out=[self capture:&error];if(!out){[self showError:error];return;}_value=VRBehaviorCopy(out);[_value removeObjectForKey:@"requires"];[self rebuild];}
- (void)changedType {NSString *error;NSDictionary *out=[self capture:&error];if(!out){[self showError:error];return;}NSString *previous=_value[@"type"];_value=VRBehaviorCopy(out);if(![previous isEqual:_value[@"type"]]){NSString *next=_value[@"type"];if(compositeType(next)){_value[@"typeSchema"]=defaultCompositeSchema(next);if(!_parameter)_value[@"initial"]=compositeDefaultValue(_value[@"typeSchema"][@"root"]);}else{[_value removeObjectForKey:@"typeSchema"];if(!_parameter)_value[@"initial"]=[next isEqual:@"actor"]?NSNull.null:[next isEqual:@"number"]?@0:[next isEqual:@"boolean"]?@NO:@""];}}[self rebuild];}
- (void)removeCollision:(id)sender {NSString *error;NSDictionary *out=[self capture:&error];if(!out){[self showError:error];return;}_value=VRBehaviorCopy(out);[_value removeObjectForKey:@"requiresCollision"];[self rebuild];}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *out=[self capture:error];if(!out)return nil;
    if(![out[@"name"] stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length || [out[@"name"] lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4>80){if(error)*error=@"이름은 공백이 아닌 1~80자여야 합니다.";return nil;}
    if(out[@"requires"]) {
        if(!_parameter || ![out[@"type"] isEqual:@"actor"]){if(error)*error=@"액터가 아닌 인자의 필요 기능을 명시적으로 해제하세요.";return nil;}
        NSString *issue=VRActorRequirementsError(out[@"requires"]);if(issue){if(error)*error=issue;return nil;}
    }
    if(out[@"requiresCollision"] && ![out[@"type"] isEqual:@"actor"]){if(error)*error=@"액터가 아닌 인자의 충돌 조건을 명시적으로 제거하세요.";return nil;}
    if(!_parameter){if(compositeType(out[@"type"])){NSString *issue=VRBehaviorCompositeVariableError(out);if(issue){if(error)*error=issue;return nil;}}else{NSString *actual=VRExpressionType(out[@"initial"],@{@"catalog":_catalog},error);if(!actual)return nil;if([out[@"initial"] isKindOfClass:NSDictionary.class] || ![actual isEqual:out[@"type"]]){if(error)*error=@"초기값은 지역 변수 자료형과 같은 직접 입력 상수여야 합니다.";return nil;}}}
    return out;
}
@end

@implementation VRFunctionEditor {
    NSMutableDictionary *_function;NSDictionary *_logic,*_scene,*_catalog;NSArray *_levels,*_projectFunctions;BOOL _projectScope;VRBehaviorForm *_identity;
    NSSegmentedControl *_tabs;NSPopUpButton *_members;VRActionTree *_actions;VRFunctionMember *_child;
}
- (void)rebuildIdentity {
    if(_identity)[_identity removeFromSuperview];
    NSString *type=_function[@"returnType"] ?: @"void";
    NSMutableArray *fields=[NSMutableArray arrayWithObjects:@{@"key":@"name",@"label":@"함수 이름",@"type":@"string",@"maxLength":@80},choice(@"returnType",@"반환 자료형",_catalog[@"returnTypes"]),nil];
    NSMutableDictionary *values=VRBehaviorCopy(_function);
    if(compositeType(type)){
        NSDictionary *schema=[_function[@"returnSchema"] isKindOfClass:NSDictionary.class]?_function[@"returnSchema"]:defaultCompositeSchema(type);
        NSMutableDictionary *schemaField=[field(@"returnSchemaText",@"반환 typeSchema (JSON)",@"lines") mutableCopy];schemaField[@"maxLength"]=@(16*1024);[fields addObject:schemaField];values[@"returnSchemaText"]=jsonText(schema);
    }
    _identity=[[VRBehaviorForm alloc] initWithFields:fields values:values scene:_scene levels:_levels variables:_logic[@"variables"]];
    __weak VRFunctionEditor *weak=self;_identity.changed=^(NSString *key){if([key isEqual:@"returnType"])[weak changedReturnType];};
    NSUInteger index=[self.body.arrangedSubviews indexOfObjectIdenticalTo:_tabs];if(index==NSNotFound)index=1;[self.body insertArrangedSubview:_identity atIndex:index];VRFullWidth(_identity,self.body);
}
- (void)changedReturnType {
    NSString *error;NSDictionary *identity=[_identity valuesWithError:&error];if(!identity){[self showError:error];return;}
    NSString *previous=_function[@"returnType"],*next=identity[@"returnType"] ?: @"void";
    _function[@"name"]=identity[@"name"] ?: _function[@"name"];
    if(![previous isEqual:next]){_function[@"returnType"]=next;if(compositeType(next))_function[@"returnSchema"]=defaultCompositeSchema(next);else[_function removeObjectForKey:@"returnSchema"];}
    [self rebuildIdentity];
}
- (instancetype)initWithFunction:(NSDictionary *)function logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog {
    return [self initWithFunction:function logic:logic scene:scene levels:levels catalog:catalog projectFunctions:@[] projectScope:NO];
}
- (instancetype)initWithFunction:(NSDictionary *)function logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions projectScope:(BOOL)projectScope {
    if((self=[super initWithTitle:projectScope?@"프로젝트 공용 함수":@"현재 레벨 함수" size:NSMakeSize(780,820)])) {
        _projectFunctions=projectFunctions ?: @[];_projectScope=projectScope;
        _function=VRBehaviorCopy(function);_logic=logic;_scene=scene;_catalog=catalog;_levels=levels;
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:projectScope?@"공용 본문 수정은 모든 사용 레벨에 반영됩니다. 인자·지역값·공용 호출과 인자로 받은 액터의 속성을 사용합니다. 고정 액터·이벤트·일반 변수는 호출자가 인자로 전달하세요. 신호·포탈은 호출자가 수행합니다. 인자·지역값과 호출 깊이는 8입니다. 대기·보간은 호출자까지 기다리며 작업 시작은 독립 실행입니다. 승리·실패와 레벨 이탈은 대기/작업을 모두 취소합니다.":@"함수는 이 레벨에서 재사용합니다. 액터 속성은 실행 시 현재 값을 읽고 필요한 기능은 액터 인자에서 요구합니다. 인자·지역 변수는 각각 8개, 호출 깊이는 8입니다. 이벤트 값은 호출자가 인자로 전달하세요. 대기·보간은 호출자까지 기다리며 결과 있는 함수도 사용할 수 있습니다. 작업 시작은 결과 없는 함수를 독립 실행합니다. 행동 3 이상의 포탈·승패는 틱 전체와 대기/작업을 끝냅니다."]];
        _tabs=[NSSegmentedControl segmentedControlWithLabels:@[@"인자",@"지역 변수"] trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(refresh:)];_tabs.selectedSegment=0;[self.body addArrangedSubview:_tabs];
        [self rebuildIdentity];
        _members=[NSPopUpButton new];_members.identifier=@"function-members";[self.body addArrangedSubview:_members];VRFullWidth(_members,self.body);
        NSStackView *buttons=VRStack(NSUserInterfaceLayoutOrientationHorizontal,6);NSArray *names=@[@"추가",@"편집",@"삭제",@"위로",@"아래로"],*selectors=@[@"add:",@"edit:",@"remove:",@"up:",@"down:"];for(NSUInteger i=0;i<names.count;i++)[buttons addArrangedSubview:VRBehaviorButton(names[i],self,NSSelectorFromString(selectors[i]))];[self.body addArrangedSubview:buttons];
        _actions=[[VRActionTree alloc] initWithActions:function[@"actions"] levels:levels];__weak VRFunctionEditor *weak=self;
        _actions.contextProvider=^NSDictionary *(NSString **error){return [weak context:error];};_actions.reportError=^(NSString *error){[weak showError:error];};[self.body addArrangedSubview:_actions];VRFullWidth(_actions,self.body);[self refresh:nil];
    }return self;
}
- (NSString *)key{return _tabs.selectedSegment==0?@"parameters":@"locals";}
- (NSDictionary *)context:(NSString **)error {
    NSDictionary *identity=[_identity valuesWithError:error];if(!identity)return nil;[_function addEntriesFromDictionary:identity];
    NSString *returnType=_function[@"returnType"];
    if(compositeType(returnType)){id schema=parseJSONText(identity[@"returnSchemaText"]);if(![schema isKindOfClass:NSDictionary.class]){if(error)*error=@"반환 typeSchema JSON을 확인하세요.";return nil;}_function[@"returnSchema"]=schema;}else[_function removeObjectForKey:@"returnSchema"];
    [_function removeObjectForKey:@"returnSchemaText"];
    NSMutableDictionary *logic=VRBehaviorCopy(_logic);NSMutableArray *functions=[NSMutableArray array];BOOL found=NO;
    for(NSDictionary *f in (_projectScope?_projectFunctions:logic[@"functions"])) {if([f[@"id"] isEqual:_function[@"id"]]){[functions addObject:_function];found=YES;}else[functions addObject:f];}if(!found)[functions addObject:_function];if(!_projectScope)logic[@"functions"]=functions;
    return VRBehaviorProjectContext(logic,_scene,_catalog,_function,nil,_projectScope?functions:_projectFunctions,_projectScope);
}
- (void)refresh:(id)sender {[_actions reloadContext];NSInteger selected=_members.indexOfSelectedItem;[_members removeAllItems];for(NSDictionary *v in _function[self.key])[_members addItemWithTitle:[NSString stringWithFormat:@"%@ · %@%@",v[@"name"],v[@"id"],[v[@"requiresCollision"] boolValue]?@" · 충돌체 필요":@""]];if(_members.numberOfItems)[_members selectItemAtIndex:MIN(MAX(selected,0),_members.numberOfItems-1)];}
- (void)open:(BOOL)add {
    NSMutableArray *rows=_function[self.key];NSInteger index=add?rows.count:_members.indexOfSelectedItem;if(index<0 || (!add && index>=rows.count))return;if(add && rows.count>=8){[self showError:@"인자와 지역 변수는 각각 최대 8개입니다."];return;}
    BOOL parameter=_tabs.selectedSegment==0;NSMutableDictionary *value=add?[@{@"id":VRBehaviorID(parameter?@"arg_":@"local_"),@"name":parameter?@"새 인자":@"새 지역 변수",@"type":@"number"} mutableCopy]:VRBehaviorCopy(rows[index]);if(add&&!parameter)value[@"initial"]=@0;
    _child=[[VRFunctionMember alloc] initWithValue:value parameter:parameter catalog:_catalog];__weak VRFunctionEditor *weak=self;
    _child.submit=^NSString *(NSDictionary *v){VRFunctionEditor *self=weak;if(!self)return @"편집기가 닫혔습니다.";if(add)[rows addObject:VRBehaviorCopy(v)];else rows[index]=VRBehaviorCopy(v);[self refresh:nil];[self->_members selectItemAtIndex:index];[self->_child finish];[self showError:@"서명을 수정했습니다. 기존 행동·호출 연결은 보존되며 적용할 때 다시 검사합니다."];return nil;};[self.window beginSheet:_child.window completionHandler:nil];
}
- (void)add:(id)sender{[self open:YES];}- (void)edit:(id)sender{[self open:NO];}
- (void)remove:(id)sender{NSMutableArray *rows=_function[self.key];NSInteger index=_members.indexOfSelectedItem;if(index>=0&&index<rows.count)[rows removeObjectAtIndex:index];[self refresh:nil];}
- (void)move:(NSInteger)delta{NSMutableArray *rows=_function[self.key];NSInteger from=_members.indexOfSelectedItem,to=from+delta;if(from<0||to<0||to>=rows.count)return;[rows exchangeObjectAtIndex:from withObjectAtIndex:to];[self refresh:nil];[_members selectItemAtIndex:to];}
- (void)up:(id)sender{[self move:-1];}- (void)down:(id)sender{[self move:1];}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *context=[self context:error];if(!context)return nil;_function[@"actions"]=_actions.actions;
    NSString *issue=VRBehaviorFunctionError(_function,context);if(issue){if(error)*error=issue;return nil;}return VRBehaviorCopy(_function);
}
@end
