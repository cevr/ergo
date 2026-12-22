# link.py OUTDIR ROOT...: until OUTDIR/stop exists, hard-links (else copies) each file under ROOT/**/ergo-test-*
import glob, os, shutil, sys, time
out, roots, seen = sys.argv[1], sys.argv[2:], set()
while not os.path.exists(out + "/stop"):
    for r in roots:
        for d in glob.glob(r + "/ergo-test-*"):
            for f in glob.glob(d + "/*") + glob.glob(d + "/*/*"):
                try: ino = os.stat(f).st_ino
                except OSError: continue
                if ino in seen or os.path.isdir(f): continue
                dst = f"{out}/{len(seen)}-{os.path.basename(f)}"
                try: os.link(f, dst)
                except OSError:
                    time.sleep(0.05)
                    try: shutil.copy2(f, dst)
                    except OSError: continue
                seen.add(ino)
                print(f"{time.time():.2f} {f} -> {dst}", flush=True)
    time.sleep(0.002)
