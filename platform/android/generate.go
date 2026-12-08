//go:build ignore

package main

import "github.com/golang-gui/goui/internal/nativegen"

func main() {
	nativegen.Main("platform/android", map[string]string{
		"java/org/golanggui/platform/SafeAreaObserver.java": `package org.golanggui.platform;

import android.view.View;
import android.view.ViewTreeObserver;
import android.view.WindowInsets;

// The native host owns this listener. It preserves normal inset application.
public final class SafeAreaObserver implements View.OnApplyWindowInsetsListener,
        ViewTreeObserver.OnGlobalLayoutListener {
    private View view;
    private long token;

    public static int abiVersion() { return 1; }

    public SafeAreaObserver(View view, long token) {
        this.view = view;
        this.token = token;
    }

    public void start() {
        view.setOnApplyWindowInsetsListener(this);
        view.getViewTreeObserver().addOnGlobalLayoutListener(this);
        view.requestApplyInsets();
    }

    private static native void changed(long token);

    @Override public WindowInsets onApplyWindowInsets(View target, WindowInsets insets) {
        WindowInsets result = target.onApplyWindowInsets(insets);
        if (token != 0) changed(token);
        return result;
    }

    @Override public void onGlobalLayout() {
        if (token != 0) changed(token);
    }

    public void close() {
        token = 0;
        View old = view;
        view = null;
        if (old != null) {
            old.setOnApplyWindowInsetsListener(null);
            ViewTreeObserver tree = old.getViewTreeObserver();
            if (tree.isAlive()) tree.removeOnGlobalLayoutListener(this);
        }
    }
}
`,
	})
}
