#import "GameUIRaster.h"
#import <CoreText/CoreText.h>
#import <mach-o/getsect.h>
#import <mach-o/ldsyms.h>
#include <cmath>
#include <memory>
#include <stdexcept>

using namespace gameuipaint;
namespace {
template<class T> struct CFHold {
    T value;
    explicit CFHold(T v):value(v) {}
    ~CFHold() { if(value) CFRelease(value); }
    operator T() const { return value; }
    CFHold(const CFHold &)=delete;
};
void require(bool value,const char *message) { if(!value)throw std::runtime_error(message); }
void check(const std::function<bool()> &cancelled) { if(cancelled && cancelled())throw std::runtime_error("UI preparation cancelled"); }
uint64_t pixelBytes(uint32_t w,uint32_t h) {
    require(w && h && w<=MaxTextureSide && h<=MaxTextureSide,"UI raster dimensions");
    return uint64_t(w)*h*4;
}
CGContextRef context(std::vector<uint8_t> &bytes,uint32_t w,uint32_t h) {
    CFHold<CGColorSpaceRef> space(CGColorSpaceCreateWithName(kCGColorSpaceSRGB));
    CGContextRef result=CGBitmapContextCreate(bytes.data(),w,h,8,size_t(w)*4,space,
        kCGImageAlphaPremultipliedLast|kCGBitmapByteOrder32Big);
    require(result,"UI bitmap allocation failed");
    CGContextSetBlendMode(result,kCGBlendModeCopy);
    return result;
}
std::vector<uint8_t> textPixels(const TextJob &job,CTFontDescriptorRef descriptor,const std::function<bool()> &cancelled) {
    require(std::isfinite(job.fontSize) && job.fontSize>0 && job.fontSize<=4096 && std::isfinite(job.layoutWidth) && job.layoutWidth>0 &&
        std::isfinite(job.layoutHeight) && job.layoutHeight>0 && std::isfinite(job.offsetX) && std::isfinite(job.offsetY),
        "UI text dimensions");
    NSString *text=[[NSString alloc] initWithBytes:job.text.data() length:job.text.size() encoding:NSUTF8StringEncoding];
    require(text!=nil,"UI text UTF-8");
    CFHold<CTFontRef> font(CTFontCreateWithFontDescriptor(descriptor,job.fontSize,nullptr));
    require(font,"UI font creation");
    CFHold<CGColorSpaceRef> colorSpace(CGColorSpaceCreateWithName(kCGColorSpaceSRGB));
    CGFloat white[4]={1,1,1,1};CFHold<CGColorRef> color(CGColorCreate(colorSpace,white));
    NSDictionary *attrs=@{(__bridge NSString *)kCTFontAttributeName:(__bridge id)font.value,
        (__bridge NSString *)kCTForegroundColorAttributeName:(__bridge id)color.value};
    std::vector<uint8_t> bytes(pixelBytes(job.contentWidth,job.contentHeight));
    CFHold<CGContextRef> ctx(context(bytes,job.contentWidth,job.contentHeight));
    CGContextSetBlendMode(ctx,kCGBlendModeNormal);
    CGContextSetShouldSmoothFonts(ctx,false);CGContextSetAllowsFontSmoothing(ctx,false);
    CGContextSetShouldAntialias(ctx,true);
    CGContextSetTextMatrix(ctx,CGAffineTransformIdentity);
    double ascent=CTFontGetAscent(font),descent=CTFontGetDescent(font),leading=CTFontGetLeading(font);
    double lineHeight=std::max(1.0,ascent+descent+std::max(0.0,leading));
    double baseline=ascent;
    // Split only explicit paragraph separators; NUL remains part of NSString.
    NSCharacterSet *breaks=[NSCharacterSet characterSetWithCharactersInString:@"\r\n\u2028\u2029"];
    NSUInteger start=0;
    do {
        check(cancelled);
        NSRange newline=[text rangeOfCharacterFromSet:breaks options:0 range:NSMakeRange(start,text.length-start)];
        NSUInteger end=newline.location==NSNotFound ? text.length : newline.location;
        NSString *paragraph=[text substringWithRange:NSMakeRange(start,end-start)];
        NSAttributedString *attributed=[[NSAttributedString alloc] initWithString:paragraph attributes:attrs];
        CFHold<CTTypesetterRef> setter(CTTypesetterCreateWithAttributedString((__bridge CFAttributedStringRef)attributed));
        require(setter,"UI text shaping failed");
        CFIndex cursor=0, count=(CFIndex)paragraph.length;
        do {
            check(cancelled);
            CFIndex length=count-cursor;
            if(job.wrap && length) {
                length=CTTypesetterSuggestLineBreak(setter,cursor,job.layoutWidth);
                if(length<=0)length=CTTypesetterSuggestClusterBreak(setter,cursor,job.layoutWidth);
                if(length<=0)length=[paragraph rangeOfComposedCharacterSequenceAtIndex:(NSUInteger)cursor].length;
                require(length>0 && length<=count-cursor,"UI text line progress");
            }
            CFHold<CTLineRef> line(CTTypesetterCreateLine(setter,CFRangeMake(cursor,length)));
            require(line,"UI text line creation");
            double flush=job.align=="right"?1:(job.align=="center"?.5:0);
            double x=CTLineGetPenOffsetForFlush(line,flush,job.layoutWidth)-job.offsetX;
            CGContextSetTextPosition(ctx,x,double(job.contentHeight)+job.offsetY-baseline);
            CTLineDraw(line,ctx);
            cursor+=length;baseline+=lineHeight;
        } while(cursor<count);
        if(newline.location==NSNotFound)break;
        start=end+1;
        if([text characterAtIndex:end]=='\r' && start<text.length && [text characterAtIndex:start]=='\n')++start;
    } while(start<=text.length);
    // Color emoji/fallback fonts may ignore the white foreground attribute.
    // The shared vertex tint owns all text color; retain coverage only.
    for(size_t i=0;i<bytes.size();i+=4)bytes[i]=bytes[i+1]=bytes[i+2]=bytes[i+3];
    return bytes;
}
}

NSData *VRGameUIFontData(void) {
    unsigned long length=0; const uint8_t *bytes=getsectiondata(&_mh_execute_header,"__TEXT","__vrfont",&length);
    return bytes && length ? [NSData dataWithBytesNoCopy:(void *)bytes length:length freeWhenDone:NO] : nil;
}
Json VRGameUIJSON(id value) {
    if(value==NSNull.null)return nullptr;
    if([value isKindOfClass:NSString.class]) {
        NSData *data=[value dataUsingEncoding:NSUTF8StringEncoding];require(data!=nil,"UI UTF-8");
        return std::string(static_cast<const char *>(data.bytes),data.length);
    }
    if([value isKindOfClass:NSNumber.class]) {
        if(CFGetTypeID((__bridge CFTypeRef)value)==CFBooleanGetTypeID())return bool([value boolValue]);
        if(CFNumberIsFloatType((__bridge CFNumberRef)value))return [value doubleValue];
        const char c=*[(NSNumber *)value objCType];
        if(c=='Q'||c=='L'||c=='I'||c=='S'||c=='C')return uint64_t([value unsignedLongLongValue]);
        return int64_t([value longLongValue]);
    }
    if([value isKindOfClass:NSArray.class]) {Json out=Json::array();for(id item in value)out.push_back(VRGameUIJSON(item));return out;}
    if([value isKindOfClass:NSDictionary.class]) {Json out=Json::object();for(id key in value){require([key isKindOfClass:NSString.class],"UI key");out[VRGameUIJSON(key).get<std::string>()]=VRGameUIJSON(value[key]);}return out;}
    throw std::runtime_error("UI JSON value");
}
std::vector<PixelBuffer> VRGameUIRasterize(const Plan &plan,NSData *fontData,const std::function<bool()> &cancelled) {
    require(plan.textureBytes<=MaxResidentBytes,"UI texture budget");
    CFHold<CTFontDescriptorRef> descriptor(fontData ? CTFontManagerCreateFontDescriptorFromData((__bridge CFDataRef)fontData) : nullptr);
    require(plan.texts.empty() || descriptor.value,"Bundled NanumGothic font is unavailable");
    std::vector<PixelBuffer> result; uint64_t held=0;
    auto add=[&](const auto &job, auto raster) {
        check(cancelled);
        uint64_t content=pixelBytes(job.contentWidth,job.contentHeight),padded=pixelBytes(job.width,job.height);
        require(held+content+padded<=MaxWorkingPixelBytes,"UI CPU pixel budget");
        auto pixels=raster();check(cancelled);
        auto output=pad(job.key,job.contentWidth,job.contentHeight,pixels);
        require(output.width==job.width && output.height==job.height,"UI texture padding mismatch");
        held+=output.rgba.size();result.push_back(std::move(output));
    };
    for(const auto &job:plan.images){check(cancelled);auto output=decodeImage(job,held);check(cancelled);held+=output.rgba.size();result.push_back(std::move(output));}
    for(const auto &job:plan.texts)add(job,[&]{return textPixels(job,descriptor,cancelled);});
    check(cancelled);validate(plan,result);return result;
}
