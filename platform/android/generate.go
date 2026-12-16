//go:build ignore

package main

import "github.com/golang-gui/goui/internal/nativegen"

func main() {
	nativegen.Main("platform/android", map[string]string{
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
