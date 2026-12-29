/* Banquet Date-Hold Manager — talks only to /api on this same loopback origin.
   Nothing leaves the machine. The DOM is built with createElement and
   textContent, never innerHTML with data, so a name typed by an enquirer can
   never be markup; sizes are set through the CSSOM, never an inline style
   attribute the page's CSP would silently drop. */
"use strict";
(function () {
  var S = null;            // cached /api/state
  var curTab = "availability";
  var bookFilter = "live";
  var MON = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  var DOW = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

  // ---------- tiny DOM helper ----------
  function el(tag, props, kids) {
    var e = document.createElement(tag);
    if (props) for (var k in props) {
      if (k === "class") e.className = props[k];
      else if (k === "text") e.textContent = props[k];
      else if (k === "html") throw new Error("no html");
      else e.setAttribute(k, props[k]);
    }
    if (kids) kids.forEach(function (c) { if (c != null) e.appendChild(typeof c === "string" ? document.createTextNode(c) : c); });
    return e;
  }
  function $(id) { return document.getElementById(id); }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }

  // ---------- money ----------
  function group(s) {
    if (s.length <= 3) return s;
    var lead = s.length % 3, out = lead ? s.slice(0, lead) : "";
    for (var i = lead; i < s.length; i += 3) out += (out ? "," : "") + s.slice(i, i + 3);
    return out;
  }
  function fmtMoney(minor) {
    minor = minor || 0;
    var neg = minor < 0; minor = Math.abs(minor);
    var maj = Math.floor(minor / 100), mn = minor % 100;
    return (neg ? "-" : "") + (S ? S.currencySymbol : "") + group(String(maj)) + "." + String(mn).padStart(2, "0");
  }
  function fmtPlain(minor) { // grouped, no symbol — round-trips through the server parser
    minor = minor || 0;
    return group(String(Math.floor(minor / 100))) + "." + String(minor % 100).padStart(2, "0");
  }

  // ---------- dates ----------
  function dfmt(iso) {
    if (!iso) return "—";
    var p = iso.split("-");
    if (p.length !== 3) return iso;
    var d = new Date(Date.UTC(+p[0], +p[1] - 1, +p[2]));
    return (+p[2]) + " " + MON[+p[1] - 1] + " " + p[0] + " · " + DOW[d.getUTCDay()];
  }
  function addDays(iso, n) {
    var p = iso.split("-"); var d = new Date(Date.UTC(+p[0], +p[1] - 1, +p[2]));
    d.setUTCDate(d.getUTCDate() + n);
    return d.toISOString().slice(0, 10);
  }
  function monthEnds(iso) {
    var p = iso.split("-"); var y = +p[0], m = +p[1];
    var first = y + "-" + String(m).padStart(2, "0") + "-01";
    var last = new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10);
    return [first, last];
  }

  // ---------- api ----------
  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (r) {
      return r.text().then(function (t) {
        var data = t ? JSON.parse(t) : {};
        if (!r.ok) throw new Error((data && data.error) || ("request failed (" + r.status + ")"));
        return data;
      });
    });
  }

  function flash(msg, bad) {
    var f = $("flash");
    f.textContent = msg; f.className = "flash " + (bad ? "bad" : "ok"); f.hidden = false;
  }
  function flashErr(e) { flash(e.message || String(e), true); }

  function asOf() { return $("asof").value || (S ? S.today : ""); }

  // ---------- startup ----------
  function loadState() {
    return api("GET", "/api/state").then(function (st) {
      S = st;
      $("data-file").textContent = st.dataFile;
      $("d-datafile").textContent = st.dataFile;
      if (!$("asof").value) $("asof").value = st.today;
      fillSpaces();
      fillSettingsForm();
      setCurrencyPrefixes();
      $("setup-warn").hidden = st.venue.spaces.length > 0;
    });
  }

  function setCurrencyPrefixes() {
    var sym = S.currencySymbol;
    $("h-deposit-cur").textContent = sym;
    $("s-deposit-cur").textContent = sym;
  }

  function option(value, label) {
    var o = el("option", { value: value }); o.textContent = label; return o; // value always explicit (trap 12)
  }

  function fillSpaces() {
    [["space", true], ["h-space", false]].forEach(function (pair) {
      var sel = $(pair[0]); var keep = sel.value; clear(sel);
      if (pair[1] && S.venue.spaces.length === 0) sel.appendChild(option("", "— add a space under Settings —"));
      S.venue.spaces.forEach(function (sp) { sel.appendChild(option(sp, sp)); });
      if (keep) sel.value = keep;
    });
    var slot = $("h-slot"); var keepSlot = slot.value; clear(slot);
    S.venue.slots.forEach(function (sl) { slot.appendChild(option(sl, sl)); });
    if (keepSlot) slot.value = keepSlot;
  }

  function fillSettingsForm() {
    $("s-name").value = S.venue.name || "";
    $("s-currency").value = S.venue.currency;
    $("s-spaces").value = S.venue.spaces.join("\n");
    $("s-slots").value = S.venue.slots.join("\n");
    $("s-holddays").value = S.venue.defaultHoldDays;
    $("s-deposit").value = fmtPlain(S.venue.defaultRequiredDeposit);
  }

  // ---------- tabs ----------
  function showTab(name) {
    curTab = name;
    ["availability", "hold", "bookings", "data"].forEach(function (t) {
      $("panel-" + t).hidden = t !== name;
    });
    document.querySelectorAll(".tabs [data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    if (name === "availability") showAvailability();
    if (name === "bookings") loadBookings();
    if (name === "hold") prepHoldForm();
    if (name === "data") $("d-export").setAttribute("href", "/api/bookings.csv?asOf=" + encodeURIComponent(asOf()));
  }

  // ---------- availability ----------
  function showAvailability() {
    var space = $("space").value;
    if (!space) { renderAvEmpty("Add a space under Settings, then choose it above."); return; }
    var from = $("av-from").value, to = $("av-to").value;
    if (!from) { var m = monthEnds(asOf()); from = m[0]; to = m[1]; $("av-from").value = from; $("av-to").value = to; }
    if (!to) to = addDays(from, 30);
    var q = "space=" + encodeURIComponent(space) + "&from=" + from + "&to=" + to + "&asOf=" + encodeURIComponent(asOf());
    api("GET", "/api/availability?" + q).then(renderAvailability).catch(function (e) { renderAvEmpty(e.message); });
  }

  function renderAvEmpty(msg) {
    clear($("av-summary")); clear($("av-board"));
    $("av-board").appendChild(el("p", { class: "empty", text: msg }));
  }

  function renderAvailability(res) {
    var counts = { available: 0, held: 0, booked: 0 };
    res.days.forEach(function (d) { d.slots.forEach(function (s) { counts[s.status]++; }); });
    var sum = $("av-summary"); clear(sum);
    var chips = el("div", { class: "avchips" });
    [["available", "open"], ["held", "on hold"], ["booked", "booked"]].forEach(function (c) {
      var chip = el("span", { class: "avchip" });
      var sw = el("span", { class: "sw stat " + c[0] }); sw.textContent = "\u00a0";
      chip.appendChild(sw);
      chip.appendChild(el("b", { text: String(counts[c[0]]) }));
      chip.appendChild(document.createTextNode(" " + c[1]));
      chips.appendChild(chip);
    });
    sum.appendChild(chips);
    sum.appendChild(el("p", { class: "meta", text: res.space + " · " + dfmt(res.from).split(" · ")[0] + " to " + dfmt(res.to).split(" · ")[0] + " · as of " + res.asOf }));

    var board = $("av-board"); clear(board);
    res.days.forEach(function (day) {
      var p = day.date.split("-");
      var d = new Date(Date.UTC(+p[0], +p[1] - 1, +p[2]));
      var card = el("div", { class: "daycard" });
      card.appendChild(el("div", { class: "dnum", text: (+p[2]) + " " + MON[+p[1] - 1] }));
      card.appendChild(el("div", { class: "ddow", text: DOW[d.getUTCDay()] + " " + p[0] }));
      var slots = el("div", { class: "slots" });
      day.slots.forEach(function (s) {
        var row = el("div", { class: "slotrow" });
        row.appendChild(el("span", { class: "nm", title: s.slot, text: s.slot }));
        var label = s.status === "available" ? "open" : s.status;
        row.appendChild(el("span", { class: "stat " + s.status, text: label }));
        slots.appendChild(row);
      });
      card.appendChild(slots);
      board.appendChild(card);
    });
    if (!res.days.length) board.appendChild(el("p", { class: "empty", text: "No dates in that range." }));
  }

  // ---------- place / correct a hold ----------
  var correcting = 0; // booking id being corrected, 0 = none

  function prepHoldForm() {
    if (!correcting) {
      $("hold-title").textContent = "Place a tentative hold";
      $("correct-banner").hidden = true;
      $("hold-submit").textContent = "Place hold";
      if ($("space").value) $("h-space").value = $("space").value;
      if (!$("h-until").value) $("h-until").value = addDays(S.today, S.venue.defaultHoldDays);
      if (!$("h-deposit").value) $("h-deposit").value = fmtPlain(S.venue.defaultRequiredDeposit);
    }
  }

  function resetHold() {
    correcting = 0;
    $("hold-form").reset();
    $("h-until").value = addDays(S.today, S.venue.defaultHoldDays);
    $("h-deposit").value = fmtPlain(S.venue.defaultRequiredDeposit);
    $("hold-title").textContent = "Place a tentative hold";
    $("correct-banner").hidden = true;
    $("hold-submit").textContent = "Place hold";
  }

  function startCorrection(b) {
    correcting = b.id;
    showTab("hold");
    $("h-space").value = b.space; $("h-slot").value = b.slot;
    $("h-date").value = b.eventDate; $("h-until").value = b.holdUntil;
    $("h-enquirer").value = b.enquirer; $("h-contact").value = b.contact || "";
    $("h-deposit").value = fmtPlain(b.requiredDeposit); $("h-note").value = b.note || "";
    $("hold-title").textContent = "Correct booking #" + b.id;
    $("hold-submit").textContent = "Save correction";
    var banner = $("correct-banner"); banner.hidden = false;
    banner.textContent = "This replaces booking #" + b.id + " with a new entry. The old one is kept, marked as corrected. Only a tentative hold with no deposit can be corrected.";
  }

  function submitHold(ev) {
    ev.preventDefault();
    var body = {
      space: $("h-space").value, slot: $("h-slot").value,
      eventDate: $("h-date").value, holdUntil: $("h-until").value,
      enquirer: $("h-enquirer").value.trim(), contact: $("h-contact").value.trim(),
      requiredDeposit: $("h-deposit").value.trim(), note: $("h-note").value.trim(),
      supersedes: correcting
    };
    api("POST", "/api/hold", body).then(function (b) {
      flash((correcting ? "Correction saved as booking #" : "Hold placed — booking #") + b.id + " for " + b.enquirer + " on " + b.eventDate + ".");
      resetHold();
      showTab("bookings");
    }).catch(flashErr);
  }

  // ---------- bookings ----------
  function loadBookings() {
    api("GET", "/api/bookings?asOf=" + encodeURIComponent(asOf())).then(renderBookings).catch(flashErr);
  }

  function renderBookings(res) {
    var list = $("book-list"); clear(list);
    var rows = res.bookings.filter(function (b) {
      if (bookFilter === "all") return true;
      return b.state === "held" || b.state === "confirmed";
    });
    if (!rows.length) {
      list.appendChild(el("p", { class: "empty", text: bookFilter === "live" ? "No live holds or bookings as of " + res.asOf + "." : "No bookings yet. Place a hold to start." }));
      return;
    }
    rows.forEach(function (b) { list.appendChild(bookingCard(b)); });
  }

  function bookingCard(b) {
    var card = el("div", { class: "bcard" });
    var top = el("div", { class: "top" });
    top.appendChild(el("span", { class: "who", text: b.enquirer || "(no name)" }));
    top.appendChild(el("span", { class: "badge " + b.state, text: b.state }));
    card.appendChild(top);

    var meta = el("div", { class: "meta" });
    meta.appendChild(line("Space", b.space + " · " + b.slot));
    meta.appendChild(line("Function date", dfmt(b.eventDate).split(" · ")[0]));
    if (b.state === "held") meta.appendChild(line("Hold until", dfmt(b.holdUntil).split(" · ")[0] + " (" + (b.daysLeft === 0 ? "expires today" : b.daysLeft + " day" + (b.daysLeft === 1 ? "" : "s") + " left") + ")"));
    else if (b.holdUntil) meta.appendChild(line("Hold was until", dfmt(b.holdUntil).split(" · ")[0]));
    if (b.contact) meta.appendChild(line("Contact", b.contact));
    if (b.note) meta.appendChild(line("Note", b.note));
    if (b.supersededBy) meta.appendChild(el("div", { class: "corrected", text: "Corrected — replaced by booking #" + b.supersededBy }));
    if (b.supersedes) meta.appendChild(el("div", { class: "corrected", text: "Correction of booking #" + b.supersedes }));
    card.appendChild(meta);

    // deposit progress
    if (b.requiredDeposit > 0 || b.netDeposit > 0) {
      var dep = el("div", { class: "dep" });
      var txt = el("span", { class: "num", text: fmtMoney(b.netDeposit) + (b.requiredDeposit > 0 ? " of " + fmtMoney(b.requiredDeposit) + " needed to confirm" : " held") });
      dep.appendChild(txt);
      if (b.requiredDeposit > 0) {
        var bar = el("div", { class: "bar" });
        var fill = el("span");
        var pct = Math.max(0, Math.min(100, Math.round((b.netDeposit / b.requiredDeposit) * 100)));
        fill.style.width = pct + "%"; // CSSOM, not an inline style attribute (trap 14)
        bar.appendChild(fill); dep.appendChild(bar);
      }
      card.appendChild(dep);
    }

    // actions
    var act = el("div", { class: "bactions" });
    if (b.state === "held" || b.state === "confirmed") {
      act.appendChild(btn("Record deposit", "primary", function () { depositForm(card, b); }));
    }
    if (b.state === "held") {
      if (b.netDeposit === 0) act.appendChild(btn("Correct", "ghost", function () { startCorrection(b); }));
      act.appendChild(btn("Release", "ghost", function () { releaseForm(card, b); }));
    }
    if (b.state === "confirmed") act.appendChild(btn("Cancel", "ghost", function () { cancelForm(card, b); }));
    if (act.childNodes.length) card.appendChild(act);
    return card;
  }

  function line(lbl, val) {
    var d = el("div");
    d.appendChild(el("span", { class: "lbl", text: lbl + ": " }));
    d.appendChild(document.createTextNode(val));
    return d;
  }
  function btn(label, kind, fn) {
    var b = el("button", { type: "button", class: "btn " + kind, text: label });
    b.addEventListener("click", fn);
    return b;
  }

  function openForm(card) {
    var old = card.querySelector(".bform"); if (old) old.remove();
    var f = el("div", { class: "bform" }); card.appendChild(f); return f;
  }
  function labelled(id, text) {
    var wrap = el("div", { class: "field" });
    var l = el("label", { for: id, text: text });
    wrap.appendChild(l);
    return wrap;
  }

  function depositForm(card, b) {
    var f = openForm(card);
    var amtWrap = labelled("dep-amt-" + b.id, "Deposit received (" + S.currencySymbol + ")");
    var amt = el("input", { type: "text", id: "dep-amt-" + b.id, inputmode: "decimal" });
    amtWrap.appendChild(amt); f.appendChild(amtWrap);
    var onWrap = labelled("dep-on-" + b.id, "Received on");
    var on = el("input", { type: "date", id: "dep-on-" + b.id, value: S.today });
    onWrap.appendChild(on); f.appendChild(onWrap);
    var noteWrap = labelled("dep-note-" + b.id, "Note (optional)");
    var note = el("input", { type: "text", id: "dep-note-" + b.id, maxlength: "200" });
    noteWrap.appendChild(note); f.appendChild(noteWrap);
    var row = el("div", { class: "bactions" });
    row.appendChild(btn("Save deposit", "primary", function () {
      api("POST", "/api/deposit", { booking: b.id, amount: amt.value.trim(), on: on.value, note: note.value.trim() })
        .then(function (nb) { flash("Deposit recorded on booking #" + nb.id + ". Held: " + fmtMoney(nb.netDeposit) + (nb.state === "confirmed" ? " — now confirmed." : " — still tentative.")); loadBookings(); })
        .catch(flashErr);
    }));
    row.appendChild(btn("Cancel", "ghost", function () { f.remove(); }));
    f.appendChild(row);
    amt.focus();
  }

  function releaseForm(card, b) {
    var f = openForm(card);
    var nWrap = labelled("rel-note-" + b.id, "Reason (optional)");
    var note = el("input", { type: "text", id: "rel-note-" + b.id, maxlength: "200" });
    nWrap.appendChild(note); f.appendChild(nWrap);
    var row = el("div", { class: "bactions" });
    row.appendChild(btn("Release this hold", "primary", function () {
      api("POST", "/api/release", { booking: b.id, note: note.value.trim() })
        .then(function () { flash("Hold #" + b.id + " released — the date is open again."); loadBookings(); })
        .catch(flashErr);
    }));
    row.appendChild(btn("Keep it", "ghost", function () { f.remove(); }));
    f.appendChild(row);
  }

  function cancelForm(card, b) {
    var f = openForm(card);
    var rWrap = labelled("can-ref-" + b.id, "Refund returned (" + S.currencySymbol + ") — held: " + fmtMoney(b.netDeposit));
    var ref = el("input", { type: "text", id: "can-ref-" + b.id, inputmode: "decimal", value: "0.00" });
    rWrap.appendChild(ref); f.appendChild(rWrap);
    var onWrap = labelled("can-on-" + b.id, "Refunded on");
    var on = el("input", { type: "date", id: "can-on-" + b.id, value: S.today });
    onWrap.appendChild(on); f.appendChild(onWrap);
    var nWrap = labelled("can-note-" + b.id, "Reason (optional)");
    var note = el("input", { type: "text", id: "can-note-" + b.id, maxlength: "200" });
    nWrap.appendChild(note); f.appendChild(nWrap);
    var row = el("div", { class: "bactions" });
    row.appendChild(btn("Cancel this booking", "primary", function () {
      api("POST", "/api/cancel", { booking: b.id, refund: ref.value.trim(), on: on.value, note: note.value.trim() })
        .then(function () { flash("Booking #" + b.id + " cancelled — the date is open again. The money trail is kept."); loadBookings(); })
        .catch(flashErr);
    }));
    row.appendChild(btn("Keep it", "ghost", function () { f.remove(); }));
    f.appendChild(row);
  }

  // ---------- settings ----------
  function submitSettings(ev) {
    ev.preventDefault();
    var body = {
      name: $("s-name").value.trim(),
      currency: $("s-currency").value,
      spaces: lines($("s-spaces").value),
      slots: lines($("s-slots").value),
      defaultHoldDays: parseInt($("s-holddays").value, 10) || 0,
      defaultRequiredDeposit: $("s-deposit").value.trim()
    };
    api("PUT", "/api/settings", body).then(function (st) {
      S = st; $("data-file").textContent = st.dataFile; $("d-datafile").textContent = st.dataFile;
      fillSpaces(); fillSettingsForm(); setCurrencyPrefixes();
      $("setup-warn").hidden = st.venue.spaces.length > 0;
      flash("Settings saved.");
    }).catch(flashErr);
  }
  function lines(s) { return s.split("\n").map(function (x) { return x.trim(); }).filter(Boolean); }

  function verify() {
    api("GET", "/api/verify").then(function (v) {
      var out = $("d-verify-out"); clear(out);
      out.appendChild(el("p", { class: "flash " + (v.ok ? "ok" : "bad"), text: v.ok ? ("Intact — all " + v.entries + " entries match their hash. The ledger has not been changed outside this tool.") : ("PROBLEM at entry " + v.firstBad + ": " + v.detail + ". Restore your backup copy.") }));
    }).catch(flashErr);
  }

  // ---------- wire up ----------
  function init() {
    document.querySelectorAll(".tabs [data-tab]").forEach(function (b) {
      b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
    });
    $("book-filter").querySelectorAll("[data-filter]").forEach(function (b) {
      b.addEventListener("click", function () {
        bookFilter = b.getAttribute("data-filter");
        $("book-filter").querySelectorAll("[data-filter]").forEach(function (x) { x.setAttribute("aria-pressed", x === b ? "true" : "false"); });
        loadBookings();
      });
    });
    $("asof").addEventListener("change", function () {
      if (curTab === "availability") showAvailability();
      if (curTab === "bookings") loadBookings();
    });
    $("space").addEventListener("change", showAvailability);
    $("av-show").addEventListener("click", showAvailability);
    $("av-month").addEventListener("click", function () {
      var m = monthEnds(asOf()); $("av-from").value = m[0]; $("av-to").value = m[1]; showAvailability();
    });
    $("hold-form").addEventListener("submit", submitHold);
    $("hold-reset").addEventListener("click", resetHold);
    $("settings-form").addEventListener("submit", submitSettings);
    $("d-verify").addEventListener("click", verify);

    loadState().then(function () { showTab("availability"); }).catch(function (e) {
      flash("Could not reach the tool: " + e.message, true);
    });
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
