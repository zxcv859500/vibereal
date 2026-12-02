#import "BehaviorValidation.h"
@interface VRActionTree : NSStackView
@property(nonatomic,copy) NSDictionary *(^contextProvider)(NSString **error);
@property(nonatomic,copy) void (^changed)(void);
@property(nonatomic,copy) void (^reportError)(NSString *error);
@property(nonatomic,readonly) NSArray *actions;
- (instancetype)initWithActions:(NSArray *)actions levels:(NSArray *)levels;
- (void)reloadContext;
- (void)addAction:(id)sender;
- (void)editAction:(id)sender;
- (void)up:(id)sender;
- (void)down:(id)sender;
@end
@interface VRActionProperties : VRBehaviorWindow
- (instancetype)initWithAction:(NSDictionary *)action context:(NSDictionary *)context levels:(NSArray *)levels;
@end
