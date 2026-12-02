#import "BehaviorForms.h"
@interface VRLogicEditor : VRBehaviorWindow
- (instancetype)initWithScene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog;
@property(nonatomic,readonly) NSArray *projectFunctions;
- (void)configurePrefabSource;
- (void)setPrefabOwnership:(NSDictionary *)owners;
- (instancetype)initWithScene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions usage:(NSArray *)usage;
@end
