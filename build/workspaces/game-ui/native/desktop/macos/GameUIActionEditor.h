#import "BehaviorForms.h"
@interface VRGameUIActionEditor : VRBehaviorWindow
@property(nonatomic,copy) NSString *(^contextIssue)(void);
- (instancetype)initWithConnection:(NSDictionary *)connection context:(NSDictionary *)context uiVersion:(NSInteger)version;
@end
