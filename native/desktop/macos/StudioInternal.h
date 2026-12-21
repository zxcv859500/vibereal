#import "Studio.h"
#import "Viewport.h"
#import "HostBridge.h"
#import "WorkspaceChrome.h"
#import "ProjectAssets.h"
#import "ProjectLevels.h"
#import "BehaviorForms.h"
#import "ProjectPrefabs.h"
#import "PrefabEditor.h"
#import "GameUISupport.h"
#import "GameUIDesigner.h"
#import "GraphicsRecovery.h"
#import "ProjectReleaseEditor.h"
#import "ProjectSaveEditor.h"
#import "SavegameSlotsEditor.h"
#import "ProjectGenerationsEditor.h"

@interface Studio () {
    NSWindow *_window, *_documentWindow;
    NSTextField *_prefStatus;
    NSDictionary *_prefControls;
    HostBridge *_host;
    NSMutableArray<NSString *> *_pendingAssociatedProjects;
    VRViewport *_viewport;
    VRGraphicsRecovery *_graphicsRecovery;
    NSOutlineView *_tree;
    NSSearchField *_filter;
    NSArray *_visibleObjects;
    NSDictionary *_worldItem;
    NSDictionary *_outlinerNodesByID;
    NSDictionary *_outlinerParentByID;
    NSMutableSet<NSString *> *_expandedOutlinerIDs;
    NSString *_outlinerQuery;
    NSUInteger _matchingOutlinerCount;
    BOOL _outlinerInitialized, _worldRowVisible;
    NSTextField *_count, *_emptyFilter, *_providerLabel;
    NSView *_drawer, *_console;
    NSLayoutConstraint *_dockHeight, *_drawerHeight;
    NSLayoutConstraint *_workspaceRightWidth, *_workspaceOutlinerHeight;
    CGFloat _workspaceConsoleDockHeight, _workspaceDrawerDockHeight, _workspaceLevelsDockHeight;
    NSView *_workspaceDockDivider;
    NSSegmentedControl *_assetSource;
    VRProjectAssets *_projectAssets;
    VRProjectLevels *_levelList;
    VRProjectPrefabs *_prefabList;
    NSArray *_prefabs,*_prefabInstances,*_prefabUsage,*_prefabSpawnUsage;NSDictionary *_prefabOwners,*_prefabBindingOptions;
    VRBehaviorWindow *_prefabEditor;
    NSString *_prefabRevision,*_prefabLevel;NSDictionary *_prefabRequest,*_prefabSnapshot;
    NSPopUpButton *_levelSwitch;
    NSButton *_newLevel, *_playGame;
    NSArray *_levels;
    NSDictionary *_assetUsage;
    NSDictionary *_assetDedup;
    NSArray *_assetSourceIDs;
    NSString *_activeLevel, *_editLevel, *_startLevel, *_projectName, *_savedEditingLevel, *_savedSelection;
    NSInteger _projectFormat;
    BOOL _selectAddedGate;
    NSDictionary *_gameUIAvailability;
    NSDictionary *_gameUIState;
    VRGameUIDesigner *_gameUIDesigner;
    VRProjectReleaseEditor *_releaseEditor;
    NSDictionary *_releaseState;
    VRProjectSaveEditor *_saveEditor;
    NSDictionary *_saveState;
    VRSavegameSlotsEditor *_savegameSlotsEditor;
    NSDictionary *_savegameSlotsState;
    VRProjectGenerationsEditor *_projectGenerationsEditor;
    NSDictionary *_projectGenerationsState;
    NSView *_builtinAssets;
    NSButton *_importAsset;
    NSString *_placingAssetID;
    BOOL _importingAsset;
    VRActionButton *_drawerTab, *_consoleTab, *_place;
    NSMutableArray *_assetTiles, *_suggestions;
    NSPopUpButton *_projection, *_shading;
    NSString *_chosenKind;
    NSInteger _dock;
    NSTextField *_prompt, *_status, *_sceneTitle, *_score, *_engineLabel;
    NSButton *_play, *_submit, *_undo, *_redo, *_add, *_applyDetails;
    NSStackView *_inspector;
    NSDictionary *_scene, *_settings, *_current;
    NSMutableDictionary *_fields;
    NSString *_selection, *_backend, *_desiredBackend, *_gpuError;
    NSString *_projectFilePath, *_projectFolderPath;
    NSArray *_recentProjects;
    NSMenu *_recentProjectsMenu;
    NSString *_savegameFrameAckRequestID, *_savegameFrameAckVisitEpoch;
    NSNumber *_savegameFrameAckResourceRevision;
    BOOL _smoke, _playing, _reloading, _connectionFailed, _terminating, _recoveryHostReady, _editorHostReady;
    NSInteger _qa, _beforeCount;
    NSString *_qaAssetPath;
    NSDictionary *_componentCatalog, *_behaviorSource, *_runtimeLogic;
    NSArray *_runtimeRuleTrace,*_runtimeFunctionTrace,*_runtimeComponentTrace;
    BOOL _runtimeFunctionTraceTruncated;
    NSUInteger _runtimeFunctionTraceOmitted;
    BOOL _runtimeComponentTraceTruncated;
    NSUInteger _runtimeComponentTraceOmitted;
    NSDictionary *_runtimeDebuggerTrace;
    NSArray *_runtimeBreakpoints;
    int64_t _runtimeDebuggerSequence;
    VRBehaviorWindow *_behaviorEditor;
    NSString *_behaviorMode, *_behaviorTarget, *_behaviorLevel,*_projectRevision,*_behaviorRevision;
    NSArray *_projectFunctions,*_projectFunctionUsage,*_behaviorSubmittedFunctions,*_componentTypes;
    NSWindow *_runtimeLogicWindow;
    NSTextView *_runtimeLogicText;
    NSTextField *_runtimeBreakpointField;
}
- (void)showDock:(NSInteger)mode;
- (void)status:(NSString *)text;
- (void)reviewAIPlan:(NSDictionary *)packet;
- (BOOL)allowGameAction:(NSString *)type;
- (void)send:(NSString *)type;
- (void)acknowledgeSavegameFrameIfNeeded:(NSDictionary *)frame;
- (void)refreshRecentProjectsMenu;
- (void)saveProject:(id)sender;
- (void)saveProjectAs:(id)sender;
- (void)openRecentProject:(NSMenuItem *)item;
- (void)select:(NSString *)key;
- (void)changeAssetSource:(id)sender;
- (void)sendAssetCommand:(NSDictionary *)command;
- (NSPopUpButton *)popup:(NSArray *)labels keys:(NSArray *)keys value:(NSString *)value;
@end

@interface Studio (ReleaseEditing)
- (void)showReleaseSettings:(id)sender;
- (void)receiveReleasePacket:(NSDictionary *)packet;
@end

@interface Studio (SaveEditing)
- (void)showSaveSettings:(id)sender;
- (void)receiveSavePacket:(NSDictionary *)packet;
@end

@interface Studio (SavegameSlotsEditing)
- (void)showSavegameSlots:(id)sender;
- (void)receiveSavegameSlotsPacket:(NSDictionary *)packet;
@end

@interface Studio (ProjectGenerationsEditing)
- (void)showProjectGenerations:(id)sender;
- (void)receiveProjectGenerationsPacket:(NSDictionary *)packet;
@end

@interface Studio (GameUIEditing)
- (void)showGameUI:(id)sender;
- (void)receiveGameUIPacket:(NSDictionary *)packet;
@end

@interface Studio (BehaviorEditing)
- (void)editComponents:(id)sender;
- (void)editLogic:(id)sender;
- (void)addEntity:(id)sender;
- (void)convertPlayer:(id)sender;
- (void)showRuntimeVariables:(id)sender;
- (void)receiveBehaviorPacket:(NSDictionary *)packet;
@end

@interface Studio (LevelWorkspace)
- (void)installWorkspace;
- (VRActionButton *)action:(NSString *)title symbol:(NSString *)symbol style:(VRButtonStyle)style
                     target:(SEL)action hint:(NSString *)hint;
@end

@interface Studio (LevelEditing)
- (void)refreshLevelSwitch;
- (void)chooseLevel:(NSPopUpButton *)sender;
- (void)showLevels:(id)sender;
- (void)newLevel:(id)sender;
- (void)renameProject:(id)sender;
- (void)playGame:(id)sender;
- (void)manageLevel:(NSString *)command levelID:(NSString *)levelID;
- (void)addPortalControlsForGate:(NSDictionary *)gate;
@end

@interface Studio (NativeExport)
- (void)exportNative:(id)sender;
@end

@interface Studio (PrefabEditing)
- (void)showPrefabs:(id)sender;
- (void)capturePrefab:(id)sender;
- (void)managePrefab:(NSString *)command prefabID:(NSString *)prefabID;
- (void)editSelectedPrefab:(id)sender;
- (void)bindSelectedPrefab:(id)sender;
- (void)revertSelectedPrefab:(id)sender;
- (void)applySelectedPrefab:(id)sender;
- (void)unpackSelectedPrefab:(id)sender;
- (void)addPrefabInspector;
- (void)receivePrefabPacket:(NSDictionary *)packet;
@end
