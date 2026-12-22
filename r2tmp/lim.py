# lim.py IMAGE NARGS CPU_S AS_BYTES WALL_S (0: no limit): runs a law image once, prints how it ended
import os, resource, signal, sys, time
img, n, cpu, space, wall = sys.argv[1], *map(int, sys.argv[2:6])
r, w = os.pipe()
pid = os.fork()
if pid == 0:
    os.dup2(w, 2)
    if space: resource.setrlimit(resource.RLIMIT_AS, (space, space))
    if cpu: resource.setrlimit(resource.RLIMIT_CPU, (cpu, cpu))
    os.execve(img, [img] + ["x"] * n, {"PATH": "/usr/bin:/bin"})
os.close(w)
peak, start, cut = 0, time.time(), False
while True:
    try:
        for line in open(f"/proc/{pid}/status"):
            if line.startswith("VmPeak"): peak = max(peak, int(line.split()[1]))
    except OSError: pass
    p, st, ru = os.wait4(pid, os.WNOHANG)
    if p: break
    if wall and time.time() - start > wall and not cut:
        cut = True
        os.kill(pid, signal.SIGKILL)
    time.sleep(0.005)
end = f"signal {os.WTERMSIG(st)}" if os.WIFSIGNALED(st) else f"exit {os.WEXITSTATUS(st)}"
err = os.read(r, 300).decode(errors="replace").strip()
print(f"LIM args={n} cpu={cpu} as={space}: {end}{' (my wall cut)' if cut else ''}, cpu {ru.ru_utime + ru.ru_stime:.2f} s, wall {time.time() - start:.2f} s, VmPeak {peak} kB, maxrss {ru.ru_maxrss} kB, stderr: {err}")
