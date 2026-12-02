#import <Cocoa/Cocoa.h>

typedef NS_ENUM(NSInteger, VRButtonStyle) {
    VRToolButton,
    VRSubtleButton,
    VRPrimaryButton,
    VRPlayButton,
    VRStopButton,
    VRDockTab,
    VRAssetButton
};
NSString *VRString(id value);
NSTextField *VRLabel(NSString *text, CGFloat size, NSFontWeight weight);
NSStackView *VRStack(NSUserInterfaceLayoutOrientation orientation, CGFloat spacing);
void VRFill(NSView *child, NSView *parent, NSEdgeInsets inset);
void VRFullWidth(NSView *child, NSView *parent);
NSString *VRKindTitle(NSString *kind);
NSString *VRDisplayKind(NSDictionary *object);
NSArray *VRKinds(void);
NSColor *VRColor(unsigned rgb);
NSColor *VRText(void);
NSColor *VRMuted(void);
NSColor *VRBlue(void);
NSView *VRPanel(unsigned rgb);
NSView *VRDivider(BOOL vertical);
NSView *VRSpacer(void);
NSImage *VRIcon(NSString *symbol, CGFloat pointSize, NSColor *tint);
NSImageView *VRIconView(NSString *symbol, CGFloat pointSize, NSColor *tint, CGFloat size);
NSString *VRActorSymbol(NSString *kind);
NSColor *VRActorColor(NSString *kind);

@interface VRActionButton : NSButton
@property(nonatomic) VRButtonStyle style;
@property(nonatomic) BOOL selected;
@property(nonatomic) NSInteger previewIndex;
@property(nonatomic, copy) NSString *symbol;
@property(nonatomic, strong) NSColor *symbolColor;
+ (instancetype)button:(NSString *)title
                symbol:(NSString *)symbol
                 style:(VRButtonStyle)style
                target:(id)target
                action:(SEL)action;
@end
