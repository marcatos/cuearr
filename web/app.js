(function () {
  "use strict";

  const API_KEY_STORAGE = "cuearr_api_key";
  const AUTO_REFRESH_MS = 5000;

  function apiKey() {
    return localStorage.getItem(API_KEY_STORAGE) || "";
  }

  async function api(path, options) {
    const opts = Object.assign({ credentials: "include" }, options || {});
    opts.headers = Object.assign({ Accept: "application/json", "X-Cuearr-Request": "1" }, opts.headers || {});
    const key = apiKey();
    if (key) {
      opts.headers["X-Api-Key"] = key;
    }
    if (opts.body && typeof opts.body === "object" && !(opts.body instanceof FormData)) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(opts.body);
    }
    const res = await fetch(path, opts);
    let data = null;
    const ct = res.headers.get("Content-Type") || "";
    if (ct.includes("application/json")) {
      data = await res.json();
    }
    if (res.status === 401 && !path.includes("/login")) {
      location.hash = "#/login";
      throw new Error((data && data.error) || "unauthorized");
    }
    if (!res.ok) {
      throw new Error((data && data.error) || res.statusText || "request failed");
    }
    return data;
  }

  function albumLabel(cuePath) {
    const parts = String(cuePath || "")
      .replace(/\\/g, "/")
      .split("/")
      .filter(Boolean);
    return parts.length > 1 ? parts[parts.length - 2] : parts[0] || "Unknown album";
  }

  function remediationHint(error) {
    const message = String(error || "").toLowerCase();
    if (/permission|access denied|read-only/.test(message)) {
      return "Check read permissions on the source and write permissions on the output directory.";
    }
    if (/configured minimum/.test(message)) {
      return "Free space is below Min free space in Settings. Free space on the output volume or lower that minimum, then retry.";
    }
    if (/no space|disk full|insufficient.*space/.test(message)) {
      return "Free disk space in the output location, then retry the job.";
    }
    if (/multiple cue|ambiguous cue/.test(message)) {
      return "Keep one CUE sheet for this album, move the others elsewhere, then retry.";
    }
    if (/image file not found/.test(message)) {
      return "Put every audio file named by the CUE sheet in this album folder, then retry.";
    }
    if (/ffmpeg is required|ffmpeg decode/.test(message)) {
      return "This image is APE or WavPack. Install ffmpeg so Cuearr can decode it to FLAC, then retry.";
    }
    if (/single-track image/.test(message)) {
      return "This image has one track, so Cuearr converts it with flac instead of cutting it. Install flac and retry.";
    }
    if (/verif|mismatch|duration|track count/.test(message)) {
      return "Confirm the source image and CUE sheet belong to the same album and have matching track boundaries.";
    }
    return "Review the job log, correct the reported problem, then retry.";
  }

  function normalizeEngine(engine) {
    return engine === "native" ? "shntool" : engine || "shntool";
  }

  function formatPathMap(rules) {
    return (rules || [])
      .map(function (rule) {
        return String(rule.from || "") + "=>" + String(rule.to || "");
      })
      .join("\n");
  }

  function parsePathMap(text) {
    const rules = [];
    String(text || "")
      .split(/\r?\n/)
      .forEach(function (line, index) {
        const trimmed = line.trim();
        if (!trimmed) {
          return;
        }
        const separator = trimmed.indexOf("=>");
        const from = separator >= 0 ? trimmed.slice(0, separator).trim() : "";
        const to = separator >= 0 ? trimmed.slice(separator + 2).trim() : "";
        if (!from || !to) {
          throw new Error("Path map line " + (index + 1) + " must use from=>to.");
        }
        rules.push({ from: from, to: to });
      });
    return rules;
  }

  function parsePollInterval(value) {
    if (String(value).trim() === "") {
      return 300;
    }
    const interval = Number(value);
    if (!Number.isSafeInteger(interval) || interval < 0) {
      throw new Error("Poll interval must be zero or a positive whole number.");
    }
    return interval;
  }

  if (typeof module !== "undefined" && module.exports) {
    module.exports = {
      AUTO_REFRESH_MS: AUTO_REFRESH_MS,
      albumLabel: albumLabel,
      formatPathMap: formatPathMap,
      normalizeEngine: normalizeEngine,
      parsePathMap: parsePathMap,
      parsePollInterval: parsePollInterval,
      remediationHint: remediationHint,
    };
    return;
  }

  const el = {
    view: document.getElementById("view"),
    nav: document.getElementById("nav-main"),
    logout: document.getElementById("btn-logout"),
  };
  let refreshTimer = null;
  let refreshInFlight = false;

  function route() {
    const hash = location.hash.replace(/^#/, "") || "/";
    const parts = hash.split("/").filter(Boolean);
    if (parts[0] === "login") {
      return { name: "login" };
    }
    if (parts[0] === "jobs" && parts[1]) {
      return { name: "job", id: parts[1] };
    }
    if (parts[0] === "settings") {
      return { name: "settings" };
    }
    if (parts[0] === "history") {
      return { name: "history" };
    }
    return { name: "dashboard" };
  }

  function setNav(routeName) {
    const show = routeName !== "login";
    el.nav.classList.toggle("hidden", !show);
    el.nav.querySelectorAll("a[data-nav]").forEach(function (a) {
      a.classList.toggle("active", a.getAttribute("data-nav") === routeName);
    });
  }

  function esc(s) {
    return String(s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function statusClass(st) {
    return "status status-" + (st || "queued");
  }

  function importStatus(job) {
    return job.import_status || "none";
  }

  function importLabel(status) {
    switch (status) {
      case "none":
        return "Not requested";
      case "requested":
        return "Waiting on Lidarr";
      case "imported":
        return "Imported";
      case "failed":
        return "Import failed";
      case "skipped":
        return "Skipped";
      default:
        return status || "Not requested";
    }
  }

  function importHint(job) {
    const status = importStatus(job);
    if (job.import_error && (status === "failed" || status === "skipped")) {
      return job.import_error;
    }
    switch (status) {
      case "none":
        return "The split is done. Lidarr has not been asked to import this folder.";
      case "requested":
        return "Waiting for Lidarr to finish DownloadedAlbumsScan.";
      case "imported":
        return "Lidarr completed the import.";
      case "failed":
        return "Lidarr did not import this folder.";
      case "skipped":
        return "Import was skipped.";
      default:
        return "";
    }
  }

  function importButtonLabel(status) {
    if (status === "imported") {
      return "Imported";
    }
    if (status === "failed" || status === "skipped") {
      return "Retry Lidarr import";
    }
    return "Request Lidarr import";
  }

  // wireConnectionTest binds a Settings "Test <name> connection" button to
  // POST /api/v1/<kind>/test, which tests the saved (not the typed) values.
  function wireConnectionTest(kind, name, okText, errText) {
    const btn = document.getElementById("btn-" + kind + "-test");
    btn.onclick = async function () {
      const msg = document.getElementById(kind + "-test-msg");
      btn.disabled = true;
      msg.innerHTML = '<p class="muted">Contacting ' + esc(name) + "…</p>";
      try {
        const result = await api("/api/v1/" + kind + "/test", { method: "POST" });
        if (result.ok) {
          msg.innerHTML = '<p class="msg ok">' + esc(result.message || okText) + "</p>";
        } else {
          msg.innerHTML = '<p class="msg err" role="alert">' + esc(result.error || errText) + "</p>";
        }
      } catch (e) {
        msg.innerHTML = '<p class="msg err" role="alert">' + esc(e.message) + "</p>";
      } finally {
        btn.disabled = false;
      }
    };
  }

  async function loadJobs() {
    const data = await api("/api/v1/jobs?limit=500");
    return data.jobs || [];
  }

  function countByStatus(jobs) {
    const c = { queued: 0, running: 0, completed: 0, failed: 0 };
    jobs.forEach(function (j) {
      if (j.status === "publishing") {
        c.running++;
        return;
      }
      if (c[j.status] !== undefined) {
        c[j.status]++;
      }
    });
    return c;
  }

  function countImports(jobs) {
    const c = { none: 0, requested: 0, imported: 0, failed: 0, skipped: 0 };
    jobs.forEach(function (j) {
      if (j.status !== "completed") {
        return;
      }
      const status = importStatus(j);
      if (c[status] !== undefined) {
        c[status]++;
      }
    });
    return c;
  }

  function jobsTable(jobs, emptyMsg) {
    if (!jobs.length) {
      return "<p class=\"muted\">" + esc(emptyMsg) + "</p>";
    }
    let rows = jobs
      .map(function (j) {
        return (
          "<tr><td><a href=\"#/jobs/" +
          esc(j.id) +
          "\">" +
          "<strong>" +
          esc(albumLabel(j.cue_path)) +
          "</strong><span class=\"job-id\">" +
          esc(j.id.slice(0, 8)) +
          "</span>" +
          "</a></td><td><span class=\"" +
          statusClass(j.status) +
          "\">" +
          esc(j.status) +
          "</span></td><td>" +
          '<span class="' +
          statusClass(importStatus(j)) +
          '">' +
          esc(importLabel(importStatus(j))) +
          "</span></td><td>" +
          esc(j.cue_path) +
          "</td><td>" +
          esc(j.engine) +
          "</td><td>" +
          esc(j.created_at) +
          "</td></tr>"
        );
      })
      .join("");
    return (
      "<table><thead><tr><th>Album</th><th>Split status</th><th>Import status</th><th>CUE</th><th>Engine</th><th>Created</th></tr></thead><tbody>" +
      rows +
      "</tbody></table>"
    );
  }

  async function renderDashboard(showLoading) {
    if (showLoading !== false) {
      el.view.innerHTML = "<p class=\"muted\">Loading…</p>";
    }
    const jobs = await loadJobs();
    if (route().name !== "dashboard") {
      return;
    }
    const all = jobs.filter(function (j) {
      return j.status === "queued" || j.status === "running" || j.status === "publishing";
    });
    const counts = countByStatus(jobs);
    const imports = countImports(jobs);
    el.view.innerHTML =
      "<h1>Queue</h1>" +
      '<p class="muted">Drop one album folder into a watch directory: the <code>.cue</code> file and the audio it names. Cuearr queues a split, checks the tracks, then can ask Lidarr to import them. <a href="https://github.com/marcatos/cuearr/blob/main/docs/troubleshooting.md">Troubleshooting</a>.</p>' +
      '<div class="stats">' +
      stat("Queued", counts.queued) +
      stat("Running", counts.running) +
      stat("Completed", counts.completed) +
      stat("Failed", counts.failed) +
      "</div>" +
      "<h2>Lidarr import</h2>" +
      '<div class="stats">' +
      stat("Not requested", imports.none) +
      stat("Waiting", imports.requested) +
      stat("Imported", imports.imported) +
      stat("Import failed", imports.failed) +
      stat("Skipped", imports.skipped) +
      "</div>" +
      '<div class="toolbar">' +
      '<button type="button" id="btn-scan">Scan watch dirs</button>' +
      '<button type="button" class="secondary" id="btn-refresh">Refresh</button>' +
      "</div>" +
      '<div class="card">' +
      jobsTable(all, "Nothing is queued yet. The first album usually shows up a few seconds after the copy finishes.") +
      "</div>";
    document.getElementById("btn-refresh").onclick = function () {
      refreshCurrentView("dashboard");
    };
    document.getElementById("btn-scan").onclick = async function () {
      const btn = document.getElementById("btn-scan");
      btn.disabled = true;
      try {
        await api("/api/v1/jobs/scan", { method: "POST" });
        await renderDashboard(false);
      } catch (e) {
        alert(e.message);
      } finally {
        btn.disabled = false;
      }
    };
  }

  function stat(label, n) {
    return '<div class="stat"><div class="n">' + n + '</div><div class="l">' + esc(label) + "</div></div>";
  }

  async function renderHistory(showLoading) {
    if (showLoading !== false) {
      el.view.innerHTML = "<p class=\"muted\">Loading…</p>";
    }
    const jobs = await loadJobs();
    if (route().name !== "history") {
      return;
    }
    const hist = jobs.filter(function (j) {
      return j.status === "completed" || j.status === "failed";
    });
    el.view.innerHTML =
      "<h1>History</h1>" +
      '<div class="toolbar"><button type="button" class="secondary" id="btn-refresh">Refresh</button></div>' +
      '<div class="card">' +
      jobsTable(hist, "No completed or failed jobs yet.") +
      "</div>";
    document.getElementById("btn-refresh").onclick = function () {
      refreshCurrentView("history");
    };
  }

  async function renderJob(id) {
    el.view.innerHTML = "<p class=\"muted\">Loading…</p>";
    const responses = await Promise.all([
      api("/api/v1/jobs/" + encodeURIComponent(id)),
      api("/api/v1/settings"),
    ]);
    const j = responses[0];
    const settings = responses[1];
    if (route().name !== "job" || route().id !== id) {
      return;
    }
    const err = j.error ? '<p class="msg err" role="alert">' + esc(j.error) + "</p>" : "";
    const importState = importStatus(j);
    const importHintText = importHint(j);
    const importNote = importHintText
      ? '<p class="' +
        (importState === "failed" || importState === "skipped" ? "msg err" : "muted") +
        '">' +
        esc(importHintText) +
        "</p>"
      : "";
    const requestImportAction =
      j.status === "completed" && settings.lidarr_import_enabled
        ? '<button type="button" id="btn-import"' +
          (importState === "imported"
            ? ' disabled title="Lidarr already imported this folder"'
            : "") +
          ">" +
          importButtonLabel(importState) +
          "</button>"
        : "";
    const failedActions =
      j.status === "failed"
        ? '<div class="remediation"><h2>How to recover</h2><p>' +
          esc(remediationHint(j.error)) +
          '</p><button type="button" id="btn-retry">Retry job</button></div>'
        : "";
    el.view.innerHTML =
      "<h1>Job " +
      esc(j.id) +
      "</h1>" +
      '<p><a href="#/">&larr; Back to queue</a></p>' +
      err +
      importNote +
      '<div class="card">' +
      "<p><strong>Split status:</strong> <span class=\"" +
      statusClass(j.status) +
      "\">" +
      esc(j.status) +
      "</span> · <strong>Import status:</strong> <span class=\"" +
      statusClass(importState) +
      "\">" +
      esc(importLabel(importState)) +
      "</span> · " +
      esc(j.engine) +
      "</p>" +
      "<p><strong>CUE:</strong> " +
      esc(j.cue_path) +
      "</p>" +
      "<p><strong>Image:</strong> " +
      esc(j.image_path) +
      "</p>" +
      (j.out_dir ? "<p><strong>Out:</strong> " + esc(j.out_dir) + "</p>" : "") +
      "<p><strong>Attempts:</strong> " +
      esc(String(j.attempt_count || 0)) +
      "</p>" +
      (j.import_requested_at
        ? "<p><strong>Import requested:</strong> " + esc(j.import_requested_at) + "</p>"
        : "") +
      (j.import_finished_at
        ? "<p><strong>Import finished:</strong> " + esc(j.import_finished_at) + "</p>"
        : "") +
      requestImportAction +
      failedActions +
      attemptHistory(j.attempts) +
      "<h2>Log</h2>" +
      '<div class="log-box">' +
      esc(j.log || "(empty)") +
      "</div>" +
      "</div>";
    const retry = document.getElementById("btn-retry");
    if (retry) {
      retry.onclick = async function () {
        retry.disabled = true;
        try {
          await api("/api/v1/jobs/" + encodeURIComponent(j.id) + "/retry", { method: "POST" });
          await renderJob(j.id);
        } catch (e) {
          alert(e.message);
          retry.disabled = false;
        }
      };
    }
    const requestImport = document.getElementById("btn-import");
    if (requestImport) {
      requestImport.onclick = async function () {
        const startedAt = Date.now();
        requestImport.disabled = true;
        console.info("INFO import request started", { jobId: j.id });
        try {
          const updated = await api("/api/v1/jobs/" + encodeURIComponent(j.id) + "/import", {
            method: "POST",
          });
          console.info("INFO import request completed", {
            jobId: j.id,
            importStatus: updated.import_status,
            durationMs: Date.now() - startedAt,
          });
          await renderJob(j.id);
        } catch (e) {
          console.error("ERROR import request failed", {
            jobId: j.id,
            durationMs: Date.now() - startedAt,
          });
          alert(e.message);
          requestImport.disabled = false;
        }
      };
    }
  }

  function attemptHistory(attempts) {
    if (!attempts || !attempts.length) {
      return "";
    }
    const rows = attempts
      .map(function (a) {
        return (
          "<li>#" +
          esc(String(a.n)) +
          " · " +
          esc(a.at || "") +
          " · " +
          esc(a.error || "") +
          "</li>"
        );
      })
      .join("");
    return "<h2>Attempt history</h2><ul>" + rows + "</ul>";
  }

  async function renderSettings() {
    el.view.innerHTML = "<p class=\"muted\">Loading…</p>";
    const s = await api("/api/v1/settings");
    if (route().name !== "settings") {
      return;
    }
    const auth = s.auth || {};
    const watch = (s.watch_dirs || []).join("\n");
    const domains = (auth.oidc_allowed_email_domains || []).join(", ");
    const lidarrPathMap = formatPathMap(s.lidarr_path_map);
    const nativeWarning =
      s.engine === "native"
        ? '<p class="msg warn">The native engine is no longer supported. Save settings to switch to shntool.</p>'
        : "";
    el.view.innerHTML =
      "<h1>Settings</h1>" +
      '<form id="settings-form" class="card">' +
      nativeWarning +
      '<div class="form-row"><label for="watch_dirs">Watch directories (one per line)</label><textarea id="watch_dirs" name="watch_dirs" rows="4">' +
      esc(watch) +
      "</textarea></div>" +
      '<div class="form-row"><label for="out_dir">Output directory</label><input type="text" id="out_dir" name="out_dir" value="' +
      esc(s.out_dir || "") +
      '" /></div>' +
      '<div class="checkbox-row"><input type="checkbox" name="in_place" id="in_place"' +
      (s.in_place ? " checked" : "") +
      ' /><label for="in_place">In-place split</label></div>' +
      '<div class="form-row"><label for="engine">Engine</label><select id="engine" name="engine">' +
      engineOpt("shntool", s.engine) +
      "</select></div>" +
      '<div class="form-row"><label for="max_retries">Max attempts (total, including first; default 3)</label><input type="number" min="1" id="max_retries" name="max_retries" value="' +
      esc(String(s.max_retries != null ? s.max_retries : 3)) +
      '"></div>' +
      '<div class="form-row"><label for="retry_backoff_sec">Retry backoff (seconds; a failed attempt waits, then goes behind other queued jobs)</label><input type="number" min="1" id="retry_backoff_sec" name="retry_backoff_sec" value="' +
      esc(String(s.retry_backoff_sec != null ? s.retry_backoff_sec : 15)) +
      '" /></div>' +
      '<div class="form-row"><label for="min_free_mb">Min free space (MB; refuse a split when the output volume has less)</label><input type="number" min="1" id="min_free_mb" name="min_free_mb" value="' +
      esc(String(s.min_free_mb != null ? s.min_free_mb : 256)) +
      '" /></div>' +
      '<div class="form-row"><label for="trusted_proxies">Trusted proxies (CIDR, one per line; empty ignores X-Forwarded-For and X-Real-IP)</label><textarea id="trusted_proxies" name="trusted_proxies" rows="3">' +
      esc(Array.isArray(s.trusted_proxies) ? s.trusted_proxies.join("\n") : "") +
      "</textarea></div>" +
      '<div class="checkbox-row"><input type="checkbox" name="metrics_enabled" id="metrics_enabled"' +
      (s.metrics_enabled ? " checked" : "") +
      ' /><label for="metrics_enabled">Expose Prometheus metrics at /api/v1/metrics (still requires a login or API key)</label></div>' +
      '<div class="checkbox-row"><input type="checkbox" name="copy_sidecar_assets" id="copy_sidecar_assets"' +
      (s.copy_sidecar_assets ? " checked" : "") +
      ' /><label for="copy_sidecar_assets">Copy sidecar artwork and rip logs</label></div>' +
      '<p class="muted">Off by default; copies cover/folder artwork and rip logs into published album folders. Only cover, folder, front and album .jpg/.png (up to 25 MiB) and *.log / *.accurip (up to 5 MiB) from the album folder itself; symlinks and hidden files are never copied. Subfolders require the option below.</p>' +
      '<div class="checkbox-row"><input type="checkbox" name="copy_artwork_dirs" id="copy_artwork_dirs"' +
      (s.copy_artwork_dirs ? " checked" : "") +
      ' /><label for="copy_artwork_dirs">Include artwork directories</label></div>' +
      '<p class="muted">Requires sidecar copying. Includes JPEG, PNG, TIFF and PDF files in Artwork, Art, Scans, Covers or Booklet folders. Existing size and count limits apply.</p>' +
      "<h2>Notifications</h2>" +
      '<div class="form-row"><label for="webhook_url">Webhook URL (empty disables it)</label><input type="url" id="webhook_url" name="webhook_url" value="' +
      esc(s.webhook_url || "") +
      '" /></div>' +
      '<div class="form-row"><label for="webhook_secret">Webhook signing secret (' +
      (s.webhook_secret_set ? "set; " : "") +
      'leave blank to keep)</label><input type="password" id="webhook_secret" name="webhook_secret" autocomplete="new-password" />' +
      '<p class="muted">When set, every webhook carries X-Cuearr-Timestamp, X-Cuearr-Delivery and X-Cuearr-Signature: sha256=HMAC-SHA256(secret, timestamp + "." + body).</p></div>' +
      '<div class="checkbox-row"><input type="checkbox" name="plex_refresh_enabled" id="plex_refresh_enabled"' +
      (s.plex_refresh_enabled ? " checked" : "") +
      ' /><label for="plex_refresh_enabled">Refresh a Plex library path after a successful import</label></div>' +
      '<div class="form-row"><label for="plex_url">Plex URL</label><input type="url" id="plex_url" name="plex_url" value="' +
      esc(s.plex_url || "") +
      '" /></div>' +
      '<div class="form-row"><label for="plex_token">Plex token (leave blank to keep)</label><input type="password" id="plex_token" name="plex_token" autocomplete="new-password" /></div>' +
      '<div class="form-row"><label for="plex_section">Plex library section id</label><input type="text" id="plex_section" name="plex_section" value="' +
      esc(s.plex_section || "") +
      '" /></div>' +
      '<div class="form-row"><label for="plex_path_from">Path Cuearr publishes</label><input type="text" id="plex_path_from" name="plex_path_from" value="' +
      esc(s.plex_path_from || "") +
      '" /></div>' +
      '<div class="form-row"><label for="plex_path_to">Same path as Plex sees it</label><input type="text" id="plex_path_to" name="plex_path_to" value="' +
      esc(s.plex_path_to || "") +
      '" /></div>' +
      '<div class="checkbox-row"><input type="checkbox" name="jellyfin_refresh_enabled" id="jellyfin_refresh_enabled"' +
      (s.jellyfin_refresh_enabled ? " checked" : "") +
      ' /><label for="jellyfin_refresh_enabled">Tell Jellyfin about the album folder after a successful import</label></div>' +
      '<div class="form-row"><label for="jellyfin_url">Jellyfin URL</label><input type="url" id="jellyfin_url" name="jellyfin_url" value="' +
      esc(s.jellyfin_url || "") +
      '" /></div>' +
      '<div class="form-row"><label for="jellyfin_api_key">Jellyfin API key (leave blank to keep)</label><input type="password" id="jellyfin_api_key" name="jellyfin_api_key" autocomplete="new-password" placeholder="' +
      (s.jellyfin_api_key_set ? "••••••••" : "") +
      '" /></div>' +
      '<p><button type="button" class="secondary" id="btn-jellyfin-test">Test Jellyfin connection</button></p>' +
      '<div id="jellyfin-test-msg"></div>' +
      '<div class="form-row"><label for="jellyfin_path_from">Path Cuearr publishes</label><input type="text" id="jellyfin_path_from" name="jellyfin_path_from" value="' +
      esc(s.jellyfin_path_from || "") +
      '" /></div>' +
      '<div class="form-row"><label for="jellyfin_path_to">Same path as Jellyfin sees it</label><input type="text" id="jellyfin_path_to" name="jellyfin_path_to" value="' +
      esc(s.jellyfin_path_to || "") +
      '" /></div>' +
      '<div class="checkbox-row"><input type="checkbox" name="navidrome_refresh_enabled" id="navidrome_refresh_enabled"' +
      (s.navidrome_refresh_enabled ? " checked" : "") +
      ' /><label for="navidrome_refresh_enabled">Start a Navidrome library scan after a successful import</label></div>' +
      '<div class="form-row"><label for="navidrome_url">Navidrome URL</label><input type="url" id="navidrome_url" name="navidrome_url" value="' +
      esc(s.navidrome_url || "") +
      '" /></div>' +
      '<div class="form-row"><label for="navidrome_username">Navidrome username</label><input type="text" id="navidrome_username" name="navidrome_username" value="' +
      esc(s.navidrome_username || "") +
      '" /></div>' +
      '<div class="form-row"><label for="navidrome_password">Navidrome password (leave blank to keep)</label><input type="password" id="navidrome_password" name="navidrome_password" autocomplete="new-password" placeholder="' +
      (s.navidrome_password_set ? "••••••••" : "") +
      '" /></div>' +
      '<p><button type="button" class="secondary" id="btn-navidrome-test">Test Navidrome connection</button></p>' +
      '<div id="navidrome-test-msg"></div>' +
      "<h2>Lidarr connector</h2>" +
      '<p class="muted">After a verified split, Cuearr can ask Lidarr to scan the album folder. Save the URL and API key before testing the connection.</p>' +
      '<div class="checkbox-row"><input type="checkbox" name="lidarr_import_enabled" id="lidarr_import_enabled"' +
      (s.lidarr_import_enabled ? " checked" : "") +
      ' /><label for="lidarr_import_enabled">Enable Lidarr import</label></div>' +
      '<div class="form-row"><label for="lidarr_url">Lidarr URL</label><input type="text" id="lidarr_url" name="lidarr_url" value="' +
      esc(s.lidarr_url || "") +
      '" /></div>' +
      '<div class="form-row"><label for="lidarr_api_key">Lidarr API key (leave blank to keep)</label><input type="password" id="lidarr_api_key" name="lidarr_api_key" autocomplete="new-password" placeholder="' +
      (s.lidarr_api_key_set ? "••••••••" : "") +
      '" /></div>' +
      '<div class="form-row"><label for="lidarr_poll_interval_sec">Poll interval (seconds, 0 disables polling)</label><input type="number" min="0" id="lidarr_poll_interval_sec" name="lidarr_poll_interval_sec" value="' +
      esc(String(s.lidarr_poll_interval_sec != null ? s.lidarr_poll_interval_sec : 300)) +
      '" /></div>' +
      '<div class="form-row"><label for="lidarr_queue_poll_interval_sec">Queue poller interval (seconds, 0 disables; minimum 30)</label><input type="number" min="0" id="lidarr_queue_poll_interval_sec" name="lidarr_queue_poll_interval_sec" value="' +
      esc(String(s.lidarr_queue_poll_interval_sec != null ? s.lidarr_queue_poll_interval_sec : 0)) +
      '" /><p class="muted">Without a webhook: reads the Lidarr queue for finished downloads stuck in import pending or blocked, and splits the CUE+image albums it finds there.</p></div>' +
      '<div class="form-row"><label for="lidarr_command_timeout_sec">Lidarr command timeout (seconds)</label><input type="number" min="30" id="lidarr_command_timeout_sec" name="lidarr_command_timeout_sec" value="' +
      esc(String(s.lidarr_command_timeout_sec || 600)) +
      '" /><p class="muted">How long to wait for one import scan. A long album can take more than two minutes. The same wait blocks a second scan of that job.</p></div>' +
      '<div class="form-row"><label for="lidarr_path_map">Path map (one from=&gt;to rule per line)</label><textarea id="lidarr_path_map" name="lidarr_path_map" rows="4" placeholder="/downloads=&gt;/data">' +
      esc(lidarrPathMap) +
      "</textarea></div>" +
      '<p><button type="button" class="secondary" id="btn-lidarr-test">Test Lidarr connection</button></p>' +
      '<div id="lidarr-test-msg"></div>' +
      '<div class="checkbox-row"><input type="checkbox" name="keep_pregap" id="keep_pregap"' +
      (s.pregap === "keep" ? " checked" : "") +
      ' /><label for="keep_pregap">Keep pregap audio as track 0 when the first song does not start at 00:00:00</label></div>' +
      "<h2>API access</h2>" +
      '<p class="muted">Optional API key sent as X-Api-Key (stored in this browser only).</p>' +
      '<div class="form-row"><label>Browser API key</label><input type="password" name="browser_api_key" autocomplete="off" value="' +
      esc(apiKey()) +
      '" /></div>' +
      "<h2>Auth</h2>" +
      '<div class="form-row"><label>New password (leave blank to keep)</label><input type="password" name="password" autocomplete="new-password" /></div>' +
      '<div class="form-row"><label>Server API key (leave blank to keep)</label><input type="password" name="api_key" autocomplete="off" placeholder="' +
      (auth.api_key_set ? "••••••••" : "") +
      '" /></div>' +
      '<p class="muted">Password configured: ' +
      (auth.password_configured ? "yes" : "no") +
      "</p>" +
      "<h2>OIDC</h2>" +
      '<div class="checkbox-row"><input type="checkbox" name="oidc_enabled" id="oidc_enabled"' +
      (auth.oidc_enabled ? " checked" : "") +
      ' /><label for="oidc_enabled">Enable OIDC login</label></div>' +
      '<div class="form-row"><label>Issuer URL</label><input type="text" name="oidc_issuer" value="' +
      esc(auth.oidc_issuer || "") +
      '" /></div>' +
      '<div class="form-row"><label>Client ID</label><input type="text" name="oidc_client_id" value="' +
      esc(auth.oidc_client_id || "") +
      '" /></div>' +
      '<div class="form-row"><label>Client secret (leave blank to keep)</label><input type="password" name="oidc_client_secret" autocomplete="off" placeholder="' +
      (auth.oidc_client_secret_set ? "••••••••" : "") +
      '" /></div>' +
      '<div class="form-row"><label>Redirect URL</label><input type="text" name="oidc_redirect_url" value="' +
      esc(auth.oidc_redirect_url || "") +
      '" /></div>' +
      '<div class="form-row"><label>Allowed email domains (comma-separated)</label><input type="text" name="oidc_domains" value="' +
      esc(domains) +
      '" /></div>' +
      '<p><a href="/api/v1/auth/oidc/login">Sign in with OIDC</a> (test provider redirect)</p>' +
      "<h2>Diagnostics</h2>" +
      '<p class="muted">Download a redacted snapshot for troubleshooting.</p>' +
      '<button type="button" class="secondary" id="btn-diagnostics">Download diagnostics</button>' +
      '<div id="settings-msg"></div>' +
      '<button type="submit">Save settings</button>' +
      "</form>";
    wireConnectionTest("lidarr", "Lidarr", "Lidarr accepted the API key.", "Lidarr did not accept the connection.");
    wireConnectionTest("jellyfin", "Jellyfin", "Jellyfin accepted the API key.", "Jellyfin did not accept the connection.");
    wireConnectionTest("navidrome", "Navidrome", "Navidrome accepted the credentials.", "Navidrome did not accept the connection.");
    document.getElementById("btn-diagnostics").onclick = async function () {
      const btn = document.getElementById("btn-diagnostics");
      btn.disabled = true;
      try {
        const diagnostics = await api("/api/v1/diagnostics");
        const blob = new Blob([JSON.stringify(diagnostics, null, 2) + "\n"], { type: "application/json" });
        const url = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = url;
        link.download = "cuearr-diagnostics.json";
        link.click();
        URL.revokeObjectURL(url);
      } catch (e) {
        alert(e.message);
      } finally {
        btn.disabled = false;
      }
    };
    document.getElementById("settings-form").onsubmit = async function (ev) {
      ev.preventDefault();
      const f = ev.target;
      const msg = document.getElementById("settings-msg");
      msg.innerHTML = "";
      const watchDirs = f.watch_dirs.value
        .split(/\r?\n/)
        .map(function (l) {
          return l.trim();
        })
        .filter(Boolean);
      const domainsRaw = f.oidc_domains.value.trim();
      const domainList = domainsRaw
        ? domainsRaw.split(",").map(function (d) {
            return d.trim();
          }).filter(Boolean)
        : [];
      const browserKey = f.browser_api_key.value.trim();
      if (browserKey) {
        localStorage.setItem(API_KEY_STORAGE, browserKey);
      } else {
        localStorage.removeItem(API_KEY_STORAGE);
      }
      let lidarrPathMap;
      let lidarrPollInterval;
      let lidarrQueuePollInterval;
      try {
        lidarrPathMap = parsePathMap(f.lidarr_path_map.value);
        lidarrPollInterval = parsePollInterval(f.lidarr_poll_interval_sec.value);
        lidarrQueuePollInterval =
          f.lidarr_queue_poll_interval_sec && String(f.lidarr_queue_poll_interval_sec.value).trim() !== ""
            ? parsePollInterval(f.lidarr_queue_poll_interval_sec.value)
            : 0;
      } catch (e) {
        msg.innerHTML = '<p class="msg err" role="alert">' + esc(e.message) + "</p>";
        return;
      }
      const body = {
        watch_dirs: watchDirs,
        out_dir: f.out_dir.value.trim(),
        in_place: f.in_place.checked,
        engine: "shntool",
        max_retries: parseInt(f.max_retries.value, 10) || 3,
        retry_backoff_sec: parseInt(f.retry_backoff_sec.value, 10) || 15,
        min_free_mb: parseInt(f.min_free_mb.value, 10) || 256,
        metrics_enabled: f.metrics_enabled.checked,
        copy_sidecar_assets: !!(f.copy_sidecar_assets && f.copy_sidecar_assets.checked),
        copy_artwork_dirs: !!(f.copy_artwork_dirs && f.copy_artwork_dirs.checked),
        trusted_proxies: f.trusted_proxies.value.split("\n").map(function (line) {
          return line.trim();
        }).filter(Boolean),
        webhook_url: f.webhook_url.value.trim(),
        plex_refresh_enabled: f.plex_refresh_enabled.checked,
        plex_url: f.plex_url.value.trim(),
        plex_section: f.plex_section.value.trim(),
        plex_path_from: f.plex_path_from.value.trim(),
        plex_path_to: f.plex_path_to.value.trim(),
        jellyfin_refresh_enabled: !!(f.jellyfin_refresh_enabled && f.jellyfin_refresh_enabled.checked),
        jellyfin_url: f.jellyfin_url ? f.jellyfin_url.value.trim() : "",
        jellyfin_path_from: f.jellyfin_path_from ? f.jellyfin_path_from.value.trim() : "",
        jellyfin_path_to: f.jellyfin_path_to ? f.jellyfin_path_to.value.trim() : "",
        navidrome_refresh_enabled: !!(f.navidrome_refresh_enabled && f.navidrome_refresh_enabled.checked),
        navidrome_url: f.navidrome_url ? f.navidrome_url.value.trim() : "",
        navidrome_username: f.navidrome_username ? f.navidrome_username.value.trim() : "",
        lidarr_url: f.lidarr_url.value.trim(),
        lidarr_import_enabled: f.lidarr_import_enabled.checked,
        lidarr_poll_interval_sec: lidarrPollInterval,
        lidarr_queue_poll_interval_sec: lidarrQueuePollInterval,
        lidarr_command_timeout_sec: parseInt(f.lidarr_command_timeout_sec.value, 10) || 600,
        lidarr_path_map: lidarrPathMap,
        pregap: f.keep_pregap.checked ? "keep" : "drop",
        auth: {
          oidc_enabled: f.oidc_enabled.checked,
          oidc_issuer: f.oidc_issuer.value.trim(),
          oidc_client_id: f.oidc_client_id.value.trim(),
          oidc_redirect_url: f.oidc_redirect_url.value.trim(),
          oidc_allowed_email_domains: domainList,
        },
      };
      if (f.password.value) {
        body.auth.password = f.password.value;
      }
      if (f.api_key.value) {
        body.auth.api_key = f.api_key.value;
      }
      if (f.oidc_client_secret.value) {
        body.auth.oidc_client_secret = f.oidc_client_secret.value;
      }
      if (f.lidarr_api_key.value) {
        body.lidarr_api_key = f.lidarr_api_key.value;
      }
      if (f.plex_token.value) {
        body.plex_token = f.plex_token.value;
      }
      if (f.webhook_secret && f.webhook_secret.value) {
        body.webhook_secret = f.webhook_secret.value;
      }
      if (f.jellyfin_api_key && f.jellyfin_api_key.value) {
        body.jellyfin_api_key = f.jellyfin_api_key.value;
      }
      if (f.navidrome_password && f.navidrome_password.value) {
        body.navidrome_password = f.navidrome_password.value;
      }
      try {
        await api("/api/v1/settings", { method: "PUT", body: body });
        msg.innerHTML = '<p class="msg ok">Saved.</p>';
        f.password.value = "";
        f.api_key.value = "";
        f.oidc_client_secret.value = "";
        f.lidarr_api_key.value = "";
        if (f.jellyfin_api_key) {
          f.jellyfin_api_key.value = "";
        }
        if (f.navidrome_password) {
          f.navidrome_password.value = "";
        }
        if (f.lidarr_api_key.placeholder || body.lidarr_api_key) {
          f.lidarr_api_key.placeholder = "••••••••";
        }
      } catch (e) {
        msg.innerHTML = '<p class="msg err" role="alert">' + esc(e.message) + "</p>";
      }
    };
  }

  function engineOpt(val, current) {
    const sel = val === normalizeEngine(current) ? " selected" : "";
    return '<option value="' + val + '"' + sel + ">" + val + "</option>";
  }

  function stopAutoRefresh() {
    if (refreshTimer !== null) {
      clearInterval(refreshTimer);
      refreshTimer = null;
    }
  }

  function startAutoRefresh(routeName) {
    stopAutoRefresh();
    if (document.visibilityState === "hidden") {
      return;
    }
    refreshTimer = setInterval(function () {
      refreshCurrentView(routeName);
    }, AUTO_REFRESH_MS);
  }

  async function refreshCurrentView(routeName) {
    if (refreshInFlight || document.visibilityState === "hidden" || route().name !== routeName) {
      return;
    }
    refreshInFlight = true;
    try {
      if (routeName === "dashboard") {
        await renderDashboard(false);
      } else if (routeName === "history") {
        await renderHistory(false);
      }
    } catch (e) {
      console.error("ERROR queue refresh failed", { route: routeName, error: e });
    } finally {
      refreshInFlight = false;
    }
  }

  function renderLogin() {
    el.view.innerHTML =
      '<div class="login-wrap card">' +
      "<h1>Log in</h1>" +
      '<form id="login-form">' +
      '<div class="form-row"><label for="login-password">Password</label><input type="password" id="login-password" name="password" autocomplete="current-password" required /></div>' +
      '<div id="login-msg"></div>' +
      '<button type="submit">Sign in</button>' +
      "</form>" +
      '<p class="muted" style="margin-top:1rem"><a href="/api/v1/auth/oidc/login">OIDC login</a></p>' +
      "</div>";
    document.getElementById("login-form").onsubmit = async function (ev) {
      ev.preventDefault();
      const msg = document.getElementById("login-msg");
      msg.innerHTML = "";
      const password = ev.target.password.value;
      try {
        await api("/api/v1/login", { method: "POST", body: { password: password } });
        location.hash = "#/";
      } catch (e) {
        msg.innerHTML = '<p class="msg err" role="alert">' + esc(e.message) + "</p>";
      }
    };
  }

  async function render() {
    stopAutoRefresh();
    const r = route();
    setNav(r.name === "job" ? "dashboard" : r.name);
    try {
      if (r.name === "login") {
        renderLogin();
        return;
      }
      if (r.name === "dashboard") {
        await renderDashboard();
        if (route().name === "dashboard") {
          startAutoRefresh("dashboard");
        }
        return;
      }
      if (r.name === "history") {
        await renderHistory();
        if (route().name === "history") {
          startAutoRefresh("history");
        }
        return;
      }
      if (r.name === "settings") {
        await renderSettings();
        return;
      }
      if (r.name === "job") {
        await renderJob(r.id);
        return;
      }
    } catch (e) {
      if (r.name !== "login") {
        el.view.innerHTML = '<p class="msg err" role="alert">' + esc(e.message) + "</p>";
      }
    }
  }

  el.logout.onclick = async function () {
    try {
      await api("/api/v1/logout", { method: "POST" });
    } catch (_) {
      /* still leave session UI even if network fails */
    }
    window.location.href = "/login";
  };

  window.addEventListener("hashchange", function () {
    stopAutoRefresh();
    render();
  });
  document.addEventListener("visibilitychange", function () {
    const current = route().name;
    if (document.visibilityState === "hidden") {
      stopAutoRefresh();
    } else if (current === "dashboard" || current === "history") {
      refreshCurrentView(current);
      startAutoRefresh(current);
    }
  });
  if (!location.hash) {
    location.hash = "#/";
  }
  render();
})();
