"""Compile and run the portable collection action model checks."""
from pathlib import Path
import os
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = Path(os.environ.get("VIBEREAL_REPO_ROOT") or ROOT).resolve()


def check_editor_wiring():
    mac_tree = (ROOT / "native/desktop/macos/ActionTree.m").read_text()
    mac_validation = (ROOT / "native/desktop/macos/BehaviorValidation.m").read_text()
    windows_actions = (ROOT / "native/desktop/windows/behavior_actions.cpp").read_text()
    windows_validation = (ROOT / "native/desktop/windows/behavior_validation.cpp").read_text()
    windows_values = (ROOT / "native/desktop/windows/behavior_values.cpp").read_text()
    windows_editor = (ROOT / "native/desktop/windows/behavior_editor.cpp").read_text()
    mac_logic_editor = (ROOT / "native/desktop/macos/LogicEditor.m").read_text()
    mac_function_editor = (ROOT / "native/desktop/macos/FunctionEditor.m").read_text()
    windows_functions = (ROOT / "native/desktop/windows/behavior_functions.cpp").read_text()
    windows_core = (ROOT / "native/desktop/windows/behavior_core.hpp").read_text()
    go_behavior = (ROOT / "internal/studio/behavior.go").read_text()
    web_components = (ROOT / "web/scene/components.js").read_text()
    web_behavior = (ROOT / "web/runtime/behavior.js").read_text()
    mac_expressions = (ROOT / "native/desktop/macos/ExpressionEditor.m").read_text()
    windows_expressions = (ROOT / "native/desktop/windows/behavior_value_core.inc").read_text()
    catalog = (ROOT / "internal/studio/behavior_catalog.go").read_text()
    expression_catalog = (ROOT / "internal/studio/expressions.go").read_text()
    native_qa = (REPO_ROOT / ".github/scripts/native_qa.py").read_text()
    assertions = [
        ('[type isEqual:@"forEach"]' in mac_tree and 'label:@"각 원소에 대해"' in mac_tree,
         "macOS forEach fields and nested action body are not wired"),
        ("forEachError(a,c)" in mac_validation and 'blockError(a[@"actions"]' in mac_validation,
         "macOS forEach validation does not recurse into its body"),
        ("editForEach" in windows_actions and '각 원소에 대해' in windows_actions,
         "Windows forEach editor or nested action body is not wired"),
        ("validateForEachBindings(a,c.variables)" in windows_validation and "loopEscape(a.at(\"actions\"))" in windows_validation,
         "Windows forEach binding and body validation are not wired"),
        (all(f'@"{op}"' in mac_expressions for op in ("length", "get", "contains", "hasKey", "sort", "append", "removeAt", "put", "delete")) and "directCollectionSource" in mac_expressions,
         "macOS collection expression typing is not wired"),
        (all(f'operation=="{op}"' in windows_expressions for op in ("length", "get", "contains", "hasKey", "sort", "append", "removeAt", "put", "delete")) and "expressionCollectionSchema(sourceExpression,c)" in windows_expressions,
         "Windows collection expression typing is not wired"),
        ("collectionDescriptorMatches" in windows_validation and "expressionCollectionSchema" in mac_validation,
         "composite expression assignment does not preserve exact collection descriptors"),
        ("expressionCollectionSchema(sourceExpression,c)" in windows_expressions and
         "expressionCollectionSchema(args[0],context)" in mac_validation and
         "expressionCollectionSchema(args[0],_context)" in mac_expressions,
         "nested get/length collection descriptor inference is not wired across native sources"),
        ("return expressionCollectionSchema(args[0],c);" in windows_expressions and
         "return [args isKindOfClass:NSArray.class]&&args.count?expressionCollectionSchema(first,context):nil;" in mac_validation and
         "return [args isKindOfClass:NSArray.class]&&args.count?expressionCollectionSchema(first,context):nil;" in mac_expressions,
         "computed collection operations do not preserve descriptors recursively across native sources"),
        ("operation==\"get\"" in windows_expressions and 'elementType=="record"' in windows_expressions and
         'expressionCollectionSchema(args[1],c)!=expected' in windows_expressions and
         'sourceType!="array"||second!="number"' in windows_expressions,
         "Windows collection expression typing does not enforce exact composite mutation descriptors"),
        ("operationResultAccepts" in mac_expressions and "compositeType(elementType)" in mac_expressions and
         "expressionCollectionSchema(args[1],context)" in mac_expressions and
         "배열 원소 descriptor를 확인하세요." in mac_expressions,
         "macOS expression editor does not enforce descriptor-matched composite mutation operands"),
        ('expectedSchema=@{@"version":@1,@"root":element}' in mac_expressions and
         'candidate[@"typeSchema"] isEqual:expectedSchema' in mac_expressions and
         'const Json expected{{"version",1},{"root",*element}};' in windows_values and
         'candidate.value("typeSchema",Json())==expected' in windows_values,
         "native append/put editors do not seed a source variable with the exact composite descriptor"),
        ('wanted=="record"' in windows_values and 'id=="get"' in windows_values,
         "Windows value editor does not expose nested composite get results"),
        ('expected=="typedValue"' in (ROOT / "native/desktop/windows/behavior_value_core.inc").read_text() and
         'expected isEqual:@"typedValue"' in (ROOT / "native/desktop/macos/ExpressionEditor.m").read_text(),
         "native editors do not admit typedValue operands"),
        ('introducedAction(8, item("forEach"' in catalog,
         "forEach is missing from the native action catalog"),
        (all(f'"id": "{op}"' in expression_catalog for op in ("length", "get", "contains", "hasKey", "sort", "append", "removeAt", "put", "delete")),
         "collection expression operators are missing from the shared catalog"),
        ('"id": "append"' in expression_catalog and '"id": "put"' in expression_catalog and
         expression_catalog.count('"typedValue"') >= 2,
         "append/put do not expose the descriptor-checked typedValue input"),
        ('"native_collection_action_model"' in native_qa,
         "portable collection model is missing from quota-free native QA"),
        ("isCompositeType" in mac_logic_editor and '@"record"' in mac_logic_editor and
         '타입 구조(JSON · 중첩/레코드)' in mac_logic_editor and 'descriptorField[@"readOnly"]' not in mac_logic_editor and
         'VRBehaviorCompositeVariableError(value)' in mac_logic_editor,
         "macOS variable editor does not expose editable nested descriptors and root records"),
        ('option("record","레코드")' in windows_editor and
         'collectionaction::validateDescriptor(descriptor,kind)' in windows_editor and
         'collectionaction::validateInitialValue(descriptor,initialValue,kind)' in windows_editor and
         'descriptorText["readOnly"]' not in windows_editor,
         "Windows variable editor does not expose or validate editable nested descriptors and root records"),
        ('typeSchemaText' in mac_function_editor and 'initialJSON' in mac_function_editor and
         'returnSchemaText' in mac_function_editor and 'VRBehaviorCompositeVariableError(out)' in mac_function_editor,
         "macOS function editor does not expose composite parameter/local/return descriptors"),
        ('typeSchemaText' in windows_functions and 'initialJSON' in windows_functions and
         'returnSchema' in windows_functions and 'validateInitialValue' in windows_functions and
         'Json returnSchema' in windows_core,
         "Windows function editor does not expose composite parameter/local/return descriptors"),
        ('value.erase("typeSchema")' in windows_functions and 'draft.erase("returnSchema")' in windows_functions and
         'removeObjectForKey:@"typeSchema"' in mac_function_editor and 'removeObjectForKey:@"returnSchema"' in mac_function_editor,
         "function editors retain stale composite descriptors after changing back to scalar types"),
        ('collectionDescriptorMatches(arg.at("value"),*p,c)' in windows_validation and
         'collectionDescriptorMatches(a.at("value"),Json{{"typeSchema",c.returnSchema}},c)' in windows_validation and
         'result->value("typeSchema",Json())==f->at("returnSchema")' in windows_validation and
         'expressionCollectionSchema(arg[@"value"],c)' in mac_validation and
         'expressionCollectionSchema(a[@"value"],c)' in mac_validation,
         "native validators do not preserve exact function signature descriptors"),
        ('logicCompositeFunctionTypeValid' in mac_validation and
         'validateDescriptor(p.at("typeSchema"),type)' in windows_validation and
         'if(f.contains("returnSchema"))version=8' in windows_validation,
         "native validators do not validate and promote composite function signatures"),
        ("복합 변수는 조건 비교에 아직 사용할 수 없습니다." not in go_behavior and
         "복합 변수는 조건 비교에 아직 사용할 수 없습니다." not in web_components and
         'collectionDescriptorMatches(condition.at("value"),*v,c)' in windows_expressions and
         '복합 값은 대상 변수와 같은 typeSchema여야 합니다.' in mac_validation and
         "inspectCondition" in web_behavior and "VibeValueTypes.equals" in web_behavior,
         "composite condition schema checks or runtime value equality are not wired across platforms"),
        ('collectionDescriptorMatches(arg.at("value"),*p,c)' in windows_validation and
         'collectionDescriptorMatches(a.at("value"),Json{{"typeSchema",c.returnSchema}},c)' in windows_validation and
         'result->value("typeSchema",Json())==f->at("returnSchema")' in windows_validation,
         "Windows portable function arguments, returns, and destinations do not preserve composite descriptors"),
        ('c.returnSchema=f.value("returnSchema",Json())' in windows_validation and
         'validateDescriptor(p.at("typeSchema"),type)' in windows_validation and
         'validateInitialValue(p.at("typeSchema"),p.at("initial"),t)' in windows_validation,
         "Windows portable function signatures do not validate composite schemas and local initial values"),
    ]
    for passed, message in assertions:
        if not passed:
            raise AssertionError(message)
    print(f"PASS {len(assertions)} native editor source-wiring checks")


def main():
    env = {key: value for key, value in os.environ.items()
           if not key.endswith("_API_KEY") and not key.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-collection-action-") as temporary:
        for name in ("native_collection_action_model", "native_collection_expression"):
            binary = Path(temporary) / name
            sources = [str(ROOT / f"tests/{name}.cpp")]
            if name == "native_collection_expression":
                sources.append(str(ROOT / "native/desktop/windows/behavior_validation.cpp"))
            subprocess.run(["c++", "-std=c++17", "-O0", *sources, "-o", str(binary)],
                           cwd=ROOT, env=env, check=True)
            subprocess.run([str(binary)], cwd=ROOT, env=env, check=True)
    check_editor_wiring()


if __name__ == "__main__":
    main()
