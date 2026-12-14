#import "ProjectReleaseDraft.h"
#import <CoreFoundation/CoreFoundation.h>
#include "../shared/project_release_model.hpp"
#include "../shared/player_window_settings.hpp"
namespace {
std::string bytes(NSString *s){NSData *d=[s dataUsingEncoding:NSUTF8StringEncoding allowLossyConversion:NO];if(!d)throw std::runtime_error("완성되지 않은 Unicode 문자가 있습니다.");return std::string((const char *)d.bytes,d.length);}
NSString *string(const std::string &s){return [[NSString alloc] initWithBytes:s.data() length:s.size() encoding:NSUTF8StringEncoding] ?: @"응답을 읽을 수 없습니다.";}
projectrelease::Json json(id value){NSData *d=[NSJSONSerialization dataWithJSONObject:value options:NSJSONWritingFragmentsAllowed error:nil];if(!d)throw std::runtime_error("배포 설정을 읽을 수 없습니다.");return projectrelease::Json::parse((const char *)d.bytes,(const char *)d.bytes+d.length);}
id object(const projectrelease::Json &value){const auto s=value.dump();NSData *d=[NSData dataWithBytes:s.data() length:s.size()];return [NSJSONSerialization JSONObjectWithData:d options:NSJSONReadingFragmentsAllowed error:nil];}
BOOL integral(id v){return [v isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)v)!=CFBooleanGetTypeID()&&!CFNumberIsFloatType((__bridge CFNumberRef)v);}
}
@implementation VRProjectReleaseDraft { projectrelease::Draft _draft; }
- (instancetype)initWithState:(NSDictionary *)state {if((self=[super init]))[self receive:state];return self;}
- (NSString *)title{return string(_draft.title);}
- (NSString *)versionString{return string(_draft.versionString);}
- (NSString *)buildText{return string(_draft.buildText);}
- (NSUInteger)windowPreset{return _draft.windowPreset;}
- (NSUInteger)windowMode{return _draft.windowMode;}
- (NSUInteger)graphicsQuality{return _draft.graphicsQuality;}
- (NSString *)interactionKey{return string(_draft.interactionKey);}
- (NSString *)saveLocation{return string(_draft.saveLocation);}
- (NSString *)iconAction{return string(_draft.iconAction);}
- (NSString *)iconPath{return string(_draft.iconPath);}
- (NSString *)message{return string(_draft.message);}
- (NSDictionary *)saved{return object(_draft.saved());}
- (BOOL)pending{return _draft.pending();}
- (BOOL)dirty{return _draft.dirty();}
- (BOOL)canSave{return _draft.canSave();}
- (BOOL)disconnected{return _draft.disconnected;}
- (BOOL)stale{return _draft.stale;}
- (BOOL)supported{return _draft.supported;}
- (BOOL)playing{return _draft.playing;}
- (BOOL)updateTitle:(NSString *)title version:(NSString *)version build:(NSString *)build {
    if(_draft.pending())return NO;
    try{auto a=bytes(title),b=bytes(version),c=bytes(build);_draft.title=std::move(a);_draft.versionString=std::move(b);_draft.buildText=std::move(c);return YES;}
    catch(const std::exception &e){_draft.fail(e.what());return NO;}
}
- (BOOL)updateWindowPreset:(NSUInteger)preset {if(_draft.pending()||preset>=VRPlayerWindowPresetCount)return NO;_draft.windowPreset=(uint32_t)preset;return YES;}
- (BOOL)updateWindowMode:(NSUInteger)mode {if(_draft.pending()||!vrPlayerWindowValidMode((uint32_t)mode))return NO;_draft.windowMode=(uint32_t)mode;return YES;}
- (BOOL)updateGraphicsQuality:(NSUInteger)quality {if(_draft.pending()||!vrPlayerGraphicsQualityValid((uint32_t)quality))return NO;_draft.graphicsQuality=(uint32_t)quality;return YES;}
- (BOOL)updateInteractionKey:(NSString *)code {if(_draft.pending())return NO;try{auto value=bytes(code);if(!interactionkey::valid(value))return NO;_draft.interactionKey=std::move(value);return YES;}catch(...){return NO;}}
- (BOOL)updateSaveLocation:(NSString *)location {if(_draft.pending())return NO;try{return _draft.updateSaveLocation(bytes(location));}catch(...){return NO;}}
- (void)restoreDefaults{_draft.defaults();}
- (void)removeIcon{_draft.removeIcon();}
- (BOOL)chooseIcon:(NSString *)path error:(NSString **)error{try{_draft.chooseIcon(bytes(path));return YES;}catch(const std::exception &e){if(error)*error=string(e.what());return NO;}}
- (void)reloadSaved{_draft.reload();}
- (NSDictionary *)begin:(NSString **)error{try{return object(_draft.begin(bytes([@"release_" stringByAppendingString:NSUUID.UUID.UUIDString])));}catch(const std::exception &e){if(error)*error=string(e.what());return nil;}}
- (void)fail:(NSString *)message{_draft.fail(bytes(message ?: @"저장하지 못했습니다."));}
- (BOOL)receive:(NSDictionary *)packet {
    try{
        // NSJSONSerialization can serialize floating1.0 as1. Check host integer
        // types before that bridge so it cannot repair malformed state metadata.
        if([packet[@"type"] isEqual:@"state"]){
            id release=packet[@"gameRelease"];id icon=[release isKindOfClass:NSDictionary.class]?release[@"icon"]:nil;id support=[release isKindOfClass:NSDictionary.class]?release[@"support"]:nil;id preset=[release isKindOfClass:NSDictionary.class]?release[@"windowPreset"]:nil;id mode=[release isKindOfClass:NSDictionary.class]?release[@"windowMode"]:nil;id quality=[release isKindOfClass:NSDictionary.class]?release[@"graphicsQuality"]:nil;id interactionKey=[release isKindOfClass:NSDictionary.class]?release[@"interactionKey"]:nil;id saveLocation=[release isKindOfClass:NSDictionary.class]?release[@"saveLocation"]:nil;
            if(![release isKindOfClass:NSDictionary.class]||!integral(release[@"build"])||![icon isKindOfClass:NSDictionary.class]||!integral(icon[@"width"])||!integral(icon[@"height"])||!integral(icon[@"bytes"])||![support isKindOfClass:NSDictionary.class]||!integral(support[@"fileFormat"]))return _draft.receive({{"type","state"}});
            if(preset&&!integral(preset))return _draft.receive({{"type","state"}});
            if(mode&&!integral(mode))return _draft.receive({{"type","state"}});
            if(quality&&!integral(quality))return _draft.receive({{"type","state"}});
            if(interactionKey&&![interactionKey isKindOfClass:NSString.class])return _draft.receive({{"type","state"}});
            if(saveLocation&&![saveLocation isKindOfClass:NSString.class])return _draft.receive({{"type","state"}});
        }
        return _draft.receive(json(packet));
    }catch(const std::exception &e){_draft.supported=false;_draft.stale=true;_draft.fail(e.what());return NO;}
}
@end
