// Exercise the actual GTK worker without a display or a running event loop.
#define main scompress_gui_main
#include "scompress-gui.c"
#undef main

static void put(const char *path, const char *text) {
    g_assert_true(g_file_set_contents(path, text, -1, NULL));
}

static void check_text(const char *path, const char *expected) {
    gchar *text = NULL;
    g_assert_true(g_file_get_contents(path, &text, NULL, NULL));
    g_assert_cmpstr(text, ==, expected);
    g_free(text);
}

static void test_exchange(void) {
    gchar *dir = g_dir_make_tmp("scompress-test-XXXXXX", NULL);
    g_assert_nonnull(dir);
    gchar *path = g_build_filename(dir, "image", NULL);
    gchar *stage = g_build_filename(dir, "compressed", NULL);
    ReplaceItem item = {.source = path, .stage_dir = dir, .stage_file = stage};
    put(path, "original");
    put(stage, "smaller");
    g_assert_cmpint(g_lstat(path, &item.before), ==, 0);
    g_assert_cmpint(g_lstat(stage, &item.staged), ==, 0);
    g_assert_true(prepare_backup(&item));
    // A separate writer updates the original after the recovery link exists.
    gchar *writer[] = {"sh", "-c", "printf edited > \"$1\"", "writer", path, NULL};
    gint status;
    g_assert_true(g_spawn_sync(NULL, writer, NULL, G_SPAWN_SEARCH_PATH, NULL, NULL,
                               NULL, NULL, &status, NULL));
    g_assert_true(g_spawn_check_wait_status(status, NULL));
    g_assert_false(exchange_files(&item, FALSE));
    check_text(path, "edited");
    g_unlink(item.backup_file);
    g_clear_pointer(&item.backup_file, g_free);
    put(path, "original");
    g_assert_cmpint(g_lstat(path, &item.before), ==, 0);
    g_assert_true(prepare_backup(&item));
    g_assert_true(exchange_files(&item, FALSE));
    check_text(path, "smaller");
    check_text(item.backup_file, "original");
    g_assert_true(exchange_files(&item, TRUE));
    check_text(path, "original");
    g_assert_cmpint(g_lstat(path, &item.before), ==, 0);
    g_assert_cmpint(g_lstat(stage, &item.staged), ==, 0);
    g_assert_true(exchange_files(&item, FALSE));
    put(path, "another writer");
    g_assert_false(exchange_files(&item, TRUE));
    check_text(path, "another writer");
    check_text(item.backup_file, "original");
    g_assert_false(exchange_files(&item, FALSE));
    g_unlink(item.backup_file);
    g_free(item.backup_file);
    g_unlink(stage);
    g_unlink(path);
    g_rmdir(dir);
    g_free(stage);
    g_free(path);
    g_free(dir);
}

static void test_worker(void) {
    gchar *dir = g_dir_make_tmp("scompress-worker-XXXXXX", NULL);
    g_assert_nonnull(dir);
    gchar *path = g_build_filename(dir, ".photo[1].png", NULL);
    gchar *other = g_build_filename(dir, ".photo1.png", NULL);
    gchar *data = NULL;
    gsize length;
    g_assert_true(g_file_get_contents("docs/images/complete-modal.png", &data, &length, NULL));
    g_assert_true(g_file_set_contents(path, data, length, NULL));
    g_free(data);
    put(other, "unrelated");
    g_assert_cmpint(g_chmod(path, 0600), ==, 0);
    struct stat before, after;
    g_assert_cmpint(g_lstat(path, &before), ==, 0);
    static AppState state = {.total_files = 1};
    Job job = {.state = &state, .files = &path, .file_count = 1,
               .cli_path = "dist/linux-amd64/scompress", .quality = 90, .target_kb = 500};
    gchar *cancel = g_build_filename(dir,"all",NULL);
    put(cancel,"");
    job.monitor = dir;
    JobResult *result = run_replace_job(&job);
    g_assert_false(result->success);
    g_assert_nonnull(strstr(result->text,"Cancelled"));
    job_result_free(result);
    g_assert_true(same_source_file(path,&before));
    g_unlink(cancel);
    g_free(cancel);
    result = run_replace_job(&job);
    if (!result->success) g_error("%s", result->text);
    g_assert_cmpint(g_lstat(path, &after), ==, 0);
    g_assert_cmpuint(before.st_ino, !=, after.st_ino);
    g_assert_cmpuint(after.st_mode & 0777, ==, 0600);
    check_text(other, "unrelated");
    g_free(result->text);
    g_free(result);
    g_unlink(path);
    g_unlink(other);
    g_assert_cmpint(g_rmdir(dir), ==, 0);
    g_free(other);
    g_free(path);
    g_free(dir);
}

int main(void) {
    test_exchange();
    test_worker();
    return 0;
}
