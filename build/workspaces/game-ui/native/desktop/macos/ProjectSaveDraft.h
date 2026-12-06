#import <Cocoa/Cocoa.h>
@interface VRProjectSaveDraft : NSObject
@property(nonatomic,readonly) NSString *gameId;
@property(nonatomic,readonly) NSString *dataVersion;
@property(nonatomic,readonly) NSString *migrationJSON;
@property(nonatomic,readonly) NSString *migrationError;
@property(nonatomic,readonly) NSString *message;
@property(nonatomic,readonly) NSString *savedMessage;
@property(nonatomic,readonly) BOOL configured;
@property(nonatomic,readonly) BOOL saveEnabled;
@property(nonatomic,readonly) BOOL pending;
@property(nonatomic,readonly) BOOL dirty;
@property(nonatomic,readonly) BOOL canSave;
@property(nonatomic,readonly) BOOL supported;
@property(nonatomic,readonly) BOOL stale;
@property(nonatomic,readonly) BOOL disconnected;
@property(nonatomic,readonly) BOOL playing;
@property(nonatomic,readonly) BOOL migrationsValid;
- (instancetype)initWithState:(NSDictionary *)state;
- (BOOL)updateEnabled:(BOOL)enabled dataVersion:(NSString *)version migrationJSON:(NSString *)migrationJSON error:(NSString **)error;
- (NSString *)starterMigrationJSON:(NSString **)error;
- (NSDictionary *)beginFork:(BOOL)fork error:(NSString **)error;
- (void)reloadSaved;
- (BOOL)receive:(NSDictionary *)packet;
- (void)fail:(NSString *)message;
@end
