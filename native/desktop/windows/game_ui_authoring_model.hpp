#pragma once
// Authoring-only state. Layout, binding evaluation and PNG validation remain in
// the host/engine; this model never interprets a state update as an apply ACK.
#include "vendor/json.hpp"
#include <algorithm>
#include <cmath>
#include <set>
#include <stdexcept>
#include <string>
#include <vector>

namespace gameui::model {
using Json = nlohmann::json;
inline constexpr const char *paddingKeys[] = {"paddingLeft", "paddingTop", "paddingRight", "paddingBottom"};
inline Json paddingFields(const Json &node) {
    Json fields = Json::object(); for (int i = 0; i < 4; ++i) fields[paddingKeys[i]] = node.at("padding")[i]; return fields;
}
inline void applyPadding(Json &node, const Json &fields) {
    Json values = Json::array(); for (const auto *key : paddingKeys) values.push_back(fields.at(key)); node["padding"] = std::move(values);
}
inline const Json *find(const Json &items, const std::string &id) {
    if (!items.is_array()) return nullptr;
    for (const auto &item : items) if (item.value("id", "") == id) return &item;
    return nullptr;
}
inline Json *find(Json &items,const std::string &id){if(!items.is_array())return nullptr;for(auto &item:items)if(item.value("id","")==id)return &item;return nullptr;}
inline Json library(const Json &state) {
    if (state.contains("gameUI") && state.at("gameUI").is_object()) return state.at("gameUI");
    return {{"version", 1}, {"referenceSize", {1280, 720}}, {"screens", Json::array()}, {"images", Json::array()}};
}
inline std::string freshID(const Json &items, const std::string &prefix) {
    for (unsigned n = 1; ; ++n) {
        auto id = prefix + "-" + std::to_string(n);
        if (!find(items, id)) return id;
    }
}
inline std::string roleName(const std::string &role) {
    if(role=="title")return "타이틀";
    if(role=="hud")return "HUD";
    if(role=="pause")return "일시 정지";
    if(role=="overlay")return "오버레이";
    throw std::runtime_error("지원하지 않는 화면 역할입니다.");
}
inline Json node(const std::string &type, const std::string &id, const std::string &parent,
                 const std::string &image = "") {
    const auto name=type=="text"?"텍스트":type=="image"?"이미지":type=="button"?"버튼":"컨테이너";
    Json n = {{"id", id}, {"name", name}, {"type", type}, {"parent", parent},
              {"rect", {{"anchor", {0, 0}}, {"pivot", {0, 0}}, {"position", {0, 0}}, {"size", {240, 64}}}},
              {"visible", true}, {"enabled", true}, {"hitTest", type == "button" ? "auto" : "none"}};
    if (type == "container") {
        n.update({{"layout", "canvas"}, {"gap", 8}, {"padding", {0, 0, 0, 0}}, {"clip", true}, {"background", "#00000000"}});
    } else if (type == "text" || type == "button") {
        n.update({{"text", type == "button" ? "버튼" : "텍스트"}, {"fontSize", 24}, {"color", "#FFFFFFFF"}, {"align", "left"}, {"wrap", true}});
        if (type == "button") { n["background"] = "#2875DFFF"; n["align"] = "center"; }
    } else if (type == "image") {
        if (image.empty()) throw std::runtime_error("이미지를 먼저 가져오세요.");
        n.update({{"imageId", image}, {"fit", "contain"}, {"tint", "#FFFFFFFF"}});
    } else throw std::runtime_error("지원하지 않는 UI 요소 종류입니다.");
    return n;
}
inline Json screen(const std::string &id, const Json &reference, const std::string &role = "title") {
    auto root = node("container", "root", ""); root["name"] = "화면 루트"; root["rect"]["size"] = reference;
    return {{"id", id}, {"name", roleName(role)}, {"role", role}, {"modal", role == "title" || role == "pause"},
            {"levels", Json::array()}, {"root", "root"}, {"nodes", Json::array({root})}};
}
inline std::string addNode(Json &s, const std::string &type, const std::string &parent,
                           const std::string &image = "") {
    auto &nodes = s.at("nodes");
    if (nodes.size() >= 256) throw std::runtime_error("한 화면은 256개 요소까지입니다.");
    const auto *container = find(nodes, parent);
    if (!container || container->value("type", "") != "container") throw std::runtime_error("부모 Container를 선택하세요.");
    // Validate before appending so a rejected child cannot disappear from the
    // depth-bounded outline while making the whole screen impossible to save.
    std::set<std::string> ancestors;
    auto cursor = parent;
    for (;;) {
        if (!ancestors.insert(cursor).second || ancestors.size() >= 16)
            throw std::runtime_error("UI 계층은 루트를 포함해 16단계까지입니다. 더 위의 Container를 선택하세요.");
        const auto *ancestor = find(nodes, cursor);
        if (!ancestor || ancestor->value("type", "") != "container") throw std::runtime_error("부모 Container 계층을 확인하세요.");
        if (cursor == s.at("root")) break;
        cursor = ancestor->value("parent", "");
        if (cursor.empty()) throw std::runtime_error("부모가 화면 루트에 연결되지 않았습니다.");
    }
    const auto id = freshID(nodes, "node");
    auto value = node(type, id, parent, image);
    nodes.push_back(std::move(value));
    return id;
}
inline std::set<std::string> subtree(const Json &s, const std::string &id) {
    if (!find(s.at("nodes"), id)) throw std::runtime_error("UI 요소를 찾을 수 없습니다.");
    std::set<std::string> members{id}; bool more = true;
    while (more) {
        more = false;
        for (const auto &n : s.at("nodes")) if (members.count(n.value("parent", ""))) more |= members.insert(n.at("id")).second;
    }
    return members;
}
inline void eraseNode(Json &s, const std::string &id) {
    if (id == s.at("root")) throw std::runtime_error("루트는 삭제할 수 없습니다.");
    const auto members = subtree(s, id); auto &nodes = s.at("nodes");
    nodes.erase(std::remove_if(nodes.begin(), nodes.end(), [&](const Json &n) { return members.count(n.at("id")); }), nodes.end());
}
inline void reparent(Json &s, const std::string &id, const std::string &parent, bool resetFlow) {
    if (id == s.at("root")) throw std::runtime_error("루트의 부모는 바꿀 수 없습니다.");
    const auto *p = find(s.at("nodes"), parent);
    if (!p || p->value("type", "") != "container" || subtree(s, id).count(parent))
        throw std::runtime_error("자신이나 자손 이외의 Container를 선택하세요.");
    Json next = s;
    for (auto &n : next.at("nodes")) if (n.at("id") == id) {
        n["parent"] = parent;
        if (p->at("layout") != "canvas") for (auto key : {"anchor", "pivot", "position"}) {
            if (n["rect"][key] != Json::array({0, 0}) && !resetFlow)
                throw std::runtime_error("row/column 부모의 자식은 위치·앵커·피벗을 0으로 초기화해야 합니다.");
            n["rect"][key] = Json::array({0, 0});
        }
    }
    // Moving a whole subtree can exceed the authoring depth even without a cycle.
    for (const auto &n : next.at("nodes")) {
        auto cursor = n.at("id").get<std::string>(); unsigned depth = 0;
        while (!cursor.empty()) {
            if (++depth > 16) throw std::runtime_error("UI 계층은 루트를 포함해 16단계까지입니다.");
            const auto *ancestor = find(next.at("nodes"), cursor);
            if (!ancestor) throw std::runtime_error("부모 요소가 없습니다.");
            cursor = ancestor->value("parent", "");
        }
    }
    s = std::move(next);
}
inline void reorder(Json &s, const std::string &id, int direction) {
    auto &items = s.at("nodes"); const auto *selected = find(items, id);
    if (!selected || selected->at("parent") == "") return;
    std::vector<size_t> siblings; size_t current = 0;
    for (size_t i = 0; i < items.size(); ++i) if (items[i].at("parent") == selected->at("parent")) {
        if (items[i].at("id") == id) current = siblings.size(); siblings.push_back(i);
    }
    const int target = int(current) + direction;
    if (target >= 0 && target < int(siblings.size())) std::swap(items[siblings[current]], items[siblings[size_t(target)]]);
}
inline std::vector<std::pair<std::string, unsigned>> tree(const Json &s) {
    std::vector<std::pair<std::string, unsigned>> out;
    if (!s.is_object()) return out;
    auto visit = [&](auto &&self, const std::string &id, unsigned depth) -> void {
        if (depth >= 16 || out.size() >= 256) return;
        out.emplace_back(id, depth);
        for (const auto &n : s.at("nodes")) if (n.at("parent") == id) self(self, n.at("id"), depth + 1);
    };
    visit(visit, s.at("root"), 0); return out;
}
inline Json bindingOptions(const Json &state, const Json &s, bool booleanOnly) {
    Json out = Json::array(); const auto catalog = state.value("gameUIBindingOptions", Json::object());
    auto allowed = [&](const Json &v) { auto type = v.value("type", ""); return (type == "boolean" || (!booleanOnly && (type == "number" || type == "string" || type == "stringList"))); };
    for (const auto &v : catalog.value("game", Json::array())) if (allowed(v)) out.push_back(v);
    const auto levels = catalog.value("levels", Json::object());
    const auto selected = s.value("levels", Json::array());
    if (!selected.empty() && levels.contains(selected[0].get<std::string>())) {
        for (const auto &v : levels.at(selected[0].get<std::string>())) if (allowed(v)) {
            bool common = true;
            for (const auto &id : selected) {
                bool found = false;
                for (const auto &other : levels.value(id.get<std::string>(), Json::array()))
                    if (other.value("variable", "") == v.value("variable", "") && other.value("type", "") == v.value("type", "")) found = true;
                common &= found;
            }
            if (common) out.push_back(v);
        }
    }
    return out;
}
inline Json questData(const Json &state) {
    const auto value=state.value("gameUIQuestData",Json::array());return value.is_array()?value:Json::array();
}
inline std::string questDataType(const std::string &type) {
    return type=="boolean"||type=="number"||type=="string"||type=="stringList"?type:std::string();
}
inline bool validQuestData(const Json &items) {
    if(!items.is_array()||items.size()>128)return false;std::set<std::string> ids;
    for(const auto &item:items) {
		if(!item.is_object()||!item.contains("id")||!item.at("id").is_string()||!item.contains("name")||!item.at("name").is_string()||
		   !item.contains("type")||!item.at("type").is_string()||!item.contains("initial"))return false;
        const auto id=item.at("id").get<std::string>(),name=item.at("name").get<std::string>(),type=item.at("type").get<std::string>();
        if(id.empty()||id.size()>64||!std::all_of(id.begin(),id.end(),[](unsigned char c){return(c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='_'||c=='-';})||
           name.empty()||name.size()>320||!ids.insert(id).second||questDataType(type).empty())return false;
        const auto &initial=item.at("initial");
        if((type=="boolean"&&!initial.is_boolean())||(type=="number"&&(!initial.is_number()||!std::isfinite(initial.get<double>())))||
           (type=="string"&&!initial.is_string())||(type=="stringList"&&(!initial.is_array()||std::any_of(initial.begin(),initial.end(),[](const Json &v){return !v.is_string();}))))return false;
        if(item.contains("options")) {
            const auto &options=item.at("options");if(type!="string"||!options.is_array()||options.size()>32)return false;
            std::set<std::string> values;for(const auto &v:options)if(!v.is_string()||v.get<std::string>().empty()||v.get<std::string>().size()>640||!values.insert(v.get<std::string>()).second)return false;
        }
    }
    return true;
}
inline Json sortedQuestData(Json items) {
    if(!items.is_array())return Json::array();
    for(auto &item:items)if(item.is_object()&&item.contains("options")&&item["options"].is_array()&&item["options"].empty())item.erase("options");
    std::sort(items.begin(),items.end(),[](const Json &a,const Json &b){return a.value("id","")<b.value("id","");});return items;
}

struct Preview {
    enum class Status { Unchecked, Pending, Valid, Error };
    Status status = Status::Unchecked;
    std::string requestID, projectRevision, screenID, draftRevision, error;
    int width = 0, height = 0;
    Json projection;
    void invalidate() {
        status = Status::Unchecked; requestID.clear(); projection = nullptr; error.clear();
    }
    Json begin(const Json &screen, const std::string &base, const std::string &request,
               const std::string &revision, int w, int h, int uiVersion=1) {
        requestID = request; projectRevision = base; screenID = screen.at("id"); draftRevision = revision;
        width = w; height = h; status = Status::Pending; projection = nullptr; error.clear();
        Json result={{"type", "gameUIPreview"}, {"baseProjectRevision", base}, {"uiRequestId", request}, {"draftRevision", revision},
                {"screenId", screenID}, {"screen", screen}, {"width", w}, {"height", h}, {"variables", Json::object()}};
        if(uiVersion>=2)result["uiVersion"]=uiVersion;return result;
    }
    bool receive(const Json &m) {
        if (status != Status::Pending || requestID.empty() || m.value("uiRequestId", "") != requestID) return false;
        const auto kind = m.value("type", "");
        if (kind == "notice" && !m.value("pending", false)) {
            projection = nullptr; status = Status::Error; error = m.value("message", "초안 배치 요청을 처리하지 못했습니다."); return true;
        }
        if (kind != "gameUIPreview" || m.value("projectRevision", "") != projectRevision ||
            m.value("screenId", "") != screenID || m.value("draftRevision", "") != draftRevision) return false;
        if (m.contains("error")) { projection = nullptr; status = Status::Error; error = m.at("error"); return true; }
        const auto value = m.value("projection", Json::object());
        if (value.value("width", 0.0) != width || value.value("height", 0.0) != height ||
            !value.contains("nodes") || !value.at("nodes").is_array() || value.at("nodes").size() > 256) return false;
        projection = value; status = Status::Valid; error.clear(); return true;
    }
};

struct Draft {
    Json state = Json::object(), value, original, pendingRequest;
    std::string baseRevision, selectedNode, error;
    bool create = false, stale = false, disconnected = false;
    int uiVersion=1, originalUIVersion=1;
    bool pending() const { return pendingRequest.is_object(); }
    bool dirty() const { return value.is_object() && (create || value != original || uiVersion!=originalUIVersion); }
    bool editable() const { return !pending() && !disconnected && !stale && !state.value("playing", false) && !baseRevision.empty(); }
    bool acceptsButton(const Json &expected,const std::string &revision)const{return editable()&&value.is_object()&&value==expected&&baseRevision==revision;}
    bool applyButton(const Json &expected,const std::string &revision,const std::string &id,const Json &click,int version){
        const int required=!click.is_null()&&click.is_object()&&click.value("kind","")=="branch"?5:!click.is_null()&&click.is_object()&&click.value("kind","")=="screen"?4:2;
        if(!acceptsButton(expected,revision)||(version!=uiVersion&&(version!=2&&version!=3&&version!=4&&version!=5&&version!=6))||version<uiVersion||(!click.is_null()&&version<required))return false;
        auto candidate=value;auto *button=find(candidate["nodes"],id);if(!button||button->value("type","")!="button")return false;
        if(click.is_null())button->erase("onClick");else(*button)["onClick"]=click;value.swap(candidate);uiVersion=version;return true;
    }
    // Candidates come only from the shared geometry/history core. Copy before
    // entry, then swap atomically after checking the exact displayed snapshot.
    bool applyCanvas(const Json &expected, Json candidate) {
        if (!editable() || !value.is_object() || value != expected || !candidate.is_object() ||
            candidate.value("id", "") != value.value("id", "") || candidate == value) return false;
        value.swap(candidate); return true;
    }
    void load(const Json &s, const std::string &screenID = "") {
        state = s; baseRevision = s.value("projectRevision", ""); stale = disconnected = false; pendingRequest = nullptr; error.clear();
        const auto ui = library(s); const auto *found = find(ui.at("screens"), screenID);
        uiVersion=originalUIVersion=ui.value("version",1);
        value = found ? *found : Json(); original = value; create = false;
        selectedNode = found ? found->at("root").get<std::string>() : "";
    }
    void beginScreen(bool duplicate) {
        const auto ui = library(state); const auto id = freshID(ui.at("screens"), "screen");
        // Display names need not be unique. Keep even an 80-scalar name intact;
        // the creator can explicitly rename the duplicate in screen details.
        if (duplicate && value.is_object()) value["id"] = id;
        else {value = screen(id, ui.at("referenceSize"));uiVersion=originalUIVersion=ui.value("version",1);}
        create = true; original = nullptr; selectedNode = value.at("root");
    }
    Json begin(Json request, const std::string &requestID) {
        if (!editable()) throw std::runtime_error("프로젝트 변경·연결 상태를 확인하세요. 초안은 보존했습니다.");
        request["baseProjectRevision"] = baseRevision; request["uiRequestId"] = requestID;
        if(request.value("type","")=="gameUIScreenSet"&&uiVersion>=2)request["uiVersion"]=uiVersion;
        auto wire = request; wire["ipc"] = {{"session", std::string(26, 'S')}, {"seq", 9007199254740991ULL}};
        if (wire.dump().size() > 3 * 1024 * 1024) throw std::runtime_error("요청이 3 MiB 한도를 넘었습니다. 초안은 보존했습니다.");
        pendingRequest = request; error.clear(); return request;
    }
    bool receiptMatches(const Json &m) const {
        if (!pending()) return false;
        const auto r = m.value("gameUIReceipt", Json::object()); const auto type = pendingRequest.value("type", "");
        if (r.value("requestId", "") != pendingRequest.value("uiRequestId", "") || r.value("type", "") != type ||
            r.value("projectRevision", "") != m.value("projectRevision", "") || m.value("projectRevision", "").empty()) return false;
        const auto ui = library(m);
        if (type == "gameUIScreenSet") {
            const auto &screen = pendingRequest.at("screen"); const auto *saved = find(ui.at("screens"), screen.at("id"));
            return r.value("screenId", "") == screen.at("id") && saved && *saved == screen &&
                ui.value("version",1)==pendingRequest.value("uiVersion",originalUIVersion);
        }
        if (type == "gameUIDialogueCreate") {
            const auto id = r.value("screenId", "");
            return !id.empty() && find(ui.at("screens"), id);
        }
        if (type == "gameUIScreenDelete") return r.value("screenId", "") == pendingRequest.at("screenId") && !find(ui.at("screens"), pendingRequest.at("screenId"));
        if (type == "gameUIReferenceSet" || type == "gameUIInitialize") return ui.at("referenceSize") == pendingRequest.at("referenceSize");
        if(type=="gameUIQuestDataSet")return sortedQuestData(questData(m))==sortedQuestData(pendingRequest.at("questData"));
        const auto imageID = r.value("imageId", "");
        if (imageID.empty() || (pendingRequest.contains("imageId") && imageID != pendingRequest.at("imageId"))) return false;
        const auto *image = find(ui.at("images"), imageID);
        if (type == "gameUIImageDelete") return !image;
        if (type == "gameUIImageImport" || type == "gameUIImageRename") return image && image->at("name") == pendingRequest.at("name");
        return type == "gameUIImageReplace" && image;
    }
    // Returns true only for this draft's confirmed successful transaction.
    bool receive(const Json &m) {
        const auto type = m.value("type", "");
        if (type == "connectionError" || type == "closed") {
            disconnected = stale = true; pendingRequest = nullptr; error = "연결이 끊겼습니다. 입력한 초안은 보존했습니다."; return false;
        }
        if (type == "notice" && pending() && !m.value("pending", false) && m.value("uiRequestId", "") == pendingRequest.value("uiRequestId", "")) {
            pendingRequest = nullptr; error = m.value("message", "저장하지 못했습니다. 초안은 보존했습니다."); return false;
        }
        if (type != "state") return false;
        if (receiptMatches(m)) {
            const auto kind = pendingRequest.at("type").get<std::string>();
            const auto id = value.is_object() ? value.value("id", "") : "";
            if (kind == "gameUIScreenSet" || kind == "gameUIDialogueCreate" || kind == "gameUIScreenDelete" || kind == "gameUIReferenceSet" || kind == "gameUIInitialize") {
                const auto selection = selectedNode;
                const auto target = kind == "gameUIDialogueCreate" ? m.value("gameUIReceipt", Json::object()).value("screenId", "") : id;
                load(m, target);
                if (kind == "gameUIScreenSet" && value.is_object() && find(value.at("nodes"), selection)) selectedNode = selection;
            }
            else { state = m; baseRevision = m.value("projectRevision", ""); pendingRequest = nullptr; stale = false; error.clear(); }
            return true;
        }
        if(pending()&&pendingRequest.value("type","")=="gameUIScreenSet"){
            const auto receipt=m.value("gameUIReceipt",Json::object());
            if(receipt.value("requestId","")==pendingRequest.value("uiRequestId","")&&receipt.value("type","")=="gameUIScreenSet"&&receipt.value("projectRevision","")==m.value("projectRevision","")){
                pendingRequest=nullptr;stale=true;error="저장 응답의 화면 또는 UI 형식이 요청과 다릅니다. 초안은 보존했습니다. 최신 상태를 확인하세요.";return false;
            }
        }
        if(pending()&&pendingRequest.value("type","")=="gameUIDialogueCreate"){
            const auto r=m.value("gameUIReceipt",Json::object());
            if(r.value("requestId","")==pendingRequest.value("uiRequestId","")&&r.value("type","")=="gameUIDialogueCreate"&&r.value("projectRevision","")==m.value("projectRevision","")){
                pendingRequest=nullptr;stale=true;error="대화 화면 작성 응답에 저장된 화면이 없습니다. 최신 저장 상태를 확인하세요.";return false;
            }
        }
        if(pending()&&pendingRequest.value("type","")=="gameUIQuestDataSet"){
            const auto r=m.value("gameUIReceipt",Json::object());
            if(r.value("requestId","")==pendingRequest.value("uiRequestId","")&&r.value("type","")=="gameUIQuestDataSet"&&r.value("projectRevision","")==m.value("projectRevision","")){
                pendingRequest=nullptr;stale=true;error="퀘스트·보상 저장 응답이 요청 데이터와 다릅니다. 최신 프로젝트 상태를 확인하세요.";return false;
            }
        }
        if (m.value("projectRevision", "") != baseRevision) {
            // Even a clean selected screen is retained until an explicit reload.
            stale = true; error = "다른 작업이 프로젝트를 변경했습니다. 초안은 보존했습니다. 최신 상태 불러오기로 확인하세요.";
        }
        state["playing"] = m.value("playing", false);
        return false;
    }
};
} // namespace gameui::model
