package cc.riyuexy.subadmin;

import android.app.*;
import android.content.*;
import android.content.pm.*;
import android.net.Uri;
import android.provider.Settings;
import java.io.*;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.StandardCopyOption;
import java.security.MessageDigest;
import java.security.cert.CertificateFactory;
import java.util.*;
import java.util.concurrent.*;
import javax.net.ssl.HttpsURLConnection;
import org.json.JSONObject;

/** Installs only a new version of this application signed by the same publisher. */
final class UpdateManager {
    static final int PICK=40,GRANT=41;
    private static final long MAX=128*1024*1024;
    private final MainActivity app;
    private final ExecutorService worker=Executors.newSingleThreadExecutor();
    private final File dest,temp;
    private final PackageInfo current;
    private boolean busy;
    private ProgressDialog progress;
    private static final String MANIFEST=SitePolicy.ORIGIN+"/sub-app/latest.json";

    UpdateManager(MainActivity context){
        app=context;
        dest=new File(app.getCacheDir(),"release.apk");temp=new File(app.getCacheDir(),"release.part");
        try{current=app.getPackageManager().getPackageInfo(app.getPackageName(),PackageManager.GET_SIGNING_CERTIFICATES);}
        catch(PackageManager.NameNotFoundException impossible){throw new IllegalStateException(impossible);}
        temp.delete();
        if(dest.exists()&&System.currentTimeMillis()-dest.lastModified()>86400000L)dest.delete();
    }
    private boolean alive(){return !app.isFinishing()&&!app.isDestroyed();}
    void open(){
        if(!alive()||busy)return;
        new AlertDialog.Builder(app).setTitle("应用更新 · v"+current.versionName)
            .setItems(new String[]{"从手机选择 APK","检查在线更新"},(dialog,i)->{
                if(i==0){
                    Intent intent=new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                        .setType("*/*").putExtra(Intent.EXTRA_MIME_TYPES,new String[]{ApkProvider.TYPE,"application/octet-stream"});
                    try{app.startActivityForResult(intent,PICK);}catch(ActivityNotFoundException e){app.notice("请先启用系统文件管理器");}
                }else check();
            }).setNegativeButton("取消",null).show();
    }
    private static HttpsURLConnection connect(URI url) throws IOException {
        HttpsURLConnection c=(HttpsURLConnection)url.toURL().openConnection();
        c.setInstanceFollowRedirects(false);c.setUseCaches(false);c.setConnectTimeout(12000);c.setReadTimeout(25000);
        try{
            int status=c.getResponseCode();
            if(status!=200)throw new IOException("HTTP "+status);
            return c;
        }catch(IOException e){c.disconnect();throw e;}
    }
    private void waitFor(String label,boolean known){
        busy=true;progress=new ProgressDialog(app);progress.setMessage(label);progress.setCancelable(false);
        if(known){progress.setProgressStyle(ProgressDialog.STYLE_HORIZONTAL);progress.setMax(100);}
        progress.show();
    }
    private void end(){busy=false;if(progress!=null){progress.dismiss();progress=null;}}
    private void error(String msg){app.runOnUiThread(()->{end();if(alive())app.notice(msg);});}
    private byte[] signer(PackageInfo info) throws IOException {
        if(info.signingInfo==null)throw new IOException();
        android.content.pm.Signature[] signers=info.signingInfo.getApkContentsSigners();
        if(signers==null||signers.length!=1)throw new IOException();
        return signers[0].toByteArray();
    }
    private void check(){
        waitFor("正在检查应用版本…",false);
        worker.execute(()->{
            try{
                HttpsURLConnection c=connect(URI.create(MANIFEST));
                ByteArrayOutputStream out=new ByteArrayOutputStream();
                try(InputStream in=c.getInputStream()){
                    byte[] block=new byte[4096];int n;
                    while((n=in.read(block))!=-1){if(out.size()+n>65536)throw new IOException();out.write(block,0,n);}
                }finally{c.disconnect();}
                JSONObject envelope=new JSONObject(out.toString("UTF-8"));
                byte[] bytes=android.util.Base64.decode(envelope.getString("payload"),android.util.Base64.DEFAULT);
                java.security.Signature verify=java.security.Signature.getInstance("SHA256withRSA");
                verify.initVerify(CertificateFactory.getInstance("X.509").generateCertificate(new ByteArrayInputStream(signer(current))));
                verify.update(bytes);
                if(!verify.verify(android.util.Base64.decode(envelope.getString("signature"),android.util.Base64.DEFAULT)))throw new SecurityException();
                JSONObject data=new JSONObject(new String(bytes,StandardCharsets.UTF_8));
                URI uri=URI.create(data.getString("url"));
                if(!app.getPackageName().equals(data.getString("package"))||!SitePolicy.updateUrl(uri)||data.getLong("bytes")<1||data.getLong("bytes")>MAX)throw new SecurityException();
                app.runOnUiThread(()->{
                    end();if(!alive())return;
                    if(data.optLong("versionCode")<=current.getLongVersionCode()){app.notice("已是最新发布版本");return;}
                    if(data.optInt("minSdk")>android.os.Build.VERSION.SDK_INT){app.notice("当前系统版本不支持此更新");return;}
                    new AlertDialog.Builder(app).setTitle("可更新到 v"+data.optString("versionName"))
                        .setMessage(data.optString("notes")+String.format(Locale.CHINA,"\n\n安装包 %.1f MB",data.optLong("bytes")/1048576d))
                        .setPositiveButton("下载",(d,w)->stage(null,data)).setNegativeButton("稍后",null).show();
                });
            }catch(SecurityException e){error("更新清单校验失败，已停止下载");}
            catch(Exception e){error("未取得有效更新清单，请稍后重试或选择本地 APK");}
        });
    }
    private PackageInfo verified(File file) throws Exception {
        PackageInfo info=app.getPackageManager().getPackageArchiveInfo(file.getAbsolutePath(),PackageManager.GET_SIGNING_CERTIFICATES);
        if(info==null||!app.getPackageName().equals(info.packageName)||!Arrays.equals(signer(info),signer(current)))throw new SecurityException();
        if(info.applicationInfo==null||info.applicationInfo.minSdkVersion>android.os.Build.VERSION.SDK_INT||
           (info.applicationInfo.flags&ApplicationInfo.FLAG_DEBUGGABLE)!=0)throw new SecurityException();
        return info;
    }
    private void stage(Uri source,JSONObject data){
        if(!alive()||busy)return;
        waitFor(source==null?"正在下载并验证更新…":"正在验证安装包…",data!=null);
        worker.execute(()->{
            HttpsURLConnection connection=null;
            try{
                if(data!=null)connection=connect(URI.create(data.getString("url")));
                MessageDigest md=MessageDigest.getInstance("SHA-256");
                long received=0;int old=-1;
                try(InputStream in=connection==null?app.getContentResolver().openInputStream(source):connection.getInputStream();
                    FileOutputStream out=new FileOutputStream(temp)){
                    if(in==null)throw new IOException();
                    int n;byte[] buf=new byte[64*1024];
                    while((n=in.read(buf))!=-1){
                        if(Thread.currentThread().isInterrupted())throw new InterruptedIOException();
                        received+=n;if(received>MAX)throw new IOException();
                        out.write(buf,0,n);md.update(buf,0,n);
                        if(data!=null){int percent=(int)(received*100/data.getLong("bytes"));
                            if(percent!=old){old=percent;app.runOnUiThread(()->{if(progress!=null)progress.setProgress(percent);});}}
                    }
                    out.getFD().sync();
                }
                if(data!=null){
                    StringBuilder digest=new StringBuilder();for(byte b:md.digest())digest.append(String.format(Locale.ROOT,"%02x",b&255));
                    if(data.getLong("bytes")!=received||!digest.toString().equals(data.getString("sha256")))throw new SecurityException();
                }
                PackageInfo info=verified(temp);
                if(info.getLongVersionCode()<=current.getLongVersionCode()){error("请选择比当前版本更新的安装包");return;}
                if(data!=null&&info.getLongVersionCode()!=data.getLong("versionCode"))throw new SecurityException();
                Files.move(temp.toPath(),dest.toPath(),StandardCopyOption.REPLACE_EXISTING,StandardCopyOption.ATOMIC_MOVE);
                app.runOnUiThread(()->{
                    end();if(!alive())return;
                    new AlertDialog.Builder(app).setTitle("安装日月 Sub v"+info.versionName)
                        .setMessage("包名与签名匹配。下一步由安卓系统确认安装。")
                        .setPositiveButton("继续安装",(d,w)->install(false)).setNegativeButton("取消",null).show();
                });
            }catch(SecurityException e){error("文件、签名或应用标识不符合要求，已取消更新");}
            catch(Exception e){error("无法读取或验证安装包，请检查文件、网络和可用空间");}
            finally{if(connection!=null)connection.disconnect();temp.delete();}
        });
    }
    private void install(boolean returned){
        try{
            if(!app.getPackageManager().canRequestPackageInstalls()){
                if(returned){app.notice("未允许安装，当前版本继续可用");return;}
                app.startActivityForResult(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,Uri.parse("package:"+app.getPackageName())),GRANT);
                return;
            }
            if(!dest.isFile()){app.notice("请重新选择安装包");return;}
            app.startActivity(new Intent(Intent.ACTION_VIEW).setDataAndType(ApkProvider.URI,ApkProvider.TYPE)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
        }catch(RuntimeException e){app.notice("系统没有可用的安装程序，请用系统文件管理器安装");}
    }
    void onActivityResult(int request,int result,Intent data){
        if(request==GRANT)install(true);
        if(request==PICK&&result==Activity.RESULT_OK&&data!=null&&data.getData()!=null&&"content".equals(data.getData().getScheme()))stage(data.getData(),null);
    }
    void close(){worker.shutdownNow();end();}
}
