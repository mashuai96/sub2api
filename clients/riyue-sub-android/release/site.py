"""Generate a self-contained, immutable download page using the signed release record."""
from pathlib import Path
from base64 import b64decode,b64encode
import os,sys,subprocess,json,hashlib
ROOT=Path(__file__).resolve().parent.parent
sys.path.insert(0,str(ROOT/'build'))
from prepare import WORK
from signing import identity
from cryptography.hazmat.primitives import hashes
from cryptography.hazmat.primitives.asymmetric import padding

out=Path(sys.argv[1]).resolve() if len(sys.argv)>1 else WORK
pub=out/'publish'
envelope=json.loads((pub/'latest.json').read_text())
body=b64decode(envelope['payload'],validate=True)
_,_,_,cert,fp=identity()
cert.public_key().verify(b64decode(envelope['signature'],validate=True),body,padding.PKCS1v15(),hashes.SHA256())
info=json.loads(body);apk=pub/('riyue-sub-'+info['versionName']+'.apk')
assert info['url']=='https://riyuexy.cc/sub-app/'+apk.name
assert info['bytes']==apk.stat().st_size and info['sha256']==hashlib.sha256(apk.read_bytes()).hexdigest()
qr=subprocess.check_output(['node','-e',"require('qrcode').toDataURL('https://riyuexy.cc/sub-app/',{margin:3,width:400,errorCorrectionLevel:'M'}).then(x=>process.stdout.write(x))"],cwd=out/'frontend').decode()
page=(ROOT/'release/download.html').read_text(encoding='utf8')
for name,value in dict(LOGO='data:image/png;base64,'+b64encode((ROOT/'android/res/mipmap-xxxhdpi/ic_launcher.png').read_bytes()).decode(),QR=qr,VERSION=info['versionName'],SIZE='%.2f'%(info['bytes']/1048576),FILENAME=apk.name,SHA=info['sha256'],CERT=fp).items():page=page.replace('__'+name+'__',value)
assert 'data:image/png;base64' in qr and '__' not in page
(pub/'index.html').write_text(page,encoding='utf-8',newline='\n')
print({f.name:f.stat().st_size for f in pub.iterdir()})
