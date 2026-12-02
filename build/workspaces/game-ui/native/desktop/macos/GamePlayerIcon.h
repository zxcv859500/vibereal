#pragma once
#import <Foundation/Foundation.h>
#import <ImageIO/ImageIO.h>
#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <stdint.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

// Pure startup parsing/file/image validation: this helper never creates NSApp.
// Omitted arguments keep standalone diagnostics on their existing default icon.
static inline BOOL VRGamePlayerIconArgument(NSArray<NSString *> *arguments, NSString **path, BOOL *requested, NSString **error) {
    if(path)*path=nil;if(requested)*requested=NO;
    BOOL seen=NO;
    for(NSUInteger i=1;i<arguments.count;i++)if([arguments[i] isEqual:@"--game-icon-source"]){
        if(seen||i+1>=arguments.count||![arguments[i+1] length]||[arguments[i+1] hasPrefix:@"--"]){
            if(error)*error=@"게임 아이콘 경로 인자가 없거나 중복되었습니다.";return NO;
        }
        seen=YES;NSString *value=arguments[++i];
        unichar zero=0;NSString *nul=[NSString stringWithCharacters:&zero length:1];
        if(!value.isAbsolutePath||[value rangeOfString:nul].location!=NSNotFound||![value dataUsingEncoding:NSUTF8StringEncoding allowLossyConversion:NO]){
            if(error)*error=@"게임 아이콘에는 올바른 절대 파일 경로가 필요합니다.";return NO;
        }
        if(path)*path=value;
    }
    if(requested)*requested=seen;return YES;
}
static inline uint32_t VRGameIconBE32(const unsigned char *p){return ((uint32_t)p[0]<<24)|((uint32_t)p[1]<<16)|((uint32_t)p[2]<<8)|p[3];}
static inline BOOL VRGamePlayerIconAddPixels(uint64_t width,uint64_t height,uint64_t *total) {
    const uint64_t cap=32u<<20;
    if(!width||width>1024||!height||height>1024||!total||*total>cap)return NO;
    // Up to16-bit RGBA plus conservative256-byte row alignment. This bounds
    // decoded representation storage, not ImageIO scratch or all process RSS.
    uint64_t bytes=((width*8+255)/256)*256*height;
    if(bytes>cap-*total)return NO;*total+=bytes;return YES;
}
static inline BOOL VRGamePlayerIconSourceChecks(CGImageSourceRef source,BOOL singleImage,BOOL decode,NSString **error) {
    size_t count=CGImageSourceGetCount(source);BOOL valid=count>0&&count<=128&&(!singleImage||count==1);uint64_t pixels=0;
    NSMutableArray<NSDictionary *> *sizes=[NSMutableArray array];
    // ImageIO may retain decoded representations in its source cache even
    // after each CGImage is released. Admit the aggregate before any decode.
    for(size_t i=0;valid&&i<count;i++){
        NSDictionary *properties=CFBridgingRelease(CGImageSourceCopyPropertiesAtIndex(source,i,(__bridge CFDictionaryRef)@{(__bridge NSString *)kCGImageSourceShouldCache:@NO}));
        NSNumber *width=properties[(__bridge NSString *)kCGImagePropertyPixelWidth],*height=properties[(__bridge NSString *)kCGImagePropertyPixelHeight],*depth=properties[(__bridge NSString *)kCGImagePropertyDepth];
        valid=[width isKindOfClass:NSNumber.class]&&[height isKindOfClass:NSNumber.class]&&[depth isKindOfClass:NSNumber.class]&&depth.doubleValue>=1&&depth.doubleValue<=16&&depth.doubleValue==floor(depth.doubleValue)&&VRGamePlayerIconAddPixels(width.unsignedLongLongValue,height.unsignedLongLongValue,&pixels);
        if(valid)[sizes addObject:@{@"width":width,@"height":height}];
    }
    NSDictionary *options=@{(__bridge NSString *)kCGImageSourceShouldCacheImmediately:@YES,(__bridge NSString *)kCGImageSourceShouldAllowFloat:@NO};
    for(size_t i=0;decode&&valid&&i<count;i++){
        NSNumber *width=sizes[i][@"width"],*height=sizes[i][@"height"];
        CGImageRef image=CGImageSourceCreateImageAtIndex(source,i,(__bridge CFDictionaryRef)options);
        uint64_t reservedRow=((width.unsignedLongLongValue*8+255)/256)*256;
        valid=image&&CGImageGetWidth(image)==width.unsignedLongLongValue&&CGImageGetHeight(image)==height.unsignedLongLongValue&&CGImageGetBitsPerComponent(image)>=1&&CGImageGetBitsPerComponent(image)<=16&&CGImageGetBitsPerPixel(image)<=64&&CGImageGetBytesPerRow(image)<=reservedRow&&CGImageSourceGetStatusAtIndex(source,i)==kCGImageStatusComplete;
        if(image)CGImageRelease(image);
    }
    valid=valid&&CGImageSourceGetStatus(source)==kCGImageStatusComplete;
    if(!valid&&error)*error=@"게임 아이콘의 이미지를 끝까지 해석하지 못했습니다. 배포한 앱 전체를 다시 복사하세요.";
    return valid;
}
static inline BOOL VRGamePlayerIconCompressedTag(const unsigned char *tag) {
    const char *types[]={"icp4","icp5","icp6","ic07","ic08","ic09","ic10","ic11","ic12","ic13","ic14"};
    for(NSUInteger i=0;i<sizeof(types)/sizeof(types[0]);i++)if(!memcmp(tag,types[i],4))return YES;
    return NO;
}
static inline BOOL VRGamePlayerIconDecodes(NSData *data, NSString **error) {
    const NSUInteger cap=16u<<20;
    if(data.length<16||data.length>cap){if(error)*error=@"게임 아이콘 파일 크기를 확인하세요.";return NO;}
    const unsigned char *p=data.bytes;
    if(memcmp(p,"icns",4)||VRGameIconBE32(p+4)!=data.length){if(error)*error=@"게임 ICNS 파일 헤더가 잘못되었습니다.";return NO;}
    NSUInteger offset=8,chunks=0;NSMutableArray<NSValue *> *compressed=[NSMutableArray array];
    while(offset<data.length){
        if(++chunks>128||data.length-offset<8){if(error)*error=@"게임 ICNS 항목 수 또는 길이를 확인하세요.";return NO;}
        uint32_t size=VRGameIconBE32(p+offset+4);
        if(size<8||size>data.length-offset){if(error)*error=@"게임 ICNS 항목 길이가 잘못되었습니다.";return NO;}
        if(VRGamePlayerIconCompressedTag(p+offset))[compressed addObject:[NSValue valueWithRange:NSMakeRange(offset+8,size-8)]];
        offset+=size;
    }
    CGImageSourceRef source=CGImageSourceCreateWithData((__bridge CFDataRef)data,NULL);
    if(!source){if(error)*error=@"게임 아이콘 형식을 읽을 수 없습니다.";return NO;}
    if(!VRGamePlayerIconSourceChecks(source,NO,NO,error)){CFRelease(source);return NO;}
    // The ICNS wrapper may silently substitute a blank image for a malformed
    // compressed entry. Validate each modern PNG/JPEG2000 payload on its own.
    // Keep legacy bitmap/mask/TOC entries on the ordinary ICNS ImageIO path.
    for(NSValue *range in compressed){@autoreleasepool{
        NSData *payload=[data subdataWithRange:range.rangeValue];
        CGImageSourceRef part=CGImageSourceCreateWithData((__bridge CFDataRef)payload,NULL);
        CFStringRef type=part?CGImageSourceGetType(part):NULL;
        BOOL valid=type&&(CFEqual(type,CFSTR("public.png"))||CFEqual(type,CFSTR("public.jpeg-2000")))&&VRGamePlayerIconSourceChecks(part,YES,YES,error);
        if(part)CFRelease(part); // Release its decoded cache before next/outer source.
        if(!valid){CFRelease(source);if(error&&!*error)*error=@"게임 아이콘의 압축 이미지를 해석하지 못했습니다.";return NO;}
    }}
    BOOL valid=VRGamePlayerIconSourceChecks(source,NO,YES,error);CFRelease(source);return valid;
}

static inline NSData *VRGamePlayerIconData(NSString *path, NSString **error) {
    const off_t cap=16u<<20;const char *file=path.fileSystemRepresentation;struct stat before,opened;
    if(!file||lstat(file,&before)||!S_ISREG(before.st_mode)||before.st_size<16||before.st_size>cap){if(error)*error=@"게임 아이콘은 16 MiB 이하의 일반 ICNS 파일이어야 합니다.";return nil;}
    int fd=open(file,O_RDONLY|O_NOFOLLOW|O_NONBLOCK|O_CLOEXEC);
    if(fd<0){if(error)*error=@"게임 아이콘 파일을 열 수 없습니다.";return nil;}
    if(fstat(fd,&opened)||!S_ISREG(opened.st_mode)||before.st_dev!=opened.st_dev||before.st_ino!=opened.st_ino||opened.st_size<16||opened.st_size>cap){close(fd);if(error)*error=@"게임 아이콘 파일이 변경되었습니다.";return nil;}
    NSMutableData *data=[NSMutableData dataWithLength:(NSUInteger)opened.st_size];size_t offset=0;BOOL complete=YES;
    while(offset<data.length){ssize_t n=read(fd,(char *)data.mutableBytes+offset,data.length-offset);if(n<0&&errno==EINTR)continue;if(n<=0){complete=NO;break;}offset+=(size_t)n;}
    unsigned char extra;ssize_t tail;do{tail=read(fd,&extra,1);}while(tail<0&&errno==EINTR);close(fd);
    if(!complete||tail!=0){if(error)*error=@"게임 아이콘을 읽는 동안 파일 크기가 변경되었습니다.";return nil;}
    return VRGamePlayerIconDecodes(data,error)?data:nil;
}
