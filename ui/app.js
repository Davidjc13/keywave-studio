const MODES = [
  { id: "music",     icon: "🎵", name: "Music Wave",      desc: "Area Bars, Spectrum Line, or Oscilloscope with custom colors" },
  { id: "pulse",     icon: "💓", name: "Beat Pulse",      desc: "Radial bass shockwave pulsing outward from center keys" },
  { id: "ambilight", icon: "🖥️", name: "Screen Ambilight", desc: "Projects live screen colors onto your keyboard layout" },
  { id: "aurora",    icon: "🌌", name: "Aurora Plasma",    desc: "Fluid multi-wave Northern Borealis color fields" },
  { id: "ember",     icon: "🔥", name: "Campfire Embers",  desc: "Crackling rising heat & golden sparks from bottom row" },
  { id: "matrix",    icon: "💻", name: "Cyber Rain",       desc: "Cascading digital droplets with glowing trails" },
  { id: "telemetry", icon: "📊", name: "Telemetry HUD",    desc: "Live CPU bar • RAM bar • GPU/Thermal °C heat glow" },
  { id: "gradient",  icon: "🌈", name: "Wave Gradient",    desc: "Smooth 3-stop flowing diagonal color sweep" },
  { id: "static",    icon: "☀️", name: "Solid Glow",       desc: "Clean uniform illumination in your Peak/Top color" },
  { id: "custom",    icon: "🖌️", name: "Per-Key Paint",    desc: "Custom hand-painted keys, keypress capture & game presets" }
];

const BUILTIN_GAME_PRESETS = [
  { id: "tpl:fps",   tpl: "fps",   label: "🎯 FPS WASD" },
  { id: "tpl:bg3",   tpl: "bg3",   label: "🐉 RPG Hotbar" },
  { id: "tpl:coder", tpl: "coder", label: "💻 Coder/Vim" }
];

const CODE_TO_ORGB = {
  Escape: ["Key: Escape", "ESC"],
  F1: ["Key: F1", "F1"], F2: ["Key: F2", "F2"], F3: ["Key: F3", "F3"], F4: ["Key: F4", "F4"],
  F5: ["Key: F5", "F5"], F6: ["Key: F6", "F6"], F7: ["Key: F7", "F7"], F8: ["Key: F8", "F8"],
  F9: ["Key: F9", "F9"], F10: ["Key: F10", "F10"], F11: ["Key: F11", "F11"], F12: ["Key: F12", "F12"],
  PrintScreen: ["Key: Print Screen", "PRT"],
  ScrollLock: ["Key: Scroll Lock", "SCR"],
  Pause: ["Key: Pause/Break", "PAU"],
  Backquote: ["Key: `", "Key: ~", "`", "º"],
  Digit0: ["Key: 0"], Digit1: ["Key: 1"], Digit2: ["Key: 2"], Digit3: ["Key: 3"], Digit4: ["Key: 4"],
  Digit5: ["Key: 5"], Digit6: ["Key: 6"], Digit7: ["Key: 7"], Digit8: ["Key: 8"], Digit9: ["Key: 9"],
  Minus: ["Key: -", "-"], Equal: ["Key: =", "="],
  Backspace: ["Key: Backspace", "BKSP"],
  Tab: ["Key: Tab", "TAB"],
  BracketLeft: ["Key: [", "["], BracketRight: ["Key: ]", "]"],
  Backslash: ["Key: \\ (ANSI)", "Key: \\ (ISO)", "Key: #", "\\"],
  IntlBackslash: ["Key: \\ (ISO)", "Key: <", "\\", "<"],
  CapsLock: ["Key: Caps Lock", "CAPS"],
  Semicolon: ["Key: ;", "Key: Ñ", ";", "Ñ"],
  Quote: ["Key: '", "'"],
  Enter: ["Key: Enter", "Key: ISO Enter", "Key: ANSI Enter", "ENTER"],
  ShiftLeft: ["Key: Left Shift"],
  ShiftRight: ["Key: Right Shift"],
  Comma: ["Key: ,", ","], Period: ["Key: .", "."], Slash: ["Key: /", "/"],
  ControlLeft: ["Key: Left Control"],
  ControlRight: ["Key: Right Control"],
  MetaLeft: ["Key: Left Windows"],
  MetaRight: ["Key: Right Windows"],
  AltLeft: ["Key: Left Alt", "ALT"],
  AltRight: ["Key: Right Alt", "ALTGR"],
  Space: ["Key: Space", "SPACE"],
  ContextMenu: ["Key: Menu", "MENU"],
  Insert: ["Key: Insert", "INS"], Delete: ["Key: Delete", "DEL"],
  Home: ["Key: Home", "HOM"], End: ["Key: End", "END"],
  PageUp: ["Key: Page Up", "PGU"], PageDown: ["Key: Page Down", "PGD"],
  ArrowUp: ["Key: Up Arrow", "↑"], ArrowDown: ["Key: Down Arrow", "↓"],
  ArrowLeft: ["Key: Left Arrow", "←"], ArrowRight: ["Key: Right Arrow", "→"],
  NumLock: ["Key: Num Lock", "NUM"],
  NumpadDivide: ["Key: Number Pad /"],
  NumpadMultiply: ["Key: Number Pad *"],
  NumpadSubtract: ["Key: Number Pad -"],
  NumpadAdd: ["Key: Number Pad +"],
  NumpadEnter: ["Key: Number Pad Enter", "ENT"],
  NumpadDecimal: ["Key: Number Pad ."],
  Numpad0: ["Key: Number Pad 0"], Numpad1: ["Key: Number Pad 1"], Numpad2: ["Key: Number Pad 2"],
  Numpad3: ["Key: Number Pad 3"], Numpad4: ["Key: Number Pad 4"], Numpad5: ["Key: Number Pad 5"],
  Numpad6: ["Key: Number Pad 6"], Numpad7: ["Key: Number Pad 7"], Numpad8: ["Key: Number Pad 8"],
  Numpad9: ["Key: Number Pad 9"]
};

let state = null;
let keyEls = {};
let isPainting = false;
let dragErase = false;
let recordKeys = false;
let eraseMode = false;
let slideTimer = null;
let currentKbRev = -1;
let refreshingState = false;

window.addEventListener("mouseup", () => { isPainting = false; dragErase = false; });

function escapeHtml(s) {
  return String(s || "").replace(/[&<>"']/g, ch => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;", "'": "&#39;"
  }[ch]));
}

function updatePaintToolbarUI() {
  document.getElementById("btnRecordKeys").classList.toggle("recording", recordKeys);
  document.getElementById("btnEraser").classList.toggle("active", eraseMode);
  const hint = document.getElementById("kbHint");
  if (recordKeys) {
    hint.textContent = `🔴 Recording physical keys — press any key on your keyboard to ${eraseMode ? "erase" : "paint"} it (click Record Keys to stop)`;
    hint.style.color = "var(--gold)";
  } else {
    hint.textContent = "⚡ Live Matrix Mirror — Left-click/drag to paint keys, right-click (or Eraser) to erase";
    hint.style.color = "";
  }
}

function toggleRecordKeys() {
  recordKeys = !recordKeys;
  updatePaintToolbarUI();
}

function setEraser(on) {
  eraseMode = !!on;
  updatePaintToolbarUI();
}

function toggleEraser() {
  setEraser(!eraseMode);
}

function resolveKeyLEDs(ev) {
  if (!state || !state.keyboard) return [];
  const kb = state.keyboard;
  const ledNames = kb.led_names || [];
  const cells = kb.cells || [];
  const candidates = [];

  if (ev.code && ev.code.startsWith("Key") && ev.code.length === 4) {
    const ch = ev.code.slice(3).toUpperCase();
    candidates.push("Key: " + ch, ch);
  } else if (CODE_TO_ORGB[ev.code]) {
    candidates.push(...CODE_TO_ORGB[ev.code]);
  }

  if (ev.key && ev.key.length === 1) {
    const up = ev.key.toUpperCase();
    candidates.push("Key: " + up, up);
  }

  // 1. Exact match against OpenRGB LED names (disambiguates Left/Right Shift/Ctrl/Alt & Numpad vs top digits)
  for (const cand of candidates) {
    const low = cand.toLowerCase();
    const hits = [];
    for (let i = 0; i < ledNames.length; i++) {
      if ((ledNames[i] || "").toLowerCase() === low) hits.push(i);
    }
    if (hits.length) return hits;
  }

  // 2. Fallback to normalized cell label
  const fallbackLabels = [...candidates];
  if (ev.code === "ShiftLeft" || ev.code === "ShiftRight") fallbackLabels.push("SHIFT");
  if (ev.code === "ControlLeft" || ev.code === "ControlRight") fallbackLabels.push("CTRL");
  if (ev.code === "MetaLeft" || ev.code === "MetaRight") fallbackLabels.push("SUPER");

  for (const cand of fallbackLabels) {
    const up = cand.replace(/^Key:\s*/i, "").toUpperCase();
    const hits = cells.filter(c => (c.label || "").toUpperCase() === up).map(c => c.led);
    if (hits.length) return [hits[0]];
  }
  return [];
}

function flashKeycaps(leds) {
  for (const id of leds) {
    const els = keyEls[id] || [];
    for (const el of els) {
      el.classList.add("key-hit");
      setTimeout(() => el.classList.remove("key-hit"), 200);
    }
  }
}

window.addEventListener("keydown", ev => {
  if (!recordKeys) return;
  const tag = (document.activeElement && document.activeElement.tagName) || "";
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  ev.preventDefault();
  ev.stopPropagation();
  if (ev.repeat) return;

  const leds = resolveKeyLEDs(ev);
  if (leds.length) {
    flashKeycaps(leds);
    paintKeys(leds, eraseMode);
  }
});

function selectMode(modeId) {
  const curWs = (state && state.config && state.config.wave_style) || "area";
  if (modeId === "music" && curWs === "pulse") {
    patchCfg({ mode: "music", wave_style: "area" });
  } else if (modeId === "pulse") {
    patchCfg({ mode: "pulse", wave_style: "pulse" });
  } else {
    patchCfg({ mode: modeId });
  }
}

function patchWaveColor(extra) {
  const curMode = (state && state.config && (state.config.mode === "pulse" || (state.config.mode === "music" && state.config.wave_style === "pulse")))
    ? "pulse"
    : "music";
  patchCfg(Object.assign({ mode: curMode }, extra));
}

function renderModes(cfgOrMode) {
  const activeMode = typeof cfgOrMode === "string"
    ? cfgOrMode
    : ((cfgOrMode.mode === "music" && cfgOrMode.wave_style === "pulse") ? "pulse" : cfgOrMode.mode);
  const box = document.getElementById("modesGrid");
  box.innerHTML = MODES.map(m => `
    <button class="mode-card ${m.id === activeMode ? "active" : ""}" onclick="selectMode('${m.id}')">
      <div class="mode-name"><span>${m.icon}</span><span>${m.name}</span></div>
      <div class="mode-desc">${m.desc}</div>
    </button>
  `).join("");
}

function renderPalettes(palettes, activeId) {
  const box = document.getElementById("palettesGrid");
  box.innerHTML = palettes.map(p => `
    <button class="pal-btn ${p.id === activeId ? "active" : ""}" onclick="patchCfg({palette:'${p.id}'})">
      <div class="pal-swatches">
        <span style="background:${p.primary}"></span>
        <span style="background:${p.secondary}"></span>
        <span style="background:${p.accent}"></span>
      </div>
      <div class="pal-label">${p.name}</div>
    </button>
  `).join("");
}

function buildKeyboard(kb) {
  const grid = document.getElementById("kbGrid");
  grid.innerHTML = "";
  keyEls = {};
  const sel = document.getElementById("kbSelect");
  if (!kb || !kb.connected || !kb.cells || !kb.cells.length) {
    sel.style.display = "none";
    document.getElementById("kbName").textContent = "Waiting for OpenRGB keyboard...";
    document.getElementById("layoutBadge").textContent = "No Device";
    return;
  }

  const cols = Math.max(1, kb.cols || 21);
  const rows = Math.max(1, kb.rows || 6);
  const rowPx = rows === 1 ? 56 : (rows <= 4 ? 42 : 36);

  grid.style.gridTemplateColumns = `repeat(${cols}, minmax(0, 1fr))`;
  grid.style.gridTemplateRows = `repeat(${rows}, ${rowPx}px)`;

  document.getElementById("layoutBadge").textContent = `${kb.layout_tag} • ${kb.num_leds} LED${kb.num_leds === 1 ? "" : "s"}`;

  const kbs = kb.keyboards || [];
  if (kbs.length > 1) {
    sel.style.display = "inline-block";
    sel.innerHTML = kbs.map(d =>
      `<option value="${d.name.replace(/"/g, "&quot;")}" ${d.name === kb.name ? "selected" : ""}>${d.name} (${d.layout_tag})</option>`
    ).join("");
    document.getElementById("kbName").textContent = "";
  } else {
    sel.style.display = "none";
    const syncExtra = (kb.sync_devices && kb.sync_devices.length) ? ` • Sync: ${kb.sync_devices.join(", ")}` : "";
    document.getElementById("kbName").textContent = `${kb.name}${syncExtra}`;
  }

  if (kb.sync_devices && kb.sync_devices.length) {
    document.getElementById("syncBox").title = "Syncs: " + kb.sync_devices.join(", ");
    document.getElementById("syncLabel").textContent = `Peripheral Sync (${kb.sync_devices.length})`;
  } else {
    document.getElementById("syncBox").title = "Sync motherboard, mousepad & LED strips";
    document.getElementById("syncLabel").textContent = "Peripheral RGB Sync";
  }

  kb.cells.forEach(cell => {
    const el = document.createElement("div");
    el.className = "keycap";
    el.textContent = cell.label || "";
    const rStart = (cell.row || 0) + 1;
    const cStart = (cell.col || 0) + 1;
    const rSpan = Math.max(1, cell.row_span || 1);
    const cSpan = Math.max(1, cell.col_span || 1);

    el.style.gridRow = `${rStart} / span ${rSpan}`;
    el.style.gridColumn = `${cStart} / span ${cSpan}`;

    el.addEventListener("mousedown", e => {
      e.preventDefault();
      isPainting = true;
      dragErase = (e.button === 2) || eraseMode;
      paintKey(cell.led, dragErase);
    });
    el.addEventListener("mouseenter", () => {
      if (isPainting) paintKey(cell.led, dragErase);
    });
    el.addEventListener("contextmenu", e => {
      e.preventDefault();
      paintKey(cell.led, true);
    });

    grid.appendChild(el);
    if (!keyEls[cell.led]) keyEls[cell.led] = [];
    keyEls[cell.led].push(el);
  });
}

function updateLEDColors(leds) {
  if (!leds) return;
  for (let i = 0; i < leds.length; i++) {
    const els = keyEls[i];
    if (!els) continue;
    const c = leds[i];
    const css = `rgb(${c.r},${c.g},${c.b})`;
    const shadow = `0 0 11px rgba(${c.r},${c.g},${c.b},0.52), inset 0 0 10px rgba(${c.r},${c.g},${c.b},0.34)`;
    const bg = `linear-gradient(180deg, rgba(${c.r},${c.g},${c.b},0.28), rgba(16,14,28,0.92))`;
    for (const el of els) {
      el.style.borderColor = css;
      el.style.boxShadow = shadow;
      el.style.background = bg;
    }
  }
}

const MOUSE_ZONE_TARGETS = [
  { ids: ["mled-0"], fill: false },
  { ids: ["mled-1"], fill: false },
  { ids: ["mled-2"], fill: false },
  { ids: ["mled-3"], fill: true  },
  { ids: ["mled-4"], fill: false },
  { ids: ["mled-5"], fill: false },
  { ids: ["mled-6a", "mled-6b"], fill: false },
  { ids: ["mled-7"], fill: true  }
];

function updateMouseColors(mleds) {
  const svg = document.getElementById("mouseSvg");
  if (!svg) return;
  const enabled = !!(state && state.config && state.config.mouse_enabled);
  if (!mleds || !mleds.length || !enabled) {
    for (const z of MOUSE_ZONE_TARGETS) {
      for (const id of z.ids) {
        const el = document.getElementById(id);
        if (!el) continue;
        el.style.stroke = z.fill ? "#2c2747" : "#26223d";
        if (z.fill) el.style.fill = "#1d1a30";
      }
    }
    svg.style.filter = "none";
    return;
  }

  let sr = 0, sg = 0, sb = 0;
  for (let i = 0; i < MOUSE_ZONE_TARGETS.length; i++) {
    const c = mleds[Math.min(i, mleds.length - 1)] || { r: 0, g: 0, b: 0 };
    sr += c.r; sg += c.g; sb += c.b;
    const mag = Math.max(c.r, c.g, c.b);
    const strokeCol = mag > 6 ? `rgb(${c.r},${c.g},${c.b})` : "#26223d";
    const fillCol = mag > 6 ? `rgba(${c.r},${c.g},${c.b},0.72)` : "#1d1a30";
    const z = MOUSE_ZONE_TARGETS[i];
    for (const id of z.ids) {
      const el = document.getElementById(id);
      if (!el) continue;
      el.style.stroke = strokeCol;
      if (z.fill) el.style.fill = fillCol;
    }
  }
  const n = MOUSE_ZONE_TARGETS.length;
  const ar = Math.round(sr / n), ag = Math.round(sg / n), ab = Math.round(sb / n);
  if (Math.max(ar, ag, ab) > 10) {
    svg.style.filter = `drop-shadow(0 0 10px rgba(${ar},${ag},${ab},0.55))`;
  } else {
    svg.style.filter = "none";
  }
}

function buildMouseUI(mouse) {
  const badge = document.getElementById("mouseBadge");
  const sel = document.getElementById("mouseSelect");
  const hwRow = document.getElementById("mouseHwGradRow");
  const permBox = document.getElementById("mousePermBanner");
  const permCmd = document.getElementById("mousePermCmd");

  if (!mouse || !mouse.detected) {
    badge.className = "mouse-badge dim";
    badge.textContent = "Preview Ready";
    badge.title = "Connect an OpenRGB mouse or Holtek/Redragon 04d9:fc61 RGB mouse";
    sel.style.display = "none";
    hwRow.style.display = "flex";
    permBox.style.display = "none";
    return;
  }

  const mice = mouse.mice || [];
  if (mice.length > 1) {
    sel.style.display = "inline-block";
    sel.innerHTML = mice.map(n =>
      `<option value="${escapeHtml(n)}" ${n === mouse.name ? "selected" : ""}>${escapeHtml(n)}</option>`
    ).join("");
  } else {
    sel.style.display = "none";
  }

  hwRow.style.display = mouse.supports_hw_grad ? "flex" : "none";

  if (mouse.permission_hint) {
    badge.className = "mouse-badge warn";
    badge.textContent = `${mouse.name || "04d9:fc61"} • udev Needed`;
    permCmd.textContent = mouse.permission_hint;
    permBox.style.display = "flex";
  } else if (mouse.connected) {
    badge.className = "mouse-badge";
    const tag = mouse.backend === "openrgb"
      ? `${mouse.num_leds} LED${mouse.num_leds === 1 ? "" : "s"}`
      : "Gradient HID";
    badge.textContent = `${mouse.name} • ${tag}`;
    permBox.style.display = "none";
  } else {
    badge.className = "mouse-badge dim";
    badge.textContent = mouse.name || "Disconnected";
    permBox.style.display = "none";
  }
}

function copyMousePermCmd(btn) {
  const txt = document.getElementById("mousePermCmd").textContent || "";
  if (!txt) return;
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(txt);
  }
  const prev = btn.textContent;
  btn.textContent = "Copied!";
  setTimeout(() => { btn.textContent = prev; }, 1400);
}

function renderGamePresets(cfg) {
  const box = document.getElementById("gamePresetsList");
  const active = cfg.active_game_preset || "";
  const builtins = BUILTIN_GAME_PRESETS.map(b => `
    <button class="mini-btn ${active === b.id ? "active" : ""}" data-tpl="${b.tpl}">${b.label}</button>
  `).join("");

  const customs = (cfg.game_presets || []);
  const customHtml = customs.length ? `<span class="game-divider"></span>` + customs.map(gp => `
    <button class="mini-btn game-chip ${active === gp.id ? "active" : ""}" data-gpid="${escapeHtml(gp.id)}" data-gpname="${escapeHtml(gp.name)}">
      <span>🎮 ${escapeHtml(gp.name)}</span>
      <span class="del" data-delid="${escapeHtml(gp.id)}" title="Delete game preset">×</span>
    </button>
  `).join("") : "";

  box.innerHTML = `<span class="game-bar-lbl">🎮 Games:</span>` + builtins + customHtml;

  box.querySelectorAll("[data-tpl]").forEach(btn => {
    btn.addEventListener("click", () => applyTemplate(btn.dataset.tpl));
  });
  box.querySelectorAll("[data-gpid]").forEach(btn => {
    btn.addEventListener("click", () => {
      document.getElementById("gamePresetName").value = btn.dataset.gpname || "";
      gamePresetOp("load", btn.dataset.gpname, btn.dataset.gpid);
    });
  });
  box.querySelectorAll("[data-delid]").forEach(del => {
    del.addEventListener("click", e => {
      e.stopPropagation();
      gamePresetOp("delete", "", del.dataset.delid);
    });
  });
}

function buildAudioUI(audioInfo, cfg) {
  const sel = document.getElementById("audioSelect");
  const topSel = document.getElementById("topAudioSelect");
  const activeTag = document.getElementById("audioActiveName");
  const modeBadge = document.getElementById("audioModeBadge");
  const btnAuto = document.getElementById("btnAudioAuto");
  const audioPill = document.getElementById("audioPill");
  if (!sel || !activeTag) return;

  const pref = (cfg && cfg.audio_source) ? String(cfg.audio_source) : "";
  const prefName = (cfg && cfg.audio_source_name)
    || (audioInfo && audioInfo.preferred_name)
    || pref;
  const devs = (audioInfo && audioInfo.devices) || [];
  const activeName = (audioInfo && audioInfo.active) || "Default Output";
  const isManual = pref !== "";
  const manualLocked = !!(audioInfo && audioInfo.manual_locked);

  activeTag.textContent = activeName;
  activeTag.title = `Currently capturing live audio from: ${activeName}`;
  if (audioPill) {
    audioPill.title = `${isManual ? "Manual channel" : "Auto-following"}: ${activeName}`;
  }
  if (modeBadge) {
    modeBadge.className = isManual ? "audio-mode-badge manual" : "audio-mode-badge";
    modeBadge.textContent = isManual ? (manualLocked ? "🔒 Manual" : "⏳ Offline→Auto") : "✨ Auto";
  }
  if (btnAuto) {
    btnAuto.style.display = isManual ? "inline-block" : "none";
  }

  let matchedPref = !isManual;
  const autoWaveLabel = "✨ Auto (Follow Active Audio)";
  const autoTopLabel = `✨ Auto: ${activeName}`;
  const waveOpts = [`<option value="" data-name="" ${!isManual ? "selected" : ""}>${escapeHtml(autoWaveLabel)}</option>`];
  const topOpts = [`<option value="" data-name="" ${!isManual ? "selected" : ""}>${escapeHtml(autoTopLabel)}</option>`];

  for (const d of devs) {
    const id = d.id || d.name || "";
    const nm = d.name || id;
    const isSel = isManual && (
      pref === id ||
      pref.toLowerCase() === nm.toLowerCase() ||
      (prefName && prefName.toLowerCase() === nm.toLowerCase())
    );
    if (isSel) matchedPref = true;
    const star = d.is_default ? " ★" : "";
    const optHtml = `<option value="${escapeHtml(id)}" data-name="${escapeHtml(nm)}" ${isSel ? "selected" : ""}>${escapeHtml(nm + star)}</option>`;
    waveOpts.push(optHtml);
    topOpts.push(optHtml);
  }

  if (!matchedPref && isManual) {
    const offlineLbl = `🔌 ${prefName} (offline)`;
    const offHtml = `<option value="${escapeHtml(pref)}" data-name="${escapeHtml(prefName)}" selected>${escapeHtml(offlineLbl)}</option>`;
    waveOpts.push(offHtml);
    topOpts.push(offHtml);
  }

  sel.innerHTML = waveOpts.join("");
  if (topSel) {
    topSel.innerHTML = topOpts.join("");
  }
}

async function switchAudioSourceFromSelect(selEl) {
  if (!selEl) return;
  const opt = selEl.options[selEl.selectedIndex];
  const src = selEl.value || "";
  const name = (opt && opt.dataset && opt.dataset.name) ? opt.dataset.name : "";
  await switchAudioSource(src, name);
}

async function switchAudioSource(src, friendlyName) {
  await patchCfg({
    audio_source: src || "",
    audio_source_name: src ? (friendlyName || "") : ""
  });
  setTimeout(refreshState, 120);
}

async function refreshAudioDevices() {
  const btn = document.getElementById("btnAudioRefresh");
  if (btn) btn.disabled = true;
  try {
    const res = await fetch("/api/audio-refresh", { method: "POST" });
    if (res.ok && state) {
      state.audio = await res.json();
      buildAudioUI(state.audio, state.config);
    } else {
      await refreshState();
    }
  } finally {
    if (btn) btn.disabled = false;
  }
}

function syncControls(cfg) {
  renderModes(cfg);
  if (state) buildAudioUI(state.audio, cfg);
  if (state && state.palettes) renderPalettes(state.palettes, cfg.palette);
  document.getElementById("colPrimary").value = cfg.primary;
  document.getElementById("colSecondary").value = cfg.secondary;
  document.getElementById("colAccent").value = cfg.accent;
  document.getElementById("colResting").value = cfg.resting_hex || "#F5A93B";

  const ws = cfg.mode === "pulse" ? "pulse" : (cfg.wave_style || "area");
  const wcm = cfg.wave_color_mode || "palette";
  document.getElementById("btnWaveArea").classList.toggle("active", ws === "area");
  document.getElementById("btnWaveLine").classList.toggle("active", ws === "line");
  document.getElementById("btnWaveOsc").classList.toggle("active", ws === "osc");
  document.getElementById("btnWavePulse").classList.toggle("active", ws === "pulse");
  document.getElementById("btnWaveColCustom").classList.toggle("active", wcm === "custom");
  document.getElementById("btnWaveColPalette").classList.toggle("active", wcm === "palette");
  document.getElementById("colWaveLine").value = cfg.wave_line_hex || "#38BDF8";
  document.getElementById("colWaveBg").value = cfg.wave_bg_hex || "#000000";
  const wsNames = { area: "Area Bars", line: "Spectrum Line", osc: "Oscilloscope", pulse: "Beat Pulse" };
  document.getElementById("waveModeHint").textContent =
    `${wsNames[ws] || "Area Bars"} • ${wcm === "custom" ? "Custom Line/BG" : "Palette"}`;

  document.getElementById("chkCustomBg").checked = !!cfg.custom_use_bg;
  document.getElementById("colCustomBg").value = cfg.custom_bg_hex || "#000000";
  renderGamePresets(cfg);

  document.getElementById("rngBright").value = cfg.brightness;
  document.getElementById("valBright").textContent = Math.round(cfg.brightness) + "%";
  document.getElementById("rngSpeed").value = cfg.speed;
  document.getElementById("valSpeed").textContent = Math.round(cfg.speed) + "%";
  document.getElementById("rngSens").value = cfg.sensitivity;
  document.getElementById("valSens").textContent = Math.round(cfg.sensitivity) + "%";
  document.getElementById("rngBg").value = cfg.bg_dim;
  document.getElementById("valBg").textContent = Math.round(cfg.bg_dim) + "%";

  document.getElementById("chkIdle").checked = !!cfg.idle_standby;
  document.getElementById("chkAura").checked = !!cfg.aura_sync;

  const mStyle = cfg.mouse_style || "spectrum";
  const mColMode = cfg.mouse_color_mode === "custom" ? "custom" : "sync";
  document.getElementById("chkMouseWave").checked = !!cfg.mouse_enabled;
  document.getElementById("chkMouseHwGrad").checked = cfg.mouse_hw_gradient !== false;
  document.getElementById("btnMouseSpectrum").classList.toggle("active", !!cfg.mouse_enabled && mStyle === "spectrum");
  document.getElementById("btnMouseVu").classList.toggle("active", !!cfg.mouse_enabled && mStyle === "vu");
  document.getElementById("btnMousePulse").classList.toggle("active", !!cfg.mouse_enabled && mStyle === "pulse");
  document.getElementById("btnMouseFollow").classList.toggle("active", !!cfg.mouse_enabled && mStyle === "follow");

  document.getElementById("btnMouseColSync").classList.toggle("active", mColMode === "sync");
  document.getElementById("btnMouseColCustom").classList.toggle("active", mColMode === "custom");
  document.getElementById("mousePickersRow").style.display = mColMode === "custom" ? "grid" : "none";
  document.getElementById("btnCopyKbCols").style.display = mColMode === "custom" ? "inline-block" : "none";

  const mPri = cfg.mouse_primary || "#00E5FF";
  const mSec = cfg.mouse_secondary || "#EC4899";
  const mAcc = cfg.mouse_accent || "#F5A93B";
  document.getElementById("colMousePri").value = mPri;
  document.getElementById("colMouseSec").value = mSec;
  document.getElementById("colMouseAcc").value = mAcc;
  document.getElementById("colMouseBg").value = cfg.mouse_bg_hex || "#000000";

  const sw1 = mColMode === "custom" ? mPri : (wcm === "custom" ? (cfg.wave_line_hex || cfg.primary) : cfg.primary);
  const sw2 = mColMode === "custom" ? mSec : (wcm === "custom" ? (cfg.wave_line_hex || cfg.secondary) : cfg.secondary);
  const sw3 = mColMode === "custom" ? mAcc : (wcm === "custom" ? (cfg.wave_line_hex || cfg.accent) : cfg.accent);
  document.getElementById("mouseGradSwatch").style.background = `linear-gradient(90deg, ${sw1}, ${sw2}, ${sw3})`;

  if (!cfg.mouse_enabled) {
    updateMouseColors(null);
  }

  const chips = document.getElementById("presetChips");
  chips.innerHTML = (cfg.presets || []).map(p => `
    <span class="chip" data-pname="${escapeHtml(p.name)}">
      <span>${escapeHtml(p.name)}</span>
      <span class="del" data-pdel="${escapeHtml(p.name)}">×</span>
    </span>
  `).join("");
  chips.querySelectorAll("[data-pname]").forEach(el => {
    el.addEventListener("click", () => presetOp("load", el.dataset.pname));
  });
  chips.querySelectorAll("[data-pdel]").forEach(el => {
    el.addEventListener("click", e => {
      e.stopPropagation();
      presetOp("delete", el.dataset.pdel);
    });
  });
}

async function switchDevice(name) {
  await patchCfg({ device_name: name });
  await refreshState();
}

async function switchMouseDevice(name) {
  await patchCfg({ mouse_device: name });
  await refreshState();
}

async function copyKbToMouseColors() {
  if (!state || !state.config) return;
  const c = state.config;
  await patchCfg({
    mouse_color_mode: "custom",
    mouse_primary: c.primary || "#7C3AED",
    mouse_secondary: c.secondary || "#F43F5E",
    mouse_accent: c.accent || "#F5A93B"
  });
}

async function refreshState() {
  if (refreshingState) return;
  refreshingState = true;
  try {
    const res = await fetch("/api/state");
    if (!res.ok) return;
    state = await res.json();
    if (typeof state.kb_rev === "number") {
      currentKbRev = state.kb_rev;
    }
    buildKeyboard(state.keyboard);
    buildMouseUI(state.mouse);
    buildAudioUI(state.audio, state.config);
    syncControls(state.config);
    updateLEDColors(state.leds);
    updateMouseColors(state.mouse_leds);
  } finally {
    refreshingState = false;
  }
}

async function rescanKeyboards() {
  const btn = document.getElementById("btnRescan");
  const dot = document.getElementById("connDot");
  btn.disabled = true;
  btn.textContent = "⏳ Scanning...";
  dot.className = "dot scanning";
  document.getElementById("statusTxt").textContent = "Scanning USB...";
  try {
    await fetch("/api/rescan", { method: "POST" });
    await refreshState();
  } finally {
    btn.disabled = false;
    btn.textContent = "🔄 Rescan";
  }
}

async function patchCfg(patch) {
  const res = await fetch("/api/config", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(patch)
  });
  if (res.ok) {
    const cfg = await res.json();
    state.config = cfg;
    syncControls(cfg);
  }
}

function slideCfg(key, val, labelId, suffix) {
  document.getElementById(labelId).textContent = Math.round(val) + suffix;
  clearTimeout(slideTimer);
  slideTimer = setTimeout(() => {
    patchCfg({ [key]: parseFloat(val) });
  }, 25);
}

async function paintKeys(leds, erase) {
  const color = erase ? "erase" : document.getElementById("brushColor").value;
  const res = await fetch("/api/paint", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ leds, color })
  });
  if (res.ok) {
    state.config = await res.json();
    renderModes(state.config.mode);
    renderGamePresets(state.config);
  }
}

async function paintKey(ledId, erase) {
  await paintKeys([ledId], erase);
}

async function saveGamePreset() {
  const inp = document.getElementById("gamePresetName");
  const name = inp.value.trim();
  if (!name) return;
  await gamePresetOp("save", name, "");
}

async function gamePresetOp(action, name, id) {
  const res = await fetch("/api/game-preset", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ action, name, id })
  });
  if (res.ok) {
    state.config = await res.json();
    syncControls(state.config);
  }
}

async function applyTemplate(template) {
  const res = await fetch("/api/paint", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ template })
  });
  if (res.ok) {
    state.config = await res.json();
    syncControls(state.config);
  }
}

async function clearPaint() {
  const res = await fetch("/api/paint", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ clear: true })
  });
  if (res.ok) {
    state.config = await res.json();
    syncControls(state.config);
  }
}

async function savePreset() {
  const inp = document.getElementById("presetName");
  const name = inp.value.trim();
  if (!name) return;
  inp.value = "";
  await presetOp("save", name);
}

async function presetOp(action, name) {
  const res = await fetch("/api/preset", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ action, name })
  });
  if (res.ok) {
    state.config = await res.json();
    syncControls(state.config);
  }
}

async function boot() {
  await refreshState();

  const es = new EventSource("/api/stream");
  es.onmessage = ev => {
    const d = JSON.parse(ev.data);
    if (typeof d.kb_rev === "number" && d.kb_rev !== currentKbRev && !refreshingState) {
      refreshState();
    }
    updateLEDColors(d.leds);
    updateMouseColors(d.mouse_leds);
    const vu = Math.min(100, Math.pow(Math.min(1, (d.rms || 0) * 12), 0.55) * 100);
    document.getElementById("vuBar").style.width = vu.toFixed(1) + "%";
    if (d.telemetry) {
      const t = d.telemetry;
      const lbl = t.gpu_kind || "GPU";
      document.getElementById("telePill").textContent =
        `CPU ${Math.round(t.cpu_pct)}% • RAM ${Math.round(t.ram_pct)}% • ${lbl} ${Math.round(t.gpu_temp)}°C`;
    }
    const dot = document.getElementById("connDot");
    const txt = document.getElementById("statusTxt");
    if (d.rescanning) {
      dot.className = "dot scanning";
      txt.textContent = "Scanning USB...";
    } else if (d.connected === false) {
      dot.className = "dot offline";
      txt.textContent = "Reconnecting...";
    } else {
      dot.className = "dot";
      txt.textContent = d.parked ? "Idle Standby (0 USB/s)" : "30 FPS Live";
    }
  };
}

boot();
