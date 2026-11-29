//go:build linux && (amd64 || arm64)

package v1

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"path/filepath"
	"syscall"
)

// linuxDirPageBufSize is the getdents buffer of one page: small, since a
// page holds at most limit children and resumes at a kernel offset.
const linuxDirPageBufSize = 8 * 1024

// readDirPagePlatform opens path, seeks to the kernel directory offset
// from, and reads dirents until limit children are kept or the folder
// ends. Each dirent carries the offset of the entry after it (d_off), so
// Next is the d_off of the last child kept and a later call resumes there
// however many entries the buffer held past it.
func readDirPagePlatform(path string, from int64, limit int) (FSDirPage, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return FSDirPage{}, fsErr(path, &fs.PathError{Op: "open", Path: path, Err: err})
	}
	defer syscall.Close(fd)
	if from != 0 {
		if _, err := syscall.Seek(fd, from, 0); err != nil {
			return FSDirPage{}, fsErr(path, &fs.PathError{Op: "seek", Path: path, Err: err})
		}
	}
	buf := make([]byte, linuxDirPageBufSize)
	var st syscall.Stat_t
	page := FSDirPage{Children: make([]FSDirEntry, 0, min(limit, 256))}
	for {
		n, gerr := syscall.Getdents(fd, buf)
		if gerr != nil {
			if gerr == syscall.EINTR {
				continue
			}
			return FSDirPage{}, fsErr(path, &fs.PathError{Op: "readdirent", Path: path, Err: gerr})
		}
		if n == 0 {
			return page, nil
		}
		off := 0
		for off < n {
			if off+linuxDirentNameOffset >= n {
				return FSDirPage{}, fsErr(path, &fs.PathError{Op: "readdirent", Path: path, Err: syscall.EINVAL})
			}
			next := int64(binary.LittleEndian.Uint64(buf[off+8 : off+16]))
			reclen := int(binary.LittleEndian.Uint16(buf[off+16 : off+18]))
			if reclen <= linuxDirentNameOffset || off+reclen > n {
				return FSDirPage{}, fsErr(path, &fs.PathError{Op: "readdirent", Path: path, Err: syscall.EINVAL})
			}
			nameField := buf[off+linuxDirentNameOffset : off+reclen]
			nul := bytes.IndexByte(nameField, 0)
			if nul < 0 {
				return FSDirPage{}, fsErr(path, &fs.PathError{Op: "readdirent", Path: path, Err: syscall.EINVAL})
			}
			name := nameField[:nul]
			nameOff := off + linuxDirentNameOffset
			off += reclen
			if (len(name) == 1 && name[0] == '.') || (len(name) == 2 && name[0] == '.' && name[1] == '.') {
				continue
			}
			if len(page.Children) == limit {
				// One more child exists: the page ends at the last kept one.
				page.More = true
				return page, nil
			}
			errno := callLinuxFstatat(fd, buf, nameOff, &st)
			if errno == syscall.ENOENT {
				page.Next = next
				continue
			}
			if errno != 0 {
				child := filepath.Join(path, string(name))
				return FSDirPage{}, fsErr(child, &fs.PathError{Op: "lstat", Path: child, Err: errno})
			}
			var entry FSEntry
			fillFSEntryFromLinuxStat(&st, &entry)
			page.Children = append(page.Children, FSDirEntry{Name: string(name), Entry: entry})
			page.Next = next
		}
	}
}
