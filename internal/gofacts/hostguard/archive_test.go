package hostguard

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestPureArchivesAgreeAcrossHostStates is the property of the packages
// PURE-TIER-WIDEN adds to v1.PureImports: a body that uses only their
// admitted members over bytes in memory (a tar in a gzip, a zip, a flate
// stream, an ed25519 signature, io.Copy and errors.Is over them) gives
// byte-equal results under the guard's two host states (working directory,
// HOME, TZ, time.Local, GOMAXPROCS), and reads back what it wrote (the
// reference model: the drawn files). Times are compared as Unix seconds:
// the zone of a time.Time that time.Unix makes is the process's
// (TIME-UNIX-LOCAL-ZONE), and the property shows it differs between the
// states, so the states do differ in zone.
//
// Mutant it alone catches: pure-guard-same-zone (the guard's states share
// one time.Local; TestPureGoFactsHold plants only a working-directory
// reader).
//
// ERGO_ARCHIVE_SEED=N replays one seed.
func TestPureArchivesAgreeAcrossHostStates(t *testing.T) {
	seeds, first := 40, uint64(1)
	if s := os.Getenv("ERGO_ARCHIVE_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("ERGO_ARCHIVE_SEED=%q is not a seed", s)
		}
		first, seeds = n, 1
	}
	a, b, done, err := pureStates()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	zones := 0
	for seed := first; seed < first+uint64(seeds); seed++ {
		files := drawFiles(rand.New(rand.NewPCG(seed, 0xa5c)))
		var outs [2]archiveRun
		for i, s := range []ambient{a, b} {
			restore, err := s.enter()
			if err != nil {
				t.Fatal(err)
			}
			outs[i] = archiveBody(files)
			restore()
		}
		replay := fmt.Sprintf("replay: ERGO_ARCHIVE_SEED=%d go test -count=1 -run '^TestPureArchivesAgreeAcrossHostStates$' ./internal/gofacts/hostguard", seed)
		for i, o := range outs {
			if o.err != nil {
				t.Fatalf("seed %d, state %d: %v\n%s", seed, i, o.err, replay)
			}
		}
		if !bytes.Equal(outs[0].bytes, outs[1].bytes) {
			t.Fatalf("seed %d: the bodies' bytes differ between the host states\n%s", seed, replay)
		}
		if outs[0].zone != outs[1].zone {
			zones++
		}
	}
	if zones == 0 {
		t.Errorf("no seed read a header time whose zone differs between the guard's states: the states do not differ in time.Local")
	}
}

type archiveFile struct {
	name string
	data []byte
	mod  int64
}

// drawFiles draws one to four small files with distinct names.
func drawFiles(r *rand.Rand) []archiveFile {
	n := 1 + r.IntN(4)
	out := make([]archiveFile, n)
	for i := range out {
		data := make([]byte, r.IntN(300))
		for j := range data {
			data[j] = byte(r.IntN(4) * 61) // repetitive, so flate finds matches
		}
		out[i] = archiveFile{name: fmt.Sprintf("d%d/f%d.txt", r.IntN(3), i), data: data, mod: 1_600_000_000 + r.Int64N(100_000_000)}
	}
	return out
}

// archiveRun is one run's bytes: every archive written and every value
// read back, and the zone text of a header time read back.
type archiveRun struct {
	bytes []byte
	zone  string
	err   error
}

// archiveBody is the body under test: admitted members only, over memory.
func archiveBody(files []archiveFile) (run archiveRun) {
	var out bytes.Buffer
	fail := func(err error) archiveRun { return archiveRun{err: err} }
	check := func(name string, got, want []byte) error {
		if !bytes.Equal(got, want) {
			return fmt.Errorf("%s reads back %d bytes, not the %d written", name, len(got), len(want))
		}
		return nil
	}

	// A tar in a gzip, written and read back.
	var tgz bytes.Buffer
	gw := gzip.NewWriter(&tgz)
	tw := tar.NewWriter(gw)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.data)), ModTime: time.Unix(f.mod, 0), Typeflag: tar.TypeReg}); err != nil {
			return fail(err)
		}
		if _, err := tw.Write(f.data); err != nil {
			return fail(err)
		}
	}
	if err := tw.Close(); err != nil {
		return fail(err)
	}
	if err := gw.Close(); err != nil {
		return fail(err)
	}
	out.Write(tgz.Bytes())
	gr, err := gzip.NewReader(bytes.NewReader(tgz.Bytes()))
	if err != nil {
		return fail(err)
	}
	tr := tar.NewReader(gr)
	for i := 0; ; i++ {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			if i != len(files) {
				return fail(fmt.Errorf("the tar reads back %d files, not %d", i, len(files)))
			}
			break
		}
		if err != nil {
			return fail(err)
		}
		var data bytes.Buffer
		if _, err := io.Copy(&data, tr); err != nil {
			return fail(err)
		}
		if h.Name != files[i].name || h.ModTime.Unix() != files[i].mod {
			return fail(fmt.Errorf("tar header %d reads back %s at %d, not %s at %d", i, h.Name, h.ModTime.Unix(), files[i].name, files[i].mod))
		}
		if err := check(h.Name, data.Bytes(), files[i].data); err != nil {
			return fail(err)
		}
		fmt.Fprintf(&out, "%s %d %d\n", h.Name, h.ModTime.Unix(), data.Len())
		if i == 0 {
			run.zone = h.ModTime.Location().String()
		}
	}

	// A zip, written and read back.
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for _, f := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: time.Unix(f.mod, 0).UTC()})
		if err != nil {
			return fail(err)
		}
		if _, err := w.Write(f.data); err != nil {
			return fail(err)
		}
	}
	if err := zw.Close(); err != nil {
		return fail(err)
	}
	out.Write(zb.Bytes())
	zr, err := zip.NewReader(bytes.NewReader(zb.Bytes()), int64(zb.Len()))
	if err != nil {
		return fail(err)
	}
	for i, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			return fail(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return fail(err)
		}
		if err := check(zf.Name, data, files[i].data); err != nil {
			return fail(err)
		}
		fmt.Fprintf(&out, "%s %d %d\n", zf.Name, zf.Modified.Unix(), len(data))
	}

	// A flate stream of every file, written and read back.
	var all, fl bytes.Buffer
	for _, f := range files {
		all.Write(f.data)
	}
	fw, err := flate.NewWriter(&fl, flate.BestCompression)
	if err != nil {
		return fail(err)
	}
	fw.Write(all.Bytes())
	fw.Close()
	out.Write(fl.Bytes())
	back, err := io.ReadAll(flate.NewReader(bytes.NewReader(fl.Bytes())))
	if err != nil {
		return fail(err)
	}
	if err := check("the flate stream", back, all.Bytes()); err != nil {
		return fail(err)
	}

	// An ed25519 key from a seed (the archive's first bytes), a signature
	// of the tar in the gzip, and its verification.
	seed := make([]byte, ed25519.SeedSize)
	copy(seed, tgz.Bytes())
	key := ed25519.NewKeyFromSeed(seed)
	sig := ed25519.Sign(key, tgz.Bytes())
	if !ed25519.Verify(key.Public().(ed25519.PublicKey), tgz.Bytes(), sig) {
		return fail(errors.New("ed25519 refutes its own signature"))
	}
	out.Write(sig)
	run.bytes = out.Bytes()
	return run
}
