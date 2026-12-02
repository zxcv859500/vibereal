#import <Cocoa/Cocoa.h>

@interface VRProjectAssets : NSView
@property(nonatomic, copy) void (^performCommand)(NSDictionary *command);
@property(nonatomic, copy) void (^selectionChanged)(BOOL canPlace);
@property(nonatomic, readonly) NSDictionary *selectedAsset;
- (void)displayAssets:(NSArray *)assets usage:(NSDictionary *)usage editing:(BOOL)editing;
- (void)revealAsset:(NSString *)assetID;
- (void)placeSelected:(id)sender;
@end
