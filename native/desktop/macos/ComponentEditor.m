#import "ComponentEditor.h"
#import "WorkspaceChrome.h"

@implementation VRComponentEditor {
    NSDictionary *_object, *_scene;
    NSArray *_catalog;
    NSMutableDictionary *_components;
    NSPopUpButton *_installed, *_available;
    VRBehaviorForm *_form;
    NSString *_selected;
    NSStackView *_properties;
}
- (instancetype)initWithObject:(NSDictionary *)object scene:(NSDictionary *)scene catalog:(NSDictionary *)catalog {
    if ((self = [super initWithTitle:[NSString stringWithFormat:@"%@ · 컴포넌트",object[@"name"]] size:NSMakeSize(580,570)])) {
        _object = object; _scene = scene; _catalog = catalog[@"components"] ?: @[];
        _components = VRBehaviorCopy(object[@"components"] ?: @{});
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
        NSPopUpButton *popup = _components[key] ? _installed : _available;
        NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:entry[@"label"] ?: key action:nil keyEquivalent:@""];
        item.representedObject = key; [popup.menu addItem:item];
        if ([key isEqual:preferred]) [popup selectItem:item];
    }
    _selected = _installed.selectedItem.representedObject;
    [self showProperties];
}
- (BOOL)saveFields {
    if (!_form || !_selected) return YES;
    NSString *error; NSDictionary *value = [_form valuesWithError:&error];
    if (!value) { [self showError:error]; return NO; }
    _components[_selected] = value;
    return YES;
}
- (void)showProperties {
    for (NSView *view in _properties.arrangedSubviews) [view removeFromSuperview];
    _form = nil;
    if (!_selected) {
        [_properties addArrangedSubview:VRLabel(@"컴포넌트를 추가하세요. 표시가 없으면 보이지 않는 객체입니다.",12,NSFontWeightRegular)];
        return;
    }
    NSDictionary *entry = VRBehaviorDescriptor(_catalog,_selected);
    _form = [[VRBehaviorForm alloc] initWithFields:entry[@"fields"] values:_components[_selected]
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
    NSMutableDictionary *value = [NSMutableDictionary dictionary];
    for (NSDictionary *field in VRBehaviorDescriptor(_catalog,key)[@"fields"])
        if (field[@"default"]) value[field[@"key"]] = VRBehaviorCopy(field[@"default"]);
    _components[key] = value; [self refresh:key];
}
- (void)removeComponent:(id)sender {
    if (!_selected) return;
    [_components removeObjectForKey:_selected]; _form = nil; [self refresh:nil];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    if (![self saveFields]) { if (error) *error = @"컴포넌트 속성을 확인하세요."; return nil; }
    NSMutableDictionary *object = [_object mutableCopy];
    object[@"components"] = VRBehaviorCopy(_components);
    return object;
}
@end
