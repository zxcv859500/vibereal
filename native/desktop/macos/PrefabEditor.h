#import "BehaviorForms.h"

FOUNDATION_EXPORT NSDictionary *VRPrefabEmptyBindings(void);
FOUNDATION_EXPORT NSDictionary *VRPrefabEditorScene(NSDictionary *definition, NSArray *assets);
FOUNDATION_EXPORT NSString *VRPrefabValueLabel(id value);

@interface VRPrefabCaptureEditor : VRBehaviorWindow
- (void)setProposedName:(NSString *)name;
- (instancetype)initWithScene:(NSDictionary *)scene root:(NSString *)root owners:(NSDictionary *)owners levelID:(NSString *)levelID;
@end

@interface VRPrefabVariantNameEditor : VRBehaviorWindow
- (instancetype)initWithProposedName:(NSString *)name;
@end

@interface VRPrefabBindingsEditor : VRBehaviorWindow
- (instancetype)initWithDefinition:(NSDictionary *)definition bindings:(NSDictionary *)bindings
                           options:(NSDictionary *)options levels:(NSArray *)levels levelID:(NSString *)levelID
                         placement:(BOOL)placement legacy:(BOOL)legacy;
@end

@interface VRPrefabObjectEditor : VRBehaviorWindow
- (instancetype)initWithObject:(NSDictionary *)object definition:(NSDictionary *)definition assets:(NSArray *)assets catalog:(NSDictionary *)catalog;
@end

@interface VRPrefabInputEditor : VRBehaviorWindow
- (instancetype)initWithInput:(NSDictionary *)input kind:(NSString *)kind catalog:(NSDictionary *)catalog;
@end

@interface VRPrefabEditor : VRBehaviorWindow
@property(nonatomic,readonly) NSArray *instanceBindings;
@property(nonatomic,readonly) NSArray *upgradeLegacyLevels;
- (instancetype)initWithDefinition:(NSDictionary *)definition scene:(NSDictionary *)scene catalog:(NSDictionary *)catalog
                  projectFunctions:(NSArray *)projectFunctions instances:(NSArray *)instances usage:(NSArray *)usage
                    bindingOptions:(NSDictionary *)bindingOptions levels:(NSArray *)levels;
@end

@interface VRPrefabOverridesEditor : VRBehaviorWindow
- (instancetype)initWithInstance:(NSDictionary *)instance definition:(NSDictionary *)definition;
@end

@interface VRPrefabOperationEditor : VRBehaviorWindow
- (instancetype)initWithTitle:(NSString *)title message:(NSString *)message command:(NSDictionary *)command
                       usage:(NSArray *)usage allowUnpack:(BOOL)allowUnpack;
@end
