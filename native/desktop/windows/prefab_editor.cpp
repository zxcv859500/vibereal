#include "prefab_editor.hpp"
#include "behavior_forms.hpp"
#include <set>

namespace prefabui {
namespace {
using namespace behaviorui::forms;
using behaviorui::values::Context;
Json latest = Json::object();
bool connectionLost = false;
const Json &array(const Json &s, const char *key) {
    static const Json empty = Json::array();
    return s.contains(key) ? s.at(key) : empty;
}
Json emptyLogic() {
    return {{"version", 6},
            {"variables", Json::array()},
            {"rules", Json::array()},
            {"signals", Json::array()},
            {"functions", Json::array()}};
}
Json emptyBindings() {
    return {{"actors", Json::object()},
            {"variables", Json::object()},
            {"signals", Json::object()},
            {"portals", Json::object()}};
}
std::string levelID(const Json &s) { return s.value("editLevelId", s.value("activeLevelId", "")); }
Environment environment(HINSTANCE app, HFONT font, int dpi, const Json &state, Send send) {
    return {app,
            font,
            dpi,
            state,
            state.value("componentCatalog", Json::object()),
            state.at("scene").at("objects"),
            std::move(send)};
}
Json numeric(const char *key, const char *label, double low, double high) {
    auto f = spec(key, label, "number");
    f["min"] = low;
    f["max"] = high;
    return f;
}
Json nameField() {
    auto f = spec("name", "이름", "string");
    f["maxLength"] = 80;
    return f;
}
std::wstring instanceLabel(const Json &s, const Json &i) {
    for (const auto &u : s.value("prefabUsage", Json::array()))
        if (u.at("instanceId") == i.at("id"))
            return wide(u.value("levelName", "")) + L" / " + wide(u.value("rootName", i.at("id").get<std::string>()));
    return wide(i.at("levelId")) + L" / " + wide(i.at("id"));
}
bool prefabDerivesFrom(const Json &s, std::string prefabId, const std::string &ancestorId) {
    std::set<std::string> seen;
    while (!prefabId.empty() && seen.insert(prefabId).second) {
        if (prefabId == ancestorId)
            return true;
        auto definition = find(array(s, "prefabs"), prefabId);
        if (!definition)
            return false;
        prefabId = definition->value("variantOf", "");
    }
    return false;
}
std::wstring usageText(const Json &s, const std::string &id) {
    std::wstring out;
    for (const auto &u : s.value("prefabUsage", Json::array()))
        if (prefabDerivesFrom(s, u.at("prefabId").get<std::string>(), id))
            out += wide(u.value("levelName", "")) + L" / " + wide(u.value("rootName", "")) + L" · 재정의 " +
                   std::to_wstring(u.value("overrideCount", 0)) + L"개\r\n";
    for (const auto &u : s.value("prefabSpawnUsage", Json::array())) if(prefabDerivesFrom(s, u.at("prefabId").get<std::string>(), id)) {
        const auto scope=u.value("scope","");std::wstring owner=L"프로젝트 공용";
        if(scope=="level"){auto level=find(array(s,"levels"),u.value("levelId",""));owner=L"레벨 · "+wide(level?level->value("name",u.value("levelId","")):u.value("levelId",""));}
        else if(scope=="prefab"){auto prefab=find(array(s,"prefabs"),u.value("ownerPrefabId",""));owner=L"원본 · "+wide(prefab?prefab->value("name",u.value("ownerPrefabId","")):u.value("ownerPrefabId",""));}
        std::wstring path;const auto raw=u.value("path","");
        for(size_t i=0;i<raw.size();++i){if(raw.compare(i,5,".then")==0){path+=L" → 참";i+=4;}else if(raw.compare(i,5,".else")==0){path+=L" → 거짓";i+=4;}else if(raw[i]=='['){size_t end=raw.find(']',i);if(end!=std::string::npos){path+=L" → 행동 "+std::to_wstring(std::stoul(raw.substr(i+1,end-i-1))+1);i=end;}}}
        out+=L"[플레이 중 생성] "+owner+L" / "+(u.value("ownerKind","")=="rule"?L"규칙 · ":L"함수 · ")+wide(u.value("ownerName",u.value("ownerId","")))+path+L"\r\n";
    }
    return out.empty() ? L"아직 배치하거나 생성 행동에 연결하지 않은 원본" : out;
}
bool hasSpawnUsage(const Json &s,const std::string &id){for(const auto &u:s.value("prefabSpawnUsage",Json::array()))if(prefabDerivesFrom(s,u.at("prefabId").get<std::string>(),id) && !(u.value("scope","")=="prefab" && u.value("ownerPrefabId","")==id))return true;return false;}
std::wstring valueLabel(const Json &v) {
    if (v.is_null())
        return L"없음";
    if (v.is_array())
        return L"목록 " + std::to_wstring(v.size()) + L"개";
    if (v.is_object())
        return L"설정 " + std::to_wstring(v.size()) + L"개";
    return display(v);
}
std::wstring overrideValue(const Json &definition, const Json &entry) {
    auto kind = entry.value("kind", "");
    const Json *member = nullptr;
    if (kind == "object")
        member = find(definition.at("objects"), entry.at("sourceId"));
    else {
        const auto logic = definition.value("logic", emptyLogic());
        const auto &items = array(logic, (kind + "s").c_str());
        for (const auto &item : items) {
            auto key = kind == "variable" ? variableRef(item) : item.value(kind == "signal" ? "name" : "id", "");
            if (key == entry.at("sourceId")) {
                Json original = item;
                for (const auto &part : entry.at("path")) {
                    if (!original.is_object() || !original.contains(part.get<std::string>())) {
                        original = nullptr;
                        break;
                    }
                    original = original.at(part.get<std::string>());
                }
                return valueLabel(original) + L" → " +
                       (entry.value("remove", false) ? L"제거" : valueLabel(entry.at("value")));
            }
        }
    }
    Json original = member ? *member : Json();
    for (const auto &part : entry.at("path")) {
        if (!original.is_object() || !original.contains(part.get<std::string>())) {
            original = nullptr;
            break;
        }
        original = original.at(part.get<std::string>());
    }
    return valueLabel(original) + L" → " + (entry.value("remove", false) ? L"제거" : valueLabel(entry.at("value")));
}
class Transaction;
std::vector<Transaction *> transactions;
class Transaction : public Modal {
  public:
    bool pending = false, stale = false;
    std::function<bool(const Json &)> matches;
    std::string requestID, requestType;
    Transaction(Environment &e) : Modal(e) { transactions.push_back(this); }
    ~Transaction() {
        transactions.erase(std::remove(transactions.begin(), transactions.end(), this), transactions.end());
    }
    void close() override {
        if (!pending)
            Modal::close();
    }
    void controls(bool enabled) {
        EnumChildWindows(
            window,
            [](HWND w, LPARAM enabled) -> BOOL {
                EnableWindow(w, enabled);
                return TRUE;
            },
            enabled);
    }
    void submit(Json request, std::function<bool(const Json &)> check) {
        if (connectionLost)
            throw std::runtime_error("호스트 연결이 끊겼습니다. 초안을 보존했으며 저장할 수 없습니다.");
        if (stale)
            throw std::runtime_error("프로젝트가 변경되어 이 초안을 바로 저장할 수 없습니다. 초안은 보존했습니다. 취소 "
                                     "후 최신 원본을 다시 여세요.");
        if (env.state.value("playing", false))
            throw std::runtime_error("플레이를 중지한 뒤 편집하세요.");
        auto revision = env.state.value("projectRevision", "");
        if (revision.empty())
            throw std::runtime_error("프로젝트 변경 토큰이 없습니다. 다시 여세요.");
        static unsigned long long requestSequence = 0;
        requestID = "win-" + std::to_string(GetCurrentProcessId()) + "-" + std::to_string(GetTickCount64()) + "-" +
                    std::to_string(++requestSequence);
        requestType = request.at("type");
        request["prefabRequestId"] = requestID;
        request["baseProjectRevision"] = revision;
        request["levelId"] = levelID(env.state);
        auto wire = request;
        wire["ipc"] = {{"session", std::string(26, 'S')}, {"seq", 9007199254740991ULL}};
        if (wire.dump().size() > 3145728)
            throw std::runtime_error("요청이 UTF-8 3 MiB 한도를 넘습니다. 초안을 줄이세요.");
        matches = std::move(check);
        pending = true;
        controls(false);
        error(L"모든 사용 레벨을 검증하고 저장하는 중…");
        env.send(std::move(request));
    }
    void received(const Json &m) {
        auto type = m.value("type", "");
        if (type == "connectionError") {
            pending = false;
            stale = true;
            controls(true);
            EnableWindow(GetDlgItem(window, 1), FALSE);
            error(L"연결이 끊겼습니다. 초안을 보존했습니다.");
            return;
        }
        if (type == "notice" && pending && !m.value("pending", false) && m.value("prefabRequestId", "") == requestID) {
            pending = false;
            controls(true);
            error(wide(m.value("message", "저장하지 못했습니다. 초안을 보존했습니다.")));
            return;
        }
        if (type != "state")
            return;
        auto receipt = m.value("prefabReceipt", Json::object());
        if (pending && receipt.value("requestId", "") == requestID && receipt.value("type", "") == requestType &&
            receipt.value("projectRevision", "") == m.value("projectRevision", "") &&
            levelID(m) == levelID(env.state) && matches && matches(m)) {
            pending = false;
            accepted = true;
            close();
            return;
        }
        if (levelID(m) != levelID(env.state) ||
            m.value("projectRevision", "") != env.state.value("projectRevision", "")) {
            stale = true;
            pending = false;
            controls(true);
            EnableWindow(GetDlgItem(window, 1), FALSE);
            error(L"다른 작업이 프로젝트를 변경했습니다. 입력한 초안은 보존했습니다.");
        } else if (m.value("playing", false)) {
            env.state["playing"] = true;
            error(L"플레이를 중지한 뒤 저장하세요. 초안을 보존했습니다.");
        } else
            env.state["playing"] = false;
    }
};
// The opt-in list is intentionally empty at first. Nothing is silently upgraded.
class Legacy : public Modal {
    HWND items;
    std::vector<std::string> ids;

  public:
    Json result = Json::array();
    Legacy(Environment &e, HWND parent, const Json &levels) : Modal(e) {
        create(parent, L"구형 레벨 동작 전환", 690, 450);
        label(L"행동 1·2를 6으로 전환하면 포탈·승리·실패가 현재 흐름과 남은 이벤트를 끝냅니다.\r\n전환에 동의하는 "
              L"레벨만 선택하세요. 선택하지 않은 필요한 레벨은 저장 시 안내합니다.",
              16, 16, 650, 70);
        items = control(L"LISTBOX", L"", WS_BORDER | WS_VSCROLL | WS_TABSTOP | LBS_EXTENDEDSEL | LBS_NOINTEGRALHEIGHT,
                        20, 16, 96, 650, 230);
        for (const auto &l : levels) {
            ids.push_back(l.at("id"));
            auto title = wide(l.value("name", l.at("id").get<std::string>()));
            SendMessageW(items, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(title.c_str()));
        }
        button(L"취소", 2, 460, 355);
        button(L"선택 적용", 1, 565, 355, 100);
    }
    void command(int id, int) override {
        if (id == 2) {
            close();
            return;
        }
        if (id != 1)
            return;
        for (size_t i = 0; i < ids.size(); ++i)
            if (SendMessageW(items, LB_GETSEL, i, 0) > 0)
                result.push_back(ids[i]);
        accepted = true;
        close();
    }
};
Json affectedLevels(const Json &s, const std::string &prefab = "") {
    std::set<std::string> used;
    if (prefab.empty()) {
        auto version = s.at("scene").value("logic", Json::object()).value("version", 0);
        if (version > 0 && version < 3)
            used.insert(levelID(s));
    } else
        for (const auto &u : s.value("prefabUsage", Json::array()))
            if (prefabDerivesFrom(s, u.at("prefabId").get<std::string>(), prefab) && u.value("legacyLogic", false))
                used.insert(u.at("levelId"));
    Json result = Json::array();
    for (const auto &l : s.value("levels", Json::array()))
        if (used.count(l.at("id")))
            result.push_back(l);
    return result;
}
void chooseLegacy(Environment &e, HWND owner, const std::string &prefab, Json &chosen) {
    Legacy dialog(e, owner, affectedLevels(e.state, prefab));
    if (dialog.run())
        chosen = dialog.result;
}
void addLegacy(Json &request, const Json &chosen) {
    if (!chosen.empty())
        request["upgradeLegacyLevels"] = chosen;
}

class Bindings : public Modal {
    Json inputs, options;
    std::string level;
    HWND listBox, description;
    std::vector<std::pair<std::string, std::string>> rows;
    void refresh(int selected = 0) {
        rows.clear();
        SendMessageW(listBox, LB_RESETCONTENT, 0, 0);
        for (const auto *kind : {"actors", "variables", "signals", "portals"})
            for (const auto &i : inputs.at(kind)) {
                rows.emplace_back(kind, i.at("id"));
                auto connected = result.at(kind).contains(i.at("id"));
                auto label = wide(i.at("name")) + L" · " + wide(kind) + (connected ? L" · 연결됨" : L" · 선택 필요");
                SendMessageW(listBox, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(label.c_str()));
            }
        if (!rows.empty())
            SendMessageW(listBox, LB_SETCURSEL, std::clamp(selected, 0, int(rows.size()) - 1), 0);
        describe();
    }
    void describe() {
        int index = int(SendMessageW(listBox, LB_GETCURSEL, 0, 0));
        std::wstring s = L"필수 입력은 자동으로 연결하지 않습니다. 각 항목에서 이 레벨의 대상을 직접 선택하세요.";
        if (index >= 0 && size_t(index) < rows.size()) {
            auto [kind, id] = rows[index];
            auto input = find(inputs.at(kind), id);
            s = L"입력: " + wide(input->at("name")) + L"\r\n";
            if (input->contains("type"))
                s += L"종류: " + display(input->at("type")) + L"\r\n";
            if (input->contains("requires"))
                s += L"필요한 기능: " + display(input->at("requires")) + L"\r\n";
            if (result.at(kind).contains(id))
                s += L"연결: " + display(result.at(kind).at(id));
            else
                s += L"아직 연결하지 않았습니다.";
        }
        SetWindowTextW(description, s.c_str());
    }

  public:
    Json result;
    Bindings(Environment &e, HWND parent, Json declarations, const std::string &levelID, Json bindings,
             const std::wstring &title = L"프리팹 입력 연결")
        : Modal(e), inputs(std::move(declarations)), level(levelID), result(std::move(bindings)) {
        options = e.state.value("prefabBindingOptions", Json::object()).value(level, Json::object());
        for (const auto *kind : {"actors", "variables", "signals", "portals"}) {
            if (!result.contains(kind))
                result[kind] = Json::object();
            for (auto it = result[kind].begin(); it != result[kind].end();)
                if (!find(inputs.at(kind), it.key()))
                    it = result[kind].erase(it);
                else
                    ++it;
        }
        create(parent, title.c_str(), 740, 490);
        listBox = list(20, 16, 16, 310, 300);
        description = control(L"EDIT", L"", WS_BORDER | ES_MULTILINE | ES_READONLY | WS_VSCROLL, 21, 340, 16, 365, 300);
        button(L"연결 선택…", 30, 16, 330, 140);
        feedback = label(L"선택한 레벨의 타입·기능에 맞는 후보만 보여줍니다. 초안 적용 전에는 저장하지 않습니다.", 16,
                         371, 690, 42);
        button(L"취소", 2, 500, 415);
        button(L"초안 적용", 1, 605, 415, 100);
        refresh();
    }
    void command(int id, int note) override {
        if (id == 2) {
            close();
            return;
        }
        if (id == 20 && note != LBN_DBLCLK) {
            describe();
            return;
        }
        if (id == 1) {
            for (const auto *kind : {"actors", "variables", "signals", "portals"})
                for (const auto &input : inputs.at(kind))
                    if (!result.at(kind).contains(input.at("id")))
                        throw std::runtime_error("필수 입력을 모두 연결하세요: " + input.at("name").get<std::string>());
            accepted = true;
            close();
            return;
        }
        if (id != 30 && !(id == 20 && note == LBN_DBLCLK))
            return;
        int index = int(SendMessageW(listBox, LB_GETCURSEL, 0, 0));
        if (index < 0)
            return;
        auto [kind, key] = rows.at(index);
        const auto &input = *find(inputs.at(kind), key);
        auto f = spec("value", "연결할 대상", "enum");
        f["options"] = Json::array();
        if (kind == "portals") {
            for (const auto &l : env.state.at("levels"))
                if (l.at("id") != level)
                    f["options"].push_back(option(l.at("id"), l.at("name")));
            auto old = result[kind].value(key, Json::object());
            Properties target(env, window, L"포탈 레벨 연결", Json::array({f}),
                              Json{{"value", old.value("levelId", "")}},
                              L"현재 인스턴스 레벨과 다른 목적지 레벨을 직접 선택하세요.", L"다음");
            if (!target.run())
                return;
            Json portal = {{"levelId", target.result.at("value")}};
            auto gate = spec("gate", "도착 지점", "enum");
            gate["options"] = Json::array({option("", "플레이어 시작점")});
            auto targetLevel = find(env.state.at("levels"), portal.at("levelId"));
            if (targetLevel)
                for (const auto &g : targetLevel->value("gates", Json::array()))
                    gate["options"].push_back(option(g.at("id"), g.value("name", g.at("id").get<std::string>())));
            Properties arrival(
                env, window, L"포탈 도착 지점", Json::array({gate}),
                Json{{"gate", old.value("levelId", "") == portal.at("levelId") ? old.value("actorId", "") : ""}});
            if (!arrival.run())
                return;
            if (arrival.result.at("gate") != "")
                portal["actorId"] = arrival.result.at("gate");
            result[kind][key] = portal;
        } else {
            for (const auto &candidate : options.value(kind, Json::array())) {
                bool allowed = true;
                if (kind == "actors")
                    for (const auto &required : input.value("requires", Json::array())) {
                        const auto caps = candidate.value("capabilities", Json::array());
                        if (std::find(caps.begin(), caps.end(), required) == caps.end())
                            allowed = false;
                    }
                if (kind == "variables" || kind == "signals")
                    allowed = candidate.value("type", "") == input.value("type", "");
                if (kind == "variables") {
                    auto candidateStates = candidate.value("options", Json::array());
                    if (candidateStates.is_null())
                        candidateStates = Json::array();
                    allowed = allowed && candidateStates == input.value("options", Json::array());
                }
                if (!allowed)
                    continue;
                auto value = candidate.at(kind == "actors"      ? "id"
                                          : kind == "variables" ? "key"
                                                                : "name")
                                 .get<std::string>();
                f["options"].push_back(option(value, candidate.value("name", value) + " · " + value));
            }
            Properties target(env, window, L"외부 입력 연결", Json::array({f}),
                              Json{{"value", result[kind].value(key, Json(""))}},
                              L"후보가 없으면 레벨에 필요한 액터·변수·신호를 먼저 만드세요.");
            if (!target.run())
                return;
            result[kind][key] = target.result.at("value");
        }
        refresh(index);
    }
};
bool editBindings(Environment &e, HWND owner, const Json &inputs, const std::string &level, Json &bindings,
                  const std::wstring &title = L"프리팹 입력 연결") {
    Bindings editor(e, owner, inputs, level, bindings, title);
    if (!editor.run())
        return false;
    bindings = editor.result;
    return true;
}

void editInput(Environment &env, HWND owner, Json &inputs, const std::string &kind, int index) {
    const bool add = index < 0;
    if (add && inputs.at(kind).size() >= 32)
        throw std::runtime_error("입력은 종류별 32개까지입니다.");
    Json all = Json::array();
    for (auto it = inputs.begin(); it != inputs.end(); ++it)
        for (const auto &i : it.value())
            all.push_back(i);
    Json v = add ? Json{{"id", freshID(all, "input")}, {"name", "새 입력"}} : inputs.at(kind).at(index);
    Json fields = Json::array({nameField()});
    if (kind == "variables" || kind == "signals") {
        auto type = spec("type", "값 종류", "enum");
        type["options"] = env.catalog.at(kind == "signals" ? "signalTypes" : "variableTypes");
        if (kind == "signals")
            type["options"].push_back(option("none", "데이터 없는 신호"));
        fields.push_back(type);
        if (!v.contains("type"))
            v["type"] = "number";
    }
    if (kind == "variables") {
        auto options = spec("states", "문자열 상태\n한 줄에 하나 · 선택", "string");
        options["optional"] = true;
        options["multiline"] = true;
        options["maxLength"] = 5500;
        fields.push_back(options);
        v["states"] = "";
        for (const auto &state : v.value("options", Json::array()))
            v["states"] = v["states"].get<std::string>() + state.get<std::string>() + "\r\n";
    }
    if (kind == "actors")
        for (const auto *cap : {"body", "render", "collider", "trigger", "controller", "tween"}) {
            fields.push_back(spec(cap, cap, "boolean"));
            auto req = v.value("requires", Json::array());
            v[cap] = std::find(req.begin(), req.end(), cap) != req.end();
        }
    Properties metadata(
        env, owner, L"프리팹 입력 정의", fields, v,
        L"입력 ID는 유지합니다. 원본 행동에서 ‘입력’ 후보를 선택하고, 각 사용처에서 실제 대상을 연결합니다.");
    if (!metadata.run())
        return;
    Json next = {{"id", v.at("id")}, {"name", metadata.result.at("name")}};
    if (kind == "variables" || kind == "signals")
        next["type"] = metadata.result.at("type");
    if (kind == "actors") {
        Json requirementsList = Json::array();
        for (const auto *cap : {"body", "render", "collider", "trigger", "controller", "tween"})
            if (metadata.result.at(cap) == true)
                requirementsList.push_back(cap);
        if (!requirementsList.empty())
            next["requires"] = requirementsList;
    }
    if (kind == "variables" && !metadata.result.value("states", "").empty()) {
        if (next.at("type") != "string")
            throw std::runtime_error("문자열 상태 목록은 문자열 입력에서만 사용합니다.");
        Json options = Json::array();
        std::set<std::string> seen;
        std::istringstream lines(metadata.result.at("states").get<std::string>());
        std::string line;
        while (std::getline(lines, line)) {
            if (!line.empty() && line.back() == '\r')
                line.pop_back();
            if (line.empty() || wide(line).size() > 160 || !seen.insert(line).second)
                throw std::runtime_error("상태 이름은 빈 줄·중복 없이 160자까지입니다.");
            options.push_back(line);
        }
        if (options.empty() || options.size() > 32)
            throw std::runtime_error("상태는 1~32개까지입니다.");
        next["options"] = options;
    }
    if (add)
        inputs[kind].push_back(next);
    else
        inputs[kind][index] = next;
}
class Inputs : public Modal {
    HWND kinds, listBox;
    std::string kind = "actors";
    void refresh() {
        SendMessageW(listBox, LB_RESETCONTENT, 0, 0);
        for (const auto &i : result.at(kind)) {
            auto label = wide(i.at("name")) + L" · " + wide(i.at("id"));
            if (i.contains("type"))
                label += L" · " + display(i.at("type"));
            SendMessageW(listBox, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(label.c_str()));
        }
        if (!result.at(kind).empty())
            SendMessageW(listBox, LB_SETCURSEL, 0, 0);
    }

  public:
    Json result;
    Inputs(Environment &e, HWND parent, Json value) : Modal(e), result(std::move(value)) {
        create(parent, L"프리팹 외부 입력", 680, 500);
        kinds = control(L"COMBOBOX", L"", CBS_DROPDOWNLIST | WS_VSCROLL | WS_TABSTOP, 10, 16, 16, 630, 200);
        for (auto title : {L"액터 · 필요한 기능", L"변수 · 타입과 상태", L"신호 · 타입 또는 데이터 없음",
                           L"포탈 · 목적지 레벨과 관문"})
            SendMessageW(kinds, CB_ADDSTRING, 0, reinterpret_cast<LPARAM>(title));
        SendMessageW(kinds, CB_SETCURSEL, 0, 0);
        listBox = list(20, 16, 58, 630, 260);
        button(L"추가…", 30, 16, 330);
        button(L"편집…", 31, 116, 330);
        button(L"삭제", 32, 216, 330);
        feedback =
            label(L"게임 변수는 원본에 복제하지 않고 입력으로 연결합니다. 변경 후 각 사용처의 입력 연결도 확인하세요.",
                  16, 375, 630, 45);
        button(L"취소", 2, 440, 425);
        button(L"초안 적용", 1, 545, 425, 100);
        refresh();
    }
    void command(int id, int note) override {
        if (id == 2) {
            close();
            return;
        }
        if (id == 1) {
            accepted = true;
            close();
            return;
        }
        if (id == 10 && note == CBN_SELCHANGE) {
            static const char *k[] = {"actors", "variables", "signals", "portals"};
            int n = int(SendMessageW(kinds, CB_GETCURSEL, 0, 0));
            if (n >= 0) {
                kind = k[n];
                refresh();
            }
            return;
        }
        int n = int(SendMessageW(listBox, LB_GETCURSEL, 0, 0));
        if (id == 30 || id == 31 || (id == 20 && note == LBN_DBLCLK)) {
            if (id != 30 && n < 0)
                return;
            editInput(env, window, result, kind, id == 30 ? -1 : n);
            refresh();
        } else if (id == 32 && n >= 0) {
            result[kind].erase(n);
            refresh();
        }
    }
};

void editObject(Environment &env, HWND parent, Json &definition, int index, bool add) {
    auto &objects = definition["objects"];
    if (add && objects.size() >= 64)
        throw std::runtime_error("원본 계층은 액터 64개까지입니다.");
    std::string addedType = "entity";
    if (add) {
        auto kind = spec("type", "새 자식 종류", "enum");
        kind["options"] =
            Json::array({option("entity", "일반 엔티티"), option("gate", "관문"), option("platform", "발판"),
                         option("tree", "나무"), option("rock", "바위"), option("lamp", "조명")});
        Properties chooser(env, parent, L"프리팹 자식 추가", Json::array({kind}), Json{{"type", "entity"}});
        if (!chooser.run())
            return;
        addedType = chooser.result.at("type");
    }
    Json o = add ? Json{{"id", freshID(objects, "actor")},
                        {"type", addedType},
                        {"name", "새 자식"},
                        {"x", 0},
                        {"y", 0},
                        {"z", 0},
                        {"scale", 1},
                        {"color", "#7ba9db"},
                        {"parentId", definition.at("rootId")},
                        {"components", Json{{"render", Json{{"shape", "box"}}}}}}
                 : objects.at(index);
    if (add && addedType != "entity")
        o.erase("components");
    bool root = o.at("id") == definition.at("rootId");
    auto colorField = spec("color", "색상 #RRGGBB · 선택", "string");
    colorField["optional"] = true;
    Json fields = Json::array({nameField(), colorField});
    Json editorValues = o;
    if (o.at("type") == "entity" || o.at("type") == "rock") {
        auto model = spec("modelChoice", "프로젝트 공용 모델", "enum");
        model["options"] = Json::array({option("keep", "현재 외형 유지"), option("default", "기본 외형")});
        for (const auto &asset : env.state.at("scene").value("assets", Json::array()))
            model["options"].push_back(option(asset.at("id"), asset.at("name")));
        fields.push_back(model);
        editorValues["modelChoice"] = "keep";
    }
    if (o.at("type") == "gate") {
        auto portal = spec("portalInput", "포탈 입력", "enum");
        portal["options"] = Json::array({option("", "포탈 연결 없음")});
        for (const auto &input : definition.at("inputs").at("portals"))
            portal["options"].push_back(option("binding:" + input.at("id").get<std::string>(), input.at("name")));
        fields.push_back(portal);
        editorValues["portalInput"] = o.value("portal", Json::object()).value("levelId", "");
    }
    Properties metadata(env, parent, L"프리팹 액터 속성", fields, editorValues,
                        L"ID와 액터 종류는 유지됩니다. 루트의 실제 위치와 회전은 각 인스턴스의 배치가 소유합니다.");
    metadata.verify = [](const Json &v) {
        auto c = v.value("color", "");
        return c.empty() || (c.size() == 7 && c[0] == '#' &&
                             std::all_of(c.begin() + 1, c.end(), [](unsigned char c) { return std::isxdigit(c); }))
                   ? std::string()
                   : "색상은 #RRGGBB 형식으로 지정하세요.";
    };
    if (!metadata.run())
        return;
    o["name"] = metadata.result.at("name");
    auto color = metadata.result.value("color", "");
    if (color.empty())
        o.erase("color");
    else if (color.size() != 7 || color[0] != '#' ||
             !std::all_of(color.begin() + 1, color.end(), [](unsigned char c) { return std::isxdigit(c); }))
        throw std::runtime_error("색상은 #RRGGBB 형식으로 지정하세요.");
    else
        o["color"] = color;
    auto model = metadata.result.value("modelChoice", "keep");
    if (model != "keep") {
        o.erase("model");
        o.erase("assetId");
        if (model != "default")
            o["assetId"] = model;
        if (o.value("components", Json::object()).contains("render"))
            o["components"]["render"]["shape"] = model == "default" ? "box" : "model";
    }
    if (metadata.result.contains("portalInput")) {
        auto portal = metadata.result.at("portalInput");
        if (portal == "")
            o.erase("portal");
        else
            o["portal"] = {{"levelId", portal}};
    }
    if (!root) {
        auto parentField = spec("parentId", "부모 액터", "enum");
        parentField["options"] = Json::array();
        for (const auto &candidate : objects)
            if (candidate.at("id") != o.at("id"))
                parentField["options"].push_back(option(candidate.at("id"), candidate.at("name")));
        auto rotation = spec("rotation", "회전 XYZ (도)", "vector", Json::array({0, 0, 0}));
        rotation["min"] = -360;
        rotation["max"] = 360;
        auto scale3 = spec("scale3", "축별 크기 XYZ", "vector", Json::array({1, 1, 1}));
        scale3["min"] = 0.05;
        scale3["max"] = 8;
        Properties transform(
            env, parent, L"프리팹 계층과 변환",
            Json::array({parentField, numeric("x", "로컬 X", -64, 64), numeric("y", "로컬 Y", -64, 64),
                         numeric("z", "로컬 Z", -64, 64), numeric("scale", "균일 크기", 0.1, 8), rotation, scale3}),
            o, L"부모와 자손 사이에 순환이 생기면 저장을 거부합니다.");
        if (!transform.run())
            return;
        for (auto it = transform.result.begin(); it != transform.result.end(); ++it)
            o[it.key()] = it.value();
    }
    if (add)
        objects.push_back(o);
    else
        objects[index] = o;
}
void editBody(Environment &env, HWND parent, Json &object) {
    auto type = object.value("type", "");
    if (type != "tree" && type != "rock" && type != "lamp" && type != "platform")
        throw std::runtime_error("일반 엔티티는 컴포넌트를, 나무·바위·조명·발판은 강체를 편집할 수 있습니다.");
    auto kind = spec("kind", "강체 동작", "enum");
    kind["options"] = Json::array({option("none", "물리 없음"), option("static", "정적"), option("dynamic", "동적")});
    auto shape = spec("shape", "충돌 모양", "enum");
    shape["options"] = Json::array({option("box", "상자"), option("sphere", "구"), option("capsule", "캡슐")});
    auto before =
        object.value("body", Json{{"kind", "none"}, {"shape", "box"}, {"mass", 1}, {"friction", 0.5}, {"bounce", 0.2}});
    Properties form(env, parent, L"프리팹 원본 강체",
                    Json::array({kind, shape, numeric("mass", "질량", 0.1, 100), numeric("friction", "마찰", 0, 1),
                                 numeric("bounce", "반발", 0, 1)}),
                    before, L"사용처의 강체도 원본을 따르며 개별 재정의는 유지합니다.");
    if (!form.run())
        return;
    if (form.result.at("kind") == "none")
        object.erase("body");
    else
        object["body"] = form.result;
}
class Definition : public Transaction {
    HWND items, summary;
    Json bindings = Json::array(), legacy = Json::array();
    void refresh(int index = 0) {
        SendMessageW(items, LB_RESETCONTENT, 0, 0);
        for (const auto &o : draft.at("objects")) {
            auto title = (o.at("id") == draft.at("rootId") ? L"[루트] " : L"   ") + wide(o.at("name"));
            if (o.contains("parentId"))
                title += L" → " + wide(o.at("parentId"));
            SendMessageW(items, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(title.c_str()));
        }
        SendMessageW(items, LB_SETCURSEL, std::clamp(index, 0, int(draft.at("objects").size()) - 1), 0);
        std::wstring info = L"원본: " + wide(draft.at("name")) + L"\r\n액터 " +
                            std::to_wstring(draft.at("objects").size()) + L" / 64개\r\n규칙 " +
                            std::to_wstring(draft.value("logic", emptyLogic()).at("rules").size()) +
                            L"개\r\n\r\n사용처\r\n" + usageText(env.state, draft.at("id"));
        SetWindowTextW(summary, info.c_str());
    }
    Json draftState() {
        auto s = env.state;
        s["scene"]["objects"] = draft.at("objects");
        s["scene"]["logic"] = draft.value("logic", emptyLogic());
        s["prefabInputs"] = draft.at("inputs");
        s["prefabRootId"] = draft.at("rootId");
        bool found=false;for(auto &p:s["prefabs"])if(p.at("id")==draft.at("id")){p=draft;found=true;}if(!found)s["prefabs"].push_back(draft);
        return s;
    }
    void usageBindings() {
        Json options = Json::array();
        for (const auto &i : env.state.value("prefabInstances", Json::array()))
            if (prefabDerivesFrom(env.state, i.at("prefabId").get<std::string>(), draft.at("id").get<std::string>()))
                options.push_back(option(i.at("id"), narrow(instanceLabel(env.state, i))));
        if (options.empty()) {
            error(L"아직 배치하지 않은 원본입니다. 배치할 때 필수 입력을 연결하세요.");
            return;
        }
        auto f = spec("instance", "사용 인스턴스", "enum");
        f["options"] = options;
        Properties chooser(env, window, L"원본 입력 · 사용처 선택", Json::array({f}), Json{{"instance", ""}},
                           L"원본 입력 추가·변경과 이 연결을 한 번에 저장합니다.", L"연결 편집");
        if (!chooser.run())
            return;
        auto id = chooser.result.at("instance").get<std::string>();
        auto instance = find(env.state.at("prefabInstances"), id);
        if (!instance)
            throw std::runtime_error("선택한 인스턴스를 찾을 수 없습니다. 최신 원본을 다시 여세요.");
        auto changed = find(bindings, id, "instanceId");
        auto value = changed ? changed->at("bindings") : instance->at("bindings");
        if (!editBindings(env, window, draft.at("inputs"), instance->at("levelId"), value,
                          instanceLabel(env.state, *instance)))
            return;
        for (auto &entry : bindings)
            if (entry.at("instanceId") == id) {
                entry["bindings"] = value;
                return;
            }
        bindings.push_back(Json{{"instanceId", id}, {"bindings", value}});
    }

  public:
    Json draft;
    Definition(Environment &e, HWND parent, Json value) : Transaction(e), draft(std::move(value)) {
        create(parent, L"프리팹 원본 편집", 860, 650, L"Vibereal.PrefabDefinition");
        label(L"계층·컴포넌트·행동·입력 초안을 편집합니다. 저장하면 모든 사용 레벨에 전파하며 한 번에 실행 취소합니다.",
              16, 16, 815, 44);
        items = list(20, 16, 65, 340, 290);
        summary = control(L"EDIT", L"", WS_BORDER | ES_READONLY | ES_MULTILINE | WS_VSCROLL, 21, 370, 65, 460, 290);
        button(L"이름…", 10, 16, 370);
        button(L"액터 추가…", 30, 116, 370, 110);
        button(L"속성·계층…", 31, 236, 370, 120);
        button(L"액터 삭제", 32, 366, 370, 110);
        button(L"컴포넌트/물리", 33, 486, 370, 120);
        button(L"행동…", 34, 616, 370, 100);
        button(L"외부 입력…", 35, 16, 415, 140);
        button(L"사용처 입력 연결…", 36, 166, 415, 185);
        button(L"구형 레벨 전환…", 37, 361, 415, 175);
        button(L"하위 연결 해제…", 38, 546, 415, 160);
        feedback =
            label(L"루트 배치는 각 인스턴스에 남습니다. 원본 멤버를 삭제할 때 남은 재정의·참조가 있으면 전체 저장을 "
                  L"거부하며 초안을 보존합니다.\r\n공용 함수는 게임 행동에서 편집하며 이 원본에서는 호출만 합니다.",
                  16, 465, 810, 84);
        button(L"취소", 2, 620, 565);
        button(L"원본 저장", 1, 725, 565, 105);
        refresh();
    }
    void command(int id, int note) override {
        if (pending)
            return;
        if (id == 2) {
            close();
            return;
        }
        int index = int(SendMessageW(items, LB_GETCURSEL, 0, 0));
        if (id == 10) {
            Properties name(env, window, L"프리팹 이름", Json::array({nameField()}), draft);
            if (name.run()) {
                draft["name"] = name.result.at("name");
                refresh(index);
            }
            return;
        }
        if (id == 30 || id == 31 || (id == 20 && note == LBN_DBLCLK)) {
            if (id != 30 && index < 0)
                return;
            editObject(env, window, draft, index, id == 30);
            refresh(id == 30 ? int(draft.at("objects").size()) - 1 : index);
            return;
        }
        if (id == 32 && index >= 0) {
            if (draft.at("objects")[index].at("id") == draft.at("rootId"))
                throw std::runtime_error("루트는 삭제할 수 없습니다. 사용처를 연결 해제한 후 원본 전체를 삭제하세요.");
            draft["objects"].erase(index);
            refresh(index);
            return;
        }
        if (id == 33 && index >= 0) {
            auto &o = draft["objects"][index];
            if (o.value("type", "") != "entity") {
                editBody(env, window, o);
                refresh(index);
                return;
            }
            auto s = draftState();
            if (behaviorui::componentsDraft(window, env.instance, env.font, env.dpi, s, o))
                refresh(index);
            return;
        }
        if (id == 34) {
            auto logic = draft.value("logic", emptyLogic());
            auto s = draftState();
            if (behaviorui::logicDraft(window, env.instance, env.font, env.dpi, s, logic)) {
                draft["logic"] = logic;
                refresh(index);
            }
            return;
        }
        if (id == 35) {
            Inputs editor(env, window, draft.at("inputs"));
            if (editor.run())
                draft["inputs"] = editor.result;
            return;
        }
        if (id == 36) {
            usageBindings();
            return;
        }
        if (id == 37) {
            chooseLegacy(env, window, draft.at("id"), legacy);
            return;
        }
        if (id == 38) {
            auto nested = draft.value("nested", Json::array());
            if (nested.empty()) {
                error(L"이 원본에 하위 프리팹 연결이 없습니다.");
                return;
            }
            Json options = Json::array();
            for (const auto &entry : nested) {
                auto prefabId = entry.at("prefabId").get<std::string>();
                auto child = find(array(env.state, "prefabs"), prefabId);
                auto childName = child ? child->value("name", prefabId) : prefabId;
                options.push_back(option(entry.at("id"), childName + " · " + entry.at("id").get<std::string>()));
            }
            auto field = spec("nested", "하위 연결", "enum");
            field["options"] = options;
            Properties chooser(env, window, L"하위 프리팹 연결 해제", Json::array({field}), Json{{"nested", ""}},
                               L"이 연결의 객체·행동이 모든 상위 인스턴스에서 제거됩니다. 하위 원본은 라이브러리에 남고 다른 연결은 유지됩니다.", L"선택 연결 해제");
            if (!chooser.run())
                return;
            auto id = chooser.result.at("nested").get<std::string>();
            Json remaining = Json::array();
            for (const auto &entry : nested)
                if (entry.at("id") != id)
                    remaining.push_back(entry);
            if (remaining.empty())
                draft.erase("nested");
            else
                draft["nested"] = std::move(remaining);
            refresh();
            return;
        }
        if (id != 1)
            return;
        Json request = {{"type", "prefabUpdate"}, {"prefabDefinition", draft}};
        if (!bindings.empty())
            request["prefabInstanceBindings"] = bindings;
        addLegacy(request, legacy);
        auto expected = draft;
        auto expectedBindings = bindings;
        submit(request, [expected, expectedBindings](const Json &s) {
            auto definition = find(array(s, "prefabs"), expected.at("id"));
            if (!definition || *definition != expected)
                return false;
            for (const auto &entry : expectedBindings) {
                auto i = find(array(s, "prefabInstances"), entry.at("instanceId"));
                if (!i || i->at("bindings") != entry.at("bindings"))
                    return false;
            }
            return true;
        });
    }
};

class Placement : public Transaction {
    Json definition, placement = {{"x", 0}, {"y", 0}, {"z", 0}, {"scale", 1}}, bindings = emptyBindings(),
                     legacy = Json::array();
    HWND summary;
    void describe() {
        std::wstring text = L"원본: " + wide(definition.at("name")) + L"\r\n배치: " + display(placement.at("x")) +
                            L", " + display(placement.at("y")) + L", " + display(placement.at("z")) +
                            L"\r\n입력은 직접 선택해야 합니다.";
        for (auto it = bindings.begin(); it != bindings.end(); ++it)
            text += L"\r\n" + wide(it.key()) + L" · " + std::to_wstring(it.value().size()) + L"개 연결";
        SetWindowTextW(summary, text.c_str());
    }

  public:
    Placement(Environment &e, HWND parent, Json value) : Transaction(e), definition(std::move(value)) {
        create(parent, L"프리팹 배치", 660, 440, L"Vibereal.PrefabPlace");
        summary = control(L"EDIT", L"", ES_MULTILINE | ES_READONLY | WS_BORDER | WS_VSCROLL, 20, 16, 16, 610, 195);
        button(L"위치·크기…", 30, 16, 225, 135);
        button(L"외부 입력 연결…", 31, 161, 225, 180);
        button(L"구형 레벨 전환…", 32, 351, 225, 180);
        feedback = label(L"새 인스턴스의 동작과 상태는 독립적입니다. 연결과 확장 후 한도를 검증한 다음 배치합니다.", 16,
                         280, 610, 65);
        button(L"취소", 2, 420, 355);
        button(L"배치", 1, 525, 355, 100);
        describe();
    }
    void command(int id, int) override {
        if (pending)
            return;
        if (id == 2) {
            close();
            return;
        }
        if (id == 30) {
            auto p = spec("parentId", "부모", "enum");
            p["options"] = actorOptions(env, "", true);
            Json initial = placement;
            initial["parentId"] = initial.value("parentId", "");
            Properties editor(env, window, L"프리팹 배치 변환",
                              Json::array({numeric("x", "X", -64, 64), numeric("y", "Y", -64, 64),
                                           numeric("z", "Z", -64, 64), numeric("scale", "균일 크기", 0.1, 8), p}),
                              initial, L"루트 배치는 원본 전파와 재정의 복원으로 바뀌지 않습니다.");
            if (editor.run()) {
                placement = editor.result;
                if (placement.at("parentId") == "")
                    placement.erase("parentId");
                describe();
            }
            return;
        }
        if (id == 31) {
            editBindings(env, window, definition.at("inputs"), levelID(env.state), bindings);
            describe();
            return;
        }
        if (id == 32) {
            chooseLegacy(env, window, "", legacy);
            return;
        }
        if (id != 1)
            return;
        for (auto it = definition.at("inputs").begin(); it != definition.at("inputs").end(); ++it)
            for (const auto &input : it.value())
                if (!bindings.at(it.key()).contains(input.at("id")))
                    throw std::runtime_error("필수 입력 연결을 선택하세요: " + input.at("name").get<std::string>());
        Json request = {{"type", "prefabPlace"},
                        {"prefabId", definition.at("id")},
                        {"prefabPlacement", placement},
                        {"prefabBindings", bindings}};
        addLegacy(request, legacy);
        std::set<std::string> before;
        for (const auto &i : env.state.value("prefabInstances", Json::array()))
            before.insert(i.at("id"));
        auto prefab = definition.at("id");
        auto level = levelID(env.state);
        auto expectedPlacement = placement, expectedBindings = bindings;
        submit(request, [before, prefab, level, expectedPlacement, expectedBindings](const Json &s) {
            for (const auto &i : s.value("prefabInstances", Json::array()))
                if (i.at("prefabId") == prefab && i.at("levelId") == level && !before.count(i.at("id")) &&
                    i.at("placement") == expectedPlacement && i.at("bindings") == expectedBindings)
                    return true;
            return false;
        });
    }
};
class CaptureEditor : public Transaction {
    std::string selection;
    HWND name, rules, stateMachines;
    std::vector<std::string> ruleIDs, stateMachineIDs;
    Json legacy = Json::array();

  public:
    CaptureEditor(Environment &e, HWND parent, const std::string &actor, const std::string &initialName = "")
        : Transaction(e), selection(actor) {
        if (actor.empty() || !find(e.objects, actor))
            throw std::runtime_error("저장할 계층의 루트 액터를 선택하세요.");
        std::set<std::string> members{actor};
        bool changed = true;
        while (changed) {
            changed = false;
            for (const auto &object : e.objects)
                if (members.count(object.value("parentId", "")) && members.insert(object.at("id")).second)
                    changed = true;
        }
        bool linked = false;
        for (const auto &id : members)
            linked |= !prefabui::owner(e.state, id).empty();
        if (linked)
            throw std::runtime_error(
                "이미 프리팹에 연결된 계층입니다. 인스턴스를 연결 해제한 뒤 새 원본으로 저장하세요.");
        create(parent, L"선택 계층을 프리팹으로 저장", 800, 720, L"Vibereal.PrefabCapture");
        label(L"원본 이름", 16, 16, 770);
        name = control(L"EDIT", initialName.empty() ? wide(find(e.objects, actor)->at("name")) : wide(initialName),
                       WS_BORDER | WS_TABSTOP | ES_AUTOHSCROLL, 10, 16, 45, 760, 28);
        SendMessageW(name, EM_SETLIMITTEXT, 80, 0);
        label(L"포함할 레벨 소유 규칙과 상태 머신을 선택하세요. 다른 프리팹 소유 항목은 연결 해제 후 저장합니다.", 16, 90, 760,
              42);
        const auto logic = e.state.at("scene").value("logic", emptyLogic());
        label(L"규칙", 16, 135, 365);
        label(L"상태 머신", 405, 135, 375);
        rules = control(L"LISTBOX", L"", WS_BORDER | WS_VSCROLL | WS_TABSTOP | LBS_EXTENDEDSEL | LBS_NOINTEGRALHEIGHT,
                        20, 16, 160, 365, 280);
        stateMachines = control(L"LISTBOX", L"", WS_BORDER | WS_VSCROLL | WS_TABSTOP | LBS_EXTENDEDSEL | LBS_NOINTEGRALHEIGHT,
                                21, 405, 160, 375, 280);
        for (const auto &rule : logic.at("rules")) {
            if (e.state.value("prefabOwners", Json::object()).value("rules", Json::object()).contains(rule.at("id")))
                continue;
            ruleIDs.push_back(rule.at("id"));
            auto text = wide(rule.at("name"));
            SendMessageW(rules, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(text.c_str()));
        }
        for (const auto &machine : logic.value("stateMachines", Json::array())) {
            if (e.state.value("prefabOwners", Json::object()).value("stateMachines", Json::object()).contains(machine.at("id")))
                continue;
            stateMachineIDs.push_back(machine.at("id"));
            auto text = wide(machine.value("name", machine.at("id").get<std::string>()));
            SendMessageW(stateMachines, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(text.c_str()));
        }
        button(L"구형 레벨 전환…", 30, 16, 455, 185);
        feedback = label(L"자손 계층과 기존 ID를 유지합니다. 계층 안의 입력 없는 하위 프리팹은 연결로 보존합니다.\r\n선택하지 않은 규칙·상태 머신은 원본 레벨에 둡니다. 행동 "
                         L"1·2 전환은 별도로 동의해야 하며, 실패하면 이 이름과 규칙 선택을 보존합니다.",
                         16, 505, 760, 65);
        button(L"취소", 2, 620, 620);
        button(L"계층 저장", 1, 715, 620, 100);
    }
    void command(int id, int) override {
        if (pending)
            return;
        if (id == 2) {
            close();
            return;
        }
        if (id == 30) {
            chooseLegacy(env, window, "", legacy);
            return;
        }
        if (id != 1)
            return;
        auto title = narrow(text(name));
        if (title.find_first_not_of(" \t\r\n") == std::string::npos)
            throw std::runtime_error("원본 이름을 입력하세요.");
        Json selectedRules = Json::array();
        for (size_t i = 0; i < ruleIDs.size(); ++i)
            if (SendMessageW(rules, LB_GETSEL, i, 0) > 0)
                selectedRules.push_back(ruleIDs[i]);
        Json selectedStateMachines = Json::array();
        for (size_t i = 0; i < stateMachineIDs.size(); ++i)
            if (SendMessageW(stateMachines, LB_GETSEL, i, 0) > 0)
                selectedStateMachines.push_back(stateMachineIDs[i]);
        Json request = {{"type", "prefabCreate"}, {"selection", selection}, {"name", title},
                        {"prefabRuleIds", selectedRules}, {"prefabStateMachineIds", selectedStateMachines}};
        addLegacy(request, legacy);
        auto root = selection;
        std::set<std::string> before;
        for (const auto &i : array(env.state, "prefabInstances"))
            before.insert(i.at("id"));
        auto level = levelID(env.state);
        submit(request, [root, title, before, level](const Json &s) {
            auto ownerID = prefabui::owner(s, root);
            if (ownerID.empty() || before.count(ownerID))
                return false;
            auto i = find(array(s, "prefabInstances"), ownerID);
            if (!i || i->at("levelId") != level)
                return false;
            auto d = find(array(s, "prefabs"), i->at("prefabId"));
            return d && d->at("name") == title &&
                   i->at("ids").at("objects").value(d->at("rootId").get<std::string>(), "") == root;
        });
    }
};
class Instance : public Transaction {
    Json instance, definition, draftBindings, legacy = Json::array();
    HWND overrides;

  public:
    Instance(Environment &e, HWND parent, Json value) : Transaction(e), instance(std::move(value)) {
        auto found = find(e.state.at("prefabs"), instance.at("prefabId"));
        if (!found)
            throw std::runtime_error("프리팹 원본을 찾을 수 없습니다.");
        definition = *found;
        draftBindings = instance.at("bindings");
        create(parent, L"프리팹 인스턴스 · 재정의", 840, 610, L"Vibereal.PrefabInstance");
        label(L"원본: " + wide(definition.at("name")) + L" · " + instanceLabel(e.state, instance), 16, 16, 800, 42);
        overrides = control(L"LISTBOX", L"",
                            WS_BORDER | WS_VSCROLL | WS_HSCROLL | WS_TABSTOP | LBS_EXTENDEDSEL | LBS_NOINTEGRALHEIGHT,
                            20, 16, 65, 790, 280);
        for (const auto &o : instance.at("overrides")) {
            std::wstring path;
            for (const auto &part : o.at("path")) {
                if (!path.empty())
                    path += L" / ";
                path += display(part);
            }
            auto label = display(o.at("kind")) + L" · " + display(o.at("sourceId")) + L" · " +
                         (path.empty() ? L"항목 전체" : path) + L" · " + overrideValue(definition, o);
            SendMessageW(overrides, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(label.c_str()));
        }
        if (instance.contains("ruleOrder"))
            SendMessageW(overrides, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(L"규칙 실행 순서 · 인스턴스 재정의"));
        button(L"선택 재정의 복원", 30, 16, 360, 175);
        auto apply = button(L"재정의를 원본에 적용", 31, 201, 360, 210);
        button(L"연결 해제", 32, 421, 360, 120);
        button(L"입력 연결…", 33, 551, 360, 130);
        button(L"구형 레벨 전환…", 34, 16, 405, 180);
        button(L"원본 편집…", 35, 206, 405, 140);
        feedback = label(L"디테일·게임 행동에서 이 인스턴스를 수정하면 재정의로 기록됩니다.\r\n복원은 선택한 재정의만 "
                         L"제거하고 배치는 유지합니다. 원본 적용은 모든 사용처에 전파합니다.\r\n연결 해제는 현재 값과 "
                         L"ID를 유지한 일반 액터·행동으로 바꿉니다.",
                         16, 450, 790, 80);
        if (definition.contains("variantOf") && !definition.at("variantOf").get<std::string>().empty()) {
            EnableWindow(apply, FALSE);
            SetWindowTextW(feedback, L"상속 변형입니다. 부모 원본 변경은 이어받으며, 원본 적용과 직접 편집은 할 수 없습니다. 현재 값을 바꾸어 새 변형으로 저장하세요.\r\n연결 해제는 현재 값과 ID를 일반 액터·행동으로 보존합니다.");
        }
        button(L"현재 값을 새 변형으로 저장…", 36, 356, 405, 230);
        button(L"닫기", 2, 705, 525, 100);
    }
    void command(int id, int) override {
        if (pending)
            return;
        if (id == 2) {
            close();
            return;
        }
        if (id == 35) {
            if (definition.contains("variantOf") && !definition.at("variantOf").get<std::string>().empty())
                throw std::runtime_error("상속 변형은 직접 편집하지 않습니다. 현재 인스턴스 값을 새 변형으로 저장하세요.");
            Definition editor(env, window, definition);
            if (editor.run()) {
                accepted = true;
                close();
            }
            return;
        }
        if (id == 34) {
            chooseLegacy(env, window, definition.at("id"), legacy);
            return;
        }
        auto instanceID = instance.at("id").get<std::string>();
        if (id == 30) {
            Json indices = Json::array(), remaining = Json::array();
            for (size_t i = 0; i < instance.at("overrides").size(); ++i) {
                if (SendMessageW(overrides, LB_GETSEL, i, 0) > 0)
                    indices.push_back(i);
                else
                    remaining.push_back(instance.at("overrides")[i]);
            }
            bool revertOrder = instance.contains("ruleOrder") &&
                               SendMessageW(overrides, LB_GETSEL, instance.at("overrides").size(), 0) > 0;
            if (revertOrder)
                indices.push_back(instance.at("overrides").size());
            if (indices.empty())
                throw std::runtime_error("되돌릴 재정의를 선택하세요.");
            submit(Json{{"type", "prefabRevert"}, {"instanceId", instanceID}, {"prefabOverrideIndices", indices}},
                   [instanceID, remaining, revertOrder](const Json &s) {
                       auto i = find(array(s, "prefabInstances"), instanceID);
                       return i && i->at("overrides") == remaining && (!revertOrder || !i->contains("ruleOrder"));
                   });
        }
        if (id == 31) {
            if (definition.contains("variantOf") && !definition.at("variantOf").get<std::string>().empty())
                throw std::runtime_error("상속 변형에는 재정의를 직접 적용할 수 없습니다. 현재 값을 새 변형으로 저장하세요.");
            if (MessageBoxW(window, L"이 인스턴스의 재정의를 원본에 적용하고 모든 사용처에 전파할까요?", L"원본에 적용",
                            MB_YESNO | MB_ICONQUESTION) != IDYES)
                return;
            Json request = {{"type", "prefabApply"}, {"instanceId", instanceID}};
            addLegacy(request, legacy);
            submit(request, [instanceID](const Json &s) {
                auto i = find(array(s, "prefabInstances"), instanceID);
                return i && i->at("overrides").empty() && !i->contains("ruleOrder");
            });
        }
        if (id == 32) {
            if (MessageBoxW(window, L"현재 결과를 일반 액터·행동으로 유지하며 원본 연결을 해제할까요?",
                            L"프리팹 연결 해제", MB_YESNO | MB_ICONQUESTION) != IDYES)
                return;
            submit(Json{{"type", "prefabUnpack"}, {"instanceId", instanceID}},
                   [instanceID](const Json &s) { return !find(array(s, "prefabInstances"), instanceID); });
        }
        if (id == 33) {
            if (!editBindings(env, window, definition.at("inputs"), instance.at("levelId"), draftBindings))
                return;
            auto bindings = draftBindings;
            submit(Json{{"type", "prefabBind"}, {"instanceId", instanceID}, {"prefabBindings", bindings}},
                   [instanceID, bindings](const Json &s) {
                       auto i = find(array(s, "prefabInstances"), instanceID);
                       return i && i->at("bindings") == bindings;
                   });
        }
        if (id == 36) {
            auto proposed = definition.value("name", std::string("프리팹")) + " 변형";
            Properties name(env, window, L"현재 인스턴스를 프리팹 변형으로 저장", Json::array({nameField()}),
                            Json{{"name", proposed}},
                            L"현재 값과 규칙 순서를 새 변형에 저장합니다. 이후 부모 수정은 전파되고 변형 재정의는 유지됩니다.");
            if (!name.run())
                return;
            auto variantName = name.result.at("name").get<std::string>();
            auto originalPrefabID = instance.at("prefabId").get<std::string>();
            auto oldIDs = instance.at("ids");
            auto oldPlacement = instance.at("placement");
            auto oldBindings = instance.at("bindings");
            submit(Json{{"type", "prefabVariantCreate"}, {"instanceId", instanceID}, {"name", variantName}},
                   [instanceID, originalPrefabID, variantName, oldIDs, oldPlacement, oldBindings](const Json &s) {
                       auto current = find(array(s, "prefabInstances"), instanceID);
                       if (!current || current->at("ids") != oldIDs || current->at("placement") != oldPlacement ||
                           current->at("bindings") != oldBindings || !current->at("overrides").empty() ||
                           current->contains("ruleOrder"))
                           return false;
                       auto variant = find(array(s, "prefabs"), current->at("prefabId"));
                       return variant && variant->value("name", "") == variantName &&
                              variant->value("variantOf", "") == originalPrefabID;
                   });
        }
    }
};
class Delete : public Transaction {
    Json definition;
    HWND unpack;

  public:
    Delete(Environment &e, HWND parent, Json value) : Transaction(e), definition(std::move(value)) {
        create(parent, L"프리팹 원본 삭제", 690, 435);
        label(L"삭제할 원본: " + wide(definition.at("name")), 16, 16, 650);
        auto usage = control(L"EDIT", usageText(e.state, definition.at("id")),
                             ES_MULTILINE | ES_READONLY | WS_VSCROLL | WS_BORDER, 20, 16, 50, 650, 190);
        (void)usage;
        unpack = control(L"BUTTON", L"배치 인스턴스를 현재 값으로 연결 해제한 다음 원본 삭제",
                         BS_AUTOCHECKBOX | WS_TABSTOP, 30, 16, 255, 650, 30);
        feedback = label(L"배치는 위 선택으로 연결 해제합니다. 다른 원본·레벨·공용 함수의 생성 참조는 먼저 수정하세요. 이 원본 안의 자기 생성 참조는 함께 삭제됩니다.",
                         16, 305, 650, 50);
        button(L"취소", 2, 460, 355);
        button(L"원본 삭제", 1, 565, 355, 100);
        if(hasSpawnUsage(e.state,definition.at("id")))EnableWindow(GetDlgItem(window,1),FALSE);
    }
    void command(int id, int) override {
        if (pending)
            return;
        if (id == 2) {
            close();
            return;
        }
        if (id != 1)
            return;
        if(hasSpawnUsage(env.state,definition.at("id")))throw std::runtime_error("생성 행동이 이 원본을 사용합니다. 표시된 규칙·함수에서 생성 참조를 먼저 변경하세요.");
        bool selected = SendMessageW(unpack, BM_GETCHECK, 0, 0) == BST_CHECKED;
        Json request = {{"type", "prefabDelete"}, {"prefabId", definition.at("id")}};
        if (selected)
            request["unpackInstances"] = true;
        auto key = definition.at("id").get<std::string>();
        submit(request, [key](const Json &s) { return !find(array(s, "prefabs"), key); });
    }
};
class Library : public Modal {
    HWND items, summary, editButton;
    std::string selection;
    std::vector<std::string> ids;
    void refresh(const std::string &preferred = "") {
        if (latest.value("projectRevision", "") != env.state.value("projectRevision", "") && !latest.empty()) {
            env.state = latest;
            env.objects = latest.at("scene").at("objects");
        }
        ids.clear();
        SendMessageW(items, LB_RESETCONTENT, 0, 0);
        int row = 0;
        for (const auto &p : env.state.value("prefabs", Json::array())) {
            ids.push_back(p.at("id"));
            auto title = wide(p.value("variantOf", "").empty() ? p.at("name").get<std::string>()
                                                                  : "상속 변형 · " + p.at("name").get<std::string>());
            SendMessageW(items, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(title.c_str()));
            if (p.at("id") == preferred)
                row = int(ids.size()) - 1;
        }
        if (!ids.empty())
            SendMessageW(items, LB_SETCURSEL, row, 0);
        describe();
    }
    void describe() {
        int n = int(SendMessageW(items, LB_GETCURSEL, 0, 0));
        std::wstring title = L"아웃라이너에서 계층 루트를 선택하고 ‘선택 계층 저장’을 눌러 원본을 만드세요.";
        if (n >= 0 && size_t(n) < ids.size()) {
            auto prefab = find(array(env.state, "prefabs"), ids[n]);
            bool variant = prefab && !prefab->value("variantOf", "").empty();
            EnableWindow(editButton, !variant);
            title = usageText(env.state, ids[n]);
            if (variant) {
                auto parent = find(array(env.state, "prefabs"), prefab->value("variantOf", ""));
                title = L"상속 변형 · " + wide(prefab->value("name", "")) + L"\r\n부모 원본: " +
                        wide(parent ? parent->value("name", "") : prefab->value("variantOf", "")) +
                        L"\r\n부모 수정은 변형에 반영됩니다. 직접 편집하지 말고 인스턴스의 현재 값을 새 변형으로 저장하세요.\r\n" + title;
            }
        } else {
            EnableWindow(editButton, FALSE);
        }
        SetWindowTextW(summary, title.c_str());
    }

  public:
    Library(Environment &e, HWND parent, const std::string &selected, const std::string &prefab)
        : Modal(e), selection(selected) {
        create(parent, L"프로젝트 프리팹", 850, 560, L"Vibereal.PrefabLibrary");
        label(L"프로젝트의 모든 레벨이 원본을 공유합니다. 인스턴스의 상태와 재정의는 각각 유지됩니다.", 16, 16, 810,
              40);
        items = list(20, 16, 62, 320, 295);
        summary = control(L"EDIT", L"", ES_MULTILINE | ES_READONLY | WS_BORDER | WS_VSCROLL, 21, 350, 62, 465, 295);
        button(L"선택 계층 저장…", 30, 16, 375, 165);
        editButton = button(L"원본 편집…", 31, 191, 375, 135);
        button(L"현재 레벨에 배치…", 32, 336, 375, 180);
        button(L"원본 삭제…", 33, 526, 375, 130);
        button(L"선택 인스턴스…", 34, 16, 420, 175);
        feedback = label(
            L"원본 편집은 초안으로 시작합니다. 한 번의 저장으로 모든 사용 레벨을 검증하며 실패하면 초안을 유지합니다.",
            16, 462, 680, 42);
        button(L"닫기", 2, 715, 470, 100);
        refresh(prefab);
    }
    void command(int id, int note) override {
        if (id == 2) {
            close();
            return;
        }
        if (connectionLost) {
            error(L"호스트 연결이 종료되었습니다. 초안을 확인한 뒤 창을 닫으세요.");
            return;
        }
        if (id == 20 && note != LBN_DBLCLK) {
            describe();
            return;
        }
        int n = int(SendMessageW(items, LB_GETCURSEL, 0, 0));
        std::string key = n >= 0 && size_t(n) < ids.size() ? ids[n] : "";
        if (id == 30) {
            CaptureEditor editor(env, window, selection);
            editor.run();
        } else if (id == 34) {
            auto instanceID = prefabui::owner(env.state, selection);
            auto instance = find(array(env.state, "prefabInstances"), instanceID);
            if (!instance)
                throw std::runtime_error("배치된 프리팹 액터를 먼저 선택하세요.");
            Instance editor(env, window, *instance);
            editor.run();
        } else {
            auto definition = find(array(env.state, "prefabs"), key);
            if (!definition)
                return;
            if (id == 31 || (id == 20 && note == LBN_DBLCLK)) {
                if (!definition->value("variantOf", "").empty())
                    throw std::runtime_error("상속 변형은 직접 편집하지 않습니다. 인스턴스에서 현재 값을 새 변형으로 저장하세요.");
                Definition editor(env, window, *definition);
                editor.run();
            } else if (id == 32) {
                Placement editor(env, window, *definition);
                editor.run();
            } else if (id == 33) {
                Delete editor(env, window, *definition);
                editor.run();
            }
        }
        refresh(key);
    }
};
} // namespace
std::string owner(const Json &state, const std::string &actor) {
    const auto owners = state.value("prefabOwners", Json::object()).value("objects", Json::object());
    return owners.contains(actor) ? owners.at(actor).value("instanceId", "") : "";
}
std::wstring provenance(const Json &s, const std::string &actor) {
    auto id = owner(s, actor);
    if (id.empty())
        return L"";
    auto instance = find(array(s, "prefabInstances"), id);
    if (!instance)
        return L"프리팹 인스턴스";
    auto definition = find(array(s, "prefabs"), instance->at("prefabId"));
    auto inherited = definition && !definition->value("variantOf", "").empty();
    return (inherited ? L"상속 변형 · " : L"프리팹 · ") +
           (definition ? wide(definition->at("name")) : wide(instance->at("prefabId"))) + L" · 재정의 " +
           std::to_wstring(instance->at("overrides").size() + (instance->contains("ruleOrder") ? 1 : 0)) + L"개";
}
void packet(const Json &message) {
    if (message.value("type", "") == "connectionError")
        connectionLost = true;
    if (message.value("type", "") == "state")
        latest = message;
    auto active = transactions;
    for (auto *transaction : active)
        if (transaction->window && !transaction->closed)
            transaction->received(message);
}
void library(HWND parent, HINSTANCE app, HFONT font, int dpi, const Json &s, const std::string &selection, Send send,
             const std::string &prefab) {
    try {
        auto e = environment(app, font, dpi, s, std::move(send));
        latest = s;
        Library editor(e, parent, selection, prefab);
        editor.run();
    } catch (const std::exception &e) {
        MessageBoxW(parent, wide(e.what()).c_str(), L"프리팹", MB_OK | MB_ICONINFORMATION);
    }
}
void capture(HWND parent, HINSTANCE app, HFONT font, int dpi, const Json &s, const std::string &selection, Send send) {
    try {
        auto e = environment(app, font, dpi, s, std::move(send));
        CaptureEditor editor(e, parent, selection);
        editor.run();
    } catch (const std::exception &e) {
        MessageBoxW(parent, wide(e.what()).c_str(), L"계층 저장", MB_OK | MB_ICONINFORMATION);
    }
}
void inspect(HWND parent, HINSTANCE app, HFONT font, int dpi, const Json &s, const std::string &selection, Send send) {
    try {
        auto e = environment(app, font, dpi, s, std::move(send));
        auto instance = find(array(s, "prefabInstances"), owner(s, selection));
        if (!instance)
            throw std::runtime_error("프리팹 인스턴스의 액터를 선택하세요.");
        Instance editor(e, parent, *instance);
        editor.run();
    } catch (const std::exception &e) {
        MessageBoxW(parent, wide(e.what()).c_str(), L"프리팹 인스턴스", MB_OK | MB_ICONINFORMATION);
    }
}
void place(HWND parent, HINSTANCE app, HFONT font, int dpi, const Json &s, const std::string &id, Send send) {
    try {
        auto e = environment(app, font, dpi, s, std::move(send));
        auto definition = find(array(s, "prefabs"), id);
        if (!definition)
            return;
        Placement editor(e, parent, *definition);
        editor.run();
    } catch (const std::exception &e) {
        MessageBoxW(parent, wide(e.what()).c_str(), L"프리팹 배치", MB_OK | MB_ICONINFORMATION);
    }
}
std::wstring prompt(HWND parent, HINSTANCE app, HFONT font, int dpi, const Json &state, const Json &message,
                    Send send) {
    try {
        if (connectionLost)
            return L"호스트 연결이 종료되어 프리팹 요청을 열 수 없습니다.";
        if (message.value("projectRevision", "").empty() ||
            message.value("projectRevision", "") != state.value("projectRevision", "") ||
            message.value("levelId", "") != levelID(state))
            return L"프로젝트나 편집 레벨이 변경되었습니다. 최신 상태에서 프리팹 요청을 다시 실행하세요.";
        if (state.value("playing", false))
            return L"플레이를 중지한 뒤 프리팹을 편집하세요.";
        if (!IsWindowEnabled(parent) || !transactions.empty())
            return L"열려 있는 편집 창의 초안을 먼저 확인한 뒤 프리팹 요청을 다시 실행하세요.";
        auto e = environment(app, font, dpi, state, std::move(send));
        auto action = message.value("action", "");
        auto selection = message.value("selection", "");
        if (action == "create") {
            CaptureEditor editor(e, parent, selection, message.value("name", ""));
            editor.run();
            return L"";
        }
        if (action == "place") {
            auto id = message.value("prefabId", "");
            if (id.empty()) {
                latest = state;
                Library editor(e, parent, selection, "");
                editor.run();
                return L"";
            }
            auto definition = find(array(state, "prefabs"), id);
            if (!definition)
                return L"요청한 프리팹 원본이 없습니다. 목록에서 다시 선택하세요.";
            Placement editor(e, parent, *definition);
            editor.run();
            return L"";
        }
        if (action != "apply" && action != "revert" && action != "unpack")
            return L"지원하지 않는 프리팹 제작 요청입니다.";
        auto id = message.value("instanceId", owner(state, selection));
        auto instance = find(array(state, "prefabInstances"), id);
        if (!instance || instance->at("levelId") != levelID(state))
            return L"현재 편집 레벨의 프리팹 인스턴스를 선택하세요.";
        Instance editor(e, parent, *instance);
        if (action == "apply" || action == "unpack")
            PostMessageW(editor.window, WM_COMMAND, action == "apply" ? 31 : 32, 0);
        editor.run();
        return L"";
    } catch (const std::exception &error) {
        return wide(error.what());
    }
}
void Browser::create(HWND parent, HINSTANCE app, HFONT font) {
    auto control = [&](const wchar_t *cls, const wchar_t *text, DWORD style, int id) {
        auto w = CreateWindowExW(0, cls, text, WS_CHILD | style, 0, 0, 10, 10, parent,
                                 reinterpret_cast<HMENU>(INT_PTR(id)), app, nullptr);
        SendMessageW(w, WM_SETFONT, reinterpret_cast<WPARAM>(font), TRUE);
        chrome::styleText(w, chrome::Surface::Panel);
        return w;
    };
    list = control(L"LISTBOX", L"", WS_BORDER | WS_VSCROLL | LBS_NOTIFY | LBS_NOINTEGRALHEIGHT | WS_TABSTOP, List);
    summary = control(L"EDIT", L"", ES_MULTILINE | ES_READONLY | WS_VSCROLL, 0);
    manage = control(L"BUTTON", L"원본·사용처…", BS_OWNERDRAW | WS_TABSTOP, Manage);
    capture = control(L"BUTTON", L"선택 계층 저장…", BS_OWNERDRAW | WS_TABSTOP, Capture);
    place = control(L"BUTTON", L"현재 레벨에 배치…", BS_OWNERDRAW | WS_TABSTOP, Place);
    for (auto w : {manage, capture, place})
        chrome::styleButton(w, chrome::Button::Tool);
}
void Browser::refresh(const Json &s) {
    auto old = selected;
    ids.clear();
    SendMessageW(list, LB_RESETCONTENT, 0, 0);
    int selectedIndex = -1;
    for (const auto &p : s.value("prefabs", Json::array())) {
        ids.push_back(p.at("id"));
        auto title = wide(p.at("name"));
        SendMessageW(list, LB_ADDSTRING, 0, reinterpret_cast<LPARAM>(title.c_str()));
        if (p.at("id") == old)
            selectedIndex = int(ids.size()) - 1;
    }
    if (selectedIndex < 0 && !ids.empty())
        selectedIndex = 0;
    SendMessageW(list, LB_SETCURSEL, selectedIndex, 0);
    selection(s);
}
void Browser::selection(const Json &s) {
    int n = int(SendMessageW(list, LB_GETCURSEL, 0, 0));
    selected = n >= 0 && size_t(n) < ids.size() ? ids[n] : "";
    auto text = selected.empty() ? L"선택 계층을 저장해 프로젝트 공용 원본을 만드세요." : usageText(s, selected);
    SetWindowTextW(summary, text.c_str());
    EnableWindow(place, !s.value("playing", false) && !selected.empty());
    EnableWindow(manage, !s.value("playing", false));
    EnableWindow(capture, !s.value("playing", false));
}
void Browser::layout(bool visible, int dpi, int x, int y, int width, int height) {
    for (auto w : {list, summary, manage, capture, place})
        ShowWindow(w, visible ? SW_SHOW : SW_HIDE);
    if (!visible)
        return;
    auto move = [&](HWND w, int x, int y, int width, int height) {
        MoveWindow(w, MulDiv(x, dpi, 96), MulDiv(y, dpi, 96), MulDiv(width, dpi, 96), MulDiv(height, dpi, 96), TRUE);
    };
    int left = std::clamp(width * 36 / 100, 150, 300), right = width - left - 14;
    move(list, x, y, left, height);
    move(summary, x + left + 14, y, right, std::max(24, height - 65));
    int buttonWidth = (right - 8) / 2;
    move(manage, x + left + 14, y + height - 58, buttonWidth, 25);
    move(place, x + left + 22 + buttonWidth, y + height - 58, buttonWidth, 25);
    move(capture, x + left + 14, y + height - 29, right, 25);
}
} // namespace prefabui
