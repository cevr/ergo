//go:build !linux

package opcount

import (
	"errors"
	"os"
)

var errNoTree = errors.New("opcount: only Linux counts a process tree here")

// OpenTree refuses: only Linux counts here.
func OpenTree(events ...Event) (*Tree, error) { return nil, errNoTree }

// Read refuses: only Linux counts here.
func (t *Tree) Read() ([]uint64, error) { return nil, errNoTree }

func inheritFD(fd int, e Event) (*os.File, error) { return nil, errNoTree }
