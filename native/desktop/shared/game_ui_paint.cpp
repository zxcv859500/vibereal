#include "game_ui_paint.hpp"
#include <algorithm>
#include <cmath>
#include <limits>
#include <set>
#include <stdexcept>
#include <unordered_map>

namespace gameuipaint {
namespace {
void require(bool yes, const char *message) {
    if (!yes) throw std::runtime_error(message);
}
double number(const Json &value, double low, double high) {
    require(value.is_number(), "UI paint number required");
    const double result = value.get<double>();
    require(std::isfinite(result) && result >= low && result <= high, "UI paint number outside range");
    return result;
}
std::string string(const Json &value) {
    require(value.is_string(), "UI paint string required");
    return value.get<std::string>();
}
std::string identifier(const Json &value) {
    auto result = string(value);
    require(!result.empty() && result.size() <= 64, "UI paint identifier size");
    for (unsigned char c : result)
        require((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
                    (c >= '0' && c <= '9') || c == '_' || c == '-', "UI paint identifier syntax");
    return result;
}
bool boolean(const Json &value) {
    require(value.is_boolean(), "UI paint boolean required");
    return value.get<bool>();
}
void textString(const std::string &s) {
    size_t scalars = 0;
    for (size_t i=0; i<s.size();) {
        const uint8_t first = static_cast<uint8_t>(s[i++]);
        uint32_t value = first; unsigned more=0; uint32_t minimum=0;
        if (first < 0x80) {}
        else if (first >= 0xc2 && first <= 0xdf) { value=first&31;more=1;minimum=0x80; }
        else if (first >= 0xe0 && first <= 0xef) { value=first&15;more=2;minimum=0x800; }
        else if (first >= 0xf0 && first <= 0xf4) { value=first&7;more=3;minimum=0x10000; }
        else throw std::runtime_error("UI paint invalid UTF-8");
        require(i+more<=s.size(), "UI paint truncated UTF-8");
        for (unsigned j=0; j<more; ++j) {
            const uint8_t c=static_cast<uint8_t>(s[i++]);
            require((c&0xc0)==0x80,"UI paint invalid UTF-8 continuation"); value=(value<<6)|(c&63);
        }
        require(value>=minimum && value<=0x10ffff && !(value>=0xd800 && value<=0xdfff), "UI paint invalid Unicode scalar");
        require(++scalars<=1024, "UI paint text length");
    }
}
Rect rectangle(const Json &v) {
    require(v.is_array() && v.size()==4, "UI paint rectangle required");
    return {number(v[0],-1e12,1e12),number(v[1],-1e12,1e12),number(v[2],0,1e12),number(v[3],0,1e12)};
}
Rect intersect(Rect a, Rect b) {
    const double x=std::max(a.x,b.x), y=std::max(a.y,b.y);
    return {x,y,std::max(0.0,std::min(a.x+a.width,b.x+b.width)-x),
                std::max(0.0,std::min(a.y+a.height,b.y+b.height)-y)};
}
bool empty(Rect r) { return r.width<=0 || r.height<=0; }
using Color=std::array<float,4>;
Color color(const Json &v) {
    auto s=string(v);require(s.size()==9 && s[0]=='#',"UI paint color must be #RRGGBBAA");
    auto digit=[](char c)->unsigned { if(c>='0'&&c<='9')return unsigned(c-'0'); if(c>='A'&&c<='F')return unsigned(c-'A'+10); if(c>='a'&&c<='f')return unsigned(c-'a'+10);throw std::runtime_error("UI paint invalid color digit"); };
    Color result{};
    for(size_t i=0;i<4;++i)result[i]=float(digit(s[1+2*i])*16+digit(s[2+2*i]))/255.f;
    for(size_t i=0;i<3;++i)result[i]*=result[3];
    return result;
}
uint32_t powerOfTwo(uint32_t side) {
    require(side>0 && side<=MaxTextureSide,"UI texture side outside range");
    uint32_t result=1;while(result<side)result*=2;return result;
}
uint64_t textureBytes(uint32_t w,uint32_t h) { return uint64_t(w)*h*4; }
void reserve(Plan &plan,uint32_t w,uint32_t h) {
    const auto bytes=textureBytes(w,h);
    require(bytes<=MaxResidentBytes && plan.textureBytes<=MaxResidentBytes-bytes,
            "UI images and text exceed the 32 MiB GPU texture budget");
    require(plan.images.size()+plan.texts.size()<4096,"UI texture count exceeds 4096");
    plan.textureBytes+=bytes;
}
Rect physical(const Plan &p,Rect r) {
    return {p.viewport.x+r.x*p.density,p.viewport.y+r.y*p.density,r.width*p.density,r.height*p.density};
}
void quad(Plan &p,Rect full,Rect clipped,Rect uv,const std::string &key,Color tint) {
    if(empty(full)||empty(clipped)||tint[3]==0)return;
    const double l=(clipped.x-full.x)/full.width,t=(clipped.y-full.y)/full.height;
    const double r=(clipped.x+clipped.width-full.x)/full.width,b=(clipped.y+clipped.height-full.y)/full.height;
    auto vertex=[&](double x,double y,double u,double v) {
        return Vertex{float(2*x/p.pixelWidth-1),float(1-2*y/p.pixelHeight),float(u),float(v),tint[0],tint[1],tint[2],tint[3]};
    };
    const auto a=vertex(clipped.x,clipped.y,uv.x+l*uv.width,uv.y+t*uv.height);
    const auto c=vertex(clipped.x+clipped.width,clipped.y+clipped.height,uv.x+r*uv.width,uv.y+b*uv.height);
    const auto tr=vertex(clipped.x+clipped.width,clipped.y,uv.x+r*uv.width,uv.y+t*uv.height);
    const auto bl=vertex(clipped.x,clipped.y+clipped.height,uv.x+l*uv.width,uv.y+b*uv.height);
    require(p.draws.size()<8192,"UI draw count exceeds 8192");
    p.draws.push_back({key,{a,tr,c,a,c,bl}});
}
std::vector<uint8_t> base64(const std::string &s) {
    require(!s.empty() && s.size()%4==0 && s.size()<=4*((4194304u+2u)/3u),"UI PNG base64 size");
    auto digit=[](char c)->uint32_t { if(c>='A'&&c<='Z')return c-'A';if(c>='a'&&c<='z')return c-'a'+26;if(c>='0'&&c<='9')return c-'0'+52;if(c=='+')return 62;if(c=='/')return 63;throw std::runtime_error("UI PNG invalid base64"); };
    std::vector<uint8_t> out;out.reserve(s.size()/4*3);
    for(size_t i=0;i<s.size();i+=4) {
        const bool pad2=s[i+2]=='=',pad3=s[i+3]=='=';
        require((!pad2||pad3) && ((!pad2&&!pad3)||i+4==s.size()),"UI PNG base64 padding");
        const uint32_t a=digit(s[i]),b=digit(s[i+1]),c=pad2?0:digit(s[i+2]),d=pad3?0:digit(s[i+3]);
        require((!pad2||(b&15)==0) && (!pad3||pad2||(c&3)==0),"UI PNG noncanonical base64");
        const uint32_t value=(a<<18)|(b<<12)|(c<<6)|d;
        out.push_back(uint8_t(value>>16));if(!pad2)out.push_back(uint8_t(value>>8));if(!pad3)out.push_back(uint8_t(value));
    }
    require(out.size()<=4194304,"UI PNG byte limit");return out;
}
ImageJob png(const Json &image) {
    require(image.is_object(),"UI image object required");
    ImageJob job;job.imageID=identifier(image.at("id"));job.key="image:"+job.imageID;
    job.png=base64(string(image.at("png")));
    static const uint8_t signature[]={137,80,78,71,13,10,26,10};
    require(job.png.size()>=33 && std::equal(signature,signature+8,job.png.begin()),"UI PNG header");
    auto u32=[&](size_t n) {return (uint32_t(job.png[n])<<24)|(uint32_t(job.png[n+1])<<16)|(uint32_t(job.png[n+2])<<8)|job.png[n+3];};
    require(u32(8)==13 && job.png[12]=='I'&&job.png[13]=='H'&&job.png[14]=='D'&&job.png[15]=='R',"UI PNG IHDR");
    job.contentWidth=u32(16);job.contentHeight=u32(20);
    job.width=powerOfTwo(job.contentWidth);job.height=powerOfTwo(job.contentHeight);
    return job;
}
std::unordered_map<std::string,ImageJob> imageSources(const Json &images) {
    require(images.is_array()&&images.size()<=64,"UI image list limit");
    std::unordered_map<std::string,ImageJob> sources;uint64_t pngBytes=0,rgbaBytes=0;
    for(const auto &i:images) {
        auto job=png(i);pngBytes+=job.png.size();rgbaBytes+=textureBytes(job.contentWidth,job.contentHeight);
        require(pngBytes<=4194304 && rgbaBytes<=MaxResidentBytes,"UI image library byte budget");
        const auto imageID=job.imageID;
        require(sources.emplace(imageID,std::move(job)).second,"UI duplicate image ID");
    }
    return sources;
}
} // namespace

Plan prepare(const Json &projection,const Json &images,uint32_t pixelWidth,uint32_t pixelHeight) {
    require(projection.is_object() && projection.size()==6,"UI projection fields");
    identifier(projection.at("screenId"));boolean(projection.at("modal"));
    Plan p;p.pixelWidth=pixelWidth;p.pixelHeight=pixelHeight;
    require(pixelWidth>0&&pixelWidth<=16384&&pixelHeight>0&&pixelHeight<=16384,"UI canvas pixel size outside range");
    p.width=number(projection.at("width"),1,16384);p.height=number(projection.at("height"),1,16384);
    const double scale=number(projection.at("scale"),1.0/4096,16384);
    p.density=std::min(pixelWidth/p.width,pixelHeight/p.height);
    p.viewport={(pixelWidth-p.width*p.density)/2,(pixelHeight-p.height*p.density)/2,p.width*p.density,p.height*p.density};
    const auto sources=imageSources(images);
    const auto &nodes=projection.at("nodes");require(nodes.is_array()&&!nodes.empty()&&nodes.size()<=256,"UI node count");
    std::set<std::string> ids,usedImages;
    const Rect viewport{0,0,p.width,p.height};
    for(const auto &n:nodes) {
        require(n.is_object(),"UI paint node object");const auto id=identifier(n.at("id"));require(ids.insert(id).second,"UI duplicate node ID");
        const auto type=string(n.at("type"));require(type=="container"||type=="button"||type=="text"||type=="image","UI paint node type");
        const bool visible=boolean(n.at("visible"));boolean(n.at("enabled"));
        const Rect rect=rectangle(n.at("rect")),clip=intersect(rectangle(n.at("clip")),viewport),view=intersect(rect,clip);
        const bool paints=visible&&!empty(view);
        if(type=="container"||type=="button") {
            const auto tint=color(n.at("background"));
            if(paints)quad(p,physical(p,rect),physical(p,view),{0,0,1,1},"",tint);
        }
        if(type=="image") {
            const auto imageID=identifier(n.at("imageId"));const auto found=sources.find(imageID);require(found!=sources.end(),"UI paint image missing");
            const auto &job=found->second;const auto tint=color(n.at("tint"));
            const Rect src=rectangle(n.at("imageSrc")),dest=rectangle(n.at("imageDest"));
            require(src.x>=0&&src.y>=0&&src.x+src.width<=job.contentWidth+1e-7&&src.y+src.height<=job.contentHeight+1e-7,"UI paint image source bounds");
            require(dest.x>=rect.x-1e-7&&dest.y>=rect.y-1e-7&&dest.x+dest.width<=rect.x+rect.width+1e-7&&dest.y+dest.height<=rect.y+rect.height+1e-7,"UI paint image destination bounds");
            const auto shown=intersect(dest,clip);
            if(visible&&!empty(shown)&&!empty(src)&&tint[3]>0) {
                if(usedImages.insert(imageID).second){reserve(p,job.width,job.height);p.images.push_back(job);}
                quad(p,physical(p,dest),physical(p,shown),{src.x/job.width,src.y/job.height,src.width/job.width,src.height/job.height},job.key,tint);
            }
        }
        if(type=="text"||type=="button") {
            const auto text=string(n.at("resolvedText"));textString(text);const auto tint=color(n.at("color"));
            const auto align=string(n.at("align"));require(align=="left"||align=="center"||align=="right","UI paint text alignment");
            const bool wrap=boolean(n.at("wrap"));const double font=number(n.at("fontSize"),8,96);
            require(std::floor(font)==font,"UI paint integer font size");
            if(!paints||text.empty()||tint[3]==0)continue;
            const auto full=physical(p,rect),shown=physical(p,view);
            const double fontPixels=font*scale*p.density;
            require(std::isfinite(fontPixels)&&fontPixels>0&&fontPixels<=4096,"UI text exceeds 4096 pixel font size");
            const int64_t left=int64_t(std::floor(shown.x)),top=int64_t(std::floor(shown.y));
            const int64_t right=int64_t(std::ceil(shown.x+shown.width)),bottom=int64_t(std::ceil(shown.y+shown.height));
            unsigned tile=0;
            for(int64_t y=top;y<bottom;y+=TextTileSide)for(int64_t x=left;x<right;x+=TextTileSide) {
                TextJob job;job.key="text:"+id+":"+std::to_string(tile++);job.nodeID=id;job.text=text;job.align=align;job.wrap=wrap;
                job.fontSize=fontPixels;job.layoutWidth=full.width;job.layoutHeight=full.height;
                job.offsetX=double(x)-full.x;job.offsetY=double(y)-full.y;
                job.contentWidth=uint32_t(std::min<int64_t>(TextTileSide,right-x));job.contentHeight=uint32_t(std::min<int64_t>(TextTileSide,bottom-y));
                job.width=powerOfTwo(job.contentWidth);job.height=powerOfTwo(job.contentHeight);reserve(p,job.width,job.height);
                const Rect tileRect{double(x),double(y),double(job.contentWidth),double(job.contentHeight)};
                quad(p,tileRect,intersect(tileRect,shown),{0,0,double(job.contentWidth)/job.width,double(job.contentHeight)/job.height},job.key,tint);
                p.texts.push_back(std::move(job));
            }
        }
    }
    return p;
}

Plan prepareScreens(const Json &projections,const Json &images,uint32_t pixelWidth,uint32_t pixelHeight) {
    require(projections.is_array()&&projections.size()<=16,"UI screen list limit");
    require(pixelWidth>0&&pixelWidth<=16384&&pixelHeight>0&&pixelHeight<=16384,"UI canvas pixel size outside range");
    Plan result;result.pixelWidth=pixelWidth;result.pixelHeight=pixelHeight;
    result.width=pixelWidth;result.height=pixelHeight;result.density=1;
    result.viewport={0,0,double(pixelWidth),double(pixelHeight)};
    if(projections.empty()){imageSources(images);return result;}
    std::set<std::string> screens,imagesUsed;
    double scale=0;size_t totalNodes=0;
    for(const auto &projection:projections) {
        const auto &nodes=projection.at("nodes");
        require(nodes.is_array()&&nodes.size()<=512-totalNodes,"UI combined node count exceeds 512");
        totalNodes+=nodes.size();
        auto part=prepare(projection,images,pixelWidth,pixelHeight);
        const auto screen=identifier(projection.at("screenId"));
        require(screens.insert(screen).second,"UI duplicate screen ID");
        const double partScale=number(projection.at("scale"),1.0/4096,16384);
        if(screens.size()==1) {
            result.width=part.width;result.height=part.height;result.density=part.density;
            result.viewport=part.viewport;scale=partScale;
        } else {
            require(result.width==part.width&&result.height==part.height&&result.density==part.density&&scale==partScale,
                    "UI screens must share viewport and scale");
        }
        require(part.draws.size()<=8192-result.draws.size(),"UI combined draw count exceeds 8192");
        for(auto &job:part.images)if(imagesUsed.insert(job.imageID).second) {
            reserve(result,job.width,job.height);result.images.push_back(std::move(job));
        }
        for(auto &job:part.texts) {
            job.key="text:"+screen+":"+job.key.substr(5);
            reserve(result,job.width,job.height);result.texts.push_back(std::move(job));
        }
        for(auto &draw:part.draws) {
            if(draw.texture.compare(0,5,"text:")==0)draw.texture="text:"+screen+":"+draw.texture.substr(5);
            result.draws.push_back(std::move(draw));
        }
    }
    return result;
}

PixelBuffer pad(const std::string &key,uint32_t contentWidth,uint32_t contentHeight,const std::vector<uint8_t> &rgba,bool premultiplied) {
    const uint32_t w=powerOfTwo(contentWidth),h=powerOfTwo(contentHeight);
    require(rgba.size()==textureBytes(contentWidth,contentHeight),"UI decoded pixel byte count");
    if(premultiplied)for(size_t i=0;i<rgba.size();i+=4)require(rgba[i]<=rgba[i+3]&&rgba[i+1]<=rgba[i+3]&&rgba[i+2]<=rgba[i+3],"UI pixels must be premultiplied RGBA");
    PixelBuffer out{key,w,h,std::vector<uint8_t>(size_t(textureBytes(w,h)))};
    for(uint32_t y=0;y<h;++y)for(uint32_t x=0;x<w;++x) {
        const size_t from=(size_t(std::min(y,contentHeight-1))*contentWidth+std::min(x,contentWidth-1))*4;
        std::copy_n(rgba.data()+from,4,out.rgba.data()+(size_t(y)*w+x)*4);
    }
    return out;
}

void validate(const Plan &p,const std::vector<PixelBuffer> &buffers) {
    require(p.pixelWidth>0&&p.pixelWidth<=16384&&p.pixelHeight>0&&p.pixelHeight<=16384,"UI prepared canvas size");
    require(p.textureBytes<=MaxResidentBytes && p.images.size()+p.texts.size()<=4096 && p.images.size()+p.texts.size()==buffers.size(),"UI prepared texture count/budget");
    std::unordered_map<std::string,std::array<uint32_t,2>> expected;
    std::set<std::string> textKeys;
    auto dimensions=[&](const auto &j,uint32_t maxContent) {
        // Two valid 64-byte IDs plus namespace and tile suffix for runtime.
        require(!j.key.empty()&&j.key.size()<=144,"UI prepared resource key");
        require(j.contentWidth>0&&j.contentWidth<=maxContent&&j.contentHeight>0&&j.contentHeight<=maxContent,"UI prepared content dimensions");
        require(j.width==powerOfTwo(j.contentWidth)&&j.height==powerOfTwo(j.contentHeight),"UI prepared POT dimensions");
    };
    for(const auto &j:p.images){dimensions(j,MaxTextureSide);require(expected.emplace(j.key,std::array<uint32_t,2>{j.width,j.height}).second,"UI image key collision");}
    for(const auto &j:p.texts){dimensions(j,TextTileSide);require(expected.emplace(j.key,std::array<uint32_t,2>{j.width,j.height}).second,"UI text key collision");textKeys.insert(j.key);}
    uint64_t bytes=0;std::set<std::string> seen;
    for(const auto &b:buffers) {
        const auto e=expected.find(b.key);
        require(e!=expected.end()&&seen.insert(b.key).second&&e->second[0]==b.width&&e->second[1]==b.height,"UI prepared texture identity/size");
        require(b.rgba.size()==textureBytes(b.width,b.height),"UI prepared texture bytes");bytes+=b.rgba.size();
        require(bytes<=MaxResidentBytes,"UI prepared texture budget");
        const bool coverage=textKeys.count(b.key)!=0;
        for(size_t i=0;i<b.rgba.size();i+=4) {
            require(b.rgba[i]<=b.rgba[i+3]&&b.rgba[i+1]<=b.rgba[i+3]&&b.rgba[i+2]<=b.rgba[i+3],"UI prepared premultiplication");
            if(coverage)require(b.rgba[i]==b.rgba[i+3]&&b.rgba[i+1]==b.rgba[i+3]&&b.rgba[i+2]==b.rgba[i+3],"UI text must be white coverage RGBA");
        }
    }
    require(bytes==p.textureBytes,"UI prepared texture accounting");
    require(p.draws.size()<=8192,"UI prepared draw count");
    for(const auto &d:p.draws) {
        require(d.texture.empty()||seen.count(d.texture),"UI draw references missing texture");
        for(const auto &v:d.vertices) {
            require(std::isfinite(v.x)&&std::isfinite(v.y)&&v.x>=-1.000001f&&v.x<=1.000001f&&v.y>=-1.000001f&&v.y<=1.000001f,"UI prepared vertex bounds");
            require(std::isfinite(v.u)&&std::isfinite(v.v)&&v.u>=0&&v.u<=1.000001f&&v.v>=0&&v.v<=1.000001f,"UI prepared texture coordinates");
            require(std::isfinite(v.r)&&std::isfinite(v.g)&&std::isfinite(v.b)&&std::isfinite(v.a)&&v.a>=0&&v.a<=1&&v.r>=0&&v.r<=v.a&&v.g>=0&&v.g<=v.a&&v.b>=0&&v.b<=v.a,"UI prepared premultiplied tint");
        }
    }
}
} // namespace gameuipaint
