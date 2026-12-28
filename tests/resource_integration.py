#!/usr/bin/env python3
"""Same-machine baseline/candidate native helper resource measurements.
No system GC settings, no GUI, no whole-Winc or child-process memory claims.
"""
import ctypes
import json
import os
import queue
import statistics
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path
MIB=1024*1024

class ProcessMetrics:
    def __init__(self,pid):
        self.pid=pid;self.handle=None
        if os.name=="nt":
            from ctypes import wintypes
            class Counters(ctypes.Structure):
                _fields_=[("cb",wintypes.DWORD),("PageFaultCount",wintypes.DWORD)]+[(n,ctypes.c_size_t) for n in ("PeakWorkingSetSize","WorkingSetSize","QuotaPeakPagedPoolUsage","QuotaPagedPoolUsage","QuotaPeakNonPagedPoolUsage","QuotaNonPagedPoolUsage","PagefileUsage","PeakPagefileUsage","PrivateUsage")]
            self.Counters=Counters
            self.kernel=ctypes.WinDLL("kernel32",use_last_error=True)
            self.psapi=ctypes.WinDLL("psapi",use_last_error=True)
            self.kernel.OpenProcess.argtypes=(wintypes.DWORD,wintypes.BOOL,wintypes.DWORD)
            self.kernel.OpenProcess.restype=wintypes.HANDLE
            self.kernel.CloseHandle.argtypes=(wintypes.HANDLE,)
            self.psapi.GetProcessMemoryInfo.argtypes=(wintypes.HANDLE,ctypes.POINTER(Counters),wintypes.DWORD)
            self.psapi.GetProcessMemoryInfo.restype=wintypes.BOOL
            self.handle=self.kernel.OpenProcess(0x1000|0x0010,False,pid)
            if not self.handle:raise ctypes.WinError(ctypes.get_last_error())
    def sample(self):
        if self.handle:
            c=self.Counters();c.cb=ctypes.sizeof(c)
            if not self.psapi.GetProcessMemoryInfo(self.handle,ctypes.byref(c),c.cb):raise ctypes.WinError(ctypes.get_last_error())
            return {"rss_mib":round(c.WorkingSetSize/MIB,2),"peak_mib":round(c.PeakWorkingSetSize/MIB,2),"private_mib":round(c.PrivateUsage/MIB,2)}
        raw=Path(f"/proc/{self.pid}/status").read_text().splitlines()
        info={x.split(":")[0]:int(x.split()[1]) for x in raw if x.startswith(("VmRSS:","VmHWM:"))}
        return {"rss_mib":round(info["VmRSS"]/1024,2),"peak_mib":round(info["VmHWM"]/1024,2)}
    def close(self):
        if self.handle:self.kernel.CloseHandle(self.handle);self.handle=None

class Harness:
    def __init__(self,binary,root):
        self.p=subprocess.Popen([str(binary),"--mode=rpc"],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
        self.q=queue.Queue()
        self.thread=threading.Thread(target=self.reader,daemon=True);self.thread.start()
        self.mem=ProcessMetrics(self.p.pid)
        self.root=root
        self.send("winc/initialize",{"protocol":1,"version":"0.4.0","workspace":{"path":str(root)},"settings":{}})
    def reader(self):
        try:
            while True:
                length=None
                while True:
                    line=self.p.stdout.readline()
                    if not line:self.q.put(None);return
                    if line==b"\r\n":break
                    k,v=line.decode().strip().split(":",1)
                    if k.lower()=="content-length":length=int(v)
                self.q.put(json.loads(self.p.stdout.read(length)))
        except Exception as e:self.q.put(e)
    def send(self,method,params):
        raw=json.dumps({"jsonrpc":"2.0","method":method,"params":params},ensure_ascii=False,separators=(",",":")).encode()
        t=time.perf_counter()
        self.p.stdin.write(f"Content-Length: {len(raw)}\r\n\r\n".encode()+raw);self.p.stdin.flush()
        return t
    def wait(self,id,revision,start):
        deadline=time.monotonic()+90
        while True:
            msg=self.q.get(timeout=max(.1,deadline-time.monotonic()))
            if msg is None:raise RuntimeError("helper quit: "+self.p.stderr.read().decode(errors="replace"))
            if isinstance(msg,Exception):raise msg
            p=msg.get("params",{})
            if msg.get("method")=="winc/setDecorations" and p.get("document")==id and p.get("revision")==revision:
                return len(p["items"]),(time.perf_counter()-start)*1000
    def opened(self,id,rev,name,text):
        start=self.send("winc/documentOpened",{"document":id,"revision":rev,"path":str(self.root/name),"text":text})
        return self.wait(id,rev,start)
    def changed(self,id,rev,text=None,change=None):
        params={"document":id,"revision":rev}
        if text is not None:params["text"]=text
        else:params.update(baseRevision=rev-1,changes=[change])
        return self.send("winc/documentChanged",params)
    def close(self):
        self.mem.close()
        self.p.stdin.close()
        assert self.p.wait(timeout=10)==0,self.p.stderr.read().decode(errors="replace")

def padded(size):
    head="module stress;\n";line="wire [31:0] generated_signal; // repeated synthetic payload\n"
    content=head+line*((size-len(head))//len(line))
    return content+" "*(size-len(content))
def scala_comment(size):
    head="package stress\nobject Main extends App {}\n";line="// comment padding for a synthetic large Scala file\n"
    content=head+line*((size-len(head))//len(line));return content+" "*(size-len(content))
def scala_dense(size):
    head="package stress\nobject Main extends App {}\nobject Payload {\n"
    tail="}\n";parts=[head];n=len(head)+len(tail);i=0
    while n+30<size:
        row=f"  val signal{i:06d} = 0\n";parts.append(row);n+=len(row);i+=1
    parts.append("//"+(" "*(size-n-3))+"\n");parts.append(tail)
    return "".join(parts)
def lat(vals):
    ordered=sorted(vals)
    return {"median_ms":round(statistics.median(vals),2),"p95_ms":round(ordered[min(len(ordered)-1,int(.95*len(ordered)))],2),"max_ms":round(max(vals),2)}

def non_scala(binary,root,candidate):
    h=Harness(binary,root);tiny="object Main extends App {}\n"
    large=padded(4*MIB);small=padded(MIB);times=[];edits=[]
    try:
        before=h.mem.sample()
        for i in range(1,5):
            n,t=h.opened(i,1,f"dense{i}.v",large);assert n==0;times.append(t)
        for i in (5,6):
            n,t=h.opened(i,1,f"dense{i}.sv",small);assert n==0;times.append(t)
        first,nlat=h.opened(100,1,"Entry.scala",tiny)
        if candidate:assert first==2,first
        loaded=h.mem.sample()
        # Irrelevant documentChanged may intentionally have no decoration
        # response; a small Scala open is an ordered transport barrier.
        for rev in range(2,8):
            start=h.changed(1,rev,text=large if rev%2==0 else small)
            h.opened(100,rev,"Entry.scala",tiny)
            edits.append((time.perf_counter()-start)*1000)
        after=h.mem.sample()
        for i in range(1,7):h.send("winc/documentClosed",{"document":i})
        n,t=h.opened(100,8,"Entry.scala",tiny);assert n==2,n
        time.sleep(.25)
        closed=h.mem.sample()
        return {"initial":before,"loaded":loaded,"after_edits":after,"after_close":closed,"first_scala_markers":first,"open_latency":lat(times),"change_barrier_latency":lat(edits)}
    finally:h.close()

def scala(binary,root,candidate):
    h=Harness(binary,root)
    one=scala_dense(MIB);comment=scala_comment(4*MIB);dense=scala_dense(4*MIB);tiny="object New extends App {}\n"
    assert len(one)==MIB and len(comment)==4*MIB and len(dense)==4*MIB
    times=[];edits=[];unchanged=[];comment_times=[]
    try:
        before=h.mem.sample()
        for i in range(1,5):
            n,t=h.opened(i,1,f"One{i}.scala",one);assert n==2,(i,n);times.append(t)
        loaded=h.mem.sample()
        rev=1
        for k in range(8):
            rev+=1
            name="Edit" if k%2==0 else "Main"
            start=h.changed(1,rev,change={"start":{"line":2,"column":8},"end":{"line":2,"column":12},"text":name})
            n,t=h.wait(1,rev,start);assert n==2,n;edits.append(t)
        for k in range(4):
            rev+=1
            start=h.changed(1,rev,text=one);n,t=h.wait(1,rev,start);assert n==2;unchanged.append(t)
        for i in (5,6):
            n,t=h.opened(i,1,f"Comment{i}.scala",comment);assert n==2,(i,n);comment_times.append(t)
        for rev in range(2,5):
            start=h.changed(5,rev,change={"start":{"line":2,"column":8},"end":{"line":2,"column":12},"text":"Edit" if rev%2==0 else "Main"})
            n,t=h.wait(5,rev,start);assert n==2;comment_times.append(t)
        n,t=h.opened(7,1,"Dense.scala",dense)
        if candidate:assert n==0,("over-budget partial markers",n)
        else:assert n==2,n
        dense_rev=h.mem.sample()
        start=h.changed(7,2,text=dense);n2,t2=h.wait(7,2,start)
        if candidate:assert n2==0,n2
        after=h.mem.sample()
        # All snapshots close; reopening a previously exhausted document
        # with a small full snapshot must recover normal markers.
        for i in range(1,8):h.send("winc/documentClosed",{"document":i})
        n,_=h.opened(7,3,"Dense.scala",tiny);assert n==2
        time.sleep(.25);closed=h.mem.sample()
        return {"initial":before,"loaded_1mib":loaded,"dense_loaded":dense_rev,"after_edits":after,"after_close":closed,"dense_markers":n2,"1mib_open_latency":lat(times),"incremental_latency":lat(edits),"unchanged_full_latency":lat(unchanged),"4mib_comment_latency":lat(comment_times),"4mib_dense_latency":lat([t,t2])}
    finally:h.close()

def budget_guard(binary,root):
    # Same scanner used by terminal list/run: no partial result before a
    # resource limit, even when the first object was otherwise runnable.
    p=root/"Dense.scala";p.write_bytes(scala_dense(4*MIB).encode("utf-8"))
    assert p.stat().st_size==4*MIB
    r=subprocess.run([str(binary),"--mode=list","--root",str(root),"--file",str(p)],capture_output=True,text=True,encoding="utf-8",timeout=20)
    assert r.returncode!=0 and not r.stdout and "scan budget" in r.stderr,(r.stdout,r.stderr)
    p.write_text("object Early extends App {}\n"+"{"*129+"}"*129,encoding="utf-8")
    r=subprocess.run([str(binary),"--mode=list","--root",str(root),"--file",str(p)],capture_output=True,text=True,encoding="utf-8",timeout=20)
    assert r.returncode!=0 and not r.stdout and "scan budget" in r.stderr,(r.stdout,r.stderr)

def main(baseline,candidate):
    result={"platform":sys.platform,"scope":"native helper only; same host and exact event workload; no forced GC"}
    for label,exe,new in (("baseline_v0.17.0",baseline,False),("candidate",candidate,True)):
        with tempfile.TemporaryDirectory(prefix="winc-resource-") as tmp:
            root=Path(tmp);(root/"build.sbt").write_text("")
            result[label]={"non_scala":non_scala(exe,root,new),"scala":scala(exe,root,new)}
            if new:budget_guard(exe,root)
    for label in ("baseline_v0.17.0","candidate"):
        for scenario in ("non_scala","scala"):
            values=result[label][scenario]
            values["max_sampled_os_peak_mib"]=max(v["peak_mib"] for v in values.values() if isinstance(v,dict) and "peak_mib" in v)
    for scenario in ("non_scala","scala"):
        peak=result["candidate"][scenario]["max_sampled_os_peak_mib"]
        assert peak<512,("native helper exceeded broad stress safety ceiling MiB",peak)
    print("RESOURCE_MEASUREMENTS "+json.dumps(result,ensure_ascii=False,sort_keys=True))
    print("PASS bounded helper stress, non-Scala cache isolation, full/incremental edits, dense fail-safe, close/reopen recovery")

if __name__=="__main__":
    main(Path(sys.argv[1]).resolve(),Path(sys.argv[2]).resolve())
