#import <Cocoa/Cocoa.h>
@class VRExpressionInput;

// Metadata-backed native fields shared by component and behavior editors.
// The controls keep authoring values; no JSON text editor is exposed.
@interface VRBehaviorForm : NSStackView
@property(nonatomic,copy) void (^changed)(NSString *key);
- (instancetype)initWithFields:(NSArray *)fields values:(NSDictionary *)values
                        scene:(NSDictionary *)scene levels:(NSArray *)levels variables:(NSArray *)variables;
- (instancetype)initWithFields:(NSArray *)fields values:(NSDictionary *)values
                        scene:(NSDictionary *)scene levels:(NSArray *)levels variables:(NSArray *)variables
            expressionContext:(NSDictionary *)context;
- (NSDictionary *)valuesWithError:(NSString **)error;
- (NSDictionary *)draftValuesWithError:(NSString **)error;
- (NSControl *)controlForKey:(NSString *)key;
- (VRExpressionInput *)expressionForKey:(NSString *)key;
@end

@interface VRBehaviorWindow : NSWindowController
@property(nonatomic,readonly) NSStackView *body;
@property(nonatomic,copy) NSString *(^submit)(NSDictionary *value);
@property(nonatomic,readonly) BOOL pending;
@property(nonatomic,readonly) NSDictionary *submittedValue;
- (instancetype)initWithTitle:(NSString *)title size:(NSSize)size;
- (NSDictionary *)draftWithError:(NSString **)error;
- (void)showError:(NSString *)message;
- (void)finish;
- (void)applyDraft:(id)sender;
@end

FOUNDATION_EXPORT NSPopUpButton *VRBehaviorChoices(NSArray *options, id selected);
FOUNDATION_EXPORT NSArray *VRBehaviorActorChoices(NSDictionary *scene);
FOUNDATION_EXPORT NSString *VRVariableReference(NSDictionary *variable);
FOUNDATION_EXPORT NSDictionary *VRReferencedVariable(NSArray *variables, NSString *reference);
FOUNDATION_EXPORT NSDictionary *VRBehaviorDescriptor(NSArray *catalog, NSString *identifier);
FOUNDATION_EXPORT id VRBehaviorCopy(id object);
FOUNDATION_EXPORT NSString *VRBehaviorID(NSString *prefix);
FOUNDATION_EXPORT NSButton *VRBehaviorButton(NSString *title, id target, SEL action);
FOUNDATION_EXPORT NSScrollView *VRBehaviorScroll(NSView *document);
