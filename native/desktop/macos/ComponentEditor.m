#import "ComponentEditor.h"
#import "WorkspaceChrome.h"

@implementation VRComponentEditor {
    NSDictionary *_object, *_scene;
    NSArray *_catalog, *_customTypes;
    NSInteger _projectFormat;
    NSMutableDictionary *_components, *_customJSON;
    NSPopUpButton *_installed, *_available;
    VRBehaviorForm *_form;
    NSString *_selected;
    NSStackView *_properties;
}
- (BOOL)isCustomSelection { return [_selected hasPrefix:@"custom:"]; }
- (NSString *)customTypeID { return [self isCustomSelection] ? [_selected substringFromIndex:7] : nil; }
- (NSDictionary *)customType:(NSString *)identifier {
    for (NSDictionary *definition in _customTypes) if ([definition[@"id"] isEqual:identifier]) return definition;
    return nil;
}
- (instancetype)initWithObject:(NSDictionary *)object scene:(NSDictionary *)scene catalog:(NSDictionary *)catalog {
    if ((self = [super initWithTitle:[NSString stringWithFormat:@"%@ · 컴포넌트",object[@"name"]] size:NSMakeSize(580,570)])) {
        _object = object; _scene = scene; _catalog = catalog[@"components"] ?: @[];_customTypes=catalog[@"componentTypes"] ?: @[];_projectFormat=[catalog[@"projectFormat"] integerValue];
        _components = VRBehaviorCopy(object[@"components"] ?: @{});_customJSON=[NSMutableDictionary dictionary];
        NSDictionary *existingCustom=[_components[@"custom"] isKindOfClass:NSDictionary.class]?_components[@"custom"]:@{};
        for(NSString *identifier in existingCustom) {
            NSData *encoded=[NSJSONSerialization dataWithJSONObject:existingCustom[identifier] options:NSJSONWritingFragmentsAllowed error:nil];
            if(encoded)_customJSON[identifier]=[[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding];
        }
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:
            scene[@"prefabActorRequirements"]?@"프리팹 원본의 외형·충돌·감지 영역·조작을 구성합니다. 적용하면 모든 사용 레벨을 검증합니다. 각 레벨의 조작 주체는 하나이며 충돌체를 함께 쓰면 동적이어야 합니다.":@"컴포넌트를 조합해 외형·충돌·감지 영역·조작을 만듭니다. 필요한 장면 형식으로 저장하며 기존 높은 형식을 유지합니다. 조작 주체는 레벨당 하나이며 충돌체를 함께 쓰면 동적이어야 합니다. 기존 탐험가는 레벨 메뉴에서 일반 엔티티로 전환할 수 있습니다."]];
        NSStackView *installed = VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);
        _installed = [NSPopUpButton new]; _installed.identifier = @"component-installed";
        _installed.target = self; _installed.action = @selector(selectComponent:);
        [installed addArrangedSubview:_installed];
        [installed addArrangedSubview:VRBehaviorButton(@"제거",self,@selector(removeComponent:))];
        [self.body addArrangedSubview:installed]; VRFullWidth(installed,self.body);
        NSStackView *add = VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);
        _available = [NSPopUpButton new]; _available.identifier = @"component-available";
        [add addArrangedSubview:_available]; [add addArrangedSubview:VRBehaviorButton(@"컴포넌트 추가",self,@selector(addComponent:))];
        [self.body addArrangedSubview:add]; VRFullWidth(add,self.body);
        _properties = VRStack(NSUserInterfaceLayoutOrientationVertical,10);
        NSScrollView *scroll = VRBehaviorScroll(_properties);
        [self.body addArrangedSubview:scroll]; VRFullWidth(scroll,self.body);
        [scroll.heightAnchor constraintGreaterThanOrEqualToConstant:310].active = YES;
        [self refresh:nil];
    }
    return self;
}
- (void)refresh:(NSString *)preferred {
    [_installed removeAllItems]; [_available removeAllItems];
    for (NSDictionary *entry in _catalog) {
        NSString *key = entry[@"id"];
        if ([key isEqual:@"gameplay"] && _projectFormat < 17) continue;
        NSPopUpButton *popup = _components[key] ? _installed : _available;
        NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:entry[@"label"] ?: key action:nil keyEquivalent:@""];
        item.representedObject = key; [popup.menu addItem:item];
        if ([key isEqual:preferred]) [popup selectItem:item];
    }
    if (_projectFormat >= 17) {
        for (NSDictionary *definition in _customTypes) {
            NSString *identifier=definition[@"id"] ?: @"";NSString *key=[@"custom:" stringByAppendingString:identifier];
            NSPopUpButton *popup=[_components[@"custom"][identifier] isKindOfClass:NSDictionary.class]?_installed:_available;
            NSMenuItem *item=[[NSMenuItem alloc] initWithTitle:[NSString stringWithFormat:@"%@ · 데이터",definition[@"name"] ?: identifier] action:nil keyEquivalent:@""];
            item.representedObject=key;[popup.menu addItem:item];if([key isEqual:preferred])[popup selectItem:item];
        }
    }
    _selected = _installed.selectedItem.representedObject;
    [self showProperties];
}
- (BOOL)saveFields {
    if (!_form || !_selected) return YES;
    NSString *error; NSDictionary *value = [_form valuesWithError:&error];
    if (!value) { [self showError:error]; return NO; }
    if ([self isCustomSelection]) {
        NSString *identifier=[self customTypeID];NSString *raw=value[@"value"] ?: @"";
        if([raw lengthOfBytesUsingEncoding:NSUTF8StringEncoding] > (256 << 10)) { [self showError:@"사용자 컴포넌트 값은 UTF-8 256 KiB 이하여야 합니다."]; return NO; }
        _customJSON[identifier]=raw;
    } else if ([_selected isEqual:@"collider"]) {
        NSString *raw=[value[@"parts"] isKindOfClass:NSString.class]?value[@"parts"]:@"[]";
        NSData *data=[raw dataUsingEncoding:NSUTF8StringEncoding];
        id parts=data.length<=(12<<10)?[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:nil]:nil;
        if(![parts isKindOfClass:NSArray.class]){[self showError:@"추가 충돌 형상은 최대 7개까지의 JSON 배열이어야 합니다."];return NO;}
        NSMutableDictionary *collider=[value mutableCopy];if([parts count])collider[@"parts"]=parts;else[collider removeObjectForKey:@"parts"];_components[_selected]=collider;
    } else _components[_selected] = value;
    return YES;
}
- (void)showProperties {
    for (NSView *view in _properties.arrangedSubviews) [view removeFromSuperview];
    _form = nil;
    if (!_selected) {
        [_properties addArrangedSubview:VRLabel(@"컴포넌트를 추가하세요. 표시가 없으면 보이지 않는 객체입니다.",12,NSFontWeightRegular)];
        return;
    }
    if ([self isCustomSelection]) {
        NSString *identifier=[self customTypeID];NSDictionary *definition=[self customType:identifier];id value=_components[@"custom"][identifier] ?: definition[@"initial"] ?: @{};
        NSData *encoded=[NSJSONSerialization dataWithJSONObject:value options:NSJSONWritingPrettyPrinted error:nil];NSString *text=_customJSON[identifier] ?: (encoded?[[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding]:@"{}");
        NSArray *fields=@[@{@"key":@"value",@"label":@"Record 값 · JSON",@"type":@"lines",@"maxLength":@262144}];
        _form=[[VRBehaviorForm alloc] initWithFields:fields values:@{@"value":text ?: @"{}"} scene:_scene levels:nil variables:nil];
        [_properties addArrangedSubview:VRLabel([NSString stringWithFormat:@"%@ · 선언된 record 필드의 전체 값을 입력합니다. 저장 시 서버가 타입을 검증합니다.",definition[@"name"] ?: identifier],11,NSFontWeightRegular)];
        [_properties addArrangedSubview:_form];VRFullWidth(_form,_properties);return;
    }
    NSDictionary *entry = VRBehaviorDescriptor(_catalog,_selected);
    NSMutableDictionary *values=[_components[_selected] mutableCopy] ?: [NSMutableDictionary dictionary];
    if([_selected isEqual:@"collider"]) {
        id parts=[values[@"parts"] isKindOfClass:NSArray.class]?values[@"parts"]:@[];
        NSData *encoded=[NSJSONSerialization dataWithJSONObject:parts options:NSJSONWritingPrettyPrinted error:nil];
        values[@"parts"]=encoded?[[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding]:@"[]";
    }
    _form = [[VRBehaviorForm alloc] initWithFields:entry[@"fields"] values:values
                                          scene:_scene levels:nil variables:nil];
    [_properties addArrangedSubview:_form]; VRFullWidth(_form,_properties);
}
- (void)selectComponent:(id)sender {
    if (![self saveFields]) { [_installed selectItemAtIndex:[_installed indexOfItemWithRepresentedObject:_selected]]; return; }
    _selected = _installed.selectedItem.representedObject; [self showProperties];
}
- (void)addComponent:(id)sender {
    if (![self saveFields] || !_available.selectedItem) return;
    NSString *key = _available.selectedItem.representedObject;
    if ([key hasPrefix:@"custom:"]) {
        NSString *identifier=[key substringFromIndex:7];NSDictionary *definition=[self customType:identifier];if(!definition)return;
        NSMutableDictionary *custom=[_components[@"custom"] mutableCopy] ?: [NSMutableDictionary dictionary];custom[identifier]=VRBehaviorCopy(definition[@"initial"] ?: @{});_components[@"custom"]=custom;
        NSData *encoded=[NSJSONSerialization dataWithJSONObject:custom[identifier] options:NSJSONWritingPrettyPrinted error:nil];_customJSON[identifier]=encoded?[[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding]:@"{}";[self refresh:key];return;
    }
    NSMutableDictionary *value = [NSMutableDictionary dictionary];
    for (NSDictionary *field in VRBehaviorDescriptor(_catalog,key)[@"fields"])
        if (field[@"default"]) value[field[@"key"]] = VRBehaviorCopy(field[@"default"]);
    _components[key] = value; [self refresh:key];
}
- (void)removeComponent:(id)sender {
    if (!_selected) return;
    if ([self isCustomSelection]) {NSString *identifier=[self customTypeID];NSMutableDictionary *custom=[_components[@"custom"] mutableCopy] ?: [NSMutableDictionary dictionary];[custom removeObjectForKey:identifier];[_customJSON removeObjectForKey:identifier];if(custom.count)_components[@"custom"]=custom;else[_components removeObjectForKey:@"custom"];}
    else [_components removeObjectForKey:_selected]; _form = nil; [self refresh:nil];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    if (![self saveFields]) { if (error) *error = @"컴포넌트 속성을 확인하세요."; return nil; }
    NSMutableDictionary *standard=[_components mutableCopy];NSDictionary *custom=[standard[@"custom"] isKindOfClass:NSDictionary.class]?standard[@"custom"]:@{};[standard removeObjectForKey:@"custom"];
    NSData *baseData=[NSJSONSerialization dataWithJSONObject:standard options:NSJSONWritingFragmentsAllowed error:nil];NSString *base=baseData?[[NSString alloc] initWithData:baseData encoding:NSUTF8StringEncoding]:nil;
    if(!base){if(error)*error=@"컴포넌트 JSON을 만들지 못했습니다.";return nil;}
    NSMutableString *componentsJSON=[base mutableCopy];NSArray *identifiers=[[custom allKeys] sortedArrayUsingSelector:@selector(compare:)];
    if(identifiers.count) {
        NSRange close=[componentsJSON rangeOfString:@"}" options:NSBackwardsSearch];
        if(close.location==NSNotFound){if(error)*error=@"컴포넌트 JSON 객체가 닫히지 않았습니다.";return nil;}
        [componentsJSON deleteCharactersInRange:close];
        if(![componentsJSON isEqual:@"{"]) [componentsJSON appendString:@","];
        [componentsJSON appendString:@"\"custom\":{" ];
        for(NSUInteger index=0;index<identifiers.count;index++) {
            NSString *identifier=identifiers[index],*raw=_customJSON[identifier];
            if(!raw) { NSData *encoded=[NSJSONSerialization dataWithJSONObject:custom[identifier] options:NSJSONWritingFragmentsAllowed error:nil];raw=encoded?[[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding]:@"{}"; }
            NSData *keyData=[NSJSONSerialization dataWithJSONObject:identifier options:NSJSONWritingFragmentsAllowed error:nil];NSString *key=keyData?[[NSString alloc] initWithData:keyData encoding:NSUTF8StringEncoding]:nil;
            if(!key){if(error)*error=@"사용자 컴포넌트 ID를 JSON으로 인코딩하지 못했습니다.";return nil;}
            if(index)[componentsJSON appendString:@","];
            [componentsJSON appendFormat:@"%@:%@",key,raw];
        }
        [componentsJSON appendString:@"}}"];
    }
    if([componentsJSON lengthOfBytesUsingEncoding:NSUTF8StringEncoding] > (768 << 10)){if(error)*error=@"컴포넌트 JSON은 UTF-8 768 KiB 이하여야 합니다.";return nil;}
    return @{@"selection":_object[@"id"],@"componentsJSON":componentsJSON};
}
@end
