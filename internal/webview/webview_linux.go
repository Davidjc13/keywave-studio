//go:build linux

package webview

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>

static void on_window_destroy(GtkWidget *widget, gpointer data) {
    gtk_main_quit();
}

static void launch_studio_window(const char *url) {
    gtk_init(NULL, NULL);
    g_set_prgname("keywave-studio");
    g_set_application_name("KeyWave Studio");

    GtkSettings *settings = gtk_settings_get_default();
    if (settings != NULL) {
        g_object_set(settings, "gtk-application-prefer-dark-theme", TRUE, NULL);
    }

    GtkWidget *window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window), "KeyWave Studio");
    gtk_window_set_default_size(GTK_WINDOW(window), 1060, 740);
    gtk_window_set_position(GTK_WINDOW(window), GTK_WIN_POS_CENTER);
    g_signal_connect(window, "destroy", G_CALLBACK(on_window_destroy), NULL);

    WebKitWebView *webview = WEBKIT_WEB_VIEW(webkit_web_view_new());
    WebKitSettings *wk_settings = webkit_web_view_get_settings(webview);
    webkit_settings_set_enable_developer_extras(wk_settings, FALSE);
    webkit_settings_set_enable_smooth_scrolling(wk_settings, TRUE);

    GdkRGBA bg = {0.06, 0.05, 0.11, 1.0};
    webkit_web_view_set_background_color(webview, &bg);

    gtk_container_add(GTK_CONTAINER(window), GTK_WIDGET(webview));
    webkit_web_view_load_uri(webview, url);

    gtk_widget_show_all(window);
    gtk_main();
}
*/
import "C"
import "unsafe"

func OpenNativeWindow(url string) {
	curl := C.CString(url)
	defer C.free(unsafe.Pointer(curl))
	C.launch_studio_window(curl)
}
