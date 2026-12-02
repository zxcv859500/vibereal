#import "BehaviorValidation.h"

// Project-prefab creation is edited as typed connections, never a raw payload.
@interface VRSpawnForm : NSStackView
@property(nonatomic,copy) void (^reportError)(NSString *message);
- (instancetype)initWithAction:(NSDictionary *)action context:(NSDictionary *)context levels:(NSArray *)levels;
- (NSDictionary *)draftWithError:(NSString **)error;
@end
