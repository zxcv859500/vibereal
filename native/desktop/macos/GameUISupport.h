#import <Foundation/Foundation.h>

// Availability is additive state metadata. A missing field from an older host
// keeps the old behavior; only an explicit JSON false disables an action.
NS_INLINE BOOL VRGameUIExplicitFalse(NSDictionary *state, NSString *field) {
    id value = state[field];
    return [value isKindOfClass:NSNumber.class] &&
        CFGetTypeID((__bridge CFTypeRef)value) == CFBooleanGetTypeID() && ![value boolValue];
}

NS_INLINE NSDictionary *VRGameUISupportSnapshot(NSDictionary *state) {
    NSMutableDictionary *result = [NSMutableDictionary new];
    for (NSString *key in @[@"playSupported", @"nativeExportSupported", @"htmlExportSupported", @"gameUISupport"])
        if (state[key]) result[key] = state[key];
    return [result copy];
}

NS_INLINE NSString *VRGameUIActionIssue(NSDictionary *state, NSString *action) {
    NSString *fallback = nil;
    if ([action isEqual:@"play"] || [action isEqual:@"playGame"]) {
        if (!VRGameUIExplicitFalse(state, @"playSupported")) return nil;
        fallback = @"현재 프로젝트는 플레이를 지원하지 않습니다.";
    } else if ([action isEqual:@"exportNative"]) {
        if (!VRGameUIExplicitFalse(state, @"nativeExportSupported")) return nil;
        fallback = @"현재 프로젝트는 네이티브 게임 내보내기를 지원하지 않습니다.";
    } else if ([action isEqual:@"export"]) {
        if (!VRGameUIExplicitFalse(state, @"htmlExportSupported")) return nil;
        // Project12 can still use native export. UI13 cannot, so its host reason
        // must replace the old suggestion to use a native game template.
        if (!VRGameUIExplicitFalse(state, @"nativeExportSupported"))
            return @"현재 프로젝트의 HTML 내보내기는 지원하지 않습니다. 프로젝트 메뉴의 네이티브 게임 내보내기를 사용하세요.";
        fallback = @"현재 프로젝트는 HTML 및 네이티브 게임 내보내기를 지원하지 않습니다.";
    } else return nil;
    id support = state[@"gameUISupport"];
    id message = [support isKindOfClass:NSDictionary.class] ? support[@"message"] : nil;
    return [message isKindOfClass:NSString.class] && [message length] ? message : fallback;
}
