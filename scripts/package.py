#!/usr/bin/env python3
"""Build complete source using an installed Go toolchain, create reproducible archives."""
import argparse, hashlib, json, os, pathlib, shutil, subprocess, tempfile, zipfile
ROOT=pathlib.Path(__file__).resolve().parents[1]
PLUGIN=ROOT/"plugins/code-runner"
TARGETS=(("linux","amd64","x64"),("windows","amd64","x64"),("linux","arm64","arm64"),("windows","arm64","arm64"))
def package(path, items):
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for name,data,mode in sorted(items):
            info=zipfile.ZipInfo(name, (1980,1,1,0,0,0))
            info.create_system=3
            info.external_attr=(0o100000|mode)<<16
            info.compress_type=zipfile.ZIP_DEFLATED
            z.writestr(info,data,compresslevel=9)
def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()
def main():
    p=argparse.ArgumentParser()
    p.add_argument("--output",type=pathlib.Path,default=ROOT/"dist/registry")
    p.add_argument("--write-pins",action="store_true",help="update manifest using newly built archive metadata; review before committing")
    args=p.parse_args()
    out=args.output.resolve();out.mkdir(parents=True,exist_ok=True)
    m=json.loads((PLUGIN/"plugin.json").read_text())
    version=m["version"]
    files=[(str(f.relative_to(PLUGIN)),f.read_bytes(),0o644) for f in PLUGIN.rglob("*") if f.is_file() and f.name!="plugin.json"]
    licensefiles=[i for i in files if i[0]=="LICENSE" or i[0].startswith("licenses/")]
    pins={}
    portable=[]
    with tempfile.TemporaryDirectory() as tmp:
        for system,arch,keyarch in TARGETS:
            name="winc-code-runner"+(".exe" if system=="windows" else "")
            binary=pathlib.Path(tmp)/(system+"-"+arch)/name
            binary.parent.mkdir()
            env=dict(os.environ,GOOS=system,GOARCH=arch,GO111MODULE="on",GOTOOLCHAIN="local",GOPROXY="off",CGO_ENABLED="0")
            subprocess.run(["go","build","-trimpath","-buildvcs=false","-ldflags=-s -w -buildid=","-o",str(binary),"./src"],cwd=ROOT,env=env,check=True)
            data=binary.read_bytes()
            archkey=system+"-"+keyarch
            filename=f"winc-code-runner-{version}-{archkey}.zip"
            archive=out/filename
            package(archive,[(name,data,0o755)]+licensefiles)
            pins[archkey]={"url":f"https://github.com/EthanDot666/winc-code-runner/releases/download/v{version}/{filename}","size":archive.stat().st_size,"sha256":digest(archive)}
            if arch=="amd64": portable.append(("bin/"+name,data,0o755))
    if args.write_pins:
        m["main"]["binaries"]=pins
        (PLUGIN/"plugin.json").write_text(json.dumps(m,ensure_ascii=False,indent=2)+"\n",encoding="utf-8")
    elif m["main"].get("binaries")!=pins:
        raise SystemExit("Runtime artifacts do not match the pinned manifest. Do not publish.")
    del m["main"]["binaries"]
    m["main"]["command"]={k:v.replace("/.winc-bin/","/bin/") for k,v in m["main"]["command"].items()}
    path=out/f"winc-code-runner-{version}.zip"
    package(path,files+portable+[("plugin.json",(json.dumps(m,indent=2,ensure_ascii=False)+"\n").encode(),0o644)])
    names=sorted([path.name]+[pathlib.PurePosixPath(x["url"]).name for x in pins.values()])
    (out/f"SHA256SUMS-{version}.txt").write_text("".join(f"{digest(out/name)}  {name}\n" for name in names))
    for name in names: print(name,(out/name).stat().st_size,digest(out/name))
if __name__=="__main__":main()
