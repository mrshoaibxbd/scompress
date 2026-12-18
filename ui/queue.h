// Private monitor protocol shared with cmd/scompress/batch.go. Only the main
// thread touches GTK objects. Commands live in a per-run 0700 directory.
static void on_start_compression(GtkButton *, gpointer);

typedef struct {
    AppState *state;
    guint generation;
    gchar **fields;
} QueueEvent;

static gchar *decoded_field(const gchar *s) {
    gsize n;
    guchar *bytes = g_base64_decode(s, &n);
    gchar *text = g_strndup((gchar *)bytes, n);
    g_free(bytes);
    return text;
}

static gboolean queue_event(gpointer data) {
    QueueEvent *event = data;
    AppState *s = event->state;
    gchar **f = event->fields;
    if (s->activity_modal && s->generation == event->generation) {
        guint index = g_ascii_strtoull(f[0], NULL, 10);
        GtkStringList *model = GTK_STRING_LIST(gtk_drop_down_get_model(GTK_DROP_DOWN(s->queue)));
        guint count = g_list_model_get_n_items(G_LIST_MODEL(model));
        gchar *name = g_filename_display_basename(f[2]);
        gchar *label = g_strdup_printf("%u · %s · %s", index+1, f[1], name);
        // Keep the selected job stable as other rows change.
        guint selected = gtk_drop_down_get_selected(GTK_DROP_DOWN(s->queue));
        if (index == count) {
            gtk_string_list_append(model, label);
            g_ptr_array_add(s->items, NULL);
            s->total_files = count+1;
        } else if (index < count) {
            const char *labels[] = {label, NULL};
            gtk_string_list_splice(model,index,1,labels);
            gtk_drop_down_set_selected(GTK_DROP_DOWN(s->queue),selected);
            if (!g_str_equal(f[1],"processing")) {
                s->completed_files++;
                g_ptr_array_index(s->items,index) = f;
                event->fields = NULL;
            }
        }
        update_progress_count(s);
        gtk_label_set_text(GTK_LABEL(s->modal_sub_label),label);
        g_free(name);
        g_free(label);
    }
    g_strfreev(event->fields);
    g_free(event);
    return G_SOURCE_REMOVE;
}

static JobResult *run_standard_job(const Job *job) {
    JobResult *result = g_new0(JobResult,1);
    GString *log = g_string_new("");
    GError *err = NULL;
    gchar **argv = build_cli_argv(job,NULL,NULL);
    GSubprocess *child = g_subprocess_newv((const gchar *const *)argv,
        G_SUBPROCESS_FLAGS_STDOUT_PIPE | G_SUBPROCESS_FLAGS_STDERR_MERGE,&err);
    g_strfreev(argv);
    if (child) {
        GDataInputStream *stream = g_data_input_stream_new(g_subprocess_get_stdout_pipe(child));
        gchar *line;
        gboolean summary = FALSE;
        while ((line = g_data_input_stream_read_line(stream,NULL,NULL,&err))) {
            gchar **f = g_strsplit(line,"\t",-1);
            guint n = g_strv_length(f);
            if (n == 8 && g_str_equal(f[0],"summary")) {
                gint64 before = g_ascii_strtoll(f[5],NULL,10);
                gint64 after = g_ascii_strtoll(f[6],NULL,10);
                g_string_append_printf(log,"\n%s complete · %s skipped · %s failed · %s cancelled\n"
                    "%" G_GINT64_FORMAT " → %" G_GINT64_FORMAT " bytes · saved %" G_GINT64_FORMAT
                    " bytes (%.1f%%) · %s ms",f[1],f[2],f[3],f[4],before,after,before-after,
                    before ? 100.0*(before-after)/before : 0.0,f[7]);
                summary = TRUE;
            } else if (n == 10 && g_ascii_isdigit(f[0][0])) {
                const int encoded[] = {2,3,8,9};
                for (guint k=0;k<G_N_ELEMENTS(encoded);k++) {
                    int col = encoded[k];
                    gchar *value = decoded_field(f[col]);
                    g_free(f[col]);
                    f[col] = value;
                }
                if (!g_str_equal(f[1],"processing") && !g_str_equal(f[1],"pending")) {
                    result->processed_count++;
                    gchar *name = g_filename_display_name(f[2]);
                    g_string_append_printf(log,"%s · %s\n",f[1],name);
                    g_free(name);
                    if (*f[9]) g_string_append_printf(log,"  %s\n",f[9]);
                    if (*f[3]) {
                        double in = g_ascii_strtod(f[4],NULL);
                        double out = g_ascii_strtod(f[5],NULL);
                        gchar *path = g_filename_display_name(f[3]);
                        g_string_append_printf(log,"  %s → %s bytes (%.1f%% saved) · %s × %s · %s\n  %s\n",
                            f[4],f[5],in ? 100*(in-out)/in : 0,f[6],f[7],f[8],path);
                        g_free(path);
                    }
                }
                QueueEvent *event = g_new0(QueueEvent,1);
                *event = (QueueEvent){job->state,job->generation,f};
                g_idle_add(queue_event,event);
                f = NULL;
            } else g_string_append_printf(log,"%s\n",line);
            g_strfreev(f);
            g_free(line);
        }
        g_object_unref(stream);
        result->success = g_subprocess_wait(child,NULL,NULL) && g_subprocess_get_successful(child) && summary;
        g_object_unref(child);
    }
    if (err) {
        g_string_append(log,err->message);
        g_error_free(err);
    }
    result->text = g_utf8_make_valid(log->str,-1);
    g_string_free(log,TRUE);
    return result;
}

static void cancel_requested(GtkButton *button, gpointer data) {
    AppState *s = data;
    if (!s->busy || !s->monitor) return;
    guint id = gtk_drop_down_get_selected(GTK_DROP_DOWN(s->queue));
    gchar *marker = GTK_WIDGET(button)==s->cancel_all ? g_strdup("all") : g_strdup_printf("%u",id);
    gchar *path = g_build_filename(s->monitor,marker,NULL);
    gboolean ok = g_file_set_contents(path,"",0,NULL);
    gtk_label_set_text(GTK_LABEL(s->modal_title_label),ok ? "Cancellation requested" : "Could not request cancellation");
    g_free(marker);
    g_free(path);
}

static void clear_monitor(AppState *s) {
    if (!s->monitor) return;
    GDir *dir = g_dir_open(s->monitor,0,NULL);
    if (dir) {
        const gchar *name;
        while ((name = g_dir_read_name(dir))) {
            gchar *path = g_build_filename(s->monitor,name,NULL);
            g_unlink(path);
            g_free(path);
        }
        g_dir_close(dir);
    }
    g_rmdir(s->monitor);
    g_clear_pointer(&s->monitor,g_free);
}

static void retry_failed(GtkButton *button, gpointer data) {
    (void)button;
    AppState *s = data;
    if (s->busy) return;
    g_ptr_array_set_size(s->files,0);
    for (guint i=0;i<s->items->len;i++) {
        gchar **f = g_ptr_array_index(s->items,i);
        if (f && g_str_equal(f[1],"failed")) g_ptr_array_add(s->files,g_strdup(f[2]));
    }
    gtk_window_destroy(GTK_WINDOW(s->activity_modal));
    s->activity_modal = NULL;
    refresh_file_list(s);
    set_status(s,"Failed files requeued. Check the output folder and settings, then compress again.");
}
