package cc.riyuexy.subadmin;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.util.Base64;
import java.io.IOException;
import java.io.OutputStream;
import java.util.concurrent.Executor;
import org.json.JSONObject;

/** A single XLSX export to a user-selected document. No filesystem paths or storage permission. */
final class WorkbookSave {
    static final int PICK = 57;
    interface Listener { void answer(long id, String status); }
    private final Activity owner;
    private final Executor worker;
    private final Listener listener;
    private Job active;
    private boolean picking;

    private static final class Job {
        final long id;
        final int size;
        int written;
        boolean busy;
        Uri destination;
        OutputStream stream; // worker only
        Job(long id, int size) { this.id=id; this.size=size; }
        void close() throws IOException {
            OutputStream out=stream;
            stream=null;
            if(out!=null) out.close();
        }
    }
    WorkbookSave(Activity owner, Executor worker, Listener listener) {
        this.owner=owner; this.worker=worker; this.listener=listener;
    }
    void choose(JSONObject request) {
        long id=request.optLong("id");
        int size=request.optInt("size");
        if(active!=null || picking || id<=0 || size<4 || size>32*1024*1024) {
            listener.answer(id,"error"); return;
        }
        active=new Job(id,size);
        String name=request.optString("name").replaceAll("[^A-Za-z0-9_.-]","-");
        if(!name.startsWith("usage_") || name.length()>128 || !name.endsWith(".xlsx")) name="usage.xlsx";
        Intent pick=new Intent(Intent.ACTION_CREATE_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE)
            .setType("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
            .putExtra(Intent.EXTRA_TITLE,name);
        picking=true;
        try { owner.startActivityForResult(pick,PICK); }
        catch(RuntimeException failed) { picking=false; finish(active,"error"); }
    }
    void picked(int result, Intent data) {
        picking=false;
        Job j=active;
        if(j==null) return;
        if(result!=Activity.RESULT_OK) { finish(j,"cancelled");return; }
        Uri uri=data==null ? null : data.getData();
        if(uri==null || !"content".equals(uri.getScheme()) || ApkProvider.URI.getAuthority().equals(uri.getAuthority())) {
            finish(j,"error");return;
        }
        j.destination=uri;
        listener.answer(j.id,"ready");
    }
    void write(JSONObject msg) {
        Job j=active;
        if(j==null || j.id!=msg.optLong("id"))return;
        String raw=msg.optString("chunk");
        if(j.busy || j.destination==null || raw.length()>65536 || msg.optInt("offset",-1)!=j.written) {
            finish(j,"error");return;
        }
        j.busy=true;
        worker.execute(()->{
            try {
                byte[] bytes=Base64.decode(raw,Base64.NO_WRAP);
                if(bytes.length==0 || bytes.length>j.size-j.written)throw new IOException();
                if(j.stream==null) {
                    if(bytes.length<4 || bytes[0]!=80 || bytes[1]!=75 || bytes[2]!=3 || bytes[3]!=4)throw new IOException();
                    j.stream=owner.getContentResolver().openOutputStream(j.destination,"wt");
                    if(j.stream==null) throw new IOException();
                }
                j.stream.write(bytes);
                boolean last=j.written+bytes.length==j.size;
                if(last)j.close();
                owner.runOnUiThread(()->{
                    if(active!=j)return;
                    j.busy=false;
                    j.written+=bytes.length;
                    if(last)finish(j,"saved"); else listener.answer(j.id,"ready");
                });
            } catch(IOException | RuntimeException e) { owner.runOnUiThread(()->finish(j,"error")); }
        });
    }
    private void finish(Job j,String status) {
        if(j!=active)return;
        clear();
        listener.answer(j.id,status);
    }
    void cancel(long id) { if(active!=null && active.id==id)clear(); }
    void clear() {
        Job j=active; active=null;
        if(j!=null)worker.execute(()->{try{j.close();}catch(IOException ignored){}});
    }
}
