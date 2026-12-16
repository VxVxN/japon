// Japan learner — graphical web client.
//
// The server owns the application state and pushes JSON view models over the
// websocket; this script renders them as real UI (menu cards, quiz screens,
// statistics tables) and sends semantic actions back. No terminal emulation.
(function () {
  "use strict";

  var screenEl = document.getElementById("screen");
  var status = document.getElementById("status");
  var viewTitle = document.getElementById("view-title");
  var backBtn = document.getElementById("backBtn");
  var quitBtn = document.getElementById("quitBtn");
  var progressEl = document.getElementById("progress");

  var ws = null;
  // Titles of dialogues the user has unfolded. A learned-mark round trip
  // redraws the screen, and this set puts the same dialogues back open.
  var openDialogues = {};
  var reconnectDelay = 1000;
  var sessionEnded = false;
  var lastState = null; // last state pushed by the server, reused for local re-render

  // ---------- tab identity & reload restore ----------
  // sessionStorage survives a page reload but not a new tab, so it gives every
  // browser tab a stable id. The server keys its "last screen" cache by this
  // id, and the destination of the current screen is persisted next to it: on
  // reconnect the client sends a "restore" handshake so the tab comes back to
  // the screen it was on instead of dropping to the main menu.
  var TAB_KEY = "japan.tab";
  var DEST_KEY = "japan.dest";
  var tabId = (function () {
    try {
      var t = sessionStorage.getItem(TAB_KEY);
      if (!t) { t = Date.now() + "-" + Math.random().toString(36).slice(2); sessionStorage.setItem(TAB_KEY, t); }
      return t;
    } catch (e) { return ""; }
  })();

  function persistDest(dest) {
    try { sessionStorage.setItem(DEST_KEY, dest || ""); } catch (e) {}
  }
  function readDest() {
    try { return sessionStorage.getItem(DEST_KEY) || ""; } catch (e) { return ""; }
  }

  // ---------- helpers ----------

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = text;
    return n;
  }

  function icon(name, cls) {
    var svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", "icon" + (cls ? " " + cls : ""));
    var use = document.createElementNS("http://www.w3.org/2000/svg", "use");
    use.setAttribute("href", "#i-" + name);
    svg.appendChild(use);
    return svg;
  }

  function button(label, iconName, cls, onClick) {
    var b = el("button", "btn" + (cls ? " " + cls : ""));
    b.type = "button";
    if (iconName) b.appendChild(icon(iconName));
    b.appendChild(el("span", null, label));
    b.addEventListener("click", onClick);
    return b;
  }

  // ---------- japanese text-to-speech ----------

  function speakJapanese(text, rate) {
    if (!text || !("speechSynthesis" in window)) return false;
    try { window.speechSynthesis.cancel(); } catch (e) {}
    var u = new SpeechSynthesisUtterance(String(text));
    // Always hand the utterance to the engine with ja-JP and without an
    // explicitly selected voice: engines pick their own Japanese backend
    // (a robotic Google TTS rendering of the phrase is much better than
    // staying silent because no "ja" voice is listed), and forcing a
    // non-Japanese voice here was what broke pronunciation before.
    u.lang = "ja-JP";
    u.pitch = 1;
    u.volume = 1;
    // Slightly faster default: Chrome's network voice ("Google 日本語") is
    // inherently a bit slow/deliberate, so 0.95 keeps phrases intelligible
    // without dragging. Callers may override (kana are spoken slower).
    u.rate = rate || 0.95;
    window.speechSynthesis.speak(u);
    return true;
  }

  // Isolated は and へ are read as the particles wa and e, and を collapses
  // to o. Their katakana forms are read as the gojuon mora (ha, he, wo).
  // ぢ and づ are the same sounds as じ and ず; some engines still say di/du.
  // Every other sign is spoken as hiragana: a Japanese voice reads that as
  // the mora, while katakana and romaji ("shi", "tsu") come out as loanwords
  // or Latin letters.
  var kanaMora = { "は": "ハ", "へ": "ヘ", "を": "ヲ", "ぢ": "じ", "づ": "ず" };

  function kanaSpeechText(symbol) {
    var chars = Array.from(String(symbol));
    if (chars.length !== 1) return String(symbol);
    var cp = chars[0].codePointAt(0);
    var hira = (cp >= 0x30A1 && cp <= 0x30F6) ? String.fromCodePoint(cp - 0x60) : chars[0];
    return kanaMora[hira] || hira;
  }

  function speakKana(symbol) {
    return speakJapanese(kanaSpeechText(symbol), 0.8);
  }

  function showSpeakHint(node) {
    node.classList.add("speak-warn");
    if (node.titleAttrSet) return;
    node.title = "В системе не установлен японский голос. Добавьте голос «Japanese» в настройках речи ОС.";
    node.titleAttrSet = true;
    setTimeout(function () { node.classList.remove("speak-warn"); }, 1200);
  }

  function speakBtn(text) {
    var b = el("button", "speak-btn");
    b.type = "button";
    b.title = "Произнести фразу на японском языке";
    b.appendChild(icon("volume"));
    b.appendChild(el("span", null, "Озвучить фразу"));
    b.addEventListener("click", function () {
      if (!speakJapanese(text)) showSpeakHint(b);
    });
    return b;
  }

  function setChip(cls, text) {
    status.className = "chip " + cls;
    status.querySelector(".chip-text").textContent = text;
  }

  function sendAction(action, value, raw) {
    if (!ws || ws.readyState !== WebSocket.OPEN || sessionEnded) return;
    var msg = { type: "action", action: action };
    if (value !== undefined && value !== null) msg.value = String(value);
    if (raw !== undefined) msg.raw = raw;
    // Remember where the user is so a page reload can resume this screen.
    if (action === "select" && value !== undefined && value !== null) persistDest(String(value));
    ws.send(JSON.stringify(msg));
  }

  // Reconnect handshake: after a page reload ask the server to put this tab
  // back on the screen it was showing instead of the main menu. The frame
  // doubles as a plain select — the server accepts both readings — so even a
  // client whose first message arrives after Serve's handshake deadline still
  // lands on the right screen.
  function sendRestore() {
    if (!ws || ws.readyState !== WebSocket.OPEN || sessionEnded) return;
    var dest = readDest();
    ws.send(JSON.stringify({ type: "restore", restore: dest, value: dest }));
  }

  // ---------- rendering ----------

  function render(state) {
    lastState = state;
    screenEl.textContent = "";
    var root = el("div", "view-in");
    screenEl.appendChild(root);
    viewTitle.textContent = state.title || "Japan learner";
    applyBack(state);
    renderProgress(state.progress);

    switch (state.view) {
      case "menu":        renderMenu(root, state); break;
      case "levels":      renderLevels(root, state); break;
      case "table":       renderTable(root, state); break;
      case "study":       renderStudy(root, state.study); break;
      case "quiz":        renderQuiz(root, state.quiz); break;
      case "stats":       renderStats(root, state.stats); break;
      case "done":        renderDone(root, state); break;
      case "notice":      renderNotice(root, state.notice); break;
      case "phrase-list": renderPhraseList(root, state); break;
      case "dialogues":   renderDialogues(root, state); break;
      case "dict":        renderDict(root, state); break;
      case "grammar":     renderGrammar(root, state); break;
      default:       root.appendChild(el("p", "loading", "Неизвестный экран."));
    }
  }

  // The header back button follows the destination the server put on the
  // state: the main menu, the kana section hub, or the level list.
  function applyBack(state) {
    var dest = state.back || "";
    backBtn.hidden = dest === "";
    backBtn._dest = dest || "main";
    var label = backBtn.querySelector("span");
    var use = backBtn.querySelector("use");
    if (dest.indexOf("levels:") === 0) {
      if (label) label.textContent = "К уровням";
      if (use) use.setAttribute("href", "#i-chevL");
    } else if (dest.indexOf("section:") === 0) {
      if (label) label.textContent = "К разделу";
      if (use) use.setAttribute("href", "#i-chevL");
    } else {
      if (label) label.textContent = "В меню";
      if (use) use.setAttribute("href", "#i-home");
    }
  }

  function renderProgress(p) {
    progressEl.textContent = "";
    if (!p) { progressEl.appendChild(el("div", "stats-empty", "нет данных")); return; }
    var rows = [
      ["Хирагана", p.hiraganaKnown, p.hiraganaTotal, ""],
      ["Катакана", p.katakanaKnown, p.katakanaTotal, "p-violet"],
      ["Фразы", p.phrasesKnown, p.phrasesTotal, "p-blue"],
      ["Диалоги", p.dialoguesKnown, p.dialoguesTotal, "p-ok"]
    ];
    rows.forEach(function (r) {
      var row = el("div", "prog-row");
      var top = el("div", "prog-top");
      top.appendChild(el("span", null, r[0]));
      top.appendChild(el("span", "prog-num", r[1] + " / " + r[2]));
      var bar = el("div", "prog-bar");
      var fill = el("div", "prog-fill" + (r[3] ? " " + r[3] : ""));
      fill.style.width = (r[2] > 0 ? Math.round(100 * r[1] / r[2]) : 0) + "%";
      bar.appendChild(fill);
      row.appendChild(top);
      row.appendChild(bar);
      progressEl.appendChild(row);
    });
  }

  // Open a section hub from the main menu (kana: table, lessons, trainer;
  // phrases: trainer, the full list, dialogues and the word dictionary)
  // instead of starting practice at once.
  var sectionDest = { hiragana: "section:hiragana", katakana: "section:katakana", phrases: "section:phrases" };

  function renderMenu(root, state) {
    if (state.subtitle) root.appendChild(el("p", "menu-subtitle", state.subtitle));
    var grid = el("div", "menu-grid");
    (state.menu || []).forEach(function (item) {
      var card = el("button", "menu-card" + (item.style === "danger" ? " danger" : ""));
      card.type = "button";
      var ic = el("div", "mc-icon");
      ic.appendChild(icon(item.icon || "book", "ic-" + item.icon));
      card.appendChild(ic);
      card.appendChild(el("div", "mc-label", item.label));
      if (item.hint) card.appendChild(el("div", "mc-hint", item.hint));
      var dest = sectionDest[item.id] || item.id;
      card.addEventListener("click", function () { sendAction("select", dest); });
      grid.appendChild(card);
    });
    root.appendChild(grid);

    // Secondary "reset progress" actions: a compact row of small buttons so
    // they don't take up the space of full menu cards.
    if ((state.resets || []).length > 0) {
      var rz = el("div", "reset-row");
      rz.appendChild(el("span", "reset-caption", "Сброс прогресса:"));
      state.resets.forEach(function (item) {
        var b = el("button", "reset-btn");
        b.type = "button";
        b.title = "Сбросить прогресс: " + item.label;
        b.appendChild(icon(item.icon || "reset", "tiny"));
        b.appendChild(el("span", null, item.label));
        b.addEventListener("click", function () { sendAction("select", item.id); });
        rz.appendChild(b);
      });
      root.appendChild(rz);
    }
  }

  // ---------- kana chart ----------

  // renderTable draws the textbook grid of one script. Every filled cell
  // shows the sign and its reading; pressing the cell speaks the sign.
  function renderTable(root, state) {
    var chart = state.chart;
    if (!chart) return;
    if (state.subtitle) root.appendChild(el("p", "menu-subtitle", state.subtitle));

    var grid = el("div", "kana-chart");
    var head = el("div", "kana-chart-row kana-chart-head");
    head.appendChild(el("div", "kana-chart-label", ""));
    (chart.columns || []).forEach(function (col) {
      head.appendChild(el("div", "kana-chart-col", col));
    });
    grid.appendChild(head);

    (chart.rows || []).forEach(function (row) {
      var line = el("div", "kana-chart-row");
      line.appendChild(el("div", "kana-chart-label", row.label || ""));
      (row.cells || []).forEach(function (cell) {
        if (!cell.symbol) {
          var gap = el("div", "kana-cell empty");
          gap.setAttribute("aria-hidden", "true");
          line.appendChild(gap);
          return;
        }
        var b = el("button", "kana-cell");
        b.type = "button";
        b.title = "Произнести «" + cell.reading + "»";
        b.setAttribute("aria-label", cell.symbol + ", " + cell.reading);
        b.appendChild(el("span", "kt-sym", cell.symbol));
        b.appendChild(el("span", "kt-read", cell.reading));
        b.addEventListener("click", function () {
          if (!speakKana(cell.symbol)) showSpeakHint(b);
        });
        line.appendChild(b);
      });
      grid.appendChild(line);
    });
    root.appendChild(grid);
  }

  // ---------- kana levels ----------

  // renderLevels draws the level picker of a course section (a kana script or
  // the phrase catalog): one card per exercise level with its progress bar,
  // new-item count and lock/done state.
  function renderLevels(root, state) {
    var list = state.levels;
    if (!list) return;
    if (state.subtitle) root.appendChild(el("p", "menu-subtitle", state.subtitle));

    var sectionNames = {hiragana: "Хирагана", katakana: "Катакана", phrases: "Фразы"};
    var isPhrase = list.section === "phrases";
    var done = 0, total = 0;
    (list.levels || []).forEach(function (l) {
      total++;
      if (l.done) done++;
    });
    var head = el("div", "levels-head");
    head.appendChild(el("span", "levels-caption",
      "Раздел «" + (sectionNames[list.section] || "Хирагана") + "»"));
    head.appendChild(el("span", "levels-count", done + " / " + total + " уровней пройдено"));
    root.appendChild(head);

    var grid = el("div", "levels-grid");
    (list.levels || []).forEach(function (l) {
      var cls = "level-card";
      if (l.review) cls += " review";
      if (l.done) cls += " done";
      if (l.locked) cls += " locked";
      var card = el("button", cls);
      card.type = "button";

      var top = el("div", "lc-top");
      var num = el("div", "lc-num", String(l.number));
      top.appendChild(num);
      var meta = el("div", "lc-meta");
      var name = (l.label || "").replace(/^\d+\s·\s*/, "");
      meta.appendChild(el("div", "lc-name", name || ("Уровень " + l.number)));
      var tags = el("div", "lc-tags");
      if (l.review) tags.appendChild(el("span", "lc-tag tag-review", "тест"));
      else if (l.newCount > 0) tags.appendChild(el("span", "lc-tag tag-new", "+" + l.newCount + " новых"));
      if (l.done) tags.appendChild(el("span", "lc-tag tag-done", "пройдено"));
      meta.appendChild(tags);
      top.appendChild(meta);
      var badge = el("div", "lc-badge");
      badge.appendChild(icon(l.locked ? "lock" : (l.done ? "check" : "play")));
      top.appendChild(badge);
      card.appendChild(top);

      var frac = Math.max(0, Math.min(l.known || 0, l.total || 0));
      var bar = el("div", "prog-bar lc-bar");
      var fill = el("div", "prog-fill" + (l.review ? " p-blue" : ""));
      fill.style.width = ((l.total || 0) > 0 ? Math.round(100 * frac / l.total) : 0) + "%";
      bar.appendChild(fill);
      card.appendChild(bar);
      card.appendChild(el("div", "lc-progress-num", frac + " / " + (l.total || 0) + (isPhrase ? " фраз" : " знаков")));

      if (l.locked) {
        card.disabled = true;
        card.title = "Сначала пройдите предыдущий уровень";
      } else {
        card.title = l.review
          ? (l.done ? "Пройти тест ещё раз" : "Пройти тест")
          : ((l.done ? "Повторить уровень " : "Начать уровень ") + l.number);
        card.addEventListener("click", function () {
          sendAction("select", "level:" + list.section + ":" + l.number);
        });
      }
      grid.appendChild(card);
    });
    root.appendChild(grid);
  }

  // ---------- level study phase ----------

  // renderStudy shows one symbol of the level at a time (gojuon order, new
  // signs first). The user browses the deck, hears each sign via TTS and
  // starts the quiz when ready. Navigation travels over the "answer" channel
  // with control values understood by the server (prev / next / quiz / levels).
  function renderStudy(root, study) {
    if (!study) return;
    var wrap = el("div", "study-wrap");
    root.appendChild(wrap);

    var head = el("div", "study-head");
    head.appendChild(el("div", "study-label", study.levelLabel || ("Уровень " + study.level)));
    var dots = el("div", "study-dots");
    (study.cards || []).forEach(function (c, i) {
      var d = el("span", "sd" + (i === study.index ? " cur" : "") + (c.isNew ? " new" : ""));
      d.title = "Знак " + (i + 1) + " из " + study.cards.length;
      dots.appendChild(d);
    });
    head.appendChild(dots);
    wrap.appendChild(head);

    var card = study.cards && study.cards[study.index];
    if (card) {
      // Phrase levels reuse the study deck, but a whole phrase never fits the
      // giant single-glyph hero (up to 120px). Render phrases as .phrase-card
      // so they wrap inside the tile; single kana keep the big hero. The
      // section name arrives from the server ("phrases" vs a script name).
      var isPhraseItem = study.section === "phrases";
      if (isPhraseItem) {
        wrap.appendChild(el("div", "phrase-card study-phrase", card.symbol));
      } else {
        var hero = el("div", "kana-hero study-hero");
        hero.appendChild(el("div", "kana", card.symbol));
        wrap.appendChild(hero);
      }

      var readRow = el("div", "study-read");
      readRow.appendChild(el("span", "sr-reading", card.reading));
      var sb = el("button", "btn btn-ghost icon-btn sr-speak");
      sb.type = "button";
      sb.title = "Произнести чтение знака";
      sb.appendChild(icon("volume"));
      sb.addEventListener("click", function () {
        if (!speakKana(card.symbol)) showSpeakHint(sb);
      });
      readRow.appendChild(sb);
      if (card.isNew) readRow.appendChild(el("span", "lc-tag tag-new", "новый знак"));
      else readRow.appendChild(el("span", "lc-tag", "уже знаком"));
      wrap.appendChild(readRow);
    }

    var acts = el("div", "study-actions");
    acts.appendChild(button("Назад", "chevL", "", function () { sendAction("answer", "prev"); }));
    var isLast = study.index >= (study.cards || []).length - 1;
    acts.appendChild(button(isLast ? "К упражнению" : "Далее", isLast ? "check" : "chevR",
      "btn-primary", function () { sendAction("answer", isLast ? "quiz" : "next"); }));
    acts.appendChild(button("К уровням", "home", "subtle", function () { sendAction("answer", "levels"); }));
    wrap.appendChild(acts);

    // Keyboard navigation mirrors the buttons.
    document.onkeydown = function (ev) {
      if (lastState !== null && lastState.view !== "study") { document.onkeydown = null; return; }
      if (ev.key === "ArrowRight") { ev.preventDefault(); sendAction("answer", isLast ? "quiz" : "next"); }
      else if (ev.key === "ArrowLeft") { ev.preventDefault(); sendAction("answer", "prev"); }
      else if (ev.key === "Enter") { ev.preventDefault(); sendAction("answer", "quiz"); }
    };
  }

  // Which pane of the kana screen is shown ("exercise" or "table"), chosen by
  // the user via toggle buttons. Remembered while the same question is on
  // screen; a new question resets it to the exercise so training stays the
  // default flow.
  var kanaPane = "exercise";
  var kanaPanePrompt = null;

  function renderQuiz(root, quiz) {
    if (!quiz) return;
    var wrap = el("div", "quiz-wrap");
    root.appendChild(wrap);

    // Kana exercise: one panel at a time — either the current task
    // (exercise) or the full alphabet table — switched by toggle buttons so
    // the user can study the script first and then train it.
    var kanaTabs = quiz.kind === "kana" && Array.isArray(quiz.table) && quiz.table.length > 0;
    // Reset the pane choice when a new question appears: training is the
    // default flow, the table is an opt-in reference.
    if (kanaPanePrompt !== quiz.prompt) {
      kanaPanePrompt = quiz.prompt;
      kanaPane = "exercise";
    }
    var exercise = el("div", "quiz-exercise");
    if (kanaTabs) {
      var tabs = el("div", "quiz-tabs");
      var tabEx = el("button", "quiz-tab" + (kanaPane === "exercise" ? " active" : ""));
      tabEx.type = "button";
      tabEx.appendChild(icon("check"));
      tabEx.appendChild(el("span", null, "Упражнение"));
      var tabTb = el("button", "quiz-tab" + (kanaPane === "table" ? " active" : ""));
      tabTb.type = "button";
      tabTb.appendChild(icon("book"));
      tabTb.appendChild(el("span", null, "Алфавит"));
      tabs.appendChild(tabEx);
      tabs.appendChild(tabTb);
      wrap.appendChild(tabs);

      tabEx.addEventListener("click", function () {
        kanaPane = "exercise";
        if (lastState) render(lastState);
      });
      tabTb.addEventListener("click", function () {
        kanaPane = "table";
        if (lastState) render(lastState);
      });

      if (kanaPane === "table") {
        var tablePanel = el("div", "kana-table-panel");
        tablePanel.appendChild(el("div", "kt-caption", "Алфавит"));
        var tbl = el("table", "kana-table");
        var tbody = el("tbody");
        quiz.table.forEach(function (row) {
          var tr = el("tr");
          (row.cells || []).forEach(function (cell) {
            var td = el("td");
            td.appendChild(el("span", "kt-sym", cell.symbol));
            td.appendChild(el("span", "kt-read", cell.reading));
            if (cell.symbol === quiz.prompt) td.className = "current";
            td.title = "Произнести «" + cell.reading + "»";
            td.addEventListener("click", function () {
              if (!speakKana(cell.symbol)) showSpeakHint(td);
            });
            tr.appendChild(td);
          });
          tbody.appendChild(tr);
        });
        tbl.appendChild(tbody);
        tablePanel.appendChild(tbl);
        wrap.appendChild(tablePanel);
        return;
      }
      wrap.appendChild(exercise);
    } else {
      exercise = wrap;
    }

    if (quiz.retry) exercise.appendChild(el("div", "badge-retry", "Этот материал был сложным — попробуйте ещё раз"));

    if (quiz.kind === "kana") {
      var hero = el("div", "kana-hero");
      hero.appendChild(el("div", "kana", quiz.prompt));
      exercise.appendChild(hero);
    } else {
      exercise.appendChild(el("div", "phrase-card", quiz.prompt));
      // Phrase screen: let the user hear the phrase pronounced in Japanese.
      var speakRow = el("div", "speak-row");
      speakRow.appendChild(speakBtn(quiz.prompt));
      exercise.appendChild(speakRow);
    }

    if (quiz.translation) {
      var tr = el("div", "translation");
      tr.appendChild(el("b", null, quiz.kind === "kana" ? "Чтение: " : "Перевод: "));
      tr.appendChild(document.createTextNode(quiz.translation));
      if (quiz.kind !== "kana") {
        // Translation revealed — offer to hear the original phrase again.
        tr.appendChild(speakBtn(quiz.prompt));
      }
      appendPhraseNotes(tr, quiz.notes);
      exercise.appendChild(tr);
    }

    if (quiz.input) {
      if (quiz.kind === "kana") {
        var form = el("form", "answer-form");
        var input = el("input");
        input.type = "text";
        input.autocomplete = "off";
        input.spellcheck = false;
        input.placeholder = "Введите чтение ромадзи…";
        var submit = button("", "home", "btn-primary icon-btn");
        submit.type = "submit";
        submit.title = "Отправить ответ";
        submit.replaceChildren(icon("home"));
        form.appendChild(input);
        form.appendChild(submit);
        form.addEventListener("submit", function (ev) {
          ev.preventDefault();
          sendAction("answer", input.value);
          input.value = "";
          input.focus();
        });
        exercise.appendChild(form);
        setTimeout(function () { input.focus(); }, 30);
      } else {
        var acts = el("div", "phrase-actions");
        acts.appendChild(paBtn("Могу перевести", "check", "ok", function () { sendAction("answer", "know"); }));
        if (!quiz.translation) {
          // Once the translation is revealed this button is hidden; the user
          // decides about this same phrase and only then moves to the next one.
          acts.appendChild(paBtn("Показать перевод", "eye", "info", function () { sendAction("answer", "show"); }));
        }
        acts.appendChild(paBtn("Не могу перевести", "x", "warn", function () { sendAction("answer", "unknown"); }));
        acts.appendChild(paBtn("В главное меню", "home", "subtle", function () { sendAction("answer", "menu"); }));
        exercise.appendChild(acts);
      }
    }

    if (quiz.hint) {
      var isFb = /^(Верно|Неверно|Пустой)/.test(quiz.hint);
      if (isFb) {
        var fb = el("div", "feedback " + (/^Верно/.test(quiz.hint) ? "ok" : "bad"));
        fb.appendChild(el("div", "fb-title", quiz.hint));
        if (quiz.translation) {
          var line = el("div", "fb-answer");
          line.appendChild(el("b", null, quiz.prompt));
          line.appendChild(document.createTextNode(" — " + quiz.translation));
          fb.appendChild(line);
        }
        // After a correct/incorrect kana answer the session waits for another
        // "answer" action to move on: give the user an explicit continue button.
        var contRow = el("div", "feedback-actions");
        contRow.appendChild(button("Продолжить", "check", "btn-primary", function () {
          sendAction("answer", "continue");
        }));
        fb.appendChild(contRow);
        exercise.appendChild(fb);
        setTimeout(function () {
          var b = contRow.querySelector("button");
          if (b) b.focus();
        }, 30);
      } else {
        exercise.appendChild(el("p", "quiz-hint", quiz.hint));
      }
    }
  }

  function paBtn(label, iconName, cls, onClick) {
    var b = el("button", "btn pa-btn " + cls);
    b.type = "button";
    b.appendChild(icon(iconName));
    b.appendChild(el("span", "pa-label", label));
    b.addEventListener("click", onClick);
    return b;
  }

  // appendPhraseNotes draws the usage explanations of the dictionary words
  // contained in a phrase, right under its revealed translation.
  function appendPhraseNotes(box, notes) {
    (notes || []).forEach(function (note) {
      box.appendChild(el("div", "phrase-note", note));
    });
  }

  // renderPhraseList draws every phrase. A click reveals the translation and
  // speaks the Japanese text; another click on an open row speaks it again.
  function renderPhraseList(root, state) {
    var catalog = state.phraseList;
    if (!catalog) return;
    if (state.subtitle) root.appendChild(el("p", "menu-subtitle", state.subtitle));

    (catalog.groups || []).forEach(function (group) {
      var sec = el("section", "phrase-group");
      if (group.label) sec.appendChild(el("h3", null, group.label));
      var list = el("div", "phrase-list");
      (group.items || []).forEach(function (item) {
        var row = el("button", "phrase-row");
        row.type = "button";
        row.setAttribute("aria-expanded", "false");
        var main = el("div", "pr-main");
        main.appendChild(el("span", "pr-jp", item.text));
        main.appendChild(icon("volume", "tiny"));
        row.appendChild(main);
        row.addEventListener("click", function () {
          if (!row.classList.contains("open")) {
            row.classList.add("open");
            row.setAttribute("aria-expanded", "true");
            var tr = el("div", "pr-tr");
            tr.appendChild(el("b", null, "Перевод: "));
            tr.appendChild(document.createTextNode(item.translation || ""));
            appendPhraseNotes(tr, item.notes);
            row.appendChild(tr);
          }
          if (!speakJapanese(item.text)) showSpeakHint(row);
        });
        list.appendChild(row);
      });
      sec.appendChild(list);
      root.appendChild(sec);
    });
  }

  // renderDialogues draws scenes built from the phrase catalog. Each scene
  // stays folded until its title is opened; a click on a line then reveals
  // the translation and speaks the Japanese text.
  function renderDialogues(root, state) {
    var catalog = state.dialogues;
    if (!catalog) return;
    if (state.subtitle) root.appendChild(el("p", "menu-subtitle", state.subtitle));

    (catalog.dialogues || []).forEach(function (dlg) {
      var linesSrc = dlg.lines || [];
      var sec = el("details", "dialogue" + (dlg.known ? " known" : ""));
      var head = el("summary", "dlg-head");
      var titles = el("span", "dlg-head-text");
      titles.appendChild(el("span", "dlg-title", dlg.title || "Диалог"));
      titles.appendChild(el("span", "dlg-count", ruReplicas(linesSrc.length)));
      head.appendChild(titles);
      var side = el("span", "dlg-head-side");
      if (dlg.known) side.appendChild(icon("check", "dlg-done"));
      side.appendChild(icon("chevR", "dlg-chev"));
      head.appendChild(side);
      sec.appendChild(head);
      sec.addEventListener("toggle", function () {
        if (dlg.title) openDialogues[dlg.title] = sec.open;
      });
      if (dlg.title && openDialogues[dlg.title]) sec.open = true;

      var lines = el("div", "dlg-lines");
      linesSrc.forEach(function (line) {
        var side = line.speaker === "Б" ? "b" : "a";
        var wrap = el("div", "dlg-line speaker-" + side);
        wrap.appendChild(el("span", "dlg-who", line.speaker || ""));
        var row = el("button", "dlg-bubble");
        row.type = "button";
        row.setAttribute("aria-expanded", "false");
        var main = el("div", "pr-main");
        main.appendChild(el("span", "pr-jp", line.text));
        main.appendChild(icon("volume", "tiny"));
        row.appendChild(main);
        row.addEventListener("click", function () {
          if (!row.classList.contains("open")) {
            row.classList.add("open");
            row.setAttribute("aria-expanded", "true");
            var tr = el("div", "pr-tr");
            tr.appendChild(el("b", null, "Перевод: "));
            tr.appendChild(document.createTextNode(line.translation || ""));
            appendPhraseNotes(tr, line.notes);
            row.appendChild(tr);
          }
          if (!speakJapanese(line.text)) showSpeakHint(row);
        });
        wrap.appendChild(row);
        lines.appendChild(wrap);
      });
      var mark = el("button", "btn dlg-know" + (dlg.known ? " known" : ""));
      mark.type = "button";
      mark.appendChild(icon("check"));
      mark.appendChild(el("span", null, dlg.known ? "Выучено" : "Отметить выученным"));
      mark.addEventListener("click", function () {
        sendAction("select", "dialogue-know:" + (dlg.title || ""));
      });
      lines.appendChild(mark);
      sec.appendChild(lines);
      root.appendChild(sec);
    });
  }

  function ruReplicas(n) {
    var n100 = n % 100;
    var word = "реплик";
    if (n100 < 11 || n100 > 14) {
      switch (n % 10) {
        case 1: word = "реплика"; break;
        case 2:
        case 3:
        case 4: word = "реплики"; break;
      }
    }
    return n + " " + word;
  }

  // renderDict draws every unique word from the phrases. The gloss is always
  // visible; a click speaks the Japanese word. Learned words come first (the
  // server sorts them) and are drawn as green cards.
  function renderDict(root, state) {
    var dict = state.dict;
    if (!dict) return;
    var total = dict.total;
    if (typeof total !== "number") total = (dict.words || []).length;
    var count = el("div", "dict-count");
    count.appendChild(el("span", "dict-count-num", String(total)));
    count.appendChild(el("span", "dict-count-label", ruWords(total)));
    root.appendChild(count);
    if (state.subtitle) root.appendChild(el("p", "menu-subtitle", state.subtitle));
    var grid = el("div", "dict-grid");
    (dict.words || []).forEach(function (word) {
      var card = el("button", "dict-card" + (word.known ? " known" : ""));
      card.type = "button";
      card.title = "Произнести слово";
      var top = el("div", "dw-top");
      top.appendChild(el("span", "dw-jp", word.text));
      if (word.known) {
        top.appendChild(icon("check", "tiny"));
      } else {
        top.appendChild(icon("volume", "tiny"));
      }
      card.appendChild(top);
      card.appendChild(el("span", "dw-tr", word.translation || ""));
      if (word.note) {
        card.appendChild(el("span", "dw-note", word.note));
      }
      card.addEventListener("click", function () {
        if (!speakJapanese(word.text)) showSpeakHint(card);
      });
      grid.appendChild(card);
    });
    root.appendChild(grid);
  }

  function ruWords(n) {
    var n100 = n % 100;
    if (n100 >= 11 && n100 <= 14) return "слов";
    switch (n % 10) {
      case 1: return "слово";
      case 2:
      case 3:
      case 4: return "слова";
      default: return "слов";
    }
  }

  // ---------- grammar (theory cards) ----------

  // renderGrammar draws the lessons of the phrase hub's grammar section: one
  // expandable card per topic. A folded card shows only its title and summary;
  // opening it sends "grammar-read:<id>" so the server marks the topic read and
  // redraws the list unfolded. After the round trip the same card must stay
  // open across later redraws too, which is what openGrammar tracks (the same
  // trick as openDialogues).
  var openGrammar = {};

  function ruTopics(n) {
    var n100 = n % 100;
    if (n100 >= 11 && n100 <= 14) return "тем";
    switch (n % 10) {
      case 1: return "тема";
      case 2:
      case 3:
      case 4: return "темы";
      default: return "тем";
    }
  }

  function renderGrammar(root, state) {
    var gram = state.grammar;
    if (!gram) return;
    if (state.subtitle) root.appendChild(el("p", "menu-subtitle", state.subtitle));

    var head = el("div", "grammar-head");
    head.appendChild(el("span", "grammar-count", (gram.total || 0) + " " + ruTopics(gram.total || 0)));
    head.appendChild(el("span", "grammar-read", "прочитано: " + (gram.read || 0)));
    root.appendChild(head);

    (gram.topics || []).forEach(function (topic) {
      var wasOpen = !!openGrammar[topic.id];
      var sec = el("details", "grammar-card" + (topic.read ? " read" : "") + (wasOpen || topic.open ? " opened" : ""));
      if (topic.open) openGrammar[topic.id] = true;
      var headRow = el("summary", "gc-head");
      var titles = el("span", "gc-head-text");
      titles.appendChild(el("span", "gc-title", topic.title || "Тема"));
      if (topic.subtitle) titles.appendChild(el("span", "gc-subtitle", topic.subtitle));
      headRow.appendChild(titles);
      var side = el("span", "gc-head-side");
      if (topic.read) side.appendChild(icon("check", "gc-done"));
      side.appendChild(icon("chevR", "gc-chev"));
      headRow.appendChild(side);
      sec.appendChild(headRow);

      if (topic.summary) sec.appendChild(el("p", "gc-summary", topic.summary));

      var body = el("div", "gc-body");
      (topic.points || []).forEach(function (point) {
        var blk = el("div", "gc-point");
        if (point.heading) blk.appendChild(el("h4", "gc-h", point.heading));
        (point.lines || []).forEach(function (line) {
          blk.appendChild(el("p", "gc-line", line));
        });
        body.appendChild(blk);
      });

      if ((topic.examples || []).length > 0) {
        var exBox = el("div", "gc-examples");
        exBox.appendChild(el("h4", "gc-h", "Примеры"));
        topic.examples.forEach(function (ex) {
          var row = el("button", "gc-example");
          row.type = "button";
          row.setAttribute("aria-expanded", "false");
          var main = el("div", "pr-main");
          main.appendChild(el("span", "pr-jp", ex.text));
          main.appendChild(icon("volume", "tiny"));
          row.appendChild(main);
          row.addEventListener("click", function () {
            if (!row.classList.contains("open")) {
              row.classList.add("open");
              row.setAttribute("aria-expanded", "true");
              var tr = el("div", "pr-tr");
              tr.appendChild(el("b", null, "Перевод: "));
              tr.appendChild(document.createTextNode(ex.translation || ""));
              if (ex.note) tr.appendChild(el("div", "phrase-note", ex.note));
              row.appendChild(tr);
            }
            if (!speakJapanese(ex.text)) showSpeakHint(row);
          });
          exBox.appendChild(row);
        });
        body.appendChild(exBox);
      }

      if (topic.tip) {
        body.appendChild(el("p", "gc-tip", topic.tip));
      }
      sec.appendChild(body);

      sec.addEventListener("toggle", function () {
        openGrammar[topic.id] = sec.open;
        if (sec.open && !topic.read) {
          sendAction("select", "grammar-read:" + topic.id);
        }
      });
      if (wasOpen || topic.open) sec.open = true;
      root.appendChild(sec);
    });
  }

  function renderStats(root, stats) {
    if (!stats) return;
    var score = el("div", "stats-score");
    score.appendChild(el("span", "big", String(stats.correct)));
    score.appendChild(el("span", "total", "из " + stats.total + " верно"));
    root.appendChild(score);

    root.appendChild(statsSection("Выучено", stats.known, false));
    root.appendChild(statsSection("Осталось", stats.rest, true));

    var acts = el("div", "stats-actions");
    acts.appendChild(button("В главное меню", "home", "btn-primary", function () { sendAction("select", "main"); }));
    root.appendChild(acts);
  }

  function statsSection(title, items, dim) {
    var sec = el("div", "stats-section");
    sec.appendChild(el("h3", null, title));
    if (!items || items.length === 0) {
      sec.appendChild(el("div", "stats-empty", dim ? "Все знаки выучены!" : "Пока ничего не выучено."));
      return sec;
    }
    var grid = el("div", "stats-grid");
    items.forEach(function (it) {
      var cell = el("div", "stat-cell" + (dim ? " dim" : ""));
      cell.appendChild(el("span", "sym", it.symbol));
      cell.appendChild(el("span", "read", it.reading));
      grid.appendChild(cell);
    });
    sec.appendChild(grid);
    return sec;
  }

  function renderDone(root, state) {
    var d = state.done || {};
    var card = el("div", "center-card");
    var bi = el("div", "big-icon");
    bi.appendChild(icon(d.levelDone === false ? "reset" : "trophy"));
    card.appendChild(bi);
    card.appendChild(el("h3", null, state.title || "Готово!"));
    if (state.done) card.appendChild(el("p", null, d.message));
    var acts = el("div", "center-actions");
    if (!sessionEnded) {
      if (d.section && d.level) {
        // Level course result: continue with the next level when it is
        // unlocked, otherwise go back to the level map.
        if (d.levelDone && d.nextOpen) {
          acts.appendChild(button("Следующий уровень", "chevR", "btn-primary", function () {
            sendAction("select", "level:" + d.section + ":" + (d.level + 1));
          }));
        }
        acts.appendChild(button("Пройти ещё раз", "reset", "", function () {
          sendAction("select", "level:" + d.section + ":" + d.level);
        }));
        acts.appendChild(button("К уровням", "book", d.levelDone && d.nextOpen ? "" : "btn-primary", function () {
          sendAction("select", "levels:" + d.section);
        }));
      }
      acts.appendChild(button("В главное меню", "home", "", function () { sendAction("select", "main"); }));
    }
    card.appendChild(acts);
    root.appendChild(card);
  }

  function renderNotice(root, notice) {
    if (!notice) return;
    var card = el("div", "center-card danger");
    var bi = el("div", "big-icon");
    bi.appendChild(icon(notice.confirm ? "reset" : "x"));
    card.appendChild(bi);
    card.appendChild(el("h3", null, "Подтвердите действие"));
    card.appendChild(el("p", null, notice.message));
    var acts = el("div", "center-actions");
    if (notice.confirm) {
      acts.appendChild(button("Да, сбросить", "check", "btn-primary", function () { sendAction("confirm", null, true); }));
      acts.appendChild(button("Отмена", "home", "", function () { sendAction("confirm", null, false); }));
    } else {
      acts.appendChild(button("В главное меню", "home", "btn-primary", function () { sendAction("select", "main"); }));
    }
    card.appendChild(acts);
    root.appendChild(card);
  }

  function renderClosed() {
    sessionEnded = true;
    screenEl.textContent = "";
    var card = el("div", "center-card");
    var bi = el("div", "big-icon");
    bi.appendChild(icon("power"));
    card.appendChild(bi);
    card.appendChild(el("h3", null, "Сессия завершена"));
    card.appendChild(el("p", null, "Обновите страницу, чтобы начать заново."));
    screenEl.appendChild(card);
    backBtn.hidden = true;
  }

  // ---------- websocket ----------

  function connect() {
    var proto = location.protocol === "https:" ? "wss:" : "ws:";
    // The tab id rides along as a query parameter so the server can key its
    // last-screen cache to this exact browser tab (survives reloads).
    ws = new WebSocket(proto + "//" + location.host + "/ws?tab=" + encodeURIComponent(tabId));

    ws.onopen = function () {
      setChip("chip-ok", "подключено");
      reconnectDelay = 1000;
      sendRestore();
    };

    ws.onmessage = function (ev) {
      var msg;
      try { msg = JSON.parse(ev.data); } catch (e) { return; }
      if (msg.type === "state") {
        render(msg.state);
      } else if (msg.type === "closed") {
        renderClosed();
      }
    };

    ws.onclose = function () {
      if (sessionEnded) {
        setChip("chip-bad", "сессия завершена");
        return;
      }
      setChip("chip-bad", "переподключение…");
      setTimeout(connect, reconnectDelay);
      reconnectDelay = Math.min(reconnectDelay * 2, 15000);
    };
  }

  backBtn.addEventListener("click", function () { sendAction("select", backBtn._dest || "main"); });
  quitBtn.addEventListener("click", function () { sendAction("select", "quit"); });

  connect();
})();
