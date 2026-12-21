#include "kp_abi.h"
#include "lua.h"
#include "lualib.h"
#include "luacode.h"
#include "Luau/Parser.h"
// The VM's own headers: a snapshot reads a closure's prototype and upvalues
// (Closure, Proto, UpVal) and a restore builds them again.
#include "lstate.h"
#include "lobject.h"
#include "lfunc.h"
#include "lgc.h"
#include "lmem.h"
#include "ldo.h"

#include <algorithm>
#include <atomic>
#include <chrono>
#include <cctype>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <map>
#include <set>
#include <string>
#include <vector>

#include <mutex>
#include <condition_variable>
#include <unistd.h>

namespace {

struct JsonVal {
    enum Kind { JNull, JBool, JNum, JStr, JArr, JObj };
    Kind kind = JNull;
    bool b = false;
    double n = 0.0;
    std::string s;
    std::vector<JsonVal> arr;
    std::map<std::string, JsonVal> obj;

    static JsonVal make_null() { return JsonVal{}; }
    static JsonVal make_bool(bool v) { JsonVal x; x.kind = JBool; x.b = v; return x; }
    static JsonVal make_num(double v) { JsonVal x; x.kind = JNum; x.n = v; return x; }
    static JsonVal make_str(std::string v) { JsonVal x; x.kind = JStr; x.s = std::move(v); return x; }
    static JsonVal make_arr() { JsonVal x; x.kind = JArr; return x; }
    static JsonVal make_obj() { JsonVal x; x.kind = JObj; return x; }

    const JsonVal* get(const std::string& k) const {
        if (kind != JObj) return nullptr;
        auto it = obj.find(k);
        return it == obj.end() ? nullptr : &it->second;
    }
    std::string as_str(const std::string& def = "") const {
        return kind == JStr ? s : def;
    }
    double as_num(double def = 0.0) const {
        return kind == JNum ? n : def;
    }
    bool as_bool(bool def = false) const {
        return kind == JBool ? b : def;
    }
};

void escape_json_str(const std::string& in, std::string& out) {
    out.push_back('"');
    for (unsigned char c : in) {
        switch (c) {
            case '"': out += "\\\""; break;
            case '\\': out += "\\\\"; break;
            case '\b': out += "\\b"; break;
            case '\f': out += "\\f"; break;
            case '\n': out += "\\n"; break;
            case '\r': out += "\\r"; break;
            case '\t': out += "\\t"; break;
            default:
                if (c < 0x20) {
                    char buf[8];
                    std::snprintf(buf, sizeof(buf), "\\u%04x", c);
                    out += buf;
                } else {
                    out.push_back(static_cast<char>(c));
                }
        }
    }
    out.push_back('"');
}

void dump_json_into(const JsonVal& v, std::string& out) {
    switch (v.kind) {
        case JsonVal::JNull:
            out += "null";
            break;
        case JsonVal::JBool:
            out += (v.b ? "true" : "false");
            break;
        case JsonVal::JNum: {
            if (v.n != v.n || v.n == 1.0/0.0 || v.n == -1.0/0.0) {
                out += "null";
            } else {
                char buf[64];
                double intpart;
                if (std::modf(v.n, &intpart) == 0.0 && v.n >= -9e15 && v.n <= 9e15) {
                    std::snprintf(buf, sizeof(buf), "%.0f", v.n);
                } else {
                    std::snprintf(buf, sizeof(buf), "%.17g", v.n);
                }
                out += buf;
            }
            break;
        }
        case JsonVal::JStr:
            escape_json_str(v.s, out);
            break;
        case JsonVal::JArr:
            out.push_back('[');
            for (size_t i = 0; i < v.arr.size(); ++i) {
                if (i > 0) out.push_back(',');
                dump_json_into(v.arr[i], out);
            }
            out.push_back(']');
            break;
        case JsonVal::JObj:
            out.push_back('{');
            bool first = true;
            for (const auto& kv : v.obj) {
                if (!first) out.push_back(',');
                first = false;
                escape_json_str(kv.first, out);
                out.push_back(':');
                dump_json_into(kv.second, out);
            }
            out.push_back('}');
            break;
    }
}

std::string dump_json(const JsonVal& v) {
    std::string out;
    dump_json_into(v, out);
    return out;
}

class JsonParser {
public:
    explicit JsonParser(std::string s) : src_(std::move(s)), pos_(0) {}
    bool parse(JsonVal& out) {
        skip_ws();
        if (!parse_value(out)) return false;
        skip_ws();
        return pos_ == src_.size();
    }

    // The cursor: a reader that walks the text a value at a time and builds
    // no tree of what it passes (a restore's bindings, SnapReader).
    size_t pos() const { return pos_; }
    void seek(size_t at) { pos_ = at; }
    char peek() {
        skip_ws();
        return pos_ < src_.size() ? src_[pos_] : '\0';
    }
    bool eat(char c) {
        if (peek() != c) return false;
        ++pos_;
        return true;
    }
    bool string(std::string& out) {
        skip_ws();
        return parse_string(out);
    }
    // key reads a member's key and its colon.
    bool key(std::string& out) { return string(out) && eat(':'); }
    bool value(JsonVal& out) { return parse_value(out); }
    // skip passes one value as parse_value would read it, building nothing.
    bool skip() {
        char c = peek();
        if (c == '[' || c == '{') {
            char close = c == '[' ? ']' : '}';
            ++pos_;
            if (eat(close)) return true;
            for (;;) {
                if (c == '{') {
                    std::string k;
                    if (!key(k)) return false;
                }
                if (!skip()) return false;
                if (eat(close)) return true;
                if (!eat(',')) return false;
            }
        }
        if (c == '"') {
            std::string s;
            return parse_string(s);
        }
        JsonVal v;
        return parse_value(v);
    }
    // whole says the text is one value and nothing after it, as parse
    // would read it, building nothing.
    bool whole() {
        size_t at = pos_;
        pos_ = 0;
        bool ok = skip() && peek() == '\0' && pos_ == src_.size();
        pos_ = at;
        return ok;
    }
private:
    std::string src_;
    size_t pos_;

    void skip_ws() {
        while (pos_ < src_.size() && std::isspace(static_cast<unsigned char>(src_[pos_]))) {
            ++pos_;
        }
    }
    bool parse_value(JsonVal& out) {
        skip_ws();
        if (pos_ >= src_.size()) return false;
        char c = src_[pos_];
        if (c == 'n') return parse_lit("null", JsonVal::make_null(), out);
        if (c == 't') return parse_lit("true", JsonVal::make_bool(true), out);
        if (c == 'f') return parse_lit("false", JsonVal::make_bool(false), out);
        if (c == '"') {
            std::string s;
            if (!parse_string(s)) return false;
            out = JsonVal::make_str(std::move(s));
            return true;
        }
        if (c == '[') return parse_array(out);
        if (c == '{') return parse_object(out);
        if (c == '-' || std::isdigit(static_cast<unsigned char>(c))) return parse_number(out);
        return false;
    }
    bool parse_lit(const char* lit, JsonVal val, JsonVal& out) {
        size_t len = std::strlen(lit);
        if (src_.compare(pos_, len, lit) == 0) {
            pos_ += len;
            out = std::move(val);
            return true;
        }
        return false;
    }
    bool parse_string(std::string& out) {
        if (pos_ >= src_.size() || src_[pos_] != '"') return false;
        ++pos_;
        out.clear();
        while (pos_ < src_.size()) {
            char c = src_[pos_++];
            if (c == '"') return true;
            if (c == '\\') {
                if (pos_ >= src_.size()) return false;
                char esc = src_[pos_++];
                switch (esc) {
                    case '"': out.push_back('"'); break;
                    case '\\': out.push_back('\\'); break;
                    case '/': out.push_back('/'); break;
                    case 'b': out.push_back('\b'); break;
                    case 'f': out.push_back('\f'); break;
                    case 'n': out.push_back('\n'); break;
                    case 'r': out.push_back('\r'); break;
                    case 't': out.push_back('\t'); break;
                    case 'u': {
                        if (pos_ + 4 > src_.size()) return false;
                        unsigned int cp = 0;
                        for (int i = 0; i < 4; ++i) {
                            char h = src_[pos_++];
                            cp <<= 4;
                            if (h >= '0' && h <= '9') cp |= (h - '0');
                            else if (h >= 'a' && h <= 'f') cp |= (h - 'a' + 10);
                            else if (h >= 'A' && h <= 'F') cp |= (h - 'A' + 10);
                            else return false;
                        }
                        // A high surrogate followed by an escaped low one is one code point.
                        if (cp >= 0xD800 && cp <= 0xDBFF && pos_ + 6 <= src_.size() && src_[pos_] == '\\' && src_[pos_ + 1] == 'u') {
                            unsigned int lo = 0;
                            bool hex = true;
                            for (int i = 2; i < 6; ++i) {
                                char h = src_[pos_ + i];
                                lo <<= 4;
                                if (h >= '0' && h <= '9') lo |= (h - '0');
                                else if (h >= 'a' && h <= 'f') lo |= (h - 'a' + 10);
                                else if (h >= 'A' && h <= 'F') lo |= (h - 'A' + 10);
                                else hex = false;
                            }
                            if (hex && lo >= 0xDC00 && lo <= 0xDFFF) {
                                pos_ += 6;
                                cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00);
                            }
                        }
                        if (cp >= 0x10000) {
                            out.push_back(static_cast<char>(0xF0 | (cp >> 18)));
                            out.push_back(static_cast<char>(0x80 | ((cp >> 12) & 0x3F)));
                            out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
                            out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
                        } else if (cp < 0x80) {
                            out.push_back(static_cast<char>(cp));
                        } else if (cp < 0x800) {
                            out.push_back(static_cast<char>(0xC0 | (cp >> 6)));
                            out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
                        } else {
                            out.push_back(static_cast<char>(0xE0 | (cp >> 12)));
                            out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
                            out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
                        }
                        break;
                    }
                    default: return false;
                }
            } else {
                out.push_back(c);
            }
        }
        return false;
    }
    bool parse_number(JsonVal& out) {
        size_t start = pos_;
        if (src_[pos_] == '-') ++pos_;
        while (pos_ < src_.size() && std::isdigit(static_cast<unsigned char>(src_[pos_]))) ++pos_;
        if (pos_ < src_.size() && src_[pos_] == '.') {
            ++pos_;
            while (pos_ < src_.size() && std::isdigit(static_cast<unsigned char>(src_[pos_]))) ++pos_;
        }
        if (pos_ < src_.size() && (src_[pos_] == 'e' || src_[pos_] == 'E')) {
            ++pos_;
            if (pos_ < src_.size() && (src_[pos_] == '+' || src_[pos_] == '-')) ++pos_;
            while (pos_ < src_.size() && std::isdigit(static_cast<unsigned char>(src_[pos_]))) ++pos_;
        }
        double v = std::strtod(src_.substr(start, pos_ - start).c_str(), nullptr);
        out = JsonVal::make_num(v);
        return true;
    }
    bool parse_array(JsonVal& out) {
        ++pos_;
        out = JsonVal::make_arr();
        skip_ws();
        if (pos_ < src_.size() && src_[pos_] == ']') { ++pos_; return true; }
        while (pos_ < src_.size()) {
            JsonVal elem;
            if (!parse_value(elem)) return false;
            out.arr.push_back(std::move(elem));
            skip_ws();
            if (pos_ < src_.size() && src_[pos_] == ']') { ++pos_; return true; }
            if (pos_ >= src_.size() || src_[pos_] != ',') return false;
            ++pos_;
        }
        return false;
    }
    bool parse_object(JsonVal& out) {
        ++pos_;
        out = JsonVal::make_obj();
        skip_ws();
        if (pos_ < src_.size() && src_[pos_] == '}') { ++pos_; return true; }
        while (pos_ < src_.size()) {
            skip_ws();
            std::string key;
            if (!parse_string(key)) return false;
            skip_ws();
            if (pos_ >= src_.size() || src_[pos_] != ':') return false;
            ++pos_;
            JsonVal val;
            if (!parse_value(val)) return false;
            out.obj[std::move(key)] = std::move(val);
            skip_ws();
            if (pos_ < src_.size() && src_[pos_] == '}') { ++pos_; return true; }
            if (pos_ >= src_.size() || src_[pos_] != ',') return false;
            ++pos_;
        }
        return false;
    }
};

char* alloc_c_str(const std::string& s) {
    char* p = static_cast<char*>(std::malloc(s.size() + 1));
    if (p) {
        std::memcpy(p, s.data(), s.size());
        p[s.size()] = '\0';
    }
    return p;
}

void push_json(lua_State* L, const JsonVal& v) {
    switch (v.kind) {
        case JsonVal::JNull:
            lua_pushnil(L);
            break;
        case JsonVal::JBool:
            lua_pushboolean(L, v.b ? 1 : 0);
            break;
        case JsonVal::JNum:
            lua_pushnumber(L, v.n);
            break;
        case JsonVal::JStr:
            lua_pushlstring(L, v.s.data(), v.s.size());
            break;
        case JsonVal::JArr:
            lua_createtable(L, static_cast<int>(v.arr.size()), 0);
            for (size_t i = 0; i < v.arr.size(); ++i) {
                push_json(L, v.arr[i]);
                lua_rawseti(L, -2, static_cast<int>(i + 1));
            }
            break;
        case JsonVal::JObj:
            lua_createtable(L, 0, static_cast<int>(v.obj.size()));
            for (const auto& kv : v.obj) {
                lua_pushlstring(L, kv.first.data(), kv.first.size());
                push_json(L, kv.second);
                lua_rawset(L, -3);
            }
            break;
    }
}

bool lua_to_json(lua_State* L, int idx, JsonVal& out, std::set<const void*>& seen, int depth) {
    if (depth > 32) return false;
    idx = lua_absindex(L, idx);
    int t = lua_type(L, idx);
    switch (t) {
        case LUA_TNIL:
            out = JsonVal::make_null();
            return true;
        case LUA_TBOOLEAN:
            out = JsonVal::make_bool(lua_toboolean(L, idx) != 0);
            return true;
        case LUA_TNUMBER:
            out = JsonVal::make_num(lua_tonumber(L, idx));
            return true;
        case LUA_TSTRING: {
            size_t len = 0;
            const char* s = lua_tolstring(L, idx, &len);
            out = JsonVal::make_str(std::string(s, len));
            return true;
        }
        case LUA_TTABLE: {
            const void* ptr = lua_topointer(L, idx);
            if (seen.count(ptr)) return false;
            seen.insert(ptr);

            int max_idx = 0;
            int count = 0;
            bool is_seq = true;
            lua_pushnil(L);
            while (lua_next(L, idx) != 0) {
                if (lua_type(L, -2) == LUA_TNUMBER) {
                    double k = lua_tonumber(L, -2);
                    double intp = 0;
                    if (std::modf(k, &intp) == 0.0 && k >= 1 && k <= 1e7) {
                        int ik = static_cast<int>(k);
                        if (ik > max_idx) max_idx = ik;
                    } else {
                        is_seq = false;
                    }
                } else {
                    is_seq = false;
                }
                ++count;
                lua_pop(L, 1);
            }

            if (count == 0) {
                // Empty table defaults to empty object unless __array hint, both round-trip cleanly.
                out = JsonVal::make_arr();
                seen.erase(ptr);
                return true;
            }
            if (is_seq && max_idx == count) {
                out = JsonVal::make_arr();
                out.arr.resize(count);
                for (int i = 1; i <= count; ++i) {
                    lua_rawgeti(L, idx, i);
                    JsonVal elem;
                    if (!lua_to_json(L, -1, elem, seen, depth + 1)) {
                        lua_pop(L, 1);
                        seen.erase(ptr);
                        return false;
                    }
                    lua_pop(L, 1);
                    out.arr[i - 1] = std::move(elem);
                }
                seen.erase(ptr);
                return true;
            }
            out = JsonVal::make_obj();
            lua_pushnil(L);
            while (lua_next(L, idx) != 0) {
                std::string k;
                if (lua_type(L, -2) == LUA_TSTRING) {
                    size_t len = 0;
                    const char* ks = lua_tolstring(L, -2, &len);
                    k.assign(ks, len);
                } else if (lua_type(L, -2) == LUA_TNUMBER) {
                    char buf[64];
                    std::snprintf(buf, sizeof(buf), "%.17g", lua_tonumber(L, -2));
                    k = buf;
                } else {
                    lua_pop(L, 2);
                    seen.erase(ptr);
                    return false;
                }
                JsonVal val;
                if (!lua_to_json(L, -1, val, seen, depth + 1)) {
                    lua_pop(L, 2);
                    seen.erase(ptr);
                    return false;
                }
                out.obj[std::move(k)] = std::move(val);
                lua_pop(L, 1);
            }
            seen.erase(ptr);
            return true;
        }
        default:
            // LUA_TFUNCTION, LUA_TUSERDATA, LUA_TTHREAD, etc. cannot serialize.
            return false;
    }
}

// ---------------------------------------------------------------------------
// The json global every cell has: decode and encode, written here against
// the Luau C API. Neither function makes a host call or reads a clock.
//
// json.decode(text) gives the Luau value of one JSON text: object -> table
// with string keys, array -> table with keys 1..n, string, number,
// boolean; JSON null -> nil, so a null array element leaves a hole in the
// table and a null object member is absent. Text that is not one JSON
// value raises a Luau error naming the (0-based) byte offset where parsing
// stopped. Nesting deeper than 128 raises an error, never a crash.
//
// json.encode(value) gives deterministic JSON text: object keys in byte
// order (JsonVal's std::map order, never table order), a table whose keys
// are exactly 1..n as an array, the empty table as {}, an integral number
// with no fraction. NaN, an infinity, a function, a thread, userdata, a
// table with mixed or non-string keys, or a cycle raises an error naming
// what was refused. This strict encoder is separate from lua_to_json
// above, which still serves the frames and tool arguments unchanged: that
// one spells a numeric key as a string, an empty table as [], and NaN as
// null, none of which a cell's json.encode may do.
// ---------------------------------------------------------------------------

bool lua_to_json_strict(lua_State* L, int idx, JsonVal& out, std::set<const void*>& seen, int depth, std::string& why) {
    if (depth > 128) { why = "nesting deeper than 128"; return false; }
    // A level's lua_next keeps a key and a value on the stack while it descends.
    luaL_checkstack(L, 4, "json.encode: the stack cannot grow");
    idx = lua_absindex(L, idx);
    int t = lua_type(L, idx);
    switch (t) {
        case LUA_TNIL:
            out = JsonVal::make_null();
            return true;
        case LUA_TBOOLEAN:
            out = JsonVal::make_bool(lua_toboolean(L, idx) != 0);
            return true;
        case LUA_TNUMBER: {
            double v = lua_tonumber(L, idx);
            if (std::isnan(v)) { why = "NaN is not a JSON number"; return false; }
            if (std::isinf(v)) { why = "an infinity is not a JSON number"; return false; }
            out = JsonVal::make_num(v);
            return true;
        }
        case LUA_TSTRING: {
            size_t len = 0;
            const char* s = lua_tolstring(L, idx, &len);
            out = JsonVal::make_str(std::string(s, len));
            return true;
        }
        case LUA_TTABLE: {
            const void* ptr = lua_topointer(L, idx);
            if (seen.count(ptr)) { why = "a cycle through its tables"; return false; }
            seen.insert(ptr);
            int count = 0;
            int max_idx = 0;
            bool all_int = true;
            bool all_str = true;
            std::string bad_key_type;
            lua_pushnil(L);
            while (lua_next(L, idx) != 0) {
                int kt = lua_type(L, -2);
                if (kt == LUA_TSTRING) {
                    all_int = false;
                } else if (kt == LUA_TNUMBER) {
                    all_str = false;
                    double k = lua_tonumber(L, -2);
                    double intp = 0;
                    if (std::modf(k, &intp) == 0.0 && k >= 1 && k <= 1e7) {
                        int ik = static_cast<int>(k);
                        if (ik > max_idx) max_idx = ik;
                    } else {
                        all_int = false;
                    }
                } else {
                    bad_key_type = luaL_typename(L, -2);
                    all_int = false;
                    all_str = false;
                }
                ++count;
                lua_pop(L, 1);
            }
            if (!bad_key_type.empty()) {
                why = "a " + bad_key_type + " key, not a string";
                seen.erase(ptr);
                return false;
            }
            if (count == 0) {
                out = JsonVal::make_obj();
                seen.erase(ptr);
                return true;
            }
            if (all_int && max_idx == count) {
                out = JsonVal::make_arr();
                out.arr.resize(count);
                for (int i = 1; i <= count; ++i) {
                    lua_rawgeti(L, idx, i);
                    JsonVal elem;
                    if (!lua_to_json_strict(L, -1, elem, seen, depth + 1, why)) {
                        lua_pop(L, 1);
                        seen.erase(ptr);
                        return false;
                    }
                    lua_pop(L, 1);
                    out.arr[i - 1] = std::move(elem);
                }
                seen.erase(ptr);
                return true;
            }
            if (!all_str) {
                why = all_int ? "a table whose numeric keys are not exactly 1..n" : "a table with mixed keys";
                seen.erase(ptr);
                return false;
            }
            out = JsonVal::make_obj();
            lua_pushnil(L);
            while (lua_next(L, idx) != 0) {
                size_t len = 0;
                const char* ks = lua_tolstring(L, -2, &len);
                std::string k(ks, len);
                JsonVal val;
                if (!lua_to_json_strict(L, -1, val, seen, depth + 1, why)) {
                    lua_pop(L, 2);
                    seen.erase(ptr);
                    return false;
                }
                out.obj[std::move(k)] = std::move(val);
                lua_pop(L, 1);
            }
            seen.erase(ptr);
            return true;
        }
        default:
            why = std::string("a ") + luaL_typename(L, idx) + ", not a JSON value";
            return false;
    }
}

int l_json_encode(lua_State* L) {
    if (lua_gettop(L) < 1) luaL_error(L, "json.encode: expected a value, got none");
    JsonVal v;
    std::set<const void*> seen;
    std::string why;
    if (!lua_to_json_strict(L, 1, v, seen, 0, why)) {
        luaL_error(L, "json.encode: refused %s", why.c_str());
    }
    std::string text = dump_json(v);
    lua_pushlstring(L, text.data(), text.size());
    return 1;
}

struct JsonDecodeParser {
    lua_State* L;
    const char* s;
    size_t len;
    size_t pos = 0;

    [[noreturn]] void fail(const char* what) {
        luaL_error(L, "json.decode: invalid JSON at byte offset %zu: %s", pos, what);
    }
    void skip_ws() {
        while (pos < len && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' || s[pos] == '\r')) ++pos;
    }
    static void utf8_encode(std::string& out, unsigned int cp) {
        if (cp < 0x80) out.push_back(static_cast<char>(cp));
        else if (cp < 0x800) {
            out.push_back(static_cast<char>(0xC0 | (cp >> 6)));
            out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
        } else if (cp < 0x10000) {
            out.push_back(static_cast<char>(0xE0 | (cp >> 12)));
            out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
            out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
        } else {
            out.push_back(static_cast<char>(0xF0 | (cp >> 18)));
            out.push_back(static_cast<char>(0x80 | ((cp >> 12) & 0x3F)));
            out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
            out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
        }
    }
    unsigned int hex4() {
        if (pos + 4 > len) fail("a \\u escape needs four hex digits");
        unsigned int cp = 0;
        for (int i = 0; i < 4; ++i) {
            char h = s[pos++];
            cp <<= 4;
            if (h >= '0' && h <= '9') cp |= static_cast<unsigned int>(h - '0');
            else if (h >= 'a' && h <= 'f') cp |= static_cast<unsigned int>(h - 'a' + 10);
            else if (h >= 'A' && h <= 'F') cp |= static_cast<unsigned int>(h - 'A' + 10);
            else fail("a \\u escape needs hex digits");
        }
        return cp;
    }
    void parse_string_raw(std::string& out) {
        // s[pos] == '"' on entry; leaves pos past the closing quote.
        ++pos;
        out.clear();
        while (true) {
            if (pos >= len) fail("an unterminated string");
            unsigned char c = static_cast<unsigned char>(s[pos++]);
            if (c == '"') return;
            if (c < 0x20) fail("a control character in a string");
            if (c != '\\') { out.push_back(static_cast<char>(c)); continue; }
            if (pos >= len) fail("an unterminated escape in a string");
            char e = s[pos++];
            switch (e) {
                case '"': out.push_back('"'); break;
                case '\\': out.push_back('\\'); break;
                case '/': out.push_back('/'); break;
                case 'b': out.push_back('\b'); break;
                case 'f': out.push_back('\f'); break;
                case 'n': out.push_back('\n'); break;
                case 'r': out.push_back('\r'); break;
                case 't': out.push_back('\t'); break;
                case 'u': {
                    unsigned int cp = hex4();
                    if (cp >= 0xD800 && cp <= 0xDBFF) {
                        if (pos + 2 > len || s[pos] != '\\' || s[pos + 1] != 'u') fail("a lone high surrogate in a string");
                        pos += 2;
                        unsigned int lo = hex4();
                        if (lo < 0xDC00 || lo > 0xDFFF) fail("a high surrogate not followed by a low surrogate");
                        cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00);
                    } else if (cp >= 0xDC00 && cp <= 0xDFFF) {
                        fail("a lone low surrogate in a string");
                    }
                    utf8_encode(out, cp);
                    break;
                }
                default: fail("an unknown escape in a string");
            }
        }
    }
    void parse_literal(const char* lit) {
        size_t n = std::strlen(lit);
        if (pos + n > len || std::strncmp(s + pos, lit, n) != 0) fail("an invalid literal");
        pos += n;
    }
    void parse_number() {
        size_t start = pos;
        if (s[pos] == '-') ++pos;
        if (pos >= len) fail("a number with no digits");
        if (s[pos] == '0') {
            ++pos;
        } else if (s[pos] >= '1' && s[pos] <= '9') {
            while (pos < len && s[pos] >= '0' && s[pos] <= '9') ++pos;
        } else {
            fail("a number with no digits");
        }
        if (pos < len && s[pos] == '.') {
            ++pos;
            if (pos >= len || s[pos] < '0' || s[pos] > '9') fail("a fraction with no digits");
            while (pos < len && s[pos] >= '0' && s[pos] <= '9') ++pos;
        }
        if (pos < len && (s[pos] == 'e' || s[pos] == 'E')) {
            ++pos;
            if (pos < len && (s[pos] == '+' || s[pos] == '-')) ++pos;
            if (pos >= len || s[pos] < '0' || s[pos] > '9') fail("an exponent with no digits");
            while (pos < len && s[pos] >= '0' && s[pos] <= '9') ++pos;
        }
        double v = std::strtod(std::string(s + start, pos - start).c_str(), nullptr);
        lua_pushnumber(L, v);
    }
    void parse_value(int depth) {
        // Each level keeps a table and a key on the stack below its value: a C
        // function owns only LUA_MINSTACK slots unless it asks for more.
        luaL_checkstack(L, 4, "json.decode: the stack cannot grow");
        skip_ws();
        if (pos >= len) fail("unexpected end of text");
        char c = s[pos];
        if (c == 'n') { parse_literal("null"); lua_pushnil(L); return; }
        if (c == 't') { parse_literal("true"); lua_pushboolean(L, 1); return; }
        if (c == 'f') { parse_literal("false"); lua_pushboolean(L, 0); return; }
        if (c == '"') {
            std::string out;
            parse_string_raw(out);
            lua_pushlstring(L, out.data(), out.size());
            return;
        }
        if (c == '-' || (c >= '0' && c <= '9')) { parse_number(); return; }
        if (c == '[') {
            if (depth > 128) fail("nesting deeper than 128");
            ++pos;
            lua_createtable(L, 0, 0);
            skip_ws();
            if (pos < len && s[pos] == ']') { ++pos; return; }
            int i = 1;
            while (true) {
                parse_value(depth + 1);
                lua_rawseti(L, -2, i++);
                skip_ws();
                if (pos >= len) fail("an unterminated array");
                if (s[pos] == ']') { ++pos; return; }
                if (s[pos] != ',') fail("expected ',' or ']' in an array");
                ++pos;
            }
        }
        if (c == '{') {
            if (depth > 128) fail("nesting deeper than 128");
            ++pos;
            lua_createtable(L, 0, 0);
            skip_ws();
            if (pos < len && s[pos] == '}') { ++pos; return; }
            while (true) {
                skip_ws();
                if (pos >= len || s[pos] != '"') fail("expected a string key in an object");
                std::string key;
                parse_string_raw(key);
                lua_pushlstring(L, key.data(), key.size());
                skip_ws();
                if (pos >= len || s[pos] != ':') fail("expected ':' after an object key");
                ++pos;
                parse_value(depth + 1);
                lua_rawset(L, -3);
                skip_ws();
                if (pos >= len) fail("an unterminated object");
                if (s[pos] == '}') { ++pos; return; }
                if (s[pos] != ',') fail("expected ',' or '}' in an object");
                ++pos;
            }
        }
        fail("unexpected character");
    }
};

int l_json_decode(lua_State* L) {
    if (lua_type(L, 1) != LUA_TSTRING) {
        luaL_error(L, "json.decode: expected a string, got %s", luaL_typename(L, 1));
    }
    size_t len = 0;
    const char* s = lua_tolstring(L, 1, &len);
    JsonDecodeParser p{L, s, len, 0};
    p.parse_value(0);
    p.skip_ws();
    if (p.pos != p.len) p.fail("text after the JSON value");
    return 1;
}

int l_json_readonly(lua_State* L) {
    const char* key = lua_type(L, 2) == LUA_TSTRING ? lua_tostring(L, 2) : "?";
    luaL_error(L, "json is read-only: cannot set field %s", key ? key : "?");
    return 0;
}

// register_json pushes the protected json table: an empty proxy whose
// reads fall through to the real table and whose every write is refused,
// with its metatable locked, so a cell cannot replace json or its fields.
// (A cell with rawset could still write the proxy; the seal covers the
// ordinary assignment, which is what overwrites it by accident.)
void register_json(lua_State* L) {
    lua_newtable(L); // proxy
    lua_newtable(L); // real
    lua_pushcfunction(L, l_json_decode, "decode");
    lua_setfield(L, -2, "decode");
    lua_pushcfunction(L, l_json_encode, "encode");
    lua_setfield(L, -2, "encode");
    lua_newtable(L); // metatable: proxy, real, metatable
    lua_pushvalue(L, -2);
    lua_setfield(L, -2, "__index");
    lua_pushcfunction(L, l_json_readonly, "__newindex");
    lua_setfield(L, -2, "__newindex");
    lua_pushstring(L, "json is read-only");
    lua_setfield(L, -2, "__metatable");
    lua_remove(L, -2); // proxy, metatable (real lives in __index)
    lua_setmetatable(L, -2);
}

struct ActiveEval {
    std::atomic<bool> cut_requested{false};
    std::atomic<bool> cut_started{false};
    std::atomic<bool> killed{false};
    std::atomic<bool> timed_out{false};
    std::string cut_reason = "waiting";
    std::chrono::steady_clock::time_point deadline;
    bool has_deadline = false;
    std::vector<std::string> logs;
    size_t log_bytes = 0;
    size_t max_output_bytes = 65536;
    int max_call_wait_steps = 2;
    int declared_wait_steps = 0;
    int call_wait_steps = 0;
    int held_steps = 0;
    bool call_handed = false;
};

} // namespace

struct kp_engine {
    kp_tool_cb tool_cb = nullptr;
    kp_free_cb free_cb = nullptr;
    uintptr_t ctx_id = 0;
    JsonVal bindings = JsonVal::make_obj();
    JsonVal last_cut = JsonVal::make_null();
    std::vector<std::string> last_lost;
    std::atomic<ActiveEval*> active{nullptr};
};

namespace {

void interrupt_cb(lua_State* L, int gc) {
    if (gc >= 0) return; // Never yield or raise during GC step.
    auto* engine = static_cast<kp_engine*>(lua_callbacks(L)->userdata);
    if (!engine) return;
    ActiveEval* ev = engine->active.load(std::memory_order_acquire);
    if (!ev) return;

    if (ev->killed.load(std::memory_order_relaxed)) {
        luaL_error(L, "Killed: engine killed");
    }
    if (ev->has_deadline && std::chrono::steady_clock::now() >= ev->deadline) {
        ev->timed_out.store(true, std::memory_order_release);
        luaL_error(L, "TimeoutExceeded: compute budget exceeded");
    }
    if (ev->cut_requested.load(std::memory_order_relaxed)) {
        if (lua_isyieldable(L)) {
            lua_break(L);
        } else {
            luaL_error(L, "__KP_CUT_REQUESTED__");
        }
    }
}

int l_kp_print(lua_State* L) {
    auto* engine = static_cast<kp_engine*>(lua_callbacks(L)->userdata);
    ActiveEval* ev = engine ? engine->active.load(std::memory_order_acquire) : nullptr;
    int n = lua_gettop(L);
    std::string line;
    for (int i = 1; i <= n; ++i) {
        if (i > 1) line.push_back('\t');
        size_t len = 0;
        const char* s = luaL_tolstring(L, i, &len);
        if (s) line.append(s, len);
        lua_pop(L, 1);
    }
    if (ev && ev->log_bytes + line.size() <= ev->max_output_bytes) {
        ev->log_bytes += line.size();
        ev->logs.push_back(std::move(line));
    }
    return 0;
}

int dispatch_tool(lua_State* L, kp_engine* engine, const char* tool_name, int start_async) {
    ActiveEval* ev = engine->active.load(std::memory_order_acquire);
    int nargs = lua_gettop(L);
    std::string args_json = "{}";
    std::set<const void*> seen;
    if (nargs == 1) {
        JsonVal arg;
        if (!lua_to_json(L, 1, arg, seen, 0)) {
            luaL_error(L, "tool argument is not JSON-serializable");
        }
        args_json = dump_json(arg);
    } else if (nargs > 1) {
        JsonVal arr = JsonVal::make_arr();
        for (int i = 1; i <= nargs; ++i) {
            JsonVal item;
            if (!lua_to_json(L, i, item, seen, 0)) {
                luaL_error(L, "tool argument is not JSON-serializable");
            }
            arr.arr.push_back(std::move(item));
        }
        args_json = dump_json(arr);
    }

    char* out_ptr = nullptr;
    int rc = engine->tool_cb(engine->ctx_id, tool_name, args_json.c_str(), start_async, &out_ptr);
    std::string payload;
    if (out_ptr) {
        payload = out_ptr;
        engine->free_cb(out_ptr);
    }
    JsonVal parsed = JsonVal::make_null();
    if (!payload.empty()) {
        JsonParser p(payload);
        p.parse(parsed);
    }

    if (rc == 0) {
        const JsonVal* val = parsed.get("value");
        if (val) push_json(L, *val);
        else lua_pushnil(L);
        return 1;
    }
    if (rc == 1) {
        if (start_async) {
            const JsonVal* h = parsed.get("handle");
            if (h) push_json(L, *h);
            else lua_pushnil(L);
            return 1;
        }
        if (ev) {
            ev->call_wait_steps += 1;
            int need = ev->call_wait_steps > ev->declared_wait_steps ? ev->call_wait_steps : ev->declared_wait_steps;
            ev->held_steps = need > ev->max_call_wait_steps ? ev->max_call_wait_steps : need;
            if (need > ev->max_call_wait_steps) ev->call_handed = true;
            ev->cut_started.store(true, std::memory_order_release);
            ev->cut_reason = "started";
        }
        if (lua_isyieldable(L)) {
            return lua_yield(L, 0);
        }
        luaL_error(L, "__KP_CUT_STARTED__");
        return 0;
    }
    if (rc == 2) {
        if (ev) {
            ev->cut_requested.store(true, std::memory_order_release);
        }
        if (lua_isyieldable(L)) {
            return lua_yield(L, 0);
        }
        luaL_error(L, "__KP_CUT_REQUESTED__");
        return 0;
    }
    std::string kind = "ExecutionFailure";
    std::string msg = "host tool failed";
    if (const JsonVal* k = parsed.get("kind")) kind = k->as_str(kind);
    if (const JsonVal* m = parsed.get("message")) msg = m->as_str(msg);
    luaL_error(L, "%s: %s", kind.c_str(), msg.c_str());
    return 0;
}

int l_tool_closure(lua_State* L) {
    auto* engine = static_cast<kp_engine*>(lua_callbacks(L)->userdata);
    const char* name = lua_tostring(L, lua_upvalueindex(1));
    int start_async = lua_tointeger(L, lua_upvalueindex(2));
    return dispatch_tool(L, engine, name ? name : "", start_async);
}

int l_tools_index(lua_State* L) {
    const char* key = luaL_checkstring(L, 2);
    int start_async = lua_tointeger(L, lua_upvalueindex(1));
    lua_pushstring(L, key);
    lua_pushinteger(L, start_async);
    lua_pushcclosure(L, l_tool_closure, key, 2);
    return 1;
}

int l_handles_closure(lua_State* L) {
    auto* engine = static_cast<kp_engine*>(lua_callbacks(L)->userdata);
    const char* action = lua_tostring(L, lua_upvalueindex(1));
    std::string full = std::string("handles.") + (action ? action : "");
    return dispatch_tool(L, engine, full.c_str(), 0);
}

int l_map_hook(lua_State* L) {
    auto* engine = static_cast<kp_engine*>(lua_callbacks(L)->userdata);
    const char* op = lua_tostring(L, lua_upvalueindex(1));
    return dispatch_tool(L, engine, op ? op : "__map_begin", 0);
}

const char* LUA_PRELUDE = R"lua(
tools.all = function(fns)
    local out = {}
    for i, f in ipairs(fns) do
        if type(f) == "function" then
            out[i] = f()
        else
            out[i] = f
        end
    end
    return out
end

tools.map = function(items, fn, opts)
    local mid = __kp_map_begin({ items = items })
    local out = {}
    for i, item in ipairs(items) do
        __kp_map_start({ map_id = mid, index = i - 1 })
        local v = fn(item, i - 1)
        out[i] = v
        __kp_map_finish({ map_id = mid, index = i - 1, value = v })
    end
    return out
end
)lua";

void setup_env(lua_State* L, kp_engine* engine, std::set<std::string>& baseline_keys) {
    lua_callbacks(L)->userdata = engine;
    lua_callbacks(L)->interrupt = interrupt_cb;

    luaopen_base(L);
    lua_pop(L, 1);
    luaopen_table(L);
    lua_pop(L, 1);
    luaopen_string(L);
    lua_pop(L, 1);
    luaopen_math(L);
    lua_pop(L, 1);
    luaopen_bit32(L);
    lua_pop(L, 1);
    luaopen_utf8(L);
    lua_pop(L, 1);
    luaopen_coroutine(L);
    lua_pop(L, 1);
    luaopen_buffer(L);
    lua_pop(L, 1);

    lua_pushcfunction(L, l_kp_print, "print");
    lua_setglobal(L, "print");

    // __kp_map_* helpers
    for (const char* name : {"__kp_map_begin", "__kp_map_start", "__kp_map_finish"}) {
        const char* op = name + 5; // "__map_..."
        // Map "__kp_map_begin" -> "__map_begin"
        std::string op_name = std::string("__map_") + (op + 4);
        lua_pushstring(L, op_name.c_str());
        lua_pushcclosure(L, l_map_hook, name, 1);
        lua_setglobal(L, name);
    }

    // tools table
    lua_newtable(L);

    // tools.handles
    lua_newtable(L);
    for (const char* act : {"get", "list", "cancel"}) {
        lua_pushstring(L, act);
        lua_pushcclosure(L, l_handles_closure, act, 1);
        lua_setfield(L, -2, act);
    }
    lua_setfield(L, -2, "handles");

    // tools.start
    lua_newtable(L);
    lua_newtable(L);
    lua_pushinteger(L, 1);
    lua_pushcclosure(L, l_tools_index, "start.__index", 1);
    lua_setfield(L, -2, "__index");
    lua_setmetatable(L, -2);
    lua_setfield(L, -2, "start");

    // tools metatable
    lua_newtable(L);
    lua_pushinteger(L, 0);
    lua_pushcclosure(L, l_tools_index, "tools.__index", 1);
    lua_setfield(L, -2, "__index");
    lua_setmetatable(L, -2);

    lua_setglobal(L, "tools");

    // Load LUA_PRELUDE before sandboxing so tools.all & tools.map attach cleanly.
    size_t bc_size = 0;
    lua_CompileOptions copts{};
    copts.optimizationLevel = 1;
    copts.debugLevel = 1;
    char* bc = luau_compile(LUA_PRELUDE, std::strlen(LUA_PRELUDE), &copts, &bc_size);
    if (bc) {
        if (luau_load(L, "=prelude", bc, bc_size, 0) == 0) {
            lua_pcall(L, 0, 0, 0);
        } else {
            lua_pop(L, 1);
        }
        std::free(bc);
    }

    // The json global every cell has, registered before the sandbox seals
    // the globals so a cell cannot replace it.
    register_json(L);
    lua_setglobal(L, "json");

    luaL_sandbox(L);

    // Record baseline global keys after sandbox setup so we only persist user globals.
    lua_pushnil(L);
    while (lua_next(L, LUA_GLOBALSINDEX) != 0) {
        if (lua_type(L, -2) == LUA_TSTRING) {
            size_t len = 0;
            const char* k = lua_tolstring(L, -2, &len);
            baseline_keys.insert(std::string(k, len));
        }
        lua_pop(L, 1);
    }
    baseline_keys.insert("kernel");
    baseline_keys.insert("session");
}

} // namespace

extern "C" {

kp_engine* kp_new(kp_tool_cb cb, kp_free_cb free_cb, uintptr_t ctx_id) {
    auto* e = new kp_engine();
    e->tool_cb = cb;
    e->free_cb = free_cb;
    e->ctx_id = ctx_id;
    return e;
}

void kp_destroy(kp_engine* e) {
    delete e;
}

void kp_free(char* s) {
    std::free(s);
}

char* kp_eval(kp_engine* e, const char* req_json) {
    if (!e || !req_json) {
        return alloc_c_str(R"({"status":"failed","error":{"kind":"NullPointer","message":"null engine or request"}})");
    }
    JsonVal req;
    JsonParser parser(req_json);
    if (!parser.parse(req)) {
        return alloc_c_str(R"({"status":"failed","error":{"kind":"BadRequest","message":"invalid request json"}})");
    }

    std::string code = req.get("code") ? req.get("code")->as_str() : "";
    uint64_t compute_ms = req.get("compute_ms") ? static_cast<uint64_t>(req.get("compute_ms")->as_num(0)) : 0;
    size_t max_out = req.get("max_output_bytes") ? static_cast<size_t>(req.get("max_output_bytes")->as_num(65536)) : 65536;
    if (const JsonVal* extra = req.get("bindings")) {
        if (extra->kind == JsonVal::JObj) {
            for (const auto& kv : extra->obj) {
                e->bindings.obj[kv.first] = kv.second;
            }
        }
    }

    ActiveEval ev;
    ev.max_output_bytes = max_out > 0 ? max_out : 65536;
    int max_call_wait_steps = req.get("max_call_wait_steps") ? static_cast<int>(req.get("max_call_wait_steps")->as_num(2)) : 2;
    if (max_call_wait_steps <= 0 || max_call_wait_steps > 2) max_call_wait_steps = 2;
    ev.max_call_wait_steps = max_call_wait_steps;
    ev.declared_wait_steps = req.get("call_wait_steps") ? static_cast<int>(req.get("call_wait_steps")->as_num(0)) : 0;
    if (ev.declared_wait_steps < 0) ev.declared_wait_steps = 0;
    if (compute_ms > 0) {
        ev.has_deadline = true;
        ev.deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(compute_ms);
    }

    lua_State* L = luaL_newstate();
    std::set<std::string> baseline_keys;
    setup_env(L, e, baseline_keys);

    // Create isolated sandbox thread per cell.
    lua_State* T = lua_newthread(L);
    luaL_sandboxthread(T);

    // Populate persisted user globals + kernel + session on T's globals.
    for (const auto& kv : e->bindings.obj) {
        lua_pushlstring(T, kv.first.data(), kv.first.size());
        push_json(T, kv.second);
        lua_settable(T, LUA_GLOBALSINDEX);
    }

    JsonVal kernel_obj = JsonVal::make_obj();
    kernel_obj.obj["cut"] = e->last_cut;
    JsonVal bind_names = JsonVal::make_arr();
    for (const auto& kv : e->bindings.obj) {
        bind_names.arr.push_back(JsonVal::make_str(kv.first));
    }
    kernel_obj.obj["bindings"] = std::move(bind_names);
    push_json(T, kernel_obj);
    lua_setglobal(T, "kernel");

    push_json(T, e->bindings);
    lua_setglobal(T, "session");

    auto t_compile = std::chrono::steady_clock::now();
    size_t bc_size = 0;
    lua_CompileOptions copts{};
    copts.optimizationLevel = 1;
    copts.debugLevel = 1;
    char* bc = luau_compile(code.data(), code.size(), &copts, &bc_size);
    uint64_t compile_ns = std::chrono::duration_cast<std::chrono::nanoseconds>(std::chrono::steady_clock::now() - t_compile).count();

    if (!bc) {
        lua_close(L);
        return alloc_c_str(R"({"status":"failed","error":{"kind":"CompileError","message":"luau_compile returned null"}})");
    }

    int load_rc = luau_load(T, "=cell", bc, bc_size, 0);
    std::free(bc);
    if (load_rc != 0) {
        std::string err = lua_tostring(T, -1) ? lua_tostring(T, -1) : "syntax error";
        lua_close(L);
        JsonVal resp = JsonVal::make_obj();
        resp.obj["status"] = JsonVal::make_str("failed");
        JsonVal eo = JsonVal::make_obj();
        eo.obj["kind"] = JsonVal::make_str("ParseError");
        eo.obj["message"] = JsonVal::make_str(err);
        resp.obj["error"] = std::move(eo);
        resp.obj["compile_ns"] = JsonVal::make_num(static_cast<double>(compile_ns));
        return alloc_c_str(dump_json(resp));
    }

    e->active.store(&ev, std::memory_order_release);
    auto t_compute = std::chrono::steady_clock::now();
    int resume_rc = lua_resume(T, nullptr, 0);
    uint64_t compute_ns = std::chrono::duration_cast<std::chrono::nanoseconds>(std::chrono::steady_clock::now() - t_compute).count();
    e->active.store(nullptr, std::memory_order_release);

    // Harvest serializable globals and record lost non-serializable globals (closures/userdata/cycles).
    std::vector<std::string> lost;
    JsonVal next_bindings = JsonVal::make_obj();
    lua_pushnil(T);
    while (lua_next(T, LUA_GLOBALSINDEX) != 0) {
        if (lua_type(T, -2) == LUA_TSTRING) {
            size_t len = 0;
            const char* ks = lua_tolstring(T, -2, &len);
            std::string key(ks, len);
            if (!baseline_keys.count(key)) {
                JsonVal val;
                std::set<const void*> seen;
                if (lua_to_json(T, -1, val, seen, 0)) {
                    next_bindings.obj[key] = std::move(val);
                } else {
                    lost.push_back(key);
                }
            }
        }
        lua_pop(T, 1);
    }
    // Also merge updates on `session` table if present.
    lua_getglobal(T, "session");
    if (lua_istable(T, -1)) {
        lua_pushnil(T);
        while (lua_next(T, -2) != 0) {
            if (lua_type(T, -2) == LUA_TSTRING) {
                size_t len = 0;
                const char* ks = lua_tolstring(T, -2, &len);
                std::string key(ks, len);
                JsonVal val;
                std::set<const void*> seen;
                if (lua_to_json(T, -1, val, seen, 0)) {
                    next_bindings.obj[key] = std::move(val);
                } else {
                    lost.push_back("session." + key);
                }
            }
            lua_pop(T, 1);
        }
    }
    lua_pop(T, 1);

    e->bindings = std::move(next_bindings);
    e->last_lost = lost;

    JsonVal resp = JsonVal::make_obj();
    JsonVal logs_arr = JsonVal::make_arr();
    for (const auto& l : ev.logs) logs_arr.arr.push_back(JsonVal::make_str(l));
    resp.obj["logs"] = std::move(logs_arr);
    resp.obj["bindings"] = e->bindings;
    JsonVal lost_arr = JsonVal::make_arr();
    for (const auto& l : lost) lost_arr.arr.push_back(JsonVal::make_str(l));
    resp.obj["lost_bindings"] = lost_arr;
    resp.obj["compile_ns"] = JsonVal::make_num(static_cast<double>(compile_ns));
    resp.obj["compute_ns"] = JsonVal::make_num(static_cast<double>(compute_ns));
    resp.obj["held_steps"] = JsonVal::make_num(static_cast<double>(ev.held_steps));

    if (ev.killed.load(std::memory_order_relaxed) || ev.timed_out.load(std::memory_order_relaxed)) {
        resp.obj["status"] = JsonVal::make_str("killed");
        JsonVal eo = JsonVal::make_obj();
        eo.obj["kind"] = JsonVal::make_str(ev.timed_out.load() ? "TimeoutExceeded" : "Killed");
        eo.obj["message"] = JsonVal::make_str(ev.timed_out.load() ? "compute budget exceeded" : "engine killed");
        resp.obj["error"] = std::move(eo);
        lua_close(L);
        return alloc_c_str(dump_json(resp));
    }

    if (resume_rc == LUA_YIELD || resume_rc == LUA_BREAK || ev.cut_started.load() || ev.cut_requested.load()) {
        resp.obj["status"] = JsonVal::make_str(ev.call_handed ? "handed" : "cut");
        JsonVal cut = JsonVal::make_obj();
        std::string reason = ev.call_handed ? "waiting" : (ev.cut_started.load() ? "started" : ev.cut_reason);
        cut.obj["reason"] = JsonVal::make_str(reason);
        cut.obj["lost_bindings"] = lost_arr;
        resp.obj["cut"] = std::move(cut);
        lua_close(L);
        return alloc_c_str(dump_json(resp));
    }

    if (resume_rc == LUA_OK) {
        resp.obj["status"] = JsonVal::make_str("completed");
        if (lua_gettop(T) >= 1) {
            JsonVal outv = JsonVal::make_null();
            std::set<const void*> seen;
            if (lua_to_json(T, -1, outv, seen, 0)) {
                resp.obj["value"] = std::move(outv);
            } else {
                resp.obj["status"] = JsonVal::make_str("failed");
                JsonVal eo = JsonVal::make_obj();
                eo.obj["kind"] = JsonVal::make_str("InvalidDataValue");
                eo.obj["message"] = JsonVal::make_str("cell return value is not JSON-serializable");
                resp.obj["error"] = std::move(eo);
            }
        } else {
            resp.obj["value"] = JsonVal::make_null();
        }
        lua_close(L);
        return alloc_c_str(dump_json(resp));
    }

    std::string err = lua_tostring(T, -1) ? lua_tostring(T, -1) : "runtime error";
    std::string kind = "ExecutionFailure";
    auto colon = err.find(": ");
    if (colon != std::string::npos && colon > 0 && colon < 40) {
        std::string prefix = err.substr(0, colon);
        bool alpha = true;
        for (char ch : prefix) {
            if (!std::isalnum(static_cast<unsigned char>(ch)) && ch != '_') { alpha = false; break; }
        }
        if (alpha) {
            kind = prefix;
            err = err.substr(colon + 2);
        }
    }
    resp.obj["status"] = JsonVal::make_str("failed");
    JsonVal eo = JsonVal::make_obj();
    eo.obj["kind"] = JsonVal::make_str(kind);
    eo.obj["message"] = JsonVal::make_str(err);
    resp.obj["error"] = std::move(eo);
    lua_close(L);
    return alloc_c_str(dump_json(resp));
}

char* kp_restore(kp_engine* e, const char* snap_json) {
    if (!e || !snap_json) {
        return alloc_c_str(R"({"ok":false,"error":"null pointer"})");
    }
    JsonVal v;
    JsonParser p(snap_json);
    if (!p.parse(v)) {
        return alloc_c_str(R"({"ok":false,"error":"invalid snapshot json"})");
    }
    if (const JsonVal* b = v.get("bindings")) {
        if (b->kind == JsonVal::JObj) {
            e->bindings = *b;
        }
    }
    if (const JsonVal* c = v.get("cut")) {
        e->last_cut = *c;
    } else {
        e->last_cut = JsonVal::make_null();
    }
    return alloc_c_str(R"({"ok":true})");
}

char* kp_snapshot(kp_engine* e) {
    if (!e) {
        return alloc_c_str(R"({"error":"null engine"})");
    }
    JsonVal out = JsonVal::make_obj();
    out.obj["format"] = JsonVal::make_num(2);
    out.obj["engine"] = JsonVal::make_str("luau");
    out.obj["build_id"] = JsonVal::make_str("luau-cpp");
    out.obj["bindings"] = e->bindings;
    out.obj["cut"] = e->last_cut;
    JsonVal lost_arr = JsonVal::make_arr();
    for (const auto& l : e->last_lost) lost_arr.arr.push_back(JsonVal::make_str(l));
    out.obj["lost_bindings"] = std::move(lost_arr);
    return alloc_c_str(dump_json(out));
}

char* kp_cut(kp_engine* e, const char* reason) {
    if (!e) return alloc_c_str(R"({"ok":false,"error":"null engine"})");
    std::string r = reason ? reason : "waiting";
    ActiveEval* ev = e->active.load(std::memory_order_acquire);
    if (!ev) {
        JsonVal out = JsonVal::make_obj();
        out.obj["ok"] = JsonVal::make_bool(true);
        out.obj["reason"] = JsonVal::make_str(r);
        out.obj["idle"] = JsonVal::make_bool(true);
        return alloc_c_str(dump_json(out));
    }
    ev->cut_reason = r;
    ev->cut_requested.store(true, std::memory_order_release);
    JsonVal out = JsonVal::make_obj();
    out.obj["ok"] = JsonVal::make_bool(true);
    out.obj["reason"] = JsonVal::make_str(r);
    return alloc_c_str(dump_json(out));
}

void kp_kill(kp_engine* e) {
    if (!e) return;
    ActiveEval* ev = e->active.load(std::memory_order_acquire);
    if (ev) {
        ev->killed.store(true, std::memory_order_release);
    }
}

} // extern "C"

// ---------------------------------------------------------------------------
// The session entries (kp_session_*, kp_cell_*): one VM held for a process,
// a cell is a coroutine of it, and a host call never re-enters the host. A
// cell starts calls (each a number of the session) and waits on them by
// yielding; the caller learns of both only when the cell stops, settles each
// call's result with kp_cell_settle and resumes the cell with kp_cell_resume.
// Nothing here waits on the host or prints an address: what a cell sees comes
// from kp_session_new's arguments and the settled results. The one clock read
// is the monotonic one that bounds a cell's compute (session_interrupt): it
// decides when a cell ends, never what it sees.
// ---------------------------------------------------------------------------

struct kp_session {
    lua_State* L = nullptr;      // the main state: the libraries, read-only
    lua_State* S = nullptr;      // the session thread: its globals are the cells' globals
    int s_ref = 0;
    int ids_ref = 0;             // weak table object -> deterministic id, for tostring
    int runner_ref = 0;          // the prelude's cell runner
    int handle_ref = 0;          // the prelude's call handle metatable
    int call_handle_ref = LUA_NOREF; // the prelude's CallHandle: a held call's live handle
    int data_handles_ref = LUA_NOREF; // the prelude's set of handle metatables a snapshot stores as data (CallHandle, ShellHandle, SubagentHandle)
    int ledgers_ref = LUA_NOREF; // the prelude's ledgers: a cut cell's maps in flight, as text
    int track_timers_ref = LUA_NOREF; // the prelude's tracker for restored unsettled timers
    bool saw_restored_timer = false;
    // The prelude's chunk (kept alive by prelude_ref), its prototypes, and
    // the locals its functions share, each named as register_prelude named
    // it: a snapshot stores a prelude function a coroutine waits in by its
    // prototype and these names, and a restore finds them by name.
    int prelude_ref = LUA_NOREF;
    Proto* prelude_proto = nullptr;
    std::set<const Proto*> prelude_protos;
    std::map<const UpVal*, std::string> prelude_upvals;
    std::map<std::string, UpVal*> prelude_upval_names;
    int store_ref = 0;           // the cells' global store
    int kernel_ref = LUA_NOREF;  // the kernel table, whose clock an eval may give
    int next_id = 0;
    int64_t next_call = 0;
    // left is the nanoseconds of compute the cell has left (-1: no bound),
    // ms the bound its start was given.
    // A cell's listing: whether its eval gave one (listed), the tools and
    // the withheld tools as the eval gave them, and the Lua table l_listing
    // made of them at the cell's first use (listing_ref, freed with the cell).
    struct Cell {
        lua_State* T; int ref; std::vector<std::string> bound; int64_t left = -1; int64_t ms = 0; bool listed = false; JsonVal tools = JsonVal::make_arr(); JsonVal withheld = JsonVal::make_arr(); int listing_ref = LUA_NOREF;
        // A yieldwait(at) that had calls to send the host yielded waiting
        // with this timer deadline armed: when the cell next resumes, a
        // deadline the wall has passed advances kernel.clock to it, so the
        // await settles the expired timer before the call's answer.
        bool wait_deadline_set = false;
        int64_t wait_deadline_ms = 0;
        std::chrono::steady_clock::time_point wait_deadline_until;
    };
    std::map<std::string, Cell> cells;
    // The files each open cell attached (l_attach), each once as named, in
    // the order first named; dropped with the cell.
    std::map<std::string, std::vector<std::string>> attached;
    lua_State* running = nullptr; // the cell thread being resumed, if any
    std::string running_cell;
    bool waiting = false;         // the running cell yielded to wait on its calls
    bool bounded = false;         // the running cell has a compute bound
    std::chrono::steady_clock::time_point deadline; // when the running cell's compute runs out
    uint32_t ticks = 0;           // safepoints of this stretch: the clock is read once in 1024
    bool spent = false;           // the running cell used its compute: it ends
    std::chrono::nanoseconds parked{0}; // the time this stretch rested on a timer (l_park): never compute
    int64_t bound_ms = 0;         // the running cell's bound, for the words that end it
    JsonVal outbox = JsonVal::make_arr(); // calls the running cell started since it last stopped
    std::map<int64_t, std::pair<bool, JsonVal>> results;
    std::set<int64_t> held;      // the results that are held calls (kp_cell_settle_held)
    std::vector<std::string> output;
    // What a cell under limits.outputChars kept of its print: the head still
    // free (head_left bytes), and once a line did not fit (spilled), its
    // last lines (tail from front, at most bound bytes) and the bytes it
    // dropped between (omitted). The head leaves at each stop in output; the
    // tail leaves when the cell ends.
    struct Kept {
        size_t bound = 0;
        size_t head_left = 0;
        bool spilled = false;
        std::vector<std::string> tail;
        size_t front = 0;
        size_t tail_bytes = 0;
        size_t omitted = 0;
    };
    std::map<std::string, Kept> kept;
    // The VM's bytes (session_alloc counts each block Luau asks for) and the
    // most it may hold: the session's heap limit.
    size_t heap_used = 0;
    size_t heap_limit = 0;
    // The declarations of each cell (kp_cell_start): its top-level
    // `function NAME(...) ... end` and `NAME = function(...) ... end` of a
    // global NAME whose function reads no local of the cell, each with its
    // source text and the line its function starts on (a declaration is used
    // by the first write of NAME it made). declared holds the globals whose
    // value is still the function a declaration made, with its source (and a
    // reference to the function): every other write of the name drops it.
    struct Declaration { std::string name; int line; std::string code; bool used; };
    std::map<std::string, std::vector<Declaration>> declarations;
    struct Declared { std::string code; int ref; };
    std::map<std::string, Declared> declared;
    // The source of each chunk a cell, a restored declaration or a restored
    // closure loaded, once per text: each of its prototypes points at it
    // (Proto::userdata), so a snapshot stores a closure as its chunk's
    // source, its prototype's number and its upvalues. A prototype the
    // prelude made points at none.
    std::set<std::string> chunks;
    // The session's built-in functions and library tables (l_session_init),
    // by value and by name: a snapshot stores one as its name.
    std::map<const void*, std::string> builtin_names;
    std::map<std::string, int> builtin_refs;
    // During a restore: each chunk source read so far, loaded once and not
    // run (a reference to its main function).
    std::map<std::string, int> restore_chunks;
    // What the last snapshot answered for each global it kept: the length
    // of its text and two independent 64-bit hashes of it (FNV-1a and
    // MurmurHash64A), 128 bits with the length, never the text. A delta
    // snapshot names a global whose text matches as same. Replaced whole by
    // each snapshot; cleared by a restore (its next snapshot is whole).
    struct Digest {
        size_t len = 0;
        uint64_t fnv = 0;
        uint64_t murmur = 0;
        bool operator==(const Digest& o) const { return len == o.len && fnv == o.fnv && murmur == o.murmur; }
        static Digest of(const char* p, size_t n) {
            Digest d;
            d.len = n;
            uint64_t f = 14695981039346656037ULL;
            for (size_t i = 0; i < n; ++i) {
                f ^= (unsigned char)p[i];
                f *= 1099511628211ULL;
            }
            d.fnv = f;
            const uint64_t m = 0xc6a4a7935bd1e995ULL;
            uint64_t h = 0x2545f4914f6cdd1dULL ^ (n * m);
            size_t i = 0;
            for (; i + 8 <= n; i += 8) {
                uint64_t k;
                std::memcpy(&k, p + i, 8);
                k *= m;
                k ^= k >> 47;
                k *= m;
                h ^= k;
                h *= m;
            }
            if (i < n) {
                uint64_t t = 0;
                for (size_t j = 0; i + j < n; ++j) t |= uint64_t((unsigned char)p[i + j]) << (8 * j);
                h ^= t;
                h *= m;
            }
            h ^= h >> 47;
            h *= m;
            h ^= h >> 47;
            d.murmur = h;
            return d;
        }
    };
    std::map<std::string, Digest> answered;
    // The host's cut of the running cell (host_cut): the generation of the
    // heard cuts last read, whether they name the running cell, whether the
    // interrupt acted on it in this stretch; and the cells an interrupt
    // stopped, open and never run again (kp_cell_resume answers interrupted).
    uint64_t heard_gen = 0;
    bool heard_cut = false;
    bool heard_acted = false;
    bool heard_failed = false; // it acted where the cell could not yield: the cell ends with the error
    std::set<std::string> interrupted;
};

namespace {

// KP_DEFAULT_HEAP_BYTES is a session's heap limit when the host names none:
// twice the most the host keeps of a session (MAX_SNAPSHOT_BYTES, 256 MiB),
// so a VM past it could not be stored anyway.
constexpr size_t KP_DEFAULT_HEAP_BYTES = size_t(512) << 20;

// session_alloc is the session VM's allocator: it counts the VM's bytes and
// refuses (nullptr) a request that would take them past the session's heap
// limit; a free always succeeds. Luau raises a refused request as its memory
// error (LUA_ERRMEM, "not enough memory"), which this build throws as a C++
// exception (LUA_USE_LONGJMP is 0).
void* session_alloc(void* ud, void* ptr, size_t osize, size_t nsize) {
    auto* s = static_cast<kp_session*>(ud);
    if (!ptr) osize = 0;
    if (nsize == 0) {
        std::free(ptr);
        s->heap_used -= osize;
        return nullptr;
    }
    if (nsize > osize && s->heap_used - osize + nsize > s->heap_limit) return nullptr;
    void* p = std::realloc(ptr, nsize);
    if (!p) return nullptr;
    s->heap_used = s->heap_used - osize + nsize;
    return p;
}

std::string heap_limit_message(kp_session* s) {
    return "HeapLimit: the session's VM is at its " + std::to_string(s->heap_limit >> 20) + " MiB limit";
}

// The entries that touch the VM outside a cell run their body as a protected
// call (lua_cpcall of a C function, given its arguments as a light userdata):
// a memory error there unwinds to the entry, which answers what it could do,
// never an abort. A C++ try/catch would leave the thread's call state where
// the error found it; lua_cpcall restores it.
int l_full_collect(lua_State* L) {
    lua_gc(L, LUA_GCCOLLECT, 0);
    return 0;
}

// CellPrep is a cell's bytecode and what l_cell_prepare made of it on the
// session thread: the cell's thread (referenced) and its loaded chunk
// (referenced), or the load's error.
kp_session* session_of(lua_State* L);
void tag_chunk(lua_State* L, kp_session* s, int idx, const std::string& src);

struct CellPrep {
    const std::string* src; // the cell's code: its chunk's prototypes are tagged with it
    const char* bc;
    size_t bc_size;
    lua_State* T;
    int ref;
    int chunk_ref;
    std::string err;
    bool loaded;
};

int l_cell_prepare(lua_State* L) {
    auto* c = static_cast<CellPrep*>(lua_touserdata(L, 1));
    lua_pop(L, 1);
    c->T = lua_newthread(L);
    c->ref = lua_ref(L, -1);
    lua_pop(L, 1);
    if (!c->bc) return 0;
    if (luau_load(L, "=cell", c->bc, c->bc_size, 0) != 0) {
        if (lua_isstring(L, -1)) c->err = lua_tostring(L, -1);
        return 0;
    }
    tag_chunk(L, session_of(L), -1, *c->src);
    c->chunk_ref = lua_ref(L, -1);
    c->loaded = true;
    return 0;
}

// SnapOne is one binding of a snapshot: l_snapshot_one appends its
// encoding to out (ok) or says why not.
struct SnapOne {
    kp_session* s;
    const std::string* name;
    std::string* out;
    bool ok;
    std::string why;
    bool declared = false;  // stored as its declaration's source
};

int l_snapshot_one(lua_State* L);

// RestoreOne is one binding of a restore: l_restore_one defines it in the
// store when it can read its value (ok). The value is a tree (value) or the
// text in at from (value null).
struct RestoreOne {
    kp_session* s;
    const std::string* name;
    const JsonVal* value;
    JsonParser* in;
    size_t from;
    bool ok;
};

int l_restore_one(lua_State* L);

// SessionInit is what l_session_init makes a session's VM from.
struct SessionInit {
    kp_session* s;
    const char* session_id;
    int64_t clock_ms;
    int64_t seed;
};
int l_session_init(lua_State* L);

// protect runs f(ud) as a protected call on L and answers its status (0:
// it returned); a failure's error value is dropped.
int protect(lua_State* L, lua_CFunction f, void* ud) {
    int top = lua_gettop(L);
    int rc = lua_cpcall(L, f, ud);
    lua_settop(L, top);
    return rc;
}

// collect runs a full collection, so the next cell does not start at the
// limit after one that reached it. A collection may itself allocate (a
// shrunk string table), so it runs protected too, with the limit lifted for
// its run: the protected call allocates its closure, and a VM left at its
// limit could otherwise never collect.
void collect(kp_session* s) {
    size_t limit = s->heap_limit;
    s->heap_limit = SIZE_MAX;
    protect(s->L, l_full_collect, nullptr);
    s->heap_limit = limit;
}

kp_session* session_of(lua_State* L) {
    return static_cast<kp_session*>(lua_callbacks(L)->userdata);
}

// tag_chunk points every prototype of the Luau function at idx (its own and
// those it holds, at any depth) at the session's copy of src, the chunk they
// were loaded from (kp_session::chunks).
void tag_protos(Proto* p, void* tag) {
    p->userdata = tag;
    for (int i = 0; i < p->sizep; ++i) tag_protos(p->p[i], tag);
}

void tag_chunk(lua_State* L, kp_session* s, int idx, const std::string& src) {
    if (!lua_isLfunction(L, idx)) return;
    const auto* cl = static_cast<const Closure*>(lua_topointer(L, idx));
    tag_protos(cl->l.p, const_cast<std::string*>(&*s->chunks.insert(src).first));
}

// proto_numbered is the prototype of p's tree the compiler numbered id.
Proto* proto_numbered(Proto* p, int id) {
    if (p->bytecodeid == id) return p;
    for (int i = 0; i < p->sizep; ++i) {
        if (Proto* q = proto_numbered(p->p[i], id)) return q;
    }
    return nullptr;
}

// register_builtins names the session's built-in values (l_session_init):
// each global of the libraries, the members of each that is a table, and
// json's members, by name in byte order (the first name of a value is its
// name).
void register_builtin(lua_State* L, kp_session* s, const std::string& name, int idx) {
    const void* p = lua_topointer(L, idx);
    if (!p) return;
    s->builtin_names.emplace(p, name);
    if (!s->builtin_refs.count(name)) s->builtin_refs[name] = lua_ref(L, idx);
}

void register_members(lua_State* L, kp_session* s, const std::string& prefix, int t, bool nested) {
    std::vector<std::string> keys;
    lua_pushnil(L);
    while (lua_next(L, t) != 0) {
        int vt = lua_type(L, -1);
        if (lua_type(L, -2) == LUA_TSTRING && (vt == LUA_TFUNCTION || vt == LUA_TTABLE)) keys.push_back(lua_tostring(L, -2));
        lua_pop(L, 1);
    }
    std::sort(keys.begin(), keys.end());
    for (const auto& k : keys) {
        lua_pushlstring(L, k.data(), k.size());
        lua_rawget(L, t);
        std::string name = prefix.empty() ? k : prefix + "." + k;
        register_builtin(L, s, name, -1);
        if (nested && lua_istable(L, -1)) register_members(L, s, name, lua_gettop(L), false);
        lua_pop(L, 1);
    }
}

// add_protos adds p and every prototype nested in it to out.
void add_protos(std::set<const Proto*>& out, const Proto* p) {
    out.insert(p);
    for (int i = 0; i < p->sizep; ++i) add_protos(out, p->p[i]);
}

// register_prelude names the prelude's own values that a snapshot of a
// coroutine waiting in a prelude function meets (its functions, its tables
// and the locals its functions share), "prelude:N" and "prelude:uv:N", in an
// order every session shares: breadth first from the prelude's results and
// the tools, kernel and coroutine tables, a closure's upvalues in order, a
// table's metatable and then its values under string keys in byte order
// (never under a key of another type, whose order is its address). A value
// the libraries named keeps its name. Called once the libraries are named.
void register_prelude(lua_State* L, kp_session* s) {
    lua_newtable(L);
    int q = lua_gettop(L);
    int tail = 0;
    for (const char* g : {"tools", "kernel", "coroutine"}) {
        lua_getglobal(L, g);
        lua_rawseti(L, q, ++tail);
    }
    for (int ref : {s->runner_ref, s->handle_ref, s->call_handle_ref, s->data_handles_ref, s->ledgers_ref, s->track_timers_ref}) {
        if (ref == LUA_NOREF) continue;
        lua_getref(L, ref);
        lua_rawseti(L, q, ++tail);
    }
    std::set<const void*> visited;
    int n = 0;
    for (int head = 1; head <= tail; ++head) {
        lua_rawgeti(L, q, head);
        int v = lua_gettop(L);
        const void* p = lua_topointer(L, v);
        if (!p || !visited.insert(p).second || (!lua_istable(L, v) && !lua_isLfunction(L, v))) {
            lua_settop(L, q);
            continue;
        }
        if (lua_isLfunction(L, v)) {
            const auto* cl = static_cast<const Closure*>(p);
            if (!s->prelude_protos.count(cl->l.p)) {
                lua_settop(L, q);
                continue;
            }
            if (!s->builtin_names.count(p)) register_builtin(L, s, "prelude:" + std::to_string(++n), v);
            for (int i = 0; i < cl->nupvalues; ++i) {
                const TValue* r = &cl->l.uprefs[i];
                if (ttisupval(r) && !s->prelude_upvals.count(upvalue(r))) {
                    std::string name = "prelude:uv:" + std::to_string(++n);
                    s->prelude_upvals[upvalue(r)] = name;
                    s->prelude_upval_names[name] = upvalue(r);
                }
                if (!lua_getupvalue(L, v, i + 1)) lua_pushnil(L);
                lua_rawseti(L, q, ++tail);
            }
        } else {
            if (!s->builtin_names.count(p)) register_builtin(L, s, "prelude:" + std::to_string(++n), v);
            if (lua_getmetatable(L, v)) lua_rawseti(L, q, ++tail);
            std::vector<std::string> keys;
            lua_pushnil(L);
            while (lua_next(L, v) != 0) {
                lua_pop(L, 1);
                if (lua_type(L, -1) == LUA_TSTRING) {
                    size_t kl = 0;
                    const char* ks = lua_tolstring(L, -1, &kl);
                    keys.emplace_back(ks, kl);
                }
            }
            std::sort(keys.begin(), keys.end());
            for (const auto& k : keys) {
                lua_pushlstring(L, k.data(), k.size());
                lua_rawget(L, v);
                lua_rawseti(L, q, ++tail);
            }
        }
        lua_settop(L, q);
    }
    lua_pop(L, 1);
}

// safe_tostring pushes the text of the value at idx: Luau's own text for a
// nil, boolean, number or string, the __tostring of a value that has one, and
// "<type>: #<n>" for any other, n counted from 1 per session in the order the
// session first shows the value, so no text carries an address.
const char* safe_tostring(lua_State* L, int idx, size_t* len) {
    idx = lua_absindex(L, idx);
    int t = lua_type(L, idx);
    bool plain = t == LUA_TNIL || t == LUA_TBOOLEAN || t == LUA_TNUMBER || t == LUA_TSTRING;
    if (!plain && luaL_getmetafield(L, idx, "__tostring")) {
        lua_pop(L, 1);
        plain = true;
    }
    if (plain) return luaL_tolstring(L, idx, len);
    kp_session* s = session_of(L);
    lua_getref(L, s->ids_ref);
    lua_pushvalue(L, idx);
    lua_rawget(L, -2);
    int id = 0;
    if (lua_isnumber(L, -1)) {
        id = lua_tointeger(L, -1);
        lua_pop(L, 1);
    } else {
        lua_pop(L, 1);
        id = ++s->next_id;
        lua_pushvalue(L, idx);
        lua_pushinteger(L, id);
        lua_rawset(L, -3);
    }
    lua_pop(L, 1);
    lua_pushfstring(L, "%s: #%d", luaL_typename(L, idx), id);
    return lua_tolstring(L, -1, len);
}

int l_session_tostring(lua_State* L) {
    luaL_checkany(L, 1);
    size_t len = 0;
    safe_tostring(L, 1, &len);
    return 1;
}

// keep_line keeps one printed line of a cell under an output bound: in the
// head while it fits, else at the tail's end; the tail then drops whole lines
// from its front while it is over the bound, and a single line over it keeps
// its last bytes from a UTF-8 boundary. What it drops it counts.
void keep_line(kp_session* s, kp_session::Kept& k, std::string line) {
    if (!k.spilled && line.size() <= k.head_left) {
        k.head_left -= line.size();
        s->output.push_back(std::move(line));
        return;
    }
    k.spilled = true;
    k.tail_bytes += line.size();
    k.tail.push_back(std::move(line));
    while (k.tail_bytes > k.bound && k.tail.size() - k.front > 1) {
        std::string& first = k.tail[k.front];
        k.tail_bytes -= first.size();
        k.omitted += first.size();
        std::string().swap(first);
        ++k.front;
    }
    if (k.tail_bytes > k.bound) {
        std::string& only = k.tail[k.front];
        size_t cut = k.tail_bytes - k.bound;
        while (cut < only.size() && (static_cast<unsigned char>(only[cut]) & 0xC0) == 0x80) ++cut;
        only.erase(0, cut);
        k.tail_bytes -= cut;
        k.omitted += cut;
    }
    if (k.front > 64 && k.front * 2 > k.tail.size()) {
        k.tail.erase(k.tail.begin(), k.tail.begin() + static_cast<std::ptrdiff_t>(k.front));
        k.front = 0;
    }
}

int l_session_print(lua_State* L) {
    kp_session* s = session_of(L);
    int n = lua_gettop(L);
    std::string line;
    for (int i = 1; i <= n; ++i) {
        if (i > 1) line.push_back('\t');
        size_t len = 0;
        const char* p = safe_tostring(L, i, &len);
        if (p) line.append(p, len);
        lua_pop(L, 1);
    }
    line.push_back('\n');
    auto k = s->running ? s->kept.find(s->running_cell) : s->kept.end();
    if (k == s->kept.end()) {
        s->output.push_back(std::move(line));
        return 0;
    }
    keep_line(s, k->second, std::move(line));
    return 0;
}

// l_attach is the cells' attach(path, ...), as Bun's makeAttach: each path a
// non-empty string, recorded once a cell in the order first named (the
// worker makes each absolute), at most 32 a cell; it answers the
// confirmation the cell reads. Whether a file is an image is the host's to
// decide after the cell.
int l_attach(lua_State* L) {
    kp_session* s = session_of(L);
    int n = lua_gettop(L);
    if (n == 0) luaL_error(L, "attach takes one or more image paths");
    std::vector<std::string> named;
    for (int i = 1; i <= n; ++i) {
        size_t len = 0;
        const char* p = lua_type(L, i) == LUA_TSTRING ? lua_tolstring(L, i, &len) : nullptr;
        if (!p || len == 0) luaL_error(L, "attach takes image paths as strings");
        named.emplace_back(p, len);
    }
    if (!s || !s->running || s->cells.find(s->running_cell) == s->cells.end()) luaL_error(L, "attach from a cell that has ended");
    std::vector<std::string>& list = s->attached[s->running_cell];
    for (const auto& p : named) {
        if (std::find(list.begin(), list.end(), p) != list.end()) continue;
        if (list.size() >= 32) luaL_error(L, "More than 32 images attached in one cell");
        list.push_back(p);
    }
    std::string answer = "attached " + std::to_string(named.size()) + (named.size() == 1 ? " image: " : " images: ");
    for (size_t i = 0; i < named.size(); ++i) {
        if (i > 0) answer += ", ";
        answer += named[i];
    }
    lua_pushlstring(L, answer.data(), answer.size());
    return 1;
}

// forget_declared drops the declaration a global's value was made by.
void forget_declared(lua_State* L, kp_session* s, const std::string& name) {
    auto d = s->declared.find(name);
    if (d == s->declared.end()) return;
    lua_unref(L, d->second.ref);
    s->declared.erase(d);
}

// note_declared records the write of global name (the value at index value):
// a function the running cell's declaration of name made, at the line its
// function starts on, keeps that declaration's source; any other value
// drops the name's record.
void note_declared(lua_State* L, kp_session* s, const std::string& name, int value) {
    forget_declared(L, s, name);
    if (!s->running || !lua_isLfunction(L, value)) return;
    auto cell = s->declarations.find(s->running_cell);
    if (cell == s->declarations.end()) return;
    lua_Debug ar;
    lua_pushvalue(L, value);
    int known = lua_getinfo(L, -1, "s", &ar);
    lua_pop(L, 1);
    if (!known) return;
    for (auto& d : cell->second) {
        if (d.used || d.name != name || d.line != ar.linedefined) continue;
        d.used = true;
        lua_pushvalue(L, value);
        s->declared[name] = kp_session::Declared{d.code, lua_ref(L, -1)};
        lua_pop(L, 1);
        return;
    }
}

// OuterLocals finds a read or write of a local of an enclosing function
// (functionDepth below depth) in a function's body.
struct OuterLocals : Luau::AstVisitor {
    size_t depth;
    bool found = false;
    explicit OuterLocals(size_t d) : depth(d) {}
    bool visit(Luau::AstExprLocal* e) override {
        if (e->local->functionDepth < depth) found = true;
        return false;
    }
};

// declarations_of collects a cell's declarations (kp_session::declarations)
// with Luau's own parser; a chunk that does not parse declares nothing. A
// function that reads a local of its cell is no declaration: its text does
// not hold that local (whether the compiler made it an upvalue or folded it
// as a constant).
std::vector<kp_session::Declaration> declarations_of(const std::string& src) {
    std::vector<kp_session::Declaration> out;
    Luau::Allocator alloc;
    Luau::AstNameTable names(alloc);
    Luau::ParseResult r = Luau::Parser::parse(src.data(), src.size(), names, alloc);
    if (!r.errors.empty() || !r.root) return out;
    std::vector<size_t> lines{0};
    for (size_t i = 0; i < src.size(); ++i) {
        if (src[i] == '\n') lines.push_back(i + 1);
    }
    auto offset = [&](const Luau::Position& p) {
        return p.line < lines.size() ? std::min(lines[p.line] + p.column, src.size()) : src.size();
    };
    for (Luau::AstStat* st : r.root->body) {
        Luau::AstExprGlobal* g = nullptr;
        Luau::AstExprFunction* f = nullptr;
        if (auto* fs = st->as<Luau::AstStatFunction>()) {
            g = fs->name->as<Luau::AstExprGlobal>();
            f = fs->func;
        } else if (auto* as = st->as<Luau::AstStatAssign>(); as && as->vars.size == 1 && as->values.size == 1) {
            g = as->vars.data[0]->as<Luau::AstExprGlobal>();
            f = as->values.data[0]->as<Luau::AstExprFunction>();
        }
        if (!g || !f) continue;
        OuterLocals outer{f->functionDepth};
        f->visit(&outer);
        if (outer.found) continue;
        size_t from = offset(st->location.begin), to = offset(st->location.end);
        out.push_back(kp_session::Declaration{g->name.value, static_cast<int>(f->location.begin.line + 1), src.substr(from, to - from), false});
    }
    return out;
}

// l_global_newindex stores a global the cells write and names it as a binding
// of the cell that wrote it (upvalue 1: the session's global store).
int l_global_newindex(lua_State* L) {
    if (lua_type(L, 2) == LUA_TSTRING) {
        const char* key = lua_tostring(L, 2);
        if (key && std::strcmp(key, "json") == 0) {
            luaL_error(L, "json is read-only: the json global cannot be replaced");
        }
    }
    kp_session* s = session_of(L);
    lua_pushvalue(L, 2);
    lua_pushvalue(L, 3);
    lua_rawset(L, lua_upvalueindex(1));
    if (s->running && lua_type(L, 2) == LUA_TSTRING) {
        auto it = s->cells.find(s->running_cell);
        if (it != s->cells.end()) {
            std::string name = lua_tostring(L, 2);
            auto& bound = it->second.bound;
            bool known = false;
            for (const auto& b : bound) known = known || b == name;
            if (!known) bound.push_back(name);
        }
    }
    if (lua_type(L, 2) == LUA_TSTRING) note_declared(L, s, lua_tostring(L, 2), 3);
    return 0;
}

// l_startcall(name, mode, args...) records a host call of the running cell and
// returns its number; the call leaves when the cell next stops.
int l_startcall(lua_State* L) {
    kp_session* s = session_of(L);
    const char* name = luaL_checkstring(L, 1);
    const char* mode = luaL_checkstring(L, 2);
    if (!s->running) luaL_error(L, "HostCallOutsideCell: a host call is made only while a cell runs");
    int nargs = lua_gettop(L) - 2;
    JsonVal args = JsonVal::make_obj();
    std::set<const void*> seen;
    if (nargs == 1) {
        if (!lua_to_json(L, 3, args, seen, 0)) luaL_error(L, "InvalidDataValue: tool argument is not JSON-serializable");
    } else if (nargs > 1) {
        args = JsonVal::make_arr();
        for (int i = 3; i <= nargs + 2; ++i) {
            JsonVal item;
            if (!lua_to_json(L, i, item, seen, 0)) luaL_error(L, "InvalidDataValue: tool argument is not JSON-serializable");
            args.arr.push_back(std::move(item));
        }
    }
    int64_t n = ++s->next_call;
    JsonVal call = JsonVal::make_obj();
    call.obj["n"] = JsonVal::make_num(static_cast<double>(n));
    call.obj["name"] = JsonVal::make_str(name);
    call.obj["args"] = std::move(args);
    call.obj["mode"] = JsonVal::make_str(mode);
    s->outbox.arr.push_back(std::move(call));
    lua_pushnumber(L, static_cast<double>(n));
    return 1;
}

// l_take(n) is nil while call n has no result, else ok and the value (once),
// and true when the call is held: the host keeps it running as a handle, and
// the value is {"held":HANDLE,"error":WORDS,"tool":NAME}.
int l_take(lua_State* L) {
    kp_session* s = session_of(L);
    int64_t n = static_cast<int64_t>(luaL_checknumber(L, 1));
    auto it = s->results.find(n);
    if (it == s->results.end()) {
        lua_pushnil(L);
        return 1;
    }
    lua_pushboolean(L, it->second.first ? 1 : 0);
    push_json(L, it->second.second);
    s->results.erase(it);
    bool held = s->held.erase(n) > 0;
    lua_pushboolean(L, held ? 1 : 0);
    return 3;
}

int rest_until_clock(lua_State* L, double at);

// l_yieldwait(at) stops the cell until its caller resumes it. With a timer
// deadline at (kernel.clock ms) and no calls left in the outbox to send the
// host, it rests on Heard's condition variable until the clock reaches at,
// as l_park does, and returns to the await loop so the expired timer is
// settled first. With calls to send it yields to the worker and remembers
// the deadline, so a resume after the wall reached at advances kernel.clock
// to it before the cell runs again.
int l_yieldwait(lua_State* L) {
    kp_session* s = session_of(L);
    if (L != s->running) {
        luaL_error(L, "HostCallOutsideCell: a host call is awaited only from the cell's own code, not from inside a coroutine");
    }
    if (!lua_isyieldable(L)) {
        luaL_error(L, "HostCallOutsideCell: a host call cannot be awaited across a metamethod or a C call");
    }
    double at = lua_gettop(L) >= 1 && lua_isnumber(L, 1) ? lua_tonumber(L, 1) : -1;
    lua_getref(L, s->kernel_ref);
    lua_getfield(L, -1, "clock");
    double now_ms = lua_tonumber(L, -1);
    lua_pop(L, 2);
    if (s->outbox.arr.empty() && at >= 0) {
        if (at > now_ms) return rest_until_clock(L, at);
        return 0;
    }
    if (at > now_ms) {
        auto it = s->cells.find(s->running_cell);
        if (it != s->cells.end()) {
            it->second.wait_deadline_set = true;
            it->second.wait_deadline_ms = static_cast<int64_t>(at);
            it->second.wait_deadline_until = std::chrono::steady_clock::now() +
                std::chrono::milliseconds(static_cast<int64_t>(at - now_ms));
        }
    }
    s->waiting = true;
    lua_settop(L, 0);
    return lua_yield(L, 0);
}

// l_iscell answers whether the code that calls it runs on the running
// cell's own thread (not on a coroutine of it, nor outside a cell).
int l_iscell(lua_State* L) {
    lua_pushboolean(L, L == session_of(L)->running ? 1 : 0);
    return 1;
}

int l_cellkey(lua_State* L) {
    kp_session* s = session_of(L);
    lua_pushstring(L, s->running_cell.c_str());
    return 1;
}

// l_listing is the running cell's listing, { tools = {...}, withheld =
// {...} } as its eval gave them, one table per cell made at its first use;
// nil when no cell runs or the cell's eval gave no listing (every name is
// then a call, as before listings reached the VM).
int l_listing(lua_State* L) {
    kp_session* s = session_of(L);
    auto it = s->cells.find(s->running_cell);
    if (!s->running || it == s->cells.end() || !it->second.listed) {
        lua_pushnil(L);
        return 1;
    }
    if (it->second.listing_ref != LUA_NOREF) {
        lua_getref(L, it->second.listing_ref);
        return 1;
    }
    lua_createtable(L, 0, 2);
    push_json(L, it->second.tools);
    lua_setfield(L, -2, "tools");
    push_json(L, it->second.withheld);
    lua_setfield(L, -2, "withheld");
    it->second.listing_ref = lua_ref(L, -1);
    it->second.tools = JsonVal::make_arr();
    it->second.withheld = JsonVal::make_arr();
    return 1;
}

// The prelude: tools.NAME(args) starts a call and waits for it; tools.start.NAME
// starts one and returns its handle; tools.all(handles) and tools.await(handle)
// wait. The runner runs a cell's chunk, then settles every call the cell
// started, and ends on every value it returned, in order, with each handle
// in them replaced by the call's result.
const char* SESSION_PRELUDE = R"lua(
local yieldwait, startcall, take, cellkey, listing, jsontext, park, iscell = ...
local Handle = {}
-- Timer and Promise are kernel.after's and kernel.promise's handles. Their
-- data are their own fields (a timer's deadline, in kernel.clock's ms, and
-- cancelled; a promise's state, pending, resolved or rejected, and value),
-- their methods their metatable's, so a snapshot stores them as data and a
-- restore re-arms a timer from its deadline: nothing measured by the worker
-- that saved it.
local Timer, Promise = {}, {}
local kernel = kernel
local byCell = {}
local function start(name, mode, ...)
    local n = startcall(name, mode, ...)
    -- tool and call name the call when a restart finds it in flight (CallLost).
    local h = setmetatable({ n = n, tool = name, call = "k" .. tostring(n) }, Handle)
    local key = cellkey()
    local list = byCell[key]
    if not list then
        list = {}
        byCell[key] = list
    end
    list[#list + 1] = h
    return h
end
local function settle(h)
    if h.done then return end
    local ok, v, held = take(h.n)
    if ok ~= nil then
        h.done = true
        h.ok = ok
        h.value = v
        h.held = held
    end
end
-- tools.map's items each run in their own coroutine, and the map is their
-- scheduler: mapTask[co] is the ledger of the map whose item co is. An
-- item's wait yields WAIT to its map (a nested map's wait is its own item's,
-- so it reaches the outer map); any other code waits with the cell
-- (yieldwait). A coroutine of the cell's code waits the same way: its
-- wait yields WAIT to whoever resumed it (coroutine.resume and a
-- coroutine.wrap function, below), which waits in its turn and resumes it.
local mapTask = setmetatable({}, { __mode = "k" })
local WAIT = {}
local yield = coroutine.yield
-- waitOnce waits once on what an await still waits for: calls (the host's
-- answers, which the cell yields for) or else the earliest timer's deadline
-- at, or else nothing the cell can see (a pending promise: it rests until
-- the host cuts it). Any other thread than the cell's (an item of a map, a
-- coroutine of the cell's code) tells its resumer, which waits for it.
local function waitOnce(calls, at)
    if not iscell() then
        yield(WAIT, calls, at)
    elseif calls then
        yieldwait(at or -1)
    else
        park(at or -1)
    end
end
local function await(hs)
    while true do
        local calls, at, promised = false, nil, false
        for _, h in ipairs(hs) do
            local mt = getmetatable(h)
            if mt == Timer then
                if not h.cancelled and h.deadline > kernel.clock and (at == nil or h.deadline < at) then at = h.deadline end
            elseif mt == Promise then
                if h.state == "pending" then promised = true end
            else
                settle(h)
                if not h.done then calls = true end
            end
        end
        if not calls and at == nil and not promised then return end
        waitOnce(calls, at)
    end
end
local stillRunning
-- A call in flight when the session saved comes back from the restore lost
-- (done, lost): awaiting it fails at once with CallLost, never waits.
local CallLost = { __tostring = function(e) return e.message end }
local function valueOf(h)
    local mt = getmetatable(h)
    if mt == Timer then
        if h.cancelled then error("TimerCancelled: the timer was cancelled before it rang", 0) end
        return h.deadline
    elseif mt == Promise then
        if h.state == "rejected" then error(h.value, 0) end
        return h.value
    end
    if h.lost then
        error(setmetatable({ name = "CallLost", call = h.call, tool = h.tool,
            message = "CallLost: tools." .. tostring(h.tool) .. " (" .. tostring(h.call) .. ") was in flight when the session saved and cannot settle after a restart" }, CallLost), 0)
    end
    if h.held then error(stillRunning(h.value), 0) end
    if not h.ok then error(h.value, 0) end
    return h.value
end
-- The cell's listing (l_listing), with what the prelude reads of it made at
-- its first use and kept on it: ids (id -> tool), prefix (each proper
-- prefix of a dotted id), reasons (withheld id -> reason) and told (the
-- listing's paths, sorted, or none). nil: the eval gave no listing, and
-- every name is a call, as before listings reached the VM.
local ROOT = { list = true, docs = true, all = true, await = true, start = true, map = true }
local KEYWORDS = {}
for _, k in ipairs({ "and", "break", "do", "else", "elseif", "end", "false", "for", "function", "if", "in", "local", "nil", "not", "or", "repeat", "return", "then", "true", "until", "while" }) do KEYWORDS[k] = true end
local function quote(s)
    return '"' .. (string.gsub(s, '[\\"]', '\\%0')) .. '"'
end
-- toolPath is the source that reaches id: tools.read, tools.handles.get,
-- tools["x-y"], or tools("list") for an id under a name tools keeps.
local function toolPath(id)
    if ROOT[string.match(id, "^[^.]*")] then return "tools(" .. quote(id) .. ")" end
    local out = "tools"
    for name in string.gmatch(id .. ".", "([^.]*)%.") do
        if string.match(name, "^[A-Za-z_][A-Za-z0-9_]*$") and not KEYWORDS[name] then
            out = out .. "." .. name
        else
            out = out .. "[" .. quote(name) .. "]"
        end
    end
    return out
end
local function listed()
    local L = listing()
    if L == nil or L.ids ~= nil then return L end
    local ids, prefix, reasons, paths = {}, {}, {}, {}
    for _, t in ipairs(L.tools or {}) do
        if type(t) == "table" and type(t.id) == "string" then
            ids[t.id] = t
            paths[#paths + 1] = toolPath(t.id)
            local p = string.match(t.id, "^(.*)%.[^.]*$")
            while p do
                prefix[p] = true
                p = string.match(p, "^(.*)%.[^.]*$")
            end
        end
    end
    for _, w in ipairs(L.withheld or {}) do
        if type(w) == "table" and type(w.id) == "string" and reasons[w.id] == nil then
            reasons[w.id] = type(w.reason) == "string" and w.reason or ""
        end
    end
    table.sort(paths)
    L.ids, L.prefix, L.reasons = ids, prefix, reasons
    L.told = #paths > 0 and table.concat(paths, ", ") or "none"
    return L
end
-- unknown raises why the cell has no tool id, in Bun's words.
local function unknown(L, id)
    local reason = L and L.reasons[id]
    local words = toolPath(id) .. " is not a tool here"
    if reason then words = toolPath(id) .. " is not offered to this agent: " .. (string.gsub(reason, "%.$", "")) end
    error(words .. ". Tools: " .. (L and L.told or "none"), 0)
end
local function caller(id, mode)
    if mode == "start" then return function(...) return start(id, "start", ...) end end
    return function(...)
        local h = start(id, "await", ...)
        await({ h })
        return valueOf(h)
    end
end
-- reach is what tools.<path> holds: a tool's call; a node for a proper
-- prefix of a dotted id, whose members go on along the path and which calls
-- the id when the path is one too; anything else fails here, naming it.
local function reach(path, mode)
    local L = listed()
    if L == nil then return caller(path, mode) end
    if L.prefix[path] then
        return setmetatable({}, {
            __index = function(_, key)
                if type(key) ~= "string" then return nil end
                return reach(path .. "." .. key, mode)
            end,
            __call = function(_, ...)
                if L.ids[path] then return caller(path, mode)(...) end
                local under = {}
                for _, t in ipairs(L.tools) do
                    if type(t) == "table" and type(t.id) == "string" and string.sub(t.id, 1, #path + 1) == path .. "." then under[#under + 1] = t.id end
                end
                error(toolPath(path) .. " is a namespace. Its tools: " .. table.concat(under, ", "), 0)
            end,
        })
    end
    if L.ids[path] then return caller(path, mode) end
    unknown(L, path)
end
local function copy(v)
    if type(v) ~= "table" then return v end
    local out = {}
    for k, x in pairs(v) do out[k] = copy(x) end
    return out
end
local tools = setmetatable({
    start = setmetatable({}, { __index = function(_, name)
        if type(name) ~= "string" then return nil end
        return reach(name, "start")
    end }),
    all = function(hs)
        await(hs)
        local out = {}
        for i, h in ipairs(hs) do out[i] = valueOf(h) end
        return out
    end,
    -- race returns the first handle to settle, leaving the others pending:
    -- an expired timer or settled promise first, then a settled call.
    race = function(hs)
        local wait = waitOnce
        while true do
            local calls, at, promised = false, nil, false
            for _, h in ipairs(hs) do
                if getmetatable(h) == Timer and (h.cancelled or h.deadline <= kernel.clock) then return valueOf(h) end
            end
            for _, h in ipairs(hs) do
                local mt = getmetatable(h)
                if mt == Timer then
                    if h.deadline > kernel.clock and (at == nil or h.deadline < at) then at = h.deadline end
                elseif mt == Promise then
                    if h.state ~= "pending" then return valueOf(h) end
                    promised = true
                else
                    settle(h)
                    if h.done then return valueOf(h) end
                    calls = true
                end
            end
            if not calls and at == nil and not promised then return end
            wait(calls, at)
        end
    end,
    await = function(h)
        await({ h })
        return valueOf(h)
    end,
    list = function()
        local L = listed()
        local out = {}
        for _, t in ipairs(L and L.tools or {}) do
            if type(t) == "table" and type(t.id) == "string" then out[#out + 1] = { id = t.id, description = t.description } end
        end
        return out
    end,
    docs = setmetatable({
        -- The host answers docs.search with its search of the cell's
        -- listing: the call no tool has, which the worker lets leave.
        search = function(query, limit)
            local args = { query = query == nil and "" or tostring(query) }
            if type(limit) == "number" then args.limit = limit end
            local h = start("docs.search", "await", args)
            await({ h })
            return valueOf(h)
        end,
    }, { __call = function(_, name)
        local id = tostring(name)
        local L = listed()
        local t = L and L.ids[id]
        if not t then unknown(L, id) end
        return { name = t.id, description = t.description, input = copy(t.input) }
    end }),
}, {
    __index = function(_, name)
        if type(name) ~= "string" then return nil end
        return reach(name, "await")
    end,
    __call = function(_, name)
        local id = tostring(name)
        local L = listed()
        if L and not L.ids[id] then unknown(L, id) end
        return caller(id, "await")
    end,
})
-- CallHandle is a call the host keeps running past its hold, as Bun's live
-- call handle (call-handle.ts): its data are its own fields, id, tool, state
-- (running, done, failed, stopped, declined, lost), runtimeMs and, once it
-- ended, value or error; its methods wait(ms), refresh() and stop() come
-- from its metatable, so a cell's value and a snapshot hold the data and a
-- restore gives the data alone. Each method calls tools.handles.<action>
-- with the handle's id through the cell's own listing, writes what it reads
-- into the handle and returns it. An await of a held call raises
-- StillRunning, { name, message, handle }, whose tostring is the message.
local CallHandle = {}
local function textOf(v)
    if type(v) == "string" then return v end
    return jsontext(v)
end
local function readInto(h, reading)
    if type(reading) ~= "table" then return h end
    local state = reading.state
    if state == "open" then
        h.state = "running"
    elseif state == "cancelled" then
        h.state = "stopped"
    elseif state == "settled" then
        local d = reading.disposition
        if d == "succeeded" then
            h.state, h.value = "done", reading.value
        elseif d == "lost" then
            h.state = "lost"
        elseif d == "declined" or d == "failed" then
            h.state, h.error = d, textOf(reading.value)
        end
    end
    return h
end
local function act(h, action, input)
    if h.id == "" then return h end
    return readInto(h, tools.handles[action](input))
end
local callMethods = {
    wait = function(h, ms)
        local input = { id = h.id }
        if ms ~= nil then input.ms = ms end
        return act(h, "wait", input)
    end,
    refresh = function(h)
        return act(h, "get", { id = h.id })
    end,
    stop = function(h)
        if h.state ~= "running" then return h end
        act(h, "cancel", { id = h.id })
        return act(h, "get", { id = h.id })
    end,
}
-- boundIndex is a handle metatable's __index over its methods (the call
-- handle's, the shell's and the subagent's): a method reads the same called
-- as held:refresh() or held.refresh().
local function boundIndex(methods)
    return function(h, key)
        local m = methods[key]
        if m == nil then return nil end
        return function(first, ...)
            if rawequal(first, h) then return m(h, ...) end
            return m(h, first, ...)
        end
    end
end
CallHandle.__index = boundIndex(callMethods)
-- kernel.after(ms) is a timer that rings at kernel.clock + ms: t:done() once
-- the clock reached its deadline (or it was cancelled), t:remaining() the ms
-- left, t:cancel() keeps it from ringing (awaiting it then fails with
-- TimerCancelled). kernel.sleep(ms) awaits kernel.after(ms). kernel.promise()
-- is a promise the cell settles once: p:resolve(v) and p:reject(err) answer
-- whether they settled it, p:done() whether it is settled. tools.await and
-- tools.all take either beside a call's handle.
local MAX_PENDING_TIMERS = 1024
local pendingTimers = {}
local pendingTimerCount = 0
local function sweepTimers()
    for t in pairs(pendingTimers) do
        if t.cancelled or type(t.deadline) ~= "number" or t.deadline <= kernel.clock then
            pendingTimers[t] = nil
            pendingTimerCount -= 1
        end
    end
end
local function trackTimer(t)
    if not t.cancelled and type(t.deadline) == "number" and t.deadline > kernel.clock and not pendingTimers[t] then
        pendingTimers[t] = true
        pendingTimerCount += 1
    end
end
local function trackRestoredTimers(tables)
    for _, v in pairs(tables) do
        if type(v) == "table" and getmetatable(v) == Timer then
            trackTimer(v)
        end
    end
end
Timer.__index = boundIndex({
    done = function(t) return t.cancelled or t.deadline <= kernel.clock end,
    remaining = function(t)
        if t.cancelled then return 0 end
        return math.max(0, t.deadline - kernel.clock)
    end,
    cancel = function(t)
        if not t.cancelled and t.deadline > kernel.clock then t.cancelled = true end
        if pendingTimers[t] then
            pendingTimers[t] = nil
            pendingTimerCount -= 1
        end
        return t
    end,
})
local function settlePromise(p, state, v)
    if p.state ~= "pending" then return false end
    p.state, p.value = state, v
    return true
end
Promise.__index = boundIndex({
    resolve = function(p, v) return settlePromise(p, "resolved", v) end,
    reject = function(p, err) return settlePromise(p, "rejected", err) end,
    done = function(p) return p.state ~= "pending" end,
})
local function after(ms)
    if type(ms) ~= "number" or ms ~= ms or ms < 0 or ms == math.huge then
        error("kernel.after takes a finite number of ms, 0 or more", 2)
    end
    local deadline = kernel.clock + math.floor(ms)
    if deadline > kernel.clock then
        if pendingTimerCount >= MAX_PENDING_TIMERS then sweepTimers() end
        if pendingTimerCount >= MAX_PENDING_TIMERS then
            error("TimerLimit: too many pending timers (max 1024)", 2)
        end
    end
    local t = setmetatable({ deadline = deadline, cancelled = false }, Timer)
    if deadline > kernel.clock then
        pendingTimers[t] = true
        pendingTimerCount += 1
    end
    return t
end
kernel.after = after
kernel.sleep = function(ms)
    local t = after(ms)
    await({ t })
    return valueOf(t)
end
kernel.promise = function()
    return setmetatable({ state = "pending" }, Promise)
end
local function callHandle(id, tool)
    return setmetatable({ id = id, tool = tool, state = "running", runtimeMs = 0 }, CallHandle)
end
local StillRunning = { __tostring = function(e) return e.message end }
stillRunning = function(v)
    local h = callHandle(tostring(v.held), type(v.tool) == "string" and v.tool or "call")
    return setmetatable({ name = "StillRunning", message = v.error, handle = h }, StillRunning)
end
-- tools.handles is the handles node: tools.handles.handle(id) builds a call
-- handle again from its id; any other member is the tool handles.<member>.
local handlesNode = setmetatable({
    handle = function(id)
        return callHandle(tostring(id), "call")
    end,
}, {
    __index = function(_, key)
        if type(key) ~= "string" then return nil end
        return reach("handles." .. key, "await")
    end,
    __call = function(_, ...)
        return reach("handles", "await")(...)
    end,
})
local toolsMeta = getmetatable(tools)
local toolsIndex = toolsMeta.__index
toolsMeta.__index = function(t, name)
    if name == "handles" then return handlesNode end
    return toolsIndex(t, name)
end
-- ShellHandle and SubagentHandle are the live handles of a shell and of a
-- subagent, as Bun's shell-handle.ts and subagent-handle.ts: tools.shell(input)
-- gives the shell tool's answer { id, state, exitCode?, signal?, runtimeMs,
-- output, next, truncated, backgrounded? } with the methods refresh(),
-- read(opts?), wait(ms?), kill() and stop(); tools.subagent(input) gives
-- { id, sessionID, description, agent, state, message, note, model? } with
-- stop(), read() and refresh() through the tool subagents. As a call handle,
-- the data are the handle's own fields and the methods its metatable's, so a
-- cell's value and a snapshot hold the data (the snapshot encoder takes the
-- two metatables as it takes CallHandle) and a restore gives the data alone;
-- tools.shell.handle(id) and tools.subagent.handle(sessionID) build a live one
-- again from its id, and tools.shell.list() and tools.subagent.list() one for
-- each. A method calls its tool through the cell's own listing, so a tool the
-- cell does not have fails with the listing's words. An answer that is not a
-- handle's shape (an action's plain answer) stays the data it is.
local MAX_HANDLE_OUTPUT_CHARS = 64 * 1024
local DEFAULT_WAIT_MS = 10 * 60 * 1000
local ShellHandle, SubagentHandle = {}, {}
local function plainRecord(v)
    return type(v) == "table" and getmetatable(v) == nil
end
local function isShell(v)
    return plainRecord(v) and type(v.id) == "string"
end
-- kept is output cut to its newest MAX_HANDLE_OUTPUT_CHARS characters, and
-- whether earlier output is missing from it (shell-handle.ts's kept).
local function kept(output, truncated)
    local n = utf8.len(output)
    if n == nil then
        if #output > MAX_HANDLE_OUTPUT_CHARS then return string.sub(output, -MAX_HANDLE_OUTPUT_CHARS), true end
        return output, truncated
    end
    if n > MAX_HANDLE_OUTPUT_CHARS then return string.sub(output, utf8.offset(output, -MAX_HANDLE_OUTPUT_CHARS)), true end
    return output, truncated
end
local function callShell(input)
    return reach("shell", "await")(input)
end
local function callSubagents(input)
    return reach("subagents", "await")(input)
end
-- shellUpdate calls the shell tool with the handle's id and writes the handle
-- it answers into this one. With follow, the answer shows what is new since
-- the last look, which goes after the output the handle holds when it starts
-- where that output ends (next); else the answer's output replaces it.
local function shellUpdate(h, input, follow)
    input.id = h.id
    local r = callShell(input)
    if not isShell(r) or type(r.output) ~= "string" then error("The shell tool did not return a handle for " .. h.id, 0) end
    local old, oldTruncated = h.output, h.truncated
    local continues = follow and type(old) == "string" and type(r.next) == "number" and type(h.next) == "number" and r.next - #r.output == h.next
    for k, v in pairs(r) do h[k] = v end
    if continues then h.output, h.truncated = kept(old .. r.output, oldTruncated == true or r.truncated == true) end
    return h
end
local shellMethods = {
    read = function(h, opts)
        local input = { action = "check" }
        local offset = type(opts) == "table" and opts.offset or nil
        local lines = type(opts) == "table" and opts.lines or nil
        input.offset, input.lines = offset, lines
        return shellUpdate(h, input, offset == nil and lines == nil)
    end,
    wait = function(h, ms)
        return shellUpdate(h, { action = "wait", ms = if ms == nil then DEFAULT_WAIT_MS else ms }, true)
    end,
    kill = function(h)
        return shellUpdate(h, { action = "kill" }, true)
    end,
    refresh = function(h)
        return shellUpdate(h, { action = "check" }, true)
    end,
}
shellMethods.stop = shellMethods.kill
ShellHandle.__index = boundIndex(shellMethods)
-- subagentUpdate calls subagents with the handle's sessionID and writes the
-- subagent it answers ({ subagents = { view } }) into this handle.
local function subagentUpdate(h, action)
    local r = callSubagents({ action = action, sessionID = h.sessionID })
    local list = plainRecord(r) and r.subagents
    local view = type(list) == "table" and list[1]
    if plainRecord(view) and view.sessionID == h.sessionID then
        for k, v in pairs(view) do h[k] = v end
    end
    return h
end
SubagentHandle.__index = boundIndex({
    stop = function(h) return subagentUpdate(h, "stop") end,
    read = function(h) return subagentUpdate(h, "get") end,
    refresh = function(h) return subagentUpdate(h, "get") end,
})
-- subagentOf is a subagent's view as its handle: id is its sessionID, and a
-- field the answer leaves out is what Bun's start gives it.
local function subagentOf(v, input)
    if v.id == nil then v.id = v.sessionID end
    local asked = plainRecord(input) and input or {}
    if v.description == nil then v.description = if type(asked.description) == "string" then asked.description else "" end
    if v.agent == nil then v.agent = if type(asked.agent) == "string" then asked.agent else "" end
    if v.state == nil then v.state = "running" end
    if v.message == nil then v.message = "" end
    if v.note == nil then v.note = "" end
    return setmetatable(v, SubagentHandle)
end
-- handleNode is tools.<tool> with the members list and handle; a listed tool
-- id <tool>.list or <tool>.handle wins over the member of that name.
local function handleNode(tool, members, wrap)
    return setmetatable({}, {
        __index = function(_, key)
            if type(key) ~= "string" then return nil end
            local L = listed()
            local member = members[key]
            if member ~= nil and not (L ~= nil and L.ids[tool .. "." .. key] ~= nil) then return member end
            return reach(tool .. "." .. key, "await")
        end,
        __call = function(_, input)
            return wrap(reach(tool, "await")(input), input)
        end,
    })
end
local shellNode = handleNode("shell", {
    handle = function(id)
        if type(id) ~= "string" then error("tools.shell.handle takes a shell's id", 0) end
        return setmetatable({ id = id, state = "running", runtimeMs = 0, output = "", next = 0, truncated = false }, ShellHandle)
    end,
    -- A list shows no output: each handle's output is empty and its next the
    -- output's size, so refresh() shows what is new since the last look.
    list = function()
        local r = callShell({ action = "list" })
        local shells = if plainRecord(r) and r.shells ~= nil then r.shells else r
        if type(shells) ~= "table" then error("The shell tool did not return a list of shells", 0) end
        local out = {}
        for i, entry in ipairs(shells) do
            if not isShell(entry) then error("The shell tool listed a shell without its state", 0) end
            local h = {}
            for k, v in pairs(entry) do h[k] = v end
            h.next, h.size, h.output, h.truncated = if type(entry.size) == "number" then entry.size else 0, nil, "", false
            out[i] = setmetatable(h, ShellHandle)
        end
        return out
    end,
}, function(r)
    if isShell(r) then setmetatable(r, ShellHandle) end
    return r
end)
local subagentNode = handleNode("subagent", {
    handle = function(sessionID)
        if type(sessionID) ~= "string" then error("tools.subagent.handle takes a subagent's sessionID", 0) end
        return subagentOf({ sessionID = sessionID })
    end,
    list = function()
        local r = callSubagents({ action = "list" })
        local list = plainRecord(r) and r.subagents
        local out = {}
        if type(list) == "table" then
            for i, view in ipairs(list) do
                if plainRecord(view) and type(view.sessionID) == "string" then out[#out + 1] = subagentOf(view) end
            end
        end
        return out
    end,
}, function(r, input)
    if plainRecord(r) and type(r.sessionID) == "string" and (r.id == nil or type(r.id) == "string") then return subagentOf(r, input) end
    return r
end)
-- dataHandles names each handle metatable a snapshot stores as data by its
-- tag, and each tag by its metatable: a restore gives the handle back its methods.
local dataHandles = {
    [CallHandle] = "call", [ShellHandle] = "shell", [SubagentHandle] = "subagent",
    call = CallHandle, shell = ShellHandle, subagent = SubagentHandle,
    [Timer] = "timer", [Promise] = "promise", timer = Timer, promise = Promise,
    -- A tools.start handle (Handle) is stored by the encoder's own form
    -- (SnapEncoder::wait); its tag only brings its metatable back.
    wait = Handle,
}
do
    local nodes = { shell = shellNode, subagent = subagentNode }
    local index = toolsMeta.__index
    toolsMeta.__index = function(t, name)
        local node = nodes[name]
        if node ~= nil then return node end
        return index(t, name)
    end
end
-- tools.map(items, fn, { concurrency? }) calls fn(item, index) for each
-- item of a list, at most concurrency at once (32 when left out, the
-- worker's bound on open calls), and returns one { ok = true, value = V }
-- or { ok = false, error = TEXT } an item, in the items' order: one failure
-- never raises. Each map appends its ledger, { items = N, state = {...} }
-- (state[i]: nil not started, "started", or the item's settled result), to
-- mapsByCell[the cell], which the runner clears when the cell ends.
local mapsByCell = {}
local MAP_CONCURRENCY = 32
local create, resume, status = coroutine.create, coroutine.resume, coroutine.status
local function map(items, fn, opts)
    local n = 0
    local list = type(items) == "table" and getmetatable(items) ~= Handle and type(fn) == "function"
    if list then
        for k in pairs(items) do
            n += 1
            if type(k) ~= "number" or k ~= math.floor(k) or k < 1 then list = false break end
        end
        for i = 1, n do
            if items[i] == nil then list = false break end
        end
    end
    if not list then error("tools.map takes a list of items, then a function of one", 0) end
    local limit = MAP_CONCURRENCY
    if opts ~= nil then
        local c = type(opts) == "table" and opts.concurrency
        if type(opts) ~= "table" or (c ~= nil and (type(c) ~= "number" or c < 1 or c ~= math.floor(c) or c == math.huge)) then
            error("tools.map's concurrency is a whole number of 1 or more", 0)
        end
        limit = c or limit
    end
    local key = cellkey()
    local ledger = { items = n, state = {}, list = items, held = {} }
    local maps = mapsByCell[key]
    if not maps then
        maps = {}
        mapsByCell[key] = maps
    end
    maps[#maps + 1] = ledger
    local out, active, nextItem = {}, {}, 1
    while nextItem <= n or #active > 0 do
        while #active < limit and nextItem <= n do
            local i = nextItem
            nextItem += 1
            local co = create(function() return fn(items[i], i) end)
            mapTask[co] = ledger
            ledger.state[i] = "started"
            active[#active + 1] = { i = i, co = co }
        end
        -- Resume each running item once; one that ends is settled, and
        -- the map waits with its caller only when every item waits.
        local again, still, calls, soonest = false, {}, false, nil
        for _, a in ipairs(active) do
            local ok, v, c, at = resume(a.co)
            if status(a.co) == "dead" then
                mapTask[a.co] = nil
                local r = if ok then { ok = true, value = v } else { ok = false, error = tostring(v) }
                out[a.i] = r
                ledger.state[a.i] = r
                if not ok and getmetatable(v) == StillRunning then ledger.held[a.i] = v.handle.id end
                again = true
            else
                if v ~= WAIT then
                    again = true
                else
                    calls = calls or c
                    if at ~= nil and (soonest == nil or at < soonest) then soonest = at end
                end
                still[#still + 1] = a
            end
        end
        active = still
        if not again and #active > 0 then waitOnce(calls, soonest) end
    end
    ledger.done = true
    return out
end
rawset(tools, "map", map)
-- ledgers(key) is the record of each map of the cell key that had not
-- returned, as the cut frame's maps write them (Bun's MapRecord), one JSON
-- text each, and forgets the cell's ledgers: an item's index is the one fn
-- saw, from 1; finished holds an item's value (a failure's text), started
-- an item whose call the host keeps as a handle (its fn failed with
-- StillRunning), and remaining the items pending or not started, in order.
-- A value that is not data is written as its tostring.
local function jsonOfValue(v)
    local ok, t = pcall(jsontext, v)
    if ok then return t end
    return jsontext(tostring(v))
end
local function ledgers(key)
    local maps = mapsByCell[key] or {}
    mapsByCell[key] = nil
    local out = {}
    for _, m in ipairs(maps) do
        if not m.done then
            local finished, pending, started, notStarted, remaining = {}, {}, {}, {}, {}
            for i = 1, m.items do
                local st = m.state[i]
                if m.held[i] ~= nil then
                    started[#started + 1] = '{"index":' .. i .. ',"handle":' .. jsontext(tostring(m.held[i])) .. "}"
                elseif st == nil then
                    notStarted[#notStarted + 1] = tostring(i)
                    remaining[#remaining + 1] = jsonOfValue(m.list[i])
                elseif st == "started" then
                    pending[#pending + 1] = tostring(i)
                    remaining[#remaining + 1] = jsonOfValue(m.list[i])
                else
                    local v = if st.ok then st.value else st.error
                    finished[#finished + 1] = '{"index":' .. i .. ',"value":' .. jsonOfValue(v) .. "}"
                end
            end
            out[#out + 1] = '{"items":' .. m.items .. ',"finished":[' .. table.concat(finished, ",") .. '],"pending":[' .. table.concat(pending, ",") .. '],"started":[' .. table.concat(started, ",") .. '],"notStarted":[' .. table.concat(notStarted, ",") .. '],"remaining":[' .. table.concat(remaining, ",") .. "]}"
        end
    end
    return "[" .. table.concat(out, ",") .. "]"
end
local function resolve(v, seen)
    if getmetatable(v) == Handle then return v.value end
    if getmetatable(v) == Promise and v.state == "resolved" then return v.value end
    if type(v) ~= "table" or seen[v] then return v end
    seen[v] = true
    local out = {}
    for k, x in pairs(v) do out[k] = resolve(x, seen) end
    return out
end
local function runner(fn)
    local key = cellkey()
    local r = table.pack(pcall(fn))
    local list = byCell[key] or {}
    byCell[key] = nil
    mapsByCell[key] = nil
    if not r[1] then error(r[2], 0) end
    await(list)
    for i = 2, r.n do r[i] = resolve(r[i], {}) end
    return table.unpack(r, 2, r.n)
end
-- coroutine.resume and coroutine.wrap resume a coroutine of the cell's code
-- until it yields its own values or ends: a wait of its (WAIT, from
-- waitOnce) is waited here, as this thread waits, and the coroutine is
-- resumed again with no values, so a coroutine awaits host calls and timers
-- as the cell does and its caller sees only coroutine.yield's values. Set
-- after tools.map, whose items yield their waits to it.
local rawResume, rawCreate = coroutine.resume, coroutine.create
local pack, unpack = table.pack, table.unpack
local function resumed(co, ok, first, ...)
    if not ok or first ~= WAIT then return ok, first, ... end
    waitOnce(...)
    while true do
        local r = pack(rawResume(co))
        if not r[1] or r[2] ~= WAIT then return unpack(r, 1, r.n) end
        waitOnce(r[3], r[4])
    end
end
local function resume(co, ...)
    return resumed(co, rawResume(co, ...))
end
local function wrapped(ok, ...)
    if ok then return ... end
    error((...), 0)
end
coroutine.resume = resume
coroutine.wrap = function(fn)
    if type(fn) ~= "function" then error("invalid argument #1 to 'wrap' (function expected, got " .. type(fn) .. ")", 0) end
    local co = rawCreate(fn)
    return function(...)
        return wrapped(resume(co, ...))
    end
end
return tools, runner, Handle, CallHandle, dataHandles, ledgers, trackRestoredTimers
)lua";


// ---------------------------------------------------------------------------
// The snapshot codec: the session's data globals as JSON and back, losing
// nothing a cell can observe. It is the worker's own encoding (opaque to the
// host, which stores each binding's value as it came):
//   true, false                 a boolean
//   a JSON number               a finite number other than -0 (%.17g, exact)
//   {"t":"num","v":"nan"|"inf"|"-inf"|"-0"}   the numbers JSON cannot write
//   a JSON string               a string that is valid UTF-8
//   {"t":"bytes","b64":B}       any other string, by its bytes
//   {"t":"buffer","b64":B}      a buffer, by its bytes
//   {"t":"vector","v":[X,Y,Z]}  a vector, each component a number as above
//   {"t":"table","id":N,"array":[V...],"hash":[[K,V]...]}  a table: its values
//       at 1..n (n the first missing index), then every other pair; N numbers
//       the tables of one binding in the order the encoder meets them
//   {"t":"ref","id":N}          a table met before in the same binding (a
//       table held twice, or a cycle)
//   {"t":"fn","code":SOURCE}    a global whose value is still the function
//       its cell's declaration made (kp_session::declared), by that
//       declaration's source; a restore runs the source again (only as a
//       whole binding: nested in a table it is not read). A worker that
//       does not know the tag skips the binding as one it cannot read.
// A binding that holds a function anywhere is omitted as "function"; a
// thread, a userdata or a call handle "live"; a table with another metatable
// "unsupported" (a held call's CallHandle, a shell's ShellHandle and a subagent's SubagentHandle are their fields, as a table); nesting past SNAP_DEPTH "too-deep"; a value whose text is
// over SNAP_BINDING_BYTES (the host's MAX_BINDING_BYTES) "too-large".
// ---------------------------------------------------------------------------

const int SNAP_DEPTH = 100;
// A restored coroutine's stack is at most this many slots (Luau's own
// bound, MAX_STACK_SIZE, is 64 Mi; a stack this deep is no generator's).
const long MAX_RESTORED_STACK = 1000000;
const size_t SNAP_BINDING_BYTES = 16 * 1024 * 1024;

bool utf8_valid(const unsigned char* s, size_t n) {
    size_t i = 0;
    while (i < n) {
        unsigned c = s[i];
        if (c < 0x80) { ++i; continue; }
        int len = 0;
        unsigned cp = 0;
        if ((c & 0xE0) == 0xC0) { len = 2; cp = c & 0x1F; }
        else if ((c & 0xF0) == 0xE0) { len = 3; cp = c & 0x0F; }
        else if ((c & 0xF8) == 0xF0) { len = 4; cp = c & 0x07; }
        else return false;
        if (i + len > n) return false;
        for (int k = 1; k < len; ++k) {
            unsigned d = s[i + k];
            if ((d & 0xC0) != 0x80) return false;
            cp = (cp << 6) | (d & 0x3F);
        }
        if ((len == 2 && cp < 0x80) || (len == 3 && cp < 0x800) || (len == 4 && cp < 0x10000) || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF)) return false;
        i += len;
    }
    return true;
}

const char* B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

bool b64_decode(const std::string& in, std::string& out) {
    if (in.size() % 4 != 0) return false;
    out.clear();
    for (size_t i = 0; i < in.size(); i += 4) {
        unsigned v = 0;
        int pad = 0;
        for (int k = 0; k < 4; ++k) {
            char c = in[i + k];
            const char* at = c == '=' ? nullptr : std::strchr(B64, c);
            if (c == '=') {
                if (i + 4 != in.size() || k < 2) return false;
                ++pad;
            } else if (!at || !c || pad) {
                return false;
            }
            v = (v << 6) | (at ? static_cast<unsigned>(at - B64) : 0);
        }
        out.push_back(static_cast<char>((v >> 16) & 0xFF));
        if (pad < 2) out.push_back(static_cast<char>((v >> 8) & 0xFF));
        if (pad < 1) out.push_back(static_cast<char>(v & 0xFF));
    }
    return true;
}

// snap_number_into writes a number as the snapshot codec spells it: a finite
// number other than -0 as dump_json writes it, the others tagged.
void snap_number_into(double d, std::string& out) {
    const char* word = nullptr;
    if (d != d) word = "nan";
    else if (d == 1.0 / 0.0) word = "inf";
    else if (d == -1.0 / 0.0) word = "-inf";
    else if (d == 0.0 && std::signbit(d)) word = "-0";
    if (word) {
        out += "{\"t\":\"num\",\"v\":\"";
        out += word;
        out += "\"}";
        return;
    }
    char buf[64];
    double intpart;
    if (std::modf(d, &intpart) == 0.0 && d >= -9e15 && d <= 9e15) {
        std::snprintf(buf, sizeof(buf), "%.0f", d);
    } else {
        std::snprintf(buf, sizeof(buf), "%.17g", d);
    }
    out += buf;
}

// b64_into writes p's bytes as a JSON string of their base64.
void b64_into(const unsigned char* p, size_t n, std::string& out) {
    out.push_back('"');
    for (size_t i = 0; i < n; i += 3) {
        unsigned v = p[i] << 16;
        if (i + 1 < n) v |= p[i + 1] << 8;
        if (i + 2 < n) v |= p[i + 2];
        out.push_back(B64[(v >> 18) & 63]);
        out.push_back(B64[(v >> 12) & 63]);
        out.push_back(i + 1 < n ? B64[(v >> 6) & 63] : '=');
        out.push_back(i + 2 < n ? B64[v & 63] : '=');
    }
    out.push_back('"');
}

// SnapEncoder writes one binding's encoding into out, from start, as text
// (the members of a tagged form in key order, as dump_json wrote them); why
// names the omission when it fails, and the caller cuts out back to start.
// A text past SNAP_BINDING_BYTES stops it early as "too-large".
struct SnapEncoder {
    lua_State* L;
    int handle_ref;
    std::string& out;
    size_t start;
    std::map<const void*, int> ids;
    std::string why;

    bool too_large() {
        if (out.size() - start <= SNAP_BINDING_BYTES) return false;
        why = "too-large";
        return true;
    }

    bool enc(int idx, int depth) {
        if (depth > SNAP_DEPTH) { why = "too-deep"; return false; }
        if (too_large()) return false;
        luaL_checkstack(L, 6, "snapshot: the stack cannot grow");
        idx = lua_absindex(L, idx);
        switch (lua_type(L, idx)) {
            case LUA_TNIL:
                out += "null";
                return true;
            case LUA_TBOOLEAN:
                out += lua_toboolean(L, idx) != 0 ? "true" : "false";
                return true;
            case LUA_TNUMBER:
                snap_number_into(lua_tonumber(L, idx), out);
                return true;
            case LUA_TSTRING: {
                size_t len = 0;
                const char* p = lua_tolstring(L, idx, &len);
                if (utf8_valid(reinterpret_cast<const unsigned char*>(p), len)) {
                    escape_json_str(std::string(p, len), out);
                } else {
                    out += "{\"b64\":";
                    b64_into(reinterpret_cast<const unsigned char*>(p), len, out);
                    out += ",\"t\":\"bytes\"}";
                }
                return true;
            }
            case LUA_TBUFFER: {
                size_t len = 0;
                void* p = lua_tobuffer(L, idx, &len);
                out += "{\"b64\":";
                b64_into(static_cast<const unsigned char*>(p), len, out);
                out += ",\"t\":\"buffer\"}";
                return true;
            }
            case LUA_TVECTOR: {
                const LUA_VECTOR_TYPE* v = lua_tovector(L, idx);
                out += "{\"t\":\"vector\",\"v\":[";
                for (int i = 0; i < LUA_VECTOR_SIZE; ++i) {
                    if (i > 0) out.push_back(',');
                    snap_number_into(static_cast<double>(v[i]), out);
                }
                out += "]}";
                return true;
            }
            case LUA_TFUNCTION:
                return function(idx, depth);
            case LUA_TTABLE:
                return table(idx, depth);
            case LUA_TTHREAD:
                return thread(idx, depth);
            case LUA_TUSERDATA:
                why = "unsupported";
                return false;
            default:
                why = "live";
                return false;
        }
    }

    // seen writes a reference to a value this binding already wrote.
    bool seen(const void* key) {
        auto it = ids.find(key);
        if (it == ids.end()) return false;
        out += "{\"id\":" + std::to_string(it->second) + ",\"t\":\"ref\"}";
        return true;
    }

    int next_id(const void* key) {
        int id = static_cast<int>(ids.size()) + 1;
        ids[key] = id;
        return id;
    }

    // tagged closes a tagged table whose array was written.
    void tagged(const char* handle, int id) {
        out += "],\"handle\":\"";
        out += handle;
        out += "\",\"hash\":[],\"id\":" + std::to_string(id) + ",\"t\":\"table\"}";
    }

    // builtin writes a built-in function or library table of the session
    // (kp_session::builtin_names) as its name, {"array":[NAME],"handle":
    // "builtin",...}; it answers false for any other value.
    bool builtin(int idx) {
        const void* p = lua_topointer(L, idx);
        kp_session* s = session_of(L);
        auto it = s->builtin_names.find(p);
        if (it == s->builtin_names.end()) return false;
        if (seen(p)) return true;
        int id = next_id(p);
        out += "{\"array\":[";
        escape_json_str(it->second, out);
        tagged("builtin", id);
        return true;
    }

    // function writes a function: a built-in as its name; a Luau closure a
    // cell (or a restore) loaded as {"array":[CHUNK,PROTO,UPVALUE...],
    // "handle":"fn",...}, where CHUNK is its chunk's source, written once per
    // binding ({"array":[SOURCE],"handle":"chunk",...}, then a ref), PROTO
    // the compiler's number of its prototype in that chunk, and each
    // upvalue a value it captured, or a local it shares with the closures
    // that captured it too ({"array":[VALUE],"handle":"upval",...}, then a
    // ref). Its id is taken before its upvalues, so a closure that captured
    // itself refers to itself. A function the prelude made that has no name
    // (register_prelude: a coroutine.wrap function, the function a tool's
    // name gives, one a coroutine waits in) is {"array":[PROTO,UPVALUE...],
    // "handle":"pfn",...}, PROTO its prototype's number in the prelude, and
    // a local of the prelude's own as {"name":NAME,"t":"puv"}. Any other
    // function (a C closure with state of its own) is omitted as "function".
    bool function(int idx, int depth) {
        if (builtin(idx)) return true;
        if (lua_iscfunction(L, idx)) { why = "function"; return false; }
        const auto* cl = static_cast<const Closure*>(lua_topointer(L, idx));
        kp_session* s = session_of(L);
        const bool prelude = s->prelude_protos.count(cl->l.p) > 0;
        const auto* src = static_cast<const std::string*>(cl->l.p->userdata);
        if (!prelude && (!src || !utf8_valid(reinterpret_cast<const unsigned char*>(src->data()), src->size()))) { why = "function"; return false; }
        if (seen(cl)) return true;
        int id = next_id(cl);
        out += "{\"array\":[";
        if (prelude) {
            out += std::to_string(cl->l.p->bytecodeid);
        } else {
            if (!seen(src)) {
                int cid = next_id(src);
                out += "{\"array\":[";
                escape_json_str(*src, out);
                tagged("chunk", cid);
            }
            out += "," + std::to_string(cl->l.p->bytecodeid);
        }
        for (int i = 0; i < cl->nupvalues; ++i) {
            if (too_large()) return false;
            out.push_back(',');
            const TValue* r = &cl->l.uprefs[i];
            if (prelude && ttisupval(r)) {
                auto pu = s->prelude_upvals.find(upvalue(r));
                if (pu != s->prelude_upvals.end()) {
                    out += "{\"name\":";
                    escape_json_str(pu->second, out);
                    out += ",\"t\":\"puv\"}";
                    continue;
                }
            }
            if (!lua_getupvalue(L, idx, i + 1)) lua_pushnil(L);
            bool ok;
            if (ttisupval(r)) {
                const UpVal* uv = upvalue(r);
                if (seen(uv)) {
                    ok = true;
                } else {
                    int uid = next_id(uv);
                    out += "{\"array\":[";
                    ok = enc(-1, depth + 1);
                    if (ok) tagged("upval", uid);
                }
            } else {
                ok = enc(-1, depth + 1);
            }
            lua_pop(L, 1);
            if (!ok) return false;
        }
        tagged(prelude ? "pfn" : "fn", id);
        return true;
    }

    // slot pushes the value at the stack slot v of another thread.
    void slot(const TValue* v) {
        luaC_threadbarrier(L);
        setobj2s(L, L->top, v);
        L->top++;
    }

    // thread writes a coroutine of the cell's code in one of three states:
    // {"id":N,"state":"dead","t":"thread"} once it ended (or failed);
    // {"entry":F,"id":N,"state":"initial","t":"thread"} before its first
    // resume, F the function it runs; and suspended at a coroutine.yield,
    // {"frames":[[FUNC,BASE,TOP,NRESULTS,FLAGS,PC]...],"id":N,"open":[[SLOT,
    // UPVAL]...],"stack":[V...],"state":"suspended","t":"thread"}: each
    // Luau call frame from the first (its slots, the results its caller
    // wants, its flags and its instruction, the yield's frame last), the
    // locals other closures share (an upvalue id, as a closure's "upval"
    // names it, and the slot the local lives in) and every slot of its stack.
    // A thread running or resuming another, the session's or a cell's own,
    // one with coroutine.finally's finalizers or a frame that is not a Luau
    // function's (a C function's, a metamethod's, a pcall's), or one whose
    // stack holds a value the snapshot cannot store, is omitted as "live".
    bool thread(int idx, int depth) {
        lua_State* co = lua_tothread(L, idx);
        if (seen(co)) return true;
        kp_session* s = session_of(L);
        int st = lua_costatus(L, co);
        if (co == s->S || co == s->running || co == lua_mainthread(L) || co->finalizers ||
            (st != LUA_COSUS && st != LUA_COFIN && st != LUA_COERR)) {
            why = "live";
            return false;
        }
        for (const auto& c : s->cells) {
            if (c.second.T == co && st != LUA_COFIN && st != LUA_COERR) { why = "live"; return false; }
        }
        int id = next_id(co);
        auto live = [&]() {
            if (why != "too-large" && why != "too-deep") why = "live";
            return false;
        };
        if (st != LUA_COSUS) {
            out += "{\"id\":" + std::to_string(id) + ",\"state\":\"dead\",\"t\":\"thread\"}";
            return true;
        }
        if (co->status == LUA_OK) {
            if (co->ci != co->base_ci || co->top != co->base + 1) return live();
            out += "{\"entry\":";
            slot(co->base);
            bool ok = enc(-1, depth + 1);
            lua_pop(L, 1);
            if (!ok) return live();
            out += ",\"id\":" + std::to_string(id) + ",\"state\":\"initial\",\"t\":\"thread\"}";
            return true;
        }
        // Suspended: Luau frames 1..K-1 under coroutine.yield's frame K.
        int k = static_cast<int>(co->ci - co->base_ci);
        if (k < 2 || co->base != co->ci->base || co->top != co->base || co->ci->flags != 0) return live();
        auto yield = s->builtin_refs.find("coroutine.yield");
        if (yield == s->builtin_refs.end()) return live();
        lua_getref(L, yield->second);
        const void* yield_fn = lua_topointer(L, -1);
        lua_pop(L, 1);
        if (!ttisfunction(co->ci->func) || clvalue(co->ci->func) != yield_fn) return live();
        std::string frames = "[";
        for (int i = 1; i <= k; ++i) {
            const CallInfo* ci = co->base_ci + i;
            long pc = 0;
            if (i < k) {
                if (!ttisfunction(ci->func) || clvalue(ci->func)->isC) return live();
                const Proto* p = clvalue(ci->func)->l.p;
                if (ci->p != p || ci->flags != (i == 1 ? unsigned(LUA_CALLINFO_RETURN) : 0u)) return live();
                pc = static_cast<long>(ci->savedpc - p->code);
                if (pc < 1 || pc > p->sizecode) return live();
            }
            if (i > 1) frames.push_back(',');
            frames += "[" + std::to_string(ci->func - co->stack) + "," + std::to_string(ci->base - co->stack) + "," +
                      std::to_string(ci->top - co->stack) + "," + std::to_string(ci->nresults) + "," +
                      std::to_string(ci->flags) + "," + std::to_string(pc) + "]";
        }
        frames += "]";
        out += "{\"frames\":" + frames + ",\"id\":" + std::to_string(id) + ",\"open\":[";
        int n = static_cast<int>(co->top - co->stack);
        bool first = true;
        for (const UpVal* uv = co->openupval; uv; uv = uv->u.open.threadnext) {
            long at = static_cast<long>(uv->v - co->stack);
            if (at < 1 || at >= n) return live();
            auto it = ids.find(uv);
            int uid = it != ids.end() ? it->second : next_id(uv);
            if (!first) out.push_back(',');
            first = false;
            out += "[" + std::to_string(at) + "," + std::to_string(uid) + "]";
        }
        out += "],\"stack\":[";
        for (int i = 0; i < n; ++i) {
            if (too_large()) return false;
            if (i > 0) out.push_back(',');
            slot(co->stack + i);
            bool ok = enc(-1, depth + 1);
            lua_pop(L, 1);
            if (!ok) return live();
        }
        out += "],\"state\":\"suspended\",\"t\":\"thread\"}";
        return true;
    }

    bool table(int idx, int depth) {
        if (builtin(idx)) return true;
        std::string tag;
        bool user_mt = false;
        if (lua_getmetatable(L, idx)) {
            // A held call's handle (CallHandle) is data: its fields, raw,
            // and its tag, so a restore gives it back its methods.
            lua_getref(L, session_of(L)->call_handle_ref);
            bool call = lua_rawequal(L, -1, -2) != 0;
            lua_pop(L, 1);
            if (call) tag = "call";
            // So are a shell's and a subagent's handle: the prelude's
            // dataHandles maps the three metatables to their tags.
            lua_getref(L, session_of(L)->data_handles_ref);
            if (lua_istable(L, -1)) {
                lua_pushvalue(L, -2);
                lua_rawget(L, -2);
                if (lua_type(L, -1) == LUA_TSTRING) {
                    call = true;
                    tag = lua_tostring(L, -1);
                }
                lua_pop(L, 1);
            }
            lua_pop(L, 1);
            lua_getref(L, handle_ref);
            bool handle = lua_rawequal(L, -1, -2) != 0;
            lua_pop(L, 2);
            if (handle) return wait(idx, depth);
            // Any other metatable is the table's own (a class's methods
            // and getters): it is written after the table's id as "mt".
            user_mt = !call;
        }
        const void* ptr = lua_topointer(L, idx);
        auto seen = ids.find(ptr);
        if (seen != ids.end()) {
            out += "{\"id\":" + std::to_string(seen->second) + ",\"t\":\"ref\"}";
            return true;
        }
        int id = static_cast<int>(ids.size()) + 1;
        ids[ptr] = id;
        out += "{\"array\":[";
        int n = 0;
        for (;;) {
            lua_rawgeti(L, idx, n + 1);
            if (lua_isnil(L, -1)) { lua_pop(L, 1); break; }
            if (n > 0) out.push_back(',');
            bool ok = enc(-1, depth + 1);
            lua_pop(L, 1);
            if (!ok) return false;
            ++n;
        }
        out += "],";
        if (!tag.empty()) out += "\"handle\":\"" + tag + "\",";
        out += "\"hash\":[";
        bool first = true;
        lua_pushnil(L);
        while (lua_next(L, idx) != 0) {
            if (lua_type(L, -2) == LUA_TNUMBER) {
                double k = lua_tonumber(L, -2);
                if (k >= 1 && k <= n && k == static_cast<double>(static_cast<int>(k))) { lua_pop(L, 1); continue; }
            }
            if (!first) out.push_back(',');
            first = false;
            out.push_back('[');
            if (!enc(-2, depth + 1)) { lua_pop(L, 2); return false; }
            out.push_back(',');
            if (!enc(-1, depth + 1)) { lua_pop(L, 2); return false; }
            out.push_back(']');
            lua_pop(L, 1);
        }
        out += "],\"id\":" + std::to_string(id);
        if (user_mt) {
            out += ",\"mt\":";
            lua_getmetatable(L, idx);
            bool ok = enc(-1, depth + 1);
            lua_pop(L, 1);
            if (!ok) return false;
        }
        // A frozen table (table.freeze) stays frozen.
        if (lua_getreadonly(L, idx)) out += ",\"ro\":true";
        out += ",\"t\":\"table\"}";
        return true;
    }

    // raw pushes t[key], raw, for the table at idx.
    void raw(int idx, const char* key) {
        lua_pushstring(L, key);
        lua_rawget(L, idx);
    }

    // member writes one hash pair ["key",value] of the value at the top of
    // the stack, which it pops; first is false after the first pair.
    bool member(const char* key, bool& first, int depth) {
        if (!first) out.push_back(',');
        first = false;
        out += "[\"";
        out += key;
        out += "\",";
        bool ok = enc(-1, depth + 1);
        lua_pop(L, 1);
        out.push_back(']');
        return ok;
    }

    // wait writes a tools.start handle (Handle) as a table tagged "wait"
    // that holds its outcome, read without taking it: a settled call's done,
    // ok, value and held (the value a held call failed with) from the handle
    // or, when the runner has not taken it yet, from the session's results;
    // a call still in flight is written lost, with its call and tool, so a
    // restart fails its await with CallLost instead of waiting forever.
    bool wait(int idx, int depth) {
        const void* ptr = lua_topointer(L, idx);
        auto seen = ids.find(ptr);
        if (seen != ids.end()) {
            out += "{\"id\":" + std::to_string(seen->second) + ",\"t\":\"ref\"}";
            return true;
        }
        int id = static_cast<int>(ids.size()) + 1;
        ids[ptr] = id;
        kp_session* s = session_of(L);
        raw(idx, "done");
        bool done = lua_toboolean(L, -1) != 0;
        lua_pop(L, 1);
        bool ok = false, held = false, lost = false, value = false;
        if (done) {
            raw(idx, "ok");
            ok = lua_toboolean(L, -1) != 0;
            raw(idx, "held");
            held = lua_toboolean(L, -1) != 0;
            raw(idx, "lost");
            lost = lua_toboolean(L, -1) != 0;
            lua_pop(L, 3);
            if (!lost) {
                raw(idx, "value");
                value = true;
            }
        } else {
            raw(idx, "n");
            auto it = lua_type(L, -1) == LUA_TNUMBER ? s->results.find(static_cast<int64_t>(lua_tonumber(L, -1))) : s->results.end();
            lua_pop(L, 1);
            if (it == s->results.end()) {
                lost = true;
            } else {
                ok = it->second.first;
                held = s->held.count(it->first) > 0;
                push_json(L, it->second.second);
                value = true;
            }
        }
        int v = lua_gettop(L);
        out += "{\"array\":[],\"handle\":\"wait\",\"hash\":[";
        bool first = true;
        bool fine = true;
        lua_pushboolean(L, 1);
        fine = fine && member("done", first, depth);
        lua_pushboolean(L, ok ? 1 : 0);
        fine = fine && member("ok", first, depth);
        lua_pushboolean(L, lost ? 1 : 0);
        fine = fine && member("lost", first, depth);
        if (held) {
            lua_pushboolean(L, 1);
            fine = fine && member("held", first, depth);
        }
        for (const char* key : {"call", "tool"}) {
            if (!fine) break;
            raw(idx, key);
            if (lua_isnil(L, -1)) { lua_pop(L, 1); continue; }
            fine = member(key, first, depth);
        }
        if (fine && value && !lua_isnil(L, v)) {
            lua_pushvalue(L, v);
            fine = member("value", first, depth);
        }
        if (value) lua_remove(L, v);
        if (fine) out += "],\"id\":" + std::to_string(id) + ",\"t\":\"table\"}";
        return fine;
    }
};

bool snap_number_of(const JsonVal& v, double& out) {
    if (v.kind == JsonVal::JNum) { out = v.n; return true; }
    const JsonVal* t = v.get("t");
    const JsonVal* w = v.get("v");
    if (!t || t->as_str() != "num" || !w) return false;
    std::string word = w->as_str();
    if (word == "nan") out = std::nan("");
    else if (word == "inf") out = 1.0 / 0.0;
    else if (word == "-inf") out = -1.0 / 0.0;
    else if (word == "-0") out = -0.0;
    else return false;
    return true;
}

// snap_handle_meta pushes the prelude metatable of a handle's tag ("call",
// "shell", "subagent" or "wait", a tools.start handle) and answers true; an unknown tag pushes nothing and
// answers false, so a corrupt frame is skipped.
bool snap_handle_meta(lua_State* L, const std::string& tag) {
    if (tag != "call" && tag != "shell" && tag != "subagent" && tag != "wait" && tag != "timer" && tag != "promise") return false;
    lua_getref(L, session_of(L)->data_handles_ref);
    if (!lua_istable(L, -1)) { lua_pop(L, 1); return false; }
    lua_pushlstring(L, tag.data(), tag.size());
    lua_rawget(L, -2);
    lua_remove(L, -2);
    if (lua_istable(L, -1)) {
        if (tag == "timer") session_of(L)->saw_restored_timer = true;
        return true;
    }
    lua_pop(L, 1);
    return false;
}

// SnapDecoder pushes the value a binding's encoding spells; tables is the
// stack index of a table from id to the table it names. On failure it pushes
// nothing.
struct SnapDecoder {
    lua_State* L;
    int tables;
    std::map<int, UpVal*> upvals; // the shared locals read so far, by id
    std::map<int, std::vector<std::pair<Closure*, int>>> users; // each closure (and its upvalue's index) that holds upvals[id]

    bool dec(const JsonVal& v, int depth) {
        if (depth > SNAP_DEPTH + 1) return false;
        luaL_checkstack(L, 6, "restore: the stack cannot grow");
        int top = lua_gettop(L);
        switch (v.kind) {
            case JsonVal::JBool: lua_pushboolean(L, v.b ? 1 : 0); return true;
            case JsonVal::JNum: lua_pushnumber(L, v.n); return true;
            case JsonVal::JStr: lua_pushlstring(L, v.s.data(), v.s.size()); return true;
            case JsonVal::JObj: break;
            default: return false;
        }
        std::string t = v.get("t") ? v.get("t")->as_str() : "";
        if (t == "num") {
            double d = 0;
            if (!snap_number_of(v, d)) return false;
            lua_pushnumber(L, d);
            return true;
        }
        if (t == "bytes" || t == "buffer") {
            const JsonVal* b = v.get("b64");
            std::string bytes;
            if (!b || b->kind != JsonVal::JStr || !b64_decode(b->s, bytes)) return false;
            if (t == "bytes") {
                lua_pushlstring(L, bytes.data(), bytes.size());
            } else {
                void* p = lua_newbuffer(L, bytes.size());
                if (!bytes.empty()) std::memcpy(p, bytes.data(), bytes.size());
            }
            return true;
        }
        if (t == "vector") {
            const JsonVal* c = v.get("v");
            if (!c || c->kind != JsonVal::JArr || c->arr.size() != LUA_VECTOR_SIZE) return false;
            double d[4] = {0, 0, 0, 0};
            for (int i = 0; i < LUA_VECTOR_SIZE; ++i) {
                if (!snap_number_of(c->arr[i], d[i])) return false;
            }
#if LUA_VECTOR_SIZE == 4
            lua_pushvector(L, static_cast<LUA_VECTOR_TYPE>(d[0]), static_cast<LUA_VECTOR_TYPE>(d[1]), static_cast<LUA_VECTOR_TYPE>(d[2]), static_cast<LUA_VECTOR_TYPE>(d[3]));
#else
            lua_pushvector(L, static_cast<LUA_VECTOR_TYPE>(d[0]), static_cast<LUA_VECTOR_TYPE>(d[1]), static_cast<LUA_VECTOR_TYPE>(d[2]));
#endif
            return true;
        }
        if (t == "thread") return thread(v, depth);
        const JsonVal* idv = v.get("id");
        if (!idv || idv->kind != JsonVal::JNum) return false;
        if (t == "ref") {
            lua_rawgeti(L, tables, static_cast<int>(idv->n));
            if (lua_istable(L, -1) || lua_isfunction(L, -1) || lua_isthread(L, -1)) return true;
            lua_settop(L, top);
            return false;
        }
        if (t != "table") return false;
        const JsonVal* array = v.get("array");
        const JsonVal* hash = v.get("hash");
        if (!array || array->kind != JsonVal::JArr || !hash || hash->kind != JsonVal::JArr) return false;
        lua_rawgeti(L, tables, static_cast<int>(idv->n));
        bool taken = !lua_isnil(L, -1);
        lua_pop(L, 1);
        if (taken) return false;
        const JsonVal* handle = v.get("handle");
        if (handle && handle->kind == JsonVal::JStr) {
            const std::string& h = handle->s;
            if (h == "builtin" || h == "chunk" || h == "fn" || h == "pfn") {
                bool ok = h == "builtin" ? builtin(*array) : h == "chunk" ? chunk(*array) : closure(*array, static_cast<int>(idv->n), depth, h == "pfn");
                if (!ok) { lua_settop(L, top); return false; }
                lua_pushvalue(L, -1);
                lua_rawseti(L, tables, static_cast<int>(idv->n));
                return true;
            }
            if (h == "upval") return false;
        }
        if (handle && (handle->kind != JsonVal::JStr || !snap_handle_meta(L, handle->as_str()))) { lua_settop(L, top); return false; }
        lua_createtable(L, static_cast<int>(array->arr.size()), static_cast<int>(hash->arr.size()));
        if (handle) {
            lua_pushvalue(L, -2);
            lua_setmetatable(L, -2);
            lua_remove(L, -2);
        }
        lua_pushvalue(L, -1);
        lua_rawseti(L, tables, static_cast<int>(idv->n));
        int at = lua_gettop(L);
        for (size_t i = 0; i < array->arr.size(); ++i) {
            if (!dec(array->arr[i], depth + 1)) { lua_settop(L, top); return false; }
            lua_rawseti(L, at, static_cast<int>(i + 1));
        }
        for (const JsonVal& pair : hash->arr) {
            if (pair.kind != JsonVal::JArr || pair.arr.size() != 2) { lua_settop(L, top); return false; }
            if (!dec(pair.arr[0], depth + 1)) { lua_settop(L, top); return false; }
            bool bad = lua_type(L, -1) == LUA_TNUMBER && lua_tonumber(L, -1) != lua_tonumber(L, -1);
            if (bad || !dec(pair.arr[1], depth + 1)) { lua_settop(L, top); return false; }
            lua_rawset(L, at);
        }
        if (const JsonVal* mt = v.get("mt")) {
            if (!dec(*mt, depth + 1) || !lua_istable(L, -1)) { lua_settop(L, top); return false; }
            lua_setmetatable(L, at);
        }
        const JsonVal* ro = v.get("ro");
        if (ro && ro->kind == JsonVal::JBool && ro->b) lua_setreadonly(L, at, true);
        return true;
    }

    // integers reads the whole numbers of a JSON array into out.
    static bool integers(const JsonVal& v, std::vector<long>& out) {
        if (v.kind != JsonVal::JArr) return false;
        out.clear();
        for (const JsonVal& x : v.arr) {
            if (x.kind != JsonVal::JNum || x.n != std::floor(x.n) || std::fabs(x.n) > 1e9) return false;
            out.push_back(static_cast<long>(x.n));
        }
        return true;
    }

    // new_thread pushes a new coroutine, named by v's id before its state is
    // read (a function on its stack, or the coroutine.wrap function over it,
    // may hold it).
    lua_State* new_thread(const JsonVal& v) {
        const JsonVal* idv = v.get("id");
        if (!idv || idv->kind != JsonVal::JNum) return nullptr;
        int id = static_cast<int>(idv->n);
        lua_rawgeti(L, tables, id);
        bool taken = !lua_isnil(L, -1);
        lua_pop(L, 1);
        if (taken || upvals.count(id)) return nullptr;
        lua_State* co = lua_newthread(L);
        co->gt = session_of(L)->S->gt;
        lua_pushvalue(L, -1);
        lua_rawseti(L, tables, id);
        return co;
    }

    // thread pushes the coroutine SnapEncoder::thread wrote.
    bool thread(const JsonVal& v, int depth) {
        int top = lua_gettop(L);
        lua_State* co = new_thread(v);
        if (!co) return false;
        if (!fill(co, v, depth)) { lua_settop(L, top); return false; }
        return true;
    }

    // fill gives the new coroutine co the state v spells: none when it is
    // dead; its function when it is initial; and when it is suspended its
    // stack, the shared locals that live on it (a closure read before that
    // holds one gets it again, open), and its call frames, each at the
    // instruction it stopped at, the last coroutine.yield's, so a resume
    // goes on from the yield with the values it is given.
    bool fill(lua_State* co, const JsonVal& v, int depth) {
        const JsonVal* state = v.get("state");
        std::string st = state ? state->as_str() : "";
        if (st == "dead") return true;
        if (st == "initial") {
            const JsonVal* entry = v.get("entry");
            if (!entry || !dec(*entry, depth + 1)) return false;
            if (!lua_isfunction(L, -1)) { lua_pop(L, 1); return false; }
            lua_xmove(L, co, 1);
            return true;
        }
        if (st != "suspended") return false;
        const JsonVal* frames = v.get("frames");
        const JsonVal* open = v.get("open");
        const JsonVal* stack = v.get("stack");
        if (!frames || frames->kind != JsonVal::JArr || !open || open->kind != JsonVal::JArr || !stack || stack->kind != JsonVal::JArr) return false;
        const long n = static_cast<long>(stack->arr.size());
        const long k = static_cast<long>(frames->arr.size());
        if (k < 2 || k >= LUAI_MAXCALLS || n < 2 || n > MAX_RESTORED_STACK) return false;
        std::vector<std::vector<long>> fs(k);
        long need = n;
        for (long i = 0; i < k; ++i) {
            if (!integers(frames->arr[i], fs[i]) || fs[i].size() != 6) return false;
            if (fs[i][2] > MAX_RESTORED_STACK) return false;
            need = std::max(need, fs[i][2]);
        }
        kp_session* s = session_of(L);
        auto yield = s->builtin_refs.find("coroutine.yield");
        if (yield == s->builtin_refs.end()) return false;
        luaD_checkstack(co, static_cast<int>(need + LUA_MINSTACK));
        if (co->size_ci < k + 2) luaD_reallocCI(co, static_cast<int>(k + 2));
        co->top = co->stack + n;
        luaC_threadbarrier(co);
        std::vector<long> pair;
        for (const JsonVal& o : open->arr) {
            if (!integers(o, pair) || pair.size() != 2 || pair[0] < 1 || pair[0] >= n) return false;
            int uid = static_cast<int>(pair[1]);
            UpVal* uv = luaF_findupval(co, co->stack + pair[0]);
            luaC_threadbarrier(co);
            auto had = upvals.find(uid);
            if (had != upvals.end()) {
                if (had->second == uv) continue;
                if (upisopen(had->second)) return false;
                // A closure read before this thread holds the local closed:
                // it lives on this stack, so the closure holds it open.
                for (const auto& u : users[uid]) {
                    setupvalue(L, &u.first->l.uprefs[u.second], uv);
                    luaC_objbarrier(L, u.first, uv);
                }
                had->second = uv;
                continue;
            }
            lua_rawgeti(L, tables, uid);
            bool taken = !lua_isnil(L, -1);
            lua_pop(L, 1);
            if (taken) return false;
            upvals[uid] = uv;
            lua_pushboolean(L, 1);
            lua_rawseti(L, tables, uid);
        }
        for (long i = 0; i < n; ++i) {
            if (stack->arr[i].kind == JsonVal::JNull) continue;
            if (!dec(stack->arr[i], depth + 1)) return false;
            luaC_threadbarrier(co);
            setobj2s(co, co->stack + i, L->top - 1);
            lua_pop(L, 1);
        }
        lua_getref(L, yield->second);
        const void* yield_fn = lua_topointer(L, -1);
        lua_pop(L, 1);
        long prev_base = 1, prev_top = 1;
        for (long i = 1; i <= k; ++i) {
            const std::vector<long>& f = fs[i - 1];
            long func = f[0], base = f[1], top = f[2], nres = f[3], flags = f[4], pc = f[5];
            if (func < prev_base || func >= (i == 1 ? 2 : prev_top) || base <= func || top < base || base > n || nres < LUA_MULTRET) return false;
            const TValue* fv = co->stack + func;
            CallInfo* ci = co->base_ci + i;
            if (i < k) {
                if (!ttisfunction(fv) || clvalue(fv)->isC) return false;
                Proto* p = clvalue(fv)->l.p;
                if (flags != (i == 1 ? LUA_CALLINFO_RETURN : 0) || pc < 1 || pc > p->sizecode || top - base < p->maxstacksize) return false;
                ci->p = p;
                ci->savedpc = p->code + pc;
            } else {
                if (!ttisfunction(fv) || clvalue(fv) != yield_fn || base != func + 1 || base != n || flags != 0) return false;
                ci->p = nullptr;
                ci->savedpc = nullptr;
            }
            ci->func = co->stack + func;
            ci->base = co->stack + base;
            ci->top = co->stack + top;
            ci->nresults = static_cast<int>(nres);
            ci->flags = static_cast<unsigned>(flags);
            prev_base = base;
            prev_top = top;
        }
        co->ci = co->base_ci + k;
        co->base = co->ci->base;
        co->top = co->stack + n;
        co->status = LUA_YIELD;
        luaC_threadbarrier(co);
        return true;
    }

    // builtin pushes the session's built-in value of the name array[0].
    bool builtin(const JsonVal& array) {
        if (array.arr.size() != 1 || array.arr[0].kind != JsonVal::JStr) return false;
        kp_session* s = session_of(L);
        auto it = s->builtin_refs.find(array.arr[0].s);
        if (it == s->builtin_refs.end()) return false;
        lua_getref(L, it->second);
        return !lua_isnil(L, -1) || (lua_pop(L, 1), false);
    }

    // chunk pushes the main function of the chunk whose source is array[0],
    // compiled and loaded once per restore and never run: a cell's side
    // effects and host calls are not made again.
    bool chunk(const JsonVal& array) {
        if (array.arr.size() != 1 || array.arr[0].kind != JsonVal::JStr) return false;
        kp_session* s = session_of(L);
        const std::string& src = array.arr[0].s;
        auto it = s->restore_chunks.find(src);
        if (it != s->restore_chunks.end()) {
            lua_getref(L, it->second);
            return true;
        }
        size_t bc_size = 0;
        lua_CompileOptions copts{};
        copts.optimizationLevel = 1;
        copts.debugLevel = 1;
        char* bc = luau_compile(src.data(), src.size(), &copts, &bc_size);
        std::string bytes = bc ? std::string(bc, bc_size) : std::string();
        std::free(bc);
        if (luau_load(L, "=cell", bytes.data(), bytes.size(), 0) != 0) {
            lua_pop(L, 1);
            return false;
        }
        tag_chunk(L, s, -1, src);
        s->restore_chunks[src] = lua_ref(L, -1);
        return true;
    }

    // closure pushes a Luau closure: array[0] its chunk, array[1] its
    // prototype's number, then one value per upvalue; a prelude function
    // (prelude) has no chunk, its prototype's number in the prelude first and
    // a local of the prelude's own by its name. The closure is named
    // by id before its upvalues are read (a closure may capture itself); a
    // shared local is one UpVal, made closed at its first sight and named by
    // its id for the closures that capture it after.
    bool closure(const JsonVal& array, int id, int depth, bool prelude) {
        kp_session* s = session_of(L);
        const size_t first = prelude ? 1 : 2;
        if (array.arr.size() < first || array.arr[first - 1].kind != JsonVal::JNum) return false;
        Proto* root = s->prelude_proto;
        if (!prelude) {
            if (!dec(array.arr[0], depth + 1)) return false;
            if (!lua_isLfunction(L, -1)) { lua_pop(L, 1); return false; }
            root = static_cast<const Closure*>(lua_topointer(L, -1))->l.p;
        }
        Proto* p = root ? proto_numbered(root, static_cast<int>(array.arr[first - 1].n)) : nullptr;
        if (!p || array.arr.size() != first + p->nups) { if (!prelude) lua_pop(L, 1); return false; }
        Closure* cl = luaF_newLclosure(L, p->nups, prelude ? s->L->gt : s->S->gt, p);
        luaC_threadbarrier(L);
        setclvalue(L, L->top, cl);
        L->top++;
        if (!prelude) lua_remove(L, -2);
        int at = lua_gettop(L);
        lua_pushvalue(L, at);
        lua_rawseti(L, tables, id);
        for (int i = 0; i < p->nups; ++i) {
            const JsonVal& u = array.arr[first + i];
            const JsonVal* ut = u.get("t");
            if (prelude && ut && ut->as_str() == "puv") {
                const JsonVal* name = u.get("name");
                auto pu = name ? s->prelude_upval_names.find(name->as_str()) : s->prelude_upval_names.end();
                if (pu == s->prelude_upval_names.end()) return false;
                setupvalue(L, &cl->l.uprefs[i], pu->second);
                luaC_objbarrier(L, cl, pu->second);
                continue;
            }
            const JsonVal* uid = u.get("id");
            const JsonVal* uh = u.get("handle");
            bool is_ref = ut && ut->as_str() == "ref" && uid && uid->kind == JsonVal::JNum;
            if (is_ref && upvals.count(static_cast<int>(uid->n))) {
                UpVal* uv = upvals[static_cast<int>(uid->n)];
                setupvalue(L, &cl->l.uprefs[i], uv);
                luaC_objbarrier(L, cl, uv);
                users[static_cast<int>(uid->n)].push_back({cl, i});
                continue;
            }
            if (ut && ut->as_str() == "table" && uh && uh->as_str() == "upval") {
                const JsonVal* ua = u.get("array");
                if (!uid || uid->kind != JsonVal::JNum || !ua || ua->kind != JsonVal::JArr || ua->arr.size() != 1) return false;
                int n = static_cast<int>(uid->n);
                lua_rawgeti(L, tables, n);
                bool taken = !lua_isnil(L, -1) || upvals.count(n);
                lua_pop(L, 1);
                if (taken) return false;
                UpVal* uv = luaM_newgco(L, UpVal, sizeof(UpVal), L->activememcat, LUA_TUPVAL);
                luaC_init(L, uv, LUA_TUPVAL);
                uv->markedopen = 0;
                uv->v = &uv->u.value;
                setnilvalue(uv->v);
                setupvalue(L, &cl->l.uprefs[i], uv);
                luaC_objbarrier(L, cl, uv);
                upvals[n] = uv;
                users[n].push_back({cl, i});
                lua_pushboolean(L, 1);
                lua_rawseti(L, tables, n);
                if (!dec(ua->arr[0], depth + 1)) return false;
                setobj(L, uv->v, L->top - 1);
                luaC_barrier(L, uv, L->top - 1);
                lua_pop(L, 1);
                continue;
            }
            if (!dec(u, depth + 1)) return false;
            lua_setupvalue(L, at, i + 1);
        }
        return true;
    }
};

// SnapReader pushes the value a binding's encoding spells, reading its text
// with in's cursor and building no tree of a table: SnapDecoder's values
// from the text the encoder writes. A table is read in the encoder's member
// order (array, hash, id, t) with the ids the encoder gives, one more for
// each table in the order it meets them; any other object is read by
// SnapDecoder as a tree, and a text it cannot read fails, so the caller
// reads the binding as a tree (a frame an older worker stored). On failure
// it pushes nothing.
struct SnapReader {
    lua_State* L;
    int tables;
    JsonParser& in;
    int next;

    bool dec(int depth) {
        if (depth > SNAP_DEPTH + 1) return false;
        luaL_checkstack(L, 6, "restore: the stack cannot grow");
        int top = lua_gettop(L);
        char c = in.peek();
        if (c == '[' || c == 'n') return false;
        size_t at = in.pos();
        if (c == '{') {
            std::string k;
            in.eat('{');
            if (in.key(k) && k == "array") return table(depth, top);
            in.seek(at);
        }
        JsonVal v;
        SnapDecoder d{L, tables};
        if (!in.value(v)) return false;
        // A thread's frames and shared locals are read by SnapDecoder alone,
        // with the binding as a tree.
        const JsonVal* t = v.get("t");
        if (t && t->as_str() == "thread") return false;
        return d.dec(v, depth);
    }

    bool table(int depth, int top) {
        int id = ++next;
        lua_rawgeti(L, tables, id);
        bool taken = !lua_isnil(L, -1);
        lua_pop(L, 1);
        if (taken || !in.eat('[')) return false;
        lua_newtable(L);
        lua_pushvalue(L, -1);
        lua_rawseti(L, tables, id);
        int t = lua_gettop(L);
        std::string k;
        if (!in.eat(']')) {
            for (int i = 1;; ++i) {
                if (!dec(depth + 1)) { lua_settop(L, top); return false; }
                lua_rawseti(L, t, i);
                if (in.eat(']')) break;
                if (!in.eat(',')) { lua_settop(L, top); return false; }
            }
        }
        if (!in.eat(',') || !in.key(k)) { lua_settop(L, top); return false; }
        if (k == "handle") {
            // A handle's tag: its prelude metatable, so its methods reach the host again.
            std::string tag;
            if (!in.string(tag) || !snap_handle_meta(L, tag)) { lua_settop(L, top); return false; }
            lua_setmetatable(L, t);
            if (!in.eat(',') || !in.key(k)) { lua_settop(L, top); return false; }
        }
        if (k != "hash" || !in.eat('[')) { lua_settop(L, top); return false; }
        if (!in.eat(']')) {
            for (;;) {
                if (!in.eat('[') || !dec(depth + 1)) { lua_settop(L, top); return false; }
                bool bad = lua_type(L, -1) == LUA_TNUMBER && lua_tonumber(L, -1) != lua_tonumber(L, -1);
                if (bad || !in.eat(',') || !dec(depth + 1) || !in.eat(']')) { lua_settop(L, top); return false; }
                lua_rawset(L, t);
                if (in.eat(']')) break;
                if (!in.eat(',')) { lua_settop(L, top); return false; }
            }
        }
        JsonVal n;
        std::string word;
        bool tail = in.eat(',') && in.key(k) && k == "id" && in.value(n) && n.kind == JsonVal::JNum && static_cast<int>(n.n) == id &&
                    in.eat(',') && in.key(k);
        if (tail && k == "mt") {
            // The table's own metatable, set once its members are in.
            tail = dec(depth + 1) && lua_istable(L, -1);
            if (tail) lua_setmetatable(L, t);
            tail = tail && in.eat(',') && in.key(k);
        }
        bool ro = false;
        if (tail && k == "ro") {
            JsonVal b;
            tail = in.value(b) && b.kind == JsonVal::JBool && in.eat(',') && in.key(k);
            ro = tail && b.b;
        }
        tail = tail && k == "t" && in.string(word) && word == "table" && in.eat('}');
        if (!tail) { lua_settop(L, top); return false; }
        if (ro) lua_setreadonly(L, t, true);
        return true;
    }
};

// snap_declared writes the binding at the top of L's stack as its
// declaration's source when it is a function a declaration made
// (kp_session::declared): {"code":SOURCE,"t":"fn"}.
bool snap_declared(lua_State* L, SnapOne* o) {
    if (!lua_isfunction(L, -1)) return false;
    auto d = o->s->declared.find(*o->name);
    if (d == o->s->declared.end()) return false;
    const std::string& code = d->second.code;
    if (!utf8_valid(reinterpret_cast<const unsigned char*>(code.data()), code.size())) return false;
    *o->out += "{\"code\":";
    escape_json_str(code, *o->out);
    *o->out += ",\"t\":\"fn\"}";
    o->ok = true;
    o->declared = true;
    return true;
}

// restore_declared defines a binding spelled {"t":"fn","code":SOURCE}
// (answers false for any other): the source runs as a chunk on the session
// thread, and when the global is then a function it is the binding (ok),
// declared by that source; else the global keeps the value it had.
bool restore_declared(lua_State* L, RestoreOne* o, int store) {
    JsonVal tree;
    const JsonVal* v = o->value;
    if (!v) {
        o->in->seek(o->from);
        if (o->in->peek() != '{') return false;
        std::string k;
        o->in->eat('{');
        bool table = o->in->key(k) && k == "array";
        o->in->seek(o->from);
        if (table || !o->in->value(tree)) return false;
        v = &tree;
    }
    const JsonVal* t = v->get("t");
    const JsonVal* code = v->get("code");
    if (!t || t->as_str() != "fn") return false;
    if (!code || code->kind != JsonVal::JStr) return true;
    lua_pushlstring(L, o->name->data(), o->name->size());
    lua_rawget(L, store);
    int before = lua_gettop(L);
    size_t bc_size = 0;
    lua_CompileOptions copts{};
    copts.optimizationLevel = 1;
    copts.debugLevel = 1;
    char* bc = luau_compile(code->s.data(), code->s.size(), &copts, &bc_size);
    std::string bytes = bc ? std::string(bc, bc_size) : std::string();
    std::free(bc);
    if (luau_load(L, "=restore", bytes.data(), bytes.size(), 0) == 0) {
        tag_chunk(L, o->s, -1, code->s);
        lua_pcall(L, 0, 0, 0);
    }
    lua_settop(L, before);
    lua_pushlstring(L, o->name->data(), o->name->size());
    lua_rawget(L, store);
    if (lua_isLfunction(L, -1)) {
        forget_declared(L, o->s, *o->name);
        o->s->declared[*o->name] = kp_session::Declared{code->s, lua_ref(L, -1)};
        o->ok = true;
        return true;
    }
    lua_pushlstring(L, o->name->data(), o->name->size());
    lua_pushvalue(L, before);
    lua_rawset(L, store);
    return true;
}

int l_snapshot_one(lua_State* L) {
    auto* o = static_cast<SnapOne*>(lua_touserdata(L, 1));
    lua_pop(L, 1);
    lua_getref(L, o->s->store_ref);
    lua_pushlstring(L, o->name->data(), o->name->size());
    lua_rawget(L, -2);
    if (snap_declared(L, o)) return 0;
    SnapEncoder e{L, o->s->handle_ref, *o->out, o->out->size(), {}, ""};
    o->ok = e.enc(-1, 0) && !e.too_large();
    o->why = e.why;
    return 0;
}

int l_restore_one(lua_State* L) {
    auto* o = static_cast<RestoreOne*>(lua_touserdata(L, 1));
    lua_pop(L, 1);
    o->s->saw_restored_timer = false;
    lua_getref(L, o->s->store_ref);
    int store = lua_gettop(L);
    if (restore_declared(L, o, store)) return 0;
    lua_newtable(L);
    int tables = lua_gettop(L);
    bool read = false;
    if (!o->value) {
        SnapReader r{L, tables, *o->in, 0};
        o->in->seek(o->from);
        read = r.dec(0);
    }
    if (!read) {
        // The tree path: a binding given as a tree, or one whose text the
        // reader does not expect (a frame an older worker stored).
        lua_settop(L, store);
        lua_newtable(L);
        JsonVal tree;
        const JsonVal* value = o->value;
        if (!value) {
            o->in->seek(o->from);
            if (!o->in->value(tree)) return 0;
            value = &tree;
        }
        SnapDecoder d{L, lua_gettop(L)};
        read = d.dec(*value, 0);
    }
    if (!read || lua_isnil(L, -1)) return 0;
    if (o->s->saw_restored_timer && o->s->track_timers_ref != LUA_NOREF) {
        lua_getref(L, o->s->track_timers_ref);
        lua_pushvalue(L, store + 1);
        lua_call(L, 1, 0);
    }
    lua_pushlstring(L, o->name->data(), o->name->size());
    lua_insert(L, -2);
    lua_rawset(L, store);
    o->ok = true;
    return 0;
}

void drop_cell(kp_session* s, const std::string& cell) {
    auto it = s->cells.find(cell);
    if (it == s->cells.end()) return;
    lua_unref(s->L, it->second.ref);
    if (it->second.listing_ref != LUA_NOREF) lua_unref(s->L, it->second.listing_ref);
    s->attached.erase(cell);
    s->cells.erase(it);
    s->declarations.erase(cell);
}

JsonVal take_output(kp_session* s) {
    JsonVal out = JsonVal::make_arr();
    for (auto& line : s->output) out.arr.push_back(JsonVal::make_str(std::move(line)));
    s->output.clear();
    return out;
}

JsonVal bound_of(kp_session* s, const std::string& cell) {
    JsonVal out = JsonVal::make_arr();
    auto it = s->cells.find(cell);
    if (it != s->cells.end()) {
        for (const auto& b : it->second.bound) out.arr.push_back(JsonVal::make_str(b));
    }
    return out;
}

// attached_of is the files the cell attached, as named, in order.
JsonVal attached_of(kp_session* s, const std::string& cell) {
    JsonVal out = JsonVal::make_arr();
    auto it = s->attached.find(cell);
    if (it != s->attached.end()) {
        for (const auto& p : it->second) out.arr.push_back(JsonVal::make_str(p));
    }
    return out;
}

JsonVal ended_error(kp_session* s, const std::string& cell, const std::string& message) {
    JsonVal r = JsonVal::make_obj();
    r.obj["state"] = JsonVal::make_str("ended");
    r.obj["status"] = JsonVal::make_str("error");
    r.obj["message"] = JsonVal::make_str(message);
    r.obj["bindings"] = bound_of(s, cell);
    r.obj["attached"] = attached_of(s, cell);
    drop_cell(s, cell);
    return r;
}

// Heard is what the worker's reader task heard of its host while a cell may
// compute (kp_interrupt): the cells a queued cut names, each with how many
// cuts are queued for it (the worker's main task drops one with each cut it
// answers, kp_cell_cut), a generation that grows with each cut heard, and
// whether the host is gone. It is the process's, not a session's: the reader
// never touches a session, so a session freed under it is no hazard.
struct Heard {
    std::mutex mu;
    std::condition_variable cv; // a cell parked on a timer (l_park) wakes on each cut and when the host is gone
    std::map<std::string, int> cuts;
    std::atomic<uint64_t> gen{1};
    std::atomic<bool> gone{false};
};

Heard& heard() {
    static Heard h;
    return h;
}

// host_cut is whether the host cut the running cell. With the host gone it
// ends the process with status 0 (W17, W18): nothing is left to answer. The
// names are read under the lock only when the generation moved.
bool host_cut(kp_session* s) {
    Heard& h = heard();
    if (h.gone.load(std::memory_order_relaxed)) _exit(0);
    const uint64_t g = h.gen.load(std::memory_order_acquire);
    if (g != s->heard_gen) {
        s->heard_gen = g;
        std::lock_guard<std::mutex> lock(h.mu);
        s->heard_cut = h.cuts.count(s->running_cell) > 0;
    }
    return s->heard_cut;
}

// heard_answered drops one queued cut of cell: the main task answered it.
void heard_answered(const std::string& cell) {
    Heard& h = heard();
    std::lock_guard<std::mutex> lock(h.mu);
    auto it = h.cuts.find(cell);
    if (it != h.cuts.end() && --it->second <= 0) h.cuts.erase(it);
}

// session_interrupt ends a cell that has used its compute. Luau calls it at
// its safepoints (loop back edges, calls, returns) on the running thread: the
// cell's, or a coroutine the cell made. The clock is read at the first
// safepoint of a stretch and then once in 1024. Where the thread can yield the
// cell breaks, which no pcall catches (a break in a coroutine breaks the
// thread that resumed it); where it cannot (inside a C call, such as a sort's
// comparator) it raises an error, and every later safepoint acts again. run
// ends a spent cell whatever lua_resume answers.
void session_interrupt(lua_State* L, int gc) {
    if (gc >= 0) return; // never during a GC step
    kp_session* s = session_of(L);
    if (!s || !s->running) return;
    if (host_cut(s)) {
        // A cell that catches this error for ever inside a frame that cannot
        // yield still holds the worker against the cut: the host kills it
        // after its grace, as it did before the worker heard it.
        s->heard_acted = true;
        if (lua_isyieldable(L)) {
            lua_break(L);
        } else {
            s->heard_failed = true;
            luaL_error(L, "Interrupted: the host cut the cell");
        }
        return;
    }
    if (!s->bounded) return;
    if (!s->spent) {
        if ((s->ticks++ & 1023u) != 0) return;
        if (std::chrono::steady_clock::now() < s->deadline) return;
        s->spent = true;
    }
    if (lua_isyieldable(L)) {
        lua_break(L);
    } else {
        luaL_error(L, "ComputeLimit: the cell used its %lld ms of compute", static_cast<long long>(s->bound_ms));
    }
}

// set_kernel_clock_ms advances the session's kernel.clock to at when at is
// past it, never back.
void set_kernel_clock_ms(kp_session* s, double at) {
    lua_State* L = s->S;
    lua_getref(L, s->kernel_ref);
    lua_getfield(L, -1, "clock");
    double now_ms = lua_tonumber(L, -1);
    lua_pop(L, 1);
    if (at > now_ms) {
        bool ro = lua_getreadonly(L, -1) != 0;
        lua_setreadonly(L, -1, false);
        lua_pushnumber(L, at);
        lua_setfield(L, -2, "clock");
        lua_setreadonly(L, -1, ro);
    }
    lua_pop(L, 1);
}

// rest_until_clock rests the running cell until kernel.clock reaches at (a
// timer's deadline, in kernel clock ms), or for ever when at is negative (a
// promise nothing but the host can end), on Heard's condition variable: it
// never spins. The wait is the kernel clock's distance, so a timer past due
// rings at once and the clock the host drives decides what a cell sees; when
// it rings kernel.clock becomes at, never less than it was. Resting is never
// compute: the cell's compute deadline moves by the time parked. A cut of the
// cell ends the rest as a cut ends a computing cell; the host gone ends the
// process (W17, W18).
int rest_until_clock(lua_State* L, double at) {
    kp_session* s = session_of(L);
    lua_getref(L, s->kernel_ref);
    lua_getfield(L, -1, "clock");
    double now_ms = lua_tonumber(L, -1);
    lua_pop(L, 1);
    const auto began = std::chrono::steady_clock::now();
    const bool timed = at >= 0;
    const auto until = began + std::chrono::milliseconds(timed ? static_cast<int64_t>(std::max(0.0, at - now_ms)) : 0);
    bool cut = false;
    {
        Heard& h = heard();
        std::unique_lock<std::mutex> lock(h.mu);
        for (;;) {
            if (h.gone.load(std::memory_order_relaxed)) _exit(0);
            if (h.cuts.count(s->running_cell) > 0) { cut = true; break; }
            if (timed && std::chrono::steady_clock::now() >= until) break;
            if (timed) h.cv.wait_until(lock, until); else h.cv.wait(lock);
        }
    }
    const auto waited = std::chrono::steady_clock::now() - began;
    if (s->bounded) {
        s->deadline += waited;
        s->parked += std::chrono::duration_cast<std::chrono::nanoseconds>(waited);
    }
    if (cut) {
        lua_pop(L, 1);
        s->heard_cut = true;
        s->heard_acted = true;
        if (lua_isyieldable(L)) return lua_break(L);
        s->heard_failed = true;
        luaL_error(L, "Interrupted: the host cut the cell");
    }
    if (timed && at > now_ms) {
        bool ro = lua_getreadonly(L, -1) != 0;
        lua_setreadonly(L, -1, false);
        lua_pushnumber(L, at);
        lua_setfield(L, -2, "clock");
        lua_setreadonly(L, -1, ro);
    }
    lua_pop(L, 1);
    return 0;
}

// l_park(at) rests the running cell until kernel.clock reaches at, as
// rest_until_clock does.
int l_park(lua_State* L) {
    kp_session* s = session_of(L);
    double at = luaL_checknumber(L, 1);
    if (!s || !s->running) luaL_error(L, "TimerOutsideCell: a timer is awaited only while a cell runs");
    return rest_until_clock(L, at);
}

// ErrText is the text of the error value on a dead cell thread's top, read
// by l_error_text on the session thread.
struct ErrText {
    lua_State* T;
    std::string text;
    bool has;
};

int l_error_text(lua_State* L) {
    auto* e = static_cast<ErrText*>(lua_touserdata(L, 1));
    lua_xmove(e->T, L, 1);
    size_t len = 0;
    const char* m = safe_tostring(L, -1, &len);
    if (m) {
        e->text.assign(m, len);
        e->has = true;
    }
    return 0;
}

// run resumes the cell's thread with nargs values on its stack and reports how
// it stopped. A cell with a bound is charged for this stretch only: the time
// it waited on its calls between two stretches is not compute.
char* run(kp_session* s, const std::string& cell, lua_State* T, int nargs) {
    kp_session::Cell& c = s->cells.at(cell);
    if (c.wait_deadline_set) {
        bool due = std::chrono::steady_clock::now() >= c.wait_deadline_until;
        int64_t at = c.wait_deadline_ms;
        c.wait_deadline_set = false;
        if (due) set_kernel_clock_ms(s, static_cast<double>(at));
    }
    s->running = T;
    s->running_cell = cell;
    s->waiting = false;
    s->bounded = c.left >= 0;
    s->spent = false;
    s->parked = std::chrono::nanoseconds(0);
    s->bound_ms = c.ms;
    s->ticks = 0;
    s->heard_gen = 0; // the first safepoint reads the heard cuts afresh
    s->heard_cut = false;
    s->heard_acted = false;
    s->heard_failed = false;
    const auto began = std::chrono::steady_clock::now();
    if (s->bounded) s->deadline = began + std::chrono::nanoseconds(c.left);
    int rc = lua_resume(T, nullptr, nargs);
    s->running = nullptr;
    if (s->bounded) c.left = std::max<int64_t>(0, c.left - (std::chrono::duration_cast<std::chrono::nanoseconds>(std::chrono::steady_clock::now() - began) - s->parked).count());
    JsonVal r = JsonVal::make_obj();
    if (s->spent) {
        // The thread is dropped here, never resumed, whatever rc is.
        r = ended_error(s, cell, "ComputeLimit: the cell used its " + std::to_string(c.ms) + " ms of compute");
    } else if (s->heard_acted && !s->heard_failed && rc == LUA_BREAK) {
        // The host cut the cell: it stays, open and stopped, its globals
        // kept, until the cut the host queued drops it.
        s->interrupted.insert(cell);
        r.obj["state"] = JsonVal::make_str("interrupted");
    } else if (s->heard_acted) {
        // It could not yield where it heard the cut: the error ends it,
        // whatever lua_resume answers (a later break included).
        r = ended_error(s, cell, "Interrupted: the host cut the cell");
    } else if (rc == LUA_YIELD && s->waiting) {
        r.obj["state"] = JsonVal::make_str("waiting");
        r.obj["calls"] = std::move(s->outbox);
    } else if (rc == LUA_YIELD || rc == LUA_BREAK) {
        r = ended_error(s, cell, "CellYielded: a cell yields only to wait on its host calls");
    } else if (rc == LUA_OK) {
        // Every value the cell returned, in order (a nil as null).
        JsonVal values = JsonVal::make_arr();
        bool serial = true;
        for (int i = 1; serial && i <= lua_gettop(T); ++i) {
            JsonVal v = JsonVal::make_null();
            std::set<const void*> seen;
            serial = lua_to_json(T, i, v, seen, 0);
            values.arr.push_back(std::move(v));
        }
        if (!serial) {
            r = ended_error(s, cell, "InvalidDataValue: cell return value is not JSON-serializable");
        } else {
            r.obj["state"] = JsonVal::make_str("ended");
            r.obj["status"] = JsonVal::make_str("ok");
            r.obj["value"] = values.arr.empty() ? JsonVal::make_null() : values.arr[0];
            r.obj["values"] = std::move(values);
            r.obj["bindings"] = bound_of(s, cell);
            r.obj["attached"] = attached_of(s, cell);
            drop_cell(s, cell);
        }
    } else {
        // The error's text may run a __tostring and allocate: it is read on
        // the session thread, protected (the cell's thread is dead). Luau's
        // memory error reaches here as LUA_ERRMEM, or as its text when the
        // cell's runner caught it and raised it again.
        ErrText e{T, "", false};
        int prc = rc == LUA_ERRMEM ? LUA_ERRMEM : protect(s->S, l_error_text, &e);
        bool heap = prc == LUA_ERRMEM || e.text == "not enough memory";
        r = ended_error(s, cell, heap ? heap_limit_message(s) : e.has ? e.text : "runtime error");
        // The cell's thread is dropped (ended_error), then the garbage it left.
        if (heap) collect(s);
    }
    s->outbox = JsonVal::make_arr();
    r.obj["output"] = take_output(s);
    auto k = s->kept.find(cell);
    if (k != s->kept.end() && !(rc == LUA_YIELD && s->waiting && !s->spent)) {
        // The cell ended: its tail leaves after the head, and the stop says
        // what was dropped before the tail's first line.
        JsonVal& out = r.obj["output"];
        size_t at = out.arr.size();
        for (size_t i = k->second.front; i < k->second.tail.size(); ++i) out.arr.push_back(JsonVal::make_str(std::move(k->second.tail[i])));
        if (k->second.omitted > 0) {
            r.obj["omitted"] = JsonVal::make_num(static_cast<double>(k->second.omitted));
            r.obj["omittedAt"] = JsonVal::make_num(static_cast<double>(at));
        }
        s->kept.erase(k);
    }
    return alloc_c_str(dump_json(r));
}

char* state_only(const char* state) {
    JsonVal r = JsonVal::make_obj();
    r.obj["state"] = JsonVal::make_str(state);
    r.obj["output"] = JsonVal::make_arr();
    return alloc_c_str(dump_json(r));
}

// store_names lists the globals of s's store a snapshot judges, sorted:
// every string key but json (the library the session gives each cell).
std::vector<std::string> store_names(lua_State* L, kp_session* s) {
    lua_getref(L, s->store_ref);
    int store = lua_gettop(L);
    std::vector<std::string> names;
    lua_pushnil(L);
    while (lua_next(L, store) != 0) {
        if (lua_type(L, -2) == LUA_TSTRING) {
            size_t len = 0;
            const char* k = lua_tolstring(L, -2, &len);
            std::string name(k, len);
            if (name != "json") names.push_back(std::move(name));
        }
        lua_pop(L, 1);
    }
    std::sort(names.begin(), names.end());
    lua_pop(L, 1);
    return names;
}

// l_bindings(filter?) is kernel.bindings: the list, sorted by name, of the
// session's globals whose name contains filter (all when it is nil), each
// { name, kind, bytes, unkept }. Each is judged by l_snapshot_one, the
// snapshot's own step, so the two agree: kind "declaration" for a function
// stored as its source and "value" for the rest; bytes the length of the
// text a snapshot would store (0 when none); unkept why a snapshot would
// omit it (nil when kept). It runs in a cell: the encoder's errors are the
// cell's, and each binding's text is dropped once measured.
int l_bindings(lua_State* L) {
    if (!lua_isnoneornil(L, 1) && lua_type(L, 1) != LUA_TSTRING) luaL_error(L, "kernel.bindings takes a filter string or nothing");
    std::string filter = lua_isstring(L, 1) ? lua_tostring(L, 1) : "";
    kp_session* s = session_of(L);
    std::vector<std::string> names = store_names(L, s);
    lua_newtable(L);
    int list = lua_gettop(L);
    int n = 0;
    std::string text;
    for (const auto& name : names) {
        if (name.find(filter) == std::string::npos) continue;
        text.clear();
        SnapOne one{s, &name, &text, false, ""};
        lua_pushcfunction(L, l_snapshot_one, "bindings");
        lua_pushlightuserdata(L, &one);
        lua_call(L, 1, 0);
        lua_settop(L, list);
        lua_createtable(L, 0, 4);
        lua_pushlstring(L, name.data(), name.size());
        lua_setfield(L, -2, "name");
        lua_pushstring(L, one.declared ? "declaration" : "value");
        lua_setfield(L, -2, "kind");
        lua_pushnumber(L, one.ok ? static_cast<double>(text.size()) : 0.0);
        lua_setfield(L, -2, "bytes");
        if (!one.ok) {
            lua_pushlstring(L, one.why.data(), one.why.size());
            lua_setfield(L, -2, "unkept");
        }
        lua_rawseti(L, list, ++n);
    }
    return 1;
}

} // namespace

#if defined(__GLIBC__)
#include <malloc.h>

// The worker makes one VM call at a time, so one malloc arena costs it no
// contention; with glibc's default, every thread that ran a VM call got its
// own arena, and each kept the peak of the largest snapshot its thread ever
// ran. A constructor runs from the init array, before Go's runtime starts a
// thread; kp_session_new runs too late (threads that made cgo calls already
// own arenas). macOS's allocator has no such arenas.
__attribute__((constructor)) static void kp_malloc_one_arena() {
    mallopt(M_ARENA_MAX, 1);
}
#endif

extern "C" {

kp_session* kp_session_new(const char* session_id, int64_t clock_ms, int64_t seed, int64_t heap_bytes) {
    auto* s = new kp_session();
    s->heap_limit = heap_bytes > 0 ? static_cast<size_t>(heap_bytes) : KP_DEFAULT_HEAP_BYTES;
    lua_State* L = lua_newstate(session_alloc, s);
    if (!L) {
        delete s;
        return nullptr;
    }
    s->L = L;
    lua_callbacks(L)->userdata = s;
    lua_callbacks(L)->interrupt = session_interrupt;
    // The libraries, the prelude and the cells' globals are made protected:
    // a state that cannot be made under the limit is no session.
    SessionInit init{s, session_id, clock_ms, seed};
    if (protect(L, l_session_init, &init) != 0) {
        lua_close(L);
        delete s;
        return nullptr;
    }
    return s;
}

} // extern "C"

namespace {

// l_os_time is the session's os.time: the whole seconds of kernel.clock
// (its upvalue) as the VM holds it now. An argument, a date to convert, is
// refused: no time zone is read, and the time is the host's word.
int l_os_time(lua_State* L) {
    if (lua_gettop(L) > 0) luaL_error(L, "os.time takes no argument here: the time is kernel.clock, given by the host");
    lua_getfield(L, lua_upvalueindex(1), "clock");
    lua_pushnumber(L, std::floor(lua_tonumber(L, -1) / 1000.0));
    return 1;
}

int l_session_init(lua_State* L) {
    const SessionInit& a = *static_cast<SessionInit*>(lua_touserdata(L, 1));
    lua_pop(L, 1);
    kp_session* s = a.s;
    const char* session_id = a.session_id;
    const int64_t clock_ms = a.clock_ms;
    const int64_t seed = a.seed;

    luaopen_base(L); lua_pop(L, 1);
    luaopen_table(L); lua_pop(L, 1);
    luaopen_string(L); lua_pop(L, 1);
    luaopen_math(L); lua_pop(L, 1);
    luaopen_bit32(L); lua_pop(L, 1);
    luaopen_utf8(L); lua_pop(L, 1);
    luaopen_coroutine(L); lua_pop(L, 1);
    luaopen_buffer(L); lua_pop(L, 1);
    luaopen_vector(L); lua_pop(L, 1);

    // The random source is the seed open gave, never the time or an address.
    lua_getglobal(L, "math");
    lua_getfield(L, -1, "randomseed");
    lua_pushnumber(L, static_cast<double>(seed));
    lua_call(L, 1, 0);
    lua_pop(L, 1);

    lua_newtable(L);
    lua_newtable(L);
    lua_pushstring(L, "k");
    lua_setfield(L, -2, "__mode");
    lua_setmetatable(L, -2);
    s->ids_ref = lua_ref(L, -1);
    lua_pop(L, 1);

    lua_pushcfunction(L, l_session_print, "print");
    lua_setglobal(L, "print");
    lua_pushcfunction(L, l_session_tostring, "tostring");
    lua_setglobal(L, "tostring");

    lua_pushcfunction(L, l_attach, "attach");
    lua_setglobal(L, "attach");

    lua_newtable(L);
    lua_pushstring(L, session_id ? session_id : "");
    lua_setfield(L, -2, "session");
    lua_pushnumber(L, static_cast<double>(clock_ms));
    lua_setfield(L, -2, "clock");
    lua_pushnumber(L, static_cast<double>(seed));
    lua_setfield(L, -2, "seed");
    lua_pushcfunction(L, l_bindings, "bindings");
    lua_setfield(L, -2, "bindings");
    s->kernel_ref = lua_ref(L, -1);
    // The session's os: time alone, read from the kernel table's clock,
    // which open and each eval give; nothing is read from the process.
    lua_newtable(L);
    lua_pushvalue(L, -2);
    lua_pushcclosure(L, l_os_time, "time", 1);
    lua_setfield(L, -2, "time");
    lua_setglobal(L, "os");
    lua_setglobal(L, "kernel");

    size_t bc_size = 0;
    lua_CompileOptions copts{};
    copts.optimizationLevel = 1;
    copts.debugLevel = 1;
    char* bc = luau_compile(SESSION_PRELUDE, std::strlen(SESSION_PRELUDE), &copts, &bc_size);
    if (bc && luau_load(L, "=prelude", bc, bc_size, 0) == 0) {
        s->prelude_proto = static_cast<const Closure*>(lua_topointer(L, -1))->l.p;
        add_protos(s->prelude_protos, s->prelude_proto);
        lua_pushvalue(L, -1);
        s->prelude_ref = lua_ref(L, -1);
        lua_pop(L, 1);
        lua_pushcfunction(L, l_yieldwait, "yieldwait");
        lua_pushcfunction(L, l_startcall, "startcall");
        lua_pushcfunction(L, l_take, "take");
        lua_pushcfunction(L, l_cellkey, "cellkey");
        lua_pushcfunction(L, l_listing, "listing");
        lua_pushcfunction(L, l_json_encode, "jsontext");
        lua_pushcfunction(L, l_park, "park");
        lua_pushcfunction(L, l_iscell, "iscell");
        lua_call(L, 8, 7);
        s->track_timers_ref = lua_ref(L, -1);
        lua_pop(L, 1);
        s->ledgers_ref = lua_ref(L, -1);
        lua_pop(L, 1);
        s->data_handles_ref = lua_ref(L, -1);
        lua_pop(L, 1);
        s->call_handle_ref = lua_ref(L, -1);
        lua_pop(L, 1);
        s->handle_ref = lua_ref(L, -1);
        lua_pop(L, 1);
        s->runner_ref = lua_ref(L, -1);
        lua_pop(L, 1);
        lua_setglobal(L, "tools");
    }
    std::free(bc);

    luaL_sandbox(L);
    s->S = lua_newthread(L);
    s->s_ref = lua_ref(L, -1);
    lua_pop(L, 1);
    // The cells' globals: a store whose misses read the libraries, behind an
    // empty table whose every write goes through l_global_newindex, which
    // names the binding. Cells load code again and again into threads that
    // share these globals, and a later cell may change a global an earlier one
    // read: the environment is not safe, so no import is resolved at load.
    lua_State* S = s->S;
    lua_newtable(S);                          // store
    s->store_ref = lua_ref(S, -1);
    lua_newtable(S);
    lua_pushvalue(S, LUA_GLOBALSINDEX);
    lua_setfield(S, -2, "__index");
    lua_setmetatable(S, -2);
    lua_newtable(S);                          // globals
    lua_newtable(S);                          // its metatable
    lua_pushvalue(S, -3);
    lua_setfield(S, -2, "__index");
    lua_pushvalue(S, -3);
    lua_pushcclosure(S, l_global_newindex, "newindex", 1);
    lua_setfield(S, -2, "__newindex");
    lua_setmetatable(S, -2);
    lua_replace(S, LUA_GLOBALSINDEX);
    // The json global lives in the store behind the cells' globals, so a
    // cell's write to it goes through l_global_newindex, which refuses it.
    register_json(S);
    lua_setfield(S, -2, "json");
    lua_pop(S, 1);
    lua_setsafeenv(S, LUA_GLOBALSINDEX, false);
    // The built-in values a snapshot stores by name: the libraries' globals
    // and their members, and json's.
    lua_pushvalue(L, LUA_GLOBALSINDEX);
    register_members(L, s, "", lua_gettop(L), true);
    lua_pop(L, 1);
    lua_getref(L, s->store_ref);
    lua_getfield(L, -1, "json");
    if (lua_istable(L, -1)) {
        register_builtin(L, s, "json", -1);
        register_members(L, s, "json", lua_gettop(L), false);
    }
    lua_pop(L, 2);
    register_prelude(L, s);
    return 0;
}

// l_set_kernel_cut sets kernel.cut to the JSON value ud points at, or to
// nil when it points at none or at null. The kernel table is read-only to
// cells, so it is writable only for this write.
int l_set_kernel_cut(lua_State* L) {
    const auto* cut = static_cast<const JsonVal*>(lua_touserdata(L, 1));
    lua_pop(L, 1);
    lua_getglobal(L, "kernel");
    if (!lua_istable(L, -1)) return 0;
    if (cut && cut->kind != JsonVal::JNull) {
        push_json(L, *cut);
    } else {
        lua_pushnil(L);
    }
    bool ro = lua_getreadonly(L, -2) != 0;
    lua_setreadonly(L, -2, false);
    lua_setfield(L, -2, "cut");
    lua_setreadonly(L, -1, ro);
    return 0;
}

} // namespace

extern "C" {

void kp_session_free(kp_session* s) {
    if (!s) return;
    lua_close(s->L);
    delete s;
}

char* kp_cell_start(kp_session* s, const char* cell, const char* code, size_t code_len, const char* given_json) {
    std::string id = cell ? cell : "";
    if (!s || s->running || s->cells.count(id)) return state_only("refused");
    std::string src = code ? std::string(code, code_len) : "";
    size_t bc_size = 0;
    lua_CompileOptions copts{};
    copts.optimizationLevel = 1;
    copts.debugLevel = 1;
    char* bc = luau_compile(src.data(), src.size(), &copts, &bc_size);
    // The cell's thread and its chunk are made protected: a memory error
    // there ends the cell before it ran.
    CellPrep prep{&src, bc, bc_size, nullptr, LUA_NOREF, LUA_NOREF, "syntax error", false};
    int prc = protect(s->S, l_cell_prepare, &prep);
    std::free(bc);
    if (prc != 0 || !prep.loaded) {
        if (prep.chunk_ref != LUA_NOREF) lua_unref(s->S, prep.chunk_ref);
        if (prep.ref != LUA_NOREF) lua_unref(s->S, prep.ref);
        JsonVal r = ended_error(s, id, prc != 0 ? heap_limit_message(s) : "ParseError: " + prep.err);
        r.obj["output"] = JsonVal::make_arr();
        if (prc != 0) collect(s);
        return alloc_c_str(dump_json(r));
    }
    lua_State* T = prep.T;
    s->cells[id] = kp_session::Cell{T, prep.ref, {}};
    s->declarations[id] = declarations_of(src);
    // What the host gives the cell: {"computeMs":N}, a whole N above 0 (and
    // at most 9e12, so its nanoseconds fit) the milliseconds of compute it
    // may use; any other N, or none, is no bound; a member it does not know
    // is ignored.
    JsonVal given = JsonVal::make_null();
    if (given_json && *given_json) {
        JsonParser p(given_json);
        if (!p.parse(given)) given = JsonVal::make_null();
    }
    if (given.kind == JsonVal::JObj) {
        auto ms = given.obj.find("computeMs");
        if (ms != given.obj.end() && ms->second.kind == JsonVal::JNum && ms->second.n >= 1 && ms->second.n <= 9e12 && std::floor(ms->second.n) == ms->second.n) {
            s->cells[id].ms = static_cast<int64_t>(ms->second.n);
            s->cells[id].left = s->cells[id].ms * 1000000;
        }
        // Its listing: {"tools":[{id, description, input?}...]} and
        // {"withheld":[{id, reason}...]}; a given without tools gives none.
        auto tools = given.obj.find("tools");
        if (tools != given.obj.end() && tools->second.kind == JsonVal::JArr) {
            s->cells[id].listed = true;
            s->cells[id].tools = std::move(tools->second);
            auto withheld = given.obj.find("withheld");
            if (withheld != given.obj.end() && withheld->second.kind == JsonVal::JArr) s->cells[id].withheld = std::move(withheld->second);
        }
        // Its output bound: {"outputChars":N}, a whole N above 0 (at most
        // 2^50): print keeps a head and a tail of 4N bytes each (a character
        // the host counts is at most 4 bytes); any other N, or none, keeps all.
        // The host's clock: {"clock":N}, a whole N above 0 (at most 2^53,
        // so a double holds it), milliseconds since the epoch, is kernel.clock
        // from this cell on; any other N, or none, keeps the clock it had.
        auto clock = given.obj.find("clock");
        if (clock != given.obj.end() && clock->second.kind == JsonVal::JNum && clock->second.n >= 1 && clock->second.n <= 9007199254740992.0 && std::floor(clock->second.n) == clock->second.n) {
            lua_getref(s->S, s->kernel_ref);
            lua_setreadonly(s->S, -1, false);
            lua_pushnumber(s->S, clock->second.n);
            lua_setfield(s->S, -2, "clock");
            lua_setreadonly(s->S, -1, true);
            lua_pop(s->S, 1);
        }
        auto chars = given.obj.find("outputChars");
        if (chars != given.obj.end() && chars->second.kind == JsonVal::JNum && chars->second.n >= 1 && chars->second.n <= 1125899906842624.0 && std::floor(chars->second.n) == chars->second.n) {
            kp_session::Kept k;
            k.bound = static_cast<size_t>(chars->second.n) * 4;
            k.head_left = k.bound;
            s->kept[id] = std::move(k);
        }
    }
    // kernel.cut is the host's record of the session's last cut, as its eval
    // gave it ("cut"), or nil when the eval gave none.
    const JsonVal* cut = given.kind == JsonVal::JObj ? given.get("cut") : nullptr;
    if (protect(s->L, l_set_kernel_cut, const_cast<JsonVal*>(cut)) != 0) collect(s);
    lua_getref(T, s->runner_ref);
    lua_getref(T, prep.chunk_ref);
    lua_unref(s->S, prep.chunk_ref);
    return run(s, id, T, 1);
}

void kp_cell_settle(kp_session* s, int64_t call, int ok, const char* value_json) {
    if (!s) return;
    JsonVal v = JsonVal::make_null();
    if (value_json && *value_json) {
        JsonParser p(value_json);
        if (!p.parse(v)) v = JsonVal::make_null();
    }
    s->results[call] = std::make_pair(ok != 0, std::move(v));
    s->held.erase(call);
}

void kp_cell_settle_held(kp_session* s, int64_t call, const char* handle, const char* tool, const char* message) {
    if (!s) return;
    JsonVal v = JsonVal::make_obj();
    v.obj["held"] = JsonVal::make_str(handle ? handle : "");
    v.obj["tool"] = JsonVal::make_str(tool ? tool : "");
    v.obj["error"] = JsonVal::make_str(message ? message : "");
    s->results[call] = std::make_pair(false, std::move(v));
    s->held.insert(call);
}

char* kp_cell_resume(kp_session* s, const char* cell) {
    std::string id = cell ? cell : "";
    if (!s || s->running) return state_only("refused");
    auto it = s->cells.find(id);
    if (it == s->cells.end()) return state_only("unknown");
    // An interrupted cell runs no step again: its cut is queued behind.
    if (s->interrupted.count(id)) return state_only("interrupted");
    lua_State* T = it->second.T;
    if (lua_status(T) != LUA_YIELD) return state_only("refused");
    return run(s, id, T, 0);
}

char* kp_cell_cut(kp_session* s, const char* cell) {
    std::string id = cell ? cell : "";
    if (!s || s->running) return state_only("refused");
    heard_answered(id);
    s->interrupted.erase(id);
    if (!s->cells.count(id)) return state_only("unknown");
    // The cell's maps that had not returned, as the prelude's ledgers write
    // them: one JSON text, a list; a ledger that cannot be read is none.
    std::string maps = "[]";
    if (s->ledgers_ref != LUA_NOREF) {
        lua_State* S = s->S;
        int top = lua_gettop(S);
        lua_getref(S, s->ledgers_ref);
        lua_pushlstring(S, id.data(), id.size());
        if (lua_pcall(S, 1, 1, 0) == 0 && lua_type(S, -1) == LUA_TSTRING) {
            size_t len = 0;
            const char* text = lua_tolstring(S, -1, &len);
            maps.assign(text, len);
        }
        lua_settop(S, top);
    }
    drop_cell(s, id);
    s->kept.erase(id);
    JsonVal r = JsonVal::make_obj();
    r.obj["state"] = JsonVal::make_str("cut");
    r.obj["output"] = JsonVal::make_arr();
    std::string answer = dump_json(r);
    answer.pop_back();
    answer += ",\"maps\":";
    answer += maps;
    answer.push_back('}');
    return alloc_c_str(answer);
}

char* kp_session_snapshot(kp_session* s, int delta) {
    if (!s || s->running) return state_only("refused");
    lua_State* S = s->S;
    std::vector<std::string> names = store_names(S, s);
    std::string answer = "{\"bindings\":[", omitted, same;
    size_t kept = 0;
    bool short_of_memory = false;
    std::map<std::string, kp_session::Digest> answered;
    for (const auto& name : names) {
        // A binding's text goes into the answer in place, after its name;
        // a binding that fails is cut back to where it started. It is read
        // protected: a memory error omits it as too-large.
        size_t mark = answer.size();
        if (kept > 0) answer.push_back(',');
        answer += "{\"name\":";
        escape_json_str(name, answer);
        answer += ",\"value\":";
        size_t from = answer.size();
        SnapOne one{s, &name, &answer, false, ""};
        if (protect(S, l_snapshot_one, &one) != 0) {
            one.ok = false;
            one.why = "too-large";
            short_of_memory = true;
        }
        if (one.ok) {
            // A kept global's text is compared with what the last answer
            // said, by its digest; one that matches is named in same.
            kp_session::Digest d = kp_session::Digest::of(answer.data() + from, answer.size() - from);
            auto last = s->answered.find(name);
            bool unchanged = delta && last != s->answered.end() && last->second == d;
            answered[name] = d;
            if (unchanged) {
                answer.resize(mark);
                if (!same.empty()) same.push_back(',');
                escape_json_str(name, same);
                continue;
            }
            answer.push_back('}');
            ++kept;
            continue;
        }
        answer.resize(mark);
        if (!omitted.empty()) omitted.push_back(',');
        omitted += "{\"name\":";
        escape_json_str(name, omitted);
        omitted += ",\"reason\":";
        escape_json_str(one.why, omitted);
        omitted.push_back('}');
    }
    if (short_of_memory) collect(s);
    s->answered = std::move(answered);
    answer += "],\"omitted\":[";
    answer += omitted;
    answer += "],\"same\":[";
    answer += same;
    answer += "]}";
    return alloc_c_str(answer);
}

char* kp_session_restore(kp_session* s, const char* bindings_json) {
    if (!s || s->running) return state_only("refused");
    // A restored session's next snapshot is whole: what it answered before
    // is forgotten.
    s->answered.clear();
    // The list is read a binding at a time with the parser's cursor, after
    // one pass that checks it is one JSON value and builds nothing: each
    // value goes to the VM from its text, and no tree of the list is made.
    JsonParser in(bindings_json ? bindings_json : "");
    JsonVal names = JsonVal::make_arr();
    if (in.whole() && in.eat('[')) {
        lua_State* S = s->S;
        int top = lua_gettop(S);
        std::set<std::string> defined;
        bool short_of_memory = false;
        bool more = !in.eat(']');
        while (more) {
            // A binding as Restore writes it, {"name":...,"value":...}, is read
            // from its text; one spelled otherwise is read as a tree.
            size_t at = in.pos();
            std::string k, name;
            size_t from = 0;
            bool text = in.eat('{') && in.key(k) && k == "name" && in.string(name) && in.eat(',') && in.key(k) && k == "value";
            if (text) {
                from = in.pos();
                text = in.skip() && in.eat('}');
            }
            JsonVal b;
            const JsonVal* value = nullptr;
            if (!text) {
                in.seek(at);
                in.value(b);
                const JsonVal* n = b.get("name");
                value = b.get("value");
                if (n && n->kind == JsonVal::JStr) name = n->s; else value = nullptr;
            }
            size_t end = in.pos();
            more = in.eat(',');
            if (name == "json" || (!text && !value)) continue;
            // Each binding is built protected: one the VM has no room for is
            // skipped like one it cannot read, and is not named.
            RestoreOne one{s, &name, value, &in, from, false};
            int rc = protect(S, l_restore_one, &one);
            lua_settop(S, top);
            in.seek(end);
            more = in.eat(',');
            if (rc != 0) short_of_memory = true;
            if (rc != 0 || !one.ok) continue;
            if (defined.insert(name).second) names.arr.push_back(JsonVal::make_str(name));
        }
        // The chunks the restore loaded are held by the closures made of
        // them, no longer by the restore.
        for (auto& c : s->restore_chunks) lua_unref(S, c.second);
        s->restore_chunks.clear();
        if (short_of_memory) collect(s);
    }
    JsonVal r = JsonVal::make_obj();
    r.obj["names"] = std::move(names);
    return alloc_c_str(dump_json(r));
}

void kp_interrupt(const char* cell) {
    Heard& h = heard();
    if (!cell || !*cell) {
        {
            std::lock_guard<std::mutex> lock(h.mu);
            h.gone.store(true, std::memory_order_relaxed);
        }
        h.cv.notify_all();
        return;
    }
    {
        std::lock_guard<std::mutex> lock(h.mu);
        ++h.cuts[cell];
    }
    h.gen.fetch_add(1, std::memory_order_release);
    h.cv.notify_all();
}

} // extern "C"


// The process's one session, for a host that keeps no state of its own (the
// kernel worker's Ergo provider, modules/atlas/kernel/luauvm, is a value of
// no fields, so a law's drawn provider is as good as the one New makes).
static std::atomic<kp_session*> kp_process_slot{nullptr};

extern "C" {

kp_session* kp_process_session(void) { return kp_process_slot.load(std::memory_order_acquire); }

void kp_process_set(kp_session* s) { kp_process_slot.store(s, std::memory_order_release); }

} // extern "C"
