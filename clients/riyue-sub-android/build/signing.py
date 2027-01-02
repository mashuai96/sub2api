"""Persistent private identity outside the source tree. No signing material is logged."""
import os, secrets, datetime, hashlib, json, base64
from pathlib import Path
from cryptography.hazmat.primitives.asymmetric import rsa, padding
from cryptography.hazmat.primitives import hashes,serialization
from cryptography.hazmat.primitives.serialization import pkcs12
from cryptography import x509
from cryptography.x509.oid import NameOID

DEFAULT=Path(os.environ.get('RIYUE_ANDROID_KEYDIR',Path.home()/'.riyue-signing'/'subadmin'))

def identity(init=False,root=DEFAULT):
    from win32crypt import CryptProtectData,CryptUnprotectData
    p12=root/'release.p12';secret=root/'key.dpapi'
    if not p12.exists() and init:
        if secret.exists():raise RuntimeError('Existing signing record requires recovery')
        root.mkdir(parents=True,exist_ok=True)
        key=rsa.generate_private_key(public_exponent=65537,key_size=3072)
        now=datetime.datetime.now(datetime.timezone.utc)
        name=x509.Name([x509.NameAttribute(NameOID.COMMON_NAME,'Riyue Sub Android Release')])
        cert=(x509.CertificateBuilder().subject_name(name).issuer_name(name).public_key(key.public_key())
              .serial_number(x509.random_serial_number()).not_valid_before(now-datetime.timedelta(days=3))
              .not_valid_after(now+datetime.timedelta(days=365*35)).sign(key,hashes.SHA256()))
        password=secrets.token_urlsafe(36).encode('ascii')
        blob=pkcs12.serialize_key_and_certificates(b'riyue',key,cert,None,serialization.BestAvailableEncryption(password))
        with secret.open('xb') as handle:handle.write(CryptProtectData(password,'Riyue Android signing',None,None,None,0))
        with p12.open('xb') as handle:handle.write(blob)
    password=CryptUnprotectData(secret.read_bytes(),None,None,None,0)[1]
    key,cert,_=pkcs12.load_key_and_certificates(p12.read_bytes(),password)
    fingerprint=cert.fingerprint(hashes.SHA256()).hex()
    lock=Path(__file__).parent/'signer.sha256'
    if root==DEFAULT and lock.exists() and lock.read_text().strip()!=fingerprint:raise RuntimeError('Unrecognized signing identity')
    return p12,password,key,cert,fingerprint

def signed_release(apk,code,version,notes):
    _,_,key,_,_=identity()
    d={'package':'cc.riyuexy.subadmin','versionCode':code,'versionName':version,'minSdk':28,'bytes':apk.stat().st_size,
       'sha256':hashlib.sha256(apk.read_bytes()).hexdigest(),'url':'https://riyuexy.cc/sub-app/'+apk.name,'notes':notes}
    body=json.dumps(d,ensure_ascii=False,separators=(',',':')).encode()
    sig=key.sign(body,padding.PKCS1v15(),hashes.SHA256())
    out={k:base64.b64encode(v).decode() for k,v in [('payload',body),('signature',sig)]}
    (apk.parent/'latest.json').write_text(json.dumps(out,separators=(',',':')),encoding='ascii')
    return d

if __name__=='__main__':
    _,_,_,_,fingerprint=identity(True)
    lock=Path(__file__).parent/'signer.sha256'
    if not lock.exists():lock.write_text(fingerprint+'\n',encoding='ascii')
    print('Release certificate SHA-256:',fingerprint)
