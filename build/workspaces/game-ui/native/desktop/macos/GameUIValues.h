#import <Foundation/Foundation.h>
FOUNDATION_EXPORT NSNumber *VRGameUIBoolean(BOOL value);
FOUNDATION_EXPORT NSString *VRGameUINumberText(NSNumber *value);
FOUNDATION_EXPORT NSNumber *VRGameUIParseNumber(NSString *text, double low, double high, BOOL integer);
