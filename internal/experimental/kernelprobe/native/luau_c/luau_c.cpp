#include "kp_abi.h"
#include "lua.h"
#include "lualib.h"
#include "luacode.h"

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
                        if (cp < 0x80) {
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
// Nothing here waits on the host, reads a clock, or prints an address: what a
// cell sees comes from kp_session_new's arguments and the settled results.
// ---------------------------------------------------------------------------

struct kp_session {
    lua_State* L = nullptr;      // the main state: the libraries, read-only
    lua_State* S = nullptr;      // the session thread: its globals are the cells' globals
    int s_ref = 0;
    int ids_ref = 0;             // weak table object -> deterministic id, for tostring
    int runner_ref = 0;          // the prelude's cell runner
    int next_id = 0;
    int64_t next_call = 0;
    struct Cell { lua_State* T; int ref; std::vector<std::string> bound; };
    std::map<std::string, Cell> cells;
    lua_State* running = nullptr; // the cell thread being resumed, if any
    std::string running_cell;
    bool waiting = false;         // the running cell yielded to wait on its calls
    JsonVal outbox = JsonVal::make_arr(); // calls the running cell started since it last stopped
    std::map<int64_t, std::pair<bool, JsonVal>> results;
    std::vector<std::string> output;
};

namespace {

kp_session* session_of(lua_State* L) {
    return static_cast<kp_session*>(lua_callbacks(L)->userdata);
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
    s->output.push_back(std::move(line));
    return 0;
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

// l_take(n) is nil while call n has no result, else ok and the value (once).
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
    return 2;
}

// l_yieldwait stops the cell until its caller resumes it.
int l_yieldwait(lua_State* L) {
    kp_session* s = session_of(L);
    if (L != s->running) {
        luaL_error(L, "HostCallOutsideCell: a host call is awaited only from the cell's own code, not from inside a coroutine");
    }
    if (!lua_isyieldable(L)) {
        luaL_error(L, "HostCallOutsideCell: a host call cannot be awaited across a metamethod or a C call");
    }
    s->waiting = true;
    lua_settop(L, 0);
    return lua_yield(L, 0);
}

int l_cellkey(lua_State* L) {
    kp_session* s = session_of(L);
    lua_pushstring(L, s->running_cell.c_str());
    return 1;
}

// The prelude: tools.NAME(args) starts a call and waits for it; tools.start.NAME
// starts one and returns its handle; tools.all(handles) and tools.await(handle)
// wait. The runner runs a cell's chunk, then settles every call the cell
// started, and ends on its value with each handle in it replaced by the
// call's result.
const char* SESSION_PRELUDE = R"lua(
local yieldwait, startcall, take, cellkey = ...
local Handle = {}
local byCell = {}
local function start(name, mode, ...)
    local h = setmetatable({ n = startcall(name, mode, ...) }, Handle)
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
    local ok, v = take(h.n)
    if ok ~= nil then
        h.done = true
        h.ok = ok
        h.value = v
    end
end
local function await(hs)
    while true do
        local all = true
        for _, h in ipairs(hs) do
            settle(h)
            if not h.done then all = false end
        end
        if all then return end
        yieldwait()
    end
end
local function valueOf(h)
    if not h.ok then error(h.value, 0) end
    return h.value
end
local tools = setmetatable({
    start = setmetatable({}, { __index = function(_, name)
        return function(...) return start(name, "start", ...) end
    end }),
    all = function(hs)
        await(hs)
        local out = {}
        for i, h in ipairs(hs) do out[i] = valueOf(h) end
        return out
    end,
    await = function(h)
        await({ h })
        return valueOf(h)
    end,
}, { __index = function(_, name)
    return function(...)
        local h = start(name, "await", ...)
        await({ h })
        return valueOf(h)
    end
end })
local function resolve(v, seen)
    if getmetatable(v) == Handle then return v.value end
    if type(v) ~= "table" or seen[v] then return v end
    seen[v] = true
    local out = {}
    for k, x in pairs(v) do out[k] = resolve(x, seen) end
    return out
end
local function runner(fn)
    local key = cellkey()
    local packed = table.pack(pcall(fn))
    local list = byCell[key] or {}
    byCell[key] = nil
    if not packed[1] then error(packed[2], 0) end
    await(list)
    if packed.n <= 1 then return end
    local out = {}
    for i = 2, packed.n do
        out[i - 1] = resolve(packed[i], {})
    end
    return table.unpack(out, 1, packed.n - 1)
end
return tools, runner
)lua";

void drop_cell(kp_session* s, const std::string& cell) {
    auto it = s->cells.find(cell);
    if (it == s->cells.end()) return;
    lua_unref(s->L, it->second.ref);
    s->cells.erase(it);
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

JsonVal ended_error(kp_session* s, const std::string& cell, const std::string& message) {
    JsonVal r = JsonVal::make_obj();
    r.obj["state"] = JsonVal::make_str("ended");
    r.obj["status"] = JsonVal::make_str("error");
    r.obj["message"] = JsonVal::make_str(message);
    r.obj["bindings"] = bound_of(s, cell);
    drop_cell(s, cell);
    return r;
}

// run resumes the cell's thread with nargs values on its stack and reports how it stopped.
char* run(kp_session* s, const std::string& cell, lua_State* T, int nargs) {
    s->running = T;
    s->running_cell = cell;
    s->waiting = false;
    int rc = lua_resume(T, nullptr, nargs);
    s->running = nullptr;
    JsonVal r = JsonVal::make_obj();
    if (rc == LUA_YIELD && s->waiting) {
        r.obj["state"] = JsonVal::make_str("waiting");
        r.obj["calls"] = std::move(s->outbox);
    } else if (rc == LUA_YIELD || rc == LUA_BREAK) {
        r = ended_error(s, cell, "CellYielded: a cell yields only to wait on its host calls");
    } else if (rc == LUA_OK) {
        // Every returned value, in order. One value keeps the bare
        // "value" it has always had and no value keeps null; several
        // ride inside "value" as {"values":[...]} because the Ergo
        // relay (luauvm) forwards only the "value" member, so a
        // sibling member would be dropped before the stdout frame.
        JsonVal v = JsonVal::make_null();
        JsonVal all = JsonVal::make_arr();
        bool bad = false;
        std::set<const void*> seen;
        int nret = lua_gettop(T);
        for (int i = 1; i <= nret; ++i) {
            JsonVal elem;
            if (!lua_to_json(T, i, elem, seen, 0)) { bad = true; break; }
            all.arr.push_back(std::move(elem));
        }
        if (bad) {
            r = ended_error(s, cell, "InvalidDataValue: cell return value is not JSON-serializable");
        } else {
            if (nret == 1) {
                v = std::move(all.arr[0]);
            } else if (nret > 1) {
                v = JsonVal::make_obj();
                v.obj["values"] = std::move(all);
            }
            r.obj["state"] = JsonVal::make_str("ended");
            r.obj["status"] = JsonVal::make_str("ok");
            r.obj["value"] = std::move(v);
            r.obj["bindings"] = bound_of(s, cell);
            drop_cell(s, cell);
        }
    } else {
        size_t len = 0;
        const char* m = safe_tostring(T, -1, &len);
        r = ended_error(s, cell, m ? std::string(m, len) : "runtime error");
    }
    s->outbox = JsonVal::make_arr();
    r.obj["output"] = take_output(s);
    return alloc_c_str(dump_json(r));
}

char* state_only(const char* state) {
    JsonVal r = JsonVal::make_obj();
    r.obj["state"] = JsonVal::make_str(state);
    r.obj["output"] = JsonVal::make_arr();
    return alloc_c_str(dump_json(r));
}

} // namespace

extern "C" {

kp_session* kp_session_new(const char* session_id, int64_t clock_ms, int64_t seed) {
    auto* s = new kp_session();
    lua_State* L = luaL_newstate();
    s->L = L;
    lua_callbacks(L)->userdata = s;

    luaopen_base(L); lua_pop(L, 1);
    luaopen_table(L); lua_pop(L, 1);
    luaopen_string(L); lua_pop(L, 1);
    luaopen_math(L); lua_pop(L, 1);
    luaopen_bit32(L); lua_pop(L, 1);
    luaopen_utf8(L); lua_pop(L, 1);
    luaopen_coroutine(L); lua_pop(L, 1);
    luaopen_buffer(L); lua_pop(L, 1);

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

    lua_newtable(L);
    lua_pushstring(L, session_id ? session_id : "");
    lua_setfield(L, -2, "session");
    lua_pushnumber(L, static_cast<double>(clock_ms));
    lua_setfield(L, -2, "clock");
    lua_pushnumber(L, static_cast<double>(seed));
    lua_setfield(L, -2, "seed");
    lua_setglobal(L, "kernel");

    size_t bc_size = 0;
    lua_CompileOptions copts{};
    copts.optimizationLevel = 1;
    copts.debugLevel = 1;
    char* bc = luau_compile(SESSION_PRELUDE, std::strlen(SESSION_PRELUDE), &copts, &bc_size);
    if (bc && luau_load(L, "=prelude", bc, bc_size, 0) == 0) {
        lua_pushcfunction(L, l_yieldwait, "yieldwait");
        lua_pushcfunction(L, l_startcall, "startcall");
        lua_pushcfunction(L, l_take, "take");
        lua_pushcfunction(L, l_cellkey, "cellkey");
        lua_call(L, 4, 2);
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
    return s;
}

void kp_session_free(kp_session* s) {
    if (!s) return;
    lua_close(s->L);
    delete s;
}

char* kp_cell_start(kp_session* s, const char* cell, const char* code) {
    std::string id = cell ? cell : "";
    if (!s || s->running || s->cells.count(id)) return state_only("refused");
    std::string src = code ? code : "";
    size_t bc_size = 0;
    lua_CompileOptions copts{};
    copts.optimizationLevel = 1;
    copts.debugLevel = 1;
    char* bc = luau_compile(src.data(), src.size(), &copts, &bc_size);
    lua_State* T = lua_newthread(s->S);
    int ref = lua_ref(s->S, -1);
    lua_pop(s->S, 1);
    s->cells[id] = kp_session::Cell{T, ref, {}};
    lua_getref(T, s->runner_ref);
    int load_rc = bc ? luau_load(T, "=cell", bc, bc_size, 0) : 1;
    std::free(bc);
    if (load_rc != 0) {
        std::string err = lua_isstring(T, -1) ? lua_tostring(T, -1) : "syntax error";
        JsonVal r = ended_error(s, id, "ParseError: " + err);
        r.obj["output"] = JsonVal::make_arr();
        return alloc_c_str(dump_json(r));
    }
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
}

char* kp_cell_resume(kp_session* s, const char* cell) {
    std::string id = cell ? cell : "";
    if (!s || s->running) return state_only("refused");
    auto it = s->cells.find(id);
    if (it == s->cells.end()) return state_only("unknown");
    lua_State* T = it->second.T;
    if (lua_status(T) != LUA_YIELD) return state_only("refused");
    return run(s, id, T, 0);
}

char* kp_cell_cut(kp_session* s, const char* cell) {
    std::string id = cell ? cell : "";
    if (!s || s->running) return state_only("refused");
    if (!s->cells.count(id)) return state_only("unknown");
    drop_cell(s, id);
    return state_only("cut");
}

} // extern "C"
