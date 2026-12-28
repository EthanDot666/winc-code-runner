#!/usr/bin/env python3
"""Verify runtime pins, native machine headers, executable modes and legacy portable layout."""
import hashlib,json,pathlib,stat,struct,sys,zipfile
root=pathlib.Path(__file__).resolve().parents[1]
m=json.loads((root/"plugins/code-runner/plugin.json").read_text())
out=pathlib.Path(sys.argv[1])
version=m["version"]
def contents(archive):
    with zipfile.ZipFile(archive) as z:
        assert z.testzip() is None, archive
        names=z.namelist()
        assert len(set(names))==len(names)
        for i in z.infolist():
            p=pathlib.PurePosixPath(i.filename)
            assert not p.is_absolute() and ".." not in p.parts and "\\" not in i.filename
            assert stat.S_ISREG(i.external_attr >> 16),i.filename
        return {n:z.read(n) for n in names}
def arch(data,system,machine):
    if system=="linux":
        assert data[:4]==b'\x7fELF' and data[4]==2 and data[5]==1
        assert struct.unpack_from("<H",data,18)[0]=={"x64":62,"arm64":183}[machine]
    else:
        assert data[:2]==b"MZ"
        pe=struct.unpack_from("<I",data,60)[0]
        assert data[pe:pe+4]==b"PE\0\0" and struct.unpack_from("<H",data,pe+4)[0]=={"x64":0x8664,"arm64":0xaa64}[machine]
pins=m["main"]["binaries"]
assert set(pins)=={"linux-x64","linux-arm64","windows-x64","windows-arm64"}
licensefiles={"LICENSE","licenses/go-LICENSE.txt","licenses/go-PATENTS.txt","licenses/GO-THIRD-PARTY-NOTICE.txt"}
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
for target,v in sorted(pins.items()):
    system,machine=target.split("-")
    p=out/pathlib.PurePosixPath(v["url"]).name
    assert p.stat().st_size==v["size"] and sha(p)==v["sha256"]
    data=contents(p)
    name="winc-code-runner"+(".exe" if system=="windows" else "")
    assert set(data)==licensefiles|{name}
    arch(data[name],system,machine)
    for lic in licensefiles:assert data[lic]==(root/"plugins/code-runner"/lic).read_bytes()
    print("Verified",target,p.stat().st_size)
legacy=out/f"winc-code-runner-{version}.zip"
data=contents(legacy);pm=json.loads(data["plugin.json"])
assert pm["id"]==m["id"] and pm["version"]==version
assert "binaries" not in pm["main"] and "/bin/" in pm["main"]["command"]["linux"]
for system in ("linux","windows"):
    name="winc-code-runner"+(".exe" if system=="windows" else "")
    arch(data["bin/"+name], system, "x64")
    pinned=out/pathlib.PurePosixPath(pins[system+"-x64"]["url"]).name
    assert contents(pinned)[name]==data["bin/"+name]
for line in (out/f"SHA256SUMS-{version}.txt").read_text().splitlines():
    digest,name=line.split("  ",1);assert sha(out/name)==digest
print("Verified combined stable portable ZIP and all published checksums.")
