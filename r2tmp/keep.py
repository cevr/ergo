# keep.py OUTDIR: until OUTDIR/stop exists, copies each law image the runner starts, and logs each process of it
import glob, os, shutil, sys, time
out = sys.argv[1]
seen = {}
while not os.path.exists(out + "/stop"):
    for d in glob.glob("/proc/[0-9]*"):
        pid = d[6:]
        try:
            exe = os.readlink(d + "/exe")
            if "/ergo-test-" not in exe or exe.endswith("(deleted)"): continue
            args = open(d + "/cmdline", "rb").read().split(b"\0")
        except OSError: continue
        if pid in seen: continue
        seen[pid] = 1
        name = os.path.basename(exe)
        dst = f"{out}/{name}"
        if not os.path.exists(dst):
            try: shutil.copy2(d + "/exe", dst)
            except OSError: continue
        print(f"{time.time():.2f} {name} args={len(args) - 2}", flush=True)
    time.sleep(0.01)
