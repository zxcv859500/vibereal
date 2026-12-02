// Contract regressions for the same validator and value editor linked into Windows.
#define wmain expressionsMain
#include "native_expression_windows.cpp"
#undef wmain
int wmain(int argc,wchar_t **argv) {
 try {
  require(argc==2,"catalog required");Json catalog;std::ifstream file{std::filesystem::path(argv[1])};file>>catalog;
  Json globals=Json::array({{{"id","out"},{"name","결과"},{"type","number"},{"scope","level"},{"initial",0}}});
  values::Context c{catalog,globals,Json::array(),{{"type","interact"},{"source","door"}}};
  c.objects=Json::array({{{"id","door"},{"name","문"},{"type","entity"},{"components",{{"collider",Json::object()}}}},{{"id","plain"},{"name","모양"},{"type","entity"}}});
  auto actor=[](const char *v){return Json{{"kind","actor"},{"actor",v}};};auto param=[](const char *v){return Json{{"kind","parameter"},{"parameter",v}};};
  Json f={{"id","f"},{"name","계산"},{"parameters",Json::array({{{"id","n"},{"name","수"},{"type","number"}},{{"id","target"},{"name","대상"},{"type","actor"},{"requiresCollision",true}}})},{"locals",Json::array({{{"id","sum"},{"name","합계"},{"type","number"},{"initial",0}}})},{"returnType","number"},{"actions",Json::array({{{"type","return"},{"value",param("n")}}})}};
  c.functions=Json::array({f});auto fc=values::functionContext(c,f);
  require(values::validateActor(actor("door"),c,true).empty(),"collider actor rejected");
  require(!values::validateActor(actor("plain"),c,true).empty(),"collider requirement ignored");
  require(!values::validateActor("door",c,false).empty(),"untyped string accepted as actor argument");
  require(values::validateActor(event("actor"),c,true).empty(),"event actor rejected");
  require(!values::validate(event("source"),"actor",c).empty(),"event source string became actor");
  require(!values::validate(event("type"),"string",fc).empty(),"function accessed event");
  require(values::validateActor(param("target"),fc,true).empty(),"required actor param rejected");
  fc.parameters[1]["requiresCollision"]=false;require(!values::validateActor(param("target"),fc,true).empty(),"weak actor param used for collision");fc=values::functionContext(c,f);
  require(values::validate(ref("local:sum"),"number",fc).empty(),"local reference rejected");
  require(!values::validate(ref("local:sum"),"number",c).empty(),"local escaped function");
  Json call={{"type","call"},{"function","f"},{"arguments",Json::array({{{"parameter","target"},{"value",actor("door")}},{{"parameter","n"},{"value",4}}})},{"result","level:out"}};
  require(values::validateActions(Json::array({call}),c).empty(),"named reordered mapping rejected");
  auto bad=call;bad["arguments"].push_back(bad["arguments"][0]);require(!values::validateActions(Json::array({bad}),c).empty(),"duplicate mapping accepted");
  bad=call;bad["arguments"].erase(0);require(!values::validateActions(Json::array({bad}),c).empty(),"missing mapping accepted");
  bad=call;bad["arguments"][0]["parameter"]="missing";require(!values::validateActions(Json::array({bad}),c).empty(),"deleted mapping accepted");
  bad=call;bad["arguments"][0]["value"]="door";require(!values::validateActions(Json::array({bad}),c).empty(),"actor argument string accepted");
  Json ret={{"type","return"},{"value",ref("local:sum")}};
  Json branch={{"type","if"},{"condition",true},{"then",Json::array({ret})},{"else",Json::array({{{"type","win"},{"text","끝"}}})}};
  require(values::validateActions(Json::array({branch}),fc,true).empty(),"return/terminal closure rejected");
  bad=branch;bad["else"]=Json::array();require(!values::validateActions(Json::array({bad}),fc,true).empty(),"missing branch return accepted");
  require(!values::validateActions(Json::array({ret}),c).empty(),"rule return accepted");
  require(!values::validateActions(Json::array({ret,{{"type","set"},{"variable","local:missing"},{"value",0}}}),fc,true).empty(),"unreachable invalid action ignored");
  Json longText=std::string(240,'a');Json textField={{"key","text"},{"type","string"},{"maxLength",240}};
  require(values::validateField(longText,textField,c).empty(),"raw240 rejected");
  require(!values::validateField(Json{{"kind","literal"},{"value",longText}},textField,c).empty(),"wrapped240 bypassed160");
  require(!values::validateField(" ",textField,c).empty(),"blank text accepted");
  Json move={{"type","move"},{"target","door"},{"value",Json::array({0,-1,0})}};require(!values::validateActions(Json::array({move}),c).empty(),"root negative Y accepted");move["value"][1]=op("add",Json::array({1,2}));require(values::validateActions(Json::array({move}),c).empty(),"computed axis rejected");
  Json rule={{"id","r"},{"name","규칙"},{"event",{{"type","start"}}},{"conditions",Json::array()},{"actions",Json::array({{{"type","message"},{"text",longText}}})}};
  Json logic={{"version",1},{"variables",globals},{"rules",Json::array({rule})},{"functions",Json::array()},{"signals",Json::array()}};
  require(values::minimumVersion(logic)==1,"empty optional tabs promoted");logic["functions"]=c.functions;require(values::minimumVersion(logic)==3,"function not promoted");require(values::validateLogic(logic,c).empty(),"valid function logic rejected");
  logic["functions"][0]["locals"][0]["initial"]=ref("level:out");require(!values::validateLogic(logic,c).empty(),"local expression initial accepted");
  logic["functions"]=Json::array();logic["version"]=3;require(values::minimumVersion(logic)==3,"existing logic3 downgraded");
  std::puts("PASS function actor/local/call mapping, event isolation, all-path return, unreachable validation, direct240/calculated160, axis bounds and legacy version contracts");
  return expressionsMain(argc,argv);
 }catch(const std::exception &e){std::fprintf(stderr,"FAIL %s\n",e.what());return 1;}
}
