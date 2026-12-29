"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const {
  AUTO_REFRESH_MS,
  albumLabel,
  formatPathMap,
  normalizeEngine,
  parsePathMap,
  parsePollInterval,
  remediationHint,
} = require("./app.js");
const appSource = fs.readFileSync(path.join(__dirname, "app.js"), "utf8");

function browserAt(hash) {
  const requests = [];
  const listeners = {};
  const elements = new Map();
  const storage = new Map();
  function element(id) {
    if (!elements.has(id)) {
      elements.set(id, {
        innerHTML: "",
        classList: { toggle() {} },
        querySelectorAll() { return []; },
      });
    }
    return elements.get(id);
  }
  const location = { hash };
  vm.runInNewContext(appSource, {
    location,
    document: {
      getElementById: element,
      visibilityState: "visible",
      addEventListener() {},
    },
    window: { location, addEventListener(name, callback) { listeners[name] = callback; } },
    localStorage: {
      getItem(key) { return storage.get(key); },
      setItem(key, value) { storage.set(key, value); },
      removeItem(key) { storage.delete(key); },
    },
    FormData,
    setInterval() { return 1; },
    clearInterval() {},
    console: { info() {}, error() {} },
    alert(message) { throw new Error(message); },
    fetch(url, options) {
      return new Promise((resolve) => requests.push({ url, options, resolve }));
    },
  });
  return {
    requests,
    element,
    navigate(hash) { location.hash = hash; listeners.hashchange(); },
    respond(index, data) {
      assert.ok(requests[index], "missing request " + index);
      requests[index].resolve({
        ok: true,
        status: 200,
        headers: { get() { return "application/json"; } },
        async json() { return data; },
      });
    },
  };
}

function settle() { return new Promise(setImmediate); }

test("poll interval preserves disabled polling and rejects invalid values", function () {
  assert.equal(parsePollInterval("0"), 0);
  assert.equal(parsePollInterval("30"), 30);
  assert.equal(parsePollInterval(""), 300);
  for (const value of ["-1", "1.5", "invalid", "9007199254740992"]) {
    assert.throws(() => parsePollInterval(value), /whole number/);
  }
});

test("albumLabel returns the CUE parent directory on either path style", function () {
  assert.equal(albumLabel("/music/Massive Attack/Mezzanine/disc.cue"), "Mezzanine");
  assert.equal(albumLabel("D:\\Music\\Portishead\\Dummy\\album.cue"), "Dummy");
});

test("remediationHint maps common operational failures", function () {
  assert.match(remediationHint("permission denied writing tracks"), /permissions/i);
  assert.match(remediationHint("no space left on device"), /disk space/i);
  assert.match(remediationHint("insufficient free space"), /disk space/i);
  assert.match(remediationHint("insufficient free space: configured minimum 100 bytes, available 1 bytes"), /Min free space/i);
  assert.match(remediationHint("multiple CUE sheets found"), /one CUE/i);
  assert.match(remediationHint("image file not found: disc2.flac"), /every audio file/i);
  assert.match(remediationHint("ffmpeg is required to decode album.ape"), /Install ffmpeg/i);
  assert.match(remediationHint("single-track image disc.wav cannot be split by shntool"), /converts it with flac/i);
  assert.match(remediationHint("verification duration mismatch"), /source image and CUE/i);
});

test("remediationHint gives failed jobs a useful fallback", function () {
  assert.match(remediationHint("unexpected splitter exit"), /job log/i);
});

test("operational settings normalize legacy native engines", function () {
  assert.equal(normalizeEngine("native"), "shntool");
  assert.equal(normalizeEngine("shntool"), "shntool");
  assert.equal(AUTO_REFRESH_MS, 5000);
});

test("Lidarr path maps round-trip through from=>to text", function () {
  const rules = [
    { from: "C:\\downloads", to: "/downloads" },
    { from: "/music/source", to: "/music/import" },
  ];
  assert.deepEqual(parsePathMap(formatPathMap(rules)), rules);
  assert.deepEqual(parsePathMap("\n /from => /to \n"), [{ from: "/from", to: "/to" }]);
});

test("Lidarr path map rejects malformed rules", function () {
  assert.throws(() => parsePathMap("/source-only"), /line 1.*from=>to/i);
  assert.throws(() => parsePathMap("=> /target"), /line 1.*from=>to/i);
});

test("late job responses do not replace the login page", async function () {
  const browser = browserAt("#/jobs/old-job");
  browser.navigate("#/login");
  const login = browser.element("view").innerHTML;
  browser.respond(0, { id: "old-job" });
  browser.respond(1, {});
  await settle();
  assert.equal(browser.element("view").innerHTML, login);
});

test("late responses for a different job do not replace the current job", async function () {
  const browser = browserAt("#/jobs/old-job");
  browser.navigate("#/jobs/new-job");
  browser.respond(2, { id: "new-job", status: "running" });
  browser.respond(3, {});
  await settle();
  const current = browser.element("view").innerHTML;
  assert.match(current, /Job new-job/);
  browser.respond(0, { id: "old-job", status: "failed" });
  browser.respond(1, {});
  await settle();
  assert.equal(browser.element("view").innerHTML, current);
});

test("skipped imports can be requested again", async function () {
  const browser = browserAt("#/jobs/job-1");
  browser.respond(0, { id: "job-1", status: "completed", import_status: "skipped", import_error: "Lidarr import disabled or not configured" });
  browser.respond(1, { lidarr_import_enabled: true });
  await settle();
  const html = browser.element("view").innerHTML;
  assert.match(html, />Skipped</);
  assert.match(html, /Lidarr import disabled or not configured/);
  assert.match(html, /<button type="button" id="btn-import">Retry Lidarr import<\/button>/);
});

test("a finished job that was not imported explains the next step", async function () {
  const browser = browserAt("#/jobs/job-1");
  browser.respond(0, { id: "job-1", status: "completed", import_status: "none" });
  browser.respond(1, { lidarr_import_enabled: true });
  await settle();
  const html = browser.element("view").innerHTML;
  assert.match(html, />Not requested</);
  assert.match(html, /has not been asked to import/);
  assert.match(html, /<button type="button" id="btn-import">Request Lidarr import<\/button>/);
});

test("import button posts the request and renders its result", async function () {
  const browser = browserAt("#/jobs/job-1");
  const job = { id: "job-1", status: "completed", import_status: "failed", import_error: "Lidarr unavailable" };
  browser.respond(0, job);
  browser.respond(1, { lidarr_import_enabled: true });
  await settle();
  assert.match(browser.element("view").innerHTML, /Lidarr unavailable/);
  assert.match(browser.element("view").innerHTML, />Import failed</);
  assert.match(browser.element("view").innerHTML, /Retry Lidarr import/);
  const click = browser.element("btn-import").onclick();
  assert.equal(browser.requests[2].url, "/api/v1/jobs/job-1/import");
  assert.equal(browser.requests[2].options.method, "POST");
  browser.respond(2, { import_status: "imported" });
  await settle();
  browser.respond(3, { ...job, import_status: "imported", import_error: "" });
  browser.respond(4, { lidarr_import_enabled: true });
  await click;
  assert.match(browser.element("view").innerHTML, /status-imported/);
  assert.doesNotMatch(browser.element("view").innerHTML, /Lidarr unavailable/);
});

test("late settings responses do not replace another page", async function () {
  const browser = browserAt("#/settings");
  browser.navigate("#/login");
  const login = browser.element("view").innerHTML;
  browser.respond(0, { engine: "shntool" });
  await settle();
  assert.equal(browser.element("view").innerHTML, login);
});

test("settings submission preserves zero polling and sends connector values", async function () {
  const browser = browserAt("#/settings");
  browser.respond(0, { engine: "shntool", lidarr_poll_interval_sec: 0 });
  await settle();
  assert.match(browser.element("view").innerHTML, /id="lidarr_poll_interval_sec" name="lidarr_poll_interval_sec" value="0"/);
  const form = {};
  for (const name of ["watch_dirs", "out_dir", "in_place", "max_retries", "retry_backoff_sec", "min_free_mb",
    "metrics_enabled", "copy_sidecar_assets", "copy_artwork_dirs", "trusted_proxies", "webhook_url", "webhook_secret", "plex_refresh_enabled", "plex_url", "plex_token", "plex_section", "plex_path_from", "plex_path_to", "jellyfin_refresh_enabled", "jellyfin_url", "jellyfin_api_key", "jellyfin_path_from", "jellyfin_path_to", "navidrome_refresh_enabled", "navidrome_url", "navidrome_username", "navidrome_password", "lidarr_url",
    "lidarr_import_enabled", "lidarr_poll_interval_sec", "lidarr_queue_poll_interval_sec", "lidarr_command_timeout_sec", "lidarr_path_map", "keep_pregap", "oidc_domains",
    "browser_api_key", "oidc_enabled", "oidc_issuer", "oidc_client_id", "oidc_redirect_url",
    "password", "api_key", "oidc_client_secret", "lidarr_api_key"]) {
    form[name] = { value: "", checked: false };
  }
  form.trusted_proxies.value = "10.0.0.0/8\n";
  form.watch_dirs.value = "/watch\n /other ";
  form.out_dir.value = "/out";
  form.lidarr_url.value = "http://lidarr:8686";
  form.lidarr_import_enabled.checked = true;
  form.lidarr_poll_interval_sec.value = "0";
  form.lidarr_queue_poll_interval_sec.value = "120";
  form.lidarr_path_map.value = "/out=>/imports";
  form.jellyfin_refresh_enabled.checked = true;
  form.jellyfin_url.value = " http://jellyfin:8096 ";
  form.jellyfin_api_key.value = "jf-secret";
  form.navidrome_refresh_enabled.checked = true;
  form.navidrome_url.value = "http://navidrome:4533";
  form.navidrome_username.value = "admin";
  const submit = browser.element("settings-form").onsubmit({ preventDefault() {}, target: form });
  assert.equal(browser.requests[1].url, "/api/v1/settings");
  assert.equal(browser.requests[1].options.method, "PUT");
  const body = JSON.parse(browser.requests[1].options.body);
  assert.equal(body.lidarr_poll_interval_sec, 0);
  assert.equal(body.lidarr_queue_poll_interval_sec, 120);
  assert.equal(body.lidarr_import_enabled, true);
  assert.equal(body.pregap, "drop");
  assert.equal(body.lidarr_url, "http://lidarr:8686");
  assert.deepEqual(body.watch_dirs, ["/watch", "/other"]);
  assert.deepEqual(body.trusted_proxies, ["10.0.0.0/8"]);
  assert.deepEqual(body.lidarr_path_map, [{ from: "/out", to: "/imports" }]);
  assert.equal(Object.hasOwn(body, "lidarr_api_key"), false);
  assert.equal(body.jellyfin_refresh_enabled, true);
  assert.equal(body.jellyfin_url, "http://jellyfin:8096");
  assert.equal(body.jellyfin_api_key, "jf-secret");
  assert.equal(body.navidrome_refresh_enabled, true);
  assert.equal(body.navidrome_username, "admin");
  assert.equal(Object.hasOwn(body, "navidrome_password"), false);
  assert.equal(Object.hasOwn(body, "webhook_secret"), false, "blank webhook secret keeps the stored one");
  assert.equal(body.copy_sidecar_assets, false, "sidecar copy stays off unless ticked");
  browser.respond(1, {});
  await submit;
  assert.match(browser.element("settings-msg").innerHTML, /Saved/);
});

test("sidecar copy toggle is off by default, explained, and saved when ticked", async function () {
  const browser = browserAt("#/settings");
  browser.respond(0, { engine: "shntool" });
  await settle();
  const html = browser.element("view").innerHTML;
  assert.match(html, /name="copy_sidecar_assets" id="copy_sidecar_assets" \/>/);
  assert.match(html, /Off by default; copies cover\/folder artwork and rip logs into published album folders/);
  const form = {};
  for (const name of ["watch_dirs", "out_dir", "in_place", "max_retries", "retry_backoff_sec", "min_free_mb",
    "metrics_enabled", "copy_sidecar_assets", "copy_artwork_dirs", "trusted_proxies", "webhook_url", "plex_refresh_enabled", "plex_url", "plex_token", "plex_section", "plex_path_from", "plex_path_to", "lidarr_url",
    "lidarr_import_enabled", "lidarr_poll_interval_sec", "lidarr_queue_poll_interval_sec", "lidarr_command_timeout_sec", "lidarr_path_map", "keep_pregap", "oidc_domains",
    "browser_api_key", "oidc_enabled", "oidc_issuer", "oidc_client_id", "oidc_redirect_url",
    "password", "api_key", "oidc_client_secret", "lidarr_api_key"]) {
    form[name] = { value: "", checked: false };
  }
  form.copy_sidecar_assets.checked = true;
  form.copy_artwork_dirs.checked = true;
  const submit = browser.element("settings-form").onsubmit({ preventDefault() {}, target: form });
  const body = JSON.parse(browser.requests[1].options.body);
  assert.equal(body.copy_sidecar_assets, true);
  assert.equal(body.copy_artwork_dirs, true);
  browser.respond(1, {});
  await submit;
});

test("webhook secret is a write-only password field sent only when typed", async function () {
  const browser = browserAt("#/settings");
  browser.respond(0, { engine: "shntool", webhook_url: "https://hooks.example/x", webhook_secret_set: true });
  await settle();
  const html = browser.element("view").innerHTML;
  assert.match(html, /<input type="password" id="webhook_secret" name="webhook_secret" autocomplete="new-password" \/>/);
  assert.match(html, /Webhook signing secret \(set; leave blank to keep\)/);
  assert.match(html, /X-Cuearr-Signature: sha256=HMAC-SHA256/);
  const form = {};
  for (const name of ["watch_dirs", "out_dir", "in_place", "max_retries", "retry_backoff_sec", "min_free_mb",
    "metrics_enabled", "copy_sidecar_assets", "copy_artwork_dirs", "trusted_proxies", "webhook_url", "webhook_secret", "plex_refresh_enabled", "plex_url", "plex_token", "plex_section", "plex_path_from", "plex_path_to", "lidarr_url",
    "lidarr_import_enabled", "lidarr_poll_interval_sec", "lidarr_queue_poll_interval_sec", "lidarr_command_timeout_sec", "lidarr_path_map", "keep_pregap", "oidc_domains",
    "browser_api_key", "oidc_enabled", "oidc_issuer", "oidc_client_id", "oidc_redirect_url",
    "password", "api_key", "oidc_client_secret", "lidarr_api_key"]) {
    form[name] = { value: "", checked: false };
  }
  form.webhook_url.value = "https://hooks.example/x";
  form.webhook_secret.value = "whsec-typed";
  const submit = browser.element("settings-form").onsubmit({ preventDefault() {}, target: form });
  const body = JSON.parse(browser.requests[1].options.body);
  assert.equal(body.webhook_secret, "whsec-typed");
  browser.respond(1, {});
  await submit;
});

test("sidecar copy toggle renders checked when enabled", async function () {
  const browser = browserAt("#/settings");
  browser.respond(0, { engine: "shntool", copy_sidecar_assets: true, copy_artwork_dirs: true });
  await settle();
  assert.match(browser.element("view").innerHTML, /name="copy_sidecar_assets" id="copy_sidecar_assets" checked \/>/);
  assert.match(browser.element("view").innerHTML, /name="copy_artwork_dirs" id="copy_artwork_dirs" checked \/>/);
});

test("empty queue explains the next step", async function () {
  const browser = browserAt("#/");
  browser.respond(0, { jobs: [] });
  await settle();
  const html = browser.element("view").innerHTML;
  assert.match(html, /Nothing is queued yet/);
  assert.match(html, /troubleshooting\.md/);
});

test("dashboard counts completed Lidarr imports outside the active queue", async function () {
  const browser = browserAt("#/");
  browser.respond(0, {
    jobs: [
      { id: "import-failed-job", status: "completed", import_status: "failed", cue_path: "/album/a.cue", engine: "shntool" },
      { id: "still-running", status: "running", import_status: "none", cue_path: "/album/b.cue", engine: "shntool" },
    ],
  });
  await settle();
  const html = browser.element("view").innerHTML;
  assert.match(html, /Lidarr import/);
  assert.match(html, /<div class="n">1<\/div><div class="l">Import failed<\/div>/);
  assert.match(html, /still-running/);
  assert.doesNotMatch(html, /import-failed-job/);
});

test("settings and login expose labelled controls", async function () {
  const settings = browserAt("#/settings");
  settings.respond(0, { engine: "shntool" });
  await settle();
  const html = settings.element("view").innerHTML;
  for (const id of ["watch_dirs", "out_dir", "engine", "max_retries", "trusted_proxies", "lidarr_url", "lidarr_command_timeout_sec", "lidarr_poll_interval_sec"]) {
    assert.match(html, new RegExp('<label for="' + id + '">'));
    assert.match(html, new RegExp('id="' + id + '"'));
  }
  const login = browserAt("#/login");
  await settle();
  const loginHTML = login.element("view").innerHTML;
  assert.match(loginHTML, /<label for="login-password">/);
  assert.match(loginHTML, /id="login-password"/);
  assert.match(loginHTML, /type="submit"/);
});

test("publishing jobs remain visible in the active queue", async function () {
  const browser = browserAt("#/");
  browser.respond(0, { jobs: [{ id: "publishing-job", status: "publishing", cue_path: "/album/album.cue", engine: "shntool" }] });
  await settle();
  assert.match(browser.element("view").innerHTML, /publishing-job/);
  assert.match(browser.element("view").innerHTML, /status-publishing/);
});

for (const [kind, name, okResult, failResult] of [
  ["jellyfin", "Jellyfin", { ok: true, message: "Jellyfin accepted the API key (den 10.10.3)." }, { ok: false, error: "jellyfin returned HTTP 401" }],
  ["navidrome", "Navidrome", { ok: true, message: "Navidrome accepted the credentials." }, { ok: false, error: "navidrome ping failed: subsonic error 40" }],
  ["lidarr", "Lidarr", { ok: true, message: "Lidarr accepted the API key." }, { ok: false, error: "lidarr returned HTTP 401" }],
]) {
  test(name + " test button posts to its endpoint and renders success and failure", async function () {
    const browser = browserAt("#/settings");
    browser.respond(0, { engine: "shntool", jellyfin_api_key_set: true, navidrome_password_set: true });
    await settle();
    const html = browser.element("view").innerHTML;
    assert.match(html, new RegExp('id="btn-' + kind + '-test">Test ' + name + " connection<"));
    assert.match(html, new RegExp('id="' + kind + '-test-msg"'));
    const btn = browser.element("btn-" + kind + "-test");
    const msg = browser.element(kind + "-test-msg");
    let click = btn.onclick();
    assert.equal(btn.disabled, true);
    assert.match(msg.innerHTML, new RegExp("Contacting " + name));
    assert.equal(browser.requests[1].url, "/api/v1/" + kind + "/test");
    assert.equal(browser.requests[1].options.method, "POST");
    browser.respond(1, okResult);
    await click;
    assert.equal(btn.disabled, false);
    assert.match(msg.innerHTML, /class="msg ok"/);
    assert.ok(msg.innerHTML.includes(okResult.message));
    click = btn.onclick();
    browser.respond(2, failResult);
    await click;
    assert.match(msg.innerHTML, /class="msg err" role="alert"/);
    assert.ok(msg.innerHTML.includes(failResult.error));
  });
}

test("connection test escapes server-provided error text", async function () {
  const browser = browserAt("#/settings");
  browser.respond(0, { engine: "shntool" });
  await settle();
  const click = browser.element("btn-jellyfin-test").onclick();
  browser.respond(1, { ok: false, error: "<img src=x onerror=alert(1)>" });
  await click;
  const html = browser.element("jellyfin-test-msg").innerHTML;
  assert.doesNotMatch(html, /<img/);
  assert.match(html, /&lt;img/);
});
