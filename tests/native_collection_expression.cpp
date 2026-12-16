// CPU checks against the production Win32 expression type validator.
#include "../native/desktop/windows/behavior_value_core.inc"
#include <iostream>
#include <stdexcept>

using namespace behaviorui::values;
static unsigned checks=0;
static void check(bool ok,const char *message){++checks;if(!ok)throw std::runtime_error(message);}
static Json variable(const char *reference){return {{"kind","variable"},{"variable",reference}};}
static Json operation(const char *id,Json args){return {{"kind","operation"},{"op",id},{"args",std::move(args)}};}
int main(){try {
    Json operators=Json::array({
        {{"id","length"},{"inputs",Json::array({"collection"})},{"result","number"}},
        {{"id","get"},{"inputs",Json::array({"collection","collectionKey"})},{"result","scalar"}},
        {{"id","contains"},{"inputs",Json::array({"array","scalar"})},{"result","boolean"}},
        {{"id","hasKey"},{"inputs",Json::array({"map","string"})},{"result","boolean"}},
        {{"id","sort"},{"inputs",Json::array({"array"})},{"result","array"}},
        {{"id","append"},{"inputs",Json::array({"array","typedValue"})},{"result","array"}},
        {{"id","removeAt"},{"inputs",Json::array({"array","number"})},{"result","array"}},
        {{"id","put"},{"inputs",Json::array({"map","string","typedValue"})},{"result","map"}},
        {{"id","delete"},{"inputs",Json::array({"map","string"})},{"result","map"}}
    });
    Context context;
    check(compatible("record","typedValue")&&compatible("scalar","typedValue")&&
          !compatible("void","typedValue"),"typedValue editor filter rejected valid typed operands");
    context.catalog={{"expressions",{{"maxDepth",8},{"maxNodes",64},{"operators",operators},
        {"properties",Json::array()},{"safeProperties",Json::array()},{"eventFields",Json::array()}}}};
    context.variables=Json::array({
        {{"id","items"},{"name","items"},{"scope","level"},{"type","array"},{"typeSchema",{{"version",1},{"root",{{"kind","array"},{"items",{{"kind","string"}}}}}}}},
        {{"id","flags"},{"name","flags"},{"scope","level"},{"type","array"},{"typeSchema",{{"version",1},{"root",{{"kind","array"},{"items",{{"kind","boolean"}}}}}}}},
        {{"id","scores"},{"name","scores"},{"scope","level"},{"type","map"},{"typeSchema",{{"version",1},{"root",{{"kind","map"},{"values",{{"kind","number"}}}}}}}},
        {{"id","labels"},{"name","labels"},{"scope","level"},{"type","map"},{"typeSchema",{{"version",1},{"root",{{"kind","map"},{"values",{{"kind","string"}}}}}}}},
        {{"id","rows"},{"name","rows"},{"scope","level"},{"type","array"},{"typeSchema",{{"version",1},{"root",{{"kind","array"},{"items",{{"kind","map"},{"values",{{"kind","boolean"}}}}}}}}}},
        {{"id","rowFlags"},{"name","rowFlags"},{"scope","level"},{"type","map"},{"typeSchema",{{"version",1},{"root",{{"kind","map"},{"values",{{"kind","boolean"}}}}}}}},
        {{"id","groups"},{"name","groups"},{"scope","level"},{"type","map"},{"typeSchema",{{"version",1},{"root",{{"kind","map"},{"values",{{"kind","array"},{"items",{{"kind","string"}}}}}}}}}},
        {{"id","rowNumbers"},{"name","rowNumbers"},{"scope","level"},{"type","map"},{"typeSchema",{{"version",1},{"root",{{"kind","map"},{"values",{{"kind","number"}}}}}}}},
        {{"id","matrix"},{"name","matrix"},{"scope","level"},{"type","array"},{"typeSchema",{{"version",1},{"root",{{"kind","array"},{"items",{{"kind","array"},{"items",{{"kind","number"}}}}}}}}}},
        {{"id","matrixRow"},{"name","matrixRow"},{"scope","level"},{"type","array"},{"typeSchema",{{"version",1},{"root",{{"kind","array"},{"items",{{"kind","number"}}}}}}}},
        {{"id","actorTargets"},{"name","actorTargets"},{"scope","level"},{"type","array"},{"typeSchema",{{"version",1},{"root",{{"kind","array"},{"items",{{"kind","actor"}}}}}}}},
        {{"id","actorOut"},{"name","actorOut"},{"scope","level"},{"type","actor"}},
        {{"id","count"},{"name","count"},{"scope","level"},{"type","number"},{"initial",0}}
    });
    context.objects=Json::array({{{"id","player"},{"type","player"}}});

    auto lengthItems=operation("length",Json::array({variable("level:items")}));
    auto lengthMap=operation("length",Json::array({variable("level:scores")}));
    check(typeOf(lengthItems,context)=="number"&&validate(lengthItems,"number",context).empty(),"array length was rejected");
    check(typeOf(lengthMap,context)=="number","map length was rejected");
    check(typeOf(operation("length",Json::array({variable("level:count")})),context).empty(),"scalar length was accepted");
    check(typeOf(operation("length",Json::array({Json{{"kind","literal"},{"value",3}}})),context).empty(),"computed or literal collection operand was accepted");
    auto getMatrixRow=operation("get",Json::array({variable("level:matrix"),Json(0)}));
    check(typeOf(getMatrixRow,context)=="array"&&validate(getMatrixRow,"array",context).empty(),"nested computed array lookup was rejected");
    check(collectionDescriptorMatches(getMatrixRow,context.variables[9],context),"nested computed array lookup lost its descriptor");
    auto lengthMatrixRow=operation("length",Json::array({getMatrixRow}));
    check(typeOf(lengthMatrixRow,context)=="number"&&validate(lengthMatrixRow,"number",context).empty(),"length of a computed collection was rejected");
    auto getNestedValue=operation("get",Json::array({getMatrixRow,Json(1)}));
    check(typeOf(getNestedValue,context)=="number"&&validate(getNestedValue,"number",context).empty(),"chained computed collection lookup was rejected");
    auto sortedMatrixRow=operation("sort",Json::array({getMatrixRow}));
    auto appendedSortedRow=operation("append",Json::array({sortedMatrixRow,Json(9)}));
    auto removedSortedRow=operation("removeAt",Json::array({appendedSortedRow,Json(0)}));
    check(typeOf(removedSortedRow,context)=="array"&&validate(removedSortedRow,"array",context).empty(),"computed sort/mutation chain was rejected");
    check(collectionDescriptorMatches(removedSortedRow,context.variables[9],context),"computed sort/mutation chain lost its nested descriptor");
    check(!collectionDescriptorMatches(removedSortedRow,context.variables[8],context),"computed sort/mutation chain accepted a different nested descriptor");
    auto computedContains=operation("contains",Json::array({sortedMatrixRow,Json(4)}));
    check(typeOf(computedContains,context)=="boolean"&&validate(computedContains,"boolean",context).empty(),"contains rejected a computed sorted array");
    auto computedHasKey=operation("hasKey",Json::array({operation("put",Json::array({variable("level:scores"),Json("new"),Json(9)})),Json("new")}));
    check(typeOf(computedHasKey,context)=="boolean"&&validate(computedHasKey,"boolean",context).empty(),"hasKey rejected a computed map mutation");
    auto computedPut=operation("put",Json::array({variable("level:scores"),Json("new"),Json(9)}));
    check(collectionDescriptorMatches(computedPut,context.variables[2],context),"computed map mutation could not assign back to its exact descriptor");

    auto getArray=operation("get",Json::array({variable("level:items"),Json(0)}));
    auto getMap=operation("get",Json::array({variable("level:scores"),Json("best")}));
    check(typeOf(getArray,context)=="string"&&validate(getArray,"string",context).empty(),"array element lookup was rejected");
    check(typeOf(getMap,context)=="number"&&validate(getMap,"number",context).empty(),"map value lookup was rejected");
    auto getActor=operation("get",Json::array({variable("level:actorTargets"),Json(0)}));
    auto appendActor=operation("append",Json::array({variable("level:actorTargets"),Json{{"kind","actor"},{"actor","player"}}}));
    auto containsActor=operation("contains",Json::array({variable("level:actorTargets"),Json{{"kind","actor"},{"actor","player"}}}));
    check(typeOf(getActor,context)=="actor"&&validate(getActor,"actor",context).empty(),"nested actor lookup was rejected");
    check(typeOf(appendActor,context)=="array"&&collectionDescriptorMatches(appendActor,context.variables[10],context),"actor array append lost its descriptor");
    check(typeOf(containsActor,context)=="boolean"&&validate(containsActor,"boolean",context).empty(),"actor array contains was rejected");
    auto actorDescriptor=Json{{"version",1},{"root",{{"kind","record"},{"fields",Json::array({{{"name","refs"},{"type",{{"kind","array"},{"items",{{"kind","actor"}}}}}}})}}}};
    check(collectionaction::validateInitialValue(actorDescriptor,{{"refs",Json::array({nullptr})}},"record").empty(),"null actor initial value was rejected");
    check(!collectionaction::validateInitialValue(actorDescriptor,{{"refs",Json::array({{{"session","run"},{"levelId","room"},{"actorId","player"},{"generation",0}}})}},"record").empty(),"persisted actor initial reference was accepted");
    check(typeOf(operation("get",Json::array({variable("level:items"),Json("0")})),context).empty(),"string array index was accepted");
    check(typeOf(operation("get",Json::array({variable("level:scores"),Json(0)})),context).empty(),"numeric map key was accepted");
    check(typeOf(operation("get",Json::array({variable("level:rows"),Json("row")})),context).empty(),"array get accepted a non-numeric index");
    auto getRow=operation("get",Json::array({variable("level:rows"),Json(0)}));
    check(typeOf(getRow,context)=="map"&&validate(getRow,"map",context).empty(),"nested map lookup was rejected");
    check(collectionDescriptorMatches(getRow,context.variables[5],context),"nested get did not synthesize the exact map descriptor");
    check(!collectionDescriptorMatches(getRow,context.variables[2],context),"nested get was assignable to a mismatched map descriptor");
    auto appendNested=operation("append",Json::array({variable("level:rows"),getRow}));
    auto removeNested=operation("removeAt",Json::array({variable("level:rows"),Json(0)}));
    auto putNested=operation("put",Json::array({variable("level:groups"),Json("weapons"),variable("level:items")}));
    check(typeOf(appendNested,context)=="array"&&collectionDescriptorMatches(appendNested,context.variables[4],context),"descriptor-matched composite array append was rejected");
    check(typeOf(removeNested,context)=="array"&&collectionDescriptorMatches(removeNested,context.variables[4],context),"composite array removeAt was rejected");
    check(typeOf(putNested,context)=="map"&&collectionDescriptorMatches(putNested,context.variables[6],context),"descriptor-matched composite map put was rejected");
    check(typeOf(operation("append",Json::array({variable("level:rows"),variable("level:rowNumbers")})),context).empty(),"array append accepted a composite value with a different full descriptor");
    check(typeOf(operation("put",Json::array({variable("level:groups"),Json("weapons"),variable("level:matrixRow")})),context).empty(),"map put accepted a composite value with a different full descriptor");

    auto containsString=operation("contains",Json::array({variable("level:items"),Json("sword")}));
    check(typeOf(containsString,context)=="boolean"&&validate(containsString,"boolean",context).empty(),"string array contains was rejected");
    check(typeOf(operation("contains",Json::array({variable("level:items"),Json(7)})),context).empty(),"mismatched contains value was accepted");
    check(typeOf(operation("contains",Json::array({variable("level:rows"),Json(false)})),context).empty(),"composite array contains was accepted");

    auto hasKey=operation("hasKey",Json::array({variable("level:scores"),Json("best")}));
    check(typeOf(hasKey,context)=="boolean"&&validate(hasKey,"boolean",context).empty(),"map key lookup was rejected");
    check(typeOf(operation("hasKey",Json::array({variable("level:scores"),Json(0)})),context).empty(),"non-string map key was accepted");
    check(typeOf(operation("hasKey",Json::array({variable("level:items"),Json("0")})),context).empty(),"array was accepted by hasKey");
    check(typeOf(operation("hasKey",Json::array({variable("level:scores")})),context).empty(),"missing key operand was accepted");

    auto sortItems=operation("sort",Json::array({variable("level:items")}));
    auto appendItem=operation("append",Json::array({variable("level:items"),Json("axe")}));
    auto removeItem=operation("removeAt",Json::array({variable("level:items"),Json(0)}));
    auto putScore=operation("put",Json::array({variable("level:scores"),Json("best"),Json(8)}));
    auto deleteScore=operation("delete",Json::array({variable("level:scores"),Json("best")}));
    check(typeOf(sortItems,context)=="array"&&validate(sortItems,"array",context).empty(),"primitive array sort was rejected");
    check(typeOf(appendItem,context)=="array"&&validate(appendItem,"array",context).empty(),"typed primitive append was rejected");
    check(typeOf(removeItem,context)=="array"&&validate(removeItem,"array",context).empty(),"primitive removeAt was rejected");
    check(typeOf(putScore,context)=="map"&&validate(putScore,"map",context).empty(),"typed primitive map put was rejected");
    check(typeOf(deleteScore,context)=="map"&&validate(deleteScore,"map",context).empty(),"map delete was rejected");
    check(typeOf(operation("sort",Json::array({variable("level:flags")})),context)=="array","boolean array sort was rejected");
    check(typeOf(operation("append",Json::array({variable("level:items"),Json(7)})),context).empty(),"mismatched append element was accepted");
    check(typeOf(operation("removeAt",Json::array({variable("level:items"),Json("first")})),context).empty(),"string removeAt index was accepted");
    check(typeOf(operation("put",Json::array({variable("level:scores"),Json("best"),Json("eight")})),context).empty(),"mismatched map put value was accepted");
    check(typeOf(operation("put",Json::array({variable("level:scores"),Json("best")})),context).empty(),"map put with missing value was accepted");
    check(typeOf(operation("append",Json::array({variable("level:rows"),Json(false)})),context).empty(),"composite array append was accepted");
    check(typeOf(operation("put",Json::array({variable("level:rows"),Json("row"),Json(false)})),context).empty(),"composite map put was accepted");
    check(collectionDescriptorMatches(sortItems,context.variables[0],context),"sort output lost its source descriptor");
    check(collectionDescriptorMatches(appendItem,context.variables[0],context),"append output lost its source descriptor");
    check(collectionDescriptorMatches(removeItem,context.variables[0],context),"removeAt output lost its source descriptor");
    check(collectionDescriptorMatches(putScore,context.variables[2],context),"put output lost its source descriptor");
    check(collectionDescriptorMatches(deleteScore,context.variables[2],context),"delete output lost its source descriptor");
    check(!collectionDescriptorMatches(sortItems,context.variables[1],context),"array mutation was assignable to a different array descriptor");
    check(!collectionDescriptorMatches(putScore,context.variables[3],context),"map mutation was assignable to a different map descriptor");
    check(collectionDescriptorMatches(variable("level:items"),context.variables[0],context),"direct collection variable descriptor was rejected");

    Json compositeCondition={{"variable","level:rowFlags"},{"op","eq"},{"value",operation("get",Json::array({variable("level:rows"),Json(0)}))}};
    Json compositeRule={{"name","composite condition"},{"event",{{"type","start"}}},{"conditions",Json::array({compositeCondition})},{"actions",Json::array()}};
    check(validateRule(compositeRule,context).empty(),"matching nested composite condition was rejected");
    compositeRule["conditions"][0]["value"]=variable("level:rowNumbers");
    check(!validateRule(compositeRule,context).empty(),"same-kind condition with a mismatched descriptor was accepted");
    compositeRule["conditions"][0]["value"]=operation("get",Json::array({variable("level:rows"),Json(0)}));
    compositeRule["conditions"][0]["op"]="lt";
    check(!validateRule(compositeRule,context).empty(),"ordered composite condition was accepted");

    const Json matrixSchema={{"version",1},{"root",{{"kind","array"},{"items",{{"kind","array"},{"items",{{"kind","number"}}}}}}}};
    const Json rowSchema={{"version",1},{"root",{{"kind","array"},{"items",{{"kind","number"}}}}}};
    Json function={{"id","read-row"},{"name","Read Row"},{"returnType","array"},{"returnSchema",rowSchema},
        {"parameters",Json::array({{{"id","matrix"},{"name","Matrix"},{"type","array"},{"typeSchema",matrixSchema}}})},
        {"locals",Json::array({{{"id","row"},{"name","Row"},{"type","array"},{"typeSchema",rowSchema},{"initial",Json::array()}}})},
        {"actions",Json::array({
            {{"type","set"},{"variable","local:row"},{"value",operation("get",Json::array({Json{{"kind","parameter"},{"parameter","matrix"}},Json(0)}))}},
            {{"type","return"},{"value",variable("local:row")}}
        })}};
    Json call={{"type","call"},{"function","read-row"},{"arguments",Json::array({{{"parameter","matrix"},{"value",variable("level:matrix")}}})},{"result","level:row"}};
    Json rule={{"id","start"},{"name","Start"},{"event",{{"type","start"}}},{"conditions",Json::array()},{"actions",Json::array({call})}};
    Json compositeLogic={{"version",8},{"variables",Json::array({
        {{"id","matrix"},{"name","Matrix"},{"scope","level"},{"type","array"},{"typeSchema",matrixSchema},{"initial",Json::array({Json::array({4,9})})}},
        {{"id","row"},{"name","Row"},{"scope","level"},{"type","array"},{"typeSchema",rowSchema},{"initial",Json::array()}}
    })},{"signals",Json::array()},{"functions",Json::array({function})},{"rules",Json::array({rule})}};
    check(validateLogic(compositeLogic,context).empty(),"composite function parameter/local/return/result contract was rejected");
    check(minimumVersion(compositeLogic,context)==8,"composite function signature did not promote behavior format to eight");
    auto mismatchedResult=compositeLogic;
    mismatchedResult["variables"][1]["typeSchema"]=matrixSchema;
    check(!validateLogic(mismatchedResult,context).empty(),"composite function result with a different descriptor was accepted");
    auto mismatchedArgument=compositeLogic;
    mismatchedArgument["functions"][0]["parameters"][0]["typeSchema"]=rowSchema;
    check(!validateLogic(mismatchedArgument,context).empty(),"composite function argument with a different descriptor was accepted");
    auto missingReturnSchema=compositeLogic;
    missingReturnSchema["functions"][0].erase("returnSchema");
    check(!validateLogic(missingReturnSchema,context).empty(),"composite function return without descriptor was accepted");

    std::cout<<"PASS "<<checks<<" native collection expression checks plus composite function signature validation\n";
}catch(const std::exception &error){std::cerr<<"FAIL native collection expressions: "<<error.what()<<'\n';return 1;}}
