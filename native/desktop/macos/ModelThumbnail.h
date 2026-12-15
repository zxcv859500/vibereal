#import <Cocoa/Cocoa.h>

FOUNDATION_EXPORT NSBitmapImageRep *VRModelThumbnail(NSDictionary *mesh, NSDictionary *material,
                                                     BOOL (^cancelled)(void));
