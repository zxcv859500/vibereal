#import <Cocoa/Cocoa.h>

FOUNDATION_EXPORT NSBitmapImageRep *VRModelThumbnail(NSDictionary *mesh, NSString *texturePNG, NSString *uvOrigin,
                                                     BOOL (^cancelled)(void));
