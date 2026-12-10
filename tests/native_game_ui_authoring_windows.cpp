#include "../native/desktop/windows/game_ui_authoring_model.hpp"
#include "../native/desktop/windows/property_value_policy.hpp"
#include <algorithm>
#include <iostream>
#include <functional>
#include <fstream>

using namespace gameui::model;
unsigned assertions = 0;
void check(bool yes, const char *message) { ++assertions; if (!yes) throw std::runtime_error(message); }
void rejected(const std::function<void()> &operation, const char *message) {
    bool threw = false; try { operation(); } catch (const std::exception &) { threw = true; } check(threw, message);
}
Json state(const std::string &revision = "base") {
    Json s = {{"type", "state"}, {"projectRevision", revision}, {"playing", false}};
    auto ui = library(s); ui["screens"].push_back(screen("screen-1", {1280, 720})); s["gameUI"] = ui; return s;
}
Json receipt(Json s, const Json &request, const std::string &screenID = "", const std::string &imageID = "") {
    s["gameUIReceipt"] = {{"requestId", request.at("uiRequestId")}, {"type", request.at("type")}, {"projectRevision", s.at("projectRevision")}};
    if (!screenID.empty()) s["gameUIReceipt"]["screenId"] = screenID;
    if (!imageID.empty()) s["gameUIReceipt"]["imageId"] = imageID;
    return s;
}
int main(int argc, char **argv) {
    try {
        {
            const auto empty = Json{{"projectRevision", "old"}, {"gameUI", nullptr}};
            Draft d; d.load(empty); check(!d.dirty() && d.value.is_null() && !d.create, "opening existing project created a dirty UI");
            check(library(empty).at("referenceSize") == Json::array({1280, 720}), "default reference");
            auto title = screen("s", {1920, 1080}, "title"); check(title.at("modal") == true, "title must be modal by default");
            check(screen("p", {1280, 720}, "pause").at("modal") == true, "pause modal default");
            check(screen("h", {1280, 720}, "hud").at("modal") == false, "HUD modal default");
            check(screen("default", {1280, 720}).at("role") == "title", "new screen role default");
            check(title.at("nodes")[0].at("rect").at("size") == Json::array({1920, 1080}), "root size");
            for (auto type : {"text", "button", "container", "image"}) {
                auto n = node(type, "n", "root", "img"); check(n.at("visible") == true && n.at("enabled") == true, "node defaults");
                check(n.at("hitTest") == (std::string(type) == "button" ? "auto" : "none"), "hit default");
            }
            const auto container = node("container", "container", "root"), button = node("button", "button", "root");
            check(container.at("gap") == 8 && container.at("clip") == true && container.at("name") == "컨테이너", "shared container defaults");
            check(button.at("align") == "center" && button.at("background") == "#2875DFFF" && button.at("name") == "버튼", "shared button defaults");
            for (auto role : {"title", "hud", "pause", "overlay"}) check(screen(role, {1280, 720}, role).at("name") == roleName(role), "shared role name");
            Draft dialogueDraft; auto initial = state(); dialogueDraft.load(initial, "screen-1");
            auto dialogueRequest = dialogueDraft.begin({{"type", "gameUIDialogueCreate"}}, "dialogue-request");
            check(dialogueDraft.pending() && !dialogueDraft.editable() && dialogueRequest.at("type") == "gameUIDialogueCreate", "dialogue template request did not freeze the current draft");
            auto badDialogueReceipt = state("dialogue-revision"); badDialogueReceipt["gameUI"]["screens"].push_back(screen("dialogue-1", {1280, 720}, "pause"));
            badDialogueReceipt["gameUIReceipt"] = {{"requestId", "dialogue-request"}, {"type", "gameUIDialogueCreate"}, {"projectRevision", "dialogue-revision"}, {"screenId", "missing"}};
            check(!dialogueDraft.receive(badDialogueReceipt) && !dialogueDraft.pending() && dialogueDraft.stale && dialogueDraft.value.at("id") == "screen-1", "bad dialogue receipt did not recover as stale while preserving the current screen");
            Draft acceptedDialogue; acceptedDialogue.load(initial, "screen-1");
            acceptedDialogue.begin({{"type", "gameUIDialogueCreate"}}, "dialogue-request-2");
            auto savedDialogue = state("dialogue-revision"); savedDialogue["gameUI"]["screens"].push_back(screen("dialogue-1", {1280, 720}, "pause"));
            savedDialogue["gameUIReceipt"] = {{"requestId", "dialogue-request-2"}, {"type", "gameUIDialogueCreate"}, {"projectRevision", "dialogue-revision"}, {"screenId", "dialogue-1"}};
            check(acceptedDialogue.receive(savedDialogue) && !acceptedDialogue.pending() && !acceptedDialogue.dirty() && acceptedDialogue.value.at("id") == "dialogue-1" && acceptedDialogue.selectedNode == "root", "valid dialogue receipt did not select the created screen");
            rejected([&] { node("image", "i", "root"); }, "missing image accepted");
            rejected([&] { node("unknown", "i", "root"); }, "unknown type accepted");
            d.beginScreen(false); check(d.create && d.dirty() && d.value.at("id") == "screen-1", "first new draft");
            check(empty.at("gameUI").is_null(), "authoring changed input state");
        }
        {
            auto source=state();source["gameUIQuestData"]=Json::array({Json{{"id","coins"},{"name","코인"},{"type","number"},{"initial",0}},Json{{"id","questLog"},{"name","퀘스트 일지"},{"type","stringList"},{"initial",Json::array()}}});
            const auto data=sortedQuestData(questData(source));check(validQuestData(data)&&data[0].at("id")=="coins","valid typed quest/reward data rejected or unsorted");
            auto duplicate=data;duplicate.push_back(data[0]);check(!validQuestData(duplicate),"duplicate shared variable ID accepted");
            auto invalid=data;invalid[1]["initial"]=Json::array({1});check(!validQuestData(invalid),"non-string journal entry accepted");
            Draft d;d.load(source,"screen-1");auto request=d.begin({{"type","gameUIQuestDataSet"},{"questData",data}},"quest-data");
            auto saved=state("quest-revision");saved["gameUIQuestData"]=data;auto accepted=receipt(saved,request);
            check(d.receive(accepted)&&!d.pending()&&d.baseRevision=="quest-revision"&&d.editable(),"matching quest data receipt did not advance the saved revision");
            auto second=d.begin({{"type","gameUIQuestDataSet"},{"questData",data}},"quest-data-2");auto mismatch=state("next-revision");mismatch["gameUIQuestData"]=Json::array();
            check(!d.receive(receipt(mismatch,second))&&!d.pending()&&d.stale&&!d.editable(),"mismatched quest data receipt left a pending draft or silently rebased it");
        }
        {
            Draft d; d.load(state(), "screen-1"); std::string name;
            for(int i=0;i<80;++i)name+="가";
            d.value["name"]=name; const auto original=d.value; d.beginScreen(true);
            check(d.value.at("name")==name,"80-scalar duplicate name changed or overflowed host limit");
            check(d.value.at("id")!=original.at("id")&&d.create&&d.dirty(),"duplicate did not get a new identity");
            auto expected=original; expected["id"]=d.value.at("id"); check(d.value==expected,"duplicate changed more than screen identity");
        }
        {
            Draft d; auto initial = state(); d.load(initial, "screen-1");
            d.value["name"] = "저장할 화면"; const auto snapshot = d.value;
            auto request = d.begin({{"type", "gameUIScreenSet"}, {"mode", "replace"}, {"screen", d.value}}, "request-1");
            check(d.pending() && !d.editable() && request.at("baseProjectRevision") == "base", "submission did not freeze");
            rejected([&] { d.begin(request, "request-2"); }, "duplicate submit accepted");
            check(!d.receive(initial) && d.pending() && d.dirty(), "arbitrary state acknowledged request");
            auto wrong = receipt(state("new"), request, "screen-1"); wrong["gameUIReceipt"]["requestId"] = "other";
            check(!d.receive(wrong) && d.pending() && d.value == snapshot && d.stale, "wrong receipt discarded draft");
            auto applied = receipt(state("new"), request, "screen-1");
            check(!d.receive(applied) && !d.pending() && d.stale && d.value==snapshot, "mismatched own receipt trapped pending or lost draft");
            d.load(initial,"screen-1");d.value=snapshot;request=d.begin({{"type","gameUIScreenSet"},{"mode","replace"},{"screen",d.value}},"request-1");
            applied["gameUI"]["screens"][0] = snapshot;
            check(d.receive(applied) && !d.pending() && !d.dirty() && !d.stale && d.baseRevision == "new", "matching receipt did not confirm");
            check(d.value == snapshot && initial.at("gameUI")["screens"][0].at("name") != snapshot.at("name"), "saved draft or original changed");
            auto noop = d.begin({{"type", "gameUIScreenSet"}, {"mode", "replace"}, {"screen", d.value}}, "noop");
            check(d.receive(receipt(applied, noop, "screen-1")) && !d.dirty(), "same revision no-op receipt rejected");
        }
        {
            Draft d; d.load(state(), "screen-1"); d.value["name"] = "남길 초안"; const auto saved = d.value;
            d.begin({{"type", "gameUIScreenSet"}, {"mode", "replace"}, {"screen", d.value}}, "save");
            d.receive({{"type", "notice"}, {"uiRequestId", "other"}, {"message", "unrelated"}});
            check(d.pending() && d.value == saved, "unrelated notice released submit");
            d.receive({{"type", "notice"}, {"uiRequestId", "save"}, {"message", "disk full"}});
            check(!d.pending() && d.editable() && d.dirty() && d.value == saved && d.error == "disk full", "failed save lost draft");
            d.receive(state("external")); check(d.stale && !d.editable() && d.value == saved, "external revision silently rebased draft");
            rejected([&] { d.begin({{"type", "gameUIScreenDelete"}, {"screenId", "screen-1"}}, "delete"); }, "stale deletion accepted");
            d.receive({{"type", "connectionError"}}); check(d.disconnected && d.stale && d.value == saved, "disconnect discarded draft");
        }
        {
            Draft d; auto initial = state(); d.load(initial, "screen-1"); d.value["name"] = "이미지 가져오기 중에도 보존"; auto draft = d.value;
            auto request = d.begin({{"type", "gameUIImageImport"}, {"path", "/tmp/img.png"}, {"name", "로고"}}, "image");
            auto saved = state("image-revision"); saved["gameUI"]["images"].push_back({{"id", "image-1"}, {"name", "로고"}, {"png", "host-validated"}});
            check(!d.receive(receipt(saved, request)), "image receipt without imageId accepted");
            check(d.receive(receipt(saved, request, "", "image-1")), "image import receipt rejected");
            check(d.value == draft && d.dirty() && d.baseRevision == "image-revision" && d.editable(), "own image operation discarded or blocked draft");
            request = d.begin({{"type", "gameUIImageRename"}, {"imageId", "image-1"}, {"name", "새 로고"}}, "rename");
            check(!d.receive(receipt(saved, request, "", "image-1")), "image rename acknowledged old name");
            saved["gameUI"]["images"][0]["name"] = "새 로고"; saved["projectRevision"] = "renamed";
            check(d.receive(receipt(saved, request, "", "image-1")) && d.value == draft, "image rename result");
            request = d.begin({{"type", "gameUIImageDelete"}, {"imageId", "image-1"}}, "delete");
            check(!d.receive(receipt(saved, request, "", "image-1")), "image deletion acknowledged existing image");
            saved["gameUI"]["images"] = Json::array(); saved["projectRevision"] = "deleted";
            check(d.receive(receipt(saved, request, "", "image-1")) && d.value == draft, "image deletion result");
        }
        {
            auto s = screen("s", {1280, 720});
            s["nodes"].push_back(node("container", "a", "root")); s["nodes"].push_back(node("text", "b", "a"));
            s["nodes"].push_back(node("text", "c", "root")); s["nodes"].push_back(node("container", "flow", "root")); s["nodes"][4]["layout"] = "row";
            auto original = s; rejected([&] { reparent(s, "a", "b", false); }, "noncontainer parent accepted"); check(s == original, "bad parent mutated source");
            rejected([&] { reparent(s, "a", "a", false); }, "cycle accepted"); check(s == original, "cycle mutated source");
            rejected([&] { eraseNode(s, "root"); }, "root deletion accepted");
            s["nodes"][2]["rect"]["position"] = {80, 20}; original = s;
            rejected([&] { reparent(s, "b", "flow", false); }, "flow reset without consent accepted"); check(s == original, "failed flow edit mutated rect");
            reparent(s, "b", "flow", true); check(find(s.at("nodes"), "b")->at("parent") == "flow" && find(s.at("nodes"), "b")->at("rect").at("position") == Json::array({0, 0}), "explicit flow reset failed");
            auto beforeOrder = tree(s); reorder(s, "c", -1); auto afterOrder = tree(s); check(beforeOrder != afterOrder, "sibling move did not change paint order");
            check(find(s.at("nodes"), "b")->at("parent") == "flow", "reorder moved subtree ownership");
            eraseNode(s, "flow"); check(!find(s.at("nodes"), "flow") && !find(s.at("nodes"), "b") && find(s.at("nodes"), "a"), "subtree delete incorrect");
            check(tree(s).size() == s.at("nodes").size(), "tree omitted valid nodes");
        }
        {
            auto s = screen("deep", {1280, 720}); auto parent = std::string("root");
            for (int i = 1; i < 16; ++i) { auto id = "n" + std::to_string(i); s["nodes"].push_back(node("container", id, parent)); parent = id; }
            s["nodes"].push_back(node("text", "leaf", "root")); auto original = s;
            rejected([&] { reparent(s, "leaf", "n15", false); }, "depth17 accepted"); check(s == original, "depth error mutated tree");
            rejected([&] { reparent(s, "n1", "n15", false); }, "descendant cycle accepted"); check(s == original, "descendant cycle mutated tree");
        }
        {
            auto s = screen("add-depth", {1280, 720}); auto parent = std::string("root");
            for(int i=1;i<16;++i) { auto id="depth-"+std::to_string(i);s["nodes"].push_back(node("container",id,parent));parent=id; }
            const auto original=s;
            rejected([&] { addNode(s,"text","depth-15"); },"depth17 Add accepted and hidden from tree");
            check(s==original,"failed depth Add changed draft");
            const auto id=addNode(s,"text","depth-14");
            check(find(s.at("nodes"),id)!=nullptr&&tree(s).size()==s.at("nodes").size(),"depth16 Add rejected or hidden from tree");
            check(find(s.at("nodes"),id)->at("parent")=="depth-14","depth16 Add changed parent");
            auto full=screen("full",{1280,720});for(int i=1;i<256;++i)full["nodes"].push_back(node("text","text-"+std::to_string(i),"root"));
            const auto fullBefore=full;
            rejected([&] { addNode(full,"text","root"); },"node257 Add accepted");check(full==fullBefore,"node cap Add damaged draft");
            const auto before=s;rejected([&] { addNode(s,"image","root"); },"missing image Add accepted");check(s==before,"invalid image Add changed draft");
        }
        {
            auto n = node("container", "padding", "root"); n["padding"] = {11, 22, 33, 44};
            auto f = paddingFields(n);
            check(f.at("paddingLeft") == 11 && f.at("paddingTop") == 22 && f.at("paddingRight") == 33 && f.at("paddingBottom") == 44, "padding labels disagree with shared LTRB layout");
            applyPadding(n, f); check(n.at("padding") == Json::array({11, 22, 33, 44}), "padding roundtrip reordered edges");
            f["paddingTop"] = 99; applyPadding(n, f); check(n.at("padding") == Json::array({11, 99, 33, 44}), "single top edit changed a different edge");
        }
        {
            auto s = state(); auto v = [](const char *key, const char *type) { return Json{{"variable", key}, {"name", key}, {"type", type}, {"initial", 0}}; };
            auto quests = Json{{"variable", "game:questLog"}, {"name", "퀘스트 일지"}, {"type", "stringList"}, {"initial", Json::array({"Find the key"})}};
            s["gameUIBindingOptions"] = {{"game", Json::array({v("game:score", "number"), v("game:ready", "boolean"), quests, v("game:actor", "actor")})},
                                        {"levels", {{"a", Json::array({v("level:count", "number"), v("level:flag", "boolean")})}, {"b", Json::array({v("level:count", "string"), v("level:flag", "boolean")})}}}};
            auto screen = s.at("gameUI").at("screens")[0]; check(bindingOptions(s, screen, false).size() == 3, "unspecified levels leaked level bindings or omitted string lists");
            screen["levels"] = {"a", "b"}; auto all = bindingOptions(s, screen, false); check(all.size() == 4, "level type intersection wrong");
            check(std::any_of(all.begin(), all.end(), [](const Json &entry) { return entry.at("variable") == "game:questLog"; }), "string-list binding option omitted");
            check(bindingOptions(s, screen, true).size() == 2, "nonboolean visible bindings leaked");
            screen["levels"] = {"a", "missing"}; check(bindingOptions(s, screen, false).size() == 3, "missing level ignored");
        }
        {
            Draft d; d.load(state(), "screen-1");
            for (int i = 1; i < 256; ++i) { auto n = node("text", "text-" + std::to_string(i), "root"); n["text"] = std::string(1024, '\x01'); d.value["nodes"].push_back(n); }
            auto request = d.begin({{"type", "gameUIScreenSet"}, {"mode", "replace"}, {"screen", d.value}}, "maximum");
            check(request.dump().size() < 3 * 1024 * 1024, "valid 256-node escaped screen exceeds transport");
            check(request.dump().size() > 1024 * 1024, "transport-bound test fixture too small");
            d.receive({{"type", "notice"}, {"uiRequestId", "maximum"}}); auto saved = d.value;
            auto oversized = Json{{"type", "gameUIScreenSet"}, {"screen", std::string(3 * 1024 * 1024, 'x')}};
            rejected([&] { d.begin(oversized, "oversized"); }, "oversized request accepted"); check(!d.pending() && d.value == saved, "oversized request damaged draft or pending state");
        }
        {
            Preview p; const auto s = screen("preview", {1280, 720});
            auto request = p.begin(s, "project", "request", "draft", 1280, 720);
            check(p.status == Preview::Status::Pending && request.at("screen") == s && request.at("draftRevision") == "draft", "preview begin");
            auto response = Json{{"type", "gameUIPreview"}, {"uiRequestId", "request"}, {"projectRevision", "project"}, {"screenId", "preview"}, {"draftRevision", "draft"}, {"projection", {{"width", 1280}, {"height", 720}, {"nodes", Json::array()}}}};
            for (auto key : {"uiRequestId", "projectRevision", "screenId", "draftRevision"}) { auto wrong = response; wrong[key] = "old"; check(!p.receive(wrong) && p.status == Preview::Status::Pending, "wrong preview identity accepted"); }
            auto wrongSize = response; wrongSize["projection"]["width"] = 640; check(!p.receive(wrongSize), "wrong viewport accepted");
            check(p.receive(response) && p.status == Preview::Status::Valid && p.projection.is_object(), "valid preview rejected");
            check(!p.receive(response), "duplicate preview republished");
            p.invalidate(); check(p.status == Preview::Status::Unchecked && p.projection.is_null() && p.requestID.empty(), "dirty/stale/disconnected preview invalidation");
            check(!p.receive(response), "invalidated preview accepted late result");
            p.begin(s, "project", "strict", "draft2", 1280, 720);
            check(!p.receive({{"type", "notice"}, {"uiRequestId", "other"}, {"message", "ignore"}}), "unrelated notice applied to preview");
            check(p.receive({{"type", "notice"}, {"uiRequestId", "strict"}, {"message", "invalid body"}}) && p.status == Preview::Status::Error && p.error == "invalid body" && p.projection.is_null(), "strict-body correlated notice left preview pending");
            p.begin(s, "new-project", "worker", "draft3", 800, 600);
            check(p.receive({{"type", "gameUIPreview"}, {"uiRequestId", "worker"}, {"projectRevision", "new-project"}, {"screenId", "preview"}, {"draftRevision", "draft3"}, {"error", "bad binding"}}) && p.status == Preview::Status::Error, "worker preview failure");
        }
        {
            using namespace behaviorui::propertyvalue;
            const auto field = Json{{"preserveUnchanged", true}};
            check(preserve(field, false, true), "untouched stored property lost");
            check(!preserve(field, true, true) && !preserve(field, false, false) && !preserve(Json::object(), false, true), "preservation incorrectly changed default forms");
            const std::string raw = std::string("앞\0뒤 \\0 literal", 18);
            const auto shown = showNul(raw); check(shown.find('\0') == std::string::npos && readNul(shown) == raw, "NUL/native text roundtrip lost suffix or backslash");
            check(readNul("before\\0after") == std::string("before\0after", 12), "explicit NUL input");
            rejected([&] { readNul("bad\\q"); }, "unknown control escape silently normalized");
            rejected([&] { readNul("trailing\\"); }, "trailing escape silently normalized");
            const auto tiny = std::numeric_limits<double>::denorm_min(), huge = std::numeric_limits<double>::max();
            check(finiteNumber(L"4.9406564584124654e-324") == tiny, "representable subnormal rejected");
            check(finiteNumber(L"1.7976931348623157e308") == huge, "maximum finite fallback rejected");
            check(finiteNumber(L" -1.7976931348623157e308  ") == -huge, "negative maximum finite fallback rejected");
            rejected([&] { finiteNumber(L"1e-9999"); }, "unrepresentable underflow silently became zero");
            rejected([&] { finiteNumber(L"1e9999"); }, "overflow accepted");
            rejected([&] { finiteNumber(L"nan"); }, "nan accepted");
            rejected([&] { finiteNumber(L"12oops"); }, "numeric suffix accepted");
            rejected([&] { finiteNumber(std::wstring(L"12\0tail", 7)); }, "embedded NUL numeric truncation accepted");
        }
        if (argc == 3) {
            std::ifstream input(argv[1]); if (!input) throw std::runtime_error("missing shared UI fixture");
            Json fixture; input >> fixture; auto ui = library(Json::object()); ui["images"] = fixture.at("ui").at("images");
            const auto imageID = ui.at("images")[0].at("id").get<std::string>();
            for (auto role : {"title", "hud", "pause", "overlay"}) {
                auto s = screen(role, ui.at("referenceSize"), role);
                for (auto kind : {"text", "image", "button", "container"}) s["nodes"].push_back(node(kind, std::string(role) + "-" + kind, s.at("root"), imageID));
                ui["screens"].push_back(std::move(s));
            }
            std::ofstream output(argv[2]); if (!output) throw std::runtime_error("cannot write native defaults output"); output << ui.dump(2) << '\n';
        } else if (argc != 1) throw std::runtime_error("expected either no arguments or fixture and output paths");
        std::cout << "PASS " << assertions << " authoring model assertions\n";
    } catch (const std::exception &e) { std::cerr << e.what() << '\n'; return 1; }
}
