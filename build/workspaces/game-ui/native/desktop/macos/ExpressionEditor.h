#import "BehaviorForms.h"

// Context also carries scene, functions and the current function (when present).
FOUNDATION_EXPORT NSString *VRExpressionType(id value, NSDictionary *context, NSString **error);
FOUNDATION_EXPORT NSString *VRExpressionSummary(id value, NSDictionary *context);
FOUNDATION_EXPORT NSArray *VRExpressionEventChoices(NSDictionary *context);
FOUNDATION_EXPORT NSString *VRBehaviorLogicError(NSDictionary *logic, NSDictionary *catalog);
FOUNDATION_EXPORT NSDictionary *VRBehaviorPromoteLogic(NSDictionary *logic);
// Prefab authoring carries external input types in the synthetic scene context.
FOUNDATION_EXPORT NSDictionary *VRBehaviorPromoteLogicInScene(NSDictionary *logic, NSDictionary *scene);

@interface VRExpressionInput : NSStackView
@property(nonatomic,copy) void (^changed)(void);
@property(nonatomic,readonly) NSControl *literalControl;
- (instancetype)initWithValue:(id)value expectedType:(NSString *)type options:(NSArray *)options
                     context:(NSDictionary *)context nodeMode:(BOOL)nodeMode;
- (id)draftValueWithError:(NSString **)error;
- (id)valueWithError:(NSString **)error;
@end

@interface VRExpressionEditor : VRBehaviorWindow
- (instancetype)initWithValue:(id)value expectedType:(NSString *)type context:(NSDictionary *)context;
@end
