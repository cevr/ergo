package source

import "syscall"

// StatOf is the stat of the file at abs, a symbolic link followed.
func StatOf(abs string) (Stat, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(abs, &st); err != nil {
		return Stat{}, err
	}
	return Stat{Size: st.Size, Mtime: st.Mtim.Nano(), Ctime: st.Ctim.Nano(), Ino: st.Ino}, nil
}
