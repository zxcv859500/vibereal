#include "../native/desktop/shared/runtime_catalog.hpp"
#include "../native/desktop/shared/viewport_camera.hpp"
#include <fstream>
#include <iostream>
#include <cstring>
using namespace runtimecatalog;
static size_t checks=0;
static void check(bool ok,const char* name){++checks;if(!ok)throw std::runtime_error(name);}
template<class F>static void rejects(F f,const char*name){bool failed=false;try{f();}catch(const std::exception&){failed=true;}check(failed,name);}
static Json config(){return {{"session","run"},{"levelId","room"},{"catalog",Json::array({{{"id","box"},{"controller",false}},{{"id","hero"},{"controller",true}},{{"id","empty"},{"controller",false}}})},{"actors",Json::array({{{"id","a"},{"prototypeId","box"},{"active",true}},{{"id","h"},{"prototypeId","hero"},{"active",true}}})}};}
static Json prepare(std::string epoch="visit1",uint64_t revision=1){return {{"type","runtimePrepare"},{"visitEpoch",epoch},{"resourceRevision",revision},{"theme","grove"},{"registryConfig",config()},{"environmentMeshKey","env"},{"prototypeMeshes",Json::array({{{"prototypeId","box"},{"meshKey","mesh"}},{{"prototypeId","hero"},{"meshKey","mesh"}},{{"prototypeId","empty"},{"meshKey",nullptr}}})}};}
static Json initial(){auto c=config();Json actors=c["actors"];for(auto&a:actors)a["generation"]=0;return {{"session","run"},{"levelId","room"},{"revision",0},{"nextGeneration",1},{"actors",actors}};}
static Json makeFrame(Json r=initial(),std::string epoch="visit1",uint64_t revision=1){
    Json f={{"visitEpoch",epoch},{"resourceRevision",revision},{"registry",r},{"playTime",0},{"status",{{"mode","play"},{"collected",0},{"goal",0},{"remaining",nullptr},{"message",""}}},{"hidden",Json::array()},{"poses",Json::array()},{"camera",{{"controller",nullptr},{"focus",Json::array({0,0,0})}}}};
    auto c=context(config());auto reg=registry(r,c);
    for(const auto&a:r["actors"]){std::string key=a["id"];f["poses"].push_back({{"id",key},{"p",{0,0,0}},{"q",{0,0,0,1}},{"matrix",{1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1}}});if(!reg.effective[key])f["hidden"].push_back(key);if(reg.effective[key]&&c.prototypes.at(a["prototypeId"]))f["camera"]["controller"]={{"session","run"},{"levelId","room"},{"actorId",key},{"generation",a["generation"]}};}
    return f;
}
int main(int argc,char**argv){try{
    if(argc!=2)throw std::runtime_error("fixture path required");std::ifstream stream(argv[1]);Json fixture;stream>>fixture;
    size_t snapshots=0,coalesced=0;
    for(const auto&example:fixture.at("cases")){
        const auto c=context(example.at("config"));std::vector<Registry> history;
        for(const auto&step:example.at("steps")){auto r=registry(step.at("snapshot"),c);if(!history.empty())transition(history.back(),r);history.push_back(r);++snapshots;}
        for(const auto&gap:example.at("coalescedTransitions")){auto run=[&]{transition(history.at(gap.at("from").get<size_t>()),history.at(gap.at("to").get<size_t>()));};if(gap.at("valid").get<bool>()){run();++checks;}else rejects(run,"fixture invalid transition");++coalesced;}
    }
    std::vector<float> triangle(18,0);std::vector<ResourceView> resources{{"env",triangle.data(),3},{"mesh",triangle.data(),3}};
    State state;auto p=state.planPrepare(prepare(),resources);check(p->residentVertices==6,"unique resident resources");check(state.beginPrepare(p),"begin first");auto preparingDuplicate=state.planPrepare(prepare(),resources,[](const Catalog&){return true;});check(preparingDuplicate==p&&!state.beginPrepare(preparingDuplicate)&&state.preparing()==p,"async preparation duplicate keeps first upload");check(!state.planFrame(makeFrame()),"not ready before GPU stage");state.acceptPrepared(p);
    auto f=state.planFrame(makeFrame());check(f&&f->draws.size()==3&&f->drawVertices==9,"shared resource instanced draw");check(!state.published(),"plan does not publish");state.commitFrame(f);check(state.published()==p&&!state.pending(),"first atomic publish");rejects([&]{state.commitFrame(f);},"plan replay");
    auto same=makeFrame();std::reverse(same["registry"]["actors"].begin(),same["registry"]["actors"].end());std::reverse(same["poses"].begin(),same["poses"].end());state.commitFrame(state.planFrame(same));++checks;
    auto duplicate=state.planPrepare(prepare(),resources,[](const Catalog&){return true;});check(duplicate==p&&!state.beginPrepare(duplicate),"exact duplicate idempotent");
    auto bad=makeFrame();bad["registry"]["actors"][0]["active"]=false;bad["hidden"].push_back("a");rejects([&]{state.planFrame(bad);},"same revision semantic change");check(state.frame()->registry.revision==0,"failed frame unchanged");
    bad=makeFrame();bad["poses"][0]["matrix"][0]=0;rejects([&]{state.planFrame(bad);},"singular matrix");bad=makeFrame();bad["camera"]["focus"][0]=1;rejects([&]{state.planFrame(bad);},"camera mismatch");bad=makeFrame();bad["poses"].erase(0);rejects([&]{state.planFrame(bad);},"missing pose");
    auto next=initial();next["revision"]=3;next["nextGeneration"]=4;next["actors"].push_back({{"id","rt_3_0"},{"generation",3},{"prototypeId","empty"},{"active",true}});auto spawned=makeFrame(next);auto sf=state.planFrame(spawned);check(sf->registry.actors.size()==3&&sf->draws.size()==3,"renderless dynamic pose");state.commitFrame(sf);
    auto deleted=next;deleted["revision"]=5;deleted["actors"]=Json::array();state.commitFrame(state.planFrame(makeFrame(deleted)));check(state.frame()->draws.size()==1&&state.frame()->registry.actors.empty(),"zero actors environment/camera");
    rejects([&]{state.planFrame(makeFrame(next));},"registry regression");auto resurrection=next;resurrection["revision"]=6;rejects([&]{state.planFrame(makeFrame(resurrection));},"seed resurrection");
    auto p2=state.planPrepare(prepare("visit2",2),resources);check(state.beginPrepare(p2),"new visit stage");check(state.published()==p&&!state.planFrame(makeFrame()),"published remains while new stage");state.acceptPrepared(p2);auto stale=makeFrame();stale["registry"]=nullptr;check(!state.planFrame(stale),"stale epoch precedes registry validation");state.commitFrame(state.planFrame(makeFrame(initial(),"visit2",2)));check(state.published()==p2,"restart same scene fresh registry");
    check(!state.cancel("visit1",1)&&state.receiving(),"stale cancel ignored");check(state.cancel("visit2",2)&&!state.receiving()&&state.published()==p2,"cancel retains published");rejects([&]{state.planPrepare(prepare("visit2",2),resources,[](const Catalog&){return true;});},"cancelled epoch cannot return");
    auto malformed=prepare("visit3",3);malformed["prototypeMeshes"][0]["meshKey"]="unknown";rejects([&]{state.planPrepare(malformed,resources);},"unknown mesh reject");rejects([&]{state.planPrepare(prepare("visit3",3),resources);},"failed preparation consumes token");
    state.clear();rejects([&]{state.planPrepare(prepare("visit1",1),resources);},"legacy reset retains revision frontier");auto p4=state.planPrepare(prepare("visit4",4),resources);state.beginPrepare(p4);state.acceptPrepared(p4);auto queued=state.planFrame(makeFrame(initial(),"visit4",4));state.cancel("visit4",4);rejects([&]{state.commitFrame(queued);},"cancel invalidates frame plan");
    State budget;std::vector<float> large(300000*6,0);std::vector<ResourceView> many{{"env",triangle.data(),3},{"mesh",large.data(),300000}};auto bp=budget.planPrepare(prepare(),many);budget.beginPrepare(bp);budget.acceptPrepared(bp);rejects([&]{budget.planFrame(makeFrame());},"resident below limit but shared draws over limit");auto hidden=makeFrame();hidden["hidden"].push_back("a");check(budget.planFrame(hidden)->drawVertices==300003,"hidden draw not charged");
    State badResources;many[1].vertexCount=600000;rejects([&]{badResources.planPrepare(prepare(),many);},"resident budget before reads");
    State strict;auto nullConfig=prepare();nullConfig["registryConfig"]["actors"]=nullptr;rejects([&]{strict.planPrepare(nullConfig,resources);},"null config actors");State finite;triangle[0]=std::numeric_limits<float>::infinity();rejects([&]{finite.planPrepare(prepare(),resources);},"nonfinite geometry");triangle[0]=0;
    auto lightHeader=prepare();lightHeader["lights"]=Json::array({{{"objectId","h"},{"kind","spot"},{"color","#ffaa55"},{"intensity",3.0},{"distance",18.0},{"angle",.7},{"penumbra",.25},{"decay",2.0},{"castShadow",false}}});
    State lightState;auto lightCatalog=lightState.planPrepare(lightHeader,resources);check(lightCatalog->lights.size()==1&&lightCatalog->lights[0].objectId=="h"&&lightCatalog->lights[0].color[0]>0.99f,"runtime authored light catalog and sRGB conversion");lightState.beginPrepare(lightCatalog);lightState.acceptPrepared(lightCatalog);
    auto lightFrame=makeFrame();lightFrame["camera"]["focus"]={3,4,5};for(auto &pose:lightFrame["poses"])if(pose["id"]=="h"){auto &m=pose["matrix"];m[0]=0;m[1]=1;m[4]=-1;m[5]=0;m[12]=3;m[13]=4;m[14]=5;pose["p"]={3,4,5};}
    auto litPlan=lightState.planFrame(lightFrame);check(litPlan->lights.size()==1&&litPlan->lights[0].position==std::array<float,3>{3,4,5}&&std::abs(litPlan->lights[0].direction[0]-1)<1e-6f&&std::abs(litPlan->lights[0].direction[1])<1e-6f,"runtime light follows live actor pose and local negative Y");
    auto hiddenLight=makeFrame();hiddenLight["hidden"].push_back("h");check(lightState.planFrame(hiddenLight)->lights.empty(),"inactive light owner omitted from frame");
    auto shadowHeader=lightHeader;shadowHeader["lights"][0]["castShadow"]=true;State shadowState;rejects([&]{shadowState.planPrepare(shadowHeader,resources);},"native runtime rejects unsupported authored shadows");
    const auto editorLights=parseAuthoredLights(shadowHeader["lights"],nullptr,true);check(editorLights.size()==1&&editorLights[0].castShadow,"native editor retains unsupported-shadow state for visible warning");
    auto foreignLight=lightHeader;foreignLight["lights"][0]["objectId"]="absent";State foreignState;rejects([&]{foreignState.planPrepare(foreignLight,resources);},"runtime light owner must be an authored actor");
    State color;triangle[3]=1.01f;rejects([&]{color.planPrepare(prepare(),resources);},"RGB outside linear range");triangle[3]=0;
    editorview::Camera camera;camera.mode=editorview::Projection::perspective;camera.yaw=.73f;camera.pitch=.41f;camera.pivot={2,-.5f,3};
    const auto view=camera.viewMatrix(1.4f),projection=camera.projectionMatrix(1.4f),combined=camera.matrix(1.4f),decomposed=editorview::product(projection,view);
    bool cameraMatches=true;for(size_t i=0;i<combined.size();++i)cameraMatches=cameraMatches&&std::abs(combined[i]-decomposed[i])<1e-6f;
    check(cameraMatches,"camera view/projection split preserves combined transform");
    auto scaled=editorview::identity;scaled[0]=2;scaled[5]=3;scaled[10]=4;scaled[12]=7;
    const auto normal=editorview::normalMatrix(scaled);check(std::abs(normal[0]-.5f)<1e-6f&&std::abs(normal[5]-(1.f/3))<1e-6f&&std::abs(normal[10]-.25f)<1e-6f&&normal[12]==0,"inverse transpose normal matrix");
    std::vector<float> pbrVertices{0,0,0,.7f,.4f,.2f,0,1,0,1,0,0,.7f,.4f,.2f,0,1,0,0,0,1,.7f,.4f,.2f,0,1,0};
    std::vector<ResourceView> pbrResources{{"env",triangle.data(),3},{"mesh",pbrVertices.data(),3,nullptr,0,9,true,.18f,.72f}};
    auto pbrHeader=prepare();for(auto &mapping:pbrHeader["prototypeMeshes"])if(!mapping["meshKey"].is_null())mapping["meshKey"]="mesh";
    State pbrState;auto pbrCatalog=pbrState.planPrepare(pbrHeader,pbrResources);check(pbrCatalog->resources[1].pbr&&pbrCatalog->resources[1].stride==9&&std::abs(pbrCatalog->resources[1].roughness-.18f)<1e-6f&&std::abs(pbrCatalog->resources[1].metalness-.72f)<1e-6f,"runtime PBR material metadata");
    const editorview::Bounds pbrBounds(pbrVertices.data(),3,9);float pbrDepth=std::numeric_limits<float>::infinity();
    check(editorview::intersectMesh({{.25f,1,.25f},{0,-1,0},true},pbrBounds,pbrVertices.data(),3,pbrDepth,nullptr,0,pbrBounds.stride)&&std::abs(pbrDepth-1)<1e-6f,"PBR stride ray picking");
    auto badPBR=pbrResources;badPBR[1].roughness=1.01f;State pbrRange;rejects([&]{pbrRange.planPrepare(pbrHeader,badPBR);},"runtime PBR roughness range");
    auto badNormal=pbrVertices;badNormal[8]=2;badPBR=pbrResources;badPBR[1].data=badNormal.data();State pbrNormal;rejects([&]{pbrNormal.planPrepare(pbrHeader,badPBR);},"runtime PBR normal range");
    std::vector<float> texturedVertices;for(size_t i=0;i<3;++i){texturedVertices.insert(texturedVertices.end(),pbrVertices.begin()+i*9,pbrVertices.begin()+(i+1)*9);texturedVertices.push_back(i==0?2.5f:-3.25f);texturedVertices.push_back(i==1?8.f:-4.5f);}
    const std::string texturePNG="iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/aYkAAAAASUVORK5CYII=";
    auto texturedHeader=pbrHeader;texturedHeader["textures"]=Json::array({{{"id","base"},{"width",1},{"height",1},{"png",texturePNG},{"uvOrigin","top-left"}},{{"id","normal"},{"width",1},{"height",1},{"png",texturePNG},{"uvOrigin","top-left"}},{{"id","metalrough"},{"width",1},{"height",1},{"png",texturePNG},{"uvOrigin","top-left"}}});
    auto texturedResources=pbrResources;texturedResources[1].data=texturedVertices.data();texturedResources[1].stride=11;texturedResources[1].textureId="base";texturedResources[1].normalTextureId="normal";texturedResources[1].metalRoughnessTextureId="metalrough";
    State texturedState;auto texturedCatalog=texturedState.planPrepare(texturedHeader,texturedResources);check(texturedCatalog->resources[1].stride==11&&texturedCatalog->resources[1].textureId=="base"&&texturedCatalog->resources[1].normalTextureId=="normal"&&texturedCatalog->resources[1].metalRoughnessTextureId=="metalrough","runtime PBR maps bind bounded images and UV stride");
    auto alphaResources=texturedResources;alphaResources[1].alphaMode=viewportalpha::Mode::Mask;alphaResources[1].alphaCutoff=.27f;State alphaState;auto alphaCatalog=alphaState.planPrepare(texturedHeader,alphaResources);check(alphaCatalog->resources[1].alphaMode==viewportalpha::Mode::Mask&&std::abs(alphaCatalog->resources[1].alphaCutoff-.27f)<1e-6f,"runtime MASK mode/cutoff retained by shared catalog");
    alphaResources[1].alphaMode=viewportalpha::Mode::Blend;State blendState;auto blendCatalog=blendState.planPrepare(texturedHeader,alphaResources);check(blendCatalog->resources[1].alphaMode==viewportalpha::Mode::Blend,"runtime BLEND mode retained by shared catalog");
    auto alphaWithoutTexture=pbrResources;alphaWithoutTexture[1].alphaMode=viewportalpha::Mode::Mask;State alphaTextureRequired;rejects([&]{alphaTextureRequired.planPrepare(pbrHeader,alphaWithoutTexture);},"runtime alpha requires base-color texture");
    auto unknownTexture=texturedResources;unknownTexture[1].normalTextureId="missing";State unknownTextureState;rejects([&]{unknownTextureState.planPrepare(texturedHeader,unknownTexture);},"unknown runtime normal texture reference");
    auto unusedTexture=pbrHeader;unusedTexture["textures"]=texturedHeader["textures"];State unusedTextureState;rejects([&]{unusedTextureState.planPrepare(unusedTexture,pbrResources);},"unreferenced runtime texture rejected");
    auto oversizedTexture=texturedHeader;oversizedTexture["textures"][0]["width"]=2049;State oversizedTextureState;rejects([&]{oversizedTextureState.planPrepare(oversizedTexture,texturedResources);},"runtime texture dimension limit");
    std::vector<float> indexedVertices(24,0);std::vector<uint32_t> indices{0,1,2,0,2,3};
    std::vector<ResourceView> indexedResources{{"env",triangle.data(),3},{"mesh",indexedVertices.data(),4,indices.data(),indices.size()}};
    State indexed;auto ip=indexed.planPrepare(prepare(),indexedResources);check(ip->residentVertices==7&&ip->residentDrawElements==9,"indexed resident and draw counts are separate");indexed.beginPrepare(ip);indexed.acceptPrepared(ip);check(indexed.planFrame(makeFrame())->drawVertices==15,"shared indexed mesh charges submitted indices per actor");
    auto invalidIndices=indices;invalidIndices.back()=4;std::vector<ResourceView> badIndexResources{{"env",triangle.data(),3},{"mesh",indexedVertices.data(),4,invalidIndices.data(),invalidIndices.size()}};State invalidIndex;rejects([&]{invalidIndex.planPrepare(prepare(),badIndexResources);},"index outside resource");
    std::vector<ResourceView> badIndexStride{{"env",triangle.data(),3},{"mesh",indexedVertices.data(),4,indices.data(),5}};State invalidStride;rejects([&]{invalidStride.planPrepare(prepare(),badIndexStride);},"partial index triangle");
    std::vector<ResourceView> badTriangle{{"env",triangle.data(),3},{"mesh",indexedVertices.data(),4}};State invalidTriangle;rejects([&]{invalidTriangle.planPrepare(prepare(),badTriangle);},"non-indexed partial triangle");
    State coordinate;triangle[0]=1e6f+1;rejects([&]{coordinate.planPrepare(prepare(),resources);},"position outside catalog range");triangle[0]=0;
    State emptyResource;resources[0].vertexCount=0;rejects([&]{emptyResource.planPrepare(prepare(),resources);},"empty environment resource");resources[0].vertexCount=3;
    std::cout<<Json({{"result","PASS"},{"checks",checks},{"registrySnapshots",snapshots},{"coalescedTransitions",coalesced},{"scope","shared CPU validation and transactional plans; no GPU/Windows execution"}}).dump()<<"\n";return 0;
}catch(const std::exception&e){std::cerr<<e.what()<<"\n";return 1;}}
