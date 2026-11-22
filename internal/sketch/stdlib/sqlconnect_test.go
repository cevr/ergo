package stdlib_test

import (
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestConnectNeedsNoAmbient is std sql's ConnectNeedsNoAmbient: a function
// that opens a database from a connector it is given checks with no
// Ambient in its row. The authority is in the value: whoever made the
// connector chose the database (SQL-CONNECT-VALUE). Mutant:
// sql-connect-needs-ambient (the host's connect lists Ambient again, as
// the old Open by driver name did).
func TestConnectNeedsNoAmbient(t *testing.T) {
	src := `import sql
import go database/sql/driver

// Open is the pool of the connector c.
func Open(c driver.Connector) sql.Host fails sql.Unique | sql.Serialization | sql.Deadlock | sql.Timeout | sql.Closed | sql.Other {
	try sql.Connect(c, sql.Standard{})
}
`
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	f.Name = "open.ergo"
	if _, ds := check.Check("opener", []*syntax.File{f}, nil); len(ds) > 0 {
		t.Fatalf("a function that connects a given connector, with no Ambient: %v\n%s", ds, src)
	}
}
