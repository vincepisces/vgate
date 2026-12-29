"""Run with VGATE_FIXTURES JSON and an official ./sing-box binary in an isolated Linux network namespace."""
import glob, json, os, subprocess, time, socket, threading, urllib.request, sys
from pathlib import Path
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

assert socket.if_nameindex() == [(1,'lo')] and os.stat('/proc/self/ns/net').st_ino != os.stat('/proc/1/ns/net').st_ino, 'requires unshare -n'
subprocess.run(['ip','link','set','lo','up'],check=True)
subprocess.run(['ip','addr','add','192.0.2.1/32','dev','lo'],check=True)
subprocess.run(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','1','-subj','/CN=panel.example.org','-addext','subjectAltName=DNS:panel.example.org','-keyout','key.pem','-out','cert.pem'],check=True,stderr=subprocess.DEVNULL)
def check(path):subprocess.run(['./sing-box','check','-c',path],check=True)
def start(path):
    check(path)
    p=subprocess.Popen(['./sing-box','run','-c',path]);time.sleep(.25);assert p.poll() is None;return p
def stop(p):
    p.terminate();p.wait(timeout=4)
class Echo(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200);self.end_headers();self.wfile.write(b'vgate-test');self.wfile.flush();time.sleep(.5)
    def log_message(self,*args): pass
httpd=ThreadingHTTPServer(('0.0.0.0',17780),Echo)
threading.Thread(target=httpd.serve_forever,daemon=True).start()
def fetch(ip):
    s=socket.create_connection(('127.0.0.1',17781),timeout=3)
    with s:
        s.sendall(f'GET http://{ip}:17780/ HTTP/1.1\r\nHost: {ip}:17780\r\nConnection: close\r\n\r\n'.encode());b=b''
        try:
            while b'vgate-test' not in b:
                part=s.recv(8192)
                if not part:break
                b+=part
        except (OSError,TimeoutError):pass
        return b'vgate-test' in b
check('all.json')
failed=[]
files=sorted(glob.glob('*-server.json'));assert len(files)==8
for file in files:
    name=file.split('-')[0];processes=[]
    try:
        check(name+'-empty.json');server=json.loads(Path(file).read_text());inbound=server['inbounds'][0];inbound['listen']='127.0.0.1'
        if 'tls' in inbound:inbound['tls'].update(certificate_path='cert.pem',key_path='key.pem')
        Path('server.json').write_text(json.dumps(server));processes.append(start('server.json'))
        out=json.loads(Path(name+'-out.json').read_text());out['server']='127.0.0.1'
        if 'tls' in out:out['tls']['certificate_path']='cert.pem'
        client={'log':{'level':'error'},'inbounds':[{'type':'http','listen':'127.0.0.1','listen_port':17781}],'outbounds':[out]}
        Path('client.json').write_text(json.dumps(client));processes.append(start('client.json'))
        assert fetch('192.0.2.1'),'valid account refused'
        api=server['experimental']['clash_api'];req=urllib.request.Request('http://'+api['external_controller']+'/connections',headers={'Authorization':'Bearer '+api['secret']})
        with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(req,timeout=2) as resp:rows=json.load(resp)['connections']
        assert any(row['chains']==['acct-757365722d3031'] and row['upload']>0 and row['download']>0 for row in rows),'unattributed traffic'
        row=rows[0];assert row['metadata']['sourceIP']=='127.0.0.1' and row['start']
        close=urllib.request.Request(req.full_url+'/'+row['id'],headers=req.headers,method='DELETE')
        opener=urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(close,timeout=2) as resp:assert resp.status==204
        with opener.open(req,timeout=2) as resp:assert not any(r['id']==row['id'] for r in json.load(resp)['connections'])
        assert not fetch('127.0.0.1'),'loopback allowed'
        stop(processes.pop(0));inbound['users'].pop(0);Path('server.json').write_text(json.dumps(server));processes.append(start('server.json'))
        assert not fetch('192.0.2.1'),'revoked credential accepted'
        print(name,'OK',flush=True)
    except Exception as e:failed.append(name);print(name,'FAILED',e,flush=True)
    finally:
        for p in processes:stop(p)
sys.exit(bool(failed))
