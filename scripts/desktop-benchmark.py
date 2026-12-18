"""Measure GTK startup to the first mapped X11 window. Close other instances first."""
import os, pathlib, statistics, subprocess, sys, tempfile, time

with tempfile.TemporaryDirectory() as config:
    rows=[]
    for _ in range(3):
        start=time.monotonic()
        app=subprocess.Popen([sys.argv[1]],env=dict(os.environ,XDG_CONFIG_HOME=config,
                             GDK_BACKEND="x11",GSK_RENDERER="cairo"))
        try:
            while time.monotonic()-start<10:
                windows=subprocess.check_output(["xwininfo","-root","-tree"])
                if b'"Compress with scompress!"' in windows:
                    break
                time.sleep(.01)
            else:
                raise RuntimeError("No GTK window found")
            startup=1000*(time.monotonic()-start)
            time.sleep(.5)
            proc=pathlib.Path("/proc")/str(app.pid)
            def ticks():
                return sum(map(int,(proc/"stat").read_text().split()[13:15]))
            initial=ticks()
            time.sleep(2)
            cpu=(ticks()-initial)*50/os.sysconf("SC_CLK_TCK")
            rss=int((proc/"statm").read_text().split()[1])*os.sysconf("SC_PAGE_SIZE")//1024
            rows.append((startup,cpu,rss))
        finally:
            app.terminate()
            app.wait()
    print("median ms, idle CPU%, RSS KiB",*[round(statistics.median(v),2) for v in zip(*rows)])
