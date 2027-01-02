package cc.riyuexy.subadmin;

import android.app.*;
import android.content.*;
import android.graphics.*;
import android.net.Uri;
import android.os.*;
import android.view.*;
import android.webkit.*;
import android.widget.*;
import java.io.*;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.*;
import org.json.*;

public final class MainActivity extends Activity {
    private static final int FILE_REQUEST = 7;
    private WebView page;
    private SessionVault vault;
    private UpdateManager updates;
    private WorkbookSave workbook;
    private WebMessagePort port;
    private ValueCallback<Uri[]> upload;
    private final ExecutorService storage = Executors.newSingleThreadExecutor();
    private FrameLayout container;
    private int generation;
    private boolean initialized, ready;
    private String pageSource;
    private static final String POLICY = "default-src 'self'; " +
        "script-src 'self' https://challenges.cloudflare.com 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
        "img-src 'self' data: blob: https:; font-src 'self' data:; media-src 'self' blob:; " +
        "connect-src 'self' https://challenges.cloudflare.com; " +
        "frame-src 'self' blob: https://challenges.cloudflare.com; " +
        "worker-src 'self' blob:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'";

    @Override protected void onCreate(Bundle bundle){
        super.onCreate(bundle);
        vault=new SessionVault(this);
        updates=new UpdateManager(this);
        workbook=new WorkbookSave(this,storage,(id,status)->{
            try {reply(new JSONObject().put("type","workbook").put("id",id).put("status",status));}
            catch(JSONException ignored) { workbook.clear(); }
        });
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        container=new FrameLayout(this);
        container.setBackgroundColor(Color.WHITE);
        setContentView(container);
        if(Build.VERSION.SDK_INT>=30){
            getWindow().setDecorFitsSystemWindows(false);
            container.setOnApplyWindowInsetsListener((v,insets)->{
                Insets edge=insets.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.ime());
                v.setPadding(edge.left,edge.top,edge.right,edge.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        try(InputStream src=getAssets().open("web/index.html")){
            ByteArrayOutputStream bytes=new ByteArrayOutputStream();
            byte[] buf=new byte[8192]; int n;
            while((n=src.read(buf))!=-1)bytes.write(buf,0,n);
            pageSource=new String(bytes.toByteArray(),StandardCharsets.UTF_8).replace("<head>","<head><meta name=\"riyue-android\" content=\"1\">");
        }catch(IOException e){fail("缺少应用资源，请重新安装完整安装包。");return;}
        createPage();
    }
    private void createPage(){
        if(isFinishing()||isDestroyed())return;
        if(page!=null){container.removeView(page);page.destroy();page=null;}
        container.removeAllViews();
        try { page=new WebView(this); } catch(RuntimeException e){fail("无法启动网页组件，请更新系统 WebView 后重试。");return;}
        WebSettings settings=page.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setCacheMode(WebSettings.LOAD_NO_CACHE);
        settings.setAllowContentAccess(false);
        settings.setAllowFileAccess(false);
        settings.setAllowFileAccessFromFileURLs(false);
        settings.setAllowUniversalAccessFromFileURLs(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        settings.setJavaScriptCanOpenWindowsAutomatically(false);
        settings.setSupportMultipleWindows(false);
        settings.setMediaPlaybackRequiresUserGesture(true);
        settings.setSafeBrowsingEnabled(true);
        CookieManager.getInstance().setAcceptCookie(true);
        CookieManager.getInstance().setAcceptThirdPartyCookies(page,false);
        page.setWebViewClient(new Client());
        page.setWebChromeClient(new WebChromeClient(){
            @Override public boolean onShowFileChooser(WebView view,ValueCallback<Uri[]> cb,FileChooserParams params){
                if(!trusted()||!ready)return false;
                if(upload!=null)upload.onReceiveValue(null);
                upload=cb;
                Intent pick=new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*");
                pick.putExtra(Intent.EXTRA_ALLOW_MULTIPLE,params.getMode()==FileChooserParams.MODE_OPEN_MULTIPLE);
                try{startActivityForResult(pick,FILE_REQUEST);}catch(ActivityNotFoundException e){upload=null;cb.onReceiveValue(null);}
                return true;
            }
        });
        container.addView(page,new FrameLayout.LayoutParams(-1,-1));
        page.loadUrl(SitePolicy.HOME);
    }
    private boolean trusted(){return page!=null && SitePolicy.document(SitePolicy.parse(page.getUrl()));}
    private static WebResourceResponse blocked(){
        return new WebResourceResponse("text/plain","utf-8",403,"Forbidden",Collections.emptyMap(),new ByteArrayInputStream(new byte[0]));
    }
    private static String mime(String path){
        if(path.endsWith(".js"))return "text/javascript";
        if(path.endsWith(".css"))return "text/css";
        if(path.endsWith(".svg"))return "image/svg+xml";
        if(path.endsWith(".wasm"))return "application/wasm";
        if(path.endsWith(".webmanifest"))return "application/manifest+json";
        String type=MimeTypeMap.getSingleton().getMimeTypeFromExtension(MimeTypeMap.getFileExtensionFromUrl(path));
        return type==null?"application/octet-stream":type;
    }
    private final class Client extends WebViewClient {
        @Override public WebResourceResponse shouldInterceptRequest(WebView view,WebResourceRequest request){
            URI u=SitePolicy.parse(request.getUrl().toString());
            if(u==null)return blocked();
            if(request.isForMainFrame()){
                if(!SitePolicy.document(u)||!"GET".equals(request.getMethod()))return blocked();
                Map<String,String> headers=new HashMap<>();
                headers.put("Cache-Control","no-store");
                headers.put("Content-Security-Policy",POLICY);
                headers.put("Referrer-Policy","strict-origin");
                headers.put("X-Content-Type-Options","nosniff");
                return new WebResourceResponse("text/html","utf-8",200,"OK",headers,
                        new ByteArrayInputStream(pageSource.getBytes(StandardCharsets.UTF_8)));
            }
            if(SitePolicy.sameOrigin(u)){
                String path=u.getRawPath();
                if(SitePolicy.asset(path)){
                    try {return new WebResourceResponse(mime(path),null,getAssets().open("web"+path));}
                    catch(IOException missing){return blocked();}
                }
                if(path.startsWith("/assets/"))return blocked();
                return null; // HTTPS requests, cookies, streaming and captcha all use the system network stack.
            }
            return "https".equalsIgnoreCase(u.getScheme())?null:blocked();
        }
        @Override public boolean shouldOverrideUrlLoading(WebView view,WebResourceRequest request){
            URI u=SitePolicy.parse(request.getUrl().toString());
            if(!request.isForMainFrame())return u==null||!("https".equals(u.getScheme())||"about".equals(u.getScheme())||"blob".equals(u.getScheme()));
            if(SitePolicy.document(u))return false;
            if(request.hasGesture()&&u!=null&&"https".equals(u.getScheme())&&u.getHost()!=null&&u.getRawUserInfo()==null){
                new AlertDialog.Builder(MainActivity.this).setTitle("在浏览器中打开")
                    .setMessage(u.getHost()).setNegativeButton("取消",null).setPositiveButton("打开",(d,w)->{
                       try{startActivity(new Intent(Intent.ACTION_VIEW,request.getUrl()).addCategory(Intent.CATEGORY_BROWSABLE));}
                       catch(ActivityNotFoundException ex){notice("未找到浏览器");}
                    }).show();
            }
            return true;
        }
        @Override public void onPageStarted(WebView view,String url,Bitmap favicon){
            disconnect();
            final int current=generation;
            view.postDelayed(()->{if(view==page&&!ready&&generation==current&&!isFinishing())fail("页面加载超时，请检查网络和系统 WebView 后重试。");},45000);
        }
        @Override public void onPageFinished(WebView view,String url){
            if(view!=page||initialized||!trusted()||!SitePolicy.document(SitePolicy.parse(url)))return;
            initialized=true;
            final int current=generation;
            WebMessagePort[] pair=view.createWebMessageChannel();
            port=pair[0];
            port.setWebMessageCallback(new WebMessagePort.WebMessageCallback(){
                @Override public void onMessage(WebMessagePort channel,WebMessage event){
                    if(current!=generation||channel!=port||!trusted())return;
                    try{handleMessage(new JSONObject(event.getData()));}catch(Exception ignored){/* ignored malformed events */}
                }
            });
            view.postWebMessage(new WebMessage("riyue.control.v1",new WebMessagePort[]{pair[1]}),Uri.parse(SitePolicy.ORIGIN));
        }
        @Override public boolean onRenderProcessGone(WebView view,RenderProcessGoneDetail detail){
            disconnect();container.removeView(view);view.destroy();page=null;fail("网页组件已停止，请重新载入。");return true;
        }
    }
    private void disconnect(){
        generation++;initialized=false;ready=false;
        if(workbook!=null)workbook.clear();
        if(port!=null){port.close();port=null;}
        if(upload!=null){upload.onReceiveValue(null);upload=null;}
    }
    private void handleMessage(JSONObject json) throws Exception {
        final int current=generation;
        switch(json.getString("action")){
            case "bootstrap":
                storage.execute(()->{
                    String session=vault.load();
                    runOnUiThread(()->{
                        if(current!=generation||!trusted())return;
                        try{reply(new JSONObject().put("type","bootstrap").put("session",new JSONObject(session))
                                .put("version",getPackageManager().getPackageInfo(getPackageName(),0).versionName));}
                        catch(Exception e){fail("本地状态无法恢复，请重试。");}
                    });
                });break;
            case "ready":ready=true;break;
            case "session":
                JSONObject values=json.optJSONObject("values");
                if(values==null){storage.execute(vault::clear);break;}
                JSONObject keep=new JSONObject();
                for(String field:new String[]{"auth_token","refresh_token","token_expires_at","auth_user"}){
                    String value=values.optString(field,"");
                    if(!value.isEmpty())keep.put(field,value);
                }
                if(!keep.has("auth_token")||!keep.has("auth_user"))return;
                final String encoded=keep.toString();
                storage.execute(()->{if(!vault.save(encoded))runOnUiThread(()->notice("会话仅在本次打开期间有效"));});break;
            case "theme":
                boolean dark=json.optBoolean("dark");
                int color=dark?0xff0f172a:Color.WHITE;
                container.setBackgroundColor(color);
                getWindow().setStatusBarColor(color);getWindow().setNavigationBarColor(color);
                if(Build.VERSION.SDK_INT>=30){
                    int mask=WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS|WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                    WindowInsetsController controller=getWindow().getInsetsController();
                    if(controller!=null)controller.setSystemBarsAppearance(dark?0:mask,mask);
                }else getWindow().getDecorView().setSystemUiVisibility(dark?0:View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR|View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR);
                break;
            case "chooseWorkbook":
                if(ready && "/admin/usage".equals(SitePolicy.parse(page.getUrl()).getPath()))workbook.choose(json);
                break;
            case "writeWorkbook": if(ready)workbook.write(json);break;
            case "closeWorkbook": workbook.cancel(json.optLong("id"));break;
            case "update": if(ready)updates.open();break;
            case "close": if(ready)moveTaskToBack(true);break;
        }
    }
    private void reply(JSONObject data){
        if(port!=null&&trusted())port.postMessage(new WebMessage(data.toString()));
    }
    void notice(String text){if(!isFinishing()&&!isDestroyed())Toast.makeText(this,text,Toast.LENGTH_LONG).show();}
    private void fail(String message){
        if(isFinishing()||isDestroyed())return;
        new AlertDialog.Builder(this).setTitle("日月 Sub").setMessage(message).setCancelable(false)
                .setPositiveButton("重试",(d,w)->{disconnect();createPage();})
                .setNeutralButton("更新应用",(d,w)->updates.open())
                .setNegativeButton("退出",(d,w)->finish()).show();
    }
    @Override public void onBackPressed(){
        if(!trusted()||!ready){finish();return;}
        page.evaluateJavascript("window.riyueBack ? window.riyueBack() : false",r->{
            if(!"true".equals(r)) { if(page!=null&&page.canGoBack())page.goBack();else moveTaskToBack(true); }
        });
    }
    @Override public void onActivityResult(int code,int result,Intent data){
        super.onActivityResult(code,result,data);
        if(code==WorkbookSave.PICK){
            if(!trusted())workbook.clear();
            workbook.picked(result,data);return;
        }
        if(code==FILE_REQUEST&&upload!=null){
            ValueCallback<Uri[]> cb=upload;upload=null;
            if(!trusted()||result!=RESULT_OK||data==null){cb.onReceiveValue(null);return;}
            List<Uri> uris=new ArrayList<>();
            if(data.getClipData()!=null)for(int i=0;i<data.getClipData().getItemCount();i++)uris.add(data.getClipData().getItemAt(i).getUri());
            else uris.add(data.getData());
            for(Uri uri:uris)if(uri==null||!"content".equals(uri.getScheme())||ApkProvider.URI.getAuthority().equals(uri.getAuthority())){cb.onReceiveValue(null);return;}
            cb.onReceiveValue(uris.toArray(new Uri[0]));
        }else updates.onActivityResult(code,result,data);
    }
    @Override protected void onPause(){if(page!=null)page.onPause();super.onPause();}
    @Override protected void onResume(){super.onResume();if(page!=null)page.onResume();}
    @Override protected void onDestroy(){
        disconnect();if(updates!=null)updates.close();storage.shutdown();
        if(page!=null){container.removeView(page);page.destroy();page=null;}
        super.onDestroy();
    }
}
