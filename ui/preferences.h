// Save only non-sensitive scalar preferences. Never persist paths,
// metadata opt-ins or permission to replace originals.
static gchar *settings_path(void) {
    return g_build_filename(g_get_user_config_dir(),"scompress","settings.ini",NULL);
}

static void save_preferences(AppState *s) {
    GKeyFile *key = g_key_file_new();
    g_key_file_set_integer(key,"settings","profile",gtk_drop_down_get_selected(GTK_DROP_DOWN(s->profile)));
    g_key_file_set_integer(key,"settings","format",gtk_drop_down_get_selected(GTK_DROP_DOWN(s->format_dropdown)));
    g_key_file_set_integer(key,"settings","target",gtk_drop_down_get_selected(GTK_DROP_DOWN(s->preset_dropdown)));
    g_key_file_set_string(key,"settings","kb",gtk_editable_get_text(GTK_EDITABLE(s->target_entry)));
    g_key_file_set_integer(key,"settings","quality",gtk_range_get_value(GTK_RANGE(s->quality_scale)));
    g_key_file_set_boolean(key,"settings","flat",gtk_check_button_get_active(GTK_CHECK_BUTTON(s->flat)));
    g_key_file_set_boolean(key,"settings","recursive",gtk_check_button_get_active(GTK_CHECK_BUTTON(s->recursive)));
    gchar *path = settings_path();
    gchar *dir = g_path_get_dirname(path);
    gchar *text = g_key_file_to_data(key,NULL,NULL);
    if (g_mkdir_with_parents(dir,0700) == 0)
        g_file_set_contents_full(path,text,-1,G_FILE_SET_CONTENTS_CONSISTENT,0600,NULL);
    g_free(text);
    g_free(dir);
    g_free(path);
    g_key_file_unref(key);
}

static void load_preferences(AppState *s) {
    GKeyFile *key = g_key_file_new();
    gchar *path = settings_path();
    if (g_key_file_load_from_file(key,path,G_KEY_FILE_NONE,NULL)) {
        GtkWidget *controls[] = {s->profile,s->format_dropdown,s->preset_dropdown};
        const gchar *keys[] = {"profile","format","target"};
        for (guint i=0;i<G_N_ELEMENTS(keys);i++) {
            guint index = g_key_file_get_integer(key,"settings",keys[i],NULL);
            GtkDropDown *field = GTK_DROP_DOWN(controls[i]);
            if (index<g_list_model_get_n_items(gtk_drop_down_get_model(field)))
                gtk_drop_down_set_selected(field,index);
        }
        gchar *kb = g_key_file_get_string(key,"settings","kb",NULL);
        if (kb && strlen(kb)<=9 && strspn(kb,"0123456789")==strlen(kb))
            gtk_editable_set_text(GTK_EDITABLE(s->target_entry),kb);
        g_free(kb);
        gint q = g_key_file_get_integer(key,"settings","quality",NULL);
        if (q>=20 && q<=95) gtk_range_set_value(GTK_RANGE(s->quality_scale),q);
        gtk_check_button_set_active(GTK_CHECK_BUTTON(s->flat),g_key_file_get_boolean(key,"settings","flat",NULL));
        gtk_check_button_set_active(GTK_CHECK_BUTTON(s->recursive),g_key_file_get_boolean(key,"settings","recursive",NULL));
    }
    g_key_file_unref(key);
    g_free(path);
}

static void defaults_clicked(GtkButton *button, gpointer data) {
    (void)button;
    AppState *s = data;
    reset_app_state(s);
    gtk_drop_down_set_selected(GTK_DROP_DOWN(s->profile),0);
    gtk_spin_button_set_value(GTK_SPIN_BUTTON(s->percent),100);
    gtk_check_button_set_active(GTK_CHECK_BUTTON(s->flat),FALSE);
    gtk_check_button_set_active(GTK_CHECK_BUTTON(s->recursive),FALSE);
    gchar *path = settings_path();
    g_unlink(path);
    g_free(path);
}

static void folder_selected(GObject *dialog,GAsyncResult *res,gpointer data) {
    AppState *s = data;
    GFile *file = gtk_file_dialog_select_folder_finish(GTK_FILE_DIALOG(dialog),res,NULL);
    if (file) {
        gchar *path = g_file_get_path(file);
        if (add_file(s,path)) refresh_file_list(s);
        else set_status(s,"Select a new local folder.");
        g_free(path);
        g_object_unref(file);
    }
}

static void choose_folder(GtkButton *button,gpointer data) {
    (void)button;
    AppState *s = data;
    GtkFileDialog *dialog = gtk_file_dialog_new();
    gtk_file_dialog_select_folder(dialog,GTK_WINDOW(s->window),NULL,folder_selected,s);
    g_object_unref(dialog);
}
