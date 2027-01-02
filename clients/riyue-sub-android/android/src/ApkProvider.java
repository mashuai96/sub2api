package cc.riyuexy.subadmin;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import java.io.File;
import java.io.FileNotFoundException;

/** Exposes one verified APK to the Android installer via a temporary read grant. */
public final class ApkProvider extends ContentProvider {
    static final Uri URI = Uri.parse("content://cc.riyuexy.subadmin.install/release.apk");
    static final String TYPE = "application/vnd.android.package-archive";
    @Override public boolean onCreate(){ return true; }
    @Override public String getType(Uri uri){ return URI.equals(uri) ? TYPE : null; }
    private File file(){return new File(getContext().getCacheDir(),"release.apk");}
    @Override public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        if (!URI.equals(uri) || !"r".equals(mode)) throw new FileNotFoundException();
        return ParcelFileDescriptor.open(file(),ParcelFileDescriptor.MODE_READ_ONLY);
    }
    @Override public Cursor query(Uri uri,String[] projection,String selection,String[] args,String order) {
        if(!URI.equals(uri)) return null;
        String[] cols=projection==null?new String[]{OpenableColumns.DISPLAY_NAME,OpenableColumns.SIZE}:projection;
        MatrixCursor cursor=new MatrixCursor(cols);
        MatrixCursor.RowBuilder row=cursor.newRow();
        for(String col:cols) {
            if(OpenableColumns.DISPLAY_NAME.equals(col)) row.add("riyue-sub.apk");
            else if(OpenableColumns.SIZE.equals(col)) row.add(file().length());
            else row.add(null);
        }
        return cursor;
    }
    @Override public Uri insert(Uri uri,ContentValues values){throw new UnsupportedOperationException();}
    @Override public int delete(Uri uri,String selection,String[] args){throw new UnsupportedOperationException();}
    @Override public int update(Uri uri,ContentValues values,String selection,String[] args){throw new UnsupportedOperationException();}
}
