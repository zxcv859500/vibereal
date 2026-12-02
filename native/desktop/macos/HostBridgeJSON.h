#import <Foundation/Foundation.h>
// Reject duplicate object keys (including escaped aliases) before Foundation parses JSON.
BOOL VRUniqueJSONKeys(NSData *data);
// Immutable bounded snapshot. Cost is a conservative UTF-8 JSON wire budget.
id VRJSONSnapshot(id value, NSUInteger *cost, NSUInteger limit);
