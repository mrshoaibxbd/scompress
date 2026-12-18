// Linking and exchanging files change ctime. Verify all other identity and
// content attributes across those operations and refresh ctime afterwards.
static gboolean same_file(const struct stat *a, const struct stat *b) {
    return S_ISREG(a->st_mode) && a->st_dev == b->st_dev && a->st_ino == b->st_ino &&
           a->st_mode == b->st_mode && a->st_uid == b->st_uid && a->st_gid == b->st_gid &&
           a->st_size == b->st_size && a->st_mtim.tv_sec == b->st_mtim.tv_sec &&
           a->st_mtim.tv_nsec == b->st_mtim.tv_nsec;
}

static gboolean same_source_file(const gchar *path, const struct stat *before) {
    struct stat now;
    return g_lstat(path, &now) == 0 && same_file(&now, before) &&
           now.st_ctim.tv_sec == before->st_ctim.tv_sec &&
           now.st_ctim.tv_nsec == before->st_ctim.tv_nsec;
}

static gchar *find_single_stage_file(const gchar *directory, GError **error) {
    GDir *dir = g_dir_open(directory, 0, error);
    if (!dir) return NULL;
    const gchar *name;
    gchar *found = NULL;
    while ((name = g_dir_read_name(dir)) != NULL) {
        gchar *path = g_build_filename(directory, name, NULL);
        struct stat entry;
        if (g_lstat(path, &entry) == 0 && S_ISREG(entry.st_mode)) {
            if (found) {
                g_set_error(error, G_FILE_ERROR, G_FILE_ERROR_FAILED,
                            "More than one output appeared in the staging directory.");
                g_free(path);
                g_clear_pointer(&found, g_free);
                break;
            }
            found = path;
        } else {
            g_set_error_literal(error, G_FILE_ERROR, G_FILE_ERROR_FAILED, "Unexpected staging entry.");
            g_free(path);
            g_clear_pointer(&found, g_free);
            break;
        }
    }
    g_dir_close(dir);
    return found;
}

static void cleanup_replace_items(ReplaceItem *items, guint count, gboolean keep_backups, GString *log) {
    for (guint i = 0; i < count; i++) {
        ReplaceItem *item = &items[i];
        if (item->stage_dir && !(keep_backups && item->committed)) {
            if (item->stage_file) g_unlink(item->stage_file);
            if (item->backup_file) g_unlink(item->backup_file);
            if (g_rmdir(item->stage_dir) != 0)
                g_string_append_printf(log, "  Check remaining files in %s\n", item->stage_dir);
        }
        g_free(item->source);
        g_free(item->stage_dir);
        g_free(item->stage_file);
        g_free(item->backup_file);
    }
    g_free(items);
}

static gboolean prepare_backup(ReplaceItem *item) {
    if (!same_source_file(item->source, &item->before)) return FALSE;
    gchar *path = g_build_filename(item->stage_dir, ".original", NULL);
    if (link(item->source, path) != 0) {
        g_free(path);
        return FALSE;
    }
    item->backup_file = path;
    struct stat linked;
    if (g_lstat(path, &linked) != 0 || !same_file(&linked, &item->before)) return FALSE;
    item->before = linked;
    return TRUE;
}

// Exchange instead of overwriting: even a change in the final check-to-rename
// window stays recoverable inside the private staging directory.
static gboolean exchange_files(ReplaceItem *item, gboolean rollback) {
    const struct stat *expected = rollback ? &item->staged : &item->before;
    if (!same_source_file(item->source, expected) ||
        (!rollback && !same_source_file(item->stage_file, &item->staged))) {
        errno = ESTALE;
        return FALSE;
    }
    if (renameat2(AT_FDCWD, item->stage_file, AT_FDCWD, item->source, RENAME_EXCHANGE) != 0)
        return FALSE;
    item->committed = TRUE; // Keep both paths until verified, even on a rollback conflict.
    struct stat moved, installed;
    if (g_lstat(item->source, &installed) != 0 ||
        !same_file(&installed, rollback ? &item->before : &item->staged)) {
        errno = ESTALE;
        return FALSE;
    }
    if (!rollback) item->staged = installed;
    if (g_lstat(item->stage_file, &moved) != 0 || !same_file(&moved, expected)) {
        errno = ESTALE;
        return FALSE;
    }
    if (!rollback) item->before = moved;
    item->committed = !rollback;
    return TRUE;
}

static gboolean stop_replacement(const Job *job, GString *log) {
    if (!job->monitor) return FALSE;
    gchar *path = g_build_filename(job->monitor,"all",NULL);
    gboolean stop = g_file_test(path,G_FILE_TEST_EXISTS);
    if (stop) g_string_append(log,"  Cancelled. Restoring any replacements.\n");
    g_free(path);
    return stop;
}

static JobResult *run_replace_job(const Job *job) {
    JobResult *result = g_new0(JobResult, 1);
    result->processed_count = 0;
    GString *log = g_string_new("SUMMARY REPORT (IN-PLACE REPLACEMENT)\n══════════════════════════════════════\n");
    ReplaceItem *items = g_new0(ReplaceItem, job->file_count);
    GError *error = NULL;
    gboolean failed = FALSE;
    gint64 start = g_get_monotonic_time();
    gint64 before = 0, after = 0;
    guint staged = 0;
    guint skipped = 0;

    for (guint i = 0; i < job->file_count; i++) {
        if (stop_replacement(job,log)) { failed = TRUE; break; }
        ReplaceItem *item = &items[i];
        item->source = g_strdup(job->files[i]);
        gchar *basename = g_path_get_basename(item->source);
        gchar *headline = g_strdup_printf("Preparing image %u of %u…", i + 1, job->file_count);
        emit_progress(job->state, i, headline, basename);
        g_free(headline);
        g_free(basename);

        if (g_lstat(item->source, &item->before) != 0 || !S_ISREG(item->before.st_mode)) {
            g_string_append_printf(log, "  Error     : Cannot safely replace %s (not a regular file).\n", item->source);
            result->processed_count = i + 1;
            emit_progress(job->state, result->processed_count, "Unable to prepare selected file", item->source);
            failed = TRUE;
            break;
        }

        before += item->before.st_size;
        gchar *parent = g_path_get_dirname(item->source);
        gchar *stage_template = g_build_filename(parent, ".scompress-stage-XXXXXX", NULL);
        if (!g_mkdtemp(stage_template)) {
            g_string_append_printf(log, "  Error     : Could not create staging directory for %s: %s\n",
                                   item->source, g_strerror(errno));
            result->processed_count = i + 1;
            emit_progress(job->state, result->processed_count, "Unable to create a staging area", item->source);
            g_free(parent); g_free(stage_template); failed = TRUE; break;
        }
        item->stage_dir = stage_template;

        gchar **argv = build_cli_argv(job, item->source, item->stage_dir);
        gchar *output = NULL;
        gboolean ok = run_process(argv, &output, &error);
        g_strfreev(argv);
        result->processed_count = i + 1;
        emit_progress(job->state, result->processed_count,
                      ok ? "Image prepared" : "Image processing failed", item->source);
        append_formatted_cli_block(log, i + 1, job->file_count, item->source, output);
        g_free(output);
        if (!ok) {
            g_string_append_printf(log, "  Error     : %s\n", error ? error->message : "Compression failed");
            g_clear_error(&error);
            failed = TRUE;
            g_free(parent);
            break;
        }

        item->stage_file = find_single_stage_file(item->stage_dir, &error);
        if (error) {
            g_string_append_printf(log, "  Error     : Could not inspect staged output: %s\n", error->message);
            g_clear_error(&error);
            failed = TRUE;
            g_free(parent);
            break;
        }
        if (!item->stage_file) {
            skipped++;
            after += item->before.st_size;
            g_string_append(log, "  Note      : Already within target size; original left unchanged.\n");
            g_rmdir(item->stage_dir);
            g_clear_pointer(&item->stage_dir, g_free);
            g_free(parent);
            continue;
        }
        if (g_chmod(item->stage_file, item->before.st_mode & 0777) != 0 ||
            g_lstat(item->stage_file, &item->staged) != 0) {
            g_string_append_printf(log, "  Error     : Could not preserve file permissions: %s\n", g_strerror(errno));
            failed = TRUE;
            g_free(parent);
            break;
        }
        after += item->staged.st_size;
        item->has_output = TRUE;
        staged++;
        g_free(parent);
    }

    if (!failed && stop_replacement(job,log)) failed = TRUE;
    if (!failed) {
        emit_progress(job->state, result->processed_count, "Verifying original files…", "Checking that selected files have not changed");
        for (guint i = 0; i < job->file_count; i++) {
            if (!same_source_file(items[i].source, &items[i].before)) {
                g_string_append_printf(log, "  Error     : Source changed during compression; aborted: %s\n", items[i].source);
                failed = TRUE;
                break;
            }
        }
    }

    if (!failed && staged > 0) {
        for (guint i = 0; i < job->file_count; i++) {
            if (!items[i].has_output) continue;
            if (!prepare_backup(&items[i])) {
                g_string_append_printf(log, "  Error     : Could not safely back up %s\n", items[i].source);
                failed = TRUE;
                break;
            }
        }
    }

    if (!failed && staged > 0) {
        emit_progress(job->state, result->processed_count, "Applying replacements…", "Committing the verified output files");
        for (guint i = 0; i < job->file_count; i++) {
            if (!items[i].has_output) continue;
            if (stop_replacement(job,log)) { failed = TRUE; break; }
            if (!exchange_files(&items[i], FALSE)) {
                g_string_append_printf(log, "  Error     : Replacement failed for %s: %s\n",
                                       items[i].source, g_strerror(errno));
                failed = TRUE;
                break;
            }
        }
    }

    // An editor may still have the old inode open while later files are processed.
    for (guint i = 0; !failed && i < job->file_count; i++) {
        if (items[i].committed && (!same_source_file(items[i].stage_file, &items[i].before) ||
                                   !same_source_file(items[i].source, &items[i].staged))) {
            g_string_append_printf(log, "  Error     : File changed during replacement: %s\n", items[i].source);
            failed = TRUE;
        }
    }

    if (failed) {
        gboolean rollback_ok = TRUE;
        for (gint i = (gint)job->file_count - 1; i >= 0; i--) {
            if (items[i].committed && !exchange_files(&items[i], TRUE)) {
                rollback_ok = FALSE;
                g_string_append_printf(log, "  ALERT     : Check %s and recovery files in %s (backup %s)\n",
                                       items[i].source, items[i].stage_dir, items[i].backup_file);
            }
        }
        if (rollback_ok) g_string_append(log, "  Safety    : No replacements remain.\n");
        result->success = FALSE;
        cleanup_replace_items(items, job->file_count, !rollback_ok, log);
        result->text = g_string_free(log, FALSE);
        return result;
    }

    g_string_append_printf(log, "──────────────────────────────────────\n"
                                "  Result    : %u replaced · %u unchanged",
                           staged, skipped);
    g_string_append_printf(log,"\n%" G_GINT64_FORMAT " → %" G_GINT64_FORMAT " bytes · saved %" G_GINT64_FORMAT
                           " bytes (%.1f%%) · %" G_GINT64_FORMAT " ms",before,after,before-after,
                           before ? 100.0*(before-after)/before : 0,(g_get_monotonic_time()-start)/1000);
    result->success = TRUE;
    cleanup_replace_items(items, job->file_count, FALSE, log);
    result->text = g_string_free(log, FALSE);
    return result;
}
