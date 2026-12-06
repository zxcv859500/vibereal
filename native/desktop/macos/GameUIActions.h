#import <Foundation/Foundation.h>

// Revision-bound public authoring contexts, never flattened runtime symbols.
FOUNDATION_EXPORT NSDictionary *VRGameUIActionContext(NSDictionary *host, NSDictionary *screen, NSString *revision, NSString **error);
FOUNDATION_EXPORT NSString *VRGameUIConnectionError(id connection, NSDictionary *context);
FOUNDATION_EXPORT NSDictionary *VRGameUIConnectionDraft(id connection, NSInteger currentVersion, BOOL optIn, NSDictionary *context, NSString **error);
FOUNDATION_EXPORT NSString *VRGameUIScreenActionsError(NSDictionary *screen, NSDictionary *host, NSString *revision);
FOUNDATION_EXPORT NSString *VRGameUIConnectionSummary(NSDictionary *connection);
