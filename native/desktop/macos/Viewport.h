#import <Cocoa/Cocoa.h>

@interface VRViewport : NSView
@property(nonatomic, copy) void (^inputChanged)(NSArray<NSString *> *keys, NSInteger jumps, BOOL paused);
@property(nonatomic, copy) void (^pick)(NSString *identifier);
@property(nonatomic, copy) void (^replay)(void);
@property(nonatomic, copy) void (^stop)(void);
@property(nonatomic, copy) void (^probe)(BOOL passed);
@property(nonatomic) BOOL probeScene;
@property(nonatomic, readonly) NSString *backend;
- (BOOL)useBackend:(NSString *)backend error:(NSString **)error;
- (void)setScene:(NSDictionary *)scene playing:(BOOL)playing;
- (void)setParts:(NSArray<NSDictionary *> *)parts;
- (void)applyFrame:(NSDictionary *)frame;
- (void)selectObject:(NSString *)identifier;
- (void)clearKeys:(BOOL)paused;
@property(nonatomic, copy) NSString *projectionMode;
@property(nonatomic) BOOL wireframeEnabled;
- (void)focusSelection;
- (void)resetCamera;
@end
