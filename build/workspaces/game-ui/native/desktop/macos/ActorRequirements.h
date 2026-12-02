#import "BehaviorForms.h"

FOUNDATION_EXPORT NSArray<NSString *> *VRActorRequirementIDs(void);
FOUNDATION_EXPORT NSString *VRActorRequirementsError(id requirements);
// The expression caller first validates the actor expression's exact structure/type.
FOUNDATION_EXPORT NSString *VRActorRequirementError(id target, NSDictionary *context,
                                                   NSString *requirement, BOOL legacyCollision);
