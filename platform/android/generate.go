//go:build ignore

package main

import "github.com/golang-gui/goui/internal/nativegen"

func main() {
	nativegen.Main("platform/android", map[string]string{
		"java/org/golanggui/platform/ClipboardProvider.java": clipboardProvider,
		"java/org/golanggui/platform/GOUIActivity.java": `package org.golanggui.platform;

import android.app.Activity;
import android.content.Context;
import android.content.res.Configuration;
import android.graphics.PixelFormat;
import android.os.Build;
import android.os.Bundle;
import android.view.InputDevice;
import android.view.MotionEvent;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.WindowInsets;

// The Activity owns one view. The native application can outlive both.
public final class GOUIActivity extends Activity {
    static { System.loadLibrary("goui"); }

    private long token;
    private native long nativeCreate(SurfaceView view, int sdk, int density);
    private static native void nativeStarted(long token, boolean started);
    private static native void nativeFocus(long token, boolean focused);
    private static native void nativeDensity(long token, int dpi);
    private static native void nativeDestroy(long token);
    private static native void nativeInsets(long token);
    private static native void nativeSurface(long token, Surface surface);
    private static native void nativeRedraw(long token);
    private static native boolean nativeTouch(long token, MotionEvent event, long nanos);

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        GOUIView content = new GOUIView(this);
        token = nativeCreate(content, Build.VERSION.SDK_INT, getResources().getDisplayMetrics().densityDpi);
        setContentView(content);
        content.requestFocus();
    }

    @Override protected void onStart() {
        super.onStart();
        nativeStarted(token, true);
    }

    @Override protected void onStop() {
        nativeStarted(token, false);
        super.onStop();
    }

    @Override protected void onDestroy() {
        long old = token;
        token = 0;
        nativeDestroy(old);
        super.onDestroy();
    }

    @Override public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (token != 0) nativeFocus(token, focused);
    }

    @Override public void onConfigurationChanged(Configuration configuration) {
        super.onConfigurationChanged(configuration);
        if (token != 0) nativeDensity(token, configuration.densityDpi);
    }

    private final class GOUIView extends SurfaceView implements SurfaceHolder.Callback2 {
        GOUIView(Context context) {
            super(context);
            setFocusableInTouchMode(true);
            getHolder().setFormat(PixelFormat.RGBX_8888);
            getHolder().addCallback(this);
        }

        // surfaceChanged always follows creation and provides the sized target.
        @Override public void surfaceCreated(SurfaceHolder holder) {}

        @Override public void surfaceChanged(SurfaceHolder holder, int format, int width, int height) {
            nativeSurface(token, holder.getSurface());
        }

        @Override public void surfaceRedrawNeeded(SurfaceHolder holder) {
            nativeRedraw(token);
        }

        @Override public void surfaceDestroyed(SurfaceHolder holder) {
            nativeSurface(token, null);
        }

        @Override protected void onLayout(boolean changed, int left, int top, int right, int bottom) {
            super.onLayout(changed, left, top, right, bottom);
            if (changed && token != 0) nativeInsets(token);
        }

        @Override public WindowInsets onApplyWindowInsets(WindowInsets insets) {
            if (token != 0) nativeInsets(token);
            return super.onApplyWindowInsets(insets);
        }

        @Override public boolean onTouchEvent(MotionEvent event) {
            if (token != 0 && event.isFromSource(InputDevice.SOURCE_TOUCHSCREEN)) {
                long nanos = Build.VERSION.SDK_INT >= 34
                    ? event.getEventTimeNanos() : event.getEventTime() * 1000000L;
                if (nativeTouch(token, event, nanos)) return true;
            }
            return super.onTouchEvent(event);
        }
    }
}
`,
	})
}

const clipboardProvider = `package org.golanggui.platform;

import android.content.ClipDescription;
import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.res.AssetFileDescriptor;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.Bundle;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileNotFoundException;
import java.io.FileReader;
import java.io.IOException;
import java.util.ArrayList;
import java.util.List;

// Android can instantiate this provider without creating an Activity.
// No native library or application event loop is needed to serve an offer.
public final class ClipboardProvider extends ContentProvider {
    private static final long LIFETIME = 24L * 60 * 60 * 1000;

    @Override public boolean onCreate() { return true; }

    private File directory(Uri uri) {
        String path = uri.getEncodedPath();
        if (!"content".equals(uri.getScheme()) ||
                !(getContext().getPackageName() + ".goui.clipboard").equals(uri.getAuthority()) ||
                path == null || !path.matches("/v1/[0-9a-f]{32}") ||
                uri.getQuery() != null || uri.getFragment() != null) return null;
        File root = new File(getContext().getCacheDir(), "goui-clipboard-v1");
        File dir = new File(root, path.substring(4));
        if (System.currentTimeMillis() - dir.lastModified() >= LIFETIME) return null;
        return dir;
    }

    private static List<String> types(File dir) {
        List<String> result = new ArrayList<>();
        if (dir == null) return result;
        File file = new File(dir, "types");
        if (file.length() > 32 * 121) return result;
        try (BufferedReader in = new BufferedReader(new FileReader(file))) {
            String line;
            while ((line = in.readLine()) != null && result.size() < 32) result.add(line);
        } catch (IOException e) {
            result.clear();
        }
        return result;
    }

    @Override public String getType(Uri uri) {
        List<String> formats = types(directory(uri));
        return formats.isEmpty() ? null : formats.get(0);
    }

    @Override public String[] getStreamTypes(Uri uri, String filter) {
        List<String> matches = new ArrayList<>();
        for (String type : types(directory(uri))) {
            if (ClipDescription.compareMimeTypes(type, filter)) matches.add(type);
        }
        return matches.isEmpty() ? null : matches.toArray(new String[0]);
    }

    private static File select(File dir, String filter) throws FileNotFoundException {
        int i = 0;
        for (String type : types(dir)) {
            if (ClipDescription.compareMimeTypes(type, filter)) return new File(dir, Integer.toString(i));
            i++;
        }
        throw new FileNotFoundException("Unavailable clipboard format");
    }

    @Override public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        if (!"r".equals(mode)) throw new FileNotFoundException("Read-only clipboard");
        return ParcelFileDescriptor.open(select(directory(uri), "*/*"), ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override public AssetFileDescriptor openTypedAssetFile(Uri uri, String filter, Bundle opts)
            throws FileNotFoundException {
        File file = select(directory(uri), filter);
        return new AssetFileDescriptor(ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY),
                0, AssetFileDescriptor.UNKNOWN_LENGTH);
    }

    @Override public Cursor query(Uri uri, String[] projection, String selection, String[] args, String sort) {
        File file;
        try { file = select(directory(uri), "*/*"); }
        catch (FileNotFoundException e) { return null; }
        if (projection == null) projection = new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
        MatrixCursor cursor = new MatrixCursor(projection, 1);
        MatrixCursor.RowBuilder row = cursor.newRow();
        for (String column : projection) {
            if (OpenableColumns.SIZE.equals(column)) row.add(file.length());
            else if (OpenableColumns.DISPLAY_NAME.equals(column)) row.add("clipboard");
            else row.add(null);
        }
        return cursor;
    }

    @Override public Uri insert(Uri uri, ContentValues values) { throw new UnsupportedOperationException(); }
    @Override public int delete(Uri uri, String selection, String[] args) { throw new UnsupportedOperationException(); }
    @Override public int update(Uri uri, ContentValues values, String selection, String[] args) { throw new UnsupportedOperationException(); }
}
`
