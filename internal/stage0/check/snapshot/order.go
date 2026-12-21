package snapshot

import (
	"bytes"
	"reflect"
	"slices"

	"github.com/cevr/ergo/internal/stage0/reflectread"
)

// The order of a map's entries in a snapshot (compile-speed CS1b). A Go
// map ranges in a random order, so the generated map codecs (codec_gen.go)
// write the entries in the order entryOrder gives. Ids are given in the
// order the encoder meets objects, so a stable entry order makes every
// later id, and every later byte, stable too.
//
// Law ExportIsDeterministic: two checks of the same std export the same
// bytes. It rests on three facts:
//
//  1. The check is a function of the source (D16): a pass that ranges over
//     a map keyed by nodes and builds identities visits the keys in source
//     order (sourceorder.go).
//  2. The snapshot carries no memo keyed by object identity (exportgen
//     skipFields: the type table's memos), whose keys only identity tells
//     apart.
//  3. A map's entries are written in rank order. A rank names a key, then
//     its value, by what is already stable when the map is written: an
//     external's index, the id of an object written before, the id of a
//     syntax node (encodeSnapshot reaches each package's files first, so
//     every node of a file has its id), the place in this map's order of
//     an entry that holds the object (entryOrder), else the object's type
//     and fields, rankDepth pointers down.
//
// Keys whose ranks tie (at std, nodes the checker made from one origin)
// stay in the map's order, so they must encode alike:
// TestExportIsDeterministic exports with each run of tied keys reversed
// and gets the same bytes, and TestStdExportIsTheSameInEveryOrder writes
// each run in one order and then in the opposite one, both fixed by the
// tied objects' addresses, and gets the same bytes.

// rankDepth is how many pointers a rank follows to an object that has no
// id yet.
const rankDepth = 2

// tiesForTest, set only by tests, reorders each run of entries whose ranks
// tie, in place; entry is entryOrder's (TestExportIsDeterministic,
// TestStdExportIsTheSameInEveryOrder).
var tiesForTest func(run []int, entry func(i int) (key, value any))

// entryOrder returns the indexes 0 to n-1 of a map's entries in rank order;
// entry(i) returns pointers to key i and its value.
//
// Entries whose ranks tie may still name different objects below
// rankDepth, objects that are entries of the same map: the checker's
// intern table of key shapes (capset.go, contextMeter.shapeTab) holds
// shapes whose children are its own entries, so two shapes alike to
// rankDepth differ only in which entry a child is. The ids those
// entries get in the export are not known when the map is ranked, so a
// tied run is ranked again by the places, in this order, of the entries
// whose key or value is a pointer it names (entryOrderPlaces), until no
// run splits. A place is given only to an entry no other entry ties
// with, so it is a function of the ranks alone.
func (e *encoder) entryOrder(n int, entry func(i int) (key, value any)) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	if n < 2 {
		return order
	}
	ranks := make([][]byte, n)
	for i := range ranks {
		k, v := entry(i)
		ranks[i] = reflectread.Rank(reflectread.Rank(nil, k, rankDepth, e.known), v, rankDepth, e.known)
	}
	slices.SortFunc(order, func(a, b int) int { return bytes.Compare(ranks[a], ranks[b]) })
	runs := entryOrderRuns(order, func(a, b int) bool { return bytes.Equal(ranks[a], ranks[b]) })
	places := map[any]uint64{}
	known := func(x any) (byte, uint64, bool) {
		if tag, id, ok := e.known(x); ok {
			return tag, id, true
		}
		if p, ok := places[x]; ok {
			return entryOrderPlaceTag, p, true
		}
		return 0, 0, false
	}
	for len(runs) > 0 && entryOrderPlaces(order, runs, entry, places) {
		var next [][2]int
		for _, r := range runs {
			run := order[r[0]:r[1]]
			for _, i := range run {
				k, v := entry(i)
				ranks[i] = reflectread.Rank(reflectread.Rank(nil, k, rankDepth, known), v, rankDepth, known)
			}
			slices.SortFunc(run, func(a, b int) int { return bytes.Compare(ranks[a], ranks[b]) })
			for _, s := range entryOrderRuns(run, func(a, b int) bool { return bytes.Equal(ranks[a], ranks[b]) }) {
				next = append(next, [2]int{r[0] + s[0], r[0] + s[1]})
			}
		}
		runs = next
	}
	if tiesForTest != nil {
		for _, r := range runs {
			tiesForTest(order[r[0]:r[1]], entry)
		}
	}
	return order
}

// entryOrderPlaceTag tags a rank's pointer to an object that an entry of
// the map being ranked holds at its top: its place in the order follows.
// It is none of the tags known gives (1 to 3).
const entryOrderPlaceTag = 10

// entryOrderRuns returns the runs of two or more neighbours of order that
// tie, each as its start and end.
func entryOrderRuns(order []int, tie func(a, b int) bool) [][2]int {
	var runs [][2]int
	for lo := 0; lo < len(order); {
		hi := lo + 1
		for hi < len(order) && tie(order[lo], order[hi]) {
			hi++
		}
		if hi-lo > 1 {
			runs = append(runs, [2]int{lo, hi})
		}
		lo = hi
	}
	return runs
}

// entryOrderPlaces gives each pointer that an entry outside the runs holds
// as its key or value its entry's place in order, unless it has one, and
// reports whether it gave any.
func entryOrderPlaces(order []int, runs [][2]int, entry func(i int) (key, value any), places map[any]uint64) bool {
	gave := false
	give := func(p int, x any) {
		v := reflect.ValueOf(x).Elem()
		if v.Kind() == reflect.Interface && !v.IsNil() {
			v = v.Elem()
		}
		if v.Kind() != reflect.Pointer || v.IsNil() {
			return
		}
		if _, ok := places[v.Interface()]; !ok {
			places[v.Interface()] = uint64(p)
			gave = true
		}
	}
	r := 0
	for p, i := range order {
		for r < len(runs) && runs[r][1] <= p {
			r++
		}
		if r < len(runs) && runs[r][0] <= p {
			continue
		}
		k, v := entry(i)
		give(p, k)
		give(p, v)
	}
	return gave
}

// known is the tag and id of a pointer the encoder already knows: an
// external's index (1), the id of an object written before (2), the id of
// a syntax node (3).
func (e *encoder) known(x any) (byte, uint64, bool) {
	if i, ok := e.ext[x]; ok {
		return 1, i, true
	}
	if id, ok := e.ids[x]; ok {
		return 2, id, true
	}
	if id, ok := e.nodes.Has(x); ok {
		return 3, id, true
	}
	return 0, 0, false
}
