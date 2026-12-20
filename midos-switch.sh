#!/usr/bin/env bash
# Switch one existing Linux/systemd installation. No SSH or installer invocation.
# Usage: sudo bash midos-switch.sh [status|fork|original|rollback] [--check]
# Optional: --offline DIR (asset directory), --backup ID (rollback), --yes
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
command -v python3 >/dev/null || { echo "Python 3 required" >&2; exit 1; }
exec python3 -I - "$@" <<'PY'
import argparse, datetime, fcntl, hashlib, json, os, platform, re, shutil
import signal, subprocess, sys, tempfile, time
from pathlib import Path

CONF=Path('/etc/Midos-tunnel')
BIN=Path('/usr/local/sbin/midos-tunnel')
HELPER=BIN.with_name('Midos-tunnel.sh')
STORE=Path('/var/backups/midos-switch')
PANEL='midos-tunnel-panel.service'
RELEASES={
 'original':('1Rootzen','v2.6.9',{
  'amd64':'5e8f00eaa03e4221efce55c12c16f2997360a4cea4d528cff84a4d48dc02a42a',
  'arm64':'5ad88cd9f28820112af771233fac14b4b0f48f82f3efbd9704df4a375f36e574',
  'helper':'597acf4f405d586844037c1727cc7ee49eb140ffe640982a1a344d1e23489d55'}),
 'fork':('jenaze','v3.0.3',{
  'amd64':'d8d7a4a07871f8b50980d1c72e13d75e96187ac5704ed22000fb06cae2426f97',
  'arm64':'65ab155ff87d8ed5e27224eda4b2c3bd47aee20fc117c927742cdae0c5e785d6',
  'helper':'fd9576f3a21ec1ccd00d33a9c67069aca89cbf4c04443f249d9fadb91b374b37'})
}
ARCH={'x86_64':'amd64','aarch64':'arm64','arm64':'arm64'}.get(platform.machine())
def require(ok,msg):
    if not ok: raise RuntimeError(msg)

def digest(path):
    h=hashlib.sha256()
    with path.open('rb') as f:
        for b in iter(lambda:f.read(1048576),b''): h.update(b)
    return h.hexdigest()

def identify(binary):
    h=digest(binary)
    return next((k for k,(_,_,v) in RELEASES.items() if h==v[ARCH]),'other')

def run(*cmd,timeout=60):
    r=subprocess.run(list(map(str,cmd)),stdout=subprocess.PIPE,stderr=subprocess.STDOUT if cmd[1]=="-version" else subprocess.DEVNULL,
                     stdin=subprocess.DEVNULL,timeout=timeout,encoding='utf-8',errors='replace')
    require(r.returncode==0,'Command failed / خطای اجرا: '+str(cmd[0])+' '+str(cmd[1]))
    return r.stdout.strip()

def config_path(name,proc,args):
    # Go flag accepts -config PATH, --config PATH and both =PATH forms.
    # An instance ID is not a reliable file name. Read the actual argv.
    values=[]
    it=iter(args[1:])
    for arg in it:
        if arg=='--': break
        flag,eq,value=arg.partition('=')
        if flag in ('-config','--config'):
            values.append(value if eq else next(it,''))
    require(len(values)<=1 and (not values or values[0]),name+' · Invalid or repeated config flag')
    default='panel.json' if name==PANEL else 'veil.json'
    path=Path(values[0]) if values else CONF/default
    if not path.is_absolute(): path=(proc/'cwd').resolve(strict=True)/path
    return path

def service_config(name,proc,args):
    path=config_path(name,proc,args)
    real=path.resolve()
    hint=name+' · '+ascii(str(path))
    require(real.is_file(),hint+' · فایل کانفیگ روی دیسک پیدا نشد / Missing file. Do not restart.')
    require(CONF in real.parents and CONF in path.parents and '..' not in path.parts,
            hint+' · خارج از مسیر بکاپ / Outside backup directory')
    require(real==path,hint+' · Symlinked config is not supported')
    require(name!=PANEL or real==CONF/'panel.json',hint+' · Nonstandard panel config')
    return real.relative_to(CONF)

def active(show=False):
    listing=run('systemctl','list-units','--type=service','--state=active,activating,deactivating',
                '--all','--plain','--no-pager','--no-legend')
    units={}
    for row in listing.splitlines():
        fields=row.split()
        if not fields: continue
        name=fields[0]
        if name.startswith(('midos-veil@','Midos-tunnel-veil')): raise RuntimeError('Legacy unit: '+name)
        if name!=PANEL and not name.startswith('midos-tunnel@'): continue
        require(len(fields)>3 and fields[2:4]==['active','running'],'Unstable unit: '+name)
        require(name==PANEL or re.fullmatch(r'midos-tunnel@[a-zA-Z0-9._-]+\.service',name),'Custom unit: '+name)
        pid=run('systemctl','show','-p','MainPID','--value',name)
        require(pid.isdigit() and int(pid)>0,'Missing PID: '+name)
        proc=Path('/proc')/pid
        require((proc/'exe').samefile(BIN),'Different service binary: '+name)
        args=(proc/'cmdline').read_bytes().decode().strip('\0').split('\0')
        units[name]=service_config(name,proc,args)
        if show: print(name,'->',ascii(str(CONF/units[name])),flush=True)
    return dict(sorted(units.items(),key=lambda item:(item[0]==PANEL,item[0])))

def validate(binary,root,target,units):
    panel=root/'panel.json'
    require(not panel.is_symlink() and not (root/'tunnels').is_symlink(),'Nonstandard symlinked configuration')
    dirs={root/'tunnels'}
    if panel.exists():
        p=json.loads(panel.read_text())
        if p.get('tunnels_dir'):
            custom=Path(p['tunnels_dir'])
            require(CONF in custom.parents and '..' not in custom.parts,'Tunnel directory outside backup')
            dirs.add(root/custom.relative_to(CONF))
        run(binary,'panel','url','-config',panel,timeout=10)
    files=set(root.glob('veil*.json'))
    for directory in dirs:
        require(directory.resolve()==directory,'Symlinked tunnel directory')
        files.update(directory.glob('*.json'))
    for name,relative in units.items():
        path=root/relative
        require(path.is_file() and path.resolve()==path,name+' · Missing or unsafe config in target: '+ascii(str(relative)))
        if name!=PANEL: files.add(path)
    files=sorted(files)
    configs=files+([root/'topology.json'] if (root/'topology.json').exists() else [])
    require(not any(f.is_symlink() for f in configs),'Symlinked tunnel configuration')
    if target=='original':
        keys={'standby','fallback','bond_mode','bond_paths','kcp_control','kcp_mtu','fast_keepalive','failover_rtt_ms'}
        def unsupported(v):
            if isinstance(v,dict):
                for key,val in v.items():
                    if key.lower() in keys and val: yield key
                    yield from unsupported(val)
            elif isinstance(v,list):
                for val in v: yield from unsupported(val)
        bad=[]
        for path in configs:
            found=sorted(set(unsupported(json.loads(path.read_text()))))
            if found: bad.append(str(path.relative_to(root))+' = '+', '.join(found))
        require(not bad,'گزینه‌های ناسازگار با نسخه اصلی را ابتدا در فورک غیرفعال کنید / Unsupported settings:\n'+'\n'.join(bad))
    for f in files:
        try: run(binary,'-config',f,'-check',timeout=15)
        except Exception: raise RuntimeError('Invalid tunnel / کانفیگ نامعتبر: '+f.name) from None
    print('Checked / بررسی شد:',len(files),'tunnels, panel =',panel.exists())

def prepare(folder,target,offline):
    owner,tag,hashes=RELEASES[target]
    for name,key in [(BIN.name+('-arm64' if ARCH=='arm64' else ''),ARCH),(HELPER.name,'helper')]:
        if key=='helper' and not HELPER.exists(): continue
        dest=folder/(BIN.name if key==ARCH else HELPER.name)
        if offline:
            shutil.copyfile(Path(offline)/name,dest)
        else:
            url='https://github.com/'+owner+'/midos-tunnel/releases/download/'+tag+'/'+name
            run('curl','-q','-fsSL','--proto','=https','--proto-redir','=https','--retry','2',
                '--connect-timeout','12','--max-time','120','-o',dest,url,timeout=390)
        require(digest(dest)==hashes[key],'SHA256 mismatch: '+name)
        dest.chmod(0o755)
    if (folder/HELPER.name).exists(): run('bash','-n',folder/HELPER.name)
    run(folder/BIN.name,'-version',timeout=10)

def manifest(folder):
    result={}
    for path in sorted(folder.rglob('*')):
        if path==folder/'manifest.json': continue
        k=str(path.relative_to(folder))
        if path.is_symlink(): result[k]='link:'+os.readlink(path)
        elif path.is_file(): result[k]=digest(path)
        elif path.is_dir(): result[k]='dir'
        else: raise RuntimeError('Special file: '+k)
    return result

def snapshot(units):
    key=datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ')
    temp=STORE/('.partial-'+key)
    temp.mkdir(mode=0o700)
    for path in (BIN,HELPER,CONF):
        if path.exists(): run('cp','-a','--',path,temp/path.name,timeout=300)
    (temp/'units.json').write_text(json.dumps(list(units)))
    (temp/'manifest.json').write_text(json.dumps(manifest(temp)))
    temp.rename(STORE/key)
    print('Backup / پشتیبان:',STORE/key,flush=True)
    return STORE/key

def replace(source,destination):
    with tempfile.TemporaryDirectory(dir=destination.parent) as tmp:
        stage=Path(tmp)/destination.name
        run('cp','-a','--',source,stage,timeout=300)
        os.replace(stage,destination)

def install(folder,restore_config=False):
    for dst in (BIN,HELPER):
        src=folder/dst.name
        if src.exists(): replace(src,dst)
    if restore_config:
        # Keep the old directory if either rename fails or power is lost.
        tmp=tempfile.mkdtemp(prefix='.midos-restore-',dir=CONF.parent)
        try:
            stage=Path(tmp)/'new'
            run('cp','-a','--',folder/CONF.name,stage,timeout=300)
            old=Path(tmp)/'previous'
            CONF.rename(old)
            try: stage.rename(CONF)
            except BaseException:
                if not CONF.exists(): old.rename(CONF)
                raise
        except BaseException:
            print("Recovery directory:",tmp,file=sys.stderr)
            raise
        else:
            shutil.rmtree(tmp)

def start(units):
    if not units: return
    run('systemctl','start',*units,timeout=180)
    time.sleep(4)
    require(active()==units,'Service health check failed / سرویس‌ها پایدار نشدند')

def rescue(a):
    # This operation must never stop, start or reload a service.
    import http.client,tarfile,stat
    key=a.tunnel
    require(key and re.fullmatch(r'[a-zA-Z0-9_-]+',key),'Usage: rescue TUNNEL_ID [--check] [--source BACKUP]')
    unit='midos-tunnel@'+key+'.service'
    dest=CONF/'tunnels'/(key+'.json')
    require(dest.parent.is_dir() and dest.parent.resolve()==dest.parent,'Missing or nonstandard tunnels directory')
    require(not os.path.lexists(dest),'File exists. Nothing overwritten / فایل موجود است')
    def live():
        pid=run('systemctl','show','-p','MainPID','--value',unit)
        require(pid.isdigit() and int(pid)>0,'No running process / سرویس فعال نیست')
        proc=Path('/proc')/pid
        require((proc/'exe').samefile(BIN),'Unexpected binary')
        args=(proc/'cmdline').read_bytes().decode().strip('\0').split('\0')
        actual=config_path(unit,proc,args)
        require(actual==dest,'Different config path. Run status.')
        return proc
    proc=live()
    print('Active / فعال:',unit,'· PID',proc.name)
    print('Missing / فایل مفقود:',dest)
    sockets=set()
    candidates=[]
    for fd in (proc/'fd').iterdir():
        try: link=os.readlink(fd)
        except OSError: continue
        if link.startswith('socket:'): sockets.add(link[8:-1])
        if link==str(dest)+' (deleted)': candidates.append(fd)
    # List only loopback TCP listeners held by this exact process.
    ports=set()
    for row in (proc/'net/tcp').read_text().splitlines()[1:]:
        cols=row.split()
        if cols[3]=='0A' and cols[9] in sockets and cols[1].startswith('0100007F:'):
            ports.add(int(cols[1].split(':')[1],16))
    def stats(addr):
        match=re.fullmatch(r'127\.0\.0\.1:(\d{1,5})',addr or '')
        if not match or int(match[1]) not in ports: return None
        c=http.client.HTTPConnection('127.0.0.1',int(match[1]),timeout=2)
        try:
            c.request('GET','/stats')
            r=c.getresponse()
            if r.status==200:
                d=json.loads(r.read(2097152))
                if d.get('name')==key: return d
        except (OSError,ValueError,AttributeError,http.client.HTTPException): pass
        finally: c.close()
    topo=CONF/'topology.json'
    if topo.is_file():
        try:
            links=json.loads(topo.read_text()).get('links',[])
            print('Local topology / ثبت در طراحی شبکه همین پنل:',any(l.get('tunnel')==key for l in links))
        except (ValueError,AttributeError,TypeError): print('Topology unreadable')
    view=proc/'root'/dest.relative_to('/')
    if view.is_file(): candidates.append(view)
    for folder in (STORE,Path('/var/backups'),Path('/root'),CONF):
        if not folder.is_dir(): continue
        if folder==STORE:
            candidates.extend(sorted(folder.glob('*/'+CONF.name+'/tunnels/'+dest.name),reverse=True))
        else:
            for pattern in ('midos*.tar.gz','Midos*.tar.gz',dest.name+'*','*/tunnels/'+dest.name):
                candidates.extend(sorted(folder.glob(pattern),reverse=True))
    candidates.extend(dest.parent.glob(dest.name+'.*'))
    candidates.extend(dest.parent.glob('.apply-*/old'))
    if a.source: candidates=[Path(a.source).absolute()]
    seen=set()
    found=[]
    limit=2097152
    for path in candidates:
        if path in seen: continue
        seen.add(path)
        try:
            if path.parent!=proc/'fd' and path!=view:
                if path.resolve()!=path: continue
            st=path.stat()
            if not stat.S_ISREG(st.st_mode) or st.st_uid!=0 or st.st_mode & 0o022: continue
            if path.name.endswith(('.tar.gz','.tgz')):
                if st.st_size>128*1024*1024: continue
                with tarfile.open(path,'r|gz') as archive:
                    data=None
                    for entry in archive:
                        if entry.offset>128*1024*1024: break
                        if entry.isfile() and entry.size<=limit and entry.name in ('tunnels/'+dest.name,'./tunnels/'+dest.name):
                            data=archive.extractfile(entry).read(limit+1)
                            break
                    if not data: continue
            else:
                if st.st_size>limit: continue
                with path.open('rb') as f: data=f.read(limit+1)
            if len(data)>limit: continue
            d=json.loads(data)
            if d.get('name')!=key or not d.get('psk') or d.get('mode') not in ('server','client'): continue
            if STORE in path.parents:
                rel=path.relative_to(STORE)
                manifest_path=STORE/rel.parts[0]/'manifest.json'
                if json.loads(manifest_path.read_text()).get(str(Path(*rel.parts[1:])))!=hashlib.sha256(data).hexdigest(): continue
            with tempfile.TemporaryDirectory() as tmp:
                test=Path(tmp)/'candidate.json'
                test.write_bytes(data)
                run(BIN,'-config',test,'-check',timeout=10)
            current=stats(d.get('stats_listen'))
            matched=bool(current and current.get('mode')==d['mode'] and bool(current.get('reverse'))==bool(d.get('reverse')))
            if matched and current.get('endpoints'):
                matched=current['endpoints']==d.get('endpoints')
            print('Candidate / نسخه یافت‌شده:',ascii(str(path)),'· live match:',matched)
            if matched: found.append((path,data))
        except (ValueError,OSError,RuntimeError,AttributeError,TypeError,tarfile.TarError,subprocess.TimeoutExpired):
            continue
    if not found:
        print('No verified local copy / نسخه محلی قابل تطبیق پیدا نشد. سرویس را ریست نکنید.')
        return
    if a.check:
        print('Check only / هیچ فایلی تغییر نکرد')
        return
    require(len({data for _,data in found})==1,'Multiple versions. Choose a trusted copy with --source PATH')
    path,data=found[0]
    print('Restore only this missing JSON from',ascii(str(path)))
    print('کلید و همه تنظیمات با سرویس زنده قابل مقایسه نیستند. فقط برای بکاپ قابل اعتماد همین سرور و همین نسخه تأیید کنید.')
    with open('/dev/tty','r') as tty:
        print('Type RESTORE to write without restarting / برای بازیابی بدون ریست RESTORE وارد کنید',flush=True)
        if tty.readline().strip()!='RESTORE': return
    require(live()==proc,'Process changed. Retry.')
    with tempfile.TemporaryDirectory(dir=dest.parent) as tmp:
        stage=Path(tmp)/'config'
        with stage.open('xb') as f:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        os.link(stage,dest)  # Atomic, fails if another writer created the file.
    print('Recovered without restart / فایل بدون ریست بازیابی شد. پیش از تغییر نسخه تنظیمات را تأیید کنید.')

def main():
    parser=argparse.ArgumentParser(prog='midos-switch.sh',description='Midos switch · original 2.6.9 / fork 3.0.3')
    parser.add_argument('action',nargs='?',choices=['status','original','fork','rollback','rescue'])
    parser.add_argument('tunnel',nargs='?',help='relay ID for rescue')
    parser.add_argument('--source',help='trusted local JSON or Midos panel archive for rescue')
    parser.add_argument('--check',action='store_true',help='validate without switching')
    parser.add_argument('--offline',metavar='DIR',help='directory containing release assets')
    parser.add_argument('--backup',metavar='ID',help='snapshot ID for rollback')
    parser.add_argument('--yes',action='store_true')
    a=parser.parse_args()
    require(os.geteuid()==0,'Run with sudo / با sudo اجرا کنید')
    require(ARCH and platform.system()=='Linux','Linux x86_64 or ARM64 required')
    require(BIN.is_file() and CONF.is_dir(),'Existing standard Midos installation required')
    require(not HELPER.exists() or HELPER.is_file(),'Invalid helper file')
    require(not any(p.is_symlink() for p in (STORE,BIN,HELPER,CONF)) and not os.path.ismount(CONF),'Custom paths or mounts unsupported')
    if a.action=='rescue':
        require(not (a.yes or a.offline or a.backup),'Rescue needs explicit confirmation')
        return rescue(a)
    require(not (a.source or a.tunnel),'Use rescue for single-file recovery')
    if a.action=='status':
        units=active(show=True)
        print('Installed:',identify(BIN),run(BIN,'-version'),'·',ARCH,'· Active services:',len(units))
        print('Backups:',', '.join(sorted(p.name for p in STORE.glob('[0-9]*Z') if (p/'manifest.json').is_file())) or '—')
        return
    STORE.mkdir(parents=True,mode=0o700,exist_ok=True)
    require(STORE.stat().st_uid==0 and STORE.stat().st_mode & 0o077==0,'Backup directory must be root-only (0700)')
    lock=(STORE/'.lock').open('a')
    fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
    backups=sorted(p for p in STORE.iterdir() if re.fullmatch(r'\d{8}T\d{12}Z',p.name) and not p.is_symlink() and (p/'manifest.json').is_file())
    units=active(show=True)
    print('Installed:',identify(BIN),run(BIN,'-version'),'·',ARCH,'· Active services:',len(units))
    print('Backups:',', '.join(p.name for p in backups) or '—')
    if not a.action:
        with open('/dev/tty','r') as tty:
            print('1) فورک / Fork 3.0.3\n2) اصلی / Original 2.6.9\n3) بازگردانی کامل / Rollback\n0) خروج / Exit',flush=True)
            a.action={'1':'fork','2':'original','3':'rollback'}.get(tty.readline().strip(),'status')
    if a.action=='status': return
    rollback=a.action=='rollback'
    require(not a.backup or rollback,'--backup requires rollback')
    require(not a.offline or not rollback,'--offline requires fork or original')
    with tempfile.TemporaryDirectory(dir=BIN.parent) as work:
        source=Path(work)
        if rollback:
            choices=[p for p in backups if not a.backup or p.name==a.backup]
            require(choices,'No matching backup / بکاپ پیدا نشد')
            source=choices[-1]
            print('Restore / بازگردانی:',source)
            require(manifest(source)==json.loads((source/'manifest.json').read_text()),'Damaged backup')
            require(json.loads((source/'units.json').read_text())==list(units),'Active service list changed. Match the snapshot before rollback.')
            require((source/HELPER.name).exists()==HELPER.exists(),'Kernel helper installation changed')
            target=identify(source/BIN.name)
            root=source/CONF.name
        else:
            target=a.action
            root=CONF
            prepare(source,target,a.offline)
        validate(source/BIN.name,root,target,units)
        if not rollback and all(not dst.exists() or digest(dst)==digest(source/dst.name) for dst in (BIN,HELPER)):
            print('Already installed / همین نسخه نصب شده است')
            return
        if a.check:
            print('Preflight passed / بررسی موفق بود، نسخه تغییر نکرد')
            return
        print('Local only. Active connections may disconnect. / فقط همین سرور، احتمال قطع اتصال‌های فعال')
        if rollback: print('Restores all settings and credentials from backup / تمام تنظیمات و رمز پنل به زمان بکاپ برمی‌گردد')
        if not a.yes:
            with open('/dev/tty','r') as tty:
                print('Type YES to continue / برای ادامه YES وارد کنید',flush=True)
                if tty.readline().strip()!='YES': return
        require(active()==units,'Services changed. Retry.')
        backup=None
        def abort(*_): raise RuntimeError('Interrupted')
        for sig in (signal.SIGTERM,signal.SIGHUP,signal.SIGINT): signal.signal(sig,abort)
        try:
            if units: run('systemctl','stop',*reversed(list(units)),timeout=180)
            require(not active(),'Services still running')
            if not rollback: validate(source/BIN.name,CONF,target,units)
            backup=snapshot(units)
            install(source,rollback)
            start(units)
        except BaseException:
            for sig in (signal.SIGTERM,signal.SIGHUP,signal.SIGINT): signal.signal(sig,signal.SIG_IGN)
            print('Recovering / تلاش برای بازگردانی',file=sys.stderr)
            if backup:
                if units: run('systemctl','stop',*reversed(list(units)),timeout=180)
                install(backup,True)
            start(units)
            print('Previous state restored / وضعیت قبلی بازگردانده شد',file=sys.stderr)
            raise
        print('OK:',target,'·',len(units),'services running / انجام شد')
if __name__=='__main__':
    try: main()
    except Exception as e:
        print('Error / خطا:',e,file=sys.stderr)
        sys.exit(1)
PY
