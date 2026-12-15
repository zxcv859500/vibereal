#include "game_ui_paint.hpp"
#include <algorithm>
#include <cstddef>
#include <cstdlib>
#include <cstring>
#include <memory>
#include <stdexcept>

namespace {
struct alignas(std::max_align_t) Allocation { size_t size; };
struct AllocationBudget { size_t limit=0,live=0;bool active=false; };
thread_local AllocationBudget pngBudget;
}
// LodePNG's custom allocation hooks include temporary realloc copies in the
// limit. They are only enabled inside decodeImage's thread-local budget scope.
void *lodepng_malloc(size_t size) {
    if(!pngBudget.active || size>pngBudget.limit-pngBudget.live ||
       size>SIZE_MAX-sizeof(Allocation))return nullptr;
    auto p=static_cast<Allocation *>(std::malloc(sizeof(Allocation)+size));
    if(!p)return nullptr;p->size=size;pngBudget.live+=size;return p+1;
}
void lodepng_free(void *ptr) {
    if(!ptr)return;auto p=static_cast<Allocation *>(ptr)-1;
    pngBudget.live-=p->size;std::free(p);
}
void *lodepng_realloc(void *ptr,size_t size) {
    if(!ptr)return lodepng_malloc(size);
    if(!size){lodepng_free(ptr);return nullptr;}
    auto fresh=lodepng_malloc(size);if(!fresh)return nullptr;
    auto old=static_cast<Allocation *>(ptr)-1;
    std::memcpy(fresh,ptr,std::min(size,old->size));lodepng_free(ptr);return fresh;
}

// Keep upstream bytes untouched. Only the in-memory decoder is built. Color
// profiles/text metadata are deliberately not inflated or applied; tRNS/PLTE
// remain enabled because they define pixel color/alpha, not display metadata.
#define LODEPNG_NO_COMPILE_ALLOCATORS
#define LODEPNG_NO_COMPILE_ENCODER
#define LODEPNG_NO_COMPILE_DISK
#define LODEPNG_NO_COMPILE_CPP
#define LODEPNG_NO_COMPILE_ANCILLARY_CHUNKS
#include "vendor/lodepng/lodepng.cpp"

namespace gameuipaint {
namespace {
void check(bool value,const char *message) { if(!value)throw std::runtime_error(message); }
uint32_t read32(const uint8_t *p) {return (uint32_t(p[0])<<24)|(uint32_t(p[1])<<16)|(uint32_t(p[2])<<8)|p[3];}
void inspectChunks(const std::vector<uint8_t> &png) {
    static const uint8_t signature[]={137,80,78,71,13,10,26,10};
    check(png.size()>=33&&png.size()<=4194304&&std::equal(signature,signature+8,png.begin()),"UI PNG signature/size");
    size_t offset=8;bool first=true,end=false,palette=false,idat=false,idatEnded=false;
    while(offset<png.size()) {
        check(png.size()-offset>=12,"UI PNG truncated chunk");
        const uint32_t length=read32(png.data()+offset);
        check(length<=png.size()-offset-12,"UI PNG chunk length");
        const auto chunk=png.data()+offset;
        for(size_t i=4;i<8;++i)check((chunk[i]>='A'&&chunk[i]<='Z')||(chunk[i]>='a'&&chunk[i]<='z'),"UI PNG chunk name");
        check(chunk[6]>='A'&&chunk[6]<='Z',"UI PNG reserved chunk bit");
        const std::string kind(reinterpret_cast<const char *>(chunk+4),4);
        check(chunk[4]>='a'||kind=="IHDR"||kind=="PLTE"||kind=="IDAT"||kind=="IEND","UI PNG unsupported critical chunk");
        check(lodepng_chunk_check_crc(chunk)==0,"UI PNG chunk CRC");
        if(first){check(length==13&&std::memcmp(chunk+4,"IHDR",4)==0,"UI PNG first IHDR");first=false;}
        else check(std::memcmp(chunk+4,"IHDR",4)!=0,"UI PNG duplicate IHDR");
        if(kind=="PLTE"){check(!palette&&!idat,"UI PNG duplicate/late palette");palette=true;}
        if(kind=="IDAT"){check(!idatEnded,"UI PNG nonconsecutive IDAT");idat=true;}
        else if(idat)idatEnded=true;
        check(std::memcmp(chunk+4,"acTL",4)!=0&&std::memcmp(chunk+4,"fcTL",4)!=0&&std::memcmp(chunk+4,"fdAT",4)!=0,"UI animated PNG unsupported");
        offset+=size_t(length)+12;
        if(std::memcmp(chunk+4,"IEND",4)==0){check(idat&&length==0&&offset==png.size(),"UI PNG missing IDAT or trailing data");end=true;break;}
    }
    check(end,"UI PNG missing IEND");
}
struct BudgetScope {
    explicit BudgetScope(size_t limit) {check(!pngBudget.active,"UI nested PNG decode");pngBudget={limit,0,true};}
    ~BudgetScope(){pngBudget={};}
};
struct DecoderState {
    LodePNGState value;
    DecoderState(){lodepng_state_init(&value);}
    ~DecoderState(){lodepng_state_cleanup(&value);}
};
}
PixelBuffer decodeImage(const ImageJob &job,uint64_t retainedPixelBytes,bool premultiplyAlpha) {
    check(!job.key.empty()&&job.contentWidth>0&&job.contentWidth<=MaxTextureSide&&job.contentHeight>0&&job.contentHeight<=MaxTextureSide,"UI PNG expected dimensions");
    check(job.width>=job.contentWidth&&job.width<=MaxTextureSide&&(job.width&(job.width-1))==0&&job.width/2<job.contentWidth&&
          job.height>=job.contentHeight&&job.height<=MaxTextureSide&&(job.height&(job.height-1))==0&&job.height/2<job.contentHeight,"UI PNG expected padded dimensions");
    const uint64_t decodedBytes=uint64_t(job.contentWidth)*job.contentHeight*4;
    const uint64_t paddedBytes=uint64_t(job.width)*job.height*4;
    check(retainedPixelBytes<=MaxResidentBytes && retainedPixelBytes+paddedBytes<=MaxResidentBytes,"UI PNG prepared GPU budget");
    check(retainedPixelBytes+decodedBytes+paddedBytes<MaxWorkingPixelBytes,"UI PNG working pixel budget");
    inspectChunks(job.png);
    check(read32(job.png.data()+16)==job.contentWidth&&read32(job.png.data()+20)==job.contentHeight,"UI PNG header differs from preparation");
    // Inflate/unfilter runs before the output vector or POT copy exists. Do not
    // reserve those future buffers during an inflater realloc: that would
    // reject valid RGBA16 images despite an actual peak below the same cap.
    BudgetScope budget(size_t(MaxWorkingPixelBytes-retainedPixelBytes));
    DecoderState state;state.value.info_raw.colortype=LCT_RGBA;state.value.info_raw.bitdepth=8;
    // Worst-case RGBA16 scanlines plus bounded Adam7 row/filter overhead.
    state.value.decoder.zlibsettings.max_output_size=size_t(uint64_t(job.contentWidth)*job.contentHeight*8+uint64_t(job.contentHeight)*8+1024);
    unsigned char *raw=nullptr;unsigned width=0,height=0;
    const unsigned error=lodepng_decode(&raw,&width,&height,&state.value,job.png.data(),job.png.size());
    std::unique_ptr<unsigned char,decltype(&lodepng_free)> pixels(raw,&lodepng_free);
    if(error)throw std::runtime_error(std::string("UI PNG decode failed: ")+lodepng_error_text(error));
    check(width==job.contentWidth&&height==job.contentHeight&&raw,"UI PNG decoded dimensions differ");
    // Now reserve both application output allocations while the decoder's raw
    // pixels/state are still live. A lower limit may never hide existing bytes.
    const auto outputLimit=size_t(MaxWorkingPixelBytes-retainedPixelBytes-decodedBytes-paddedBytes);
    check(pngBudget.live<=outputLimit,"UI PNG conversion working pixel budget");
    pngBudget.limit=outputLimit;
    std::vector<uint8_t> rgba(raw,raw+size_t(decodedBytes));
    if(premultiplyAlpha)
        for(size_t i=0;i<rgba.size();i+=4)for(size_t c=0;c<3;++c)rgba[i+c]=uint8_t((unsigned(rgba[i+c])*rgba[i+3]+127)/255);
    auto result=pad(job.key,job.contentWidth,job.contentHeight,rgba,premultiplyAlpha);
    check(result.width==job.width&&result.height==job.height,"UI PNG padded dimensions differ");
    return result;
}
PixelBuffer decodeMaterialPNG(const std::string &key,const std::vector<uint8_t> &png,
                              uint32_t expectedWidth,uint32_t expectedHeight,
                              const std::string &uvOrigin,uint64_t retainedPixelBytes) {
    check(!key.empty()&&expectedWidth>0&&expectedWidth<=MaxTextureSide&&expectedHeight>0&&expectedHeight<=MaxTextureSide,
          "PBR PNG expected dimensions");
    check(uvOrigin=="top-left"||uvOrigin=="bottom-left","PBR PNG UV origin");
    const uint64_t decodedBytes=uint64_t(expectedWidth)*expectedHeight*4;
    check(retainedPixelBytes<=MaxResidentBytes&&decodedBytes<=MaxResidentBytes-retainedPixelBytes,"PBR texture resident budget");
    check(retainedPixelBytes+decodedBytes<MaxWorkingPixelBytes,"PBR texture working budget");
    inspectChunks(png);
    check(read32(png.data()+16)==expectedWidth&&read32(png.data()+20)==expectedHeight,"PBR PNG header differs from catalog");
    BudgetScope budget(size_t(MaxWorkingPixelBytes-retainedPixelBytes));
    DecoderState state;state.value.info_raw.colortype=LCT_RGBA;state.value.info_raw.bitdepth=8;
    state.value.decoder.zlibsettings.max_output_size=size_t(uint64_t(expectedWidth)*expectedHeight*8+uint64_t(expectedHeight)*8+1024);
    unsigned char *raw=nullptr;unsigned width=0,height=0;
    const unsigned error=lodepng_decode(&raw,&width,&height,&state.value,png.data(),png.size());
    std::unique_ptr<unsigned char,decltype(&lodepng_free)> pixels(raw,&lodepng_free);
    if(error)throw std::runtime_error(std::string("PBR PNG decode failed: ")+lodepng_error_text(error));
    check(width==expectedWidth&&height==expectedHeight&&raw,"PBR PNG decoded dimensions differ");
    const auto outputLimit=size_t(MaxWorkingPixelBytes-retainedPixelBytes-decodedBytes);
    check(pngBudget.live<=outputLimit,"PBR PNG conversion working budget");
    pngBudget.limit=outputLimit;
    PixelBuffer result;result.key=key;result.width=expectedWidth;result.height=expectedHeight;
    result.rgba.assign(raw,raw+size_t(decodedBytes));
    if(uvOrigin=="bottom-left"){
        const size_t rowBytes=size_t(expectedWidth)*4;
        for(uint32_t y=0;y<expectedHeight/2;++y){
            auto top=result.rgba.begin()+size_t(y)*rowBytes;
            auto bottom=result.rgba.begin()+size_t(expectedHeight-1-y)*rowBytes;
            std::swap_ranges(top,top+rowBytes,bottom);
        }
    }
    return result;
}
} // namespace gameuipaint
