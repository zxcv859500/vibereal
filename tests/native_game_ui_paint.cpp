#include "../native/desktop/shared/game_ui_paint.hpp"
#include <cmath>
#include <fstream>
#include <iostream>
#include <limits>
#include <functional>
using namespace gameuipaint;
unsigned assertions=0;
void check(bool value,const std::string &message){++assertions;if(!value)throw std::runtime_error(message);}
void rejects(const std::function<void()> &f,const std::string &message){bool rejected=false;try{f();}catch(const std::exception &){rejected=true;}check(rejected,message);}
bool near(double a,double b){return std::abs(a-b)<0.00001;}
Json load(const char *path){std::ifstream stream(path);Json result;stream>>result;return result;}
std::vector<PixelBuffer> pixels(const Plan &p){std::vector<PixelBuffer> result;uint64_t retained=0;for(const auto &j:p.images){auto b=decodeImage(j,retained);retained+=b.rgba.size();result.push_back(std::move(b));}for(const auto &j:p.texts){auto b=pad(j.key,j.contentWidth,j.contentHeight,std::vector<uint8_t>(size_t(j.contentWidth)*j.contentHeight*4,128));retained+=b.rgba.size();result.push_back(std::move(b));}validate(p,result);return result;}
Json root(){return { {"id","root"},{"type","container"},{"rect",{0,0,100,100}},{"clip",{0,0,100,100}},{"visible",true},{"enabled",true},{"background","#00000000"} };}
Json projection(Json nodes){return {{"screenId","test"},{"modal",false},{"width",100},{"height",100},{"scale",1},{"nodes",nodes}};}
Json text(){return {{"id","text"},{"type","text"},{"rect",{0,0,100,100}},{"clip",{0,0,100,100}},{"visible",true},{"enabled",true},{"resolvedText","한글\nabc"},{"fontSize",20},{"align","center"},{"wrap",true},{"color","#80402080"}};}
std::vector<uint8_t> decodeBase64(const std::string &encoded){const std::string alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";std::vector<uint8_t> result;uint32_t value=0;int bits=0;for(char c:encoded){if(c=='=')break;const auto at=alphabet.find(c);if(at==std::string::npos)throw std::runtime_error("invalid fixture base64");value=(value<<6)|uint32_t(at);bits+=6;if(bits>=8){bits-=8;result.push_back(uint8_t(value>>bits));}}return result;}
int main(int argc,char **argv){try{
    check(argc==3,"two fixture files required");const Json fixtures=load(argv[1]),pngs=load(argv[2]);
    const auto &title=fixtures[0];const auto before=title.dump();
    auto plan=prepare(title.at("projection"),title.at("images"),900,600);
    check(near(plan.density,900.0/1280),"fit density");check(near(plan.viewport.y,46.875),"vertical letterbox");
    check(plan.draws.size()==5&&plan.images.size()==1&&plan.texts.size()==2,"all four widget kinds paint in order");
    check(plan.draws[0].texture.empty()&&plan.draws[1].texture=="text:title:0"&&plan.draws[2].texture=="image:logo"&&plan.draws[3].texture.empty()&&plan.draws[4].texture=="text:start:0","preorder and button background before text");
    check(near(plan.texts[0].fontSize,20*900.0/1280),"font uses projection and device scale once");
    check(near(plan.draws[0].vertices[0].r,(16.0/255)*(128.0/255))&&near(plan.draws[0].vertices[0].a,128.0/255),"premultiplied solid color");
    check(title.dump()==before,"plan preserves projection and library inputs");pixels(plan);
    const auto scaled=prepare(fixtures[2].at("projection"),fixtures[2].at("images"),900,600);
    check(near(scaled.texts[0].fontSize,plan.texts[0].fontSize),"same physical font through half-size projection");
    check(near(scaled.draws[1].vertices[0].x,plan.draws[1].vertices[0].x)&&near(scaled.draws[1].vertices[0].y,plan.draws[1].vertices[0].y),"no double layout scale");
    const auto hud=prepare(fixtures[1].at("projection"),fixtures[1].at("images"),1280,720);
    check(hud.texts[0].text=="23","resolved binding text used");
    check(hud.texts.back().text==std::string("한글\0끝",10),"embedded NUL text survives native plan");
    check(hud.draws[3].vertices[0].a==1,"disabled button is not arbitrarily dimmed");
    check(near(hud.draws.back().vertices[0].u,1.0/6)&&near(hud.draws.back().vertices[1].u,5.0/6),"real JS cover image keeps cropped source UV");
    auto image=title.at("projection").at("nodes")[2];image["rect"]={0,0,100,100};image["imageDest"]={0,0,100,100};image["clip"]={25,0,50,100};
    auto stretched=prepare(projection({root(),image}),title.at("images"),100,100);
    check(near(stretched.draws[0].vertices[0].u,.25)&&near(stretched.draws[0].vertices[1].u,.75),"clipping a stretched image adjusts UV");
    auto second=image;second["id"]="second";auto dedup=prepare(projection({root(),image,second}),title.at("images"),100,100);
    check(dedup.images.size()==1&&dedup.draws.size()==2&&dedup.textureBytes==8,"same image ID is uploaded once per bundle");
    auto n=text();n["rect"]={-10.25,5.25,120,40};n["clip"]={2.5,8.5,70.25,20.5};
    auto crop=prepare(projection({root(),n}),Json::array(),100,100);
    check(crop.texts.size()==1&&near(crop.texts[0].offsetX,12.25)&&near(crop.texts[0].offsetY,2.75),"fractional crop keeps full-layout origin");
    check(near(crop.texts[0].layoutWidth,120)&&crop.texts[0].contentWidth==71,"clip does not rewrap layout");
    check(near(crop.draws[0].vertices[0].x,-.95)&&near(crop.draws[0].vertices[0].y,.83),"fractional clip is final NDC");
    check(crop.draws[0].vertices[0].u>0&&crop.draws[0].vertices[0].v>0,"fractional tile edge retains fractional UV");
    n=text();n["rect"]={0,0,100,100};auto tiled=prepare(projection({root(),n}),Json::array(),2500,1200);
    check(tiled.texts.size()==4,"visible text splits into four 1024 tiles");
    check(near(tiled.texts[0].layoutWidth,tiled.texts[3].layoutWidth)&&near(tiled.texts[0].fontSize,tiled.texts[3].fontSize),"all tiles share full text layout");
    check(tiled.texts[1].offsetX>tiled.texts[0].offsetX&&tiled.texts[2].offsetY>tiled.texts[0].offsetY,"tile origins advance without changing layout");
    n["visible"]=false;check(prepare(projection({root(),n}),Json::array(),100,100).draws.empty(),"hidden text allocates nothing");
    n["visible"]=true;n["color"]="#ffffff00";check(prepare(projection({root(),n}),Json::array(),100,100).textureBytes==0,"transparent text allocates nothing");
    n=text();n["fontSize"]=96;rejects([&]{prepare(projection({root(),n}),Json::array(),8192,8192);},"oversized physical font is explicit error");
    n["fontSize"]=8;rejects([&]{prepare(projection({root(),n}),Json::array(),8192,8192);},"tiled text counts padded GPU bytes before allocation");
    auto invalid=title.at("projection");invalid["width"]=true;rejects([&]{prepare(invalid,title.at("images"),900,600);},"boolean width rejected");
    invalid=title.at("projection");invalid["nodes"][1]["resolvedText"]=std::string("\xed\xa0\x80",3);rejects([&]{prepare(invalid,title.at("images"),900,600);},"invalid UTF-8 rejected");
    invalid=title.at("projection");invalid["nodes"][2]["imageDest"]={0,0,2000,2000};rejects([&]{prepare(invalid,title.at("images"),900,600);},"image cannot escape its node bounds");
    auto sources=title.at("images");sources[0]["png"]="AAAA====";rejects([&]{prepare(title.at("projection"),sources,900,600);},"invalid base64 rejected");
    auto padded=pad("p",3,1,{255,0,0,255,0,128,0,128,0,0,64,64});
    check(padded.width==4&&padded.height==1&&padded.rgba.size()==16,"POT allocation dimensions");
    check(std::equal(padded.rgba.begin()+8,padded.rgba.begin()+12,padded.rgba.begin()+12),"POT padding extends last edge pixel");
    rejects([&]{pad("p",1,1,{255,0,0,128});},"straight alpha cannot enter premultiplied renderer");
    auto buffers=pixels(plan);auto bad=buffers;bad.pop_back();rejects([&]{validate(plan,bad);},"missing texture rejects whole candidate");
    bad=buffers;bad.push_back(bad.front());rejects([&]{validate(plan,bad);},"extra texture rejects whole candidate");
    bad=buffers;bad[1].key=bad[0].key;rejects([&]{validate(plan,bad);},"duplicate texture key rejects whole candidate");
    bad=buffers;bad.back().rgba[0]=0;rejects([&]{validate(plan,bad);},"opaque grayscale text mask rejected");
    for(uint32_t side:{0u,3u,2147483648u}){Plan p;p.pixelWidth=p.pixelHeight=100;ImageJob j;j.key="x";j.contentWidth=j.width=side;j.contentHeight=j.height=side?side:1;p.images.push_back(j);PixelBuffer b;b.key=j.key;b.width=j.width;b.height=j.height;rejects([&]{validate(p,{b});},"zero/NPOT/overflow dimensions rejected before byte arithmetic");}
    auto malformed=plan;malformed.draws[0].vertices[0].x=std::numeric_limits<float>::infinity();rejects([&]{validate(malformed,buffers);},"nonfinite GPU vertex rejected");
    for(const auto &item:pngs){
        auto imageNode=Json{{"id","i"},{"type","image"},{"rect",{0,0,100,100}},{"clip",{0,0,100,100}},{"visible",true},{"enabled",true},{"imageId","png"},{"imageSrc",{0,0,item.at("width"),item.at("height")}},{"imageDest",{0,0,100,100}},{"tint","#ffffffff"}};
        auto p=prepare(projection({root(),imageNode}),Json::array({{{"id","png"},{"name","PNG"},{"png",item.at("png")}}}),100,100);
        if(item.at("name")=="NPOT padded budget") {
            auto second=imageNode;second["id"]="second";second["imageId"]="secondImage";
            auto third=imageNode;third["id"]="third";third["imageId"]="thirdImage";
            auto library=Json::array({{{"id","png"},{"png",item.at("png")}},{{"id","secondImage"},{"png",item.at("png")}}});
            auto exact=prepare(projection({root(),imageNode,second}),library,100,100);
            check(exact.textureBytes==MaxResidentBytes,"exactly 32 MiB padded textures are accepted");
            library.push_back({{"id","thirdImage"},{"png",item.at("png")}});
            rejects([&]{prepare(projection({root(),imageNode,second,third}),library,100,100);},"padded texture bytes, not only decoded bytes, enforce 32 MiB");
        }
        if(item.value("reject",false)){rejects([&]{decodeImage(p.images[0]);},"reject malformed PNG "+item.at("name").get<std::string>());continue;}
        auto decoded=decodeImage(p.images[0]);const auto expected=item.at("expected").get<std::vector<uint8_t>>();
        check(std::equal(expected.begin(),expected.end(),decoded.rgba.begin()),"canonical PNG pixels "+item.at("name").get<std::string>());
        if(item.at("name")=="RGBA8 alpha") {
            const auto straight=decodeImage(p.images[0],0,false);
            check(straight.rgba[4]==0&&straight.rgba[5]==255&&straight.rgba[6]==0&&straight.rgba[7]==128,
                  "material PNG decode preserves unassociated RGB while UI decode stays premultiplied");
            const auto source=decodeBase64(item.at("png").get<std::string>());
            const auto material=decodeMaterialPNG("material",source,item.at("width"),item.at("height"),"top-left");
            check(material.rgba[5]==255&&material.rgba[7]==128,"PBR decoder preserves unassociated authored color");
        }
        if(item.at("name")=="UV origin rows"){
            const auto source=decodeBase64(item.at("png").get<std::string>());const auto expected=item.at("expected").get<std::vector<uint8_t>>();
            const auto top=decodeMaterialPNG("material",source,item.at("width"),item.at("height"),"top-left");
            const auto bottom=decodeMaterialPNG("material",source,item.at("width"),item.at("height"),"bottom-left");
            check(top.rgba==expected,"top-left material pixels preserve PNG rows");
            check(std::equal(expected.begin()+4,expected.end(),bottom.rgba.begin())&&std::equal(expected.begin(),expected.begin()+4,bottom.rgba.begin()+4),"bottom-left UV origin flips rows once");
            rejects([&]{decodeMaterialPNG("material",source,item.at("width"),item.at("height"),"sideways");},"unknown PBR UV origin rejected");
            rejects([&]{decodeMaterialPNG("material",source,item.at("width").get<uint32_t>()+1,item.at("height").get<uint32_t>(),"top-left");},"PBR dimensions must match PNG");
        }
        if(item.contains("expectedLast")) {
            const auto last=item.at("expectedLast").get<std::vector<uint8_t>>();
            check(std::equal(last.begin(),last.end(),decoded.rgba.end()-4),"maximum PNG final pixel");
            auto withRetained=decodeImage(p.images[0],MaxResidentBytes-decoded.rgba.size());
            check(withRetained.rgba==decoded.rgba,"maximum RGBA16 with retained-resource budget");
        }
        validate(p,{decoded});rejects([&]{decodeImage(p.images[0],UINT64_MAX);},"retained pixel budget cannot underflow");
        auto wrong=p.images[0];wrong.contentWidth=2049;rejects([&]{decodeImage(wrong);},"header dimension corruption rejected");
    }
    // A failed decode must release its allocator scope and permit the next one.
    pixels(plan);check(true,"decoder recovers after malformed and budget failures");
    std::cout<<"PASS "<<assertions<<" native UI paint/PNG assertions\n";return 0;
}catch(const std::exception &error){std::cerr<<"FAIL after "<<assertions<<" assertions: "<<error.what()<<"\n";return 1;}}
