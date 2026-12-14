#import <Foundation/Foundation.h>
// Foundation adapter over the same portable draft used by Windows.
@interface VRProjectReleaseDraft : NSObject
@property(nonatomic,readonly) NSString *title, *versionString, *buildText, *interactionKey, *saveLocation, *iconAction, *iconPath, *message;
@property(nonatomic,readonly) NSUInteger windowPreset, windowMode, graphicsQuality;
@property(nonatomic,readonly) NSDictionary *saved;
@property(nonatomic,readonly) BOOL pending, dirty, canSave, disconnected, stale, supported, playing;
- (instancetype)initWithState:(NSDictionary *)state;
- (BOOL)updateTitle:(NSString *)title version:(NSString *)version build:(NSString *)build;
- (BOOL)updateWindowPreset:(NSUInteger)preset;
- (BOOL)updateWindowMode:(NSUInteger)mode;
- (BOOL)updateGraphicsQuality:(NSUInteger)quality;
- (BOOL)updateInteractionKey:(NSString *)code;
- (BOOL)updateSaveLocation:(NSString *)location;
- (void)restoreDefaults;
- (void)removeIcon;
- (BOOL)chooseIcon:(NSString *)path error:(NSString **)error;
- (void)reloadSaved;
- (NSDictionary *)begin:(NSString **)error;
- (void)fail:(NSString *)message;
- (BOOL)receive:(NSDictionary *)packet;
@end
