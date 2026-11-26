package lower

import (
	"testing"

	"ergo.local/prototype/internal/lawledger"
)

// stdConfigLawsProbe restates the laws of std config (laws.ergo, the
// member laws of Config over Memory, and RevealIsTheValue) as Ergo
// property tests, with the package's private helpers (loadOne,
// loadSettings and the record types) written out again.
const stdConfigLawsProbe = `import config
import flag
import json
import strconv
import strings
import time
import toml
import utf8

type one { N int }

func loadOne(spec config.Spec) Option[int] fails config.Unreadable | config.Malformed | WireWrongKind needs config.Config {
	let v = config.Load[one](spec) catch {
	case WireMissingField:
		return None
	case config.Unreadable as u:
		return u
	case config.Malformed as m:
		return m
	case WireWrongKind as w:
		return w
	}
	Some{Value: v.N}
}

test ConfigHigherLayerWins(f Option[int], e Option[int], file Option[int], d Option[int]) {
	let set = flag.Set{Name: "t", Usage: "", Flags: []flag.Flag{flag.OptionalInt("n", "")}, Args: []flag.ArgSpec{}}
	let mut args = []string{}
	let mut env = Map[string, string]{}
	let mut files = Map[string, string]{}
	let mut defaults = config.NoDefaults()
	let mut want Option[int] = None
	match d {
	case Some as x:
		defaults = config.DefaultsOf(one{N: x.Value})
		want = x
	case None:
	}
	match file {
	case Some as x:
		files = Map[string, string]{"c.json": "{\"n\": " + strconv.Itoa(x.Value) + "}"}
		want = x
	case None:
	}
	match e {
	case Some as x:
		env = Map[string, string]{"T_N": strconv.Itoa(x.Value), "TN": "0", "T": "0"}
		want = x
	case None:
	}
	match f {
	case Some as x:
		args = []string{"--n=" + strconv.Itoa(x.Value)}
		want = x
	case None:
	}
	let v = flag.Parse(set, args) catch {
	case _:
		assert false
		return
	}
	let spec = config.Spec{Prefix: "T", Flags: config.FromFlags(v), Files: []config.File{config.File{Path: "c.json", Format: config.JSON}, config.File{Path: "none.toml", Format: config.TOML}}, Defaults: defaults}
	let got = with context { config.Config: config.NewMemory(env, files) } {
		loadOne(spec)
	} catch {
	case _:
		assert false
		return
	}
	assert got == want
}

type server { Host string, Debug bool }
type quiet {}
type loud { Level int }
type volume = quiet | loud
type settings { Name string, Port int, Ratio float64, Tags []string, Server server, Volume volume }

func loadSettings(path string, format config.Format) Option[settings] needs config.Config {
	let spec = config.Spec{Prefix: "", Flags: config.NoFlags(), Files: []config.File{config.File{Path: path, Format: format}}, Defaults: config.NoDefaults()}
	let v = config.Load[settings](spec) catch {
	case _:
		return None
	}
	Some{Value: v}
}

test ConfigRoundTripsThroughFiles(v settings) {
	let mut texts = utf8.ValidString(v.Name) && utf8.ValidString(v.Server.Host)
	for t in v.Tags {
		texts = texts && utf8.ValidString(t)
	}
	if !texts {
		return
	}
	let asJSON = json.Encode(json.Codec[settings]{MaxBytes: 0, MaxDepth: 0}, v)
	let asTOML = toml.Encode(v) catch {
	case toml.Unrepresentable:
		assert false
		return
	}
	let files = Map[string, string]{"c.json": asJSON, "c.toml": asTOML}
	with context { config.Config: config.NewMemory(Map[string, string]{}, files) } {
		assert loadSettings("c.json", config.JSON) == Some{Value: v}
		assert loadSettings("c.toml", config.TOML) == Some{Value: v}
	}
}

test ConfigNamesInvert(picks []int) {
	let words = []string{"port", "apiToken", "httpStatus", "v2Path", "x", "userID", "logLevel"}
	let mut parts = []string{}
	for p in picks {
		parts = parts.Append(words[if p < 0 { -(p % len(words)) } else { p % len(words) }])
	}
	if len(parts) == 0 {
		return
	}
	let key = strings.Join(parts, ".")
	assert config.FlagKey(config.FlagName(key)) == key
	assert config.EnvKey("P", config.EnvName("P", key)) == key
}

type stamped { At time.Time }

// ConfigReaderStringBytesReadsString restates the law through Load: the
// reader is private, and a Time, an append-form pair, decodes through its
// StringBytes, so the instant read back is the one written.
test ConfigReaderStringBytesReadsString(t time.Time) {
	let files = Map[string, string]{"c.json": "{\"at\": \"" + t.Format(time.RFC3339Nano) + "\"}"}
	let spec = config.Spec{Prefix: "", Flags: config.NoFlags(), Files: []config.File{config.File{Path: "c.json", Format: config.JSON}}, Defaults: config.NoDefaults()}
	let got = with context { config.Config: config.NewMemory(Map[string, string]{}, files) } {
		config.Load[stamped](spec)
	} catch {
	case _:
		assert false
		return
	}
	assert got.At == t
}

test ConfigRevealIsTheValue(v string, n int) {
	assert config.NewRedacted(v).Reveal() == v && config.NewRedacted(n).Reveal() == n
}

test ConfigConfigEnvironAgreesWithLookup(m config.Memory, name string) {
	let vars = m.Environ(name)
	let mut sorted = true
	for i, v in vars {
		assert strings.HasPrefix(v.Name, name) && m.Lookup(v.Name) == (Some{Value: v.Text})
		if i > 0 && strings.Compare(vars[i-1].Name, v.Name) >= 0 {
			sorted = false
		}
	}
	let listed = len(vars) > 0 && vars[0].Name == name
	match m.Lookup(name) {
	case Some:
		assert sorted && listed
	case None:
		assert sorted && !listed
	}
}

test ConfigConfigReadIsRepeatable(m config.Memory, path string) {
	let first = m.ReadFile(path) catch {
	case config.Unreadable as u:
		let _ = m.ReadFile(path) catch {
		case config.Unreadable as v:
			assert u == v
			return
		}
		assert false
		return
	}
	let second = m.ReadFile(path) catch {
	case config.Unreadable:
		assert false
		return
	}
	assert first == second
}
`

// stdConfigLawStatements is the statement of each law the probe restates,
// by ledger key; lawledger.Run holds it equal to the ledger.
var stdConfigLawStatements = map[string]string{
	"config HigherLayerWins":                `HigherLayerWins(f option.Option[int], e option.Option[int], file option.Option[int], d option.Option[int]) { let set = flag.Set{Name: "t", Usage: "", Flags: []flag.Flag{flag.OptionalInt("n", "")}, Args: []flag.ArgSpec{}} let mut args = []string{} let mut env = Map[string, string]{} let mut files = Map[string, string]{} let mut defaults = NoDefaults() let mut want option.Option[int] = option.None match d { case option.Some as x: defaults = DefaultsOf(one{N: x.Value}) want = x case option.None: } match file { case option.Some as x: files = Map[string, string]{"c.json": "{\"n\": " + strconv.Itoa(x.Value) + "}"} want = x case option.None: } match e { case option.Some as x: env = Map[string, string]{"T_N": strconv.Itoa(x.Value), "TN": "0", "T": "0"} want = x case option.None: } match f { case option.Some as x: args = []string{"--n=" + strconv.Itoa(x.Value)} want = x case option.None: } let v = flag.Parse(set, args) catch { case _: return false } let spec = Spec{Prefix: "T", Flags: FromFlags(v), Files: []File{File{Path: "c.json", Format: JSON}, File{Path: "none.toml", Format: TOML}}, Defaults: defaults} let got = with context { Config: NewMemory(env, files) } { loadOne(spec) } catch { case _: return false } got == want }`,
	"config ReaderStringBytesReadsString":   `ReaderStringBytesReadsString(s string, pre []byte) { let a = newReader(scalar{Value: json.Str{Value: s}, From: FromDefault}) let b = newReader(scalar{Value: json.Str{Value: s}, From: FromDefault}) let got = try a.StringBytes(pre) utf8.String(got) == utf8.String(pre)+try b.String() }`,
	"config RoundTripsThroughFiles":         `RoundTripsThroughFiles(v settings) { let mut texts = utf8.ValidString(v.Name) && utf8.ValidString(v.Server.Host) for t in v.Tags { texts = texts && utf8.ValidString(t) } if !texts { return true } let asJSON = json.Encode(json.Codec[settings]{MaxBytes: 0, MaxDepth: 0}, v) let asTOML = toml.Encode(v) catch { case toml.Unrepresentable: return false } let files = Map[string, string]{"c.json": asJSON, "c.toml": asTOML} with context { Config: NewMemory(Map[string, string]{}, files) } { loadSettings("c.json", JSON) == option.Some{Value: v} && loadSettings("c.toml", TOML) == option.Some{Value: v} } }`,
	"config NamesInvert":                    `NamesInvert(picks []int) { let words = []string{"port", "apiToken", "httpStatus", "v2Path", "x", "userID", "logLevel"} let mut parts = []string{} for p in picks { parts = parts.Append(words[if p < 0 { -(p % words.Len()) } else { p % words.Len() }]) } if parts.Len() == 0 { return true } let key = strings.Join(parts, ".") FlagKey(FlagName(key)) == key && EnvKey("P", EnvName("P", key)) == key }`,
	"config RevealIsTheValue":               `RevealIsTheValue(v string, n int) { NewRedacted(v).Reveal() == v && NewRedacted(n).Reveal() == n }`,
	"config Config.EnvironAgreesWithLookup": `EnvironAgreesWithLookup(name string) { let vars = Environ(name) let mut sorted = true for i, v in vars { if !strings.HasPrefix(v.Name, name) || Lookup(v.Name) != (option.Some{Value: v.Text}) { return false } if i > 0 && strings.Compare(vars[i-1].Name, v.Name) >= 0 { sorted = false } } let listed = vars.Len() > 0 && vars[0].Name == name match Lookup(name) { case option.Some: sorted && listed case option.None: sorted && !listed } }`,
	"config Config.ReadIsRepeatable":        `ReadIsRepeatable(path string) { let first = ReadFile(path) catch { case Unreadable as u: let _ = ReadFile(path) catch { case Unreadable as v: return u == v } return false } let second = ReadFile(path) catch { case Unreadable: return false } first == second }`,
}

// TestStdConfigLawsRun runs the config probe's tests with --seed 1;
// lawledger.Run holds that the probe restates exactly the ledger's laws
// whose runner is this test, each with the row's statement, and that each
// passed. The member laws of Config run over a generated Memory; the Host
// provider reads the process's own environment and disk, which a seeded
// case cannot set.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs.
func TestStdConfigLawsRun(t *testing.T) {
	needsBuild(t)
	if laws := lawProbe(t, "stdconfig", stdConfigLawsProbe, stdConfigLawStatements); laws != nil {
		lawledger.Run(t, laws)
	}
}

const configDefaultsProbe = `import config
import utf8

type server { Host string, Debug bool }
type quiet {}
type loud { Level int }
type volume = quiet | loud
type settings { Name string, Port int, Ratio float64, Tags []string, Server server, Volume volume }

test DefaultsRoundTrip(v settings) {
	if !utf8.ValidString(v.Name) || !utf8.ValidString(v.Server.Host) {
		return
	}
	for tag in v.Tags {
		if !utf8.ValidString(tag) {
			return
		}
	}
	let spec = config.Spec{Prefix: "", Flags: config.NoFlags(), Files: []config.File{}, Defaults: config.DefaultsOf(v)}
	let got = with context { config.Config: config.NewMemory(Map[string, string]{}, Map[string, string]{}) } {
		config.Load[settings](spec)
	} catch {
	case _:
		assert false
		return
	}
	assert got == v
}
`

// TestConfigDefaultsRoundTrip verifies compiled default configuration values
// round-trip in a generated binary; it builds Go because defaults lowering
// initializes Go runtime values only seen by compiling and running.
func TestConfigDefaultsRoundTrip(t *testing.T) {
	needsBuild(t)
	exes := buildAll(t, []*lowered{lowerTestBuild(t, "configdefaults", configDefaultsProbe)}, true)
	if exes == nil {
		return
	}
	out, errout, code := runExeArgs(t, exes["configdefaults"], "--seed", "1")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errout)
	}
}
