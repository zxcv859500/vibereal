#include "../native/desktop/shared/collection_action_model.hpp"
#include <functional>
#include <iostream>
#include <stdexcept>

using collectionaction::Json;
static unsigned checks = 0;
void check(bool ok, const char *message) {
    ++checks;
    if (!ok) throw std::runtime_error(message);
}

Json variables() {
    return Json::array({
        {{"id", "items"}, {"scope", "level"}, {"type", "array"}, {"typeSchema", {{"version", 1}, {"root", {{"kind", "array"}, {"items", {{"kind", "string"}}}}}}}},
        {{"id", "scores"}, {"scope", "level"}, {"type", "map"}, {"typeSchema", {{"version", 1}, {"root", {{"kind", "map"}, {"values", {{"kind", "number"}}}}}}}},
        {{"id", "rows"}, {"scope", "level"}, {"type", "array"}, {"typeSchema", {{"version", 1}, {"root", {{"kind", "array"}, {"items", {{"kind", "map"}, {"values", {{"kind", "boolean"}}}}}}}}}},
        {{"id", "item"}, {"scope", "level"}, {"type", "string"}, {"initial", ""}},
        {{"id", "score"}, {"scope", "level"}, {"type", "number"}, {"initial", 0}},
        {{"id", "row"}, {"scope", "level"}, {"type", "map"}, {"typeSchema", {{"version", 1}, {"root", {{"kind", "map"}, {"values", {{"kind", "boolean"}}}}}}}},
        {{"id", "index"}, {"scope", "level"}, {"type", "number"}, {"initial", 0}},
        {{"id", "key"}, {"scope", "level"}, {"type", "string"}, {"initial", ""}},
        {{"id", "flag"}, {"scope", "level"}, {"type", "boolean"}, {"initial", false}}
    });
}

int main() {
    try {
        const auto vars = variables();
        Json arrayLoop = {{"type", "forEach"}, {"variable", "level:items"}, {"itemVariable", "level:item"},
                          {"indexVariable", "level:index"}, {"actions", Json::array()}};
        check(collectionaction::validateForEachBindings(arrayLoop, vars).empty(), "primitive array loop was rejected");
        Json mapLoop = {{"type", "forEach"}, {"variable", "level:scores"}, {"itemVariable", "level:score"},
                        {"indexVariable", "level:index"}, {"keyVariable", "level:key"}, {"actions", Json::array()}};
        check(collectionaction::validateForEachBindings(mapLoop, vars).empty(), "map loop was rejected");
        Json compositeLoop = {{"type", "forEach"}, {"variable", "level:rows"}, {"itemVariable", "level:row"},
                              {"indexVariable", "level:index"}, {"actions", Json::array()}};
        check(collectionaction::validateForEachBindings(compositeLoop, vars).empty(), "composite element loop was rejected");
        auto bad = arrayLoop; bad["keyVariable"] = "level:key";
        check(!collectionaction::validateForEachBindings(bad, vars).empty(), "array keyVariable was accepted");
        bad = mapLoop; bad.erase("keyVariable");
        check(!collectionaction::validateForEachBindings(bad, vars).empty(), "map without keyVariable was accepted");
        bad = arrayLoop; bad["itemVariable"] = "level:index";
        check(!collectionaction::validateForEachBindings(bad, vars).empty(), "mismatched loop item type was accepted");
        bad = mapLoop; bad["indexVariable"] = "level:score";
        check(!collectionaction::validateForEachBindings(bad, vars).empty(), "non-number loop index was accepted");
        bad = compositeLoop; bad["itemVariable"] = "level:flag";
        check(!collectionaction::validateForEachBindings(bad, vars).empty(), "mismatched composite descriptor was accepted");
        bad = arrayLoop; bad["itemVariable"] = "level:items";
        check(!collectionaction::validateForEachBindings(bad, vars).empty(), "duplicate loop references were accepted");
        bad = arrayLoop; bad["unknown"] = true;
        check(!collectionaction::validateForEachBindings(bad, vars).empty(), "unknown forEach field was accepted");
        const Json arraySchema={{"version",1},{"root",{{"kind","array"},{"items",{{"kind","string"}}}}}};
        check(collectionaction::validateInitialValue(arraySchema,Json::array({"one","two"}),"array").empty(),"valid array initial value was rejected");
        check(!collectionaction::validateInitialValue(arraySchema,Json::array({true}),"array").empty(),"array initial element type mismatch was accepted");
        const Json recordSchema={{"version",1},{"root",{{"kind","record"},{"fields",Json::array({
            Json{{"name","active"},{"type",{{"kind","boolean"}}}},
            Json{{"name","scores"},{"type",{{"kind","map"},{"values",{{"kind","number"}}}}}}
        })}}}};
        const Json recordValue={{"active",true},{"scores",{{"best",8.5}}}};
        check(collectionaction::validateInitialValue(recordSchema,recordValue,"record").empty(),"valid nested record initial value was rejected");
        const Json nestedArraySchema={{"version",1},{"root",{{"kind","array"},{"items",{{"kind","record"},{"fields",Json::array({
            Json{{"name","active"},{"type",{{"kind","boolean"}}}},
            Json{{"name","labels"},{"type",{{"kind","map"},{"values",{{"kind","string"}}}}}}
        })}}}}}};
        const Json nestedArrayValue=Json::array({Json{{"active",true},{"labels",{{"primary","hero"}}}}});
        check(collectionaction::validateDescriptor(nestedArraySchema,"array").empty(),"editable nested array-of-record descriptor was rejected");
        check(collectionaction::validateInitialValue(nestedArraySchema,nestedArrayValue,"array").empty(),"nested array-of-record initial value was rejected");
        check(!collectionaction::validateInitialValue(nestedArraySchema,Json::array({Json{{"active",true}}}),"array").empty(),"record initial value missing a declared map field was accepted");
        const Json rootRecordSchema={{"version",1},{"root",{{"kind","record"},{"fields",Json::array({Json{{"name","value"},{"type",{{"kind","string"}}}}})}}}};
        check(collectionaction::validateInitialValue(rootRecordSchema,Json{{"value","ready"}},"record").empty(),"root record authoring schema was rejected");
        check(!collectionaction::validateDescriptor(nestedArraySchema,"map").empty(),"composite descriptor root kind mismatch was accepted");
        auto badSchema=arraySchema;badSchema["version"]=2;
        check(!collectionaction::validateInitialValue(badSchema,Json::array(),"array").empty(),"unsupported descriptor version was accepted");
        auto wrongMap=Json{{"version",1},{"root",{{"kind","map"},{"values",{{"kind","number"}}}}}};
        check(!collectionaction::validateInitialValue(wrongMap,Json{{" ",1}},"map").empty(),"blank map key was accepted");
        check(!collectionaction::validateInitialValue(wrongMap,Json{{u8"\u00a0",1}},"map").empty(),"Unicode whitespace map key was accepted");
        auto unknownSchema=arraySchema;unknownSchema["root"]["extra"]=true;
        check(!collectionaction::validateInitialValue(unknownSchema,Json::array(),"array").empty(),"unknown descriptor property was accepted");
        Json nestedFields=Json::array();
        for(int outer=0;outer<32;++outer) {
            Json leafFields=Json::array();
            for(int inner=0;inner<32;++inner)
                leafFields.push_back(Json{{"name",std::string(60,'a')+std::to_string(inner)},{"type",{{"kind","boolean"}}}});
            nestedFields.push_back(Json{{"name","column"+std::to_string(outer)},
                                        {"type",{{"kind","record"},{"fields",std::move(leafFields)}}}});
        }
        Json oversized={{"version",1},{"root",{{"kind","record"},{"fields",std::move(nestedFields)}}}};
        check(!collectionaction::validateInitialValue(oversized,Json::object(),"record").empty(),"oversized descriptor was accepted");
        std::cout << "PASS " << checks << " native collection action model checks\n";
    } catch (const std::exception &e) {
        std::cerr << "FAIL native collection action model: " << e.what() << '\n';
        return 1;
    }
}
