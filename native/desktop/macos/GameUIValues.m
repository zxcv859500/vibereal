#import "GameUIValues.h"
#include <math.h>
NSNumber *VRGameUIBoolean(BOOL value) { return value ? @YES : @NO; }
NSString *VRGameUINumberText(NSNumber *value) { return [NSString stringWithFormat:@"%.17g",value.doubleValue]; }
NSNumber *VRGameUIParseNumber(NSString *text, double low, double high, BOOL integer) {
    NSScanner *scanner=[NSScanner scannerWithString:text]; scanner.locale=[NSLocale localeWithLocaleIdentifier:@"en_US_POSIX"]; double n;
    if(![scanner scanDouble:&n] || !scanner.isAtEnd || !isfinite(n) || n<low || n>high || (integer && floor(n)!=n))return nil;
    return @(n);
}
