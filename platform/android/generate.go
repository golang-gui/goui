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
import android.graphics.Color;
import android.graphics.PixelFormat;
import android.os.Build;
import android.os.Bundle;
import android.view.InputDevice;
import android.view.KeyCharacterMap;
import android.view.KeyEvent;
import android.view.inputmethod.*;
import android.text.InputType;
import android.text.TextUtils;
import android.graphics.Matrix;
import android.graphics.Rect;
import android.view.MotionEvent;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import java.util.Collections;
import java.util.Set;
import java.util.WeakHashMap;

// The Activity owns one view. The native application can outlive both.
public final class GOUIActivity extends Activity {
    static { System.loadLibrary("goui"); }

    private long token;
    private native long nativeCreate(SurfaceView view, int sdk, int density);
    private static native boolean nativeKey(long token, int device, int code, int meta, int base, int repeat, boolean down);
    private static native int[] nativeIMState(long token,long id);
    private static native String nativeIMText(long token,long id,int start,int end);
    private static native boolean nativeIMEdit(long token,long id,int op,int a,int b,String text);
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
        layoutEdgeToEdge();
    }

    // The surface draws behind system bars. Root insets remain available
    // to Go for content placement, including after a split-screen resize.
    @SuppressWarnings("deprecation")
    private void layoutEdgeToEdge() {
        Window window = getWindow();
        if (Build.VERSION.SDK_INT >= 30) window.setDecorFitsSystemWindows(false);

        // Even with decor fitting disabled, Android 15 split-screen can
        // inset the content unless layout behind the bars is explicit.
        // These layout flags leave the bars and their gestures visible.
        View decor = window.getDecorView();
        decor.setSystemUiVisibility(decor.getSystemUiVisibility()
                | View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);

        WindowManager.LayoutParams attrs = window.getAttributes();
        attrs.layoutInDisplayCutoutMode = Build.VERSION.SDK_INT >= 30
                ? WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
                : WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES;
        window.setAttributes(attrs);
        if (Build.VERSION.SDK_INT < 35 || getApplicationInfo().targetSdkVersion < 35) {
            window.setStatusBarColor(Color.TRANSPARENT);
            window.setNavigationBarColor(Color.TRANSPARENT);
        }
        if (Build.VERSION.SDK_INT >= 35) {
            WindowInsetsController controller = window.getInsetsController();
            int transparent = WindowInsetsController.APPEARANCE_TRANSPARENT_CAPTION_BAR_BACKGROUND;
            if (controller != null) controller.setSystemBarsAppearance(transparent, transparent);
        }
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

        private static final int COMMIT = 0, PREEDIT = 1, REPLACE = 2, SELECT = 3, MARK = 4, FINISH = 5, SUBMIT = 7,
                                 DELETE = 102, DELETE_POINTS = 103, MENU = 104;
        private long binding;
        // Android can discard a newly created connection and keep using an earlier one.
        // It may also omit closeConnection, so the view must not keep connections alive.
        private final Set<Connection> connections = Collections.newSetFromMap(new WeakHashMap<>());
        private final InputMethodManager imm = getContext().getSystemService(InputMethodManager.class);
        private final Rect cursor = new Rect();

        // Invalidate the old binding before restartInput can synchronously close its connections.
        private boolean input(long id, int action, int x, int y, int width, int height) {
            switch (action) {
                case 0:
                    accent = 0;
                    binding = id;
                    connections.clear();
                    cursor.set(x, y, x + width, y + height);
                    if (id == 0) imm.hideSoftInputFromWindow(getWindowToken(), 0);
                    imm.restartInput(this);
                    break;
                case 1:
                    if (binding != id || id == 0 || !hasWindowFocus()) return false;
                    requestFocus();
                    return imm.showSoftInput(this, 0);
                case 2:
                    return imm.hideSoftInputFromWindow(getWindowToken(), 0);
                case 3:
                    if (binding == id) push(false);
                    break;
                case 4:
                    if (binding != id) return false;
                    cursor.set(x, y, x + width, y + height);
                    push(true);
                    break;
            }
            return true;
        }

        @Override
        public boolean onCheckIsTextEditor() {
            return binding != 0;
        }
        @Override
        public InputConnection onCreateInputConnection(EditorInfo info) {
            if (binding == 0) return null;
            int[] s = nativeIMState(token, binding);
            if (s == null) return null;
            boolean multi = s[5] != 0, secure = s[6] != 0;
            info.inputType = InputType.TYPE_CLASS_TEXT;
            if (multi) info.inputType |= InputType.TYPE_TEXT_FLAG_MULTI_LINE;
            if (secure)
                info.inputType |= InputType.TYPE_TEXT_VARIATION_PASSWORD | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;
            info.imeOptions = EditorInfo.IME_FLAG_NO_EXTRACT_UI
                    | (multi ? EditorInfo.IME_ACTION_NONE : EditorInfo.IME_ACTION_DONE);
            if (secure) info.imeOptions |= EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING;
            info.initialSelStart = s[1];
            info.initialSelEnd = s[2];
            Connection result = new Connection(binding);
            connections.add(result);
            if (Build.VERSION.SDK_INT >= 30 && !secure) {
                int from = Math.max(0, Math.min(s[1], s[2]) - 1024);
                int to = Math.min(s[0], Math.max(s[1], s[2]) + 1024);
                if (to - from <= 4096) {
                    String prefix = result.text(from, Math.min(s[1], s[2]));
                    if (prefix == null) return result;
                    from = Math.min(s[1], s[2]) - prefix.length();
                    String text = result.text(from, to);
                    if (text != null) info.setInitialSurroundingSubText(text, from);
                }
            }
            return result;
        }

        private int accent, accentDevice;

        @Override public void onWindowFocusChanged(boolean focused) {
            super.onWindowFocusChanged(focused);
            if (!focused) {
                accent = 0;
            } else if (getRootView().findFocus() == null) {
                // In touch mode initial layout can clear a pre-attach focus
                // request. The first Tab must reach GOUI, not focus the View.
                requestFocus();
            }
        }

        private boolean sendKey(KeyEvent event, boolean down) {
            return token != 0 && nativeKey(token, event.getDeviceId(), event.getKeyCode(),
                    event.getMetaState(), event.getUnicodeChar(0), event.getRepeatCount(), down);
        }

        // The system IME has first refusal. Only translate text left over
        // after window shortcuts and the focused widget have run.
        @Override public boolean onKeyDown(int code, KeyEvent event) {
            long target = binding;
            if (accentDevice != event.getDeviceId()) accent = 0;
            if (accent != 0 && (code == KeyEvent.KEYCODE_DEL || code == KeyEvent.KEYCODE_ESCAPE)) {
                accent = 0;
                return true;
            }
            if (sendKey(event, true) || binding != target) {
                accent = 0;
                return true;
            }
            if (target == 0 || token == 0 || event.isMetaPressed() ||
                    (event.isCtrlPressed() && !event.isAltPressed()))
                return super.onKeyDown(code, event);

            int c = event.getUnicodeChar();
            boolean dead = (c & KeyCharacterMap.COMBINING_ACCENT) != 0;
            if (dead) {
                int next = c & KeyCharacterMap.COMBINING_ACCENT_MASK;
                accentDevice = event.getDeviceId();
                if (accent == 0) {
                    accent = next;
                    return true;
                }
                int combined = KeyCharacterMap.getDeadChar(accent, next);
                int previous = accent;
                accent = combined == 0 ? next : 0;
                c = combined == 0 ? previous : combined;
            }
            if (!Character.isValidCodePoint(c) || Character.isISOControl(c))
                return super.onKeyDown(code, event);
            String text;
            if (accent != 0 && !dead) {
                int combined = KeyCharacterMap.getDeadChar(accent, c);
                text = combined == 0 ? new String(Character.toChars(accent)) + new String(Character.toChars(c))
                                     : new String(Character.toChars(combined));
                accent = 0;
            } else {
                text = new String(Character.toChars(c));
            }
            boolean accepted = nativeIMEdit(token, target, COMMIT, 0, 0, text);
            // Hardware commits bypass Connection.edit. Refresh the active
            // IME after the editor has applied filters and moved its caret.
            if (token != 0 && binding == target) push(false);
            return accepted;
        }

        @Override public boolean onKeyUp(int code, KeyEvent event) {
            return sendKey(event, false) || super.onKeyUp(code, event);
        }

        // Selection and cursor updates target the view. Extracted text requests
        // carry a token supplied by each subscribing connection.
        private void push(boolean cursorOnly) {
            boolean selectionSent = cursorOnly, anchorSent = false;
            for (Connection c : connections.toArray(new Connection[0])) {
                if (!c.live() || c.batch != 0) continue;
                if (!selectionSent) {
                    int[] s = c.state();
                    if (s == null) return;
                    imm.updateSelection(this, s[1], s[2], s[3], s[4]);
                    selectionSent = true;
                }
                if (!cursorOnly && c.monitor != null) {
                    ExtractedTextRequest r = c.monitor;
                    ExtractedText e = c.getExtractedText(r, 0);
                    if (e != null) imm.updateExtractedText(this, r.token, e);
                }
                if (!anchorSent && c.monitorCursor) {
                    c.anchor();
                    anchorSent = true;
                }
            }
        }

        private final class Connection extends BaseInputConnection {
            private final long id;
            private int batch;
            private boolean monitorCursor;
            private ExtractedTextRequest monitor;
            Connection(long value) {
                super(GOUIView.this, true);
                id = value;
            }
            private boolean live() { return token != 0 && binding == id && connections.contains(this); }
            private int[] state() { return live() ? nativeIMState(token, id) : null; }
            private String text(int a, int b) { return live() ? nativeIMText(token, id, a, b) : null; }
            private boolean edit(int op, int a, int b, CharSequence value) {
                if (!live()) return false;
                boolean ok = nativeIMEdit(token, id, op, a, b, value == null ? null : value.toString());
                if (batch == 0 && live()) push(false);
                return ok;
            }
            void anchor() {
                int[] s = state();
                if (s == null || cursor.isEmpty()) return;
                Matrix m = new Matrix();
                int[] origin = new int[2];
                getLocationOnScreen(origin);
                m.setTranslate(origin[0], origin[1]);
                CursorAnchorInfo.Builder b =
                        new CursorAnchorInfo.Builder()
                                .setMatrix(m)
                                .setSelectionRange(s[1], s[2])
                                .setInsertionMarkerLocation(cursor.left, cursor.top, cursor.bottom, cursor.bottom,
                                        CursorAnchorInfo.FLAG_HAS_VISIBLE_REGION);
                if (s[3] >= 0 && s[6] == 0) b.setComposingText(s[3], text(s[3], s[4]));
                imm.updateCursorAnchorInfo(GOUIView.this, b.build());
            }
            @Override
            public boolean requestCursorUpdates(int mode) {
                if (!live() || (mode & ~(CURSOR_UPDATE_IMMEDIATE | CURSOR_UPDATE_MONITOR)) != 0) return false;
                monitorCursor = (mode & CURSOR_UPDATE_MONITOR) != 0;
                if ((mode & CURSOR_UPDATE_IMMEDIATE) != 0) anchor();
                return true;
            }
            @Override
            public boolean beginBatchEdit() {
                if (!live()) return false;
                batch++;
                return true;
            }
            @Override
            public boolean endBatchEdit() {
                if (!live() || batch == 0) return false;
                if (--batch == 0) push(false);
                return batch > 0;
            }
            @Override
            public void closeConnection() {
                // BaseInputConnection calls finishComposingText. It must not
                // finish a composition now owned by another connection.
                connections.remove(this);
                batch = 0;
                monitor = null;
                monitorCursor = false;
                super.closeConnection();
            }
            @Override
            public CharSequence getTextBeforeCursor(int n, int flags) {
                int[] s = state();
                if (s == null || n < 0) return null;
                int i = Math.min(s[1], s[2]);
                return text(Math.max(0, i - n), i);
            }
            @Override
            public CharSequence getTextAfterCursor(int n, int flags) {
                int[] s = state();
                if (s == null || n < 0) return null;
                int i = Math.max(s[1], s[2]);
                return text(i, i + Math.min(s[0] - i, n));
            }
            @Override
            public CharSequence getSelectedText(int flags) {
                int[] s = state();
                return s == null || s[1] == s[2] ? null : text(Math.min(s[1], s[2]), Math.max(s[1], s[2]));
            }
            @Override
            public SurroundingText getSurroundingText(int before, int after, int flags) {
                int[] s = state();
                if (s == null || before < 0 || after < 0 || s[6] != 0) return null;
                int left = Math.min(s[1], s[2]), right = Math.max(s[1], s[2]);
                int from = Math.max(0, left - before), to = right + Math.min(s[0] - right, after);
                String prefix = text(from, left);
                if (prefix == null) return null;
                from = left - prefix.length();
                String content = text(from, to);
                return content == null ? null : new SurroundingText(content, s[1] - from, s[2] - from, from);
            }
            @Override
            public int getCursorCapsMode(int reqModes) {
                CharSequence p = getTextBeforeCursor(512, 0);
                return p == null ? 0 : TextUtils.getCapsMode(p, p.length(), reqModes);
            }
            @Override
            public ExtractedText getExtractedText(ExtractedTextRequest r, int flags) {
                int[] s = state();
                if (s == null || s[6] != 0 || s[0] > 16384) return null;
                if ((flags & GET_EXTRACTED_TEXT_MONITOR) != 0) monitor = r;
                ExtractedText e = new ExtractedText();
                e.text = text(0, s[0]);
                e.partialStartOffset = -1;
                e.partialEndOffset = -1;
                e.selectionStart = s[1];
                e.selectionEnd = s[2];
                if (s[5] == 0) e.flags = ExtractedText.FLAG_SINGLE_LINE;
                return e;
            }
            @Override
            public boolean setSelection(int a, int b) {
                return edit(SELECT, a, b, null);
            }
            @Override
            public boolean setComposingRegion(int a, int b) {
                return edit(MARK, a, b, null);
            }
            @Override
            public boolean finishComposingText() {
                return edit(FINISH, 0, 0, null);
            }
            private boolean replace(CharSequence value, int pos, boolean composing) {
                int[] s = state();
                if (s == null || value == null) return false;
                int start = s[3] >= 0 ? s[3] : Math.min(s[1], s[2]);
                beginBatchEdit();
                try {
                    boolean ok = edit(composing && value.length() > 0 ? PREEDIT : COMMIT, value.length(),
                            value.length(), value);
                    if (!ok || pos == 1) return ok;
                    int[] next = state();
                    if (next == null) return false;
                    long target = pos > 0 ? (long) next[2] + pos - 1 : (long) start + pos;
                    int caret = (int) Math.max(0, Math.min(target, next[0]));
                    return setSelection(caret, caret);
                } finally {
                    endBatchEdit();
                }
            }
            @Override
            public boolean commitText(CharSequence t, int p) {
                return replace(t, p, false);
            }
            @Override
            public boolean setComposingText(CharSequence t, int p) {
                return replace(t, p, true);
            }
            @Override
            public boolean deleteSurroundingText(int a, int b) {
                return edit(DELETE, a, b, null);
            }
            @Override
            public boolean deleteSurroundingTextInCodePoints(int a, int b) {
                return edit(DELETE_POINTS, a, b, null);
            }
            @Override
            public boolean performEditorAction(int action) {
                if (action != EditorInfo.IME_ACTION_DONE) return false;
                boolean ok = edit(SUBMIT, 0, 0, null);
                if (ok && live()) imm.hideSoftInputFromWindow(getWindowToken(), 0);
                return ok;
            }
            @Override
            public boolean sendKeyEvent(KeyEvent event) {
                return live() && GOUIView.this.dispatchKeyEvent(event);
            }
            @Override
            public boolean performContextMenuAction(int action) {
                if (action == android.R.id.selectAll) return edit(MENU, 8, 0, null);
                if (action == android.R.id.copy) return edit(MENU, 2, 0, null);
                if (action == android.R.id.paste) return edit(MENU, 4, 0, null);
                if (action == android.R.id.cut) return edit(MENU, 1, 0, null);
                return false;
            }
        }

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
