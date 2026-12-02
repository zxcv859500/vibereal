#import "ActionTree.h"
@interface VRFunctionEditor : VRBehaviorWindow
- (instancetype)initWithFunction:(NSDictionary *)function logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog;
- (instancetype)initWithFunction:(NSDictionary *)function logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions projectScope:(BOOL)projectScope;
@end
