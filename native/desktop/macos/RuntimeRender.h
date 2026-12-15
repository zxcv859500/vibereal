#import <Foundation/Foundation.h>

// The platform owns geometry/GPU bundles. This Foundation bridge owns the shared
// catalog transaction and complete immutable draw list, never the editable scene.
@interface VRRuntimeRender : NSObject
@property(nonatomic, readonly) BOOL hasCatalog;
@property(nonatomic, readonly) BOOL hasPublishedFrame;
@property(nonatomic, readonly) id resources;
@property(nonatomic, readonly) NSArray<NSDictionary *> *draws;
@property(nonatomic, readonly) NSArray<NSDictionary *> *lights;
@property(nonatomic, readonly) NSArray<NSNumber *> *cameraFocus;
@property(nonatomic, readonly) NSString *theme;
@property(nonatomic, readonly) NSDictionary *currentToken;
- (instancetype)initWithUpload:(id (^)(NSArray *parts, NSString **error))upload
                       release:(void (^)(id resources))release
                          wait:(void (^)(void (^ready)(BOOL, NSString *)))wait
                       publish:(void (^)(void))publish;
- (void)prepare:(NSDictionary *)packet completion:(void (^)(BOOL ok, NSString *message))completion;
// -1 invalid, 0 stale/ignored, 1 atomically installed.
- (NSInteger)applyFrame:(NSDictionary *)frame error:(NSString **)error;
// Validate without publishing. UI preparation may outlive subsequent frames;
// applyFrame re-plans against the current transaction serial at promotion.
- (NSInteger)validateFrame:(NSDictionary *)frame error:(NSString **)error;
- (BOOL)cancel:(NSDictionary *)packet error:(NSString **)error;
- (void)invalidate;
- (void)installLegacyParts:(NSArray *)parts completion:(void (^)(id resources, NSString *message))completion;
- (void)invalidateAll;
// Called after successful legacy replacement. The connection-wide revision
// high-water mark survives; only a new bridge instance starts a new connection.
- (void)clear;
@end
