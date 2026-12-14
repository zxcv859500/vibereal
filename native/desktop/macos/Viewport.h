#import <Cocoa/Cocoa.h>

@interface VRViewport : NSView
@property(nonatomic, copy) void (^inputChanged)(NSArray<NSString *> *keys, NSInteger jumps, NSInteger interacts, BOOL paused);
@property(nonatomic, copy) void (^pick)(NSString *identifier);
@property(nonatomic, copy) void (^replay)(void);
@property(nonatomic, copy) void (^stop)(void);
@property(nonatomic, copy) void (^probe)(BOOL passed);
@property(nonatomic, copy) void (^runtimeFailed)(NSDictionary *token, NSString *message);
@property(nonatomic, copy) void (^graphicsFailed)(NSString *message);
@property(nonatomic, copy) void (^runtimeUISend)(NSDictionary *packet);
@property(nonatomic, copy) void (^runtimeUIPresented)(NSDictionary *frame);
// Smoke only: actual solid-UI GPU pixel readback joined with this pair's
// confirmed presentation. Normal editor/game drawing performs no readback.
@property(nonatomic, copy) void (^runtimeUIProbe)(BOOL passed, NSDictionary *frame);
@property(nonatomic, readonly) BOOL hasRuntimeUI;
@property(nonatomic, readonly) NSString *runtimeUIPhase;
@property(nonatomic, readonly) NSDictionary *runtimeUIViewport;
- (BOOL)runtimeUIAck:(NSDictionary *)packet error:(NSString **)error;
- (void)runtimeUIIntent:(NSString *)intent;
@property(nonatomic) BOOL probeScene;
@property(nonatomic, copy) NSString *interactionKey;
@property(nonatomic, readonly) NSString *backend;
- (BOOL)useBackend:(NSString *)backend error:(NSString **)error;
- (void)setRequestedGraphicsQuality:(NSUInteger)quality;
@property(nonatomic, readonly) BOOL needsBackendRecovery;
// Call only after the host reports playing=false. Keeps the IPC revision frontier.
- (BOOL)recoverBackend:(NSString **)error;
// Bootstrap failures are recorded only after ready has been queued to the host.
- (void)recordBackendFailure:(NSString *)message requestedBackend:(NSString *)backend;
- (void)setScene:(NSDictionary *)scene playing:(BOOL)playing;
- (void)resetInputCounters;
- (void)setParts:(NSArray<NSDictionary *> *)parts;
- (void)applyFrame:(NSDictionary *)frame;
@property(nonatomic, readonly) BOOL hasRuntimeCatalog;
@property(nonatomic, readonly) NSDictionary *runtimeToken;
- (void)prepareRuntime:(NSDictionary *)packet completion:(void (^)(BOOL, NSString *))completion;
- (NSInteger)applyRuntimeFrame:(NSDictionary *)frame error:(NSString **)error;
- (BOOL)cancelRuntime:(NSDictionary *)packet error:(NSString **)error;
- (void)invalidateRuntime;
- (void)closeRuntime;
- (void)installLegacyParts:(NSArray *)parts completion:(void (^)(BOOL, NSString *))completion;
- (void)selectObject:(NSString *)identifier;
- (void)clearKeys:(BOOL)paused;
@property(nonatomic, copy) NSString *projectionMode;
@property(nonatomic) BOOL wireframeEnabled;
- (void)focusSelection;
- (void)resetCamera;
@end
