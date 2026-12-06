#import <Cocoa/Cocoa.h>

// Editor-only GPU preview. Layout is supplied by the shared engine job.
@interface VRGameUICanvas : NSView
// Synchronous main-thread authoring gates. A gesture changes only the draft;
// the Designer still owns form flushing and the explicit host save command.
@property(nonatomic,copy) BOOL (^willInteract)(void);
@property(nonatomic,copy) BOOL (^selectNode)(NSString *nodeID);
@property(nonatomic,copy) BOOL (^commitScreen)(NSDictionary *before, NSDictionary *after, NSString *revision, NSString *projectRevision);
@property(nonatomic,copy) void (^interactionMessage)(NSString *message);
- (void)setDraftScreen:(NSDictionary *)screen revision:(NSString *)revision projectRevision:(NSString *)projectRevision selected:(NSString *)nodeID;
- (void)clearHistory;
- (void)cancelInteraction;
- (void)setEditingEnabled:(BOOL)enabled;
- (BOOL)hasInputFocus;
- (void)undoCanvas:(id)sender;
- (void)redoCanvas:(id)sender;
- (void)setBackend:(NSString *)backend;
- (void)beginPreview;
- (void)invalidateProjection;
- (void)acceptProjection:(NSDictionary *)projection images:(NSArray *)images screen:(NSDictionary *)screen revision:(NSString *)revision projectRevision:(NSString *)projectRevision;
- (void)showIssue:(NSString *)message;
- (void)close;
@end
