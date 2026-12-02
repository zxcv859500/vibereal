#import "SpawnForm.h"
#import "WorkspaceChrome.h"

static NSArray *groups(void) { return @[@"actors",@"variables",@"signals",@"portals"]; }
static NSString *groupLabel(NSString *key) { return (@{@"actors":@"액터",@"variables":@"변수",@"signals":@"신호",@"portals":@"포탈"})[key]; }
static NSDictionary *emptyBindings(void) { return @{@"actors":@{},@"variables":@{},@"signals":@{},@"portals":@{}}; }
static NSPopUpButton *preserved(NSArray *options,id selected) {
    NSMutableArray *all=[options mutableCopy];BOOL found=NO;for(NSDictionary *o in all)if([o[@"value"] isEqual:selected])found=YES;
    if(selected && !found)[all addObject:@{@"value":selected,@"label":[NSString stringWithFormat:@"확인 필요 · %@",selected]}];
    return VRBehaviorChoices(all,selected);
}

@implementation VRSpawnForm {
    NSMutableDictionary *_value;NSDictionary *_context;NSArray *_levels;
    NSPopUpButton *_prefab,*_result;NSMutableArray *_rows;
    NSMutableDictionary *_switches,*_inputs;VRBehaviorForm *_transform;
    NSString *_skipBinding,*_skipGroup;BOOL _skipTransform;
}
- (instancetype)initWithAction:(NSDictionary *)action context:(NSDictionary *)context levels:(NSArray *)levels {
    if((self=[super initWithFrame:NSZeroRect])) {
        self.orientation=NSUserInterfaceLayoutOrientationVertical;self.alignment=NSLayoutAttributeLeading;self.spacing=9;
        _value=VRBehaviorCopy(action);_context=context;_levels=levels ?: @[];[self render];
    }return self;
}
- (void)note:(NSString *)text {NSTextField *label=[NSTextField wrappingLabelWithString:text];[self addArrangedSubview:label];VRFullWidth(label,self);}
- (void)addControl:(NSView *)control { [self addArrangedSubview:control];VRFullWidth(control,self); }
- (void)render {
    for(NSView *v in self.arrangedSubviews.copy)[v removeFromSuperview];_rows=[NSMutableArray array];_inputs=[NSMutableDictionary dictionary];_switches=[NSMutableDictionary dictionary];_transform=nil;
    [self note:@"프로젝트 프리팹을 플레이 중 생성합니다. 원본 루트의 기본 변환(위치·회전 0, 크기 1)을 사용하며 배치된 인스턴스의 위치는 복사하지 않습니다. 생성 결과는 액터 변수에 저장할 수 있습니다."];
    if([_context[@"projectFunction"] boolValue])[self note:@"공용 함수는 액터 입력만 있는 프리팹을 생성할 수 있습니다. 액터 입력·부모는 이 함수의 인자·지역 변수·없음(null)으로 연결하세요."];
    NSMutableArray *options=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"생성할 원본 선택"}];
    for(NSDictionary *p in _context[@"prefabs"]) {
        NSUInteger count=0;for(NSString *g in groups())count += [p[@"inputs"][g] count];
        BOOL available=count<=32 && (![_context[@"projectFunction"] boolValue] || (![p[@"inputs"][@"variables"] count] && ![p[@"inputs"][@"signals"] count] && ![p[@"inputs"][@"portals"] count]));
        if(available)[options addObject:@{@"value":p[@"id"],@"label":[NSString stringWithFormat:@"%@ · %@",p[@"name"],p[@"id"]]}];
    }
    _prefab=preserved(options,_value[@"prefabId"] ?: @"");_prefab.identifier=@"spawn-prefab";_prefab.target=self;_prefab.action=@selector(changePrefab:);[self addControl:_prefab];
    NSDictionary *definition=VRBehaviorDescriptor(_context[@"prefabs"],_value[@"prefabId"]);
    if(![_value[@"bindings"] isKindOfClass:NSDictionary.class]) {
        [self note:@"입력 연결 형식이 없습니다. 네 종류의 빈 연결을 추가한 뒤 필요한 입력을 연결하세요."];
        [self addArrangedSubview:VRBehaviorButton(@"입력 연결 형식 명시적으로 초기화",self,@selector(resetBindings:))];
    } else for(NSString *group in groups()) {
        [self addArrangedSubview:VRLabel([groupLabel(group) stringByAppendingString:@" 입력"],12,NSFontWeightMedium)];
        id map=_value[@"bindings"][group];
        if(![map isKindOfClass:NSDictionary.class]) {
            NSButton *repair=VRBehaviorButton(@"이 입력 종류 명시적으로 초기화",self,@selector(resetGroup:));repair.identifier=group;[self addArrangedSubview:repair];continue;
        }
        for(NSDictionary *input in definition[@"inputs"][group])if(!map[input[@"id"]]) {
            NSButton *add=VRBehaviorButton([NSString stringWithFormat:@"빠진 연결 추가 · %@",input[@"name"]],self,@selector(addBinding:));add.identifier=[group stringByAppendingFormat:@":%@",input[@"id"]];[self addArrangedSubview:add];
        }
        for(NSString *key in [[map allKeys] sortedArrayUsingSelector:@selector(compare:)]) {
            NSDictionary *input=VRBehaviorDescriptor(definition[@"inputs"][group],key);id value=map[key];
            [self note:[NSString stringWithFormat:@"%@ · %@",input[@"name"] ?: @"확인 필요 · 사라진 입력",key]];
            id control=nil;
            if([group isEqual:@"actors"])control=[[VRExpressionInput alloc] initWithValue:value expectedType:@"actor" options:nil context:_context nodeMode:NO];
            else if([group isEqual:@"portals"] && [value isKindOfClass:NSDictionary.class]) {
                VRBehaviorForm *form=[[VRBehaviorForm alloc] initWithFields:@[@{@"key":@"levelId",@"label":@"대상 레벨",@"type":@"level"},@{@"key":@"actorId",@"label":@"도착 관문",@"type":@"actor",@"optional":@YES}] values:value scene:nil levels:_levels variables:nil];
                __weak VRSpawnForm *weak=self;form.changed=^(NSString *changed){VRSpawnForm *self=weak;if(self && [changed isEqual:@"levelId"] && [self capture])[self render];};control=form;
                // A changed destination keeps an obsolete gate visible; the
                // host rejects it until the author explicitly repairs it.
            } else if([group isEqual:@"signals"] && [input[@"type"] isEqual:@"none"] && ![_context[@"uiAction"] boolValue]) {
                NSComboBox *names=[NSComboBox new];names.completes=YES;
                for(NSDictionary *signal in _context[@"signals"])if([signal[@"type"] isEqual:@"none"])[names addItemWithObjectValue:signal[@"name"]];
                names.stringValue=[value isKindOfClass:NSString.class]?value:[value description] ?: @"";control=names;
                [self note:@"데이터 없는 신호 이름을 입력하거나 선언한 외부 입력을 선택하세요. 프리팹 안의 새 신호 이름은 그 인스턴스 안에서만 공유합니다."];
            } else if([@[@"variables",@"signals"] containsObject:group]) {
                NSMutableArray *items=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"연결 선택"}];
                for(NSDictionary *candidate in _context[group]) {
                    if([candidate[@"scope"] isEqual:@"local"] || ![candidate[@"type"] isEqual:input[@"type"]])continue;
                    if([group isEqual:@"variables"] && ![(candidate[@"options"] ?: @[]) isEqual:(input[@"options"] ?: @[])])continue;
                    NSString *ref=[group isEqual:@"variables"]?VRVariableReference(candidate):candidate[@"name"];
                    [items addObject:@{@"value":ref,@"label":[NSString stringWithFormat:@"%@ · %@",candidate[@"_prefabLabel"] ?: candidate[@"name"],ref]}];
                }control=preserved(items,value);
            }
            if(control){[control setIdentifier:[NSString stringWithFormat:@"spawn-binding:%@:%@",group,key]];[self addControl:control];}
            else [self note:@"기존 연결의 형식이 잘못되었습니다. 이 연결을 제거하고 다시 추가하세요."];
            [_rows addObject:@{@"group":group,@"key":key,@"control":control ?: NSNull.null}];
            NSButton *remove=VRBehaviorButton(@"이 입력 연결 제거",self,@selector(removeBinding:));remove.identifier=[group stringByAppendingFormat:@":%@",key];[self addArrangedSubview:remove];
        }
    }
    for(NSString *key in @[@"parent",@"active"]) {
        NSButton *check=[NSButton checkboxWithTitle:[key isEqual:@"parent"]?@"부모 액터 직접 지정 · 기본값은 부모 없음":@"활성 여부 직접 지정 · 기본값은 활성" target:self action:@selector(toggleField:)];
        check.identifier=key;check.state=_value[key]?NSControlStateValueOn:NSControlStateValueOff;_switches[key]=check;[self addArrangedSubview:check];
        if(_value[key]){VRExpressionInput *input=[[VRExpressionInput alloc] initWithValue:_value[key] expectedType:[key isEqual:@"parent"]?@"actor":@"boolean" options:nil context:_context nodeMode:NO];_inputs[key]=input;input.identifier=[@"spawn-" stringByAppendingString:key];[self addControl:input];}
    }
    NSMutableArray *fields=[NSMutableArray array];NSDictionary *transform=[_value[@"transform"] isKindOfClass:NSDictionary.class]?_value[@"transform"]:@{};
    for(NSString *key in @[@"position",@"rotation",@"scale",@"scale3"]) {
        NSButton *check=[NSButton checkboxWithTitle:[NSString stringWithFormat:@"루트 %@ 직접 지정",(@{@"position":@"위치",@"rotation":@"회전",@"scale":@"균일 크기",@"scale3":@"축별 크기"})[key]] target:self action:@selector(toggleTransform:)];check.identifier=key;check.state=transform[key]?NSControlStateValueOn:NSControlStateValueOff;_switches[[@"transform." stringByAppendingString:key]]=check;[self addArrangedSubview:check];
        if(transform[key]) {
            if(![key isEqual:@"scale"] && (![transform[key] isKindOfClass:NSArray.class] || [transform[key] count]!=3)) {
                [self note:@"기존 XYZ 값 형식을 보존했습니다. 이 항목을 해제한 뒤 다시 선택하면 기본 XYZ 값으로 시작합니다."];
            } else [fields addObject:@{@"key":key,@"label":key,@"type":[key isEqual:@"scale"]?@"number":@"vector",@"expression":@YES}];
        }
    }
    if(_value[@"transform"] && ![_value[@"transform"] isKindOfClass:NSDictionary.class]) {
        [self note:@"기존 루트 변환의 형식이 잘못되었습니다."];
    }
    if(_value[@"transform"])[self addArrangedSubview:VRBehaviorButton(@"루트 변환을 기본값으로 명시적으로 되돌리기",self,@selector(resetTransform:))];
    if(fields.count){_transform=[[VRBehaviorForm alloc] initWithFields:fields values:transform scene:_context[@"scene"] levels:_levels variables:_context[@"variables"] expressionContext:_context];[self addControl:_transform];}
    NSMutableArray *results=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"생성 결과 버리기"}];for(NSDictionary *v in _context[@"variables"])if([v[@"type"] isEqual:@"actor"])[results addObject:@{@"value":VRVariableReference(v),@"label":v[@"name"]}];
    _result=preserved(results,_value[@"result"] ?: @"");_result.identifier=@"spawn-result";[self addControl:_result];
    [self note:@"생성 대상의 입력 합계는 32개까지입니다. 살아 있는 액터 256개, 변수·규칙 각각 128개 등의 실행 한도를 넘으면 생성 전체를 거절합니다. 삭제된 액터 참조는 자동으로 새 액터를 가리키지 않습니다."];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSMutableDictionary *out=VRBehaviorCopy(_value);out[@"prefabId"]=_prefab.selectedItem.representedObject ?: @"";
    for(NSDictionary *row in _rows) {
        if([_skipGroup isEqual:@"*"] || [_skipGroup isEqual:row[@"group"]] || [_skipBinding isEqual:[row[@"group"] stringByAppendingFormat:@":%@",row[@"key"]]])continue;
        id control=row[@"control"],value=nil;if(control==NSNull.null)continue;
        if([control isKindOfClass:VRExpressionInput.class])value=[control draftValueWithError:error];
        else if([control isKindOfClass:VRBehaviorForm.class]){NSDictionary *fields=[control draftValuesWithError:error];if(!fields)return nil;NSMutableDictionary *portal=VRBehaviorCopy(out[@"bindings"][row[@"group"]][row[@"key"]]);[portal removeObjectForKey:@"actorId"];[portal addEntriesFromDictionary:fields];value=portal;}
        else if([control isKindOfClass:NSTextField.class]) {
            value=[control stringValue];id original=_value[@"bindings"][row[@"group"]][row[@"key"]];
            if(![original isKindOfClass:NSString.class] && [value isEqual:[original description]])value=original;
        } else value=[(NSPopUpButton *)control selectedItem].representedObject;
        if(!value)return nil;out[@"bindings"][row[@"group"]][row[@"key"]]=value;
    }
    for(NSString *key in _inputs){id value=[_inputs[key] draftValueWithError:error];if(!value)return nil;out[key]=value;}
    if(_transform && !_skipTransform){NSDictionary *fields=[_transform draftValuesWithError:error];if(!fields)return nil;[out[@"transform"] addEntriesFromDictionary:fields];}
    id result=_result.selectedItem.representedObject;if([result isEqual:@""])[out removeObjectForKey:@"result"];else if(result)out[@"result"]=result;
    return out;
}
- (BOOL)capture {NSString *error;NSDictionary *value=[self draftWithError:&error];if(!value){if(self.reportError)self.reportError(error ?: @"입력 내용을 확인하세요.");return NO;}_value=VRBehaviorCopy(value);return YES;}
- (void)changePrefab:(id)sender {NSString *old=_value[@"prefabId"] ?: @"";if(![self capture]){[_prefab selectItemAtIndex:[_prefab indexOfItemWithRepresentedObject:old]];return;}[self render];if(self.reportError)self.reportError(@"기존 연결을 보존했습니다. 새 원본에 맞게 연결을 추가하거나 사라진 연결을 제거하세요.");}
- (void)resetBindings:(id)sender {_skipGroup=@"*";BOOL ok=[self capture];_skipGroup=nil;if(ok){_value[@"bindings"]=VRBehaviorCopy(emptyBindings());[self render];}}
- (void)resetGroup:(NSButton *)sender {_skipGroup=sender.identifier;BOOL ok=[self capture];_skipGroup=nil;if(ok){_value[@"bindings"][sender.identifier]=[NSMutableDictionary dictionary];[self render];}}
- (void)addBinding:(NSButton *)sender {if(![self capture])return;NSArray *parts=[sender.identifier componentsSeparatedByString:@":"];NSString *group=parts[0],*key=parts[1];id value=[group isEqual:@"actors"]?NSNull.null:[group isEqual:@"portals"]?@{@"levelId":@""}:@"";_value[@"bindings"][group][key]=VRBehaviorCopy(value);[self render];}
- (void)removeBinding:(NSButton *)sender {_skipBinding=sender.identifier;BOOL ok=[self capture];_skipBinding=nil;if(!ok)return;NSArray *parts=[sender.identifier componentsSeparatedByString:@":"];[_value[@"bindings"][parts[0]] removeObjectForKey:parts[1]];[self render];}
- (void)toggleField:(NSButton *)sender {BOOL enabled=sender.state==NSControlStateValueOn;if(![self capture]){sender.state=enabled?NSControlStateValueOff:NSControlStateValueOn;return;}if(enabled)_value[sender.identifier]=[sender.identifier isEqual:@"parent"]?NSNull.null:@YES;else[_value removeObjectForKey:sender.identifier];[self render];}
- (void)toggleTransform:(NSButton *)sender {
    BOOL enabled=sender.state==NSControlStateValueOn;if(![self capture]){sender.state=enabled?NSControlStateValueOff:NSControlStateValueOn;return;}
    if(_value[@"transform"] && ![_value[@"transform"] isKindOfClass:NSDictionary.class]){if(self.reportError)self.reportError(@"잘못된 루트 변환을 먼저 기본값으로 되돌리세요.");[self render];return;}
    NSMutableDictionary *transform=_value[@"transform"] ?: [NSMutableDictionary dictionary];NSString *key=sender.identifier;
    if(enabled)transform[key]=[key isEqual:@"scale"]?@1:[key isEqual:@"scale3"]?@[@1,@1,@1]:@[@0,@0,@0];else[transform removeObjectForKey:key];
    if(transform.count)_value[@"transform"]=transform;else[_value removeObjectForKey:@"transform"];[self render];
}
- (void)resetTransform:(id)sender {_skipTransform=YES;BOOL ok=[self capture];_skipTransform=NO;if(ok){[_value removeObjectForKey:@"transform"];[self render];}}
@end
