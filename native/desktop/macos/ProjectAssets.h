#import <Cocoa/Cocoa.h>

@interface VRProjectAssets : NSView
@property(nonatomic, copy) void (^performCommand)(NSDictionary *command);
@property(nonatomic, copy) void (^message)(NSString *message);
@property(nonatomic, copy) void (^selectionChanged)(BOOL canPlace);
@property(nonatomic, readonly) NSDictionary *selectedAsset;
- (void)displayAssets:(NSArray *)assets usage:(NSDictionary *)usage editing:(BOOL)editing;
- (void)displayAssets:(NSArray *)assets usage:(NSDictionary *)usage sourceIDs:(NSArray *)sourceIDs editing:(BOOL)editing;
- (void)displayAssets:(NSArray *)assets
                 usage:(NSDictionary *)usage
             sourceIDs:(NSArray *)sourceIDs
             dedupInfo:(NSDictionary *)dedupInfo
       projectRevision:(NSString *)projectRevision
               editing:(BOOL)editing;
- (void)revealAsset:(NSString *)assetID;
- (void)stopAudioPreview;
- (void)receiveSourceEditorPacket:(NSDictionary *)packet;
- (void)receiveSourceSavedPacket:(NSDictionary *)packet;
- (void)receiveSourceNotice:(NSDictionary *)packet;
- (void)placeSelected:(id)sender;
@end
