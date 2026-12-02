#import "WorkspaceChrome.h"
#import <QuartzCore/QuartzCore.h>
#import <mach-o/getsect.h>
#import <mach-o/ldsyms.h>

NSString *VRString(id value) {
    return [value isKindOfClass:NSString.class] ? value : @"";
}
NSTextField *VRLabel(NSString *text, CGFloat size, NSFontWeight weight) {
    NSTextField *f = [NSTextField labelWithString:text];
    f.font = [NSFont systemFontOfSize:size weight:weight];
    f.lineBreakMode = NSLineBreakByTruncatingTail;
    return f;
}
NSStackView *VRStack(NSUserInterfaceLayoutOrientation orientation, CGFloat spacing) {
    NSStackView *v = [NSStackView new];
    v.orientation = orientation;
    v.spacing = spacing;
    v.alignment = orientation == NSUserInterfaceLayoutOrientationVertical ? NSLayoutAttributeLeading
                                                                          : NSLayoutAttributeCenterY;
    return v;
}
void VRFill(NSView *child, NSView *parent, NSEdgeInsets inset) {
    child.translatesAutoresizingMaskIntoConstraints = NO;
    [parent addSubview:child];
    [NSLayoutConstraint activateConstraints:@[
        [child.leadingAnchor constraintEqualToAnchor:parent.leadingAnchor constant:inset.left],
        [child.trailingAnchor constraintEqualToAnchor:parent.trailingAnchor constant:-inset.right],
        [child.topAnchor constraintEqualToAnchor:parent.topAnchor constant:inset.top],
        [child.bottomAnchor constraintEqualToAnchor:parent.bottomAnchor constant:-inset.bottom]
    ]];
}
void VRFullWidth(NSView *child, NSView *parent) {
    [child.widthAnchor constraintEqualToAnchor:parent.widthAnchor].active = YES;
}
NSString *VRDisplayKind(NSDictionary *object) {
    NSString *kind = VRString(object[@"type"]);
    if ([kind isEqual:@"entity"] && object[@"components"][@"controller"]) return @"controller";
    if ([kind isEqual:@"gate"] && object[@"portal"]) return @"portal";
    if ([kind isEqual:@"rock"] && (object[@"assetId"] || object[@"model"]))
        return @"mesh";
    return kind;
}
NSString *VRKindTitle(NSString *k) {
    return @{
        @"tree" : @"나무",
        @"rock" : @"바위",
        @"lamp" : @"등불",
        @"platform" : @"발판",
        @"hazard" : @"가시 덤불",
        @"crystal" : @"수정",
        @"player" : @"탐험가",
        @"mesh" : @"메시 액터",
        @"entity" : @"엔티티",
        @"controller" : @"조작 엔티티",
        @"portal" : @"포탈",
        @"gate" : @"관문"
    }[k]
               ?: k;
}
NSArray *VRKinds(void) {
    return @[ @"tree", @"rock", @"crystal", @"lamp", @"platform", @"hazard", @"gate" ];
}
NSColor *VRColor(unsigned rgb) {
    return [NSColor colorWithSRGBRed:((rgb >> 16) & 255) / 255.0
                               green:((rgb >> 8) & 255) / 255.0
                                blue:(rgb & 255) / 255.0
                               alpha:1];
}

NSColor *VRText(void) {
    return VRColor(0xe2e7ed);
}
NSColor *VRMuted(void) {
    return VRColor(0xa5afbd);
}
NSColor *VRBlue(void) {
    return VRColor(0x73aff4);
}

NSView *VRPanel(unsigned rgb) {
    NSView *view = [NSView new];
    view.wantsLayer = YES;
    view.layer.backgroundColor = VRColor(rgb).CGColor;
    return view;
}

NSView *VRDivider(BOOL vertical) {
    NSView *divider = VRPanel(0x3c414a);
    if (vertical) {
        [divider.widthAnchor constraintEqualToConstant:1].active = YES;
        [divider.heightAnchor constraintEqualToConstant:19].active = YES;
    } else {
        [divider.heightAnchor constraintEqualToConstant:1].active = YES;
    }
    [divider setAccessibilityElement:NO];
    return divider;
}

NSView *VRSpacer(void) {
    NSView *spacer = [NSView new];
    [spacer setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [spacer setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    return spacer;
}

NSImage *VRIcon(NSString *symbol, CGFloat pointSize, NSColor *tint) {
    NSImage *image = [NSImage imageWithSystemSymbolName:symbol accessibilityDescription:nil];
    if (!image)
        image = [NSImage imageWithSystemSymbolName:@"cube" accessibilityDescription:nil];
    NSImageSymbolConfiguration *configuration =
        [NSImageSymbolConfiguration configurationWithPointSize:pointSize weight:NSFontWeightMedium];
    image = [image imageWithSymbolConfiguration:configuration];
    NSImage *result = [NSImage imageWithSize:image.size
                                     flipped:NO
                              drawingHandler:^BOOL(NSRect rect) {
                                [image drawInRect:rect];
                                [tint setFill];
                                NSRectFillUsingOperation(rect, NSCompositingOperationSourceAtop);
                                return YES;
                              }];
    result.template = NO;
    return result;
}

NSImageView *VRIconView(NSString *symbol, CGFloat pointSize, NSColor *tint, CGFloat size) {
    NSImageView *v = [NSImageView imageViewWithImage:VRIcon(symbol, pointSize, tint)];
    v.imageScaling = NSImageScaleNone;
    [v.widthAnchor constraintEqualToConstant:size].active = YES;
    [v.heightAnchor constraintEqualToConstant:size].active = YES;
    [v setAccessibilityElement:NO];
    return v;
}

NSString *VRActorSymbol(NSString *kind) {
    return @{
        @"player" : @"figure.walk",
        @"controller" : @"figure.walk",
        @"entity" : @"cube.transparent",
        @"crystal" : @"diamond.fill",
        @"rock" : @"hexagon.fill",
        @"tree" : @"leaf.fill",
        @"lamp" : @"lightbulb.fill",
        @"portal" : @"arrow.left.arrow.right",
        @"gate" : @"flag.checkered",
        @"platform" : @"square.2.layers.3d",
        @"hazard" : @"bolt.fill"
    }[kind]
               ?: @"cube";
}

NSColor *VRActorColor(NSString *kind) {
    NSDictionary *colors = @{
        @"player" : @0xf4bc78,
        @"mesh" : @0x88b4de,
        @"crystal" : @0x75d9dc,
        @"rock" : @0xa2afbf,
        @"tree" : @0x8bc59f,
        @"lamp" : @0xe5c574,
        @"portal" : @0xa6c9ef,
        @"gate" : @0xbaabed,
        @"platform" : @0xa1b7d5,
        @"hazard" : @0xe29591
    };
    return VRColor([(colors[kind] ?: @0xb5bfcd) unsignedIntValue]);
}

// Artwork is inside the signed executable, so the portable helper can run from any directory.
static NSImage *actorAtlas(void) {
    static NSImage *image;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
      unsigned long bytes = 0;
      const uint8_t *data = getsectiondata(&_mh_execute_header, "__TEXT", "__vractors", &bytes);
      if (data && bytes)
          image = [[NSImage alloc] initWithData:[NSData dataWithBytesNoCopy:(void *)data
                                                                     length:bytes
                                                               freeWhenDone:NO]];
    });
    return image;
}

@implementation VRActionButton {
    NSTrackingArea *_tracking;
    BOOL _hover;
}

+ (instancetype)button:(NSString *)title
                symbol:(NSString *)symbol
                 style:(VRButtonStyle)style
                target:(id)target
                action:(SEL)action {
    VRActionButton *b = [[self alloc] initWithFrame:NSZeroRect];
    b.title = title;
    b.symbol = symbol;
    b.style = style;
    b.bordered = NO;
    b.font = [NSFont systemFontOfSize:12 weight:NSFontWeightMedium];
    b.target = target;
    b.action = action;
    b.focusRingType = NSFocusRingTypeExterior;
    [b setButtonType:NSButtonTypeMomentaryPushIn];
    return b;
}

- (void)setTitle:(NSString *)title {
    [super setTitle:title];
    [self invalidateIntrinsicContentSize];
    self.needsDisplay = YES;
}
- (void)setEnabled:(BOOL)enabled {
    [super setEnabled:enabled];
    self.needsDisplay = YES;
}
- (void)setSymbol:(NSString *)symbol {
    _symbol = [symbol copy];
    [self invalidateIntrinsicContentSize];
    self.needsDisplay = YES;
}
- (void)setStyle:(VRButtonStyle)style {
    _style = style;
    [self invalidateIntrinsicContentSize];
    self.needsDisplay = YES;
}
- (void)setSymbolColor:(NSColor *)color {
    _symbolColor = color;
    self.needsDisplay = YES;
}
- (void)setSelected:(BOOL)selected {
    _selected = selected;
    self.state = selected ? NSControlStateValueOn : NSControlStateValueOff;
    [self setAccessibilityValue:@(selected)];
    self.needsDisplay = YES;
}
- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if (_tracking)
        [self removeTrackingArea:_tracking];
    _tracking = [[NSTrackingArea alloc]
        initWithRect:self.bounds
             options:NSTrackingMouseEnteredAndExited | NSTrackingActiveInActiveApp | NSTrackingInVisibleRect
               owner:self
            userInfo:nil];
    [self addTrackingArea:_tracking];
}
- (void)mouseEntered:(NSEvent *)event {
    _hover = YES;
    self.needsDisplay = YES;
}
- (void)mouseExited:(NSEvent *)event {
    _hover = NO;
    self.needsDisplay = YES;
}
- (NSSize)intrinsicContentSize {
    if (_style == VRAssetButton)
        return NSMakeSize(65, 78);
    CGFloat text = [self.title sizeWithAttributes:@{NSFontAttributeName : self.font}].width;
    CGFloat glyph = _symbol.length ? 15 : 0;
    CGFloat gap = text && glyph ? 6 : 0;
    CGFloat pad = _style == VRSubtleButton ? 6 : 10;
    return NSMakeSize(ceil(text + glyph + gap + pad * 2), _style == VRDockTab ? 31 : 29);
}
- (void)drawRect:(NSRect)dirtyRect {
    NSRect rect = NSInsetRect(self.bounds, .5, .5);
    BOOL hover = self.enabled && (_hover || self.highlighted);
    NSColor *ink = VRText(), *bg = nil, *border = nil;
    switch (_style) {
    case VRToolButton:
        if (hover)
            bg = VRColor(0x393e47);
        break;
    case VRSubtleButton:
        bg = VRColor(hover ? 0x383f48 : 0x2b3037);
        break;
    case VRPrimaryButton:
        bg = VRColor(hover ? 0x629eea : 0x4384d3);
        ink = NSColor.whiteColor;
        break;
    case VRPlayButton:
        bg = VRColor(hover ? 0x344e40 : 0x283e32);
        ink = VRColor(0xa1e8b7);
        break;
    case VRStopButton:
        bg = VRColor(hover ? 0x654047 : 0x4c3036);
        ink = VRColor(0xffb2b5);
        break;
    case VRDockTab:
        bg = _selected ? VRColor(0x2a333e) : hover ? VRColor(0x2a2f37) : nil;
        ink = _selected ? VRColor(0xafcefa) : VRMuted();
        break;
    case VRAssetButton:
        bg = VRColor(0x2b3038);
        border = VRColor(_selected ? 0x83b8fa : hover ? 0x647081 : 0x3c424d);
        break;
    }
    if (!self.enabled) {
        bg = bg ? [bg colorWithAlphaComponent:.45] : nil;
        ink = VRColor(0x747e8b);
    }
    NSBezierPath *surface = [NSBezierPath bezierPathWithRoundedRect:rect xRadius:4 yRadius:4];
    if (bg) {
        [bg setFill];
        [surface fill];
    }
    if (border) {
        [border setStroke];
        [surface stroke];
    }
    if (_selected && _style == VRDockTab) {
        [VRBlue() setFill];
        NSRectFill(NSMakeRect(4, NSMaxY(rect) - 2, NSWidth(rect) - 8, 2));
    }
    NSDictionary *style = @{NSFontAttributeName : self.font, NSForegroundColorAttributeName : ink};
    NSSize ts = [self.title sizeWithAttributes:style];
    NSColor *iconTint = self.enabled ? (_symbolColor ?: ink) : ink;
    NSImage *glyph = _symbol.length ? VRIcon(_symbol, _style == VRAssetButton ? 18 : 13, iconTint) : nil;
    if (_style == VRAssetButton) {
        CGFloat labelHeight = 21;
        NSRect preview = NSMakeRect(NSMinX(rect) + 3, NSMinY(rect) + 2, NSWidth(rect) - 6,
                                    NSHeight(rect) - labelHeight - 3);
        NSImage *atlas = actorAtlas();
        if (atlas && self.previewIndex >= 0 && self.previewIndex < 7) {
            CGFloat ratio = MIN(NSWidth(preview) / 80.0, NSHeight(preview) / 60.0);
            NSRect art =
                NSMakeRect(round(NSMidX(preview) - 40 * ratio), NSMinY(preview), 80 * ratio, 60 * ratio);
            [atlas drawInRect:art
                      fromRect:NSMakeRect(self.previewIndex * 80, 0, 80, 60)
                     operation:NSCompositingOperationSourceOver
                      fraction:1
                respectFlipped:YES
                         hints:@{NSImageHintInterpolation : @(NSImageInterpolationHigh)}];
        } else {
            NSRect art =
                NSMakeRect(NSMidX(preview) - glyph.size.width / 2, NSMidY(preview) - glyph.size.height / 2,
                           glyph.size.width, glyph.size.height);
            [glyph drawInRect:art
                      fromRect:NSZeroRect
                     operation:NSCompositingOperationSourceOver
                      fraction:1
                respectFlipped:YES
                         hints:nil];
        }
        NSRect footer =
            NSMakeRect(NSMinX(rect) + 2, NSMaxY(rect) - labelHeight, NSWidth(rect) - 4, labelHeight - 2);
        [VRColor(_selected ? 0x31455a : 0x252a32) setFill];
        NSRectFill(footer);
        [self.title drawAtPoint:NSMakePoint(round(NSMidX(rect) - ts.width / 2),
                                            round(NSMidY(footer) - ts.height / 2))
                 withAttributes:style];
        return;
    }
    CGFloat middle = NSMidY(rect), gap = glyph && ts.width ? 6 : 0, gw = glyph ? 15 : 0;
    CGFloat x = round(NSMidX(rect) - (gw + gap + ts.width) / 2);
    if (glyph) {
        NSRect gr = NSMakeRect(x + (gw - glyph.size.width) / 2, round(middle - glyph.size.height / 2),
                               glyph.size.width, glyph.size.height);
        [glyph drawInRect:gr
                  fromRect:NSZeroRect
                 operation:NSCompositingOperationSourceOver
                  fraction:1
            respectFlipped:YES
                     hints:nil];
    }
    [self.title drawAtPoint:NSMakePoint(x + gw + gap, round(middle - ts.height / 2)) withAttributes:style];
}
@end
