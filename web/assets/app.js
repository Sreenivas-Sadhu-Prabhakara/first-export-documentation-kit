/* First-Export Documentation Kit — the local interface.
 *
 * Every rule lives in the Go package behind /api: which documents a shipment
 * needs, what the drafts say, what does not add up. This file reads the
 * answers and draws them. It works out nothing for itself, so there is no
 * second copy of the requirement rules or the invoice arithmetic to drift out
 * of step with the one that is tested.
 *
 * The one piece of arithmetic here is turning what somebody types into the
 * integer the API expects — a quantity into thousandths, a price into minor
 * units — and it is done on the string, digit by digit, never through a
 * binary float.
 *
 * Everything is built with createElement and textContent rather than
 * innerHTML: a buyer's name or a description is whatever the exporter typed,
 * and it goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* ---------- exact decimals, on the string ----------
   *
   * "1,234.5" with two places becomes 123450. More places than the field
   * holds is refused rather than rounded, the same rule the Go side applies,
   * so the form and the API agree about what a number means. */

  function scale(text, places) {
    var s = String(text === undefined || text === null ? "" : text).replace(/,/g, "").trim();
    if (s === "") return 0;
    var neg = false;
    if (s.charAt(0) === "-") { neg = true; s = s.slice(1); }
    var dot = s.indexOf(".");
    var whole = dot < 0 ? s : s.slice(0, dot);
    var frac = dot < 0 ? "" : s.slice(dot + 1);
    if (whole === "" && frac === "") throw new Error("“" + text + "” is not a number");
    if (frac.length > places) throw new Error("“" + text + "” has more than " + places + " decimal places");
    var digits = whole + frac;
    while (digits.length < whole.length + places) digits += "0";
    if (!/^[0-9]*$/.test(digits)) throw new Error("“" + text + "” is not a number");
    if (digits === "") digits = "0";
    var n = parseInt(digits, 10);
    if (!isFinite(n)) throw new Error("“" + text + "” is too large");
    return neg ? -n : n;
  }

  function unscale(n, places) {
    if (n === undefined || n === null) return "";
    var neg = n < 0;
    var digits = String(Math.abs(n));
    while (digits.length <= places) digits = "0" + digits;
    var whole = digits.slice(0, digits.length - places);
    var frac = places > 0 ? "." + digits.slice(digits.length - places) : "";
    return (neg ? "-" : "") + whole + frac;
  }

  /* grouped is unscale with thousands separators, for figures that are read
   * rather than edited. A form field never uses it: the separators would have
   * to be stripped again on the way back. */
  function grouped(n, places) {
    var text = unscale(n, places);
    var neg = text.charAt(0) === "-";
    if (neg) text = text.slice(1);
    var dot = text.indexOf(".");
    var whole = dot < 0 ? text : text.slice(0, dot);
    var rest = dot < 0 ? "" : text.slice(dot);
    var out = "";
    while (whole.length > 3) {
      out = "," + whole.slice(whole.length - 3) + out;
      whole = whole.slice(0, whole.length - 3);
    }
    return (neg ? "-" : "") + whole + out + rest;
  }

  /* ---------- state the page keeps ---------- */

  var state = null;     // the last /api/state payload
  var order = null;     // the shipment being edited
  var drafts = [];      // the last /api/drafts payload
  var draftCode = "commercial-invoice";

  var ATTRIBUTES = [
    ["woodPackaging", "Packed in solid wood — crates, pallets, dunnage", "plywood and corrugated board are not solid wood"],
    ["wood", "The goods themselves are wood or a forest product", "carving, furniture, kitchenware"],
    ["plantMaterial", "The goods are plant material", "bamboo, cane, water hyacinth, seagrass, dried flowers"],
    ["animalMaterial", "The goods contain material of animal origin", "leather, horn, bone, shell, wool, feather"],
    ["citesListed", "Any part is a CITES-listed species", "some rosewoods, shell, coral, reptile skin — settle this first"],
    ["philippineFibre", "Made of a Philippine fibre", "abaca, piña, buri, raffia"],
    ["foodContact", "Sold for food use", "tableware, storage, serving"],
    ["handloom", "Handloom or handicraft is being claimed", "only tick it if you can stand behind it"],
    ["antique", "It could be treated as an antiquity", "age, provenance, or a revival piece that looks old"],
    ["dangerous", "Something in the pack is dangerous goods", "lacquer, solvent, aerosol, a battery in a lamp"],
    ["sample", "It is a sample shipment", "still declared, still valued"],
    ["ecozoneLocator", "The business is an ecozone locator", "Philippines only"]
  ];

  var LEADS = [
    ["iec", "Importer-Exporter Code"],
    ["ad-code", "AD code registration"],
    ["cprs", "Customs client profile"],
    ["rcmc", "RCMC"],
    ["lut", "Letter of Undertaking"],
    ["coo", "Certificate of origin"],
    ["coo-preferential", "Preferential certificate"],
    ["cites", "CITES permit"],
    ["phyto", "Phytosanitary certificate"],
    ["fumigation", "Fumigation"],
    ["ispm15", "ISPM 15 treatment"],
    ["inspection", "Inspection"],
    ["insurance", "Insurance"],
    ["denr", "DENR clearance"],
    ["philfida", "PhilFIDA"],
    ["peza", "PEZA"]
  ];

  function currentRef() {
    var pick = byId("ship-pick");
    return pick && pick.value ? pick.value : "";
  }

  function asOf() { return byId("asof").value || undefined; }

  function currencyOf() {
    if (order && order.currency) return order.currency;
    return "USD";
  }

  function currencyExp(code) {
    if (!state) return 2;
    var found = null;
    state.currencies.forEach(function (c) { if (c.code === code) found = c; });
    return found ? found.exp : 2;
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll(".tabs[aria-label='Sections'] button"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "drafts") loadDrafts();
    if (name === "documents") loadDocuments();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- documents needed ---------- */

  function statusChip(status) {
    var labels = { required: "required", conditional: "applies to you", recommended: "worth having" };
    return el("span", "chip " + status, labels[status] || status);
  }

  function drawSummary(summary, blocking, problems) {
    var box = byId("doc-summary");
    clear(box);
    if (!summary) return;
    var grid = el("div", "counts");
    [
      ["Required", summary.required, ""],
      ["Applies to you", summary.conditional, ""],
      ["Worth having", summary.recommended, ""],
      ["In hand", summary.held, "good"],
      ["Still outstanding", summary.outstanding, summary.outstanding ? "warn" : "good"],
      ["Already late to start", summary.late, summary.late ? "bad" : "good"],
      ["Problems in the paperwork", problems, problems ? "bad" : "good"]
    ].forEach(function (row) {
      var cell = el("div", "count " + (row[2] || ""));
      cell.appendChild(el("span", "n", row[1]));
      cell.appendChild(el("span", "k", row[0]));
      grid.appendChild(cell);
    });
    box.appendChild(grid);

    if (summary.nextName) {
      var next = el("p", "verdict " + (summary.late ? "bad" : "ok"));
      next.appendChild(el("strong", null, summary.late
        ? "Something should already have been started."
        : "Next thing to start"));
      next.appendChild(el("span", null, " " + summary.nextName + " — start by " + summary.nextStart + "."));
      box.appendChild(next);
    }
    if (blocking) {
      var warn = el("p", "verdict bad");
      warn.appendChild(el("strong", null, "The drafts are stamped DRAFT."));
      warn.appendChild(el("span", null, " Something does not add up; the problems are listed below and on the face of every draft."));
      box.appendChild(warn);
    }
  }

  function requirementCard(ref, req) {
    var card = el("div", "step" + (req.late ? " late" : "") + (req.held ? " done" : ""));

    var head = el("div", "plan-head");
    var tickWrap = el("label", "tick");
    var tick = el("input");
    tick.type = "checkbox";
    tick.checked = !!req.held;
    tick.addEventListener("change", function () {
      api("PUT", "/api/held", { ref: ref, code: req.code, held: tick.checked })
        .then(function () { loadDocuments(); loadState(); })
        .catch(function (err) { tick.checked = !tick.checked; fail(err); });
    });
    tickWrap.appendChild(tick);
    tickWrap.appendChild(el("span", null, req.held ? "in hand" : "mark as in hand"));
    head.appendChild(tickWrap);
    head.appendChild(el("h4", null, req.name));
    head.appendChild(statusChip(req.status));
    if (req.statutory) head.appendChild(el("span", "chip law", "named instrument"));
    if (req.drafted) head.appendChild(el("span", "chip drafted", "this tool drafts it"));
    card.appendChild(head);

    function pair(term, value, cls) {
      if (!value) return;
      var row = el("p", "reasons " + (cls || ""));
      row.appendChild(el("strong", null, term + " "));
      row.appendChild(el("span", null, value));
      card.appendChild(row);
    }

    pair("Issued by", req.issuer);
    pair("Why", req.why);
    pair("What it rests on", req.basis, "basis");
    if (req.startBy) {
      pair(req.late ? "Should have been started by" : "Start by",
        req.startBy + " — allowing " + req.leadDays + " days, which is a setting you can change");
    }
    if (req.companion) {
      var note = el("p", "reasons");
      note.appendChild(el("strong", null, "A companion tool goes deeper "));
      note.appendChild(el("code", null, "https://sreenivas-sadhu-prabhakara.github.io/" + req.companion + "/"));
      card.appendChild(note);
    }
    return card;
  }

  function drawDocuments(payload) {
    var body = byId("doc-body");
    clear(body);
    var stages = {};
    payload.requirements.forEach(function (req) {
      (stages[req.stage] = stages[req.stage] || []).push(req);
    });
    state.stages.forEach(function (stage) {
      var list = stages[stage.code];
      if (!list || !list.length) return;
      body.appendChild(el("h3", "sub", stage.label));
      var group = el("div", "wave");
      list.forEach(function (req) { group.appendChild(requirementCard(payload.ref, req)); });
      body.appendChild(group);
    });

    var checksHead = byId("checks-head");
    var checksBody = byId("checks-body");
    clear(checksBody);
    checksHead.hidden = !payload.checks.length;
    payload.checks.forEach(function (check) {
      var row = el("div", "gap " + check.severity);
      row.appendChild(el("span", "chip " + check.severity, check.severity === "problem" ? "problem" : "worth a look"));
      row.appendChild(el("strong", null, check.where));
      row.appendChild(el("span", null, " " + check.message));
      checksBody.appendChild(row);
    });
    if (!payload.checks.length) {
      checksBody.appendChild(el("p", "verdict ok", "Nothing in the paperwork contradicts itself. That is not the same as being right — the tool checks arithmetic, not facts."));
      checksHead.hidden = false;
    }
  }

  function loadDocuments() {
    var ref = currentRef();
    byId("doc-empty").hidden = !!ref;
    byId("doc-actions").hidden = !ref;
    if (!ref) {
      clear(byId("doc-body"));
      clear(byId("doc-summary"));
      clear(byId("checks-body"));
      byId("checks-head").hidden = true;
      return;
    }
    byId("doc-export").href = "api/documents.csv" + query({ ref: ref, asOf: asOf() });
    api("GET", "/api/documents" + query({ ref: ref, asOf: asOf() }))
      .then(function (payload) {
        var problems = 0;
        payload.checks.forEach(function (c) { if (c.severity === "problem") problems++; });
        drawSummary(payload.summary, payload.blocking, problems);
        drawDocuments(payload);
      })
      .catch(fail);
  }

  byId("doc-print").addEventListener("click", function () { window.print(); });

  /* ---------- the drafts ---------- */

  function drawDraft(draft) {
    var body = byId("draft-body");
    clear(body);
    if (!draft) return;

    var sheet = el("div", "sheet");
    var head = el("div", "sheet-head");
    head.appendChild(el("h3", null, draft.title));
    if (draft.stamp) head.appendChild(el("span", "stamp", draft.stamp));
    head.appendChild(el("span", "chip " + (draft.issue ? "issue" : "datasheet"),
      draft.issue ? "you issue this" : "an input to somebody else's form"));
    sheet.appendChild(head);
    sheet.appendChild(el("p", "hint", draft.subtitle));

    if (draft.problems && draft.problems.length) {
      var problems = el("div", "gap problem");
      problems.appendChild(el("strong", null, "Unresolved, and on the face of this document:"));
      var list = el("ul");
      draft.problems.forEach(function (problem) { list.appendChild(el("li", null, problem)); });
      problems.appendChild(list);
      sheet.appendChild(problems);
    }

    draft.blocks.forEach(function (block) {
      sheet.appendChild(el("h4", "sub", block.heading));
      var grid = el("dl", "fields");
      block.pairs.forEach(function (pair) {
        // Each label and its value go in one wrapper, which is what keeps them
        // together when the grid reflows. A bare dt/dd pair in a grid flows
        // across the columns and a reader ends up matching the wrong value to
        // the wrong label.
        var cell = el("div");
        var term = el("dt", null, pair.label);
        if (pair.hint) {
          term.appendChild(document.createTextNode(" "));
          term.appendChild(el("span", "hint", pair.hint));
        }
        cell.appendChild(term);
        cell.appendChild(el("dd", null, pair.value));
        grid.appendChild(cell);
      });
      sheet.appendChild(grid);
    });

    (draft.tables || []).forEach(function (table) {
      sheet.appendChild(el("h4", "sub", table.heading));
      var wrap = el("div", "tablewrap");
      var node = el("table", "breakdown board");
      var thead = el("thead");
      var hrow = el("tr");
      table.columns.forEach(function (column) {
        var cell = el("th", column.numeric ? "num" : null, column.label);
        hrow.appendChild(cell);
      });
      thead.appendChild(hrow);
      node.appendChild(thead);
      var tbody = el("tbody");
      (table.rows || []).forEach(function (row) {
        var tr = el("tr");
        row.forEach(function (cell, i) {
          tr.appendChild(el("td", table.columns[i] && table.columns[i].numeric ? "num" : null, cell));
        });
        tbody.appendChild(tr);
      });
      if (table.totals && table.totals.length) {
        var tr = el("tr", "totals");
        table.totals.forEach(function (cell, i) {
          tr.appendChild(el("td", table.columns[i] && table.columns[i].numeric ? "num" : null, cell));
        });
        tbody.appendChild(tr);
      }
      node.appendChild(tbody);
      wrap.appendChild(node);
      sheet.appendChild(wrap);
    });

    if (draft.declarations && draft.declarations.length) {
      sheet.appendChild(el("h4", "sub", "Declarations, as they are to be printed"));
      draft.declarations.forEach(function (declaration) {
        sheet.appendChild(el("p", "declaration", declaration));
      });
    }
    (draft.notes || []).forEach(function (note) {
      sheet.appendChild(el("p", "note", note));
    });
    body.appendChild(sheet);
  }

  function drawDraftPicker() {
    var pick = byId("draft-pick");
    clear(pick);
    drafts.forEach(function (draft) {
      var button = el("button", null, draft.title.split(" — ")[0]);
      button.type = "button";
      button.setAttribute("aria-pressed", draft.code === draftCode ? "true" : "false");
      button.addEventListener("click", function () {
        draftCode = draft.code;
        drawDraftPicker();
        drawDraft(draft);
        updateDraftLinks();
      });
      pick.appendChild(button);
    });
  }

  function updateDraftLinks() {
    var ref = currentRef();
    byId("draft-text").href = "api/draft.txt" + query({ ref: ref, code: draftCode, asOf: asOf() });
    byId("packing-csv").href = "api/packing.csv" + query({ ref: ref });
  }

  function loadDrafts() {
    var ref = currentRef();
    byId("draft-actions").hidden = !ref;
    if (!ref) {
      drafts = [];
      clear(byId("draft-pick"));
      clear(byId("draft-body"));
      return;
    }
    api("GET", "/api/drafts" + query({ ref: ref, asOf: asOf() }))
      .then(function (payload) {
        drafts = payload.drafts || [];
        var chosen = null;
        drafts.forEach(function (draft) { if (draft.code === draftCode) chosen = draft; });
        if (!chosen && drafts.length) { chosen = drafts[0]; draftCode = chosen.code; }
        drawDraftPicker();
        drawDraft(chosen);
        updateDraftLinks();
      })
      .catch(fail);
  }

  byId("draft-print").addEventListener("click", function () { window.print(); });

  /* ---------- the order form ---------- */

  function fillSelect(node, items, value) {
    clear(node);
    items.forEach(function (item) {
      var option = el("option", null, item.label);
      option.value = item.code;
      if (item.code === value) option.selected = true;
      node.appendChild(option);
    });
  }

  function drawAttributes() {
    var box = byId("o-attributes");
    clear(box);
    ATTRIBUTES.forEach(function (attr) {
      var label = el("label");
      label.setAttribute("for", "attr-" + attr[0]);
      var input = el("input");
      input.type = "checkbox";
      input.id = "attr-" + attr[0];
      input.checked = !!(order && order.attributes && order.attributes[attr[0]]);
      label.appendChild(input);
      label.appendChild(el("span", null, " " + attr[1] + " "));
      label.appendChild(el("span", "hint", attr[2]));
      box.appendChild(label);
    });
  }

  function incotermNote() {
    var code = byId("o-incoterm").value;
    var term = null;
    state.incoterms.forEach(function (t) { if (t.code === code) term = t; });
    if (!term) return;
    byId("o-incoplace-hint").textContent = term.placePrompt;
    var parts = [term.code + " — " + term.name + ". "];
    parts.push(term.carriageBy === "seller"
      ? "The main carriage is your cost, so the freight belongs in the invoice value. "
      : "The main carriage is the buyer's cost, so freight does not belong in the invoice value. ");
    parts.push(term.insuranceBy === "seller"
      ? "You owe the buyer insurance cover, and the premium belongs in the invoice value."
      : "Insurance is not a document you owe the buyer — insure your own risk anyway, but keep the premium out of the invoice value.");
    if (term.seaOnly) parts.push(" This is one of the four terms written for sea and inland waterway carriage only.");
    byId("o-incoterm-note").textContent = parts.join("");
    byId("o-charges-hint").textContent =
      "Amounts in " + currencyOf() + ". Only the charges the delivery term makes yours belong in the invoice value; the tool reports it when one is in the wrong place.";
  }

  function blankOrder(market) {
    return {
      ref: "", market: market || (state.markets[0] && state.markets[0].code) || "IN",
      buyer: {}, consignee: {}, notifyTo: {},
      invoiceNo: "", invoiceDate: "", orderRef: "", orderDate: "",
      lcNumber: "", lcDate: "", lcExpiry: "",
      mode: "sea", incotermCode: "FOB", incotermPlace: "", paymentTerm: "advance", paymentDays: 0,
      placeOfReceipt: "", portOfLoading: "", portOfDischarge: "", finalDestination: "",
      destinationCountry: "", carrierRef: "", shipBy: "", marksAndNumbers: "",
      currency: "USD", exchangeRate: 0,
      lines: [], packages: [],
      charges: { freight: 0, insurance: 0, other: 0, otherWhat: "", discount: 0 },
      origin: { country: "", region: "", preferential: false, agreement: "", criterion: "", buyerAsks: false, issuingBody: "" },
      attributes: {}, buyerRequires: [], held: [], notes: ""
    };
  }

  function fillOrderForm() {
    if (!order) order = blankOrder();
    var o = order;
    byId("o-ref").value = o.ref || "";
    fillSelect(byId("o-market"), state.markets, o.market);
    fillSelect(byId("o-mode"), state.modes, o.mode);
    fillSelect(byId("o-payment"), state.payments, o.paymentTerm);
    fillSelect(byId("o-incoterm"), state.incoterms.map(function (t) {
      return { code: t.code, label: t.code + " — " + t.name };
    }), o.incotermCode);
    fillSelect(byId("o-currency"), state.currencies.map(function (c) {
      return { code: c.code, label: c.code + " — " + c.major };
    }), o.currency);

    byId("o-buyer-name").value = (o.buyer && o.buyer.name) || "";
    byId("o-buyer-address").value = (o.buyer && o.buyer.address) || "";
    byId("o-buyer-city").value = (o.buyer && o.buyer.city) || "";
    byId("o-buyer-country").value = (o.buyer && o.buyer.country) || "";
    byId("o-buyer-tax").value = (o.buyer && o.buyer.taxRef) || "";
    byId("o-consignee-name").value = (o.consignee && o.consignee.name) || "";
    byId("o-consignee-address").value = (o.consignee && o.consignee.address) || "";
    byId("o-notify-name").value = (o.notifyTo && o.notifyTo.name) || "";
    byId("o-notify-address").value = (o.notifyTo && o.notifyTo.address) || "";
    byId("o-dest").value = o.destinationCountry || "";

    byId("o-invno").value = o.invoiceNo || "";
    byId("o-invdate").value = o.invoiceDate || "";
    byId("o-orderref").value = o.orderRef || "";
    byId("o-orderdate").value = o.orderDate || "";
    byId("o-lcno").value = o.lcNumber || "";
    byId("o-lcdate").value = o.lcDate || "";
    byId("o-lcexpiry").value = o.lcExpiry || "";

    byId("o-incoplace").value = o.incotermPlace || "";
    byId("o-receipt").value = o.placeOfReceipt || "";
    byId("o-pol").value = o.portOfLoading || "";
    byId("o-pod").value = o.portOfDischarge || "";
    byId("o-final").value = o.finalDestination || "";
    byId("o-carrier").value = o.carrierRef || "";
    byId("o-shipby").value = o.shipBy || "";
    byId("o-marks").value = o.marksAndNumbers || "";
    byId("o-paydays").value = o.paymentDays || "";
    byId("o-rate").value = o.exchangeRate ? unscale(o.exchangeRate, state.defaults.ratePlaces) : "";

    var exp = currencyExp(o.currency);
    var charges = o.charges || {};
    byId("o-freight").value = charges.freight ? unscale(charges.freight, exp) : "";
    byId("o-insurance").value = charges.insurance ? unscale(charges.insurance, exp) : "";
    byId("o-discount").value = charges.discount ? unscale(charges.discount, exp) : "";
    byId("o-other").value = charges.other ? unscale(charges.other, exp) : "";
    byId("o-otherwhat").value = charges.otherWhat || "";

    var origin = o.origin || {};
    byId("o-origin-country").value = origin.country || "";
    byId("o-origin-region").value = origin.region || "";
    byId("o-origin-asks").checked = !!origin.buyerAsks;
    byId("o-origin-pref").checked = !!origin.preferential;
    byId("o-origin-agreement").value = origin.agreement || "";
    byId("o-origin-criterion").value = origin.criterion || "";
    byId("o-origin-body").value = origin.issuingBody || "";
    byId("o-pref-row").hidden = !origin.preferential;
    byId("o-lc-row").hidden = o.paymentTerm !== "lc";

    byId("o-requires").value = (o.buyerRequires || []).join("; ");
    byId("o-notes").value = o.notes || "";

    drawAttributes();
    incotermNote();
    drawGoods();
  }

  function readOrderForm() {
    var exp = currencyExp(byId("o-currency").value);
    var o = order || blankOrder();
    var out = {
      ref: byId("o-ref").value,
      market: byId("o-market").value,
      buyer: {
        name: byId("o-buyer-name").value, address: byId("o-buyer-address").value,
        city: byId("o-buyer-city").value, country: byId("o-buyer-country").value,
        contact: (o.buyer && o.buyer.contact) || "", taxRef: byId("o-buyer-tax").value
      },
      consignee: { name: byId("o-consignee-name").value, address: byId("o-consignee-address").value, city: "", country: "", contact: "", taxRef: "" },
      notifyTo: { name: byId("o-notify-name").value, address: byId("o-notify-address").value, city: "", country: "", contact: "", taxRef: "" },
      invoiceNo: byId("o-invno").value,
      invoiceDate: byId("o-invdate").value,
      orderRef: byId("o-orderref").value,
      orderDate: byId("o-orderdate").value,
      lcNumber: byId("o-lcno").value,
      lcDate: byId("o-lcdate").value,
      lcExpiry: byId("o-lcexpiry").value,
      mode: byId("o-mode").value,
      incotermCode: byId("o-incoterm").value,
      incotermPlace: byId("o-incoplace").value,
      paymentTerm: byId("o-payment").value,
      paymentDays: parseInt(byId("o-paydays").value, 10) || 0,
      placeOfReceipt: byId("o-receipt").value,
      portOfLoading: byId("o-pol").value,
      portOfDischarge: byId("o-pod").value,
      finalDestination: byId("o-final").value,
      destinationCountry: byId("o-dest").value,
      carrierRef: byId("o-carrier").value,
      shipBy: byId("o-shipby").value,
      marksAndNumbers: byId("o-marks").value,
      currency: byId("o-currency").value,
      exchangeRate: scale(byId("o-rate").value, state.defaults.ratePlaces),
      lines: o.lines || [],
      packages: o.packages || [],
      charges: {
        freight: scale(byId("o-freight").value, exp),
        insurance: scale(byId("o-insurance").value, exp),
        other: scale(byId("o-other").value, exp),
        otherWhat: byId("o-otherwhat").value,
        discount: scale(byId("o-discount").value, exp)
      },
      origin: {
        country: byId("o-origin-country").value,
        region: byId("o-origin-region").value,
        preferential: byId("o-origin-pref").checked,
        agreement: byId("o-origin-agreement").value,
        criterion: byId("o-origin-criterion").value,
        buyerAsks: byId("o-origin-asks").checked,
        issuingBody: byId("o-origin-body").value
      },
      attributes: {},
      buyerRequires: byId("o-requires").value.split(";").map(function (s) { return s.trim(); }).filter(Boolean),
      held: o.held || [],
      notes: byId("o-notes").value
    };
    ATTRIBUTES.forEach(function (attr) {
      out.attributes[attr[0]] = byId("attr-" + attr[0]).checked;
    });
    return out;
  }

  byId("o-incoterm").addEventListener("change", incotermNote);
  byId("o-currency").addEventListener("change", function () {
    order = readOrderForm();
    incotermNote();
    drawGoods();
  });
  byId("o-payment").addEventListener("change", function () {
    byId("o-lc-row").hidden = byId("o-payment").value !== "lc";
  });
  byId("o-origin-pref").addEventListener("change", function () {
    byId("o-pref-row").hidden = !byId("o-origin-pref").checked;
  });

  byId("order-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var payload;
    try { payload = readOrderForm(); } catch (err) { return fail(err); }
    api("PUT", "/api/shipment", payload)
      .then(function (saved) {
        order = saved;
        flash("Saved “" + saved.ref + "”.", "good");
        return loadState(saved.ref);
      })
      .catch(fail);
  });

  byId("order-new").addEventListener("click", function () {
    order = blankOrder(byId("o-market").value);
    fillOrderForm();
    flash("A new order. Give it a reference and save it.", "good");
  });

  byId("order-delete").addEventListener("click", function () {
    var ref = currentRef();
    if (!ref) return;
    api("DELETE", "/api/shipment" + query({ ref: ref }))
      .then(function () {
        order = null;
        flash("Deleted “" + ref + "”.", "good");
        return loadState();
      })
      .catch(fail);
  });

  /* ---------- goods and cartons ---------- */

  function drawGoods() {
    if (!order) return;
    var exp = currencyExp(order.currency);
    byId("l-price-cur").textContent = order.currency;

    var body = byId("lines-table").querySelector("tbody");
    clear(body);
    (order.lines || []).forEach(function (line, index) {
      var row = el("tr");
      row.appendChild(el("td", null, line.no));
      row.appendChild(el("td", null, line.description));
      row.appendChild(el("td", null, line.hsCode));
      row.appendChild(el("td", "num", unscale(line.quantity, state.defaults.qtyPlaces)));
      row.appendChild(el("td", null, line.unit));
      row.appendChild(el("td", "num", grouped(line.unitPrice, exp)));
      // A preview while you type. The server recomputes every figure for the
      // drafts, and the drafts are what gets printed.
      row.appendChild(el("td", "num", grouped(Math.round(line.quantity * line.unitPrice / 1000), exp)));
      row.appendChild(el("td", null, line.material || ""));
      var actions = el("td");
      var drop = el("button", "btn ghost tiny", "Remove");
      drop.type = "button";
      drop.addEventListener("click", function () {
        order.lines.splice(index, 1);
        order.lines.forEach(function (l, i) { l.no = i + 1; });
        saveOrderQuietly();
      });
      actions.appendChild(drop);
      row.appendChild(actions);
      body.appendChild(row);
    });
    byId("lines-empty").hidden = (order.lines || []).length > 0;

    fillSelect(byId("p-line"), (order.lines || []).map(function (line) {
      return { code: String(line.no), label: line.no + " — " + line.description };
    }), byId("p-line").value);

    var packs = byId("packs-table").querySelector("tbody");
    clear(packs);
    var totalCartons = 0, totalNet = 0, totalGross = 0, totalVolume = 0;
    (order.packages || []).forEach(function (pkg, index) {
      var count = Math.max(0, pkg.toCarton - pkg.fromCarton + 1);
      totalCartons += count;
      totalNet += pkg.netGrams * count;
      totalGross += pkg.grossGrams * count;
      totalVolume += pkg.lengthMm * pkg.widthMm * pkg.heightMm * count;
      var row = el("tr");
      row.appendChild(el("td", null, pkg.fromCarton === pkg.toCarton ? pkg.fromCarton : pkg.fromCarton + "–" + pkg.toCarton));
      row.appendChild(el("td", "num", count));
      row.appendChild(el("td", null, pkg.lineNo));
      row.appendChild(el("td", "num", unscale(pkg.qtyEach, state.defaults.qtyPlaces)));
      row.appendChild(el("td", "num", unscale(pkg.netGrams * count, 3)));
      row.appendChild(el("td", "num", unscale(pkg.grossGrams * count, 3)));
      row.appendChild(el("td", null, pkg.lengthMm
        ? unscale(pkg.lengthMm, 1) + " × " + unscale(pkg.widthMm, 1) + " × " + unscale(pkg.heightMm, 1)
        : "—"));
      row.appendChild(el("td", "num", unscale(Math.round(pkg.lengthMm * pkg.widthMm * pkg.heightMm * count / 1000000), 3)));
      var actions = el("td");
      var drop = el("button", "btn ghost tiny", "Remove");
      drop.type = "button";
      drop.addEventListener("click", function () {
        order.packages.splice(index, 1);
        saveOrderQuietly();
      });
      actions.appendChild(drop);
      row.appendChild(actions);
      packs.appendChild(row);
    });
    byId("packs-empty").hidden = (order.packages || []).length > 0;

    var totals = byId("goods-totals");
    clear(totals);
    var grid = el("div", "counts");
    var goods = 0;
    (order.lines || []).forEach(function (line) { goods += Math.round(line.quantity * line.unitPrice / 1000); });
    [
      ["Value of the goods", order.currency + " " + grouped(goods, exp), ""],
      ["Cartons", totalCartons, ""],
      ["Net weight", grouped(totalNet, 3) + " kg", ""],
      ["Gross weight", grouped(totalGross, 3) + " kg", ""],
      ["Volume", grouped(Math.round(totalVolume / 1000000), 3) + " CBM", ""]
    ].forEach(function (row) {
      var cell = el("div", "count");
      cell.appendChild(el("span", "n", row[1]));
      cell.appendChild(el("span", "k", row[0]));
      grid.appendChild(cell);
    });
    totals.appendChild(grid);

    var recon = el("div");
    (order.lines || []).forEach(function (line) {
      var packed = 0;
      (order.packages || []).forEach(function (pkg) {
        if (pkg.lineNo === line.no) packed += pkg.qtyEach * Math.max(0, pkg.toCarton - pkg.fromCarton + 1);
      });
      var agrees = packed === line.quantity;
      var row = el("div", "gap " + (agrees ? "ok" : "problem"));
      row.appendChild(el("span", "chip " + (agrees ? "held" : "problem"), agrees ? "agrees" : "does not agree"));
      row.appendChild(el("strong", null, "Line " + line.no));
      row.appendChild(el("span", null, " invoices " + unscale(line.quantity, state.defaults.qtyPlaces) + " " + line.unit +
        " and the cartons hold " + unscale(packed, state.defaults.qtyPlaces) + "."));
      recon.appendChild(row);
    });
    totals.appendChild(recon);
  }

  function saveOrderQuietly() {
    if (!order || !order.ref) { drawGoods(); return; }
    api("PUT", "/api/shipment", order)
      .then(function (saved) { order = saved; drawGoods(); loadState(saved.ref, true); })
      .catch(fail);
  }

  byId("line-add").addEventListener("click", function () {
    if (!order) return;
    try {
      var exp = currencyExp(order.currency);
      order.lines = order.lines || [];
      order.lines.push({
        no: order.lines.length + 1,
        description: byId("l-description").value,
        hsCode: byId("l-hs").value,
        quantity: scale(byId("l-qty").value, state.defaults.qtyPlaces),
        unit: byId("l-unit").value,
        unitPrice: scale(byId("l-price").value, exp),
        material: byId("l-material").value,
        originState: ""
      });
    } catch (err) { return fail(err); }
    ["l-description", "l-hs", "l-qty", "l-price", "l-material"].forEach(function (id) { byId(id).value = ""; });
    saveOrderQuietly();
  });

  byId("pack-add").addEventListener("click", function () {
    if (!order) return;
    try {
      order.packages = order.packages || [];
      order.packages.push({
        fromCarton: parseInt(byId("p-from").value, 10) || 0,
        toCarton: parseInt(byId("p-to").value, 10) || 0,
        lineNo: parseInt(byId("p-line").value, 10) || 0,
        qtyEach: scale(byId("p-qty").value, state.defaults.qtyPlaces),
        netGrams: scale(byId("p-net").value, 3),
        grossGrams: scale(byId("p-gross").value, 3),
        lengthMm: scale(byId("p-length").value, 1),
        widthMm: scale(byId("p-width").value, 1),
        heightMm: scale(byId("p-height").value, 1),
        marks: ""
      });
    } catch (err) { return fail(err); }
    ["p-from", "p-to", "p-qty", "p-net", "p-gross"].forEach(function (id) { byId(id).value = ""; });
    saveOrderQuietly();
  });

  /* ---------- settings ---------- */

  function fillSettings() {
    var e = state.exporter || {};
    byId("e-name").value = e.name || "";
    byId("e-address").value = e.address || "";
    byId("e-city").value = e.city || "";
    byId("e-country").value = e.country || "";
    byId("e-contact").value = e.contact || "";

    var r = state.registrations || {};
    var map = {
      "r-iec": "iec", "r-pan": "pan", "r-gstin": "gstin", "r-adcode": "adCode",
      "r-rcmc": "rcmcNumber", "r-council": "rcmcCouncil", "r-udyam": "udyamNumber",
      "r-tin": "tin", "r-cprs": "cprsRef", "r-peza": "pezaRef", "r-busname": "businessName",
      "r-bank": "bankName", "r-bankaddr": "bankAddress", "r-account": "bankAccount",
      "r-swift": "bankSwift", "r-ifsc": "bankIfsc"
    };
    Object.keys(map).forEach(function (id) { byId(id).value = r[map[id]] || ""; });
    byId("r-lut").checked = !!r.underLUT;

    var p = state.params || {};
    byId("s-realisation").value = p.realisationMonths || "";
    byId("s-realisation26").value = p.realisationMonths2026 || "";
    byId("s-realisation26inr").value = p.realisationMonths2026INR || "";
    byId("s-presentation").value = p.presentationDays || "";
    byId("s-lut").value = p.lutValidTo || "";
    byId("s-rcmc").value = p.rcmcValidTo || "";
    byId("s-iecupdated").value = p.iecUpdatedOn || "";
    byId("s-iecwindow").value = (p.iecUpdateFromMonth || "") + "-" + (p.iecUpdateToMonth || "");

    var grid = byId("lead-grid");
    clear(grid);
    LEADS.forEach(function (lead) {
      var field = el("div", "field");
      var label = el("label", null, lead[1] + " ");
      label.setAttribute("for", "lead-" + lead[0]);
      field.appendChild(label);
      var wrap = el("div", "inp has-suf");
      var input = el("input");
      input.type = "number";
      input.id = "lead-" + lead[0];
      input.min = "0";
      input.max = "365";
      input.step = "1";
      input.value = (p.leadDays && p.leadDays[lead[0]] !== undefined) ? p.leadDays[lead[0]] : "";
      wrap.appendChild(input);
      wrap.appendChild(el("span", "suf", "days"));
      field.appendChild(wrap);
      grid.appendChild(field);
    });
  }

  byId("settings-save").addEventListener("click", function () {
    var window_ = byId("s-iecwindow").value.split("-");
    var leads = {};
    LEADS.forEach(function (lead) {
      var value = parseInt(byId("lead-" + lead[0]).value, 10);
      if (!isNaN(value)) leads[lead[0]] = value;
    });
    var payload = {
      exporter: {
        name: byId("e-name").value, address: byId("e-address").value,
        city: byId("e-city").value, country: byId("e-country").value,
        contact: byId("e-contact").value, taxRef: ""
      },
      registrations: {
        iec: byId("r-iec").value, adCode: byId("r-adcode").value, gstin: byId("r-gstin").value,
        pan: byId("r-pan").value, underLUT: byId("r-lut").checked,
        rcmcNumber: byId("r-rcmc").value, rcmcCouncil: byId("r-council").value,
        udyamNumber: byId("r-udyam").value,
        bankName: byId("r-bank").value, bankAccount: byId("r-account").value,
        bankSwift: byId("r-swift").value, bankIfsc: byId("r-ifsc").value,
        bankAddress: byId("r-bankaddr").value,
        tin: byId("r-tin").value, cprsRef: byId("r-cprs").value, pezaRef: byId("r-peza").value,
        businessName: byId("r-busname").value
      },
      params: {
        realisationMonths: parseInt(byId("s-realisation").value, 10) || 0,
        realisationMonths2026: parseInt(byId("s-realisation26").value, 10) || 0,
        realisationMonths2026INR: parseInt(byId("s-realisation26inr").value, 10) || 0,
        presentationDays: parseInt(byId("s-presentation").value, 10) || 0,
        lutValidTo: byId("s-lut").value,
        rcmcValidTo: byId("s-rcmc").value,
        iecUpdatedOn: byId("s-iecupdated").value,
        iecUpdateFromMonth: parseInt(window_[0], 10) || 0,
        iecUpdateToMonth: parseInt(window_[1], 10) || 0,
        leadDays: leads
      }
    };
    api("PUT", "/api/settings", payload)
      .then(function (fresh) {
        state = fresh;
        fillSettings();
        flash("Saved. Every figure here is yours and the tool follows it.", "good");
        loadDocuments();
      })
      .catch(fail);
  });

  byId("load-sample").addEventListener("click", function () {
    api("POST", "/api/sample", undefined)
      .then(function (saved) {
        flash("The worked example is in. Every number in it is invented — take it apart, do not ship against it.", "good");
        return loadState(saved.ref);
      })
      .catch(fail);
  });

  /* ---------- loading ---------- */

  function drawShipmentPicker(preferred) {
    var pick = byId("ship-pick");
    var wanted = preferred || pick.value;
    clear(pick);
    (state.shipments || []).forEach(function (row) {
      var bits = [row.ref];
      if (row.buyer) bits.push(row.buyer);
      bits.push(row.total);
      if (row.problems) bits.push(row.problems + " problem" + (row.problems === 1 ? "" : "s"));
      else if (row.summary && row.summary.outstanding) bits.push(row.summary.outstanding + " outstanding");
      var option = el("option", null, bits.join(" · "));
      option.value = row.ref;
      if (row.ref === wanted) option.selected = true;
      pick.appendChild(option);
    });
    if (!state.shipments || !state.shipments.length) {
      var none = el("option", null, "— no shipments yet —");
      none.value = "";
      pick.appendChild(none);
    }
  }

  function loadOrder(ref) {
    if (!ref) {
      order = blankOrder();
      fillOrderForm();
      return Promise.resolve();
    }
    return api("GET", "/api/shipment" + query({ ref: ref })).then(function (shipment) {
      order = shipment;
      fillOrderForm();
    });
  }

  function loadState(preferred, quiet) {
    return api("GET", "/api/state" + query({ asOf: asOf() })).then(function (fresh) {
      state = fresh;
      byId("data-file").textContent = fresh.dataFile.split("/").pop();
      byId("data-file").title = fresh.dataFile;
      byId("data-file-full").textContent = fresh.dataFile;
      drawShipmentPicker(preferred);
      fillSettings();
      if (quiet) { loadDocuments(); return; }
      return loadOrder(currentRef()).then(function () {
        loadDocuments();
        if (!byId("panel-drafts").hidden) loadDrafts();
      });
    });
  }

  byId("ship-pick").addEventListener("change", function () {
    loadOrder(currentRef()).then(function () {
      loadDocuments();
      if (!byId("panel-drafts").hidden) loadDrafts();
    }).catch(fail);
  });

  byId("asof").addEventListener("change", function () {
    loadDocuments();
    if (!byId("panel-drafts").hidden) loadDrafts();
  });

  loadState().catch(fail);
})();
