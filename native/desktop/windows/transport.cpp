#include "transport.hpp"
#include <wincrypt.h>
#include <algorithm>
#include <array>
#include <atomic>
#include <cmath>
#include <cstring>
#include <set>
#include <stdexcept>

namespace {
#ifdef VIBEREAL_TRANSPORT_TEST
std::atomic<unsigned> workerCount{0};
std::atomic<int> failLaunch{-1};
HANDLE pauseEntered = nullptr, pauseResume = nullptr;
std::atomic<int> pauseKind{-1};
void pauseBeforeIO(int kind) {
    int expected = kind;
    if (pauseKind.compare_exchange_strong(expected, -1)) {
        SetEvent(pauseEntered); WaitForSingleObject(pauseResume, INFINITE);
    }
}
#endif
constexpr size_t RequestBytes = 24u << 20, MessageBytes = 64u << 20;
constexpr size_t PendingMessages = 64, PendingBytes = 96u << 20, SendBytes = 64u << 20;
constexpr uint64_t MaxInteger = 9007199254740991ULL;
constexpr ULONGLONG HeartbeatMs = 2000, TimeoutMs = 10000, HandshakeMs = 5000, WriteTimeoutMs = 5000;
const Json Features = {"scene.v12", "mesh.v2", "mesh.indexed.v1", "mesh.pbr.textureMaps.v1", "mesh.pbr.alphaMode.v1", "behavior.v7", "input.edges.v1", "heartbeat.v1", "prefabs.v1", "runtime.registry.v1", "mesh.catalog.v1", "runtime.pbr.v1", "runtime.pbr.baseColorTexture.v1", "runtime.pbr.normalMap.v1", "runtime.pbr.metalRoughnessMap.v1", "game.ui.runtime.v1", "runtime.debugger.v1"};
const Json Limits = {{"requestBytes", RequestBytes}, {"messageBytes", MessageBytes},
    {"pendingMessages", PendingMessages}, {"pendingBytes", PendingBytes}, {"sendPendingBytes", SendBytes},
    {"heartbeatMs", HeartbeatMs}, {"timeoutMs", TimeoutMs}, {"handshakeMs", HandshakeMs}, {"writeTimeoutMs", WriteTimeoutMs}};

uint64_t integer(const Json &value) {
    if ((!value.is_number_unsigned() && !value.is_number_integer()) ||
        (value.is_number_integer() && !value.is_number_unsigned() && value.get<int64_t>() < 1))
        throw std::runtime_error("integer");
    auto result = value.get<uint64_t>();
    if (!result || result > MaxInteger) throw std::runtime_error("integer range");
    return result;
}
void keys(const Json &value, std::initializer_list<const char *> names) {
    if (!value.is_object() || value.size() != names.size()) throw std::runtime_error("fields");
    for (auto name : names) if (!value.contains(name) || value.at(name).is_null()) throw std::runtime_error("field");
}
bool ascii(const std::string &value) {
    return std::all_of(value.begin(), value.end(), [](unsigned char c) { return c >= 33 && c <= 126; });
}
Json parse(const std::string &line) {
    // Bound parser nesting before recursive JSON parsing, including discarded data.
    int depth = 0; bool quoted = false, escaped = false;
    for (unsigned char c : line) {
        if (quoted) { if (escaped) escaped = false; else if (c == '\\') escaped = true; else if (c == '"') quoted = false; }
        else if (c == '"') quoted = true;
        else if (c == '{' || c == '[') { if (++depth > 128) throw std::runtime_error("nesting"); }
        else if (c == '}' || c == ']') --depth;
    }
    std::vector<std::set<std::string>> objectKeys;
    auto result = Json::parse(line, [&](int, Json::parse_event_t event, Json &value) {
        if (event == Json::parse_event_t::object_start) objectKeys.emplace_back();
        else if (event == Json::parse_event_t::key && !objectKeys.back().insert(value.get<std::string>()).second)
            throw std::runtime_error("duplicate key");
        else if (event == Json::parse_event_t::object_end) objectKeys.pop_back();
        return true;
    });
    if (!result.is_object() || !result.contains("type") || !result.at("type").is_string())
        throw std::runtime_error("packet type");
    return result;
}
// Count the exact compact UTF-8 wire size without building a multi-MiB string
// on the UI thread. Serialization and all pipe I/O remain on the writer thread.
size_t wireSize(const Json &value, size_t limit, unsigned depth = 0) {
    if (depth > 128) throw std::runtime_error("nesting");
    auto stringSize = [&](const std::string &s) {
        size_t n = 2;
        for (unsigned char c : s) {
            n += c == '"' || c == '\\' || c == '\b' || c == '\f' || c == '\n' || c == '\r' || c == '\t' ? 2 : c < 32 ? 6 : 1;
            if (n > limit) throw std::runtime_error("size");
        }
        return n;
    };
    if (value.is_string()) return stringSize(value.get_ref<const std::string &>());
    if (!value.is_structured()) return value.dump().size();
    size_t n = 2; bool first = true;
    for (auto it = value.begin(); it != value.end(); ++it) {
        if (!first) ++n;
        first = false;
        if (value.is_object()) n += stringSize(it.key()) + 1;
        if (n > limit) throw std::runtime_error("size");
        n += wireSize(it.value(), limit - n, depth + 1);
        if (n > limit) throw std::runtime_error("size");
    }
    return n;
}
Packet decode(Json data, size_t &decoded, const std::function<void(size_t)> &checkBudget) {
    checkBudget(0);
    Packet packet{std::move(data), {}};
    const bool runtime=packet.data.at("type")=="runtimePrepare";
    if (packet.data.at("type") != "mesh" && !runtime) return packet;
    const bool editorPBR=packet.data.at("type")=="mesh";
    const auto &parts = packet.data.at("parts");
    if (!parts.is_array() || parts.size() > (runtime ? 4353u : 257u)) throw std::runtime_error("mesh parts");
    std::unordered_map<std::string,std::shared_ptr<RuntimeTextureData>> textures;
    size_t texturePNGBytes=0;uint64_t textureRGBABytes=0;
    if((runtime||editorPBR)&&packet.data.contains("textures")){
        const auto &entries=packet.data.at("textures");if(!entries.is_array()||entries.size()>128)throw std::runtime_error("runtime texture catalog");
        for(const auto &entry:entries){
            keys(entry,{"id","width","height","png","uvOrigin"});
            const auto id=entry.at("id").get<std::string>();const auto width=integer(entry.at("width")),height=integer(entry.at("height"));
            const auto &encoded=entry.at("png").get_ref<const std::string &>();const auto origin=entry.at("uvOrigin").get<std::string>();
            if(id.empty()||id.size()>64||!std::all_of(id.begin(),id.end(),[](unsigned char c){return(c>='A'&&c<='Z')||(c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='_'||c=='-';})||
               width>2048||height>2048||encoded.empty()||encoded.size()>5592408||encoded.size()%4||
               (origin!="top-left"&&origin!="bottom-left"))throw std::runtime_error("runtime texture fields");
            size_t padding=0;for(size_t i=0;i<encoded.size();++i){const unsigned char c=encoded[i];if(c=='='){if(++padding>2||i<encoded.size()-2)throw std::runtime_error("runtime texture base64 padding");}else if(padding||!((c>='A'&&c<='Z')||(c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='+'||c=='/'))throw std::runtime_error("runtime texture base64 character");}
            DWORD pngBytes=0;
            if(!CryptStringToBinaryA(encoded.data(),DWORD(encoded.size()),CRYPT_STRING_BASE64,nullptr,&pngBytes,nullptr,nullptr)||pngBytes<33||pngBytes>4194304||(decoded+=pngBytes)>(48u<<20))throw std::runtime_error("runtime texture PNG size");
            checkBudget(decoded);auto texture=std::make_shared<RuntimeTextureData>();texture->id=id;texture->width=static_cast<uint32_t>(width);texture->height=static_cast<uint32_t>(height);texture->uvOrigin=origin;texture->png.resize(pngBytes);
            if(!CryptStringToBinaryA(encoded.data(),DWORD(encoded.size()),CRYPT_STRING_BASE64,texture->png.data(),&pngBytes,nullptr,nullptr))throw std::runtime_error("runtime texture PNG encoding");
            static const uint8_t signature[]={137,80,78,71,13,10,26,10};
            if(texture->png.size()<33||std::memcmp(texture->png.data(),signature,8)||
               texture->png[8]!=0||texture->png[9]!=0||texture->png[10]!=0||texture->png[11]!=13||std::memcmp(texture->png.data()+12,"IHDR",4))throw std::runtime_error("runtime texture PNG header");
            const auto pngWidth=(uint32_t(texture->png[16])<<24)|(uint32_t(texture->png[17])<<16)|(uint32_t(texture->png[18])<<8)|texture->png[19];
            const auto pngHeight=(uint32_t(texture->png[20])<<24)|(uint32_t(texture->png[21])<<16)|(uint32_t(texture->png[22])<<8)|texture->png[23];
            if(pngWidth!=width||pngHeight!=height)throw std::runtime_error("runtime texture PNG dimensions");
            texturePNGBytes+=encoded.size();textureRGBABytes+=width*height*4;
            if(texturePNGBytes>(16u<<20)||textureRGBABytes>(32u<<20)||!textures.emplace(id,std::move(texture)).second)throw std::runtime_error("runtime texture budget or duplicate");
        }
    }
    size_t runtimeVertices=0,runtimeDrawElements=0;
    for (const auto &entry : parts) {
        const bool hasIndices=entry.is_object()&&entry.contains("indices");
        const bool hasPBR=(runtime||editorPBR)&&entry.is_object()&&entry.contains("pbr");
        const bool hasBaseColorTexture=hasPBR&&entry.at("pbr").is_object()&&entry.at("pbr").contains("baseColorTextureId");
        const bool hasNormalTexture=hasPBR&&entry.at("pbr").is_object()&&entry.at("pbr").contains("normalTextureId");
        const bool hasMetalRoughnessTexture=hasPBR&&entry.at("pbr").is_object()&&entry.at("pbr").contains("metalRoughnessTextureId");
        const bool hasAlphaMode=hasPBR&&entry.at("pbr").is_object()&&entry.at("pbr").contains("alphaMode");
        const bool hasAlphaCutoff=hasPBR&&entry.at("pbr").is_object()&&entry.at("pbr").contains("alphaCutoff");
        const bool hasTexture=hasBaseColorTexture||hasNormalTexture||hasMetalRoughnessTexture;
        if(runtime||editorPBR){
            if(!entry.is_object()||(entry.size()!=2u+(hasIndices?1u:0u)+(hasPBR?1u:0u))||!entry.contains("id")||!entry.contains("vertices")||(hasIndices&&!entry.at("indices").is_string()))throw std::runtime_error("runtime part fields");
            if(hasPBR){const auto &pbr=entry.at("pbr");const size_t expected=2u+size_t(hasBaseColorTexture)+size_t(hasNormalTexture)+size_t(hasMetalRoughnessTexture)+size_t(hasAlphaMode)+size_t(hasAlphaCutoff);if(!pbr.is_object()||pbr.size()!=expected||!pbr.contains("roughness")||!pbr.contains("metalness")||(hasBaseColorTexture&&!pbr.at("baseColorTextureId").is_string())||(hasNormalTexture&&!pbr.at("normalTextureId").is_string())||(hasMetalRoughnessTexture&&!pbr.at("metalRoughnessTextureId").is_string())||!pbr.at("roughness").is_number()||!pbr.at("metalness").is_number()||(hasAlphaMode&&!pbr.at("alphaMode").is_string())||(hasAlphaCutoff&&!pbr.at("alphaCutoff").is_number()))throw std::runtime_error("runtime PBR fields");
                viewportalpha::Mode mode=viewportalpha::Mode::Opaque;const auto modeName=hasAlphaMode?pbr.at("alphaMode").get<std::string>():std::string("OPAQUE");if(!viewportalpha::parse(modeName,mode)||((runtime&&!editorPBR)&&mode!=viewportalpha::Mode::Opaque)||(mode!=viewportalpha::Mode::Opaque&&!hasBaseColorTexture)||(hasAlphaCutoff&&(mode!=viewportalpha::Mode::Mask||!std::isfinite(pbr.at("alphaCutoff").get<double>())||pbr.at("alphaCutoff").get<double>()<0||pbr.at("alphaCutoff").get<double>()>1)))throw std::runtime_error("runtime PBR alpha fields");}
        }
        const size_t stride=hasTexture?11u:hasPBR?9u:6u;
        const auto &encoded = entry.at("vertices").get_ref<const std::string &>();
        if (runtime||editorPBR&&hasPBR) {
            if(encoded.size()%4)throw std::runtime_error("runtime base64 length");
            size_t padding=0;
            for(size_t i=0;i<encoded.size();++i){
                const unsigned char c=encoded[i];
                if(c=='='){if(++padding>2 || i<encoded.size()-2)throw std::runtime_error("runtime base64 padding");}
                else if(padding || !((c>='A'&&c<='Z')||(c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='+'||c=='/'))throw std::runtime_error("runtime base64 character");
            }
        }
        if (encoded.empty()) {if(runtime)throw std::runtime_error("runtime empty resource");continue;}
        DWORD bytes = 0;
        if (!CryptStringToBinaryA(encoded.data(), DWORD(encoded.size()), CRYPT_STRING_BASE64, nullptr, &bytes, nullptr, nullptr) ||
            !bytes || bytes % (stride*4) || (decoded += bytes) > (runtime ? (48u<<20) : MessageBytes))
            throw std::runtime_error("mesh size");
        checkBudget(decoded);
        Part part{entry.at("id").get<std::string>(), std::vector<float>(bytes / sizeof(float))};
        if (!CryptStringToBinaryA(encoded.data(), DWORD(encoded.size()), CRYPT_STRING_BASE64,
                reinterpret_cast<BYTE *>(part.vertices.data()), &bytes, nullptr, nullptr))
            throw std::runtime_error("mesh encoding");
        for (float v : part.vertices) if (!std::isfinite(v)) throw std::runtime_error("mesh vertex");
        const size_t vertexCount=part.vertices.size()/stride;
        part.pbr=hasPBR;
        if(hasPBR){const auto &pbr=entry.at("pbr");part.roughness=pbr.at("roughness").get<float>();part.metalness=pbr.at("metalness").get<float>();if(!std::isfinite(part.roughness)||part.roughness<0||part.roughness>1||!std::isfinite(part.metalness)||part.metalness<0||part.metalness>1)throw std::runtime_error("runtime PBR range");if(pbr.contains("alphaMode")){const auto mode=pbr.at("alphaMode").get<std::string>();if(!viewportalpha::parse(mode,part.alphaMode))throw std::runtime_error("runtime PBR alpha mode");}part.alphaCutoff=pbr.contains("alphaCutoff")?viewportalpha::cutoff(pbr.at("alphaCutoff").get<float>()):.5f;}
        if(hasTexture){
            auto resolve=[&](const char *field,std::string &textureID,std::shared_ptr<const RuntimeTextureData> &texture){
                if(!entry.at("pbr").contains(field))return;
                textureID=entry.at("pbr").at(field).get<std::string>();const auto found=textures.find(textureID);
                if(found==textures.end())throw std::runtime_error("runtime texture reference");texture=found->second;
            };
            resolve("baseColorTextureId",part.textureID,part.texture);
            resolve("normalTextureId",part.normalTextureID,part.normalTexture);
            resolve("metalRoughnessTextureId",part.metalRoughnessTextureID,part.metalRoughnessTexture);
        }
        size_t drawCount=vertexCount;
        if(hasIndices){
            const auto &encodedIndices=entry.at("indices").get_ref<const std::string &>();
            if(encodedIndices.empty()||encodedIndices.size()%4)throw std::runtime_error("runtime index base64 length");
            size_t padding=0;
            for(size_t i=0;i<encodedIndices.size();++i){const unsigned char c=encodedIndices[i];if(c=='='){if(++padding>2||i<encodedIndices.size()-2)throw std::runtime_error("runtime index base64 padding");}else if(padding||!((c>='A'&&c<='Z')||(c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='+'||c=='/'))throw std::runtime_error("runtime index base64 character");}
            DWORD indexBytes=0;
            if(!CryptStringToBinaryA(encodedIndices.data(),DWORD(encodedIndices.size()),CRYPT_STRING_BASE64,nullptr,&indexBytes,nullptr,nullptr)||!indexBytes||indexBytes%12||(decoded+=indexBytes)>(runtime?(48u<<20):MessageBytes))throw std::runtime_error("runtime index size");
            checkBudget(decoded);part.indices.resize(indexBytes/sizeof(uint32_t));
            if(!CryptStringToBinaryA(encodedIndices.data(),DWORD(encodedIndices.size()),CRYPT_STRING_BASE64,reinterpret_cast<BYTE *>(part.indices.data()),&indexBytes,nullptr,nullptr))throw std::runtime_error("runtime index encoding");
            drawCount=part.indices.size();for(uint32_t index:part.indices)if(index>=vertexCount)throw std::runtime_error("runtime index range");
        }else if(vertexCount%3)throw std::runtime_error("mesh triangle count");
        if(runtime||editorPBR){
            if((runtimeVertices+=vertexCount)>runtimecatalog::MaxVertices||(runtimeDrawElements+=drawCount)>runtimecatalog::MaxVertices)throw std::runtime_error("runtime geometry budget");
        }
        packet.parts.push_back(std::move(part));
    }
    packet.data.erase("parts");
    return packet;
}
HANDLE duplicate(HANDLE handle) {
    HANDLE result = nullptr;
    if (!handle || handle == INVALID_HANDLE_VALUE ||
        !DuplicateHandle(GetCurrentProcess(), handle, GetCurrentProcess(), &result, 0, FALSE, DUPLICATE_SAME_ACCESS))
        return nullptr;
    return result;
}
}

struct Transport::State : std::enable_shared_from_this<Transport::State> {
    struct In { Packet packet; size_t bytes; };
    struct Out { Json data; size_t bytes; bool bare = false; };
    struct Worker { std::shared_ptr<State> state; int kind; };
    std::mutex mutex;
    std::condition_variable changed, done;
    std::deque<In> inbox;
    std::deque<Out> outbox;
    HWND window = nullptr;
    HANDLE input = nullptr, output = nullptr;
    std::array<HANDLE, 3> threads{};
    std::string role, session;
    size_t rxCount = 0, rxBytes = 0, txCount = 0, txBytes = 0;
    uint64_t txSeq = 0, rxSeq = 0, nonce = 0;
    uint64_t lastPingSent = 0, lastPong = 0;
    bool welcomed = false, failed = false, closing = false, cancelled = false, writerDone = false, launchComplete = false;
    bool quitting = false, quitNotified = false;
    bool writing = false, partial = false;
    ULONGLONG started = GetTickCount64(), lastReceive = started, lastPing = started;
    ULONGLONG writeProgress = started, readProgress = started;
    ULONGLONG quitStarted = 0;

    ~State() {
        for (auto h : threads) if (h) CloseHandle(h);
        if (input) CloseHandle(input);
        if (output) CloseHandle(output);
    }
    void wake() { if (window) PostMessageW(window, HostMessage, 0, 0); }
    void cancelIO() {
        std::lock_guard lock(mutex);
        for (int i : {0, 1}) if (threads[i]) CancelSynchronousIo(threads[i]);
        changed.notify_all();
    }
    void quitCompleteLocked() {
        closing = cancelled = true;
        if (!quitNotified && window) PostMessageW(window, HostQuitMessage, 0, 0);
        quitNotified = true; changed.notify_all(); done.notify_all();
    }
    void fail(const std::string &message) {
        {
            std::lock_guard lock(mutex);
            if (failed || closing || cancelled) return;
            if (quitting) quitCompleteLocked();
            else {
            failed = cancelled = true;
            for (const auto &entry : inbox) { --rxCount; rxBytes -= entry.bytes; }
            inbox.clear(); outbox.clear(); txCount = txBytes = 0;
            inbox.push_back({Packet{Json{{"type", "connectionError"}, {"message", message}}, {}}, 0});
            inbox.push_back({Packet{Json{{"type", "closed"}}, {}}, 0});
            wake(); changed.notify_all(); done.notify_all();
            }
        }
        cancelIO();
    }
    bool enqueue(Json data, bool bare = false, bool quit = false) {
        std::string error;
        {
            std::lock_guard lock(mutex);
            if (failed || closing || cancelled || writerDone || quitting) return false;
            try {
                if (!data.is_object() || data.contains("ipc")) throw std::runtime_error("request metadata");
                if (!bare) {
                    if (txSeq == MaxInteger) throw std::runtime_error("sequence exhausted");
                    data["ipc"] = {{"session", std::string(26, 'X')}, {"seq", ++txSeq}};
                }
                const auto bytes = wireSize(data, RequestBytes) + 1;
                if (bytes > RequestBytes + 1 || txCount >= PendingMessages || bytes > SendBytes - txBytes)
                    throw std::runtime_error("request queue");
                ++txCount; txBytes += bytes;
                outbox.push_back({std::move(data), bytes, bare}); changed.notify_one();
                if (quit) { quitting = true; quitStarted = GetTickCount64(); }
                return true;
            } catch (...) { error = "호스트로 보낼 메시지 또는 대기열 한도를 넘었습니다. 프로그램을 다시 시작하세요."; }
        }
        fail(error); return false;
    }
    void welcome(const Json &data) {
        keys(data, {"type", "protocol", "version", "role", "session", "features", "limits"});
        if (data.at("protocol") != "vibereal.desktop" || integer(data.at("version")) != 1 || data.at("role") != role)
            throw std::runtime_error("protocol");
        auto id = data.at("session").get<std::string>();
        if (id.size() != 26 || !std::all_of(id.begin(), id.end(), [](unsigned char c) {
            return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9');
        })) throw std::runtime_error("session");
        const auto &features = data.at("features");
        if (!features.is_array() || features.size() > 32) throw std::runtime_error("features");
        std::set<std::string> supplied;
        for (const auto &feature : features) {
            auto name = feature.get<std::string>();
            if (name.empty() || name.size() > 64 || !ascii(name) || !supplied.insert(name).second)
                throw std::runtime_error("feature");
        }
        for (const auto &feature : Features) if (!supplied.count(feature.get<std::string>())) throw std::runtime_error("required feature");
        const auto &limits = data.at("limits");
        if (!limits.is_object() || limits.size() != Limits.size()) throw std::runtime_error("limits");
        for (auto it = Limits.begin(); it != Limits.end(); ++it)
            if (!limits.contains(it.key()) || integer(limits.at(it.key())) != integer(it.value())) throw std::runtime_error("limit");
        std::lock_guard lock(mutex);
        if (welcomed) throw std::runtime_error("duplicate welcome");
        session = std::move(id); welcomed = true; lastReceive = lastPing = GetTickCount64(); changed.notify_all();
    }
    void accept(const std::string &line) {
        auto data = parse(line);
        for (auto it = data.begin(); it != data.end(); ++it)
            if ((it.key() != "type" && !_stricmp(it.key().c_str(), "type")) ||
                (it.key() != "ipc" && !_stricmp(it.key().c_str(), "ipc")))
                throw std::runtime_error("metadata case");
        const auto type = data.at("type").get<std::string>();
        bool ready;
        { std::lock_guard lock(mutex); ready = welcomed; }
        if (!ready) {
            if (type == "connectionError" && !data.contains("ipc")) {
                auto message = data.at("message").get<std::string>();
                if (message.empty() || message.size() > 4096) throw std::runtime_error("error message");
                fail(message); return;
            }
            if (type != "welcome") throw std::runtime_error("welcome expected");
            welcome(data); return;
        }
        if (type == "welcome" || type == "hello") throw std::runtime_error("duplicate handshake");
        const auto &ipc = data.at("ipc"); keys(ipc, {"session", "seq"});
        const auto seq = integer(ipc.at("seq"));
        {
            std::lock_guard lock(mutex);
            if (ipc.at("session") != session || seq <= rxSeq) throw std::runtime_error("session order");
            rxSeq = seq;
        }
        data.erase("ipc");
        if (type == "connectionError") {
            auto message = data.at("message").get<std::string>();
            if (message.empty() || message.size() > 4096) throw std::runtime_error("error message");
            fail(message); return;
        }
        if (type == "pong") {
            keys(data, {"type", "nonce"});
            auto value = integer(data.at("nonce"));
            std::lock_guard lock(mutex);
            if (value > lastPingSent || value <= lastPong) throw std::runtime_error("unsent or repeated ping");
            lastPong = value;
            lastReceive = GetTickCount64(); return;
        }
        if (type != "state" && type != "mesh" && type != "frame" && type != "notice" && type != "document" && type != "prefabPrompt" && type != "runtimePrepare" && type != "runtimeCancel" && type != "gameUIPreview" && type != "gameUIImage" && type != "runtimeUIAck")
            throw std::runtime_error("unknown host message");
        size_t decoded = 0;
        auto packet = decode(std::move(data), decoded, [&](size_t extra) {
            std::lock_guard lock(mutex);
            if (line.size() + 1 + extra > PendingBytes - rxBytes)
                throw std::length_error("decoded queue budget");
        });
        const size_t bytes = line.size() + 1 + decoded;
        bool overflow = false;
        {
            std::lock_guard lock(mutex);
            if (cancelled) return;
            if (type == "frame" && !inbox.empty() && inbox.back().packet.data.value("type", "") == "frame") {
                --rxCount; rxBytes -= inbox.back().bytes; inbox.pop_back();
            }
            if (rxCount >= PendingMessages || bytes > PendingBytes - rxBytes) overflow = true;
            else {
                const bool notify = inbox.empty();
                ++rxCount; rxBytes += bytes; inbox.push_back({std::move(packet), bytes});
                lastReceive = GetTickCount64(); if (notify) wake();
            }
        }
        if (overflow) fail("호스트 응답 대기열 한도를 넘었습니다. 프로그램을 다시 시작하세요.");
    }
    void read() {
        char block[65536]; std::string pending;
        for (;;) {
            { std::lock_guard lock(mutex); if (cancelled) return; }
#ifdef VIBEREAL_TRANSPORT_TEST
            pauseBeforeIO(0);
#endif
            DWORD got = 0;
            if (!ReadFile(input, block, sizeof(block), &got, nullptr) || !got) {
                fail(pending.empty() ? "호스트 연결이 끊겼습니다. 프로그램을 다시 시작하세요." : "호스트가 완성하지 않은 메시지를 남기고 연결을 닫았습니다.");
                return;
            }
            size_t start = 0;
            while (start < got) {
                const char *end = static_cast<const char *>(memchr(block + start, '\n', got - start));
                const size_t count = end ? size_t(end - block - start) : got - start;
                if (count > MessageBytes - pending.size()) { fail("호스트 메시지가 64 MiB 한도를 넘었습니다."); return; }
                pending.append(block + start, count);
                { std::lock_guard lock(mutex); partial = true; readProgress = GetTickCount64(); if (cancelled) return; }
                if (!end) break;
                try { accept(pending); }
                catch (const std::length_error &) { fail("디코딩할 호스트 메시지가 수신 대기열의 메모리 한도를 넘었습니다."); return; }
                catch (...) { fail("호스트 통신의 버전·기능·메시지 형식 또는 순서가 맞지 않습니다. 프로그램을 다시 설치하거나 시작하세요."); return; }
                pending.clear();
                { std::lock_guard lock(mutex); partial = false; if (cancelled) return; }
                start += count + 1;
            }
        }
    }
    void write() {
        for (;;) {
            Out item;
            {
                std::unique_lock lock(mutex);
                changed.wait(lock, [&] { return cancelled || (closing && outbox.empty()) || (!outbox.empty() && (welcomed || outbox.front().bare)); });
                if (cancelled || outbox.empty()) break;
                item = std::move(outbox.front()); outbox.pop_front();
                if (!item.bare) item.data["ipc"]["session"] = session;
                if (item.data.value("type", "") == "ping") lastPingSent = integer(item.data.at("nonce"));
                writing = true; writeProgress = GetTickCount64();
            }
            bool ok = false;
            try {
                std::string line = item.data.dump() + '\n';
                if (line.size() != item.bytes) throw std::runtime_error("wire size");
                size_t offset = 0;
                while (offset < line.size()) {
                    { std::lock_guard lock(mutex); if (cancelled) break; }
#ifdef VIBEREAL_TRANSPORT_TEST
                    if (line.size() > (1u << 20)) pauseBeforeIO(1);
#endif
                    DWORD wrote = 0;
                    if (!WriteFile(output, line.data() + offset, DWORD(std::min<size_t>(65536, line.size() - offset)), &wrote, nullptr) || !wrote) break;
                    offset += wrote;
                    { std::lock_guard lock(mutex); writeProgress = GetTickCount64(); }
                }
                ok = offset == line.size();
            } catch (...) {}
            {
                std::lock_guard lock(mutex);
                writing = false;
                if (!failed) { --txCount; txBytes -= item.bytes; }
            }
            if (!ok) { fail("호스트로 메시지를 보낼 수 없습니다. 프로그램을 다시 시작하세요."); break; }
        }
        std::lock_guard lock(mutex); writerDone = true; done.notify_all();
    }
    void reap() {
        // Cancellation can land between a worker's state check and its next
        // synchronous call. Keep cancelling until both workers have exited.
        // This runs on the watcher, never the main UI thread.
        for (;;) {
            bool exited;
            {
                std::lock_guard lock(mutex);
                exited = launchComplete;
                for (int i : {0,1}) if (threads[i] && WaitForSingleObject(threads[i],0) != WAIT_OBJECT_0) {
                    CancelSynchronousIo(threads[i]); exited = false;
                }
                changed.notify_all();
            }
            if (exited) return;
            Sleep(10);
        }
    }
    void watch() {
        for (;;) {
            Sleep(100);
            std::string error; uint64_t ping = 0; bool reap = false;
            {
                std::lock_guard lock(mutex);
                if (quitting && !cancelled && GetTickCount64() - quitStarted >= WriteTimeoutMs) quitCompleteLocked();
                if (cancelled) reap = true;
                else if (closing) continue;
                const auto now = GetTickCount64();
                if (reap) {}
                else if (!welcomed && now - started >= HandshakeMs) error = "5초 안에 호스트의 버전 확인을 마치지 못했습니다. 프로그램을 다시 시작하세요.";
                else if (welcomed && now - lastReceive >= TimeoutMs) error = "호스트가 10초 동안 응답하지 않았습니다. 프로그램을 다시 시작하세요.";
                else if ((writing && now - writeProgress >= WriteTimeoutMs) || (partial && now - readProgress >= WriteTimeoutMs))
                    error = "호스트 메시지 전송이 5초 동안 진행되지 않았습니다. 프로그램을 다시 시작하세요.";
                else if (welcomed && now - lastPing >= HeartbeatMs) {
                    if (nonce == MaxInteger) error = "호스트 생존 확인 번호를 모두 사용했습니다. 프로그램을 다시 시작하세요.";
                    else { ping = ++nonce; lastPing = now; }
                }
            }
            if (reap) return;
            if (!error.empty()) { fail(error); continue; }
            if (ping) enqueue(Json{{"type", "ping"}, {"nonce", ping}});
        }
    }
    static DWORD WINAPI worker(void *context) {
#ifdef VIBEREAL_TRANSPORT_TEST
        struct Done { ~Done() { --workerCount; } } done;
#endif
        std::unique_ptr<Worker> job(static_cast<Worker *>(context));
        auto owner = job->state; const auto kind = job->kind; job.reset();
        try { if (kind == 0) owner->read(); else if (kind == 1) owner->write(); else owner->watch(); }
        catch (...) { owner->fail("호스트 통신을 계속할 수 없습니다. 프로그램을 다시 시작하세요."); }
        if (kind == 2) owner->reap();
        return 0;
    }
    bool launch(int kind) {
#ifdef VIBEREAL_TRANSPORT_TEST
        if (failLaunch == kind) return false;
#endif
        auto job = std::make_unique<Worker>(Worker{shared_from_this(), kind});
        HANDLE thread = CreateThread(nullptr, 0, worker, job.get(), CREATE_SUSPENDED, nullptr);
        if (!thread) return false;
        job.release();
#ifdef VIBEREAL_TRANSPORT_TEST
        ++workerCount;
#endif
        { std::lock_guard lock(mutex); threads[kind] = thread; }
        ResumeThread(thread); return true;
    }
};

Transport::~Transport() { finish(); }
void Transport::start(HWND window, const std::string &role) {
    finish();
    state = std::make_shared<State>(); auto s = state;
    s->window = window; s->role = role;
    s->input = duplicate(GetStdHandle(STD_INPUT_HANDLE)); s->output = duplicate(GetStdHandle(STD_OUTPUT_HANDLE));
    if (!s->input || !s->output || (role != "editor" && role != "player")) { s->fail("호스트 통신 연결을 열 수 없습니다."); return; }
    s->enqueue(Json{{"type", "hello"}, {"protocol", "vibereal.desktop"}, {"minVersion", 1}, {"maxVersion", 1}, {"role", role}, {"features", Features}}, true);
    bool ok = false;
    try {
        ok = s->launch(2); // The reaper exists before either I/O worker.
        if (ok) ok = s->launch(0);
        if (ok) ok = s->launch(1);
    } catch (...) { ok = false; }
    { std::lock_guard lock(s->mutex); s->launchComplete = true; }
    if (!ok) s->fail("호스트 통신 작업을 시작할 수 없습니다.");
}
void Transport::send(Json data) { if (state) state->enqueue(std::move(data)); }
bool Transport::requestQuit() {
    auto s = state; if (!s) return true;
    {
        std::lock_guard lock(s->mutex);
        if (s->cancelled || s->failed || s->writerDone) return true;
        if (s->quitting) return false;
    }
    return !s->enqueue(Json{{"type", "quit"}}, false, true);
}
PacketBatch Transport::receive() {
    PacketBatch batch; auto s = state; if (!s) return batch;
    size_t bytes = 0, count = 0;
    {
        std::lock_guard lock(s->mutex);
        while (!s->inbox.empty() && batch.packets.size() < 8 && (bytes < (4u << 20) || batch.packets.empty())) {
            auto item = std::move(s->inbox.front()); s->inbox.pop_front();
            if (item.bytes) { bytes += item.bytes; ++count; }
            batch.packets.push_back(std::move(item.packet));
        }
    }
    batch.release = [s, count, bytes] {
        std::lock_guard lock(s->mutex);
        s->rxCount -= count; s->rxBytes -= bytes;
        if (!s->inbox.empty()) s->wake();
    };
    return batch;
}
void Transport::finish() {
    auto s = std::exchange(state, {}); if (!s) return;
    {
        std::lock_guard lock(s->mutex);
        s->closing = true; s->window = nullptr; s->changed.notify_all();
        s->cancelled = true;
    }
    s->cancelIO();
    // Workers hold shared state until cancelled I/O returns; no UI-thread join
    // and no transport/window access after this object's lifetime.
}
#ifdef VIBEREAL_TRANSPORT_TEST
void Transport::testPauseBeforeIO(bool writing,HANDLE entered,HANDLE resume) {
    pauseEntered = entered; pauseResume = resume; pauseKind = writing ? 1 : 0;
}
void Transport::testFailLaunch(int kind) { failLaunch = kind; }
unsigned Transport::testWorkers() { return workerCount; }
#endif
