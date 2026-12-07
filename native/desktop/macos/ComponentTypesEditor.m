#import "ComponentTypesEditor.h"

@implementation VRComponentTypesEditor {
    VRBehaviorForm *_form;
}
- (instancetype)initWithDefinitions:(NSArray *)definitions {
    if ((self = [super initWithTitle:@"사용자 컴포넌트 정의" size:NSMakeSize(820,650)])) {
        NSData *encoded = [NSJSONSerialization dataWithJSONObject:definitions ?: @[] options:NSJSONWritingPrettyPrinted error:nil];
        NSString *text = encoded ? [[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding] : @"[]";
        NSArray *fields = @[@{ @"key": @"componentTypesJSON", @"label": @"컴포넌트 정의 배열 · JSON", @"type": @"lines", @"maxLength": @1048576 }];
        _form = [[VRBehaviorForm alloc] initWithFields:fields values:@{@"componentTypesJSON": text ?: @"[]"} scene:nil levels:nil variables:nil];
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:
            @"선언은 실행 코드가 없는 record 데이터 형식입니다. 각 항목은 id, name, typeSchema(version 1, root record), initial을 포함해야 합니다. 적용할 때 프로젝트 전체와 모든 인스턴스가 호스트에서 검증됩니다. 최대 32개, 정의 JSON 1 MiB까지입니다."]];
        [self.body addArrangedSubview:_form];
        [_form.widthAnchor constraintGreaterThanOrEqualToConstant:760].active = YES;
    }
    return self;
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *values = [_form valuesWithError:error];
    NSString *text = values[@"componentTypesJSON"];
    NSData *data = [text dataUsingEncoding:NSUTF8StringEncoding];
    if (!text || data.length > (1 << 20)) {
        if (error) *error = @"사용자 컴포넌트 정의는 UTF-8 1 MiB 이하여야 합니다.";
        return nil;
    }
    NSError *parseError = nil;
    id parsed = [NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:&parseError];
    if (![parsed isKindOfClass:NSArray.class]) {
        if (error) *error = @"사용자 컴포넌트 정의에 유효한 JSON 배열을 입력하세요. 중복 키도 서버에서 거부합니다.";
        return nil;
    }
    return @{@"componentTypesJSON": text};
}
@end
