// Foundation/ImageIO only. Never creates NSApplication, a window, or a GPU.
#import "../native/desktop/macos/GamePlayerIcon.h"
#include <stdio.h>
static unsigned checks=0;
static void check(BOOL value,NSString *why){++checks;if(!value)@throw [NSException exceptionWithName:@"TestFailure" reason:why userInfo:nil];}
static void badArgument(NSArray *args){NSString *error=nil,*path=nil;BOOL requested=NO;check(!VRGamePlayerIconArgument(args,&path,&requested,&error)&&error.length>0,@"malformed explicit argument accepted");}
static void badData(NSData *data){NSString *error=nil;check(!VRGamePlayerIconDecodes(data,&error)&&error.length>0,@"invalid ICNS accepted");}
int main(int argc,char **argv){@autoreleasepool{@try{
    check(argc==5,@"expected historical/default, generated256, generated1024 and16bit ICNS fixtures");
    NSString *path=nil,*error=nil;BOOL requested=YES;
    check(VRGamePlayerIconArgument(@[@"helper",@"--game"],&path,&requested,&error)&&!requested&&!path,@"omitted icon did not preserve standalone default");
    check(VRGamePlayerIconArgument(@[@"helper",@"--game",@"--game-icon-source",@"/tmp/한글 공간/Game.icns"],&path,&requested,&error)&&requested&&[path isEqual:@"/tmp/한글 공간/Game.icns"],@"absolute Unicode path changed");
    for(NSArray *args in @[@[@"helper",@"--game-icon-source"],@[@"helper",@"--game-icon-source",@""],@[@"helper",@"--game-icon-source",@"--backend"],@[@"helper",@"--game-icon-source",@"/a",@"--game-icon-source",@"/b"],@[@"helper",@"--game-icon-source",@"relative.icns"]])badArgument(args);
    unichar nulChars[]={'/','a',0,'b'},surrogate[]={'/',0xd800};
    badArgument(@[@"helper",@"--game-icon-source",[NSString stringWithCharacters:nulChars length:4]]);
    badArgument(@[@"helper",@"--game-icon-source",[NSString stringWithCharacters:surrogate length:2]]);
    uint64_t budget=0;for(unsigned i=0;i<4;i++)check(VRGamePlayerIconAddPixels(1024,1024,&budget),@"exact32MiB decoded budget rejected");
    check(budget==(32u<<20),@"aggregate decoded budget wrong");check(!VRGamePlayerIconAddPixels(1,1,&budget)&&budget==(32u<<20),@"over32MiB decoded budget admitted or changed on failure");
    budget=0;check(!VRGamePlayerIconAddPixels(0,1,&budget)&&!VRGamePlayerIconAddPixels(1025,1,&budget)&&budget==0,@"invalid image dimensions admitted");
    NSMutableArray<NSData *> *fixtures=[NSMutableArray array];
    for(int i=1;i<argc;i++){
        NSString *file=[NSString stringWithUTF8String:argv[i]];NSData *before=[NSData dataWithContentsOfFile:file];
        check(before!=nil,@"fixture missing");error=nil;NSData *data=VRGamePlayerIconData(file,&error);
        check(data!=nil&&[data isEqual:before],[NSString stringWithFormat:@"fixture failed complete ImageIO decode: %@",error]);
        check([before isEqual:[NSData dataWithContentsOfFile:file]],@"source icon changed");[fixtures addObject:data];
    }
    badData([NSData data]);NSMutableData *bad=[fixtures[1] mutableCopy];((unsigned char *)bad.mutableBytes)[0]='X';badData(bad);
    bad=[fixtures[1] mutableCopy];((unsigned char *)bad.mutableBytes)[7]^=1;badData(bad);
    bad=[fixtures[1] mutableCopy];memset((unsigned char *)bad.mutableBytes+12,0,4);badData(bad);
    const unsigned char corrupt[]={ 'i','c','n','s',0,0,0,24,'i','c','0','8',0,0,0,16,0,0,0,0,0,0,0,0 };
    badData([NSData dataWithBytes:corrupt length:sizeof(corrupt)]);
    // Keep PNG signatures/IHDR/dimensions and all ICNS chunk lengths valid,
    // but corrupt image bodies. A header-only loader must not pass this.
    bad=[fixtures[1] mutableCopy];unsigned char *broken=bad.mutableBytes;
    for(NSUInteger offset=8;offset+8<=bad.length;){uint32_t size=VRGameIconBE32(broken+offset+4);check(size>=8&&size<=bad.length-offset,@"generated fixture chunk");if(size>41&&!memcmp(broken+offset+8,"\x89PNG\r\n\x1a\n",8))memset(broken+offset+41,0,size-41);offset+=size;}
    badData(bad);
    NSMutableData *many=[NSMutableData dataWithBytes:"icns\0\0\0\0" length:8];
    const unsigned char toc[]={'T','O','C',' ',0,0,0,8};for(unsigned i=0;i<129;i++)[many appendBytes:toc length:8];
    unsigned char *manyBytes=many.mutableBytes;uint32_t total=(uint32_t)many.length;for(unsigned i=0;i<4;i++)manyBytes[4+i]=(unsigned char)(total>>(24-i*8));badData(many);
    NSString *folder=[NSTemporaryDirectory() stringByAppendingPathComponent:NSUUID.UUID.UUIDString];
    check([NSFileManager.defaultManager createDirectoryAtPath:folder withIntermediateDirectories:NO attributes:nil error:nil],@"temporary directory");
    NSString *valid=[folder stringByAppendingPathComponent:@"원본.icns"],*link=[folder stringByAppendingPathComponent:@"link.icns"],*large=[folder stringByAppendingPathComponent:@"large.icns"],*fifo=[folder stringByAppendingPathComponent:@"pipe.icns"];
    check([fixtures[1] writeToFile:valid atomically:NO],@"fixture copy");
    check(symlink(valid.fileSystemRepresentation,link.fileSystemRepresentation)==0,@"symlink fixture");
    check(VRGamePlayerIconData(link,&error)==nil,@"symlink icon followed");
    check(VRGamePlayerIconData(folder,&error)==nil,@"directory icon accepted");
    check(VRGamePlayerIconData([folder stringByAppendingPathComponent:@"missing.icns"],&error)==nil,@"missing icon accepted");
    int fd=open(large.fileSystemRepresentation,O_CREAT|O_EXCL|O_WRONLY,0600);check(fd>=0,@"oversize fixture open");check(ftruncate(fd,(16u<<20)+1)==0,@"oversize fixture");close(fd);
    check(VRGamePlayerIconData(large,&error)==nil,@"oversize icon accepted");
    check(mkfifo(fifo.fileSystemRepresentation,0600)==0,@"fifo fixture");check(VRGamePlayerIconData(fifo,&error)==nil,@"nonregular icon accepted");
    check([NSFileManager.defaultManager removeItemAtPath:folder error:nil],@"temporary cleanup");
    printf("PASS %u Foundation/ImageIO player icon checks\n",checks);return 0;
}@catch(NSException *exception){fprintf(stderr,"FAIL after %u: %s\n",checks,exception.reason.UTF8String);return 1;}}}
