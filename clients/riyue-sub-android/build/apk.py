"""Package a locally compiled, immutable Vue client with Android Build Tools 35."""
import argparse, pathlib, json, os, subprocess, zipfile, re, hashlib, shutil, xml.etree.ElementTree as ET
from prepare import ROOT,WORK
from signing import identity,signed_release
P=pathlib.Path
run=lambda *a,**opts:subprocess.run([str(x) for x in a],check=True,**opts)

def package():
    parser=argparse.ArgumentParser()
    parser.add_argument('--stage',type=P,default=WORK)
    parser.add_argument('--previous',action='store_true')
    parser.add_argument('--qa',action='store_true')
    parser.add_argument('--diagnostic',action='store_true')
    args=parser.parse_args()
    stage=args.stage.resolve();dist=stage/'dist'
    mode='diagnostic' if args.diagnostic else 'qa' if args.qa else 'previous' if args.previous else 'release'
    staging=stage/('android-'+mode);staging.mkdir(parents=True,exist_ok=True)
    out=stage/('publish' if mode=='release' else mode);out.mkdir(exist_ok=True)
    tools=P(os.environ['RIYUE_BUILD_TOOLS']);jdk=P(os.environ['RIYUE_JDK'])/'bin';jar=P(os.environ['RIYUE_ANDROID_JAR'])
    aapt=tools/'aapt2.exe';java=jdk/'java.exe';signer=tools/'lib/apksigner.jar'
    manifest=(ROOT/'android/AndroidManifest.xml').read_text(encoding='utf-8')
    if args.previous:manifest=manifest.replace('10002','10001').replace('1.0.2','1.0.1')
    if args.qa or args.diagnostic:manifest=manifest.replace('cc.riyuexy.subadmin','cc.riyuexy.subadmin.qa').replace('android:allowBackup','android:debuggable="true" android:allowBackup')
    (staging/'AndroidManifest.xml').write_text(manifest,encoding='utf-8')
    attr=ET.fromstring(manifest).attrib
    version=attr['{http://schemas.android.com/apk/res/android}versionName'];code=int(attr['{http://schemas.android.com/apk/res/android}versionCode'])
    target=out/('riyue-sub-'+version+'.apk')
    source=ROOT/'android/src'
    generated=staging/'src';generated.mkdir(exist_ok=True)
    for file in source.glob('*.java'):
        text=file.read_text(encoding='utf-8')
        if args.qa or args.diagnostic:
            text=text.replace('cc.riyuexy.subadmin','cc.riyuexy.subadmin.qa')
            if file.name=='MainActivity.java':
                text=text.replace('getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);','WebView.setWebContentsDebuggingEnabled(true);')
            if args.diagnostic and file.name=='MainActivity.java':
                text=text.replace('    private final class Client extends WebViewClient {','''    private final class Client extends WebViewClient {
        @Override public void onReceivedError(WebView v, WebResourceRequest req, WebResourceError err){android.util.Log.w("SubCheck", "load "+req.getUrl().getHost()+" "+req.getUrl().getPath()+" "+err.getErrorCode()+" "+err.getDescription());}
        @Override public void onReceivedSslError(WebView v,SslErrorHandler h,android.net.http.SslError err){h.cancel();android.util.Log.w("SubCheck", "tls "+err.getPrimaryError());}
        @Override public void onReceivedHttpError(WebView v,WebResourceRequest req,WebResourceResponse r){android.util.Log.w("SubCheck", "http "+req.getUrl().getPath()+" "+r.getStatusCode()+" type="+r.getMimeType()+" headers="+r.getResponseHeaders().keySet()+" reason="+r.getReasonPhrase());}
''')
            if args.qa and file.name=='MainActivity.java':
                text=text.replace('if(SitePolicy.sameOrigin(u)){','if(SitePolicy.sameOrigin(u)&&u.getRawPath().startsWith("/api/"))return Fixture.response(u, request);\n            if(SitePolicy.sameOrigin(u)){')
                text=text.replace('return "https".equalsIgnoreCase(u.getScheme())?null:blocked();','return blocked();')
                text=text.replace('return null; // HTTPS requests','return blocked(); // HTTPS requests')
        (generated/file.name).write_text(text,encoding='utf-8')
    if args.qa:shutil.copyfile(ROOT/'qa/Fixture.java',generated/'Fixture.java')
    classes=staging/'classes';classes.mkdir(exist_ok=True)
    run(jdk/'javac.exe','-encoding','UTF-8','-source','8','-target','8','-bootclasspath',str(tools/'core-lambda-stubs.jar')+os.pathsep+str(jar),'-classpath',jar,'-d',classes,*generated.glob('*.java'))
    classjar=staging/'app.jar'
    run(jdk/'jar.exe','cf',classjar,'-C',classes,'.')
    run(java,'-cp',tools/'lib/d8.jar','com.android.tools.r8.D8','--release','--min-api','28','--lib',jar,'--output',staging,classjar)
    run(aapt,'compile','--dir',ROOT/'android/res','-o',staging/'compiled.zip')
    raw=staging/'base.apk'
    run(aapt,'link','-o',raw,'-I',jar,'--manifest',staging/'AndroidManifest.xml','--min-sdk-version','28','--target-sdk-version','35',staging/'compiled.zip')
    assert (dist/'index.html').exists() and (dist/'mobile-icons.js').exists()
    with zipfile.ZipFile(raw,'a',compression=zipfile.ZIP_DEFLATED,compresslevel=9) as z:
        z.write(staging/'classes.dex','classes.dex')
        for f in sorted(dist.rglob('*')):
            if not f.is_file():continue
            rel=f.relative_to(dist).as_posix()
            assert rel in ['index.html','mobile-icons.js','logo.svg','manifest.webmanifest'] or re.fullmatch(r'assets/[a-zA-Z0-9_-][a-zA-Z0-9._-]*\.(js|css|svg|png|webp|ico|woff2?|ttf|wasm|jpg|jpeg|gif)',rel),rel
            z.write(f,'assets/web/'+rel)
    aligned=staging/'aligned.apk'
    run(tools/'zipalign.exe','-p','-f','4',raw,aligned)
    if args.qa or args.diagnostic:keyfile,password,_,_,fp=identity(True,stage/'qa-key')
    else:keyfile,password,_,_,fp=identity()
    run(java,'-jar',signer,'sign','--ks',keyfile,'--ks-key-alias','riyue','--ks-pass','env:LOCAL_APK_PASSWORD','--key-pass','env:LOCAL_APK_PASSWORD',
        '--v1-signing-enabled','false','--v2-signing-enabled','true','--v3-signing-enabled','true','--v4-signing-enabled','false','--out',target,aligned,
        env={**os.environ,'LOCAL_APK_PASSWORD':password.decode()})
    result=run(java,'-jar',signer,'verify','--verbose','--print-certs',target,capture_output=True,text=True)
    assert fp in result.stdout and 'Verified using v3 scheme (APK Signature Scheme v3): true' in result.stdout
    (staging/'signer.txt').write_text(result.stdout)
    run(tools/'zipalign.exe','-c','4',target)
    print('Verified',target,target.stat().st_size,hashlib.sha256(target.read_bytes()).hexdigest())
    if mode=='release':
        print(json.dumps(signed_release(target,code,version,'首页、用户、订单、使用记录、渠道状态和鹈鹕测智直接打开 Sub 原版。账号保留简表、调度和完整编辑。'),ensure_ascii=False))
if __name__=='__main__':package()
