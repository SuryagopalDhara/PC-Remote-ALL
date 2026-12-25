"""Run with Python 3.9+ from a Go development machine. Produces a test package without a publishing signature."""
import hashlib,os,plistlib,struct,shutil,subprocess,sys,tempfile,zipfile
from pathlib import Path
P=Path(__file__).resolve().parent
R=P.parent
def build(osname,arch,output,unit='.'):
    output.parent.mkdir(parents=True,exist_ok=True)
    env=dict(os.environ,CGO_ENABLED='0',GOARCH=arch,GOOS=osname,GOARM='7')
    flags='-s -w'+(' -H=windowsgui' if osname=='windows' else '')
    subprocess.run(['go','build','-buildvcs=false','-trimpath','-ldflags='+flags,'-o',str(output),unit],cwd=R,check=True,env=env)
def universal(slices,out):
    # macOS FAT_MAGIC and two 16 KiB aligned Mach-O slices. Preserve Go's ad hoc signature.
    fat=bytearray(struct.pack('>II',0xcafebabe,len(slices))+bytes(20*len(slices)))
    for i,p in enumerate(slices):
        b=p.read_bytes()
        magic,cpu,sub=struct.unpack_from('<III',b)
        assert magic==0xfeedfacf and cpu==[0x1000007,0x100000c][i]
        fat.extend(bytes(-len(fat)%16384))
        struct.pack_into('>IIIII',fat,8+20*i,cpu,sub,len(fat),len(b),14)
        fat.extend(b)
    out.write_bytes(fat)
    out.chmod(0o755)
def package(root):
    w=root/'Windows'
    build('windows','386',w/'PC-Remote.exe','./launcher')
    for a in ['amd64','386','arm64']:build('windows',a,w/'bin'/f'Receiver-{a}.exe')
    for a in ['amd64','386','arm64','arm']:build('linux',a,root/'Linux/bin'/f'receiver-{a}')
    shutil.copy2(P/'PC-Remote',root/'Linux/PC-Remote')
    mac=root/'Mac/PC Remote Receiver.app/Contents'
    (mac/'MacOS').mkdir(parents=True)
    (mac/'Resources').mkdir()
    plist=dict(CFBundlePackageType='APPL',CFBundleName='PC Remote Receiver',CFBundleDisplayName='PC Remote Receiver',CFBundleIdentifier='in.sursite.pcremote.receiver',CFBundleExecutable='PCRemote',CFBundleIconFile='remote.icns',CFBundleShortVersionString='1.9.0',CFBundleVersion="10",LSMinimumSystemVersion='11.0',NSHighResolutionCapable=True,NSAppTransportSecurity=dict(NSAllowsLocalNetworking=True))
    (mac/'Info.plist').write_bytes(plistlib.dumps(plist))
    shutil.copy2(P/'remote.icns',mac/'Resources')
    slices=[]
    for a in ['amd64','arm64']:
        p=root.parent/('mac-'+a)
        build('darwin',a,p)
        slices.append(p)
    universal(slices,mac/'MacOS/PCRemote')
    shutil.copy2(P/'START-HERE-BN.txt',root)
    shutil.copytree(P/'Licenses',root/'Licenses')
    digest=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
    (root/'SHA256.txt').write_text(''.join(digest(p)+'  '+p.relative_to(root).as_posix()+'\n' for p in sorted(root.rglob('*')) if p.is_file()),encoding='utf8')
    def archive(target,inside):
        with zipfile.ZipFile(target,'w',zipfile.ZIP_DEFLATED,compresslevel=7) as z:
            for p in sorted(inside.rglob('*')):
                if p.is_file():
                    info=zipfile.ZipInfo.from_file(p,'PC-Remote/'+p.relative_to(inside).as_posix())
                    info.create_system=3
                    mode=0o755 if 'bin' in p.parts or p.name in ['PC-Remote','PCRemote','PC-Remote.exe'] else 0o644
                    info.external_attr=(0o100000|mode)<<16
                    z.writestr(info,p.read_bytes(),compress_type=zipfile.ZIP_DEFLATED,compresslevel=7)
    archive(out/'PC-Remote-Desktop-1.9.0.zip',root)
    if '--windows' in sys.argv:
        wd=root.parent/'Windows-only'
        shutil.copytree(w,wd)
        shutil.copytree(P/'Licenses',wd/'Licenses')
        shutil.copy2(P/'START-HERE-BN.txt',wd)
        (wd/'SHA256.txt').write_text(''.join(digest(p)+'  '+p.relative_to(wd).as_posix()+'\n' for p in sorted(wd.rglob('*')) if p.is_file()),encoding='utf8')
        archive(out/'PC-Remote-Windows-1.9.0.zip',wd)
if __name__=='__main__':
    out=Path.cwd()
    with tempfile.TemporaryDirectory() as temp:package(Path(temp)/'desktop')
