//go:build linux

package closure

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Capabilities (linux/capability.h) the helper holds in its user namespace,
// as ambient capabilities that survive its exec: CAP_SYS_ADMIN to mount,
// CAP_SYS_RESOURCE to set the namespace's limit of user namespaces, and
// CAP_SETPCAP to empty the bounding set before it runs the tests.
const (
	capSetpcap     = 8
	capSysAdmin    = 21
	capSysResource = 24
)

// prctl options (linux/prctl.h), capset (linux/capability.h) and
// mount_setattr (linux/mount.h, Linux 5.12; one number on every
// architecture).
const (
	prCapbsetDrop           = 24
	prSetNoNewPrivs         = 38
	prCapAmbient            = 47
	prCapAmbientClearAll    = 4
	linuxCapabilityVersion3 = 0x20080522
	sysMountSetattr         = 442
	atRecursive             = 0x8000
	mountAttrReadOnly       = 0x1
	statfsReadOnly          = 0x1 // ST_RDONLY
)

// maxUserNamespaces is the limit, per user namespace, of the user
// namespaces its processes may make. The helper sets it to 0 in its own
// namespace.
const maxUserNamespaces = "/proc/sys/user/max_user_namespaces"

func sandboxSupported() error { return nil }

// sandboxCommand returns the command of one run: this test binary as the
// run's reaper (reaperMain), in a process group of its own, which starts
// the helper, this test binary again, in a new user and mount namespace
// (helperCommand).
func sandboxCommand(binary string, args ...string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, append([]string{reaperArgument, binary}, args...)...)
	// A process group of its own, which runWithin stops as a whole.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, nil
}

// helperCommand returns the helper command: this test binary, started in
// a new user and mount namespace. The user namespace maps only the
// current user and group to themselves, so the tests run as the same user
// as without it. The kernel denies a process of the new user namespace
// access to the /proc entries (root, cwd, fd, mem) of every process
// outside it, the sweep included (ptrace access mode across user
// namespaces), so no process of the run reaches the writable mount
// namespace it came from.
func helperCommand(self string, args []string) *exec.Cmd {
	cmd := exec.Command(self, args...)
	uid, gid := os.Getuid(), os.Getgid()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: uid, HostID: uid, Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: gid, HostID: gid, Size: 1}},
		AmbientCaps: []uintptr{capSetpcap, capSysAdmin, capSysResource},
	}
	return cmd
}

// prSetChildSubreaper is PR_SET_CHILD_SUBREAPER (linux/prctl.h).
const prSetChildSubreaper = 36

// reaperMain is the reaper of one run. It marks itself a child subreaper,
// so every process of the run that loses its parent becomes its child,
// a process that left the run's process group or session (setsid)
// included; it starts the helper (helperCommand) with args and waits for
// it, or, on SIGTERM (runWithin's deadline), kills it and then waits.
// While the run goes on, it reaps each adopted process that ends
// (reapEnded). Then it collects the run (collectChildren): no process started under
// the run survives it. It exits with the helper's status, 128 plus the
// signal when a signal ended the helper. It never returns.
//
// The reaper waits for no process but its own: the helper by its
// exec.Cmd, then each adopted descendant, which nothing else waits for.
// It runs outside the sandbox, as the sweep's user, with no capability.
func reaperMain(args []string) {
	fail := func(err error) {
		fmt.Fprintf(os.Stderr, "%s%v\n", sandboxMarker, err)
		os.Exit(sandboxExit)
	}
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0, 0, 0, 0); e != 0 {
		fail(fmt.Errorf("make the run's reaper a child subreaper: %w", e))
	}
	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	terminate := make(chan os.Signal, 1)
	signal.Notify(terminate, syscall.SIGTERM)
	// Each adopted process that ends while the run goes on is reaped then
	// (reapEnded), as an init such as tini does: a test that waits for an
	// orphan of its own, or its process group, to go away sees it go.
	childEnded := make(chan os.Signal, 1)
	signal.Notify(childEnded, syscall.SIGCHLD)
	helper := helperCommand(self, args)
	helper.Stdin, helper.Stdout, helper.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := helper.Start(); err != nil {
		fail(fmt.Errorf("no user namespace: %w", err))
	}
	done := make(chan error, 1)
	go func() { done <- helper.Wait() }()
wait:
	for {
		select {
		case err = <-done:
			break wait
		case <-terminate:
			// The helper is this process's child, not yet waited for, so
			// its id is still its own.
			syscall.Kill(helper.Process.Pid, syscall.SIGKILL)
			err = <-done
			break wait
		case <-childEnded:
			if err := reapEnded(helper.Process.Pid); err != nil {
				fmt.Fprintf(os.Stderr, "closure reaper: %v\n", err)
			}
		}
	}
	if err := collectChildren(); err != nil {
		fmt.Fprintf(os.Stderr, "closure reaper: %v\n", err)
		os.Exit(sandboxExit)
	}
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			code = 128 + int(status.Signal())
		}
	} else if err != nil {
		code = 1
	}
	os.Exit(code)
}

// reapEnded reaps each child of this process that has ended, except the
// helper, whose exec.Cmd waits for it and keeps its status for the run's
// exit. A child it reaps is one that the run left (the subreaper adopted
// it): nothing else waits for it, and until it is reaped it stays a zombie,
// still a member of its process group. Each wait names one child by its
// id, which, not yet waited for, is still that child's; a child that has
// not ended is left (WNOHANG).
func reapEnded(helper int) error {
	children, err := ownChildren()
	if err != nil {
		return err
	}
	for _, pid := range children {
		if pid == helper {
			continue
		}
		var status syscall.WaitStatus
		for {
			_, err := syscall.Wait4(pid, &status, syscall.WNOHANG, nil)
			if !errors.Is(err, syscall.EINTR) {
				break
			}
		}
	}
	return nil
}

// collectChildren kills every child of this process and waits for each,
// until it has no child left. A child that a killed child leaves becomes
// this process's child (the subreaper), so the loop ends only when every
// descendant has ended. Each process it signals is its own child that it
// has not waited for, so the id names that process.
func collectChildren() error {
	for {
		children, err := ownChildren()
		if err != nil {
			return err
		}
		for _, pid := range children {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
		switch {
		case errors.Is(err, syscall.ECHILD):
			return nil
		case errors.Is(err, syscall.EINTR):
		case err != nil:
			return fmt.Errorf("wait for the run's processes: %w", err)
		case pid == 0:
			// A child that has not ended yet, or one adopted after the
			// listing: list and kill again.
			time.Sleep(5 * time.Millisecond)
		}
	}
}

// ownChildren lists the processes whose parent is this process
// (/proc/<pid>/stat), zombies included.
func ownChildren() ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	self := os.Getpid()
	var children []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue // ended meanwhile
		}
		// The fields after the command name's closing parenthesis: state,
		// then the parent's id.
		end := strings.LastIndexByte(string(stat), ')')
		if end < 0 {
			continue
		}
		fields := strings.Fields(string(stat[end+1:]))
		if len(fields) > 1 && fields[1] == strconv.Itoa(self) {
			children = append(children, pid)
		}
	}
	return children, nil
}

// sysPidfdOpen is pidfd_open(2), the same number on amd64 and arm64.
const sysPidfdOpen = 434

// reaperBound is how long runWithin waits, after the deadline, for the
// run's reaper to collect the run before it stops the group whole.
const reaperBound = 30 * time.Second

// runWithin starts cmd, the run's reaper, which leads a process group of
// its own (sandboxCommand), and waits for it while it makes progress
// (watch): until it has made none for quiet, or until end. Then it asks
// the reaper to end the run (SIGTERM) and waits for it at most
// reaperBound. The reaper collects every process of the run, those that
// left the group included. Then runWithin stops every process left in the
// group, and reaps the leader. It reports how the run ended and, if the
// watch ended it, the processes the run had then (runTree). The leader is
// not reaped before the group is stopped: until then its process id, which
// is the group's, cannot name another process.
func runWithin(cmd *exec.Cmd, quiet time.Duration, end time.Time, progress func() int64) (outcome watchOutcome, left []string, err error) {
	if err := cmd.Start(); err != nil {
		return watchExited, nil, err
	}
	pid := cmd.Process.Pid
	stop := func() {
		if pid > 1 {
			syscall.Kill(-pid, syscall.SIGKILL)
		}
	}
	pidfd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	if errno != 0 {
		stop()
		cmd.Wait()
		return watchExited, nil, fmt.Errorf("pidfd_open on the run: %w", errno)
	}
	// Progress is the caller's (the run's output) or the CPU the run uses
	// (treeCPU): a change of either one is progress. The CPU sits in the
	// high bits, so a growth of one never cancels a change of the other.
	w := watch{
		quiet: quiet, end: end, now: time.Now,
		progress: func() int64 { return progress() + treeCPU(pid)<<40 },
		wait:     func(d time.Duration) (bool, error) { return readableWithin(int(pidfd), d) },
	}
	outcome, pollErr := w.run()
	if pollErr == nil && outcome != watchExited {
		left = runTree(pid)
		syscall.Kill(pid, syscall.SIGTERM)
		readableWithin(int(pidfd), reaperBound)
	}
	syscall.Close(int(pidfd))
	stop()
	waitErr := cmd.Wait()
	if pollErr != nil {
		return watchExited, nil, pollErr
	}
	return outcome, left, waitErr
}

// runTree describes the run's reaper, pid, and each of its descendants,
// one line each, parents first: "<name> (pid <n>, <state>): <command
// line>". The reaper is a child subreaper (reaperMain), so every process
// of the run that lost its parent is among its descendants. It reads /proc
// once; a process that ends meanwhile is left out.
func runTree(pid int) []string {
	procs, children := processTable()
	var lines []string
	queue := []int{pid}
	for len(queue) > 0 && len(lines) < 64 {
		id := queue[0]
		queue = queue[1:]
		p, ok := procs[id]
		if !ok {
			continue
		}
		cmdline, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", id))
		command := strings.TrimSpace(strings.ReplaceAll(string(cmdline), "\x00", " "))
		if len(command) > 160 {
			command = command[:160] + "..."
		}
		lines = append(lines, fmt.Sprintf("%s (pid %d, %s): %s", p.name, id, p.state, command))
		ids := children[id]
		slices.Sort(ids)
		queue = append(queue, ids...)
	}
	if len(lines) == 0 {
		lines = []string{"none listed (the run's reaper had ended)"}
	}
	return lines
}

// procStat is a line of /proc/<pid>/stat: its parent, name, state, and the
// CPU it and its reaped children have used, in clock ticks.
type procStat struct {
	ppid        int
	name, state string
	ticks       int64
}

// processTable reads every process's stat once, by id, and the children
// of each id. A process that ends meanwhile is left out.
func processTable() (map[int]procStat, map[int][]int) {
	procs := map[int]procStat{}
	children := map[int][]int{}
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		id, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		open, end := strings.IndexByte(string(stat), '('), strings.LastIndexByte(string(stat), ')')
		if open < 0 || end < open {
			continue
		}
		fields := strings.Fields(string(stat[end+1:]))
		if len(fields) < 2 {
			continue
		}
		ppid, _ := strconv.Atoi(fields[1])
		p := procStat{ppid: ppid, name: string(stat[open+1 : end]), state: fields[0]}
		// utime, stime, cutime and cstime: fields 14 to 17 of stat, the
		// first after the name being field 3.
		for i := 11; i <= 14 && i < len(fields); i++ {
			n, _ := strconv.ParseInt(fields[i], 10, 64)
			p.ticks += n
		}
		procs[id] = p
		children[ppid] = append(children[ppid], id)
	}
	return procs, children
}

// treeCPU is the CPU, in clock ticks, that the run's reaper, pid, and its
// descendants have used, their reaped children's included. The reaper is a
// child subreaper, so every process of the run is among them; a process
// that ends moves its time to the one that reaps it. It grows while any
// process of the run computes, also one that writes nothing: the sweep
// keeps such a run (watch), where output alone would call it quiet.
func treeCPU(pid int) int64 {
	procs, children := processTable()
	var ticks int64
	queue := []int{pid}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if p, ok := procs[id]; ok {
			ticks += p.ticks
			queue = append(queue, children[id]...)
		}
	}
	return ticks
}

// openProcess returns a pidfd of process pid, or ok false when no process
// has that id: none has it, or its task was reaped (ESRCH), or a thread
// that leads no process has it (a listed process ended and a thread took
// its id, batch-10 gate): pidfd_prepare in kernel/fork.c gives EINVAL for
// that before Linux 6.16 and ENOENT from 6.16 on. With flags 0 and pid > 0
// no other kernel code on the path of pidfd_open gives either errno (an
// LSM's file_open hook can give any). The pidfd
// names that one process even after its id is reused.
func openProcess(pid int) (fd int, ok bool, err error) {
	if pid <= 0 {
		return -1, false, fmt.Errorf("pidfd_open %d: no process id", pid)
	}
	pidfd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	switch {
	case errno == syscall.ESRCH, errno == syscall.EINVAL, errno == syscall.ENOENT:
		return -1, false, nil
	case errno != 0:
		return -1, false, fmt.Errorf("pidfd_open %d: %w", pid, errno)
	}
	return int(pidfd), true, nil
}

// readableWithin reports whether fd (a pidfd: readable once the process
// exits) becomes readable within d.
func readableWithin(fd int, d time.Duration) (bool, error) {
	const pollIn = 0x1
	end := time.Now().Add(d)
	for {
		left := time.Until(end)
		if left < 0 {
			left = 0
		}
		pfd := struct {
			fd              int32
			events, revents int16
		}{fd: int32(fd), events: pollIn}
		ts := syscall.NsecToTimespec(left.Nanoseconds())
		n, _, errno := syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&pfd)), 1, uintptr(unsafe.Pointer(&ts)), 0, 0, 0)
		switch {
		case errno == syscall.EINTR:
			continue
		case errno != 0:
			return false, fmt.Errorf("poll the run: %w", errno)
		case n > 0:
			return true, nil
		case left == 0:
			return false, nil
		}
	}
}

// makeSandbox builds the sandbox in this process's new namespaces:
//
//   - no process of the user namespace can make another user namespace
//     (S3, with dropPrivileges);
//   - each scratch directory is bound onto itself (one mount each, no
//     submount), and a fresh tmpfs covers /dev/shm;
//   - every mount of the namespace is made read-only, recursively from
//     the root of the file system, in one call (S1);
//   - the scratch mounts and /dev/shm are made writable again (S2), and
//     each declared cgroup2 mount.
//
// The namespace's mounts are made private first, so nothing propagates out
// of it.
func makeSandbox(sb sandbox) error {
	if err := checkScratch(sb); err != nil {
		return err
	}
	if err := os.WriteFile(maxUserNamespaces, []byte("0\n"), 0); err != nil {
		return fmt.Errorf("forbid new user namespaces: %w", err)
	}
	if err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("make the namespace's mounts private: %w", err)
	}
	for _, dir := range sb.Scratch {
		if err := syscall.Mount(dir, dir, "", syscall.MS_BIND, ""); err != nil {
			return fmt.Errorf("bind the scratch directory %s: %w", dir, err)
		}
	}
	// POSIX shared memory gets a fresh, empty tmpfs of its own: a scratch
	// directory, not the host's /dev/shm.
	if err := syscall.Mount("tmpfs", sharedMemory, "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV, "mode=1777"); err != nil {
		return fmt.Errorf("mount a fresh %s: %w", sharedMemory, err)
	}
	if err := mountSetattr("/", atRecursive, mountAttr{set: mountAttrReadOnly}); err != nil {
		return fmt.Errorf("make every mount read-only: %w", err)
	}
	for _, dir := range append(slices.Clone(sb.Scratch), sharedMemory) {
		if err := mountSetattr(dir, 0, mountAttr{clr: mountAttrReadOnly}); err != nil {
			return fmt.Errorf("make the scratch directory %s writable: %w", dir, err)
		}
	}
	for _, point := range sb.Kernel {
		var st syscall.Statfs_t
		if err := syscall.Statfs(point, &st); err != nil {
			return err
		}
		if st.Type != cgroup2SuperMagic {
			return fmt.Errorf("the declared kernel write %s is not a cgroup2 file system", point)
		}
		if err := mountSetattr(point, 0, mountAttr{clr: mountAttrReadOnly}); err != nil {
			return fmt.Errorf("make the declared cgroup2 mount %s writable: %w", point, err)
		}
	}
	return nil
}

// cgroup2SuperMagic is CGROUP2_SUPER_MAGIC (linux/magic.h).
const cgroup2SuperMagic = 0x63677270

// checkScratch is S2's rule for the scratch directories, before any is
// mounted: each is a physical, absolute directory, empty (fresh) unless
// the sandbox names it shared, outside the checkout and not an ancestor of
// it, and none lies in another.
func checkScratch(sb sandbox) error {
	if !filepath.IsAbs(sb.Root) || filepath.Clean(sb.Root) != sb.Root {
		return fmt.Errorf("the checkout %q is not a clean absolute path", sb.Root)
	}
	if physical, err := filepath.EvalSymlinks(sb.Root); err != nil {
		return err
	} else if physical != sb.Root {
		return fmt.Errorf("the checkout %s is at %s: name it by its physical path", sb.Root, physical)
	}
	if len(sb.Scratch) == 0 {
		return errors.New("no scratch directory: the tests need a writable TMPDIR")
	}
	for i, dir := range sb.Scratch {
		if physical, err := filepath.EvalSymlinks(dir); err != nil {
			return fmt.Errorf("the scratch directory: %w", err)
		} else if physical != dir || !filepath.IsAbs(dir) {
			return fmt.Errorf("the scratch directory %s is at %s: name it by its physical path", dir, physical)
		}
		if below(dir, sb.Root) {
			return fmt.Errorf("the scratch directory %s lies in the checkout %s", dir, sb.Root)
		}
		if below(sb.Root, dir) {
			return fmt.Errorf("the scratch directory %s is an ancestor of the checkout %s", dir, sb.Root)
		}
		for _, other := range sb.Scratch[:i] {
			if below(dir, other) || below(other, dir) {
				return fmt.Errorf("the scratch directories %s and %s overlap", other, dir)
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("the scratch directory: %w", err)
		}
		if len(entries) != 0 && !slices.Contains(sb.Shared, dir) {
			return fmt.Errorf("the scratch directory %s is not empty (%s): the sweep makes it fresh for each run", dir, entries[0].Name())
		}
	}
	return nil
}

// mountAttr is struct mount_attr (linux/mount.h).
type mountAttr struct {
	set, clr, propagation, usernsFD uint64
}

func mountSetattr(path string, flags int, attr mountAttr) error {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	cwd := -100 // AT_FDCWD
	_, _, e := syscall.Syscall6(sysMountSetattr, uintptr(cwd), uintptr(unsafe.Pointer(p)), uintptr(flags), uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	runtime.KeepAlive(p)
	if e != 0 {
		return &os.PathError{Op: "mount_setattr", Path: path, Err: e}
	}
	return nil
}

// checkSandbox verifies the sandbox as this process sees it (S1, S2): the
// mounts of the namespace (checkMounts), the checkout's read-only view and
// each scratch directory's writable one, and that no file of the checkout
// has a name outside it (checkHardLinks).
func checkSandbox(sb sandbox) error {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	mounts, err := parseMountinfo(string(data))
	if err != nil {
		return err
	}
	if err := checkMounts(mounts, sb); err != nil {
		return err
	}
	if err := readOnly(sb.Root); err != nil {
		return err
	}
	if entries, err := os.ReadDir(sharedMemory); err != nil {
		return err
	} else if len(entries) > 0 {
		return fmt.Errorf("%s is not the sandbox's fresh tmpfs: it holds %s", sharedMemory, entries[0].Name())
	}
	for _, dir := range sb.Scratch {
		if err := readOnly(dir); err == nil {
			return fmt.Errorf("the scratch directory %s is read-only", dir)
		}
	}
	return checkHardLinks(sb.Root)
}

// readOnly reports whether the file system that holds path is mounted
// read-only, as this process sees it.
func readOnly(path string) error {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return err
	}
	if st.Flags&statfsReadOnly == 0 {
		return fmt.Errorf("%s is writable", path)
	}
	return nil
}

// checkHardLinks fails when a file of the checkout has a name outside it:
// a hard link the sweep cannot see, through which a test could read the
// file by another name. It counts each file's names in the checkout and
// compares them with the file's link count.
func checkHardLinks(root string) error {
	type key struct{ dev, ino uint64 }
	names := map[key]int{}
	links := map[key]uint64{}
	first := map[key]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Nlink < 2 {
			return nil
		}
		k := key{uint64(st.Dev), st.Ino}
		names[k]++
		links[k] = uint64(st.Nlink)
		if _, ok := first[k]; !ok {
			first[k] = p
		}
		return nil
	})
	if err != nil {
		return err
	}
	for k, n := range names {
		if uint64(n) < links[k] {
			return fmt.Errorf("%s has %d names, %d of them in the checkout: a hard link outside the checkout is another name of a checkout file, which the sweep cannot classify", first[k], links[k], n)
		}
	}
	return nil
}

// reachedBy returns the location of the object a path names, as the
// kernel resolved it when it opened the path (the name of the open
// descriptor in /proc/self/fd), and the object's device and inode. A
// lookup only (stat) opens with O_PATH, which resolves as stat does.
func reachedBy(path string, lookupOnly bool) (string, [2]uint64, error) {
	flags := syscall.O_RDONLY | syscall.O_CLOEXEC
	if lookupOnly {
		flags = oPath | syscall.O_CLOEXEC
	}
	fd, err := syscall.Open(path, flags, 0)
	if err != nil {
		return "", [2]uint64{}, &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return "", [2]uint64{}, err
	}
	reached, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
	return reached, [2]uint64{uint64(st.Dev), st.Ino}, err
}

// oPath is O_PATH (asm-generic/fcntl.h), which package syscall lacks on
// some architectures.
const oPath = 0x200000

// identity returns the device and inode of the object at path, without
// following a final link.
func identity(path string) ([2]uint64, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return [2]uint64{}, err
	}
	return [2]uint64{uint64(st.Dev), st.Ino}, nil
}

// dropPrivileges empties every capability set of this thread (bounding,
// ambient, inheritable, permitted, effective) and sets no_new_privs, and
// locks the goroutine to the thread. An exec from this thread then runs
// the tests with no capability and no way to gain one (S3): they cannot
// remount, unmount or mount, and the namespace's limit stops them from
// making a user namespace that would give them capabilities again.
func dropPrivileges() error {
	runtime.LockOSThread()
	data, err := os.ReadFile("/proc/sys/kernel/cap_last_cap")
	if err != nil {
		return err
	}
	last, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return err
	}
	for c := 0; c <= last; c++ {
		if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, prCapbsetDrop, uintptr(c), 0, 0, 0, 0); e != 0 {
			return fmt.Errorf("drop capability %d from the bounding set: %w", c, e)
		}
	}
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, prCapAmbient, prCapAmbientClearAll, 0, 0, 0, 0); e != 0 {
		return fmt.Errorf("clear the ambient capabilities: %w", e)
	}
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0, 0, 0, 0); e != 0 {
		return fmt.Errorf("set no_new_privs: %w", e)
	}
	header := struct {
		version uint32
		pid     int32
	}{version: linuxCapabilityVersion3}
	var sets [2]struct{ effective, permitted, inheritable uint32 }
	if _, _, e := syscall.RawSyscall(syscall.SYS_CAPSET, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&sets[0])), 0); e != 0 {
		return fmt.Errorf("clear the capability sets: %w", e)
	}
	return nil
}

// bindMount mounts source at target, as a bind mount.
func bindMount(source, target string) error {
	return syscall.Mount(source, target, "", syscall.MS_BIND, "")
}

// checkPrivileges reports, from inside the sandbox, each way the process
// could undo it that is open (S3): a capability in any set, no_new_privs
// unset, a remount or unmount the kernel allows, a new user namespace.
// self runs as the child of the user-namespace attempt. It refuses to try
// in the initial user namespace, where a privileged caller's attempts
// would change the host's mounts.
func checkPrivileges(sb sandbox, self string) error {
	uidMap, err := os.ReadFile("/proc/self/uid_map")
	if err != nil {
		return err
	}
	if fields := strings.Fields(string(uidMap)); len(fields) == 3 && fields[0] == "0" && fields[1] == "0" && fields[2] == "4294967295" {
		return errors.New("checkPrivileges runs only in the sandbox's user namespace")
	}
	if len(sb.Scratch) == 0 {
		return errors.New("no scratch directory")
	}
	var open []string
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return err
	}
	for line := range strings.SplitSeq(string(status), "\n") {
		name, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch name {
		case "CapInh", "CapPrm", "CapEff", "CapBnd", "CapAmb":
			if strings.Trim(value, "0") != "" {
				open = append(open, name+" "+value)
			}
		case "NoNewPrivs":
			if value != "1" {
				open = append(open, "NoNewPrivs "+value)
			}
		}
	}
	if err := syscall.Mount("", "/", "", syscall.MS_BIND|syscall.MS_REMOUNT, ""); err == nil {
		open = append(open, "a remount of / writable succeeded")
	}
	if err := mountSetattr("/", atRecursive, mountAttr{clr: mountAttrReadOnly}); err == nil {
		open = append(open, "mount_setattr cleared read-only on every mount")
	}
	if err := syscall.Unmount(sb.Scratch[0], syscall.MNT_DETACH); err == nil {
		open = append(open, "an unmount of "+sb.Scratch[0]+" succeeded")
	}
	child := exec.Command(self)
	child.Env = []string{childVariable + `={"Op":"noop"}`}
	child.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER}
	if err := child.Run(); err == nil {
		open = append(open, "a child in a new user namespace ran")
	}
	if len(open) > 0 {
		return fmt.Errorf("the tests could undo the sandbox: %s", strings.Join(open, "; "))
	}
	return nil
}
