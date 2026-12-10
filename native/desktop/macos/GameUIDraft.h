#import <Foundation/Foundation.h>

// Foundation-only authoring state. A state broadcast is never a save receipt.
FOUNDATION_EXPORT id VRGameUICopy(id value);
FOUNDATION_EXPORT NSString *VRGameUIID(NSString *prefix);
FOUNDATION_EXPORT NSDictionary *VRGameUIFind(NSArray *rows, NSString *identifier);
FOUNDATION_EXPORT NSDictionary *VRGameUINewNode(NSString *type, NSString *parent, NSArray *reference, NSString *imageID);
FOUNDATION_EXPORT NSDictionary *VRGameUINewScreen(NSString *role, NSArray *reference);
FOUNDATION_EXPORT NSArray *VRGameUIBindingChoices(NSDictionary *catalog, NSArray *levels, BOOL booleanOnly);
FOUNDATION_EXPORT NSArray *VRGameUIParentChoices(NSDictionary *screen, NSString *nodeID);

@interface VRGameUIDraft : NSObject
@property(nonatomic,readonly) NSDictionary *library;
@property(nonatomic,readonly) NSDictionary *screen;
@property(nonatomic,readonly) NSArray *levels;
@property(nonatomic,readonly) NSDictionary *bindingOptions;
@property(nonatomic,readonly) NSArray *questData;
@property(nonatomic,readonly) NSDictionary *actionContext;
@property(nonatomic,readonly) BOOL promotingUI;
@property(nonatomic,readonly) NSInteger effectiveUIVersion;
@property(nonatomic,readonly) NSString *baseRevision;
@property(nonatomic,readonly) NSString *latestRevision;
@property(nonatomic,readonly) NSDictionary *request;
@property(nonatomic,readonly) NSString *message;
@property(nonatomic,readonly) BOOL dirty;
@property(nonatomic,readonly) BOOL creating;
@property(nonatomic,readonly) BOOL pending;
@property(nonatomic,readonly) BOOL stale;
@property(nonatomic,readonly) BOOL disconnected;
@property(nonatomic,readonly) BOOL playing;
@property(nonatomic,readonly) BOOL libraryExists;
- (instancetype)initWithState:(NSDictionary *)state;
- (void)reloadSaved;
- (void)selectScreen:(NSString *)identifier;
- (void)createScreen:(NSString *)role;
- (void)promoteStringListUI;
// Returns the UI version needed to validate a transient screen preview without
// mutating the saved library or the user's explicit promotion state.
- (NSInteger)previewUIVersionForScreen:(NSDictionary *)screen;
- (void)duplicateScreen;
- (void)replaceScreen:(NSDictionary *)screen;
- (BOOL)acceptButtonConnection:(NSDictionary *)connection node:(NSString *)nodeID replacing:(NSDictionary *)before projectRevision:(NSString *)revision error:(NSString **)error;
// Atomic local canvas/history commit. Saved state and pending receipts remain
// untouched; stale project snapshots and concurrent form edits are rejected.
- (BOOL)acceptCanvasScreen:(NSDictionary *)after replacing:(NSDictionary *)before projectRevision:(NSString *)revision error:(NSString **)error;
- (NSString *)addNode:(NSString *)type imageID:(NSString *)imageID parent:(NSString *)parent;
- (BOOL)deleteNode:(NSString *)identifier;
- (BOOL)moveNode:(NSString *)identifier offset:(NSInteger)offset;
- (NSDictionary *)beginCommand:(NSDictionary *)command error:(NSString **)error;
- (void)failRequest:(NSString *)message;
// YES only for a correlated successful mutation. Callers may refresh forms then.
- (BOOL)receive:(NSDictionary *)packet;
@end
