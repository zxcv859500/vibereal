#import "ExpressionEditor.h"
FOUNDATION_EXPORT NSDictionary *VRBehaviorContext(NSDictionary *logic, NSDictionary *scene, NSDictionary *catalog, NSDictionary *function, NSDictionary *event);
FOUNDATION_EXPORT NSString *VRBehaviorActionError(NSDictionary *action, NSDictionary *context);
FOUNDATION_EXPORT NSString *VRBehaviorActionsError(NSArray *actions, NSDictionary *context, NSUInteger topLimit);
FOUNDATION_EXPORT NSString *VRBehaviorConditionError(NSDictionary *condition, NSDictionary *context);
FOUNDATION_EXPORT NSString *VRBehaviorLogicErrorInScene(NSDictionary *logic, NSDictionary *catalog, NSDictionary *scene);
FOUNDATION_EXPORT NSString *VRBehaviorFunctionError(NSDictionary *function, NSDictionary *context);

FOUNDATION_EXPORT NSDictionary *VRBehaviorProjectContext(NSDictionary *logic, NSDictionary *scene, NSDictionary *catalog, NSDictionary *function, NSDictionary *event, NSArray *projectFunctions, BOOL projectScope);
FOUNDATION_EXPORT NSDictionary *VRBehaviorCalledFunction(NSDictionary *action, NSDictionary *context);
FOUNDATION_EXPORT NSString *VRBehaviorProjectError(NSDictionary *logic, NSDictionary *catalog, NSDictionary *scene, NSArray *projectFunctions);
FOUNDATION_EXPORT NSString *VRBehaviorCompositeVariableError(NSDictionary *variable);
FOUNDATION_EXPORT NSDictionary *VRBehaviorDuplicateFunction(NSDictionary *function, BOOL projectScope);
