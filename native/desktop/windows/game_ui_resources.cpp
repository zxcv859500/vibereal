#include "game_ui_resources.hpp"
#include <windows.h>
#include <dwrite_1.h>
#include <wrl/client.h>
#include <atomic>
#include <cstring>
#include <limits>
#include <stdexcept>

namespace gameui {
namespace {
using Microsoft::WRL::ComPtr;
using namespace gameuipaint;
void require(bool ok, const char *message) { if (!ok) throw std::runtime_error(message); }
void check(HRESULT hr, const char *message) { require(SUCCEEDED(hr), message); }
std::wstring utf16(const std::string &s) {
    if (s.empty()) return {};
    require(s.size() <= INT_MAX, "UI text is too large");
    const int count=MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,s.data(),int(s.size()),nullptr,0);
    require(count>0,"UI text is not valid UTF-8"); std::wstring result(size_t(count),L'\0');
    require(MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,s.data(),int(s.size()),result.data(),count)==count,"UI text conversion failed");
    return result;
}
// Explicit in-memory font registration: GDI private fonts are not assumed to
// appear in a DirectWrite collection. The PE resource outlives the worker.
class FontStream final : public IDWriteFontFileStream {
    std::atomic<ULONG> refs{1}; const uint8_t *bytes; uint64_t length;
public:
    FontStream(const uint8_t *p,uint64_t n):bytes(p),length(n){}
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID id,void **out) override {
        if(!out)return E_POINTER;*out=nullptr;
        if(id==__uuidof(IUnknown)||id==__uuidof(IDWriteFontFileStream)){*out=static_cast<IDWriteFontFileStream*>(this);AddRef();return S_OK;}return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override{return ++refs;}
    ULONG STDMETHODCALLTYPE Release() override{auto n=--refs;if(!n)delete this;return n;}
    HRESULT STDMETHODCALLTYPE ReadFileFragment(const void **out,UINT64 offset,UINT64 size,void **context) override {
        if(!out||!context)return E_POINTER;*out=nullptr;*context=nullptr;
        if(offset>length||size>length-offset)return E_FAIL;*out=bytes+offset;return S_OK;
    }
    void STDMETHODCALLTYPE ReleaseFileFragment(void*) override{}
    HRESULT STDMETHODCALLTYPE GetFileSize(UINT64 *size) override{if(!size)return E_POINTER;*size=length;return S_OK;}
    HRESULT STDMETHODCALLTYPE GetLastWriteTime(UINT64 *time) override{if(!time)return E_POINTER;*time=0;return S_OK;}
};
class FontEnumerator final : public IDWriteFontFileEnumerator {
    std::atomic<ULONG> refs{1}; ComPtr<IDWriteFontFile> file; bool moved=false,current=false;
public:
    explicit FontEnumerator(IDWriteFontFile *f):file(f){}
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID id,void **out) override {
        if(!out)return E_POINTER;*out=nullptr;
        if(id==__uuidof(IUnknown)||id==__uuidof(IDWriteFontFileEnumerator)){*out=static_cast<IDWriteFontFileEnumerator*>(this);AddRef();return S_OK;}return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override{return ++refs;}
    ULONG STDMETHODCALLTYPE Release() override{auto n=--refs;if(!n)delete this;return n;}
    HRESULT STDMETHODCALLTYPE MoveNext(BOOL *has) override{if(!has)return E_POINTER;current=!moved;moved=true;*has=current;return S_OK;}
    HRESULT STDMETHODCALLTYPE GetCurrentFontFile(IDWriteFontFile **out) override{if(!out)return E_POINTER;*out=nullptr;if(!current)return E_FAIL;*out=file.Get();(*out)->AddRef();return S_OK;}
};
class FontLoader final : public IDWriteFontFileLoader, public IDWriteFontCollectionLoader {
    std::atomic<ULONG> refs{1}; const uint8_t *bytes; uint64_t length;
public:
    FontLoader(const uint8_t *p,uint64_t n):bytes(p),length(n){}
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID id,void **out) override {
        if(!out)return E_POINTER;*out=nullptr;
        if(id==__uuidof(IUnknown)||id==__uuidof(IDWriteFontFileLoader))*out=static_cast<IDWriteFontFileLoader*>(this);
        else if(id==__uuidof(IDWriteFontCollectionLoader))*out=static_cast<IDWriteFontCollectionLoader*>(this);
        else return E_NOINTERFACE;AddRef();return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override{return ++refs;}
    ULONG STDMETHODCALLTYPE Release() override{auto n=--refs;if(!n)delete this;return n;}
    HRESULT STDMETHODCALLTYPE CreateStreamFromKey(const void *key,UINT32 size,IDWriteFontFileStream **out) override {
        if(!out)return E_POINTER;*out=nullptr;if(size!=1||!key||*static_cast<const uint8_t*>(key)!=11)return E_INVALIDARG;
        *out=new(std::nothrow) FontStream(bytes,length);return *out?S_OK:E_OUTOFMEMORY;
    }
    HRESULT STDMETHODCALLTYPE CreateEnumeratorFromKey(IDWriteFactory *factory,const void *key,UINT32 size,IDWriteFontFileEnumerator **out) override {
        if(!out)return E_POINTER;*out=nullptr;ComPtr<IDWriteFontFile> file;
        HRESULT hr=factory->CreateCustomFontFileReference(key,size,this,&file);if(FAILED(hr))return hr;
        *out=new(std::nothrow) FontEnumerator(file.Get());return *out?S_OK:E_OUTOFMEMORY;
    }
};
class Fonts {
    ComPtr<FontLoader> loader; bool fileRegistered=false,collectionRegistered=false;
public:
    ComPtr<IDWriteFactory> factory; ComPtr<IDWriteFontCollection> collection;
    explicit Fonts(HINSTANCE module) {
        check(DWriteCreateFactory(DWRITE_FACTORY_TYPE_ISOLATED,__uuidof(IDWriteFactory),reinterpret_cast<IUnknown**>(factory.GetAddressOf())),"DirectWrite factory unavailable");
        auto resource=FindResourceW(module,MAKEINTRESOURCEW(11),RT_RCDATA);
        require(resource!=nullptr,"Bundled NanumGothic font is unavailable");
        auto loaded=LoadResource(module,resource);auto data=static_cast<const uint8_t*>(LockResource(loaded));auto size=SizeofResource(module,resource);
        require(data&&size,"Bundled NanumGothic font is empty");loader.Attach(new FontLoader(data,size));
        check(factory->RegisterFontFileLoader(loader.Get()),"DirectWrite font file registration failed");fileRegistered=true;
        try {
            check(factory->RegisterFontCollectionLoader(loader.Get()),"DirectWrite font collection registration failed");collectionRegistered=true;
            uint8_t key=11;check(factory->CreateCustomFontCollection(loader.Get(),&key,1,&collection),"Bundled font collection failed");
            UINT32 index=0;BOOL exists=FALSE;check(collection->FindFamilyName(L"NanumGothic",&index,&exists),"Bundled font lookup failed");require(exists,"Bundled font family is missing");
        } catch (...) { cleanup();throw; }
    }
    void cleanup(){collection.Reset();if(collectionRegistered){factory->UnregisterFontCollectionLoader(loader.Get());collectionRegistered=false;}if(fileRegistered){factory->UnregisterFontFileLoader(loader.Get());fileRegistered=false;}}
    ~Fonts(){cleanup();}
};
class TextRenderer final : public IDWriteTextRenderer {
    std::atomic<ULONG> refs{1}; ComPtr<IDWriteBitmapRenderTarget> target;ComPtr<IDWriteRenderingParams> params;
public:
    TextRenderer(IDWriteBitmapRenderTarget *t,IDWriteRenderingParams *p):target(t),params(p){}
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID id,void **out) override {
        if(!out)return E_POINTER;*out=nullptr;
        if(id==__uuidof(IUnknown)||id==__uuidof(IDWriteTextRenderer)||id==__uuidof(IDWritePixelSnapping)){*out=static_cast<IDWriteTextRenderer*>(this);AddRef();return S_OK;}return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override{return ++refs;}
    ULONG STDMETHODCALLTYPE Release() override{auto n=--refs;if(!n)delete this;return n;}
    HRESULT STDMETHODCALLTYPE IsPixelSnappingDisabled(void*,BOOL *value) override{if(!value)return E_POINTER;*value=TRUE;return S_OK;}
    HRESULT STDMETHODCALLTYPE GetCurrentTransform(void*,DWRITE_MATRIX *value) override{if(!value)return E_POINTER;*value={1,0,0,1,0,0};return S_OK;}
    HRESULT STDMETHODCALLTYPE GetPixelsPerDip(void*,FLOAT *value) override{if(!value)return E_POINTER;*value=1;return S_OK;}
    HRESULT STDMETHODCALLTYPE DrawGlyphRun(void*,FLOAT x,FLOAT y,DWRITE_MEASURING_MODE mode,const DWRITE_GLYPH_RUN *run,const DWRITE_GLYPH_RUN_DESCRIPTION*,IUnknown*) override {
        return target->DrawGlyphRun(x,y,mode,run,params.Get(),RGB(255,255,255),nullptr);
    }
    HRESULT STDMETHODCALLTYPE DrawUnderline(void*,FLOAT,FLOAT,const DWRITE_UNDERLINE*,IUnknown*) override{return E_NOTIMPL;}
    HRESULT STDMETHODCALLTYPE DrawStrikethrough(void*,FLOAT,FLOAT,const DWRITE_STRIKETHROUGH*,IUnknown*) override{return E_NOTIMPL;}
    HRESULT STDMETHODCALLTYPE DrawInlineObject(void*,FLOAT,FLOAT,IDWriteInlineObject*,BOOL,BOOL,IUnknown*) override{return E_NOTIMPL;}
};
std::vector<uint8_t> textPixels(const TextJob &job,Fonts &fonts) {
    const auto value=utf16(job.text);ComPtr<IDWriteTextFormat> format;ComPtr<IDWriteTextLayout> layout;
    check(fonts.factory->CreateTextFormat(L"NanumGothic",fonts.collection.Get(),DWRITE_FONT_WEIGHT_NORMAL,DWRITE_FONT_STYLE_NORMAL,DWRITE_FONT_STRETCH_NORMAL,float(job.fontSize),L"ko-KR",&format),"UI text format failed");
    check(format->SetTextAlignment(job.align=="center"?DWRITE_TEXT_ALIGNMENT_CENTER:job.align=="right"?DWRITE_TEXT_ALIGNMENT_TRAILING:DWRITE_TEXT_ALIGNMENT_LEADING),"UI text alignment failed");
    check(format->SetParagraphAlignment(DWRITE_PARAGRAPH_ALIGNMENT_NEAR),"UI text paragraph failed");
    check(format->SetWordWrapping(job.wrap?DWRITE_WORD_WRAPPING_WRAP:DWRITE_WORD_WRAPPING_NO_WRAP),"UI text wrapping failed");
    check(fonts.factory->CreateTextLayout(value.data(),UINT32(value.size()),format.Get(),float(job.layoutWidth),float(job.layoutHeight),&layout),"UI text layout failed");
    ComPtr<IDWriteGdiInterop> interop;check(fonts.factory->GetGdiInterop(&interop),"DirectWrite bitmap interop failed");
    ComPtr<IDWriteBitmapRenderTarget> target;check(interop->CreateBitmapRenderTarget(nullptr,job.contentWidth,job.contentHeight,&target),"UI text tile allocation failed");
    ComPtr<IDWriteBitmapRenderTarget1> grayscale;check(target.As(&grayscale),"Grayscale DirectWrite requires Windows 8 or later");
    check(grayscale->SetTextAntialiasMode(DWRITE_TEXT_ANTIALIAS_MODE_GRAYSCALE),"Grayscale text rendering failed");
    check(target->SetPixelsPerDip(1),"UI text density failed");
    DIBSECTION bitmap{};auto handle=GetCurrentObject(target->GetMemoryDC(),OBJ_BITMAP);
    require(GetObjectW(handle,sizeof(bitmap),&bitmap)==sizeof(bitmap)&&bitmap.dsBm.bmBits&&bitmap.dsBm.bmBitsPixel==32,"UI text bitmap is unavailable");
    require(bitmap.dsBm.bmWidth==LONG(job.contentWidth)&&std::abs(bitmap.dsBm.bmHeight)==LONG(job.contentHeight),"UI text bitmap size mismatch");
    std::memset(bitmap.dsBm.bmBits,0,size_t(bitmap.dsBm.bmWidthBytes)*job.contentHeight);
    ComPtr<IDWriteRenderingParams> params;check(fonts.factory->CreateRenderingParams(&params),"UI text rendering parameters failed");
    ComPtr<TextRenderer> renderer;renderer.Attach(new TextRenderer(target.Get(),params.Get()));
    check(layout->Draw(nullptr,renderer.Get(),-float(job.offsetX),-float(job.offsetY)),"UI text shaping failed");
    GdiFlush();
    std::vector<uint8_t> pixels(size_t(job.contentWidth)*job.contentHeight*4);
    const bool topDown=bitmap.dsBmih.biHeight<0;
    for(uint32_t y=0;y<job.contentHeight;++y){auto source=static_cast<const uint8_t*>(bitmap.dsBm.bmBits)+size_t(topDown?y:job.contentHeight-1-y)*bitmap.dsBm.bmWidthBytes;
        for(uint32_t x=0;x<job.contentWidth;++x){const auto coverage=source[x*4+2];auto dest=pixels.data()+(size_t(y)*job.contentWidth+x)*4;dest[0]=dest[1]=dest[2]=dest[3]=coverage;}}
    return pixels;
}

}
PreparedCanvas prepareCanvasResources(gameuipaint::Plan plan,void *module,const std::function<bool()> &cancelled){
    auto cancel=[&]{require(!cancelled(),"UI canvas preparation cancelled");};cancel();
    require(plan.textureBytes<=MaxResidentBytes,"UI texture budget exceeded");
    PreparedCanvas result;result.plan=std::move(plan);
    uint64_t retained=0;
    auto append=[&](const auto &job,std::vector<uint8_t> pixels){
        cancel();const uint64_t padded=uint64_t(job.width)*job.height*4;
        require(retained+padded+pixels.size()<=MaxWorkingPixelBytes,"UI CPU pixel budget exceeded");
        auto value=pad(job.key,job.contentWidth,job.contentHeight,pixels);retained+=value.rgba.size();result.pixels.push_back(std::move(value));
    };
    for(const auto &job:result.plan.images){cancel();auto value=decodeImage(job,retained);retained+=value.rgba.size();result.pixels.push_back(std::move(value));}
    if(!result.plan.texts.empty()){
        Fonts fonts(static_cast<HINSTANCE>(module));
        for(const auto &job:result.plan.texts){cancel();const uint64_t transient=uint64_t(job.contentWidth)*job.contentHeight*8;require(retained+transient<=MaxWorkingPixelBytes,"UI CPU text budget exceeded");append(job,textPixels(job,fonts));}
    }
    cancel();validate(result.plan,result.pixels);return result;
}
}
