package online.wis.manga;

/** The Go backend (gui/mobile_android.go), built as libwismanga.so */
final class Backend {
    static {
        System.loadLibrary("wismanga");
    }

    private Backend() {}

    /** Starts the server once; returns the URL to open, "" when it couldn't */
    static native String start(String dataDir, String downloads);

    static native void resume();
}
