/* Karigar weight ledger: the local interface.
 * Every figure is worked out by the Go package behind /api. This file sends
 * what was typed and draws the answers, always as text and never as markup. */
(function () {
  "use strict";

  function byId(id) { return document.getElementById(id); }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function put(parent) { for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]); return parent; }
  function dec(n, places) { // whole units to decimals, without a float
    var s = String(Math.abs(n)).padStart(places + 1, "0");
    return (n < 0 ? "-" : "") + s.slice(0, -places) + "." + s.slice(-places);
  }
  function g(mg) { return dec(mg, 3); }
  function when(stamp) { return stamp ? stamp.slice(0, 16).replace("T", " ") : ""; }
  function button(label, about, onClick) {
    var b = el("button", "tbtn", label);
    b.type = "button"; b.setAttribute("aria-label", label + ": " + about); b.addEventListener("click", onClick);
    return b;
  }
  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg; box.className = "flash " + (level || ""); box.hidden = !msg;
    if (msg) box.scrollIntoView({ block: "nearest" });
  }
  function nowStamp() { var d = new Date(); return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16); }
  function sentence(text) { return text.charAt(0).toUpperCase() + text.slice(1).replace(/\.$/, "") + "."; }
  function chip(level, words) { return el("span", "chip " + level, words); }

  var S = null;
  function find(list, id) { return list.filter(function (x) { return x.id === Number(id); })[0]; }
  function job(id) { return find(S.jobs, id); }
  function label(j) { return j.terms.code + " · " + j.karigar + " · " + j.terms.what + " (" + j.material + ")"; }
  var WHICH = {
    open: function (j) { return !j.closed; },
    unsettled: function (j) { return j.closed && j.unsettled !== 0; }
  };

  function api(path, body) {
    var opts = body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {};
    return fetch(path, opts).then(function (res) {
      return res.json().then(function (data) {
        if (!res.ok) throw new Error(data.error || "the program answered " + res.status);
        return data;
      });
    }, function () { throw new Error("The program is not answering. Check that it is still running"); });
  }

  function load() {
    return api("api/state").then(function (s) { S = s; draw(); }).catch(function (e) { flash("Could not load the register. " + sentence(e.message), "bad"); });
  }

  /* ---------- asking ---------- */

  // ask resolves to null when the user goes back, or to the reason typed.
  function ask(title, text, yes, wantReason) {
    var d = byId("ask");
    byId("ask-title").textContent = title; byId("ask-text").textContent = text; byId("ask-yes").textContent = yes;
    byId("ask-field").hidden = !wantReason;
    byId("ask-reason").required = !!wantReason; byId("ask-reason").value = "";
    d.returnValue = "no"; d.showModal();
    return new Promise(function (done) {
      d.addEventListener("close", function () { done(d.returnValue === "yes" ? byId("ask-reason").value : null); }, { once: true });
    });
  }

  /* ---------- sending ---------- */

  function send(entry) {
    entry.by = byId("by").value;
    return api("api/entry", entry).then(function (res) {
      if (!res.confirm) return res.entry;
      return ask("Is this right?", "Not saved yet: " + res.confirm.replace(/[.?]$/, "") + (/\?$/.test(res.confirm) ? "?" : "."), "Save it anyway").then(function (yes) {
        if (yes === null) return null;
        entry.confirm = true;
        return send(entry);
      });
    });
  }

  function saved(e, words) {
    return load().then(function () {
      var line = [].concat.apply([], S.accounts.map(function (a) { return a.lines; })).filter(function (l) { return l.entry.seq === e.seq; })[0];
      var j = job(e.job), over = j && !j.closed && j.loss < 0;
      flash(words + (line ? " " + line.code + ": " + sentence(line.text) : "") + (over ? " More has come back on this job than was issued. Check the entries." : ""), over ? "bad" : "ok");
    });
  }

  function resetForm(form) {
    form.reset(); form.replacing = null;
    form.querySelectorAll("select[data-job]").forEach(function (s) { s.disabled = false; });
    form.querySelector(".fixing").hidden = true;
    form.querySelector(".fixing input").required = false;
    form.timed = false;
    freshen();
    shape();
  }

  // A page left open all day must not stamp an evening run with the morning's
  // time, so a time the user has not set follows the clock.
  function freshen() {
    document.querySelectorAll("form[data-kind]").forEach(function (f) { if (!f.timed) f.elements.at.value = nowStamp(); });
  }

  document.querySelectorAll("form[data-kind]").forEach(function (form) {
    var kind = form.dataset.kind;
    var box = el("div", "fixing"), input = el("input"), l = el("label", null, "Why is it being changed"), f = el("div", "field");
    box.hidden = true; input.type = "text"; input.maxLength = 300; input.id = kind + "-reason"; l.htmlFor = input.id;
    put(box, el("p"), put(f, l, input), button("Stop correcting", "leave the entry as it is", function () { resetForm(form); }));
    form.insertBefore(box, form.firstChild);

    form.elements.at.addEventListener("input", function () { form.timed = true; });
    form.addEventListener("submit", function (ev) {
      ev.preventDefault();
      freshen();
      var fields = {};
      form.querySelectorAll("[name]").forEach(function (n) { if (!n.disabled && n.name !== "at") fields[n.name] = n.value; });
      var pick = form.querySelector("select[data-job]");
      var save = form.querySelector("[type=submit]");
      save.disabled = true;
      send({ kind: kind, job: pick ? Number(pick.value) : 0, at: form.elements.at.value, fields: fields, replace: form.replacing || 0, reason: input.value }).then(function (e) {
        if (!e) return null;
        resetForm(form);
        return saved(e, "Saved as entry #" + e.seq + ".").then(function () {
          if (pick) choose(pick, String(e.job));
          if (kind === "job") choose(byId("issue-job"), String(e.job));
          shape();
        });
      }).catch(function (e) { flash("Not saved. " + sentence(e.message), "bad"); }).then(function () { save.disabled = false; });
    });
  });

  /* ---------- correcting and removing ---------- */

  var HOME = { karigar: "karigars", job: "jobs", issue: "issue", return: "return", settle: "close" };

  function typed(e) {
    switch (e.kind) {
    case "karigar": return e.person;
    case "job": return Object.assign({}, e.terms, { karigar: String(e.terms.karigar), wastage: dec(e.terms.wastage, 3), step: String(e.terms.step) });
    case "settle": return Object.assign({}, e.settle, { which: e.settle.from ? "short" : "excess", weight: g(e.settle.gross || e.settle.weight), purity: e.settle.purity ? dec(e.settle.purity, 2) : "" });
    default: return Object.assign({}, e.move, { gross: g(e.move.gross), other: g(e.move.other), purity: e.move.purity ? dec(e.move.purity, 2) : "", tested: e.move.tested ? "tested" : "stated" });
    }
  }

  function correct(e) {
    var form = byId(e.kind + "-form"), values = typed(e);
    resetForm(form);
    var pick = form.querySelector("select[data-job]");
    if (pick) { // a closed job is not in the list, but its entries can still be corrected
      if (!has(pick, String(e.job))) option(pick, String(e.job), label(job(e.job)));
      pick.value = String(e.job);
      pick.disabled = true;
    }
    form.replacing = e.id;
    form.querySelectorAll("[name]").forEach(function (n) { if (n.name !== "at") n.value = values[n.name] === undefined ? "" : values[n.name]; });
    form.elements.at.value = e.at;
    form.timed = true;
    shape();
    form.querySelector(".fixing p").textContent = "Correcting entry #" + e.id + ". The first version stays on the statement.";
    form.querySelector(".fixing input").value = "";
    form.querySelector(".fixing input").required = true;
    form.querySelector(".fixing").hidden = false;
    show(HOME[e.kind]);
    form.scrollIntoView();
    form.querySelector(".fixing input").focus();
  }

  function remove(e, words) {
    ask(words + "?", "It stops counting, but stays on record with your name and reason.", words, true).then(function (reason) {
      if (reason === null) return null;
      return send({ kind: e.kind, job: e.job, replace: e.id, void: true, reason: reason }).then(function () { return saved({ seq: 0, job: e.job }, "Entry #" + e.id + " no longer counts."); });
    }).catch(function (err) { flash("Not removed. " + sentence(err.message), "bad"); });
  }

  function acts(e, about) {
    if (e.kind === "close") return put(el("td", "acts"), button("Reopen", about, function () { remove(e, "Reopen the job closed by entry #" + e.id); }));
    return put(el("td", "acts"), button("Correct", about, function () { correct(e); }), button("Remove", about, function () { remove(e, "Remove entry #" + e.id); }));
  }

  function termsEntry(id) {
    var found = null;
    S.accounts.forEach(function (a) { a.lines.forEach(function (l) { if (l.state === "current" && l.entry.id === id) found = l.entry; }); });
    return found;
  }

  /* ---------- forms that change shape ---------- */

  function enable(box, on) { box.hidden = !on; box.querySelectorAll("input,select").forEach(function (n) { n.disabled = !on; }); }

  function facts(j) { return "Issued " + g(j.issued) + ", back " + g(j.issued - j.loss) + ", " + (j.loss < 0 ? "too much back by " + g(-j.loss) : "not back " + g(j.loss)) + " " + j.unit; }

  function shape() {
    if (!S) return;
    ["issue", "return", "settle"].forEach(function (kind) {
      var form = byId(kind + "-form"), j = job(byId(kind + "-job").value), text = "";
      if (j) text = facts(j) + ". Wastage " + j.wastage + "." + (j.closed ? " Result: " + (j.result > 0 ? g(j.result) + " " + j.unit + " short" : g(-j.result) + " " + j.unit + " excess") + ". Left to settle: " + g(Math.abs(j.unsettled)) + " " + j.unit + "." : "");
      form.querySelector("[data-standing]").textContent = text;
      var fine = form.querySelector("[data-fine]");
      if (fine) enable(fine, !j || j.terms.material !== "zari");
    });
    var back = job(byId("return-job").value);
    byId("return-hint").textContent = back && back.terms.material === "zari" ? "For finished work, weigh the cloth before the zari goes on, and enter that weight here. Otherwise the cloth counts as zari." :
      "Weigh stones before they are set: 1 carat is 0.2 g. A stone weight left out counts as metal and hides a shortage.";

    var j = job(byId("close-job").value), sum = byId("close-sum");
    sum.replaceChildren();
    if (j) [["Issued", j.issued], ["Finished work back", j.finished], ["Scrap back", j.scrap], ["Unused back", j.unused], ["Lost", j.loss], ["Wastage allowed, " + j.wastage, j.allowed], [j.result > 0 ? "Short, if closed now" : "Excess, if closed now", Math.abs(j.result)]].forEach(function (x) {
      put(sum, put(el("div"), el("dt", null, x[0]), el("dd", null, g(x[1]) + " " + j.unit)));
    });

    var how = byId("settle-how").value, settling = job(byId("settle-job").value), fineWeight = !settling || settling.terms.material !== "zari", metal = how === "material" || how === "";
    enable(document.querySelector("[data-metal]"), metal && fineWeight);
    document.querySelector("label[for=settle-weight]").textContent = metal ? "Weight handed over, g" : "Weight this settles, g" + (fineWeight ? " of fine metal" : "");
    byId("settle-note").required = !metal;
    byId("settle-wages").hidden = !(how === "money" && byId("settle-which").value === "short");

    enable(byId("job-quality-field"), byId("job-material").value === "zari");
  }
  ["issue-job", "return-job", "close-job", "settle-job", "settle-how", "settle-which", "job-material"].forEach(function (id) { byId(id).addEventListener("change", shape); });

  function option(select, value, words) { var o = el("option", null, words); o.value = value; select.appendChild(o); }
  function has(select, value) { return Array.prototype.some.call(select.options, function (o) { return o.value === value; }); }
  function choose(select, value) { if (has(select, value)) select.value = value; }
  function refill(select, items) {
    var was = select.value;
    select.replaceChildren(); option(select, "", "Choose…");
    items.forEach(function (i) { option(select, i[0], i[1]); });
    choose(select, was);
  }

  /* ---------- drawing ---------- */

  function draw() {
    byId("data-file").textContent = S.dataFile;
    document.querySelectorAll("select[data-job]").forEach(function (s) {
      refill(s, S.jobs.filter(WHICH[s.dataset.job]).map(function (j) { return [String(j.id), label(j)]; }));
    });
    refill(byId("job-karigar"), S.karigars.map(function (k) { return [String(k.id), k.person.name]; }));
    refill(byId("statement-pick"), S.accounts.map(function (a) { return [a.key, a.karigar + " · " + a.material]; }));
    var seen = {};
    S.jobs.forEach(function (j) { if (j.terms.quality) seen[j.terms.quality] = true; });
    byId("qualities").replaceChildren.apply(byId("qualities"), Object.keys(seen).map(function (q) { var o = el("option"); o.value = q; return o; }));
    freshen();
    drawBoard(); drawJobs(); drawStatement(); drawKarigars(); shape();
  }

  function jobsOf(a) { return S.jobs.filter(function (j) { return j.karigar === a.karigar && j.material === a.material; }); }
  function plural(n, word) { return n + " " + word + (n === 1 ? "" : "s"); }

  function jobItem(j) {
    var li = put(el("li"), el("strong", null, j.terms.code + " "), document.createTextNode(j.terms.what + " "), chip(j.level, j.words));
    var text = facts(j) + ". ";
    if (j.closed) text += "Wastage allowed " + g(j.allowed) + " " + j.unit + ". " + (j.rate ? "Lost " + j.rate + " where " + j.wastage + " was agreed. " : "") + "Closed " + when(j.closedAt) + ".";
    else text += (j.out ? "Out for " + plural(j.days, "day") + ". " : "") + "Wastage agreed: " + j.wastage + ".";
    li.appendChild(el("span", "small", text));
    j.notes.forEach(function (n) { li.appendChild(el("span", "small warned", n + ".")); });
    return li;
  }

  function summary(a) {
    var dl = el("dl", "costs");
    function fact(k, v) { dl.appendChild(put(el("div"), el("dt", null, k), el("dd", null, g(v) + " " + a.unit))); }
    fact("On " + plural(a.jobsOpen, "open job"), a.open);
    fact("Short on closed jobs, to settle", a.short);
    if (a.over) fact("Back above what was issued, open jobs", a.over);
    if (a.excess) fact("Excess on closed jobs, to settle", a.excess);
    return dl;
  }

  function record(a) {
    if (!a.jobsClosed) return "No job closed yet.";
    return "Over " + plural(a.jobsClosed, "closed job") + ": short on " + a.jobsShort + ", by " + g(a.everShort) + " " + a.unit + " in all, before settlements. Excess on the others " + g(a.everExcess) + " " + a.unit + ", not set off. Lost " + g(a.everLost) + " " + a.unit + " against " + g(a.everAllowed) + " " + a.unit + " allowed.";
  }

  function untested(a, jobs) {
    var closed = jobs.filter(function (j) { return j.closed && j.untested > 0; });
    if (!closed.length) return null;
    return el("p", "facts warned", "On " + plural(closed.length, "closed job") + ", " + g(closed.reduce(function (sum, j) { return sum + j.untested; }, 0)) + " " + a.unit + " of the metal on them rests on a purity nobody tested.");
  }

  function eased(jobs) {
    var codes = jobs.filter(function (j) { return j.eased; }).map(function (j) { return j.terms.code; });
    return codes.length ? el("p", "facts warned", "A shortage was reduced by later changes on " + codes.join(", ") + ". The earlier result is on the statement.") : null;
  }

  function drawBoard() {
    var list = S.accounts.filter(function (a) { return a.jobsOpen + a.jobsClosed; });
    byId("board-empty").hidden = list.length > 0;
    byId("board-list").replaceChildren.apply(byId("board-list"), list.map(function (a) {
      var jobs = jobsOf(a), look = jobs.filter(function (j) { return !j.closed || j.unsettled > 0 || j.loss < 0 && j.unsettled; });
      var level = jobs.some(function (j) { return j.level === "red"; }) ? "red" : jobs.some(function (j) { return j.level === "amber"; }) ? "amber" : "off";
      var ul = el("ul");
      look.sort(function (x, y) { return y.unsettled - x.unsettled || y.days - x.days; }).forEach(function (j) { ul.appendChild(jobItem(j)); });
      return put(el("li"), put(el("h3"), el("span", null, a.karigar), el("span", "name", a.material), chip(level, "Out: " + g(a.out) + " " + a.unit)), summary(a), ul,
        el("p", "facts", record(a)), untested(a, jobs), eased(jobs), a.zari ? el("p", "facts", "Compared by weight only. A cheaper thread of the same weight would not show here.") : null);
    }));
  }

  function row(cells) { var tr = el("tr"); cells.forEach(function (c) { tr.appendChild(typeof c === "object" ? c : el("td", null, c)); }); return tr; }
  function num(text) { return el("td", "num", text); }
  function none(columns, words) { var c = el("td", null, words); c.colSpan = columns; return row([c]); }
  function fill(id, rows, columns, words) {
    var b = byId(id).tBodies[0], heads = byId(id).tHead.rows[0].cells;
    rows.forEach(function (tr) { Array.prototype.forEach.call(tr.cells, function (c, i) { if (heads[i].textContent) c.setAttribute("data-label", heads[i].textContent + ": "); }); });
    b.replaceChildren.apply(b, rows.length ? rows : [none(columns, words)]);
  }

  function drawJobs() {
    fill("job-table", S.jobs.slice().reverse().map(function (j) {
      return row([put(el("td"), el("strong", null, j.terms.code), el("span", "small", j.terms.what)), put(el("td", null, j.karigar), el("span", "small", j.material + ", " + j.unit)),
        num(g(j.issued)), num(g(j.issued - j.loss)), num(g(j.loss) + (j.rate ? " (" + j.rate + ")" : "")), put(num(j.closed ? g(j.allowed) : ""), el("span", "small", j.wastage)),
        put(el("td"), chip(j.level, j.words), j.closed && j.result <= 0 ? el("span", "small", "Excess " + g(-j.result) + " " + j.unit) : null), acts(termsEntry(j.id), "job " + j.terms.code)]);
    }), 8, "No jobs yet. Add a karigar first, then start a job below.");
  }

  function drawKarigars() {
    fill("karigar-table", S.karigars.map(function (k) { return row([k.person.name, k.person.note || "", acts(k, k.person.name)]); }), 3, "None yet.");
  }

  function drawStatement() {
    var a = S.accounts.filter(function (x) { return x.key === byId("statement-pick").value; })[0], csv = byId("statement-csv"), head = byId("statement-head");
    csv.hidden = byId("statement-print").hidden = !a;
    byId("statement-change").textContent = "Change" + (a ? ", " + a.unit : ""); // the unit goes on screen, phone and print
    byId("statement-out").textContent = "Out with karigar" + (a ? ", " + a.unit : "");
    byId("statement-jobs").replaceChildren();
    if (!a) { head.textContent = ""; fill("statement-table", [], 8, "Choose a karigar and material."); return; }
    head.textContent = a.karigar + (a.before.length ? " (recorded earlier as " + a.before.join(", ") + ")" : "") + " · " + a.material + ". Out with the karigar on " + when(S.now) + ": " + g(a.out) + " " + a.unit + " (" + g(a.open) + " " + a.unit + " on open jobs, " + g(a.short) + " " + a.unit + " short on closed jobs). " + record(a);
    byId("statement-jobs").replaceChildren.apply(byId("statement-jobs"), jobsOf(a).map(jobItem));
    csv.href = "api/statement.csv?account=" + encodeURIComponent(a.key);
    fill("statement-table", a.lines.map(function (l) {
      var e = l.entry, live = l.state === "current", what = put(el("td"), el("span", "what", l.text));
      if (!live && !e.void) what.appendChild(el("span", "small", l.state === "removed" ? "Removed, does not count" : "Replaced by a later version"));
      if (e.reason) what.appendChild(el("span", "small", (e.void ? "" : "Corrects #" + e.id + ": ") + e.reason));
      var recorded = put(el("td", null, when(e.recordedAt)), el("span", "small", "by " + e.by), l.lateDays > 0 ? el("span", "small warned", plural(l.lateDays, "day") + " after") : null);
      var tr = row(["#" + e.seq, when(e.at), l.code, what, num(live && l.change ? (l.change > 0 ? "+" : "") + g(l.change) : ""), num(live ? g(l.balance) : ""), recorded, live ? acts(e, "entry #" + e.seq) : el("td", "acts")]);
      if (!live && !e.void) tr.className = "old";
      return tr;
    }), 8, "");
  }
  byId("statement-pick").addEventListener("change", drawStatement);
  byId("statement-print").addEventListener("click", function () { window.print(); });

  /* ---------- tabs and start ---------- */

  function show(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) { b.setAttribute("aria-pressed", String(b.dataset.tab === name)); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) { b.addEventListener("click", function () { flash(""); freshen(); show(b.dataset.tab); }); });
  window.addEventListener("focus", function () { // another window may have added entries
    if (!Array.prototype.some.call(document.querySelectorAll("form[data-kind]"), function (f) { return f.replacing; })) load();
  });

  try { byId("by").value = localStorage.getItem("karigar-by") || ""; } catch (e) { /* storage blocked: the name is typed each time */ }
  byId("by").addEventListener("change", function () { try { localStorage.setItem("karigar-by", byId("by").value); } catch (e) { /* as above */ } });
  load();
})();
