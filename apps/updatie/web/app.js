// Updatie window · part of the free Tinkerie maker suite · by nrmluvdev
(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const api = (path, body) => fetch(path, {
    method: body === undefined ? "GET" : "POST",
    headers: { "X-Updatie": "1", "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  }).then((r) => { if (!r.ok) return r.text().then((t) => { throw new Error(t || r.status); }); return r.json(); });
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };

  let info = {}, st = null, filter = "per", lastSeq = -1, tick = null;
  const order = ["scanning", "searching", "restorepoint", "installing", "verifying"];

  // the connection to the app: when this window closes, Updatie quits
  try { new EventSource("/api/events"); } catch (e) { /* ignore */ }

  async function init() {
    info = await api("/api/info");
    $("ver").textContent = "Updatie " + info.version;
    banners();
    await api("/api/check", {}); // scan as soon as the window opens
    poll();
  }

  function banners() {
    const b = $("banners");
    b.textContent = "";
    if (info.demo) b.append(banner("Demo mode: these are made-up devices and nothing is really installed or restarted.", "warn"));
    else if (!info.canInstall) b.append(banner("Updatie can list this computer's hardware, but downloading and installing drivers only works on Windows.", "warn"));
    else if (!info.admin) b.append(banner("Updatie isn't running as administrator, so it can scan but can't install drivers. Close it, open it again and choose Yes when Windows asks.", "err"));
  }
  const banner = (t, c) => el("div", "banner " + (c || ""), t);

  async function poll() {
    try { st = await api("/api/state"); render(); } catch (e) { /* app closing */ }
    setTimeout(poll, st && st.busy ? 600 : 2500);
  }

  function counts() {
    const per = st.devices.filter((d) => d.peripheral);
    const bad = st.devices.filter((d) => d.peripheral && d.status !== "ok" && d.status !== "disabled");
    return { per, bad, old: bad.filter((d) => d.status === "outdated"), miss: bad.filter((d) => d.status === "missing" || d.status === "problem") };
  }

  function render() {
    if (!st || st.seq === lastSeq) { restartTimer(); return; }
    lastSeq = st.seq;
    const c = counts(), n = st.updates.filter((u) => u.state !== "done").length;
    const title = $("heroTitle"), sub = $("heroSub"), fix = $("fix");
    $("rescan").disabled = st.busy;
    $("stop").hidden = st.phase !== "installing";
    if (st.busy) {
      title.textContent = { scanning: "Scanning your devices…", searching: "Looking for drivers…", restorepoint: "Making a restore point…", installing: "Installing drivers…", verifying: "Checking again…" }[st.phase] || "Working…";
      sub.textContent = st.phase === "installing" ? "Please keep the computer on. It will not restart by itself." : "This can take a minute or two.";
      fix.disabled = true;
    } else if (st.phase === "error") {
      title.textContent = "Something went wrong";
      sub.textContent = st.error;
      fix.disabled = !info.canInstall || !info.admin;
    } else if (st.summary) {
      title.textContent = st.summary.failed ? "Done, with some problems" : "All done";
      sub.textContent = st.summary.text;
      fix.disabled = !n || !info.canInstall;
    } else if (st.scanned) {
      title.textContent = c.per.length + " devices found" + (n ? ", " + n + " driver" + (n === 1 ? "" : "s") + " to install" : "");
      const bits = [];
      if (c.old.length) bits.push(c.old.length + " out of date");
      if (c.miss.length) bits.push(c.miss.length + " missing or faulty");
      sub.textContent = !info.canInstall ? "Hardware listed below." : st.searchError ? st.searchError : (bits.join(", ") || "Every driver is up to date.");
      fix.disabled = !n || !info.canInstall || !info.admin;
    }
    fix.textContent = n ? "Update all drivers (" + n + ")" : "Update all drivers";

    // steps
    const steps = $("steps");
    steps.hidden = !(st.busy || st.phase === "done" && st.summary);
    const idx = order.indexOf(st.phase);
    steps.querySelectorAll("li").forEach((li) => {
      const i = order.indexOf(li.dataset.p);
      li.className = st.busy ? (i < idx ? "past" : i === idx ? "now" : "") : "past";
    });
    const inst = st.updates.filter((u) => u.selected && u.state);
    const doneN = inst.filter((u) => ["done", "failed", "skipped"].includes(u.state)).length;
    $("barWrap").hidden = !inst.length;
    $("barFill").style.width = inst.length ? Math.round(100 * (doneN + (st.phase === "installing" ? 0.5 : 0)) / inst.length) + "%" : "0";
    const cur = st.updates.find((u) => u.state === "downloading" || u.state === "installing");
    $("current").textContent = cur ? (cur.state === "downloading" ? "Downloading " : "Installing ") + cur.title + "  (" + (doneN + 1) + " of " + inst.length + ")" : "";

    // restart card: only after a run, never automatic
    const need = st.rebootNeeded || st.rebootPending;
    $("restart").hidden = !(need && !st.busy);
    if (need && !st.busy) {
      const waiting = st.updates.filter((u) => u.reboot).map((u) => u.title);
      $("restartTitle").textContent = st.rebootAt ? "Restarting soon" : "Restart when you're ready";
      $("restartSub").textContent = st.rebootAt ? "" : (waiting.length ? "A restart finishes: " + waiting.join("; ") + "." : "Windows has a restart waiting.") + " Updatie will not restart the computer for you.";
      $("restartNow").hidden = !!st.rebootAt;
      $("restartCancel").hidden = !st.rebootAt;
    }
    restartTimer();

    // available drivers
    $("updatesCard").hidden = !st.updates.length;
    $("updCount").textContent = st.updates.length + " found";
    const ul = $("updates");
    ul.textContent = "";
    for (const u of st.updates) {
      const li = el("li");
      const t = el("div", "t");
      t.append(el("b", "", u.title));
      t.append(el("small", "", [u.devices && u.devices.length ? "For: " + u.devices.join(", ") : "No matching device in the list", u.date, u.sizeMB ? u.sizeMB + " MB" : ""].filter(Boolean).join(" · ")));
      if (u.message) t.append(el("small", "", " — " + u.message));
      li.append(t);
      const s = el("span", "st " + (u.state || ""), { done: u.reboot ? "Installed (restart to finish)" : "Installed", failed: "Failed", downloading: "Downloading…", installing: "Installing…", skipped: "Skipped", waiting: "Waiting" }[u.state] || "");
      li.append(s);
      ul.append(li);
    }

    devices();
    $("log").textContent = st.log.join("\n");
  }

  function devices() {
    const q = $("q").value.trim().toLowerCase();
    const box = $("devices");
    box.textContent = "";
    let list = st.devices.filter((d) => filter === "all" || (filter === "per" && d.peripheral) || (filter === "attn" && d.status !== "ok"));
    if (q) list = list.filter((d) => (d.name + " " + d.maker + " " + d.category + " " + d.provider).toLowerCase().includes(q));
    if (!list.length) { box.append(el("div", "empty", st.scanned ? "No devices to show here." : "Scanning…")); return; }
    let cat = null;
    for (const d of list) {
      if (d.category !== cat) { cat = d.category; box.append(el("h3", "", cat)); }
      const row = el("div", "dev " + d.status);
      row.append(el("span", "dot"));
      const m = el("div", "main");
      m.append(el("div", "name", d.name));
      const meta = [d.maker, d.version ? "Driver " + d.version + (d.date ? " (" + d.date + ")" : "") + (d.provider ? " by " + d.provider : "") : "", d.status !== "ok" && d.problem ? d.problem : ""].filter(Boolean);
      m.append(el("div", "meta", meta.join(" · ")));
      if (d.updateIds && d.updateIds.length) {
        const u = st.updates.find((x) => x.id === d.updateIds[0]);
        if (u && u.state !== "done") m.append(el("div", "meta", "Available: " + u.title));
      }
      if (d.status === "missing" && !(d.updateIds && d.updateIds.length) && d.hwids && d.hwids[0]) m.append(el("div", "meta", "No driver offered by Windows Update yet. Hardware ID: " + d.hwids[0]));
      row.append(m);
      row.append(el("span", "tag", { ok: "OK", outdated: "Update available", missing: "No driver", problem: "Problem", disabled: "Turned off" }[d.status] || d.status));
      box.append(row);
    }
  }

  let timer = null;
  function restartTimer() {
    clearInterval(timer);
    if (st && st.rebootAt && !st.busy) {
      const upd = () => {
        const s = Math.max(0, Math.round((new Date(st.rebootAt) - Date.now()) / 1000));
        $("restartSub").textContent = "Restarting in " + s + " seconds. Press Cancel restart to stop it.";
      };
      upd();
      timer = setInterval(upd, 500);
    }
  }

  $("fix").onclick = async () => {
    $("fix").disabled = true;
    try { await api("/api/fix", {}); lastSeq = -1; } catch (e) { alert(e.message); }
  };
  $("rescan").onclick = async () => { if (window.updatieTab === "system") return window.osCheck(); try { await api("/api/check", {}); lastSeq = -1; } catch (e) { alert(e.message); } };
  $("stop").onclick = () => api("/api/cancel", {});
  $("restartNow").onclick = async () => {
    if (!confirm("Restart the computer in 60 seconds? Save your work first. You can cancel the restart until then.")) return;
    try { await api("/api/reboot", { delay: 60 }); lastSeq = -1; } catch (e) { alert(e.message); }
  };
  $("restartCancel").onclick = async () => { try { await api("/api/reboot-cancel", {}); lastSeq = -1; } catch (e) { alert(e.message); } };
  $("q").oninput = () => st && devices();
  document.querySelectorAll(".seg button").forEach((b) => b.onclick = () => {
    document.querySelectorAll(".seg button").forEach((x) => x.classList.toggle("on", x === b));
    filter = b.dataset.f;
    if (st) devices();
  });
  init();
})();
