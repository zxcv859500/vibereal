// Runs the exact OS-independent production Win32 authoring validator on CPU.
#include "../native/desktop/windows/behavior_value_core.inc"
#include <fstream>
#include <iostream>
using namespace behaviorui::values;
static unsigned checks=0;
static void check(bool ok,const char *what){++checks;if(!ok)throw std::runtime_error(what);}
static Json actor(const char *id){return {{"kind","actor"},{"actor",id}};}
static Json var(const char *id){return {{"kind","variable"},{"variable",id}};}
static Json parameter(const char *id){return {{"kind","parameter"},{"parameter",id}};}
static Json op(const char *id,Json a,Json b){return {{"kind","operation"},{"op",id},{"args",Json::array({a,b})}};}
int main(int argc,char **argv){try {
    Json catalog;if(argc==2){std::ifstream in(argv[1]);in>>catalog;}else {
        catalog={{"expressions",{{"maxDepth",8},{"maxNodes",64},{"properties",Json::array({{{"id","physics.speed"},{"type","number"},{"requires","body"}}})},{"safeProperties",Json::array({{{"id","actor.exists"},{"type","boolean"}},{{"id","actor.active"},{"type","boolean"}}})},{"operators",Json::array({{{"id","eq"},{"inputs",Json::array({"scalar","same"})},{"result","boolean"}},{{"id","ne"},{"inputs",Json::array({"scalar","same"})},{"result","boolean"}},{{"id","add"},{"inputs",Json::array({"number","number"})},{"result","number"}}})},{"eventFields",Json::array({{{"id","other"},{"type","actor"},{"events",Json::array({"contactBegin"})}}})}}}};
    }
    Context c{catalog,Json::array({{{"id","last"},{"name","last"},{"scope","level"},{"type","actor"},{"initial",nullptr}},{{"id","count"},{"name","count"},{"scope","level"},{"type","number"},{"initial",0}}}),Json::array(),{{"type","contactBegin"},{"source","box"}}};
    c.objects=Json::array({{{"id","box"},{"type","entity"},{"components",{{"collider",Json::object()}}}},{{"id","plain"},{"type","entity"}}});
    check(validate(nullptr,"actor",c).empty(),"nullable actor rejected");check(!validate(nullptr,"number",c).empty(),"null scalar accepted");
    check(validate(Json{{"kind","literal"},{"value",nullptr}},"actor",c).empty(),"wrapped null rejected");check(!validate(Json{{"kind","literal"}},"actor",c).empty(),"missing literal became null");
    check(!validate(Json{{"session","s"},{"levelId","l"},{"actorId","a"},{"generation",1}},"actor",c).empty(),"raw ActorRef accepted");
    check(validate(op("eq",actor("box"),nullptr),"boolean",c).empty(),"actor equality rejected");check(!validate(op("eq",actor("box"),"box"),"boolean",c).empty(),"actor/scalar equality accepted");check(!validate(op("add",nullptr,nullptr),"number",c).empty(),"actor arithmetic accepted");
    check(validate(Json{{"kind","property"},{"property","actor.exists"},{"target",nullptr}},"boolean",c).empty(),"safe null query rejected");check(!validate(Json{{"kind","property"},{"property","physics.speed"},{"target",nullptr}},"number",c).empty(),"ordinary null query accepted");
    check(validateActor(var("level:last"),c,true,Json::array({"body"})).empty(),"runtime actor capability rejected");check(!validateActor(actor("plain"),c,true).empty(),"known missing collision accepted");
    check(validateActor(Json{{"kind","event"},{"field","other"}},c,true).empty(),"event other rejected");
    Json fn={{"id","f"},{"name","f"},{"parameters",Json::array({{{"id","a"},{"name","a"},{"type","actor"}},{{"id","b"},{"name","b"},{"type","actor"}}})},{"locals",Json::array()},{"returnType","boolean"},{"actions",Json::array({{{"type","return"},{"value",op("eq",parameter("a"),parameter("b"))}}})}};
    auto fc=functionContext(c,fn);check(!validateActor(parameter("a"),fc,true).empty(),"parameter static requires relaxed");check(validateActor(parameter("a"),fc,false,Json::array(),true).empty(),"nullable parameter rejected");
    Json logic={{"version",3},{"variables",Json::array()},{"signals",Json::array()},{"functions",Json::array({fn})},{"rules",Json::array()}};check(minimumVersion(logic,c)==7,"parameter equality did not promote");logic["functions"][0]["actions"][0]["value"]=true;check(minimumVersion(logic,c)==3,"old actor parameters promoted");
    Json inputs={{"actors",Json::array({{{"id","owner"},{"name","owner"}}})},{"variables",Json::array()},{"signals",Json::array()},{"portals",Json::array()}};
    c.prefabs=Json::array({{{"id","enemy"},{"name","enemy"},{"objects",Json::array({{{"id","root"}}})},{"inputs",inputs}}});
    Json spawn={{"type","spawn"},{"prefabId","enemy"},{"bindings",{{"actors",{{"owner",nullptr}}},{"variables",Json::object()},{"signals",Json::object()},{"portals",Json::object()}}}};auto original=spawn;
    check(validateSpawn(spawn,c).empty(),"valid spawn rejected");check(spawn==original,"validation inserted defaults");
    spawn["result"]="level:last";check(validateSpawn(spawn,c).empty(),"actor result rejected");spawn["result"]="level:count";check(!validateSpawn(spawn,c).empty(),"scalar result accepted");spawn=original;
    spawn["nodes"]=Json::array();check(!validateSpawn(spawn,c).empty(),"internal spawn field accepted");spawn=original;spawn["bindings"].erase("signals");check(!validateSpawn(spawn,c).empty(),"missing binding map accepted");spawn=original;
    spawn["transform"]={{"position",Json::array({0,-1,0})}};check(!validateSpawn(spawn,c).empty(),"root negative Y accepted");spawn["parent"]=actor("box");check(validateSpawn(spawn,c).empty(),"parented negative Y rejected");spawn=original;
    spawn["active"]=op("eq",actor("box"),var("level:last"));check(validateSpawn(spawn,c).empty(),"boolean active expression rejected");spawn=original;
    auto shared=functionContext(c,fn,true);check(validateSpawn(spawn,shared).empty(),"actor-only shared spawn rejected");
    c.prefabs[0]["inputs"]["variables"].push_back(Json{{"id","counter"},{"name","counter"},{"type","number"}});spawn["bindings"]["variables"]["counter"]="level:count";check(validateSpawn(spawn,c).empty(),"persistent binding rejected");shared.prefabs=c.prefabs;check(!validateSpawn(spawn,shared).empty(),"shared captured persistent binding");spawn["bindings"]["variables"]["counter"]="local:count";check(!validateSpawn(spawn,c).empty(),"local binding escaped");
    check(validateActions(Json::array({{{"type","destroy"},{"target",nullptr}}}),c).empty(),"null destroy rejected");check(!validateActions(Json::array({{{"type","active"},{"target",nullptr},{"enabled",true}}}),c).empty(),"null active accepted");
    auto initial=Json{{"key","initial"},{"type","actor"},{"literalOnly",true},{"nullable",true}};check(validateField(nullptr,initial,c).empty(),"actor initial null rejected");check(!validateField(actor("box"),initial,c).empty(),"actor initial reference accepted");
    logic["functions"][0]["locals"]=Json::array({{{"id","held"},{"name","held"},{"type","actor"},{"initial",nullptr}}});check(minimumVersion(logic,c)==7,"actor local did not promote");check(validateLogic(logic,c).empty(),"actor local validation failed");logic["functions"][0]["locals"][0].erase("initial");check(!validateLogic(logic,c).empty(),"missing actor local initial accepted");
    logic["functions"]=Json::array();logic["variables"]=c.variables;logic["variables"][0].erase("initial");check(!validateLogic(logic,c).empty(),"missing actor variable initial accepted");logic["variables"][0]["initial"]=nullptr;check(validateLogic(logic,c).empty(),"actor variable null rejected");
    c.prefabs[0]["inputs"]["variables"]=Json::array();spawn=original;c.prefabs[0]["inputs"]["signals"]=Json::array({{{"id","hit"},{"name","hit"},{"type","none"}}});spawn["bindings"]["signals"]["hit"]="local:ping";check(validateSpawn(spawn,c).empty(),"legacy scalarless channel prefix rejected");
    c.prefabs[0]["inputs"]["portals"]=Json::array({{{"id","exit"},{"name","exit"}}});c.levelId="a";c.levels=Json::array({{{"id","b"},{"gates",Json::array({{{"id","door"}}})}}});spawn["bindings"]["portals"]["exit"]={{"levelId","b"},{"actorId","door"}};check(validateSpawn(spawn,c).empty(),"portal binding rejected");spawn["bindings"]["portals"]["exit"]["actorId"]="gone";check(!validateSpawn(spawn,c).empty(),"missing portal destination accepted");
    spawn["bindings"]["portals"]["exit"]={{"levelId","binding:out"}};c.prefabInputs={{"portals",Json::array({{{"id","out"}}})}};check(validateSpawn(spawn,c).empty(),"nested portal alias rejected");spawn["bindings"]["portals"]["exit"]["actorId"]="door";check(!validateSpawn(spawn,c).empty(),"portal alias actor override accepted");
    std::cout<<"{\"result\":\"PASS_CPU_PRODUCTION_VALIDATOR\",\"checks\":"<<checks<<"}\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL check "<<checks<<": "<<e.what()<<"\n";return 1;}}
