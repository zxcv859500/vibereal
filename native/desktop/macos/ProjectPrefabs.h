#import <Cocoa/Cocoa.h>
@interface VRProjectPrefabs : NSView
@property(nonatomic,copy) void (^performCommand)(NSString *command, NSString *prefabID);
@property(nonatomic,copy) void (^selectionChanged)(BOOL canPlace);
@property(nonatomic,readonly) NSDictionary *selectedPrefab;
- (void)displayPrefabs:(NSArray *)prefabs usage:(NSArray *)usage editing:(BOOL)editing;
- (void)displayPrefabs:(NSArray *)prefabs usage:(NSArray *)usage spawnUsage:(NSArray *)spawnUsage editing:(BOOL)editing;
- (void)revealPrefab:(NSString *)prefabID;
- (void)placeSelected:(id)sender;
@end
