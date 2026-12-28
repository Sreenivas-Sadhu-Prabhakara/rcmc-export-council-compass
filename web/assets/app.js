/* RCMC & Export-Council Compass — the local interface.
 *
 * Every rule lives in the Go package behind /api; this file reads the answers
 * and draws them. Everything is built with createElement and textContent, so
 * whatever the owner typed goes into the page as text, never as markup. */
(function () {
  "use strict";

  var state = null; // last /api/state
  var MONTHS = ["January", "February", "March", "April", "May", "June", "July",
    "August", "September", "October", "November", "December"];

  function byId(id) { return document.getElementById(id); }
  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function append(parent, children) { children.forEach(function (c) { if (c) parent.appendChild(c); }); return parent; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  // Indian digit grouping on the decimal string the API sends: "4200000.00" → "42,00,000.00".
  // String work only; amounts never pass through a float.
  function inr(amount) {
    var parts = String(amount).split("."), whole = parts[0];
    if (whole.length > 3) {
      var head = whole.slice(0, -3), tail = whole.slice(-3);
      whole = head.replace(/\B(?=(\d{2})+(?!\d))/g, ",") + "," + tail;
    }
    return whole + (parts.length > 1 ? "." + parts[1] : "");
  }

  function asOf() { return byId("asof").value; }
  function chip(level, text) { return el("span", "chip " + (level || "grey"), text); }
  function cell(text, className) { return el("td", className, text); }
  function emptyRow(tbody, cols, text) {
    var tr = el("tr"); var td = cell(text, "empty"); td.colSpan = cols; tr.appendChild(td); tbody.appendChild(tr);
  }
  function button(text, className, onClick) {
    var b = el("button", className, text); b.type = "button"; b.addEventListener("click", onClick); return b;
  }
  function councilName(code) {
    var found = (state ? state.councils : []).filter(function (c) { return c.code === code; })[0];
    return found ? found.name : code;
  }
  function fillCouncilSelect(select, withAuto) {
    var keep = select.value;
    clear(select);
    if (withAuto) select.appendChild(new Option("Automatic, from the ITC-HS code", ""));
    state.councils.forEach(function (c) { select.appendChild(new Option(c.code + " — " + c.name, c.code)); });
    select.value = keep;
    if (select.selectedIndex < 0) select.selectedIndex = 0;
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === name));
    });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }

  /* ---------- loading ---------- */

  function refresh() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      if (!byId("asof").value) byId("asof").value = s.today;
      byId("data-file").textContent = s.dataFile.split(/[\\/]/).pop();
      byId("data-file-full").textContent = s.dataFile;
      drawState();
      return api("GET", "api/report?asOf=" + encodeURIComponent(asOf()));
    }).then(drawReport).catch(function (err) { flash(err.message, "bad"); });
  }

  function drawState() {
    var reg = state.register;
    fillCouncilSelect(byId("p-council"), true);
    fillCouncilSelect(byId("c-council"), false);
    fillCouncilSelect(byId("r-council"), false);

    var b = reg.business;
    byId("b-name").value = b.name; byId("b-iec").value = b.iec;
    byId("b-issued").value = b.iecIssuedOn; byId("b-updated").value = b.iecUpdatedOn;

    var s = reg.settings;
    byId("s-tiers").value = s.tiers.join(", ");
    byId("s-years").value = s.rcmcYears;
    ["s-from", "s-to"].forEach(function (id) {
      var sel = byId(id); clear(sel);
      MONTHS.forEach(function (m, i) { sel.appendChild(new Option(m, String(i + 1))); });
    });
    byId("s-from").value = String(s.iecUpdateFrom);
    byId("s-to").value = String(s.iecUpdateTo);
    byId("s-share").value = Math.round(s.mainLineShareBP / 100);

    drawCouncils(); drawRules(); drawSchemeList();
  }

  /* ---------- compass ---------- */

  function drawReport(rep) {
    var counts = byId("counts"); clear(counts);
    [["red", "Act now"], ["amber", "Coming up"], ["green", "In order"], ["grey", "Need a date"]].forEach(function (pair) {
      var c = el("div", "c " + pair[0]);
      append(c, [el("div", "n", rep.counts[pair[0]]), el("div", "l", pair[1])]);
      counts.appendChild(c);
    });

    var iec = byId("iec-status"); clear(iec);
    var head = el("div", "head");
    append(head, [chip(rep.iec.level, rep.iec.state), el("span", null, rep.iec.iec ? "IEC " + rep.iec.iec : "No IEC recorded")]);
    var iecItem = el("div", "item " + rep.iec.level);
    append(iecItem, [head, el("p", null, rep.iec.message)]);
    iec.appendChild(iecItem);

    var recBox = byId("recommendation"); clear(recBox);
    if (!rep.recommendation) {
      recBox.appendChild(el("p", "empty", "Add your product lines and the compass will name the council."));
    } else {
      var r = rep.recommendation;
      var big = el("div", "result-primary");
      append(big, [el("div", "k", "Recommended RCMC"), el("div", "v", r.council), el("div", "sub", r.councilName)]);
      recBox.appendChild(big);
      recBox.appendChild(el("p", "hint", r.reason));
      if (r.alternatives.length) recBox.appendChild(el("p", "hint", "Alternative: " + r.alternatives.map(councilName).join(", ")));
      var tbl = el("table", "breakdown");
      var tb = el("tbody");
      rep.lines.forEach(function (l) {
        var tr = el("tr");
        append(tr, [cell(l.product.hs, "mono"), cell(l.product.description || ""), cell(l.council), cell(inr(l.product.exportValue), "num")]);
        tb.appendChild(tr);
      });
      tbl.appendChild(tb); recBox.appendChild(tbl);
    }

    var reqs = byId("requirements"); clear(reqs);
    if (!rep.requirements.length) reqs.appendChild(el("p", "empty", "None of your product lines falls under a body that registers every exporter."));
    rep.requirements.forEach(function (q) {
      var item = el("div", "item " + q.level);
      var h = el("div", "head");
      append(h, [chip(q.level, q.verdict), el("span", null, q.councilName)]);
      var ul = el("ul");
      q.reasons.forEach(function (why) { ul.appendChild(el("li", null, why)); });
      append(item, [h, el("p", null, q.message), ul]);
      reqs.appendChild(item);
    });

    var schemes = byId("scheme-checks"); clear(schemes);
    if (!rep.schemes.length) schemes.appendChild(el("p", "empty", "No target schemes chosen yet — tick them under Target schemes."));
    rep.schemes.forEach(function (sc) {
      var item = el("div", "item " + sc.level);
      var h = el("div", "head");
      append(h, [chip(sc.level, sc.covered ? "covered" : "not covered"), el("span", null, sc.scheme.name)]);
      append(item, [h, el("p", null, sc.message)]);
      if (sc.caution) item.appendChild(el("p", "caution", sc.caution));
      if (sc.accepts.length) item.appendChild(el("p", "hint", "Accepted: " + sc.accepts.join(", ")));
      if (sc.replacedBy) item.appendChild(switchButton(sc.scheme.id, sc.replacedBy));
      schemes.appendChild(item);
    });

    drawProducts(rep.lines);
    drawCerts(rep.certs);
    drawReminders(rep.reminders);
    byId("ics-link").href = "api/reminders.ics?asOf=" + encodeURIComponent(asOf());
  }

  /* A saved target on a closed scheme: move it, with its planned date, to the scheme that replaced it. */
  function switchButton(oldId, newId) {
    var next = state.schemes.filter(function (s) { return s.id === newId; })[0];
    return button("Switch this target to " + (next ? next.name : newId), "btn ghost", function () {
      var targets = [], hasNew = state.register.targets.some(function (t) { return t.scheme === newId; });
      state.register.targets.forEach(function (t) {
        if (t.scheme !== oldId) targets.push(t);
        else if (!hasNew) targets.push({ scheme: newId, plannedOn: t.plannedOn });
      });
      api("PUT", "api/targets", targets).then(function () {
        flash("Target moved to " + (next ? next.name : newId) + ".", "ok");
        return refresh();
      }).catch(function (err) { flash(err.message, "bad"); });
    });
  }

  /* ---------- products ---------- */

  function drawProducts(lines) {
    var tbody = byId("product-rows"); clear(tbody);
    if (!lines.length) emptyRow(tbody, 6, "No product lines yet.");
    lines.forEach(function (l) {
      var tr = el("tr");
      var how = l.source === "rule" ? "rule " + l.rulePrefix : (l.source === "override" ? "set by you" : "no rule: FIEO");
      var name = el("td"); append(name, [el("span", null, l.council), el("span", "sub2", l.councilName)]);
      var acts = el("td", "acts");
      append(acts, [
        button("Edit", "", function () { editProduct(l.product); }),
        button("Delete", "danger", function () {
          api("DELETE", "api/product?id=" + encodeURIComponent(l.product.id)).then(function () { flash("Product line removed.", "ok"); refresh(); })
            .catch(function (err) { flash(err.message, "bad"); });
        })
      ]);
      append(tr, [cell(l.product.hs, "mono"), cell(l.product.description), cell(inr(l.product.exportValue), "num"), name,
        cell(how + (l.mandatory ? " · registration needed to export" : "")), acts]);
      tbody.appendChild(tr);
    });
  }

  function editProduct(p) {
    byId("p-id").value = p.id; byId("p-hs").value = p.hs; byId("p-desc").value = p.description;
    byId("p-value").value = inr(p.exportValue); byId("p-council").value = p.council || "";
    byId("product-form-title").textContent = "Edit product line " + p.hs;
    byId("p-hs").focus();
  }
  function resetProduct() {
    byId("product-form").reset(); byId("p-id").value = "";
    byId("product-form-title").textContent = "Add a product line"; byId("p-lookup").textContent = "";
  }

  var lookupTimer = null;
  function lookup() {
    clearTimeout(lookupTimer);
    var hs = byId("p-hs").value.trim();
    if (hs.replace(/\D/g, "").length < 2) { byId("p-lookup").textContent = ""; return; }
    lookupTimer = setTimeout(function () {
      api("GET", "api/lookup?hs=" + encodeURIComponent(hs)).then(function (l) {
        byId("p-lookup").textContent = "HS " + l.product.hs + " → " + l.council + " (" + l.councilName + ")" +
          (l.ruleNote ? " · " + l.ruleNote : "") + (l.mandatory ? " · registration needed to export" : "");
      }).catch(function (err) { byId("p-lookup").textContent = err.message; });
    }, 200);
  }

  /* ---------- certificates ---------- */

  function drawCerts(certs) {
    var tbody = byId("cert-rows"); clear(tbody);
    if (!certs.length) emptyRow(tbody, 8, "No registrations recorded yet.");
    certs.forEach(function (st) {
      var c = st.cert;
      var tr = el("tr");
      var status = el("td"); append(status, [chip(st.level, st.state), el("span", "sub2", st.message)]);
      var acts = el("td", "acts");
      append(acts, [
        button("Edit", "", function () { editCert(c); }),
        button("Delete", "danger", function () {
          api("DELETE", "api/cert?id=" + encodeURIComponent(c.id)).then(function () { flash("Registration removed.", "ok"); refresh(); })
            .catch(function (err) { flash(err.message, "bad"); });
        })
      ]);
      append(tr, [status, cell(c.council), cell(c.number, "mono"), cell(c.issuedOn, "mono"), cell(c.validTo || "—", "mono"),
        cell(c.validTo ? st.daysLeft : "", "num"), cell(c.where), acts]);
      tbody.appendChild(tr);
    });
  }

  function editCert(c) {
    byId("c-id").value = c.id; byId("c-council").value = c.council; byId("c-number").value = c.number;
    byId("c-issued").value = c.issuedOn; byId("c-valid").value = c.validTo; byId("c-where").value = c.where || "";
    byId("cert-form-title").textContent = "Edit registration " + c.council + " " + c.number;
    byId("c-number").focus();
  }
  function resetCert() {
    byId("cert-form").reset(); byId("c-id").value = "";
    byId("cert-form-title").textContent = "Add a registration"; byId("c-suggest-note").textContent = "";
  }

  /* ---------- schemes ---------- */

  function drawSchemeList() {
    var box = byId("scheme-list"); clear(box);
    var targets = {};
    state.register.targets.forEach(function (t) { targets[t.scheme] = t; });
    state.schemes.forEach(function (s) {
      var row = el("div", "scheme-row");
      var cb = el("input"); cb.type = "checkbox"; cb.id = "t-" + s.id; cb.value = s.id; cb.checked = !!targets[s.id];
      var text = el("div");
      var label = el("label", null, s.name); label.htmlFor = cb.id;
      append(text, [label, el("div", "note2", s.note || ({ product: "RCMC from the council for your products", any: "Any valid RCMC", none: "No RCMC needed" })[s.needs])]);
      if (s.custom) text.appendChild(el("span", "basis custom", "yours"));
      var when = el("div", "when");
      var date = el("input"); date.type = "date"; date.id = "d-" + s.id; date.value = targets[s.id] ? targets[s.id].plannedOn : "";
      date.setAttribute("aria-label", "Planned application date for " + s.name);
      when.appendChild(date);
      append(row, [cb, text, when]);
      box.appendChild(row);
    });
  }

  /* ---------- reminders ---------- */

  function drawReminders(reminders) {
    var tbody = byId("reminder-rows"); clear(tbody);
    if (!reminders.length) emptyRow(tbody, 3, "Nothing to remind you of yet — add dated registrations and your IEC.");
    reminders.forEach(function (r) {
      var tr = el("tr");
      var when = el("td"); append(when, [chip(r.level, r.on)]);
      append(tr, [when, cell(r.title), cell(r.detail)]);
      tbody.appendChild(tr);
    });
  }

  /* ---------- councils & rules ---------- */

  function drawCouncils() {
    var tbody = byId("council-rows"); clear(tbody);
    state.councils.forEach(function (c) {
      var tr = el("tr");
      var body = el("td"); append(body, [el("span", null, c.name), el("span", "sub2", c.statute || c.kind || "")]);
      append(tr, [cell(c.code, "mono"), body, cell(c.covers),
        cell(c.mandatoryToExport ? "Yes — " + c.mandatoryNote : "For scheme benefits")]);
      tbody.appendChild(tr);
    });
  }

  function drawRules() {
    var tbody = byId("rule-rows"); clear(tbody);
    state.rules.forEach(function (r) {
      var tr = el("tr");
      var acts = el("td", "acts");
      if (r.custom) {
        acts.appendChild(button("Remove", "danger", function () {
          api("DELETE", "api/rule?prefix=" + encodeURIComponent(r.prefix)).then(function () { flash("Rule removed.", "ok"); refresh(); })
            .catch(function (err) { flash(err.message, "bad"); });
        }));
      } else {
        acts.appendChild(el("span", "basis", "indicative"));
      }
      append(tr, [cell(r.prefix, "mono"), cell(r.council), cell(r.note), acts]);
      tbody.appendChild(tr);
    });
  }

  /* ---------- forms ---------- */

  function onSubmit(id, build, message, after) {
    byId(id).addEventListener("submit", function (ev) {
      ev.preventDefault();
      var req;
      try { req = build(); } catch (err) { flash(err.message, "bad"); return; }
      api(req[0], req[1], req[2]).then(function () {
        flash(message, "ok");
        if (after) after();
        return refresh();
      }).catch(function (err) { flash(err.message, "bad"); });
    });
  }

  function wire() {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
    });
    byId("asof").addEventListener("change", refresh);
    byId("p-hs").addEventListener("input", lookup);
    byId("p-reset").addEventListener("click", resetProduct);
    byId("c-reset").addEventListener("click", resetCert);

    byId("c-suggest").addEventListener("click", function () {
      var note = byId("c-suggest-note");
      api("GET", "api/suggest-valid-to?council=" + encodeURIComponent(byId("c-council").value) +
        "&issuedOn=" + encodeURIComponent(byId("c-issued").value)).then(function (r) {
        if (r.found) {
          byId("c-valid").value = r.validTo;
          note.textContent = "Suggested " + r.validTo + ": 31 March of the licensing year the RCMC validity ends in, at " +
            state.register.settings.rcmcYears + " years (check current rules). The date printed on your certificate wins.";
        } else {
          note.textContent = byId("c-issued").value ? "No suggestion for this body — enter the validity printed on the certificate." : "Enter the issue date first.";
        }
      }).catch(function (err) { note.textContent = err.message; });
    });

    onSubmit("product-form", function () {
      return ["PUT", "api/product", { id: byId("p-id").value, hs: byId("p-hs").value, description: byId("p-desc").value,
        exportValue: byId("p-value").value.trim() || "0", council: byId("p-council").value }];
    }, "Product line saved.", resetProduct);

    onSubmit("business-form", function () {
      return ["PUT", "api/business", { name: byId("b-name").value, iec: byId("b-iec").value,
        iecIssuedOn: byId("b-issued").value, iecUpdatedOn: byId("b-updated").value }];
    }, "IEC details saved.");

    onSubmit("cert-form", function () {
      return ["PUT", "api/cert", { id: byId("c-id").value, council: byId("c-council").value, number: byId("c-number").value,
        issuedOn: byId("c-issued").value, validTo: byId("c-valid").value, where: byId("c-where").value }];
    }, "Registration saved.", resetCert);

    onSubmit("targets-form", function () {
      var targets = [];
      state.schemes.forEach(function (s) {
        if (byId("t-" + s.id).checked) targets.push({ scheme: s.id, plannedOn: byId("d-" + s.id).value });
      });
      return ["PUT", "api/targets", targets];
    }, "Target schemes saved.");

    onSubmit("settings-form", function () {
      var tiers = byId("s-tiers").value.split(/[,\s]+/).filter(Boolean).map(function (t) {
        if (!/^\d+$/.test(t)) throw new Error("Reminder points must be whole numbers of days: " + t);
        return parseInt(t, 10);
      });
      var share = byId("s-share").value.trim();
      if (!/^\d+$/.test(share)) throw new Error("The main-line share must be a whole percentage.");
      return ["PUT", "api/settings", { tiers: tiers, rcmcYears: parseInt(byId("s-years").value, 10) || 0,
        iecUpdateFrom: parseInt(byId("s-from").value, 10), iecUpdateTo: parseInt(byId("s-to").value, 10),
        mainLineShareBP: parseInt(share, 10) * 100 }];
    }, "Settings saved.");

    onSubmit("council-form", function () {
      return ["PUT", "api/council", { code: byId("k-code").value, name: byId("k-name").value, covers: byId("k-covers").value }];
    }, "Council added.", function () { byId("council-form").reset(); });

    onSubmit("rule-form", function () {
      return ["PUT", "api/rule", { prefix: byId("r-prefix").value, council: byId("r-council").value, note: byId("r-note").value }];
    }, "Rule saved.", function () { byId("rule-form").reset(); });

    onSubmit("scheme-form", function () {
      return ["PUT", "api/scheme", { id: byId("x-id").value, name: byId("x-name").value, needs: byId("x-needs").value, note: byId("x-note").value }];
    }, "Scheme added.", function () { byId("scheme-form").reset(); });
  }

  wire();
  refresh();
})();
