// Sheepdog: the conversation with your agents, from the sheepdog daemon on this
// computer. Docked in the sidebar this mod is the panel (the status, the voice
// controls, the question, a composer and the timeline); a sidebar too narrow
// for it shows a compact rail, which opens the same panel as a window (also
// what opens when the mod is not docked). It reads the daemon's HTTP API and
// its /events stream and sends a typed line, a tap on a question, the voice's
// controls, a confirmed new conversation, and the Settings actions; it never
// opens /ws, which would take the voice away from the phone. Only this file and
// ui/ import "herdr"; net/ and model/ run under node, so they are tested there
// (dev/design/0012-desktop-client.md, section 6).

import { View } from "gpui-kit";
import { InputState, TextareaState } from "gpui-base";
import { exists } from "fs/promises";
import { connect } from "net";
import { closeOverlay, exec, focused, home, knownAgents, layout as shownLayout, nextCommand, notify, openOverlay, panes, props, run, setShared, shared, spaces, theme, window as appWindow } from "herdr";
import * as herdr from "herdr"; // setBadge: herdr-app 0.1.16 and newer
import { MOD, ROLE } from "./mod.js";
import { baseUrl, hostPort } from "./net/config.js";
import { createHttp } from "./net/http.js";
import { createLive, POLL_MS } from "./net/live.js";
import { focusCommand } from "./model/cards.js";
import { board, boardDue, FACTORY_MOD, factoryJump, failureNote, projects, startArgs, stopArgs, timedOut } from "./model/factory.js";
import { boxAction, fewTasks, FILTER_KEY, openingBox, readFilter } from "./model/graph.js";
import { answerWhere, checkValue, editModels, formatCandidates, kindOf, parseCandidates, proposeRow, readProject } from "./model/projset.js";
import { DRAFT_KEY, keyMaker, readDraft, restored, serializeDraft, submission } from "./model/composer.js";
import { DOCKED_WIDTH, dockedIn, layoutMode, needsDock, resolvePanelLayout } from "./model/layout.js";
import { createOutbox, OUTBOX_KEY, PANEL_WINDOW_FRESH_MS, PANEL_WINDOW_KEY, pendingItems } from "./model/outbox.js";
import { atMemoryLimit, canLoadOlder } from "./model/history.js";
import { amber } from "./model/palette.js";
import { estimateHeight } from "./model/presentation.js";
import { answerLink, answersInApp, APP_DID_NOT_OPEN, coordinatorPane, createAnswers } from "./model/questions.js";
import { keyAction, leaveCommand } from "./model/keys.js";
import { liveSuggestions } from "./model/replies.js";
import * as overlay from "./model/overlay-actions.js";
import { emptySettingsForm, SETTINGS_OPEN_KEY } from "./model/settings.js";
import { badgeStep, badgeText, COPIES_KEY, logView, taskPage, TOAST_KEY, toastPlan } from "./model/task.js";
import { sameValue } from "./model/equal.js";
import { INSTALL_COMMAND, palettePopupOf, sheepdogProgram, startDaemon } from "./model/host-app.js";
import { later } from "./model/later.js";
import { agentsBeforeInstall, installArgv, INSTALLING_AGENT_KEY, INSTALLING_KEY, SETUP_PROMPT, SHEEPDOG_INSTALLER, sheepdogMissing } from "./model/missing.js";
import { layoutNotice, panelUpdateNotice, showsNotice } from "./model/panel-update.js";
import { openCommand } from "./model/setup-link.js";
import { deriveStatus } from "./model/status.js";
import { createStore } from "./model/store.js";
import { layoutEntries } from "./model/timeline.js";
import { createVoice, nobodyAnswers, voiceControls } from "./model/voice.js";
import { AGENTS_MS, freshFolder, NEEDS_URL, phoneCount, projectFolder, refusalFor, SETTING_UP_KEY, setupCall, setupChoice, setupMessage, showWelcome, SKIPPED_KEY, spaceArgs, trackSetup, whereOf } from "./model/welcome.js";
import { agentOverlay } from "./ui/agent.js";
import { factoryView } from "./ui/factory.js";
import { canDraw, graphWindow, scene, scrollHandle } from "./ui/graph.js";
import { menuOverlay } from "./ui/menu.js";
import { pairOverlay } from "./ui/pair.js";
import { projsetWindow } from "./ui/projset.js";
import { panelView, WINDOW } from "./ui/panel.js";
import { resetOverlay } from "./ui/reset.js";
import { settingsOverlay } from "./ui/settings.js";
import { historyWindow } from "./ui/task.js";
import { railView } from "./ui/rail.js";


// A new empty folder for a project under the home folder: the first
// new-project[-N] that is missing (made with mkdir) or empty (one a stopped
// setup left), as { folder, fresh: true }; else null.
async function freshProjectFolder(homeDir) {
  const taken = [];
  for (let path = freshFolder(homeDir, taken); path && taken.length < 50; path = freshFolder(homeDir, taken)) {
    if (!(await exists(path).catch(() => true))) return (await exec("mkdir", [path]).catch(() => null))?.code === 0 ? { folder: path, fresh: true } : null;
    const ls = await exec("ls", ["-A", path]).catch(() => null);
    if (ls?.code === 0 && !String(ls.stdout ?? "").trim()) return { folder: path, fresh: true };
    taken.push(path);
  }
  return null;
}

export default class Sheepdog extends View {
  init(_props, cx) {
    const p = props() ?? {};
    // A window is always the panel; the docked block is the panel too, until
    // its sidebar is too narrow (model/layout.js). Settings, pairing, agent
    // details, New conversation and the header menu are separate overlays.
    this.overlay = p.overlay;
    // The software factory mod's copies are the factory board (mod.js ROLE).
    this.overlayRole = typeof p.role === "string" ? p.role : ROLE !== "block" ? ROLE : p.overlay ? "panel" : "block";
    this.palettePopup = palettePopupOf(this.overlayRole, p);
    const voicePanel = this.overlayRole === "block" || this.overlayRole === "panel";
    const panelCopy = voicePanel || this.overlayRole === "factory";
    this.offerDock = voicePanel && needsDock({ overlay: p.overlay, docked: p.docked });
    this.dockNote = null;
    this.url = p.url || shared("sheepdog.url");
    const base = baseUrl(this.url);
    // What model/overlay-actions.js needs of the view (it has no herdr imports).
    this.base = base;
    this.exec = exec;
    this.platform = () => appWindow()?.platform;
    this.sized = Boolean(this.overlay);
    this.size = this.overlay ? { width: WINDOW.width, height: WINDOW.height } : { width: DOCKED_WIDTH, height: 640 };
    if (this.overlayRole === "panel" && !p.docked) {
      // The palette's Sheepdog opens this window; a docked panel on screen
      // takes the keyboard instead (dev/design/0018-herdr-app.md, section 2).
      try {
        if (dockedIn(shownLayout())) {
          closeOverlay(p.overlay);
          run(`${MOD}.focus`);
        }
      } catch {
        // an herdr-app that cannot tell keeps the window
      }
    }
    if (this.overlayRole === "panel") {
      try {
        setShared(PANEL_WINDOW_KEY, Date.now());
      } catch {
        // shared state errors must not break window init
      }
    }
    this.technical = false;
    this.wantOlder = false; // the end of the list was drawn
    this.memo = null;
    const http = (this.http = createHttp({ fetch, base }));
    if (panelCopy) {
      this.store = createStore({ http, conversation: true });
      this.copyId = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`; // for the badge (model/task.js badgeStep)
      this.initPanel(http, cx);
      if (this.overlayRole === "factory") this.tab = "factory";
      else if (MOD !== FACTORY_MOD) this.checkFactoryMod(cx);
      this.initLive(cx, base);
      this.initWelcome();
      this.initKeys(cx);
      cx.timer.every(250, (cx) => {
        // The window keeps the outbox while it is open (isOutboxOwner).
        try {
          if (this.overlayRole === "panel" && !(Date.now() - shared(PANEL_WINDOW_KEY) < PANEL_WINDOW_FRESH_MS / 3)) setShared(PANEL_WINDOW_KEY, Date.now());
        } catch {
          // shared state errors must not break the timer
        }
        this.pageBack(cx);
        this.loadBoard(cx);
        this.loadTaskLog(cx);
        this.alerts();
        // What has stayed long enough (a note, a settled card) goes.
        this.outbox.prune();
        this.answers.prune(this.store.getState().app);
        this.voice.prune(this.watchRunning());
        this.trackSetup();
        this.trackMissing(cx);
        this.loadWelcome(cx);
      });
    } else if (this.overlayRole === "settings") this.initSettings(cx);
    else if (this.overlayRole === "pair") this.initPair(cx);
    else if (this.overlayRole === "agent") this.initAgent(p.agent, cx);
    else if (this.overlayRole === "reset") this.initReset();
    else if (this.overlayRole === "graph") this.initGraph(p, cx);
    else if (this.overlayRole === "history") this.initHistory(p, cx);
    else if (this.overlayRole === "projset") this.initProjset(p, cx);
    if (!panelCopy && this.overlayRole !== "menu") {
      this.overlayFocus = cx.focus_handle();
      this.overlayFocus.focus();
    }
  }

  // Is the software factory mod installed? Then the Factory tab jumps there.
  async hasFactoryMod() {
    const dir = typeof herdr.appHome === "function" ? herdr.appHome() : null;
    const path = `${dir}/mods/${FACTORY_MOD}/main.js`;
    // fs reads only under home(); herdr-app's home can be elsewhere (HERDR_APP_HOME).
    let found = false;
    try {
      found = dir ? await exists(path) : false;
    } catch {
      found = null;
    }
    this.factoryMod = found ?? (await exec("test", ["-f", path]).catch(() => null))?.code === 0;
    return this.factoryMod;
  }

  checkFactoryMod(cx) {
    cx.spawn(async (cx) => {
      if (await this.hasFactoryMod()) cx.notify();
    });
  }

  onTab(tab, cx) {
    if (tab !== "factory" || MOD === FACTORY_MOD) {
      this.tab = tab;
      cx.notify();
      return;
    }
    // A double click would otherwise see no factory pane twice and open two tabs.
    if (Date.now() - (this.jumpedAt ?? 0) < 1000) return;
    this.jumpedAt = Date.now();
    cx.spawn(async (cx) => {
      if (await this.hasFactoryMod()) {
        const c = factoryJump(panes());
        try {
          run(c.name, c.args);
          return;
        } catch {
          // an herdr-app that cannot open it shows the board here
        }
      }
      this.tab = "factory";
      cx.notify();
    });
  }

  isOutboxOwner() {
    if (this.overlayRole === "panel") return true;
    if (this.overlayRole !== "block" || !this.sized) return false;
    if (layoutMode({ width: this.size.width, overlay: this.overlay }) !== "panel") return false;
    const winAt = shared(PANEL_WINDOW_KEY);
    return !(typeof winAt === "number" && Date.now() - winAt < PANEL_WINDOW_FRESH_MS);
  }

  syncOutbox() {
    if (!this.outbox || !this.store) return;
    const owner = this.isOutboxOwner();
    this.outbox.setActive(owner);
    if (!owner) return;
    const snapshot = this.store.getState();
    this.outbox.reconcile(snapshot.history.items);
    if (snapshot.history.synced || snapshot.daemon === "down") {
      void this.outbox.resume();
    }
  }

  initLive(cx, base) {
    // The data layer is a task: it keeps asking until close().
    cx.spawn(async (cx) => {
      // These notify through this task's `cx`: `init`'s ends when init returns,
      // and a state change after an `await` would throw on it.
      this.outbox.subscribe(() => cx.notify());
      this.answers.subscribe(() => cx.notify());
      this.voice.subscribe(() => cx.notify());
      this.store.subscribe(() => {
        // The conversation may now show what the outbox is waiting on.
        this.syncOutbox();
        cx.notify();
      });
      this.live = createLive({
        store: this.store,
        connect,
        endpoint: hostPort(base),
        clock: { now: () => Date.now(), sleep: (ms) => cx.sleep(ms) },
      });
      await this.live.run();
    });
  }

  // The panel can hold the keyboard: docked, `pane.go` sends "focus"
  // (`"focusable"` in mod.json); as a window it takes them when it opens. The
  // keys are the rules of model/keys.js.
  initKeys(cx) {
    this.panelFocus = cx.focus_handle();
    if (this.overlayRole === "panel") {
      this.panelFocus.focus();
      return;
    }
    cx.spawn(async (cx) => {
      for (;;) {
        if ((await nextCommand()) === "focus") {
          if (layoutMode({ width: this.size.width, overlay: this.overlay }) !== "panel") {
            this.openPanel();
          } else {
            this.panelFocus.focus();
            cx.notify();
          }
        }
      }
    });
  }

  onKey(event, cx) {
    const question = this.answers.cards(this.store.getState().app).find((card) => card.phase === "open") ?? null;
    const phase = deriveStatus(this.store.getState(), this.host()).phase;
    const mod = event.modifiers ?? {};
    const action = keyAction(event.key, {
      onPanel: this.panelFocus.is_focused(),
      question,
      questionVisible: this.sheet?.type === "questions" || this.presentation !== "compact",
      suggestions: this.derived().live,
      modified: Boolean(mod.control || mod.alt || mod.platform || event.ctrl || event.alt || event.cmd || event.platform),
      sheet: this.sheet?.type ?? false,
      window: Boolean(this.overlay),
      busy: this.answers.busy(),
      active: phase === "ok" || phase === "setup",
    });
    if (!action) return;
    cx.stop_propagation();
    if ((this.tab === "factory" || nobodyAnswers(this.store.getState().app)) && (action.type === "composer" || action.type === "send")) return;
    if (action.type === "composer") this.composer.focus();
    else if (action.type === "panel") this.panelFocus.focus();
    else if (action.type === "shortcuts") this.toggleShortcuts(cx);
    else if (action.type === "questions") {
      this.sheet = { type: "questions" };
      this.panelFocus?.focus();
      cx.notify();
    } else if (action.type === "sheet") {
      this.sheet = null;
      this.panelFocus?.focus();
      cx.notify();
    } else if (action.type === "close") this.closeOverlaySelf();
    else if (action.type === "leave") this.leave();
    else if (action.type === "answer") this.answer(action.question, action.option, cx);
    else if (action.type === "send") this.send(action.text, cx, false);
  }

  toggleShortcuts(cx) {
    this.sheet = this.sheet?.type === "shortcuts" ? null : { type: "shortcuts" };
    this.panelFocus?.focus();
    cx.notify();
  }

  // Esc on the panel: the keys go back to the pane that had them (a click
  // into the panel leaves `pane.go` without a starting point, so not pane.go).
  leave() {
    const { name, args } = leaveCommand(focused());
    try {
      run(name, args);
    } catch {
      run("pane.go", { direction: "left" });
    }
  }

  // The composer's textarea (made here, it needs a live host call), the typed
  // lines on their way, the taps on questions and the voice's controls.
  initPanel(http, cx) {
    this.sheet = null; // what is open over the list: a card, the questions, or shortcuts
    this.presentation = null; // inline | compact, once decided (model/presentation.js)
    this.focusNote = null;
    // The Factory tab: the open project, its tasks, and what is open on its board.
    this.tab = "conversation";
    this.fac = { id: null, data: null, folds: {}, panel: null, note: null, busy: {}, task: null, log: null };
    this.goal = TextareaState.new({ placeholder: "What should it build now?", rows: 2 });
    const newKey = keyMaker();
    const refresh = () => this.store.refresh();
    this.outbox = createOutbox({
      http,
      newKey,
      refresh,
      items: () => this.store.getState().history.items,
      active: this.isOutboxOwner(),
      saved: shared(OUTBOX_KEY),
      load: () => shared(OUTBOX_KEY),
      save: (value) => {
        if (this.overlayRole === "panel") setShared(PANEL_WINDOW_KEY, Date.now());
        setShared(OUTBOX_KEY, value);
      },
    });
    this.answers = createAnswers({ http, newKey, exec, refresh });
    this.voice = createVoice({ http, exec, exists, home, newKey, refresh, platform: this.platform, runSetup: () => this.setupInTab(["--terminal"]) });
    // Is Sheepdog.app installed? (Read-only; the timer looks again.)
    this.voice.check();
    this.composer = TextareaState.new({ placeholder: "Message Sheepdog…", rows: 1 });
    this.composer.set_auto_grow(1, 5);
    const savedDraft = readDraft(shared(DRAFT_KEY));
    if (savedDraft) this.composer.set_value(savedDraft);
    this.composer.on("change", () => {
      this.saveDraft(this.composer.value());
    });
    // `submit`, never `change`, triggers sending: an input method's commit fires `change`.
    this.composer.on("submit", (e, cx) => {
      const text = submission(this.composer.value(), e);
      if (text == null) {
        // Enter on nothing: drop the newline it inserted. Shift+Enter keeps its.
        if (!e.shift) this.setComposerValue("");
        return;
      }
      this.send(text, cx, true);
    });
  }

  saveDraft(value) {
    try {
      setShared(DRAFT_KEY, serializeDraft(value));
    } catch {
      // shared state errors must never break typing
    }
  }

  setComposerValue(value) {
    this.composer.set_value(value);
    this.saveDraft(value);
  }

  initSettings(cx) {
    // Which sections are open is remembered between openings.
    this.settingsForm = emptySettingsForm(shared(SETTINGS_OPEN_KEY));
    overlay.loadSettings(this, cx);
  }

  // Rename's input: made in the press (it needs a live host call), one at a time.
  startRename(id, name, cx) {
    this.renameInput?.release();
    this.renameInput = InputState.new({ value: name, placeholder: "Name for this device" });
    this.renameInput.on("submit", (_e, cx) => overlay.saveRename(this, id, this.renameInput.value(), cx));
    this.renameInput.focus();
    overlay.startRename(this, id, cx);
  }

  toggleSettingsSection(id, cx) {
    overlay.toggleSettingsSection(this, id, cx);
    setShared(SETTINGS_OPEN_KEY, this.settingsForm.open);
  }

  initPair(cx) {
    this.pairForm = { loading: true, error: "", link: "", matrix: null };
    overlay.loadPair(this, cx, false);
  }

  initAgent(name, cx) {
    this.agentName = String(name || "");
    this.agentForm = { loading: true, error: "", agent: null };
    overlay.loadAgent(this, cx);
  }

  initReset() {
    this.resetForm = { busy: false, error: "" };
    const newKey = keyMaker();
    this.newResetKey = newKey;
    this.resetKey = newKey();
  }

  // Sends a typed line: what the textarea held (`fromComposer`) or a tapped
  // suggested reply. Follow-ups sent while a turn runs queue in FIFO order;
  // failed sends stay retryable inline in the composer.
  send(text, cx, fromComposer) {
    if (fromComposer) this.setComposerValue("");
    cx.spawn(async (cx) => {
      await this.outbox.submit(text);
      cx.notify();
    });
  }

  retryOutbox(key, cx) {
    cx.spawn(async (cx) => {
      await this.outbox.retry(key);
      cx.notify();
    });
  }

  editOutbox(key, cx) {
    const text = this.outbox.take(key);
    if (text != null) {
      this.setComposerValue(restored(text, this.composer.value()));
      this.composer.focus();
    }
    cx.notify();
  }

  removeOutbox(key, cx) {
    this.outbox.remove(key);
    cx.notify();
  }

  answer(question, option, cx) {
    cx.spawn(async () => {
      await this.answers.answer(question, option);
    });
  }

  // Shows the agent a card is about in herdr-app, in place of the phone's agent window.
  focusAgent(card, cx) {
    const command = focusCommand(card);
    if (!command) return;
    try {
      run(command.name, command.args);
      this.focusNote = null;
    } catch {
      this.focusNote = "herdr-app could not show that agent.";
    }
    cx.notify();
  }

  // A press on a row of the list (its key is the row id): a card opens, or,
  // when the row names an agent, that agent's details do.
  openRow(key, cx) {
    const item = this.entries().find((e) => e.row.id === key)?.row.item;
    if (item?.card) {
      this.sheet = { type: "card", card: item.card };
      this.focusNote = null;
      this.panelFocus?.focus();
      cx.notify();
      return;
    }
    const agent = String(item?.agent || "").trim();
    if (agent) this.openAgentDetails(agent);
  }

  // The end of the list was drawn (render cannot ask: it may not notify): page
  // back. Older rows are added below, so nothing moves under the reader.
  pageBack(cx) {
    if (!this.wantOlder) return;
    this.wantOlder = false;
    cx.spawn(async () => {
      await this.store.loadOlder();
    });
  }

  // What the list draws and the composer offers, for the history as it is and
  // the lines still on their way, worked out once per change: the entries, and
  // the suggested replies that can still be tapped.
  derived() {
    const { history, replies } = this.store.getState();
    const sending = this.outbox.getState().entries;
    const m = this.memo;
    if (m?.history !== history || m.technical !== this.technical || m.sending !== sending || m.replies !== replies) {
      const items = [...history.items, ...pendingItems(sending)];
      this.memo = { history, technical: this.technical, sending, replies, entries: layoutEntries(items, { showTechnical: this.technical }), live: liveSuggestions(items, replies) };
    }
    return this.memo;
  }

  entries() {
    return this.derived().entries;
  }

  // How the open questions float: the cards, and inline or compact for this
  // window (resolved by model/layout.js without double-counting the 55% budget).
  questions(cards, presentation) {
    this.presentation = presentation;
    // With nothing to answer there is nothing to open.
    if (cards.length === 0 && this.sheet?.type === "questions") this.sheet = null;
    return {
      cards,
      presentation: this.presentation,
      busy: this.answers.busy(),
      onAnswer: (q, option, cx) => this.answer(q, option, cx),
      // Only where Sheepdog.app runs; elsewhere the factory card only says where to answer.
      appMode: answersInApp(this.host()),
      onOpenApp: (q) => this.answers.openApp(q),
      // The start card's Show the coordinator, as an agent card's Show does.
      coordinatorOf: (q) => coordinatorPane(q, this.store.getState().app),
      onShowCoordinator: (pane, cx) => this.focusAgent({ pane_id: pane }, cx),
      onOpen: (_e, cx) => {
        this.sheet = { type: "questions" };
        this.panelFocus?.focus();
        cx.notify();
      },
    };
  }

  async close() {
    if (this.overlayRole === "panel") {
      try {
        setShared(PANEL_WINDOW_KEY, null);
      } catch {
        // shared state errors must not break teardown
      }
    }
    this.live?.stop();
    // The badge does not outlive the last copy of the panel (model/task.js badgeStep).
    if (this.store) this.applyBadge(badgeStep({ copies: shared(COPIES_KEY), self: this.copyId, now: Date.now(), closing: true }));
    // A held hold-to-talk must not leave the microphone open.
    this.voice?.pttUp();
    this.composer?.release();
  }

  // The rail opens the panel as a window; `docked` tells that copy it came
  // from the docked block, so it does not offer docking.
  openPanel() {
    if (this.overlayRole === "block") {
      try {
        setShared(PANEL_WINDOW_KEY, Date.now());
      } catch {
        // shared state errors must not block opening the window
      }
      this.syncOutbox();
    }
    // One window, remembered where it was dropped and back after a restart.
    openOverlay({ mod: MOD, props: { role: "panel", docked: true, ...(this.url ? { url: this.url } : {}) }, kind: "window", key: "sheepdog-panel", keep: true, ...WINDOW });
  }

  overlayProps(extra = {}) {
    return { ...(this.url ? { url: this.url } : {}), ...extra };
  }

  closeOverlaySelf() {
    closeOverlay(props().overlay);
  }

  // The palette's panel is herdr-app's mod.open popup, drawn above every
  // window: once a window opens from it (or from its menu), it goes, so the
  // window shows (as Project settings does, PR 10).
  openWindow(spec) {
    openOverlay(spec);
    if (this.palettePopup) closeOverlay(this.palettePopup);
  }

  openHeaderMenu() {
    openOverlay({
      mod: MOD,
      kind: "popup",
      width: 240,
      props: this.overlayProps({ role: "menu", popup: this.palettePopup }),
    });
  }

  chooseMenu(role) {
    closeOverlay(props().overlay);
    this.openRole(role);
  }

  // Settings, pairing or New conversation, over the layout.
  openRole(role) {
    if (role === "reset") {
      this.openWindow({
        mod: MOD,
        kind: "dialog",
        width: 400,
        props: this.overlayProps({ role }),
      });
    } else {
      const size = role === "settings" ? { width: 540, height: 700 } : { width: 410, height: 650 };
      this.openWindow({
        mod: MOD,
        kind: "window",
        key: `sheepdog-${role}`,
        props: this.overlayProps({ role }),
        ...size,
      });
    }
  }

  openAgentDetails(name) {
    this.openWindow({
      mod: MOD,
      kind: "window",
      key: "sheepdog-agent-details",
      width: 440,
      height: 500,
      props: this.overlayProps({ role: "agent", agent: name }),
    });
  }

  // The one step toward the sidebar the mod can take: a copy of the shown
  // layout is a layout you own (layout.clone, which switches to it). Adding
  // the block to it is the user's (see ui/panel.js's hint, README.md).
  copyLayout(cx) {
    const name = shared("layout");
    try {
      if (typeof name !== "string" || !name) throw new Error("no layout name");
      run("layout.clone", { name });
      this.dockNote = null;
    } catch {
      this.dockNote = "herdr-app could not copy the layout. Copy it from herdr-app's layout menu instead.";
    }
    cx.notify();
  }

  // The voice's buttons: what each sends is model/voice.js's.
  voiceHandlers(controls) {
    const send = (action) => (cx) => {
      if (!action) return;
      cx.spawn(async () => {
        await this.voice.send(action);
      });
    };
    return {
      talk: send(controls.talk.action),
      mute: send("mute"),
      stop: send("stop"),
      useHere: send("use-here"),
      action: send(controls.action?.id),
      addVoice: (cx) => this.runSetup(cx),
      pttDown: (cx) => {
        cx.spawn(async () => {
          await this.voice.pttDown();
        });
      },
      pttUp: (cx) => {
        cx.spawn(async () => {
          await this.voice.pttUp();
        });
      },
    };
  }

  // The facts about this computer that model/host-app.js words: where the
  // app is looked for and whether it runs. Read-only.
  host() {
    const { installed, running, appVersion } = this.voice.getState();
    return { platform: this.platform(), installed, running, appVersion };
  }

  // Is "is Sheepdog.app running" worth asking: macOS, daemon up, no holder.
  watchRunning() {
    const host = this.host();
    return host.platform === "macos" && deriveStatus(this.store.getState(), host).voice.noHolder === true;
  }

  // Start Sheepdog (daemon down): `sheepdog start`, then look again. `cx` is
  // the click's; the async part uses only the spawned context (model/later.js).
  startDaemon(cx) {
    if (this.starting) return;
    this.starting = true;
    this.downNote = "Starting Sheepdog…";
    cx.notify();
    later(cx, async (acx) => {
      const result = await startDaemon(exec, { exists, home: home() });
      this.starting = false;
      this.downNote = result.ok ? null : result.text;
      acx.notify();
      try {
        await this.store.refresh();
      } catch {
        // the next poll tells
      }
      acx.notify();
    });
  }

  // Run in a tab: `sheepdog setup` starts the daemon if needed; with
  // --terminal it asks for the key there and restarts the running daemon.
  runSetup(cx, extra = [], after = () => {}) {
    later(cx, async () => {
      const program = await sheepdogProgram({ exists, exec, home: home() });
      const argv = [program, "setup", ...extra];
      run(...setupCall(argv, spaces()));
      after();
    });
  }

  // runSetup without a click: { ok } as model/voice.js's runSetup wants.
  async setupInTab(extra) {
    try {
      const program = await sheepdogProgram({ exists, exec, home: home() });
      run(...setupCall([program, "setup", ...extra], spaces()));
      return { ok: true };
    } catch {
      return { ok: false, error: "Could not open a tab for sheepdog setup. Run sheepdog setup --terminal in a terminal." };
    }
  }

  // The layout notice is said once per herdr-app window (model/panel-update.js).
  doneNotice(notice, cx, act) {
    if (act) this.runSetup(cx, notice.args);
    setShared("sheepdog.layoutSeen", notice.seen);
    cx.notify();
  }

  // Welcome's facts (model/welcome.js), asked while a card that needs them
  // shows (`want`, set by render), at most every AGENTS_MS.
  initWelcome() {
    this.missing = { down: false, missing: null, at: 0, looking: false, opening: false, pick: null, sends: false, copied: false, note: null };
    this.welcome = { agents: null, herdr: null, phones: null, note: null, want: null, at: 0, loading: false, program: "sheepdog" };
  }

  loadWelcome(cx) {
    const w = this.welcome;
    if (!w.want || w.loading || Date.now() - w.at < AGENTS_MS) return;
    w.loading = true;
    const phones = w.want === "welcome";
    cx.spawn(async (acx) => {
      const [agents, herdr, devices, program] = await Promise.allSettled([
        this.http.factoryAgents(), knownAgents(), phones ? this.http.devices() : null, sheepdogProgram({ exists, exec, home: home() }),
      ]);
      const v = this.welcome;
      Object.assign(v, { loading: false, at: Date.now(), agents: agents.value?.agents ?? v.agents, herdr: herdr.value ?? v.herdr, phones: devices.value ? phoneCount(devices.value) : v.phones, program: program.value ?? v.program });
      acx.notify();
    });
  }

  trackSetup() {
    const record = shared(SETTING_UP_KEY);
    if (!record) return;
    const next = trackSetup(record, spaces(), panes(), this.store.getState().app?.factory?.length ?? 0, Date.now());
    if (next !== record) setShared(SETTING_UP_KEY, next);
  }

  // Set up with an agent: a new space on this computer with the agent and its
  // message, in the focused repository or else a new empty folder it makes
  // (`mkdir`), never the home folder (model/welcome.js projectFolder).
  setUpWithAgent(choice, cx) {
    const focus = focused();
    const all = spaces();
    const space = all.find((s) => s.id === focus?.space);
    const branch = panes().find((p) => (focus?.terminal ? p.terminal === focus.terminal : p.pane === focus?.pane))?.branch;
    const homeDir = home();
    later(cx, async (acx) => {
      let at = { folder: projectFolder({ cwd: focus?.cwd, branch, local: Boolean(space) && space.machine == null }, homeDir), fresh: false };
      if (!at.folder) at = await freshProjectFolder(homeDir);
      if (!at) {
        // Never the home folder: its trust prompt is about everything (trial row 9).
        this.welcome.note = "Sheepdog could not make a new folder for the project. Make one, open a terminal in it, and press Set up with an agent again.";
        return acx.notify();
      }
      try {
        setShared(SETTING_UP_KEY, { cli: choice.cli, key: choice.key, name: choice.name, before: all.map((s) => s.id), projects: this.store.getState().app?.factory?.length ?? 0, at: Date.now(), folder: at?.folder ?? null, where: whereOf(at) });
        run("space.new", spaceArgs(choice, at, this.welcome.program));
        Object.assign(this.welcome, { note: null, copied: false });
        this.tab = "factory"; // where "… is setting it up" shows (board HerdrAppNewProject)
      } catch {
        setShared(SETTING_UP_KEY, null);
        this.welcome.note = `herdr-app could not open ${choice.name}. Start it in a new space yourself and send it the message below.`;
      }
      acx.notify();
    });
  }

  // Is sheepdog installed at all? Looked at (read-only) every POLL_MS while the
  // panel shows the daemon down; and the press it follows (model/missing.js).
  trackMissing(cx) {
    const m = this.missing;
    const up = this.store.getState().daemon === "up";
    for (const key of [INSTALLING_KEY, INSTALLING_AGENT_KEY]) {
      const record = shared(key);
      if (!record) continue;
      const next = up ? null : trackSetup(record, spaces(), panes(), 0, Date.now());
      if (next !== record) setShared(key, next);
    }
    if (up && m.missing !== null) {
      m.missing = null;
      this.welcome.at = 0; // the daemon lists the agents now: ask it at once
    }
    if (!m.down || m.looking || Date.now() - m.at < POLL_MS) return;
    m.looking = true;
    cx.spawn(async (acx) => {
      const missing = await sheepdogMissing({ exists, exec, home: home(), url: this.url });
      const changed = missing !== m.missing;
      Object.assign(m, { missing, looking: false, at: Date.now() });
      if (changed) acx.notify();
    });
  }

  // Set up with an agent before Sheepdog is there: a new space on this computer
  // with the picked agent and README's prompt, in a new empty folder.
  installWithAgent(choice, cx) {
    const m = this.missing;
    if (m.opening) return; // a double press
    m.opening = true;
    const before = spaces().map((s) => s.id);
    later(cx, async (acx) => {
      const at = await freshProjectFolder(home());
      try {
        if (!at) throw new Error("no folder");
        setShared(INSTALLING_KEY, { cli: choice.cli, key: choice.key, name: choice.name, before, projects: 0, at: Date.now(), folder: at.folder });
        run("space.new", spaceArgs(choice, at, null, SETUP_PROMPT, "Sheepdog setup"));
        Object.assign(m, { note: null, copied: false });
      } catch {
        setShared(INSTALLING_KEY, null);
        m.note = at ? `herdr-app could not open ${choice.name}. Start it in a new space yourself and send it what "What it sends" shows.` : "Could not make a new folder in your home folder for the agent to start in.";
      }
      m.opening = false;
      acx.notify();
    });
  }

  // An installer in a space of its own, so always on this computer (a tab opens
  // where the focused space lives). The panel shows Sheepdog's being followed;
  // for an agent's (its row goes once it is there) a second press shows its space.
  runInstaller(installer, name, cx) {
    const m = this.missing;
    const key = installer === SHEEPDOG_INSTALLER ? INSTALLING_KEY : INSTALLING_AGENT_KEY;
    const record = shared(key);
    if (record && !record.ended) { // a second press
      if (key === INSTALLING_AGENT_KEY && record.space) run("space.select", { id: record.space });
      return;
    }
    const before = spaces().map((s) => s.id);
    try {
      run("space.new", { name: `Install ${name}`, argv: installArgv(installer), machine: "" });
      setShared(key, { installer: true, name: "the installer", before, projects: 0, at: Date.now() });
      m.note = null;
    } catch {
      m.note = "herdr-app could not open a space for the installer.";
    }
    cx.notify();
  }

  // What ui/missing.js draws while the daemon is down, or null: Sheepdog is
  // here and nothing is setting it up (then "isn't running" says what to do).
  missingProps(down) {
    const m = this.missing;
    m.down = down;
    if (!down) return null;
    const record = shared(INSTALLING_KEY) ?? null;
    if (!m.missing && !(record && !record.ended)) return m.missing === null ? { looking: true } : null;
    this.welcome.want = "missing"; // loadWelcome asks herdr-app for its agents
    const { choice, install, next } = agentsBeforeInstall(this.welcome.herdr, m.pick);
    const set = (patch) => (_e, cx) => (Object.assign(m, patch), cx.notify());
    return {
      missing: m.missing,
      record,
      choice,
      install,
      next,
      note: m.note,
      sends: m.sends,
      copied: m.copied,
      onSetUp: (_e, cx) => this.installWithAgent(choice, cx),
      onChange: set({ pick: next }),
      onSends: set({ sends: !m.sends }),
      onCopy: (e, cx) => {
        if (typeof cx.write_to_clipboard !== "function") return;
        cx.write_to_clipboard(SETUP_PROMPT);
        set({ copied: true })(e, cx);
      },
      onDismiss: (_e, cx) => (setShared(INSTALLING_KEY, null), cx.notify()),
      onShow: () => run("space.select", { id: record.space }),
      onInstall: (_e, cx) => this.runInstaller(SHEEPDOG_INSTALLER, "Sheepdog", cx),
      onInstallAgent: (a, cx) => (a.installer ? this.runInstaller(a.installer, a.name, cx) : exec(...openCommand(this.platform(), a.install)).catch(() => {})),
    };
  }

  welcomeProps(app, questionCards) {
    const w = this.welcome;
    if (!w) return null;
    const record = shared(SETTING_UP_KEY);
    const shown = questionCards.length === 0 && !shared(SKIPPED_KEY) && showWelcome(app, w.phones) && !(record?.space && !record.ended);
    w.want = shown ? "welcome" : null;
    if (!shown) return null;
    return {
      ...this.setupProps(),
      onSkip: (_e, cx) => (setShared(SKIPPED_KEY, true), cx.notify()),
    };
  }

  // A new project with an agent: Welcome's first card, and the Factory tab's.
  setupProps() {
    const w = this.welcome;
    const { choice, install } = setupChoice(w.agents, w.herdr);
    const record = shared(SETTING_UP_KEY);
    return {
      choice,
      install,
      note: w.note,
      message: setupMessage(w.program, record?.where, record?.folder),
      copied: w.copied,
      here: this.platform() === "macos" ? "this Mac" : "this computer",
      settingUp: record?.space || record?.ended ? record : null,
      refused: refusalFor(record, this.store.getState().refused),
      onCopy: (_e, cx) => {
        if (typeof cx.write_to_clipboard !== "function") return;
        cx.write_to_clipboard(setupMessage(w.program, record?.where, record?.folder));
        w.copied = true;
        cx.notify();
      },
      onDismiss: (_e, cx) => (setShared(SETTING_UP_KEY, null), cx.notify()),
      onNeeds: () => exec(...openCommand(this.platform(), NEEDS_URL)).catch(() => {}),
      appMissing: this.platform() === "macos" && this.voice.getState().installed === false,
      onSetUp: (_e, cx) => this.setUpWithAgent(choice, cx),
      onShow: () => run("space.select", { id: record.space }),
      onInstall: (url) => exec(...openCommand(this.platform(), url)).catch(() => {}),
      onKey: (_e, cx) => this.runSetup(cx, ["--terminal"]),
      onPair: () => this.openRole("pair"),
      onGetApp: () => run("terminal.open", { argv: INSTALL_COMMAND.split(" "), place: "tab" }),
    };
  }

  // The open project: the one pressed, or the only one.
  openProject() {
    const items = projects(this.store.getState().app);
    const item = items.find((i) => i.id === this.fac.id) ?? (items.length === 1 && this.fac.id !== "" ? items[0] : null);
    return { items, item };
  }

  // The board's tasks, asked while it is shown (model/factory.js boardDue). A
  // failed ask keeps the last board and says so above it.
  loadBoard(cx) {
    const { item } = this.tab === "factory" ? this.openProject() : {};
    const d = this.fac.data;
    const app = this.store.getState().app;
    if (!item || this.fac.loading || appWindow()?.visible === false || !boardDue(d, item.id, app, Date.now())) return;
    this.fac.loading = true;
    if (d?.id !== item.id) this.fac.data = { id: item.id, phase: "loading", at: Date.now() };
    cx.spawn(async (acx) => {
      try {
        const g = await this.http.graph(item.id);
        this.fac.data = { id: item.id, phase: "ok", board: board(g.tasks, item.head), at: Date.now(), app };
      } catch (e) {
        const error = e.status === 404 ? "This project is gone." : e.message;
        const last = this.fac.data?.id === item.id ? this.fac.data.board : null;
        this.fac.data = { id: item.id, phase: last ? "ok" : "error", board: last, error, at: Date.now(), app };
      }
      this.fac.loading = false;
      acx.notify();
    });
  }

  // The graph window: its own copy of the mod, so it asks for the project's tasks
  // and questions itself, every 3 s while herdr-app is shown. A project that is
  // gone closes it; a failed ask keeps the last graph and says so.
  initGraph(p, cx) {
    this.gw = { id: p.project, name: p.name || p.project, filter: readFilter(shared(FILTER_KEY)), held: null, fit: false, view: null, scroll: scrollHandle(), d: null, error: null };
    this.loadGraph(cx);
    cx.timer.every(3000, (cx) => this.loadGraph(cx));
  }

  loadGraph(cx) {
    const gw = this.gw;
    if (gw.loading || appWindow()?.visible === false) return;
    gw.loading = true;
    cx.spawn(async (acx) => {
      try {
        const [g, app] = await Promise.all([this.http.graph(gw.id), this.http.state()]);
        const head = (app.factory ?? []).find((h) => h.id === gw.id);
        if (!head) return this.closeOverlaySelf();
        const rows = new Map(this.boardRows(board(g.tasks, head)).map((r) => [r.ref, r]));
        const asks = (app.questions ?? []).filter((q) => q?.factory?.project === gw.id && q.factory.task).map((q) => q.factory.task);
        const first = !gw.d;
        Object.assign(gw, { d: { tasks: g.tasks ?? [], asks, rows }, error: null, name: head.name || gw.name });
        if (first) this.openingView();
      } catch (e) {
        if (e.status === 404) return this.closeOverlaySelf();
        gw.error = e.message || "Sheepdog did not answer.";
      } finally {
        gw.loading = false;
      }
      acx.notify();
    });
  }

  // The opening view shows the first box that needs you, else the first working one.
  openingView() {
    const sc = scene(this.gw.d, this.gw.filter, null, this.gw.view, this.gw.fit);
    const id = openingBox(sc.graph, sc.lay.frames);
    if (id) this.gw.scroll.scroll_to_item(sc.index(id));
  }

  graphProps() {
    const gw = this.gw;
    const set = (patch, cx) => (Object.assign(gw, patch), cx.notify());
    const p = {
      ...gw,
      onFilter: (filter, cx) => {
        setShared(FILTER_KEY, filter);
        set({ filter, held: null }, cx); // F10
        if (gw.d) this.openingView();
      },
      onFit: (_e, cx) => set({ fit: !gw.fit }, cx),
      onClose: () => this.closeOverlaySelf(),
      onRetry: (_e, cx) => this.loadGraph(cx),
      onSize: (v, cx) => (Math.round(v.width) !== Math.round(gw.view?.width ?? 0) || Math.round(v.height) !== Math.round(gw.view?.height ?? 0)) && set({ view: v }, cx),
      onHover: (id, cx) => gw.held !== id && set({ held: id }, cx),
      onBackground: (cx) => set({ held: null, note: null }, cx),
      onBox: (box, cx) => {
        const a = boxAction(box, gw.d.rows.get(box.id)?.terminal);
        gw.note = null;
        if (a.filter) p.onFilter(a.filter, cx);
        else if (a.open) p.onOpen(a.open, cx);
        else set({ held: a.hold }, cx);
      },
      // Open task shows its worker's terminal, as a task on the board does, and closes the window over it.
      onOpen: (terminal, cx) => {
        try {
          const c = focusCommand({ pane_id: terminal });
          if (!c) throw new Error("no terminal");
          run(c.name, c.args);
          this.closeOverlaySelf();
        } catch {
          set({ note: "herdr-app could not show that terminal. Open it from the board." }, cx);
        }
      },
    };
    return p;
  }

  // Project settings: its own window, read every 3 s while herdr-app is shown
  // (model/projset.js readProject). A project that is gone closes it; a failed
  // read keeps the last rows and says so.
  initProjset(p, cx) {
    this.ps = { id: p.project, name: p.name || p.project, folder: p.folder || "", d: null, error: "", drafts: {}, errors: {}, notes: {}, busy: "", editor: null, more: false, engine: false, where: answerWhere(p.answerMode), mode: p.answerMode };
    this.loadProjset(cx);
    // Who could answer a card: once, from the paired devices and the voice's key.
    cx.spawn(async (acx) => {
      const [devices, setup] = await Promise.allSettled([this.http.devices(), this.http.setupState()]);
      this.ps.where = answerWhere(p.answerMode, { devices: devices.value, setup: setup.value });
      acx.notify();
    });
    cx.timer.every(3000, (cx) => this.loadProjset(cx));
  }

  loadProjset(cx) {
    const ps = this.ps;
    if (ps.loading || appWindow()?.visible === false) return;
    cx.spawn(async (acx) => (await this.readProjset()) && acx.notify());
  }

  // One read of the rows and cards; false when the window closed instead.
  async readProjset() {
    const ps = this.ps;
    ps.loading = true;
    try {
      const d = await readProject(this.http, ps.id, ps.d);
      for (const name of Object.keys(d.notes)) delete ps.drafts[name];
      Object.assign(ps, { d, error: "", notes: { ...ps.notes, ...d.notes } });
    } catch (e) {
      if (e.status === 404) return this.closeOverlaySelf(), false;
      ps.error = e.message || "Sheepdog did not answer.";
    } finally {
      ps.loading = false;
    }
    return true;
  }

  // The one text field (a typed value, or the chosen model's name), made in a press.
  newProjsetInput(value, placeholder) {
    this.psInput?.release();
    this.psInput = value === null ? null : InputState.new({ value, placeholder });
    this.psInput?.focus();
  }

  // A change is proposed, never saved here: the engine opens its card.
  proposeSetting(r, value, cx) {
    const ps = this.ps;
    if (ps.busy) return;
    Object.assign(ps, { busy: r.name, errors: { ...ps.errors, [r.name]: "" }, notes: { ...ps.notes, [r.name]: "" } });
    cx.notify();
    later(cx, async (acx) => {
      // Its card shows at once, not at the next 3-second read.
      if ((await proposeRow(this.http, ps, r, value)) && !ps.loading) await this.readProjset();
      ps.busy = "";
      acx.notify();
    });
  }

  projsetActions() {
    const ps = this.ps;
    const row = (name) => ps.d?.rows.find((r) => r.name === name);
    const chosen = () => ps.editor?.list?.[ps.editor.sel];
    // The typed model name goes into its line before any other press.
    const keepTyped = () => chosen() && this.psInput && (chosen().model = this.psInput.value().trim());
    const done = (cx) => cx.notify();
    return {
      close: () => this.closeOverlaySelf(),
      retry: (_e, cx) => this.loadProjset(cx),
      fold: (k, cx) => done(cx, (ps[k] = !ps[k])),
      draft: (name, value, cx) => done(cx, Object.assign(ps, { drafts: { ...ps.drafts, [name]: value }, errors: { ...ps.errors, [name]: "" }, notes: { ...ps.notes, [name]: "" } })),
      open: (r, cx) => {
        const models = kindOf(r) === "models";
        ps.editor = models ? { name: r.name, list: parseCandidates(r.value), sel: 0 } : { name: r.name };
        this.newProjsetInput(models ? ps.editor.list[0]?.model ?? "" : r.value, models ? "Model name" : "not set");
        done(cx, (ps.errors = { ...ps.errors, [r.name]: "" }));
      },
      edit: (op, cx) => {
        keepTyped();
        ps.editor = editModels(ps.editor, op, row(ps.editor.name));
        this.newProjsetInput(chosen() ? chosen().model : null, "Model name");
        done(cx);
      },
      cancel: (cx) => done(cx, (ps.errors = { ...ps.errors, [ps.editor?.name]: "" }), (ps.editor = null), this.newProjsetInput(null)),
      change: (r, cx) => {
        keepTyped();
        const kind = kindOf(r);
        const value = kind === "models" ? ps.editor.list : ps.editor?.name === r.name ? this.psInput.value().trim() : ps.drafts[r.name];
        const why = checkValue(r, value);
        if (why) return done(cx, (ps.errors = { ...ps.errors, [r.name]: why }));
        this.proposeSetting(r, kind === "models" ? formatCandidates(value) : value, cx);
      },
      propose: (r, value, cx) => this.proposeSetting(r, value, cx),
      // Answer…: Sheepdog.app opens on the card (its pending id); nothing is sent from here.
      answer: (ask, cx) =>
        later(cx, async (acx) => {
          const res = await exec("open", [answerLink("fask-" + ask.id)]).catch(() => null);
          ps.errors = { ...ps.errors, [ask.set.name]: res?.code === 0 ? "" : APP_DID_NOT_OPEN };
          acx.notify();
        }),
      doctor: (_e, cx) => this.runInTab(cx, ["factory", "doctor", ps.folder, "--no-canary"]),
    };
  }

  // A sheepdog command in a new terminal tab (Keys and checks, the factory checks).
  runInTab(cx, args) {
    later(cx, async () => {
      const program = await sheepdogProgram({ exists, exec, home: home() });
      run(...setupCall([program, ...args], spaces()));
    });
  }

  // `sheepdog factory …` for Stop, Resume and New goal: the engine's own
  // commands, as typed in a terminal here. A start runs the start checks
  // first, so exec gets up to 3 minutes (herdr.d.ts: exec's `timeout`, which
  // rejects when it runs out). Busy and the result are per project.
  runFactory(item, args, busy, cx) {
    const id = item.id;
    if (this.fac.busy[id]) return;
    const verb = { stop: "Stop", resume: "Resume", goal: "New goal" }[busy];
    if (!args) {
      this.fac.note = { id, text: busy === "resume" ? "No goal on record. Use New goal." : "This project has no folder on record. Use sheepdog factory in a terminal." };
      cx.notify();
      return;
    }
    this.fac.busy = { ...this.fac.busy, [id]: busy };
    Object.assign(this.fac, { note: null, panel: null });
    cx.notify();
    later(cx, async (acx) => {
      let text = null;
      try {
        const program = await sheepdogProgram({ exists, exec, home: home() });
        const res = await exec(program, args, { timeout: 180000 });
        if (res.code !== 0) text = failureNote(res.stderr || res.stdout, verb);
      } catch (e) {
        text = timedOut(e) ? "sheepdog factory did not finish in 3 minutes. Run sheepdog factory status in a terminal to see where it is." : "Could not run sheepdog. Is it installed? Run setup to check.";
      }
      const { [id]: _done, ...rest } = this.fac.busy;
      this.fac.busy = rest;
      this.fac.note = text ? { id, text } : null;
      if (this.fac.data?.id === id) this.fac.data = { ...this.fac.data, at: 0 };
      if (!text && busy === "goal") this.goal.set_value("");
      await this.store.refresh().catch(() => {});
      acx.notify();
    });
  }

  // The open task's own log, asked as the board is (model/factory.js boardDue).
  loadTaskLog(cx) {
    const { item } = this.tab === "factory" ? this.openProject() : {};
    const ref = this.fac.task;
    const key = `${item?.id}/${ref}`;
    const app = this.store.getState().app;
    if (!item || !ref || this.fac.logLoading || appWindow()?.visible === false || !boardDue(this.fac.log, key, app, Date.now())) return;
    this.fac.logLoading = true;
    cx.spawn(async (acx) => {
      const last = this.fac.log?.id === key ? this.fac.log.view : null;
      const view = await this.http.log(item.id, { task: ref }).then((b) => logView(b, { forTask: true }), (e) => logView(null, { error: e.message, last }));
      Object.assign(this.fac, { log: { id: key, view, at: Date.now(), app }, logLoading: false });
      if (!sameValue(view, last)) acx.notify();
    });
  }

  // History: its own window, read every 3 s while herdr-app is shown. A project that is gone closes it.
  initHistory(p, cx) {
    this.hw = { id: p.project, name: p.name || p.project, observations: false, view: null };
    this.loadHistory(cx);
    cx.timer.every(3000, (cx) => this.loadHistory(cx));
  }

  // `now` (Show routine checks) reads at once, even with a read in flight; only the newest read is shown.
  loadHistory(cx, now = false) {
    const hw = this.hw;
    if ((hw.loading && !now) || appWindow()?.visible === false) return;
    const seq = (hw.seq = (hw.seq ?? 0) + 1);
    const observations = hw.observations;
    hw.loading = true;
    cx.spawn(async (acx) => {
      const view = await this.http.log(hw.id, { observations }).then((b) => logView(b, { observations }), (e) => (e.status === 404 ? null : logView(null, { error: e.message, last: hw.view })));
      if (seq !== hw.seq) return;
      hw.loading = false;
      if (!view) return this.closeOverlaySelf();
      if (sameValue(view, hw.view)) return;
      hw.view = view;
      acx.notify();
    });
  }

  // The Dock badge (open questions) and one toast per new factory question,
  // however many copies of the panel run (model/task.js toastPlan).
  alerts() {
    const app = this.store.getState().app;
    if (!app) return;
    this.applyBadge(badgeStep({ count: badgeText(app), shown: this.shownBadge, copies: shared(COPIES_KEY), self: this.copyId, now: Date.now() }));
    // Read, plan and write with no await between (why copies cannot race: model/task.js toastPlan).
    const { toasts, seen, save } = toastPlan(app, shared(TOAST_KEY));
    if (save) setShared(TOAST_KEY, seen);
    // The factory mod's copy sits in a tab that may be hidden, where a mod command does not reach it: its toast shows that tab.
    const action = MOD === FACTORY_MOD ? factoryJump(panes(), MOD) : { name: `${MOD}.focus` };
    for (const n of toasts) notify({ title: n.title, body: n.body, level: "warning", action });
  }

  // Applies a badgeStep: setBadge is herdr-app 0.1.16 or later.
  applyBadge({ set, copies }) {
    if (copies) setShared(COPIES_KEY, copies);
    if (set === null || typeof herdr.setBadge !== "function") return;
    herdr.setBadge((this.shownBadge = set));
  }

  boardRows(b = this.fac.data?.board) {
    return b ? [...b.groups.flatMap((g) => g.rows), ...b.notStarted, ...b.done] : [];
  }

  factoryProps() {
    const { items, item } = this.openProject();
    if (!item && this.welcome && !this.welcome.want) this.welcome.want = "factory"; // the New project card
    const set = (patch) => (_e, cx) => {
      Object.assign(this.fac, patch);
      cx.notify();
    };
    // The open task's page, from the board's own row (a task gone from the board shows the board).
    const row = item && this.fac.task ? this.boardRows().find((r) => r.ref === this.fac.task) : null;
    const page = row ? taskPage(row.task, item.head.state, Date.now()) : null;
    const focus = (pane_id, cx) => {
      const c = focusCommand({ pane_id });
      try {
        if (c) run(c.name, c.args);
      } catch {
        this.fac.note = { id: item?.id, text: "herdr-app could not show that terminal." };
        cx?.notify();
      }
    };
    return {
      items,
      item,
      setup: this.welcome ? this.setupProps() : null,
      data: this.fac.data?.id === item?.id ? this.fac.data : { phase: "loading" },
      folds: this.fac.folds[item?.id] ?? {},
      panel: this.fac.panel,
      note: this.fac.note && this.fac.note.id === item?.id ? this.fac.note.text : null,
      busy: this.fac.busy[item?.id] ?? null,
      goalState: this.goal,
      onOpen: (id, cx) => {
        Object.assign(this.fac, { id, panel: null, task: null });
        this.goal.set_value("");
        const it = items.find((i) => i.id === id);
        if (it?.pane) focus(it.pane, cx);
        cx.notify();
      },
      onBack: (e, cx) => {
        this.goal.set_value("");
        set({ id: "", panel: null, task: null })(e, cx);
      },
      onShow: (_e, cx) => focus(item.pane, cx),
      // Graph, with two tasks or more and a herdr-app that can draw lines (ui/graph.js).
      onGraph: canDraw() && !fewTasks(this.boardRows()) ? () => this.openWindow({ mod: MOD, kind: "window", key: "sheepdog-graph", width: 920, height: 620, props: this.overlayProps({ role: "graph", project: item.id, name: item.name }) }) : null,
      onHistory: () => this.openWindow({ mod: MOD, kind: "window", key: `sheepdog-history-${item.id}`, width: 620, height: 640, props: this.overlayProps({ role: "history", project: item.id, name: item.name }) }),
      onSettings: () => this.openWindow({ mod: MOD, kind: "window", key: `sheepdog-settings-${item.id}`, width: 560, height: 680, props: this.overlayProps({ role: "projset", project: item.id, name: item.name, folder: item.head.folder || "", answerMode: answersInApp(this.host()) }) }),
      task: page && { page, log: this.fac.log?.id === `${item.id}/${page.ref}` ? this.fac.log.view : null, onBack: set({ task: null }), onShow: page.terminal ? (_e, cx) => focus(page.terminal, cx) : null },
      onTask: (r, cx) => set({ task: r.ref })(null, cx),
      onRetry: set({ data: null }),
      onFold: (id, cx) => {
        const b = this.fac.data?.board;
        const mine = this.fac.folds[item.id] ?? {};
        const open = mine[id] ?? (id === "not started" && !b?.groups.length);
        this.fac.folds = { ...this.fac.folds, [item.id]: { ...mine, [id]: !open } };
        cx.notify();
      },
      onStop: set({ panel: "stop", note: null }),
      // The goal the coordinator did not get is filled in, as on the phone.
      onGoal: (e, cx) => {
        this.goal.set_value(item.head.goal_undelivered ? item.head.goal ?? "" : "");
        set({ panel: "goal", note: null })(e, cx);
      },
      onCancel: set({ panel: null }),
      onStopConfirmed: (_e, cx) => this.runFactory(item, stopArgs(item.head), "stop", cx),
      onResume: (_e, cx) => this.runFactory(item, startArgs(item.head), "resume", cx),
      onGoalSubmit: (_e, cx) => {
        const goal = this.goal.value();
        if (!goal.trim()) {
          this.fac.note = { id: item.id, text: "Write a goal first." };
          cx.notify();
        } else this.runFactory(item, startArgs(item.head, goal), "goal", cx);
      },
    };
  }

  render() {
    // "Needs you" is the phone's amber, not the theme's red `blocked`.
    const base = theme();
    const t = { ...base, blocked: amber(base.chrome) };
    if (this.overlayRole === "menu") {
      return menuOverlay(t, {
        onSettings: (_e, cx) => this.chooseMenu("settings", cx),
        onPair: (_e, cx) => this.chooseMenu("pair", cx),
        onReset: (_e, cx) => this.chooseMenu("reset", cx),
      });
    }
    if (this.overlayRole === "graph") {
      return graphWindow(t, this.graphProps()).track_focus(this.overlayFocus).on_key_down((event, cx) => {
        if (event.key === "escape") this.closeOverlaySelf();
      });
    }
    if (this.overlayRole === "history") {
      const onRoutine = (_e, cx) => {
        Object.assign(this.hw, { observations: !this.hw.observations, view: null });
        this.loadHistory(cx, true);
        cx.notify();
      };
      return historyWindow(t, { ...this.hw, onRoutine, onClose: () => this.closeOverlaySelf() }).track_focus(this.overlayFocus).on_key_down((event) => {
        if (event.key === "escape") this.closeOverlaySelf();
      });
    }
    if (this.overlayRole === "projset") {
      return projsetWindow(t, this.ps, this.projsetActions(), this.psInput).track_focus(this.overlayFocus).on_key_down((event, cx) => {
        if (event.key === "escape") this.closeOverlaySelf();
      });
    }
    if (this.overlayRole === "settings") {
      const view = settingsOverlay(t, {
        form: this.settingsForm,
        onClose: () => this.closeOverlaySelf(),
        onReload: (_e, cx) => overlay.loadSettings(this, cx),
        actions: {
          voice: (id, cx) => overlay.chooseVoiceProvider(this, id, cx),
          voiceModel: (id, model, cx) => overlay.chooseVoiceModel(this, id, model, cx),
          brainRow: (id, cx) => overlay.toggleBrainRow(this, id, cx),
          brainModel: (provider, model, cx) => overlay.chooseBrainModel(this, provider, model, cx),
          chattiness: (level, cx) => overlay.chooseChattiness(this, level, cx),
          keepAwake: (on, cx) => overlay.setKeepAwake(this, on, cx),
          toggleSection: (id, cx) => this.toggleSettingsSection(id, cx),
          languageAdd: (code, cx) => overlay.addLanguage(this, code, cx),
          languageRemove: (code, cx) => overlay.removeLanguage(this, code, cx),
          languageMove: (code, delta, cx) => overlay.moveLanguage(this, code, delta, cx),
          askRemove: (id, cx) => overlay.askRemoveDevice(this, id, cx),
          cancelRemove: (cx) => overlay.cancelRemoveDevice(this, cx),
          remove: (id, cx) => overlay.removeDevice(this, id, cx),
          rename: (id, name, cx) => this.startRename(id, name, cx),
          renameSave: (id, cx) => overlay.saveRename(this, id, this.renameInput?.value(), cx),
          renameCancel: (cx) => overlay.cancelRename(this, cx),
          askPhone: (cx) => overlay.askPhoneAccess(this, cx),
          phone: (on, cx) => overlay.setPhoneAccess(this, on, cx),
          pair: () => this.openRole("pair"),
          update: (cx) => overlay.installUpdate(this, cx),
          // The banner's way: sheepdog setup --terminal in a tab, not the browser (trial row 18).
          // Closed after the tab opens: closing first ends this window's task.
          addKey: (cx) => this.runSetup(cx, ["--terminal"], () => this.closeOverlaySelf()),
          doctor: (cx) => this.runInTab(cx, ["doctor"]),
        },
        renameInput: this.renameInput,
      });
      return view.track_focus(this.overlayFocus).on_key_down((event, cx) => {
        if (event.key === "escape") {
          this.closeOverlaySelf();
          cx.stop_propagation();
        }
      });
    }
    if (this.overlayRole === "pair") {
      const view = pairOverlay(t, {
        form: this.pairForm,
        onClose: () => this.closeOverlaySelf(),
        onRefresh: (_e, cx) => overlay.loadPair(this, cx, true),
        onPhoneAccess: (_e, cx) => overlay.turnOnPhone(this, cx),
      });
      return view.track_focus(this.overlayFocus).on_key_down((event, cx) => {
        if (event.key === "escape") {
          this.closeOverlaySelf();
          cx.stop_propagation();
        }
      });
    }
    if (this.overlayRole === "agent") {
      const view = agentOverlay(t, {
        name: this.agentName,
        form: this.agentForm,
        onClose: () => this.closeOverlaySelf(),
      });
      return view.track_focus(this.overlayFocus).on_key_down((event, cx) => {
        if (event.key === "escape") {
          this.closeOverlaySelf();
          cx.stop_propagation();
        }
      });
    }
    if (this.overlayRole === "reset") {
      const view = resetOverlay(t, {
        ...this.resetForm,
        onClose: () => this.closeOverlaySelf(),
        onReset: (_e, cx) => overlay.resetConversation(this, cx),
      });
      return view.track_focus(this.overlayFocus).on_key_down((event, cx) => {
        if (event.key === "escape") {
          this.closeOverlaySelf();
          cx.stop_propagation();
        }
      });
    }
    const snapshot = this.store.getState();
    const status = deriveStatus(snapshot, this.host());
    const onSize = (size, cx) => {
      const changed = !this.sized || Math.round(size.width) !== Math.round(this.size.width) || Math.round(size.height) !== Math.round(this.size.height);
      this.sized = true;
      this.size = size;
      this.syncOutbox();
      if (changed) cx.notify();
    };
    if (layoutMode({ width: this.size.width, overlay: this.overlay }) === "panel") {
      const factoryOnly = this.overlayRole === "factory";
      const derived = this.derived();
      const voice = this.voice.getState();
      const controls = voiceControls({ phase: status.phase, voice: snapshot.app?.voice, view: status.voice, installed: voice.installed, noVoice: voice.notice?.code === "no-voice", platform: this.platform() });
      const outbox = this.outbox.getState();
      const questionCards = this.answers.cards(snapshot.app);
      const appMode = answersInApp(this.host());
      const questionHeights = questionCards.map((card) => estimateHeight(card.pending, { width: this.size.width, appMode, coordinator: coordinatorPane(card.pending, snapshot.app) }));
      // The software factory mod leaves the voice panel's update notice to the panel.
      const panelNotice = !factoryOnly && showsNotice(status.phase) ? panelUpdateNotice(snapshot.app?.panel) ?? layoutNotice(snapshot.app?.panel, shared("sheepdog.layoutSeen")) : null;
      const bannerHeights = [];
      if (this.offerDock) bannerHeights.push(150);
      if (panelNotice) bannerHeights.push(120);
      if (status.phase === "setup") bannerHeights.push(130 + 22 * Math.ceil(String(status.detail ?? "").length / 48)); // the daemon's words wrap
      if (status.paused && status.phase !== "down") bannerHeights.push(40);
      const voiceHeight = status.phase === "ok" && !factoryOnly
        ? controls.gone
          ? (controls.addVoice ? 45 : 0) + (questionCards.length ? 43 : 0) // the line, and what the cards' estimate leaves out: as much as the buttons' 88 does
          : (controls.action ? 130 : controls.useHere || controls.hint || controls.install || voice.notice ? 88 : 58)
        : 0;
      const interactiveOutbox = outbox.entries.filter((e) => e.phase === "failed" || e.phase === "queued").length;
      const quiet = nobodyAnswers(snapshot.app);
      const composerHeight = (derived.live ? 116 : 80) + Math.min(interactiveOutbox, 2) * 58;
      const held = this.sheet?.type === "questions" || this.answers.busy() || questionCards.some((c) => c.phase === "answered" || c.phase === "gone");
      const { layout, presentation } = resolvePanelLayout(
        {
          height: this.size.height,
          header: !factoryOnly && (status.phase === "ok" || status.phase === "setup") ? 98 : 54, // with the 44 px Conversation | Factory row
          banners: bannerHeights,
          voice: voiceHeight,
          composer: this.tab === "factory" || quiet ? 0 : composerHeight, // the Factory tab has no composer
          questionHeights,
          held,
        },
        this.presentation,
      );
      const questions = this.questions(questionCards, presentation);
      const closeSheet = (_e, cx) => {
        this.sheet = null;
        this.panelFocus?.focus();
        cx.notify();
      };
      return panelView(t, {
        status,
        entries: status.phase === "down" ? [] : derived.entries,
        paging: { synced: snapshot.history.synced, canLoadOlder: canLoadOlder(snapshot.history), atMemoryLimit: atMemoryLimit(snapshot.history), loadingOlder: snapshot.loadingOlder },
        technical: this.technical,
        retryMs: POLL_MS,
        compose: quiet ? null : {
          state: this.composer,
          live: derived.live,
          entries: outbox.entries,
          notice: outbox.notice,
          busy: outbox.busy,
          compact: layout.compactBanners || layout.detailsScroll,
          maxHeight: composerHeight,
          onSend: (text, cx) => this.send(text, cx, false),
          onRetry: (key, cx) => this.retryOutbox(key, cx),
          onEdit: (key, cx) => this.editOutbox(key, cx),
          onRemove: (key, cx) => this.removeOutbox(key, cx),
          onAddKey: (_e, cx) => this.runSetup(cx, ["--terminal"]),
        },
        questions,
        voice: { controls, state: voice, on: this.voiceHandlers(controls) },
        layout,
        panelNotice,
        dock: this.offerDock ? { note: this.dockNote, onCopyLayout: (_e, cx) => this.copyLayout(cx) } : null,
        sheet:
          this.sheet?.type === "card"
            ? { ...this.sheet, note: this.focusNote, onFocus: (_e, cx) => this.focusAgent(this.sheet.card, cx), onClose: closeSheet }
            : this.sheet?.type === "shortcuts"
              ? { ...this.sheet, platform: this.platform(), typing: !quiet, onClose: closeSheet }
              : this.sheet && { ...this.sheet, onClose: closeSheet },
        onSetup: (_e, cx) => this.runSetup(cx),
        onNotice: (act) => (_e, cx) => (panelNotice?.seen ? this.doneNotice(panelNotice, cx, act) : this.runSetup(cx)),
        onAddKey: (_e, cx) => this.runSetup(cx, ["--terminal"]),
        welcome: factoryOnly ? null : this.welcomeProps(snapshot.app, questionCards),
        missing: this.missingProps(status.phase === "down"),
        onStart: (_e, cx) => this.startDaemon(cx),
        downNote: this.downNote ?? null,
        onToggleTechnical: (_e, cx) => {
          this.technical = !this.technical;
          cx.notify();
        },
        onShortcuts: (_e, cx) => this.toggleShortcuts(cx),
        onMenu: () => this.openHeaderMenu(),
        onClose: this.overlay ? () => closeOverlay(this.overlay) : null,
        onEndShown: () => {
          this.wantOlder = true;
        },
        onOpenRow: (key, cx) => this.openRow(key, cx),
        tab: this.tab,
        onTab: (tab, cx) => this.onTab(tab, cx),
        factoryOnly,
        factoryJumps: Boolean(this.factoryMod),
        factory: this.tab === "factory" ? factoryView(t, this.factoryProps()) : null,
      })
        .on_size_change(onSize)
        .when(Boolean(this.panelFocus), (el) => el.track_focus(this.panelFocus).on_key_down((event, cx) => this.onKey(event, cx)));
    }
    if (this.welcome) this.welcome.want = null; // the rail shows no card
    if (this.missing) this.missing.down = status.phase === "down";
    return railView(t, status, { onOpen: () => this.openPanel(), missing: this.missing?.missing === true }).on_size_change(onSize);
  }
}
