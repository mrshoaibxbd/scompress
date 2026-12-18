// Request bounded in-memory PNG previews. A thumbnail is never saved to disk.
typedef struct {
    GtkWidget *picture, *label;
} Preview;

static void preview_ready(GObject *source, GAsyncResult *res, gpointer data) {
    Preview *p = data;
    GBytes *bytes = NULL;
    GSubprocess *child = G_SUBPROCESS(source);
    GdkTexture *texture = NULL;
    if (g_subprocess_communicate_finish(child,res,&bytes,NULL,NULL) &&
        g_subprocess_get_successful(child)) {
        gsize size;
        const gchar *raw = g_bytes_get_data(bytes,&size);
        const gchar *end = memchr(raw,'\n',size);
        if (end) {
            gsize offset = end-raw+1;
            GBytes *png = g_bytes_new_from_bytes(bytes,offset,size-offset);
            texture = gdk_texture_new_from_bytes(png,NULL);
            g_bytes_unref(png);
            gchar *title = g_strndup(raw,offset-1);
            gtk_label_set_text(GTK_LABEL(p->label),title);
            g_free(title);
        }
    }
    if (texture) {
        gtk_picture_set_paintable(GTK_PICTURE(p->picture),GDK_PAINTABLE(texture));
        g_object_unref(texture);
    } else gtk_label_set_text(GTK_LABEL(p->label),"Preview unavailable");
    g_clear_pointer(&bytes,g_bytes_unref);
    g_object_unref(p->picture);
    g_object_unref(p->label);
    g_free(p);
}

static void zoom_changed(GtkRange *range, gpointer data) {
    int size = gtk_range_get_value(range);
    gtk_widget_set_size_request(GTK_WIDGET(data),size,size);
}

static void compare_selected(GtkButton *button, gpointer data) {
    (void)button;
    AppState *s = data;
    guint id = gtk_drop_down_get_selected(GTK_DROP_DOWN(s->queue));
    if (id>=s->items->len) return;
    gchar **f = g_ptr_array_index(s->items,id);
    if (!f || !*f[3]) {
        gtk_label_set_text(GTK_LABEL(s->modal_sub_label),"Choose a completed file to compare.");
        return;
    }
    GtkWidget *window = gtk_window_new();
    gtk_window_set_title(GTK_WINDOW(window),"Before and after");
    gtk_window_set_default_size(GTK_WINDOW(window),840,520);
    gtk_window_set_transient_for(GTK_WINDOW(window),GTK_WINDOW(s->activity_modal));
    gtk_window_set_destroy_with_parent(GTK_WINDOW(window),TRUE);
    gtk_window_set_modal(GTK_WINDOW(window),TRUE);
    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL,10);
    GtkWidget *row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL,12);
    gtk_box_set_homogeneous(GTK_BOX(row),TRUE);
    gtk_widget_set_vexpand(row,TRUE);
    gtk_window_set_child(GTK_WINDOW(window),box);
    gtk_box_append(GTK_BOX(box),row);
    GtkWidget *zoom = gtk_scale_new_with_range(GTK_ORIENTATION_HORIZONTAL,240,960,20);
    gtk_widget_set_tooltip_text(zoom,"Zoom both images");
    GtkAdjustment *x = NULL, *y = NULL;
    for (int i=0;i<2;i++) {
        GtkWidget *col = gtk_box_new(GTK_ORIENTATION_VERTICAL,6);
        gtk_box_append(GTK_BOX(row),col);
        gchar *heading = g_strdup_printf("%s · %s bytes",i ? "After" : "Before",f[4+i]);
        gtk_box_append(GTK_BOX(col),gtk_label_new(heading));
        g_free(heading);
        GtkWidget *scroll = gtk_scrolled_window_new();
        gtk_widget_set_vexpand(scroll,TRUE);
        gtk_box_append(GTK_BOX(col),scroll);
        if (i==0) {
            x = gtk_scrolled_window_get_hadjustment(GTK_SCROLLED_WINDOW(scroll));
            y = gtk_scrolled_window_get_vadjustment(GTK_SCROLLED_WINDOW(scroll));
        } else {
            gtk_scrolled_window_set_hadjustment(GTK_SCROLLED_WINDOW(scroll),x);
            gtk_scrolled_window_set_vadjustment(GTK_SCROLLED_WINDOW(scroll),y);
        }
        GtkWidget *pic = gtk_picture_new();
        gtk_picture_set_alternative_text(GTK_PICTURE(pic),i ? "Compressed image" : "Original image");
        gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(scroll),pic);
        g_signal_connect_object(zoom,"value-changed",G_CALLBACK(zoom_changed),pic,0);
        GtkWidget *label = gtk_label_new("Loading…");
        gtk_box_append(GTK_BOX(col),label);
        GSubprocess *child = g_subprocess_new(G_SUBPROCESS_FLAGS_STDOUT_PIPE |
            G_SUBPROCESS_FLAGS_STDERR_SILENCE,NULL,s->cli_path,"--thumbnail",f[2+i],NULL);
        if (child) {
            Preview *p = g_new0(Preview,1);
            *p = (Preview){g_object_ref(pic),g_object_ref(label)};
            g_subprocess_communicate_async(child,NULL,NULL,preview_ready,p);
            g_object_unref(child);
        } else gtk_label_set_text(GTK_LABEL(label),"Preview unavailable");
    }
    gtk_range_set_value(GTK_RANGE(zoom),380);
    gtk_box_append(GTK_BOX(box),zoom);
    gtk_window_present(GTK_WINDOW(window));
}
