#import "ProjectSaveDraft.h"
#import <CoreFoundation/CoreFoundation.h>
#include "../shared/project_save_model.hpp"

namespace {
std::string bytes(NSString *s){NSData *d=[s dataUsingEncoding:NSUTF8StringEncoding allowLossyConversion:NO];if(!d)throw std::runtime_error("완성되지 않은 Unicode 문자가 있습니다.");if(!d.length)return {};return std::string((const char *)d.bytes,d.length);}
NSString *string(const std::string &s){return [[NSString alloc] initWithBytes:s.data() length:s.size() encoding:NSUTF8StringEncoding] ?: @"응답을 읽을 수 없습니다.";}
projectsave::Json json(id value){NSData *d=[NSJSONSerialization dataWithJSONObject:value options:NSJSONWritingFragmentsAllowed error:nil];if(!d)throw std::runtime_error("세이브 설정 응답을 읽을 수 없습니다.");return projectsave::Json::parse((const char *)d.bytes,(const char *)d.bytes+d.length);}
id object(const projectsave::Json &value){const auto s=value.dump();NSData *d=[NSData dataWithBytes:s.data() length:s.size()];return [NSJSONSerialization JSONObjectWithData:d options:NSJSONReadingFragmentsAllowed error:nil];}
BOOL integral(id value){return [value isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)value)!=CFBooleanGetTypeID()&&!CFNumberIsFloatType((__bridge CFNumberRef)value);}
uint32_t version(NSString *raw){
    const auto value=bytes(raw);uint32_t result=0;if(value.empty())throw std::runtime_error("세이브 데이터 버전을 입력하세요.");
    for(unsigned char c:value){if(c<'0'||c>'9')throw std::runtime_error("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.");const unsigned digit=c-'0';if(result>(UINT32_MAX-digit)/10)throw std::runtime_error("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.");result=result*10+digit;}
    if(result==0)throw std::runtime_error("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.");return result;
}
BOOL validHostSaveNumbers(NSDictionary *state){
    id saved=state[@"projectSave"];if(![saved isKindOfClass:NSDictionary.class])return NO;
    id support=[saved[@"support"] isKindOfClass:NSDictionary.class]?saved[@"support"]:nil;if(!support)return NO;
    for(NSString *key in @[@"dataVersion"])if(!integral(saved[key]))return NO;
    for(NSString *key in @[@"fileFormat",@"settingsVersion",@"manualSlots",@"automaticSlots",@"maxDataVersion"])if(!integral(support[key]))return NO;
    return YES;
}
}

@implementation VRProjectSaveDraft { projectsave::Draft _draft; }
- (instancetype)initWithState:(NSDictionary *)state{if((self=[super init]))[self receive:state];return self;}
- (NSString *)gameId{return string(_draft.gameId());}
- (NSString *)dataVersion{return string(std::to_string(_draft.dataVersion));}
- (NSString *)migrationJSON{return string(_draft.migrationJSON);}
- (NSString *)migrationError{return string(_draft.migrationError());}
- (NSString *)message{return string(_draft.message);}
- (NSString *)savedMessage{return string(_draft.savedMessage());}
- (BOOL)configured{return _draft.configured();}
- (BOOL)saveEnabled{return _draft.saveEnabled;}
- (BOOL)pending{return _draft.pending();}
- (BOOL)dirty{return _draft.dirty();}
- (BOOL)canSave{return _draft.canSave();}
- (BOOL)supported{return _draft.supported;}
- (BOOL)stale{return _draft.stale;}
- (BOOL)disconnected{return _draft.disconnected;}
- (BOOL)playing{return _draft.playing;}
- (BOOL)migrationsValid{return _draft.migrationsValid();}
- (BOOL)updateEnabled:(BOOL)enabled dataVersion:(NSString *)dataVersion migrationJSON:(NSString *)migrationJSON error:(NSString **)error{
    if(_draft.pending())return NO;
    try{_draft.saveEnabled=enabled;_draft.dataVersion=version(dataVersion);_draft.migrationJSON=bytes(migrationJSON ?: @"");_draft.message.clear();return YES;}
    catch(const std::exception &e){if(error)*error=string(e.what());_draft.fail(e.what());return NO;}
}
- (NSString *)starterMigrationJSON:(NSString **)error{
    try{return string(_draft.starterMigrationJSON());}
    catch(const std::exception &e){if(error)*error=string(e.what());return nil;}
}
- (NSDictionary *)beginFork:(BOOL)fork error:(NSString **)error{
    try{const auto id=bytes([@"save_" stringByAppendingString:NSUUID.UUID.UUIDString.lowercaseString]);return object(fork?_draft.beginFork(id):_draft.beginSet(id));}
    catch(const std::exception &e){if(error)*error=string(e.what());return nil;}
}
- (void)reloadSaved{_draft.reload();}
- (void)fail:(NSString *)message{try{_draft.fail(bytes(message ?: @"세이브 설정을 저장하지 못했습니다."));}catch(...){_draft.fail("세이브 설정을 저장하지 못했습니다.");}}
- (BOOL)receive:(NSDictionary *)packet{
    try{
        if([packet[@"type"] isEqual:@"state"]&&!validHostSaveNumbers(packet))return _draft.receive({{"type","state"}});
        return _draft.receive(json(packet));
    }catch(const std::exception &e){_draft.supported=false;_draft.stale=true;_draft.fail(e.what());return NO;}
}
@end
