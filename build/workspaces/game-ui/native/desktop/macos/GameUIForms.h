#import <Cocoa/Cocoa.h>

@interface VRGameUIForm : NSStackView <NSTextFieldDelegate, NSTextViewDelegate>
@property(nonatomic,copy) void (^changed)(void);
@property(nonatomic,copy) void (^editButtonActions)(void);
- (instancetype)initWithScreen:(NSDictionary *)screen levels:(NSArray *)levels;
- (instancetype)initWithNode:(NSDictionary *)node screen:(NSDictionary *)screen images:(NSArray *)images bindingOptions:(NSDictionary *)options;
- (NSDictionary *)valueWithError:(NSString **)error;
@end
