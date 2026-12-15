#pragma once
// Platform-independent runtime catalog/registry validation. Geometry ownership and
// GPU allocation stay with the platform. This state machine never retains views.
#include "../windows/vendor/json.hpp"
#include <array>
#include <cmath>
#include <cstdint>
#include <functional>
#include <map>
#include <memory>
#include <optional>
#include <set>
#include <stdexcept>
#include <string>
#include <vector>
#include "viewport_alpha.hpp"

namespace runtimecatalog {
using Json = nlohmann::json;
constexpr uint64_t MaxInteger = 9007199254740991ULL;
constexpr size_t MaxVertices = 600000, MaxActors = 256, MaxPrototypes = 4352;
inline void require(bool ok, const char *message) { if (!ok) throw std::runtime_error(message); }
inline void fields(const Json &j, std::initializer_list<const char *> allowed,
                   std::initializer_list<const char *> required) {
    require(j.is_object(), "runtime object required");
    for (auto i=j.begin(); i!=j.end(); ++i) {
        bool found=false; for (auto key:allowed) if (i.key()==key) found=true;
        require(found,"unknown runtime field");
    }
    for (auto key:required) require(j.contains(key),"missing runtime field");
}
inline std::string id(const Json &j) {
    require(j.is_string(),"runtime ID type"); const auto s=j.get<std::string>();
    require(!s.empty() && s.size()<=64,"runtime ID size");
    for (unsigned char c:s) require((c>='a'&&c<='z')||(c>='A'&&c<='Z')||
        (c>='0'&&c<='9')||c=='_'||c=='-',"runtime ID character");
    return s;
}
inline uint64_t integer(const Json &j,uint64_t low=0,uint64_t high=MaxInteger) {
    require(j.is_number_integer() && (j.is_number_unsigned() || j.get<int64_t>()>=0),"runtime integer type");
    const auto n=j.get<uint64_t>(); require(n>=low && n<=high,"runtime integer range"); return n;
}
inline bool boolean(const Json &j) {require(j.is_boolean(),"runtime boolean type");return j.get<bool>();}
inline void array(const Json &j,size_t max) {require(j.is_array() && j.size()<=max,"runtime array size/type");}
inline double number(const Json &j,double bound) {
    require(j.is_number(),"runtime number type"); const auto n=j.get<double>();
    require(std::isfinite(n)&&std::abs(n)<=bound,"runtime number range"); return n;
}
template<size_t N> inline std::array<double,N> vector(const Json &j,double bound) {
    require(j.is_array() && j.size()==N,"runtime vector size"); std::array<double,N> result{};
    for(size_t i=0;i<N;++i)result[i]=number(j[i],bound); return result;
}
struct AuthoredLight {
    std::string objectId,kind;
    std::array<float,3> color{};
    float intensity=0,distance=0,angle=.5f,penumbra=0,decay=2;
    bool castShadow=false;
    int shadowResolution=512;
};
struct ResolvedLight {
    std::string objectId,kind;
    std::array<float,3> color{},position{},direction{};
    float intensity=0,distance=0,angle=.5f,penumbra=0,decay=2;
    bool castShadow=false;
    int shadowResolution=512;
};
inline float linearChannel(unsigned value) {
    const float c=static_cast<float>(value)/255.f;
    return c<=.04045f?c/12.92f:std::pow((c+.055f)/1.055f,2.4f);
}
inline std::vector<AuthoredLight> parseAuthoredLights(const Json &entries,const std::set<std::string> *owners=nullptr,bool allowUnsupportedShadows=false) {
    array(entries,8);std::vector<AuthoredLight> result;std::set<std::string> seen;
    for(const auto &entry:entries){
        fields(entry,{"objectId","kind","color","intensity","distance","angle","penumbra","decay","castShadow","shadowResolution"},
                      {"objectId","kind","color","intensity","distance","angle","penumbra","decay","castShadow","shadowResolution"});
        AuthoredLight light;light.objectId=id(entry.at("objectId"));light.kind=entry.at("kind").get<std::string>();
        require((light.kind=="directional"||light.kind=="point"||light.kind=="spot")&&seen.insert(light.objectId).second,"runtime light kind/duplicate");
        if(owners)require(owners->count(light.objectId),"runtime light actor reference");
        const auto color=entry.at("color").get<std::string>();require(color.size()==7&&color[0]=='#',"runtime light color");
        for(size_t i=0;i<3;++i){unsigned value=0;for(size_t j=1+i*2;j<3+i*2;++j){const char c=color[j];unsigned digit=c>='0'&&c<='9'?unsigned(c-'0'):c>='a'&&c<='f'?unsigned(c-'a'+10):c>='A'&&c<='F'?unsigned(c-'A'+10):16;require(digit<16,"runtime light color digit");value=value*16+digit;}light.color[i]=linearChannel(value);}
        light.intensity=static_cast<float>(number(entry.at("intensity"),50));light.distance=static_cast<float>(number(entry.at("distance"),100));
        light.angle=static_cast<float>(number(entry.at("angle"),1.55));light.penumbra=static_cast<float>(number(entry.at("penumbra"),1));light.decay=static_cast<float>(number(entry.at("decay"),2));
        require(light.intensity>=0&&light.distance>=0&&light.angle>=.01f&&light.penumbra>=0&&light.penumbra<=1&&light.decay>=0,"runtime light range");
        require(entry.at("castShadow").is_boolean(),"runtime light shadow flag");
        light.castShadow=entry.at("castShadow").get<bool>();
        light.shadowResolution=static_cast<int>(integer(entry.at("shadowResolution"),256,2048));
        require(light.shadowResolution==256||light.shadowResolution==512||light.shadowResolution==1024||light.shadowResolution==2048,"runtime light shadow resolution");
        require(allowUnsupportedShadows||!light.castShadow||light.kind=="directional","native point/spot shadows unsupported");
        result.push_back(std::move(light));
    }
    return result;
}
inline ResolvedLight resolveLight(const AuthoredLight &light,const std::array<float,16> &matrix) {
    ResolvedLight result;result.objectId=light.objectId;result.kind=light.kind;result.color=light.color;result.intensity=light.intensity;result.distance=light.distance;result.angle=light.angle;result.penumbra=light.penumbra;result.decay=light.decay;result.castShadow=light.castShadow;result.shadowResolution=light.shadowResolution;
    for(size_t i=0;i<3;++i){result.position[i]=matrix[12+i];result.direction[i]=-matrix[4+i];}
    const float length=std::sqrt(result.direction[0]*result.direction[0]+result.direction[1]*result.direction[1]+result.direction[2]*result.direction[2]);
    require(std::isfinite(length)&&length>1e-8f,"runtime light direction");for(auto &v:result.direction)v/=length;
    return result;
}
inline std::string base36(uint64_t n) {
    std::string s; do{s.insert(s.begin(),"0123456789abcdefghijklmnopqrstuvwxyz"[n%36]);n/=36;}while(n);return s;
}
struct Actor {
    std::string id,prototypeId,parentId; uint64_t generation=0; bool active=false;
    bool operator==(const Actor &a)const{return id==a.id&&prototypeId==a.prototypeId&&parentId==a.parentId&&generation==a.generation&&active==a.active;}
};
struct Registry {
    std::string session,levelId; uint64_t revision=0,nextGeneration=1;
    std::map<std::string,Actor> actors; std::map<std::string,bool> effective;
};
struct Context {std::string session,levelId;std::map<std::string,bool> prototypes;std::map<std::string,Actor> seed;};
inline Actor actor(const Json &j,bool dynamic) {
    if(dynamic)fields(j,{"id","generation","prototypeId","parentId","active"},{"id","generation","prototypeId","active"});
    else fields(j,{"id","prototypeId","parentId","active"},{"id","prototypeId","active"});
    Actor a; a.id=id(j.at("id"));a.prototypeId=id(j.at("prototypeId"));a.active=boolean(j.at("active"));
    if(j.contains("parentId"))a.parentId=id(j.at("parentId"));
    if(dynamic)a.generation=integer(j.at("generation"),0,MaxInteger-1); return a;
}
inline void validateRegistry(Registry &r,const Context &c) {
    require(r.session==c.session&&r.levelId==c.levelId&&r.actors.size()<=MaxActors,"runtime registry context");
    for(const auto &[key,a]:r.actors){
        require(a.generation<r.nextGeneration&&c.prototypes.count(a.prototypeId),"runtime actor prototype/generation");
        const auto seed=c.seed.find(key);
        if(!a.generation)require(seed!=c.seed.end()&&seed->second.prototypeId==a.prototypeId&&seed->second.parentId==a.parentId,"runtime authored identity");
        else {
            require(seed==c.seed.end(),"runtime authored ID collision");
            const auto prefix="rt_"+base36(a.generation)+"_"; bool canonical=false;
            for(size_t ordinal=0;ordinal<MaxActors;++ordinal)if(key==prefix+base36(ordinal)){canonical=true;break;}
            require(canonical,"runtime dynamic ID");
            auto root=r.actors.find(prefix+"0");require(root!=r.actors.end()&&root->second.generation==a.generation,"runtime generation root");
            auto parent=r.actors.find(a.parentId);
            if(key!=prefix+"0")require(parent!=r.actors.end()&&parent->second.generation==a.generation,"runtime generation parent");
            else if(!a.parentId.empty())require(parent!=r.actors.end()&&parent->second.generation<a.generation,"runtime external parent generation");
        }
    }
    size_t controllers=0;
    for(const auto &[key,a]:r.actors){
        auto cursor=key;bool active=true;std::set<std::string> seen;
        while(!cursor.empty()){
            require(seen.insert(cursor).second&&seen.size()<=32,"runtime parent cycle/depth");
            const auto found=r.actors.find(cursor);require(found!=r.actors.end(),"runtime missing parent");
            active=active&&found->second.active;cursor=found->second.parentId;
        }
        r.effective[key]=active;if(active&&c.prototypes.at(a.prototypeId))require(++controllers<=1,"runtime active controllers");
    }
}
inline Context context(const Json &j) {
    fields(j,{"session","levelId","catalog","actors"},{"session","levelId","catalog","actors"});
    Context c;c.session=id(j.at("session"));c.levelId=id(j.at("levelId"));array(j.at("catalog"),MaxPrototypes);array(j.at("actors"),MaxActors);
    for(const auto &p:j.at("catalog")){
        fields(p,{"id","controller"},{"id","controller"});require(c.prototypes.emplace(id(p.at("id")),boolean(p.at("controller"))).second,"duplicate runtime prototype");
    }
    for(const auto &entry:j.at("actors")){auto a=actor(entry,false);require(c.seed.emplace(a.id,a).second,"duplicate runtime seed");}
    Registry initial{c.session,c.levelId,0,1,c.seed,{}};validateRegistry(initial,c);return c;
}
inline Registry initialRegistry(const Context &c){Registry r{c.session,c.levelId,0,1,c.seed,{}};validateRegistry(r,c);return r;}
inline Registry registry(const Json &j,const Context &c){
    fields(j,{"session","levelId","revision","nextGeneration","actors"},{"session","levelId","revision","nextGeneration","actors"});
    Registry r;r.session=id(j.at("session"));r.levelId=id(j.at("levelId"));r.revision=integer(j.at("revision"));r.nextGeneration=integer(j.at("nextGeneration"),1);array(j.at("actors"),MaxActors);
    for(const auto &entry:j.at("actors")){auto a=actor(entry,true);require(r.actors.emplace(a.id,a).second,"duplicate runtime actor");}
    validateRegistry(r,c);return r;
}
inline void transition(const Registry &a,const Registry &b){
    require(a.session==b.session&&a.levelId==b.levelId&&b.revision>=a.revision&&b.nextGeneration>=a.nextGeneration,"runtime registry regression");
    if(a.revision==b.revision){require(a.nextGeneration==b.nextGeneration&&a.actors==b.actors,"runtime same revision changed");return;}
    for(const auto &[key,actor]:b.actors){
        const auto old=a.actors.find(key);
        if(old!=a.actors.end())require(old->second.generation==actor.generation&&old->second.prototypeId==actor.prototypeId&&old->second.parentId==actor.parentId,"runtime surviving identity changed");
        else require(actor.generation>=a.nextGeneration,"runtime actor resurrection");
    }
}
struct ResourceView {
    std::string id;const float *data=nullptr;size_t vertexCount=0;const uint32_t *indices=nullptr;size_t indexCount=0;
    size_t stride=6;bool pbr=false;float roughness=.96f,metalness=0;std::string textureId,normalTextureId,metalRoughnessTextureId;
    viewportalpha::Mode alphaMode=viewportalpha::Mode::Opaque;float alphaCutoff=.5f;
};
struct Resource {std::string id;size_t vertexCount=0,drawCount=0,stride=6;bool pbr=false;float roughness=.96f,metalness=0;std::string textureId,normalTextureId,metalRoughnessTextureId;viewportalpha::Mode alphaMode=viewportalpha::Mode::Opaque;float alphaCutoff=.5f;};
class State;
struct Catalog {
    std::string epoch,theme;uint64_t revision=0;Context config;size_t environment=0,residentVertices=0,residentDrawElements=0;
    std::vector<Resource> resources;std::map<std::string,std::optional<size_t>> prototypeResources;std::vector<AuthoredLight> lights;
  private:
    Catalog()=default;Catalog(const Catalog&)=delete;friend class State;
    const State *owner=nullptr;Json header;
};
using CatalogPtr=std::shared_ptr<const Catalog>;
struct Draw {size_t resource=0;std::string actorId;uint64_t generation=0;std::array<float,16> matrix{};};
struct FramePlan {
    CatalogPtr catalog;Registry registry;std::vector<Draw> draws;std::vector<ResolvedLight> lights;std::array<float,3> cameraFocus{};size_t drawVertices=0;
  private:
    FramePlan()=default;FramePlan(const FramePlan&)=delete;friend class State;uint64_t serial=0;const State *owner=nullptr;
};
using FramePtr=std::shared_ptr<const FramePlan>;
class State {
    CatalogPtr pending_,published_,preparing_;FramePtr frame_;
    std::string epoch_;uint64_t revision_=0,serial_=0;bool gate_=false;
  public:
    State()=default;State(const State&)=delete;State&operator=(const State&)=delete;
    CatalogPtr pending()const{return pending_;} CatalogPtr published()const{return published_;}
    CatalogPtr preparing()const{return preparing_;}
    FramePtr frame()const{return frame_;}bool receiving()const{return gate_;}
    CatalogPtr validatePrepare(const Json &header,const std::vector<ResourceView>&views,
                           const std::function<bool(const Catalog&)> &equalBytes={})const{
        fields(header,{"type","visitEpoch","resourceRevision","registryConfig","theme","environmentMeshKey","prototypeMeshes","textures","lights"},
                      {"type","visitEpoch","resourceRevision","registryConfig","theme","environmentMeshKey","prototypeMeshes"});
        require(header.at("type")=="runtimePrepare","runtime prepare type");
        auto result=std::shared_ptr<Catalog>(new Catalog);result->owner=this;result->header=header;
        result->epoch=id(header.at("visitEpoch"));result->revision=integer(header.at("resourceRevision"),1);result->config=context(header.at("registryConfig"));
        require(header.at("theme").is_string(),"runtime theme type");result->theme=header.at("theme").get<std::string>();
        require(result->theme=="grove"||result->theme=="dusk"||result->theme=="frost","runtime theme");
        if(header.contains("lights")){std::set<std::string> owners;for(const auto &[key,value]:result->config.seed)owners.insert(key);result->lights=parseAuthoredLights(header.at("lights"),&owners);}
        std::map<std::string,bool> textures;size_t texturePNGBytes=0;uint64_t textureRGBABytes=0;
        if(header.contains("textures")){
            const auto &entries=header.at("textures");array(entries,128);
            for(const auto &entry:entries){
                fields(entry,{"id","width","height","png","uvOrigin"},{"id","width","height","png","uvOrigin"});
                const auto key=id(entry.at("id"));const auto width=integer(entry.at("width"),1,2048),height=integer(entry.at("height"),1,2048);
                require(entry.at("png").is_string()&&entry.at("uvOrigin").is_string(),"runtime texture fields");
                const auto &png=entry.at("png").get_ref<const std::string &>();const auto &origin=entry.at("uvOrigin").get_ref<const std::string &>();
                require(!png.empty()&&png.size()<=5592408&&png.size()%4==0&&(origin=="top-left"||origin=="bottom-left"),"runtime texture bytes/origin");
                size_t padding=0;for(size_t i=0;i<png.size();++i){const unsigned char c=png[i];if(c=='=')require(++padding<=2&&i>=png.size()-2,"runtime texture base64 padding");else require(!padding&&((c>='A'&&c<='Z')||(c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='+'||c=='/'),"runtime texture base64 character");}
                require(textures.emplace(key,true).second,"duplicate runtime texture");texturePNGBytes+=png.size();textureRGBABytes+=width*height*4;
                require(texturePNGBytes<=16777216&&textureRGBABytes<=33554432,"runtime texture catalog budget");
            }
        }
        std::set<std::string> usedTextures;
        const auto environment=id(header.at("environmentMeshKey"));std::map<std::string,size_t> resources;
        require(views.size()<=MaxPrototypes+1,"runtime resources count");
        for(const auto &v:views){
            const size_t drawCount=v.indexCount?v.indexCount:v.vertexCount;
            const bool validAlphaMode=v.alphaMode==viewportalpha::Mode::Opaque||v.alphaMode==viewportalpha::Mode::Mask||v.alphaMode==viewportalpha::Mode::Blend;
            require(id(Json(v.id))==v.id&&v.vertexCount>=3&&v.vertexCount<=MaxVertices-result->residentVertices&&
                    drawCount>=3&&drawCount%3==0&&drawCount<=MaxVertices-result->residentDrawElements&&
                    (v.indexCount==0?v.vertexCount%3==0:v.indices!=nullptr),"runtime resource budget");
            require(v.vertexCount==0||v.data!=nullptr,"runtime resource data");
            const bool textured=!v.textureId.empty()||!v.normalTextureId.empty()||!v.metalRoughnessTextureId.empty();
            require(v.stride==(textured?11u:v.pbr?9u:6u)&&(!textured||v.pbr)&&std::isfinite(v.roughness)&&v.roughness>=0&&v.roughness<=1&&std::isfinite(v.metalness)&&v.metalness>=0&&v.metalness<=1&&validAlphaMode&&std::isfinite(v.alphaCutoff)&&v.alphaCutoff>=0&&v.alphaCutoff<=1&&((v.alphaMode==viewportalpha::Mode::Opaque)||!v.textureId.empty()),"runtime material format");
            for(const auto &textureId:{v.textureId,v.normalTextureId,v.metalRoughnessTextureId})if(!textureId.empty()){require(textures.count(textureId),"runtime texture reference");usedTextures.insert(textureId);}
            require(resources.emplace(v.id,result->resources.size()).second,"duplicate runtime resource");
            for(size_t i=0;i<v.vertexCount*v.stride;++i){const size_t component=i%v.stride;require(std::isfinite(v.data[i])&&std::abs(v.data[i])<=1e6f&&(component<3||(component<6&&v.data[i]>=0&&v.data[i]<=1)||((v.pbr&&component>=6&&component<9)&&v.data[i]>=-1&&v.data[i]<=1)||(v.pbr&&v.stride==11&&component>=9)),"runtime resource position/color/normal/UV range");}
            if(v.pbr)for(size_t i=0;i<v.vertexCount;++i){const float x=v.data[i*v.stride+6],y=v.data[i*v.stride+7],z=v.data[i*v.stride+8],length=x*x+y*y+z*z;require(length>=.8f&&length<=1.2f,"runtime PBR normal");}
            for(size_t i=0;i<v.indexCount;++i)require(v.indices[i]<v.vertexCount,"runtime index outside resource");
            result->resources.push_back({v.id,v.vertexCount,drawCount,v.stride,v.pbr,v.roughness,v.metalness,v.textureId,v.normalTextureId,v.metalRoughnessTextureId,v.alphaMode,v.alphaCutoff});result->residentVertices+=v.vertexCount;result->residentDrawElements+=drawCount;
        }
        require(usedTextures.size()==textures.size(),"runtime unused texture");
        require(resources.count(environment),"runtime environment resource");result->environment=resources.at(environment);
        const auto &mapping=header.at("prototypeMeshes");array(mapping,MaxPrototypes);require(mapping.size()==result->config.prototypes.size(),"runtime prototype resource set");
        std::set<size_t> used{result->environment};
        for(const auto &entry:mapping){
            fields(entry,{"prototypeId","meshKey"},{"prototypeId","meshKey"});const auto prototype=id(entry.at("prototypeId"));
            require(result->config.prototypes.count(prototype)&&!result->prototypeResources.count(prototype),"runtime unknown/duplicate prototype mapping");
            std::optional<size_t> index;
            if(!entry.at("meshKey").is_null()){
                const auto key=id(entry.at("meshKey"));require(resources.count(key)&&key!=environment,"runtime prototype mesh key");index=resources.at(key);used.insert(*index);
            }
            result->prototypeResources.emplace(prototype,index);
        }
        require(used.size()==resources.size(),"runtime unused resource");
        if(result->epoch==epoch_){
            const auto existing=preparing_?preparing_:(pending_?pending_:published_);
            require((gate_||preparing_)&&existing&&existing->epoch==result->epoch&&existing->revision==result->revision&&existing->header==header&&existing->resources.size()==result->resources.size(),"runtime repeated epoch changed/cancelled");
            for(size_t i=0;i<result->resources.size();++i){const auto&a=existing->resources[i];const auto&b=result->resources[i];require(a.id==b.id&&a.vertexCount==b.vertexCount&&a.stride==b.stride&&a.pbr==b.pbr&&a.roughness==b.roughness&&a.metalness==b.metalness&&a.textureId==b.textureId&&a.normalTextureId==b.normalTextureId&&a.metalRoughnessTextureId==b.metalRoughnessTextureId&&a.alphaMode==b.alphaMode&&a.alphaCutoff==b.alphaCutoff,"runtime repeated resources changed");}
            require(bool(equalBytes)&&equalBytes(*existing),"runtime repeated resource bytes changed");return existing;
        }
        require(result->revision>revision_,"runtime prepare resource revision regression");
        return result;
    }
    CatalogPtr planPrepare(const Json &header,const std::vector<ResourceView>&views,
                           const std::function<bool(const Catalog&)> &equalBytes={}){
        try {return validatePrepare(header,views,equalBytes);}
        catch (...) {
            // A valid new token is consumed even if its catalog cannot be staged.
            try {rejectPrepare(id(header.at("visitEpoch")),integer(header.at("resourceRevision"),1));}catch (...) {}
            throw;
        }
    }
    bool rejectPrepare(const std::string &epoch,uint64_t revision){
        if(revision<revision_ || (revision==revision_ && epoch!=epoch_))return false;
        std::string next=epoch;epoch_.swap(next);revision_=revision;
        pending_.reset();preparing_.reset();gate_=false;++serial_;return true;
    }
    // Call before allocating the new staged GPU bundle. Drop the platform's old
    // pending bundle here as well; the published bundle remains displayable.
    bool beginPrepare(CatalogPtr candidate){
        require(candidate&&candidate->owner==this,"foreign runtime catalog");
        if(candidate==preparing_||(gate_&&(candidate==pending_||candidate==published_)))return false;
        require(candidate->epoch!=epoch_&&candidate->revision>revision_,"runtime cancelled epoch/revision reuse");
        std::string nextEpoch=candidate->epoch;epoch_.swap(nextEpoch);revision_=candidate->revision;
        pending_.reset();preparing_=std::move(candidate);gate_=false;++serial_;return true;
    }
    void acceptPrepared(CatalogPtr candidate){
        require(candidate&&candidate==preparing_&&candidate->epoch==epoch_&&candidate->revision==revision_,"stale runtime prepare completion");
        pending_=std::move(candidate);preparing_.reset();gate_=true;++serial_;
    }
    bool cancel(const std::string &epoch,uint64_t revision){
        if(epoch!=epoch_||revision!=revision_)return false;
        pending_.reset();preparing_.reset();gate_=false;++serial_;return true;
    }
    void stop(){pending_.reset();preparing_.reset();gate_=false;++serial_;}
    void clear(){pending_.reset();published_.reset();preparing_.reset();frame_.reset();gate_=false;++serial_;}
    FramePtr planFrame(const Json &f)const{
        require(f.is_object(),"runtime frame object");
        // Coalesced old visits must not be interpreted using the new registry.
        if(!gate_)return {};
        require(f.contains("visitEpoch")&&f.at("visitEpoch").is_string(),"runtime frame epoch");
        if(f.at("visitEpoch")!=epoch_)return {};
        require(integer(f.at("resourceRevision"),1)==revision_,"runtime frame resource revision");
        require(f.dump().size()<=512u*1024u,"runtime frame size");
        fields(f,{"status","poses","hidden","playTime","logic","portal","visit","registry","camera","visitEpoch","resourceRevision"},
                 {"status","poses","hidden","playTime","registry","camera","visitEpoch","resourceRevision"});
        const auto catalog=pending_?pending_:published_;require(bool(catalog),"runtime catalog missing");
        auto result=std::shared_ptr<FramePlan>(new FramePlan);result->owner=this;result->serial=serial_;result->catalog=catalog;
        result->registry=registry(f.at("registry"),catalog->config);
        if(frame_&&frame_->catalog==catalog)transition(frame_->registry,result->registry);
        else transition(initialRegistry(catalog->config),result->registry);
        const auto &r=result->registry;array(f.at("hidden"),MaxActors);std::set<std::string> hidden;
        for(const auto &value:f.at("hidden")){auto key=id(value);require(r.actors.count(key)&&hidden.insert(key).second,"runtime hidden ID");}
        for(const auto &[key,active]:r.effective)require(active||hidden.count(key),"runtime inactive actor is visible");
        const auto &camera=f.at("camera");fields(camera,{"controller","focus"},{"controller","focus"});const auto focus=vector<3>(camera.at("focus"),1e6);
        std::string expectedController;for(const auto &[key,a]:r.actors)if(r.effective.at(key)&&catalog->config.prototypes.at(a.prototypeId))expectedController=key;
        const auto &controller=camera.at("controller");
        if(controller.is_null())require(expectedController.empty(),"runtime controller reference missing");
        else{
            fields(controller,{"session","levelId","actorId","generation"},{"session","levelId","actorId","generation"});
            const auto key=id(controller.at("actorId"));require(!expectedController.empty()&&key==expectedController&&id(controller.at("session"))==r.session&&id(controller.at("levelId"))==r.levelId&&integer(controller.at("generation"))==r.actors.at(key).generation,"runtime camera controller");
        }
        for(size_t i=0;i<3;++i)result->cameraFocus[i]=static_cast<float>(focus[i]);
        require(number(f.at("playTime"),1e12)>=0,"runtime play time");
        const auto &status=f.at("status");fields(status,{"mode","collected","goal","remaining","message"},{"mode","collected","goal","remaining","message"});
        require(status.at("mode")=="play"||status.at("mode")=="won"||status.at("mode")=="lost","runtime status mode");integer(status.at("collected"),0,256);integer(status.at("goal"),0,256);
        require(status.at("message").is_string()&&status.at("message").get_ref<const std::string&>().size()<=4096,"runtime status message");
        if(!status.at("remaining").is_null())require(number(status.at("remaining"),600)>=0,"runtime remaining");
        const std::array<float,16> identity{1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1};
        result->draws.push_back({catalog->environment,"",0,identity});result->drawVertices=catalog->resources[catalog->environment].drawCount;
        const auto &poses=f.at("poses");array(poses,MaxActors);require(poses.size()==r.actors.size(),"runtime pose set size");std::set<std::string> seen;std::map<std::string,std::array<float,16>> matrices;
        for(const auto &pose:poses){
            fields(pose,{"id","p","q","matrix"},{"id","p","q","matrix"});const auto key=id(pose.at("id"));
            require(r.actors.count(key)&&seen.insert(key).second,"runtime pose ID");const auto p=vector<3>(pose.at("p"),1e6);vector<4>(pose.at("q"),2);const auto m=vector<16>(pose.at("matrix"),1e6);
            const auto det=m[0]*(m[5]*m[10]-m[9]*m[6])-m[4]*(m[1]*m[10]-m[9]*m[2])+m[8]*(m[1]*m[6]-m[5]*m[2]);
            require(m[3]==0&&m[7]==0&&m[11]==0&&m[15]==1&&std::abs(det)>=1e-12&&p[0]==m[12]&&p[1]==m[13]&&p[2]==m[14],"runtime affine pose");
            std::array<float,16> lightMatrix{};for(size_t i=0;i<16;++i)lightMatrix[i]=static_cast<float>(m[i]);matrices.emplace(key,lightMatrix);
            if(key==expectedController)require(p==focus,"runtime camera position");
            const auto &a=r.actors.at(key);const auto resource=catalog->prototypeResources.at(a.prototypeId);
            if(resource&&r.effective.at(key)&&!hidden.count(key)){
                const auto count=catalog->resources[*resource].drawCount;require(count<=MaxVertices-result->drawVertices,"runtime draw budget");result->drawVertices+=count;
                Draw d{*resource,key,a.generation,{}};for(size_t i=0;i<16;++i)d.matrix[i]=static_cast<float>(m[i]);result->draws.push_back(std::move(d));
            }
        }
        for(const auto &light:catalog->lights){const auto actor=r.actors.find(light.objectId);if(actor==r.actors.end()||!r.effective.at(light.objectId)||hidden.count(light.objectId))continue;const auto matrix=matrices.find(light.objectId);require(matrix!=matrices.end(),"runtime light pose");result->lights.push_back(resolveLight(light,matrix->second));}
        return result;
    }
    // Validate before the platform's noexcept bundle swap. No allocation follows
    // the checks, so a rejected/stale transaction cannot partly publish a frame.
    void commitFrame(FramePtr plan){
        require(plan&&plan->owner==this&&plan->serial==serial_&&gate_&&plan->catalog==(pending_?pending_:published_),"stale runtime frame plan");
        published_=plan->catalog;pending_.reset();frame_=std::move(plan);++serial_;
    }
};
} // namespace runtimecatalog
