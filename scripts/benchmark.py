"""Run from the repository root with a CLI path and the metric test executable."""
import pathlib, tempfile, time, statistics, subprocess, sys, struct, zlib, random, shutil, os

cli, metric = map(os.path.abspath, sys.argv[1:3])
fixtures=pathlib.Path(sys.argv[3]).resolve() if len(sys.argv)>3 else None
def chunk(name, payload):
    return struct.pack(">I",len(payload))+name+payload+struct.pack(">I",zlib.crc32(name+payload))

def run(label, args, count=5):
    samples=[]
    for i in range(count):
        start=time.perf_counter()
        subprocess.run(["/usr/bin/time","-o","stats","-f","%M %P",cli,*args],
                       check=True,stdout=subprocess.DEVNULL)
        elapsed=1000*(time.perf_counter()-start)
        rss,cpu=pathlib.Path("stats").read_text().strip().split()
        samples.append((elapsed,int(rss),int(cpu.rstrip("%"))))
    print(label,*(round(statistics.median(v),2) for v in zip(*samples)),flush=True)

with tempfile.TemporaryDirectory() as d:
    shutil.copy("docs/images/scompress-main.png",d+"/ui.png")
    shutil.copy("docs/images/complete-modal.png",d+"/small.png")
    os.chdir(d)
    rng=random.Random(42)
    data=b''.join(b'\0'+bytes((x//5+y//4+rng.randrange(18))%256 for x in range(1280)) for y in range(720))
    pathlib.Path("grain.png").write_bytes(b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack(">IIBBBBB",1280,720,8,0,0,0,0))+chunk(b'IDAT',zlib.compress(data))+chunk(b'IEND',b''))
    print("case ms KiB CPU%")
    run("version",["--version"],15)
    for name,fmt,kb in [("ui","png",30),("ui","webp",500),("small","gif",500),("grain","jpeg",500),("ui","jpeg",30)]:
        src=name+".png"
        args=[src,"--format",fmt,"--"+str(kb)]
        run(name+"-"+fmt,args+["--dry-run"])
        subprocess.run([cli,*args],stdout=subprocess.DEVNULL,check=True)
        out=next(pathlib.Path().glob(name+"_compressed.*"))
        subprocess.run([metric,"-test.run=TestMetric"],check=True,env=dict(os.environ,SC_INPUT=src,SC_OUTPUT=str(out)))
        out.unlink()
    if fixtures:
        for file,fmt in [("still.jpg","webp"),("still.webp","png"),("still.gif","jpeg")]:
            src=fixtures/file
            args=[str(src),"--500","--format",fmt,"--output",d]
            run(file+"-"+fmt,args+["--dry-run"])
            subprocess.run([cli,*args],stdout=subprocess.DEVNULL,check=True)
            out=next(pathlib.Path().glob("still_compressed.*"))
            subprocess.run([metric,"-test.run=TestMetric"],check=True,env=dict(os.environ,SC_INPUT=str(src),SC_OUTPUT=str(out)))
            out.unlink()
    batch=[]
    for i in range(12):
        batch.append(str(i)+".png")
        shutil.copy("ui.png",batch[-1])
    run("batch",[*batch,"--format","webp","--500","--dry-run"],3)
