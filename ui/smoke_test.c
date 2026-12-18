// Exercise actual widgets and subprocesses in a private desktop session.
#define main scompress_gui_main
#include "scompress-gui.c"
#undef main

static void drain(void) {
    while (g_main_context_iteration(NULL,FALSE)) {}
}

static void wait_for_job(AppState *s) {
    gint64 deadline = g_get_monotonic_time() + 30*G_TIME_SPAN_SECOND;
    while (s->busy && g_get_monotonic_time()<deadline) {
        drain();
        g_usleep(10000);
    }
    g_assert_false(s->busy);
    drain();
}

int main(void) {
    gchar *tmp = g_dir_make_tmp("scompress-ui-XXXXXX",NULL);
    g_assert_nonnull(tmp);
    g_setenv("XDG_CONFIG_HOME",tmp,TRUE);
    AppState s = {0};
    s.application = gtk_application_new(APP_ID,G_APPLICATION_NON_UNIQUE);
    g_assert_true(g_application_register(G_APPLICATION(s.application),NULL,NULL));
    s.files = g_ptr_array_new_with_free_func(g_free);
    s.items = g_ptr_array_new_with_free_func((GDestroyNotify)g_strfreev);
    s.cli_path = g_canonicalize_filename("dist/linux-amd64/scompress",NULL);
    activate(s.application,&s);
    drain();
    g_assert_true(gtk_widget_get_visible(s.window));
    gchar *input = g_build_filename(tmp,"image[1].png",NULL);
    gchar *bad = g_build_filename(tmp,"broken.png",NULL);
    gchar *content = NULL;
    gsize n;
    g_assert_true(g_file_get_contents("docs/images/scompress-main.png",&content,&n,NULL));
    g_assert_true(g_file_set_contents(input,content,n,NULL));
    g_assert_true(g_file_set_contents(bad,"invalid",-1,NULL));
    g_assert_true(add_file(&s,tmp));
    gtk_drop_down_set_selected(GTK_DROP_DOWN(s.format_dropdown),1);
    gtk_drop_down_set_selected(GTK_DROP_DOWN(s.profile),2);
    gtk_spin_button_set_value(GTK_SPIN_BUTTON(s.percent),75);
    on_start_compression(NULL,&s);
    wait_for_job(&s);
    g_assert_cmpuint(s.items->len,==,2);
    gchar **row = g_ptr_array_index(s.items,1);
    g_assert_cmpstr(row[1],==,"compressed");
    g_assert_cmpstr(row[8],==,"webp");
    g_assert_true(gtk_widget_get_visible(s.retry));
    gtk_drop_down_set_selected(GTK_DROP_DOWN(s.queue),1);
    compare_selected(NULL,&s);
    for (int i=0;i<100;i++) { drain(); g_usleep(10000); }
    GtkWindow *comparison = NULL;
    GListModel *windows = gtk_window_get_toplevels();
    for (guint i=0;i<g_list_model_get_n_items(windows);i++) {
        GtkWindow *w = g_list_model_get_item(windows,i);
        if (g_strcmp0(gtk_window_get_title(w),"Before and after")==0) {
            comparison = w;
            break;
        }
        g_object_unref(w);
    }
    g_assert_nonnull(comparison);
    g_assert_cmpstr(gtk_window_get_title(comparison),==,"Before and after");
    GtkWidget *panes = gtk_widget_get_first_child(gtk_window_get_child(comparison));
    for (GtkWidget *col = gtk_widget_get_first_child(panes);col;col=gtk_widget_get_next_sibling(col)) {
        const char *details = gtk_label_get_text(GTK_LABEL(gtk_widget_get_last_child(col)));
        g_assert_nonnull(strstr(details,"×"));
    }
    gtk_window_destroy(comparison);
    g_object_unref(comparison);
    gchar *output = g_strdup(row[3]);
    retry_failed(NULL,&s);
    g_assert_cmpuint(s.files->len,==,1);
    g_assert_true(g_file_set_contents(bad,content,n,NULL));
    g_free(content);
    on_start_compression(NULL,&s);
    wait_for_job(&s);
    row = g_ptr_array_index(s.items,0);
    g_assert_cmpstr(row[1],==,"compressed");
    g_unlink(row[3]);
    gtk_window_close(GTK_WINDOW(s.activity_modal));
    drain();
    g_assert_true(add_file(&s,input));
    on_start_compression(NULL,&s);
    cancel_requested(GTK_BUTTON(s.cancel_all),&s);
    wait_for_job(&s);
    row = g_ptr_array_index(s.items,0);
    g_assert_cmpstr(row[1],==,"cancelled");
    gtk_window_close(GTK_WINDOW(s.activity_modal));
    drain();
    gchar *path = settings_path();
    gchar *prefs = NULL;
    g_assert_true(g_file_get_contents(path,&prefs,NULL,NULL));
    g_assert_null(strstr(prefs,tmp));
    g_free(prefs);
    defaults_clicked(NULL,&s);
    g_assert_false(g_file_test(path,G_FILE_TEST_EXISTS));
    g_free(path);
    gtk_window_destroy(GTK_WINDOW(s.window));
    g_object_unref(s.application);
    g_ptr_array_unref(s.items);
    g_ptr_array_unref(s.files);
    g_free(s.cli_path);
    g_unlink(input);
    g_unlink(output);
    g_unlink(bad);
    g_free(input);
    g_free(output);
    g_free(bad);
    gchar *dir = g_build_filename(tmp,"scompress",NULL);
    g_rmdir(dir);
    g_free(dir);
    g_rmdir(tmp);
    g_free(tmp);
    return 0;
}
