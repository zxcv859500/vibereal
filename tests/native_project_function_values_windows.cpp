// The exact Windows production validators, with project scope and byte boundaries.
#define wmain previousFunctionsMain
#include "native_expression_windows.cpp"
#undef wmain
int wmain(int argc,wchar_t **argv) {
 try {
  require(argc==2,"catalog required");Json catalog;std::ifstream file{std::filesystem::path(argv[1])};file>>catalog;
  Json variable={{"id","out"},{"name","결과"},{"type","number"},{"scope","level"},{"initial",0}};
  Json fn={{"id","same"},{"name","같은 이름"},{"parameters",Json::array()},{"locals",Json::array()},{"returnType","number"},{"actions",Json::array({{{"type","return"},{"value",3}}})}};
  auto shared=fn;shared["actions"][0]["value"]=42;
  values::Context c{catalog,Json::array({variable}),Json::array(),{{"type","start"}}};c.functions=Json::array({fn});c.projectFunctions=Json::array({shared});
  auto call=[](bool project){Json a={{"type","call"},{"function","same"},{"arguments",Json::array()}};if(project)a["scope"]="project";return a;};
  require(*values::resolveFunction(c,call(false))==fn&&*values::resolveFunction(c,call(true))==shared,"same IDs confused");
  auto invalid=call(true);invalid["scope"]="";require(!values::resolveFunction(c,invalid),"empty scope falls back");invalid["scope"]=nullptr;require(!values::resolveFunction(c,invalid),"null scope falls back");
  auto empty=c;empty.projectFunctions=Json::array();require(!values::resolveFunction(empty,call(true)),"missing project callee falls back local");
  empty=c;empty.functions=Json::array();require(!values::resolveFunction(empty,call(false)),"missing local callee falls back project");
  shared["locals"]=Json::array({{{"id","scratch"},{"name","임시"},{"type","number"},{"initial",0}}});
  shared["parameters"]=Json::array({{{"id","door"},{"name","대상"},{"type","actor"},{"requiresCollision",true}}});
  c.projectFunctions=Json::array({shared});auto project=values::functionContext(c,shared,true);
  require(project.variables.size()==1&&project.functions.empty()&&project.objects.empty()&&project.signals.empty(),"implicit project context leaked");
  for(const char *key:{"level:out","game:out","entity:door:out"})require(!values::validate(ref(key),"number",project).empty(),"shared implicit variable allowed");
  require(values::validate(ref("local:scratch"),"number",project).empty(),"shared local rejected");
  require(!values::validate(event("type"),"string",project).empty(),"shared event allowed");
  require(!values::validateActor(Json{{"kind","actor"},{"actor","door"}},project).empty(),"shared actor literal allowed");
  for(Json a:{Json{{"type","emit"},{"name","signal"}},Json{{"type","portal"},{"levelId","elsewhere"}},Json{{"type","respawn"},{"target",{{"kind","parameter"},{"parameter","door"}}}},Json{{"type","setRespawnPoint"},{"target",{{"kind","parameter"},{"parameter","door"}}}},Json{{"type","set"},{"variable","level:out"},{"value",0}},call(false)})require(!values::validateActions(Json::array({a}),project).empty(),"shared forbidden action allowed");
  auto strong=call(true);strong["arguments"]=Json::array({{{"parameter","door"},{"value",{{"kind","parameter"},{"parameter","door"}}}}});
  require(values::validateActions(Json::array({strong}),project).empty(),"shared actor parameter call rejected");project.parameters[0]["requiresCollision"]=false;
  require(!values::validateActions(Json::array({strong}),project).empty(),"shared collider requirement not propagated");
  auto recursive=fn;recursive["returnType"]="void";recursive["actions"]=Json::array({call(true),{{"type","if"},{"condition",false},{"then",Json::array({call(true)})},{"else",Json::array({call(false),{{"type","call"},{"scope","project"},{"function","other"},{"arguments",Json::array()}}})}}});
  auto copied=values::duplicateFunction(recursive,"copy",true);
  require(copied["actions"][0]["function"]=="copy"&&copied["actions"][1]["then"][0]["function"]=="copy","nested self recursion not remapped");
  require(copied["actions"][1]["else"][0]["function"]=="same"&&copied["actions"][1]["else"][1]["function"]=="other","other scope or other function remapped");
  copied=values::duplicateFunction(recursive,"copy",false);require(copied["actions"][0]["function"]=="same"&&copied["actions"][1]["else"][0]["function"]=="copy","local duplicate scope mismatch");
  Json logic={{"version",1},{"variables",c.variables},{"rules",Json::array()}};require(values::minimumVersion(logic)==1,"shared definitions promoted untouched logic");
  logic["version"]=4;require(values::minimumVersion(logic)==4,"logic4 downgraded");logic["version"]=3;fn["actions"].insert(fn["actions"].begin(),call(true));logic["functions"]=Json::array({fn});require(values::minimumVersion(logic)==4,"project call in local function not promoted");
  logic["functions"]=Json::array();c.projectFunctions=Json::array();fn["actions"].erase(0);for(int i=0;i<32;++i){fn["id"]="f"+std::to_string(i);c.projectFunctions.push_back(fn);}require(values::validateLogic(logic,c).empty(),"32 shared definitions rejected");fn["id"]="extra";c.projectFunctions.push_back(fn);require(!values::validateLogic(logic,c).empty(),"33 shared definitions allowed");
  // Build otherwise valid large definitions: 32 actions, each direct Unicode240.
  c.projectFunctions=Json::array();std::string text;for(int i=0;i<240;++i)text+="🌟";fn["returnType"]="void";fn["actions"]=Json::array();for(int j=0;j<31;++j)fn["actions"].push_back(Json{{"type","message"},{"text",text}});fn["actions"].push_back(Json{{"type","return"}});
  for(int i=0;i<17;++i){fn["id"]="large"+std::to_string(i);c.projectFunctions.push_back(fn);}require(c.projectFunctions.dump().size()<512*1024&&values::validateLogic(logic,c).empty(),"large valid library rejected");
  for(auto &entry:c.projectFunctions){auto left=512*1024-c.projectFunctions.dump().size();if(!left)break;entry["name"]=entry.at("name").get<std::string>()+std::string(std::min(size_t(75),left),'a');}
  require(c.projectFunctions.dump().size()==512*1024&&values::validateLogic(logic,c).empty(),"exact512KiB library rejected");c.projectFunctions.back()["name"]=c.projectFunctions.back().at("name").get<std::string>()+"a";require(c.projectFunctions.dump().size()==512*1024+1&&values::validateLogic(logic,c).find("512")!=std::string::npos,"512KiB+1 library not caught first");
  std::puts("PASS Windows project namespace, restricted context, collider propagation, scoped recursive copy, minimal versions, 32/33 and 512KiB library limits");return 0;
 }catch(const std::exception &e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}
}
