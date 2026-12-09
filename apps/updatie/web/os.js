// Updatie: the System update tab (Windows version updates, Linux and macOS updates).
// Part of the free Tinkerie maker suite · by nrmluvdev
(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const api = (path, body) => fetch(path, {
    method: body === undefined ? "GET" : "POST",
    headers: { "X-Updatie": "1", "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  }).then((r) => { if (!r.ok) return r.text().then((t) => { throw new Error(t || r.status); }); return r.json(); });
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };

  let st = null, lastSeq = -1, started = false, info = {}, timer = null;
  window.updatieTab = "drivers";

  function showTab(name) {
    window.updatieTab = name;
    document.querySelectorAll(".tabs button").forEach((b) => b.classList.toggle("on", b.dataset.tab === name));
    $("tab-drivers").hidden = name !== "drivers";
    $("tab-system").hidden = name !== "system";
    $("report").hidden = name !== "drivers";
    if (name === "system" && !started) { started = true; window.osCheck(); poll(); }
  }
  document.querySelectorAll(".tabs button").forEach((b) => b.onclick = () => showTab(b.dataset.tab));

  window.osCheck = async () => { try { await api("/api/os/check", {}); lastSeq = -1; } catch (e) { alert(e.message); } };

  async function poll() {
    try { st = await api("/api/os/state"); render(); } catch (e) { /* closing */ }
    setTimeout(poll, st && st.busy ? 600 : 2500);
  }

  const kindLabel = { feature: "New version", release: "New release", packages: "Packages", quality: "Update", installer: "Installer" };
  const stateText = { done: "Done", failed: "Failed", downloading: "Downloading…", installing: "Installing…", skipped: "Skipped", waiting: "Waiting" };

  function render() {
    if (!st || st.seq === lastSeq) { restartTimer(); return; }
    lastSeq = st.seq;
    const i = st.info || {};
    $("rescan").disabled = false;
    const title = $("osTitle"), sub = $("osSub"), btn = $("osInstall");
    const phaseText = { checking: "Checking your system…", fixing: "Fixing settings…", installing: "Installing…" };
    if (st.busy) {
      title.textContent = phaseText[st.phase] || "Working…";
      sub.textContent = st.phase === "installing" ? "Please keep the computer on and plugged in. It will not restart by itself." : "This can take a minute or two.";
      $("osNote").textContent = "";
      btn.disabled = true;
    } else if (st.phase === "error") {
      title.textContent = "Something went wrong";
      sub.textContent = st.error;
      $("osNote").textContent = "";
      btn.disabled = !st.checked;
    } else if (st.checked) {
      title.textContent = (i.name || "This system") + (i.version ? " " + i.version : "");
      const pending = st.updates.filter((u) => u.state !== "done");
      sub.textContent = st.summary ? st.summary
        : pending.length ? (i.upToDate ? "" : "A newer version is available: " + (i.newest || "")) || pending.length + " update" + (pending.length === 1 ? "" : "s") + " available"
        : i.upToDate ? "You're on the newest version Updatie knows about." : "Nothing to install.";
      $("osNote").textContent = i.note || "";
      $("osNote").className = "hero-sub" + (i.support === "ended" ? " bad" : "");
      btn.disabled = !st.updates.some((u) => u.selected && u.state !== "done");
    }
    // one bar for the whole run
    const showBar = st.busy || (st.phase === "done" && (st.run === "install" || st.run === "fix"));
    $("osProgress").hidden = !showBar;
    $("osBarWrap").classList.toggle("busy", !!st.busy);
    $("osBarWrap").setAttribute("aria-valuenow", st.percent);
    $("osBarFill").style.width = st.percent + "%";
    $("osCurrent").textContent = st.percent + "%" + (st.stage ? "  ·  " + st.stage : "");
    $("osStop").hidden = st.phase !== "installing";
    const nSel = st.updates.filter((u) => u.selected && u.state !== "done").length;
    btn.textContent = nSel ? "Update now (" + nSel + ")" : "Update now";

    // blockers
    const blockers = st.blockers.filter((b) => b.severity !== "info");
    $("osBlockCard").hidden = !blockers.length;
    const fixable = blockers.filter((b) => b.fixable && !b.fixed);
    $("osFixAll").hidden = !fixable.length;
    $("osFixAll").disabled = st.busy;
    $("osBlockCount").textContent = blockers.length + " found";
    const bl = $("osBlockers");
    bl.textContent = "";
    for (const b of blockers) {
      const li = el("li");
      li.append(el("span", "dot " + (b.fixed ? "okdot" : b.severity)));
      const t = el("div", "t");
      t.append(el("b", "", b.title));
      if (b.detail) t.append(el("small", "", b.detail));
      if (b.message) t.append(el("small", b.fixed ? "good" : "badtxt", b.message));
      li.append(t);
      if (b.fixable && !b.fixed) {
        const f = el("button", "btn", "Fix");
        f.disabled = st.busy;
        f.onclick = async () => { try { await api("/api/os/fix", { ids: [b.id] }); lastSeq = -1; } catch (e) { alert(e.message); } };
        li.append(f);
      } else if (b.fixed) li.append(el("span", "st done", "Fixed"));
      bl.append(li);
    }

    // readiness
    $("osChecksCard").hidden = !st.checks.length;
    const cl = $("osChecks");
    cl.textContent = "";
    for (const c of st.checks) {
      const li = el("li");
      li.append(el("span", "dot " + (c.ok ? "okdot" : "block")));
      const t = el("div", "t");
      t.append(el("b", "", c.name));
      if (c.detail) t.append(el("small", "", c.detail));
      li.append(t);
      li.append(el("span", "st " + (c.ok ? "done" : "failed"), c.ok ? "OK" : "Not met"));
      cl.append(li);
    }

    // updates
    $("osUpdCard").hidden = !st.updates.length;
    $("osUpdCount").textContent = st.updates.length + " found";
    const ul = $("osUpdates");
    ul.textContent = "";
    for (const u of st.updates) {
      const li = el("li");
      const cb = el("input");
      cb.type = "checkbox";
      cb.checked = !!u.selected;
      cb.disabled = st.busy || u.state === "done";
      cb.title = "Include this";
      cb.setAttribute("aria-label", "Include " + u.title);
      cb.onchange = async () => { u.selected = cb.checked; btn.disabled = !st.updates.some((x) => x.selected && x.state !== "done"); };
      li.append(cb);
      const t = el("div", "t");
      const head = el("b", "", u.title);
      t.append(head);
      const meta = [kindLabel[u.kind] || u.kind, u.version, u.sizeMB ? Math.round(u.sizeMB) + " MB" : "", u.recommended ? "Recommended" : ""].filter(Boolean).join(" · ");
      t.append(el("small", "", meta));
      if (u.note) t.append(el("small", "", u.note));
      if (u.message) t.append(el("small", u.state === "failed" ? "badtxt" : "good", u.message));
      li.append(t);
      li.append(el("span", "st " + (u.state || ""), (stateText[u.state] || "") + (u.state === "done" && u.restart ? " (restart to finish)" : "")));
      ul.append(li);
    }

    // restart (never automatic)
    const need = st.restartNeeded;
    $("osRestart").hidden = !(need && !st.busy);
    if (need && !st.busy) {
      $("osRestartTitle").textContent = st.restartAt ? "Restarting soon" : "Restart when you're ready";
      $("osRestartSub").textContent = st.restartAt ? "" : (st.finalStep || "A restart finishes the update.") + " Updatie will not restart the computer for you.";
      $("osRestartNow").hidden = !!st.restartAt;
      $("osRestartCancel").hidden = !st.restartAt;
    }
    restartTimer();

    $("osNotesCard").hidden = !st.notes.length;
    const nl = $("osNotes");
    nl.textContent = "";
    for (const n of st.notes) nl.append(el("li", "", n));
    $("osLog").textContent = st.log.join("\n");
  }

  function restartTimer() {
    clearInterval(timer);
    if (st && st.restartAt && !st.busy) {
      const upd = () => {
        const s = Math.max(0, Math.round((new Date(st.restartAt) - Date.now()) / 1000));
        $("osRestartSub").textContent = "Restarting in " + s + " seconds. Press Cancel restart to stop it.";
      };
      upd();
      timer = setInterval(upd, 500);
    }
  }

  $("osInstall").onclick = async () => {
    const ids = st.updates.filter((u) => u.selected && u.state !== "done").map((u) => u.id);
    if (!ids.length) return;
    const big = st.updates.some((u) => ids.includes(u.id) && (u.kind === "feature" || u.kind === "release"));
    if (big && !confirm("This installs a whole new version of the system. It can take an hour or more and needs the computer to stay on. Your files and apps are kept, but a backup is wise. Continue?")) return;
    $("osInstall").disabled = true;
    try { await api("/api/os/install", { ids }); lastSeq = -1; } catch (e) { alert(e.message); }
  };
  $("osFixAll").onclick = async () => {
    if (!confirm("Remove these settings? Updatie saves a copy of each one first (a .reg file in its Updatie folder), so they can be put back.")) return;
    try { await api("/api/os/fix", { ids: [] }); lastSeq = -1; } catch (e) { alert(e.message); }
  };
  $("osStop").onclick = () => api("/api/os/cancel", {});
  $("osRestartNow").onclick = async () => {
    const msg = st.finalStep && /right away/.test(st.finalStep)
      ? "The computer restarts right away to install the upgrade. Save your work first. Continue?"
      : "Restart the computer in 60 seconds? Save your work first. You can cancel the restart until then.";
    if (!confirm(msg)) return;
    try { await api("/api/os/restart", { delay: 60 }); lastSeq = -1; } catch (e) { alert(e.message); }
  };
  $("osRestartCancel").onclick = async () => { try { await api("/api/os/restart-cancel", {}); lastSeq = -1; } catch (e) { alert(e.message); } };

  // on Linux and macOS the system tab is the useful one, so open it first
  fetch("/api/info", { headers: { "X-Updatie": "1" } }).then((r) => r.json()).then((x) => {
    info = x;
    if (x.os !== "windows" && !x.demo) showTab("system");
  }).catch(() => {});
  window.updatieShowTab = showTab;
})();
