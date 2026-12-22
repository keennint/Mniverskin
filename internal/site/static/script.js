"use strict";
/* Skin API docs + playground. Vanilla JS, no dependencies. */
(() => {
  const PLAYER = "MegalodonUwU";
  const NAME_RE = /^[\p{L}\p{N}\-_.!$%^&*()\[\]:;]{1,36}$/u;
  function braceBlocks(s) {
    let rest = s;
    while (rest) {
      const m = rest.match(/^@([^{}]+)\{[^{}]*\}/);
      if (!m || !NAME_RE.test(m[1])) return false;
      rest = rest.slice(m[0].length);
    }
    return s !== "";
  }
  let player = PLAYER;
  const DEFAULT_BASE = "";

  /* ---------- Hardcoded fallback (for offline / if /types.json fails) ---------- */
  const FALLBACK_TYPES = [
    { id: "avatar", name: "Avatar", size: 64, desc: "Front of the head with the hat layer. Use ?view=back for the back of the head.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "view", kind: "sel", opts: ["front", "back"], vals: "front, back", doc: "Which side to show (avatar mirrors horizontally for back view)." },
      { name: "mirror", kind: "sel", opts: ["left", "right"], vals: "left, right", doc: "Mirror the figure (avatar mirrors horizontally)." },
    ]},
    { id: "bust", name: "Bust", size: 100, desc: "Head and shoulders, second layer included.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "view", kind: "sel", opts: ["front", "back"], vals: "front, back", doc: "Which side to show." },
      { name: "mirror", kind: "sel", opts: ["left", "right"], vals: "left, right", doc: "Mirror the figure." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer." },
    ]},
    { id: "body", name: "Body", size: 100, desc: "Full body, front or back.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "view", kind: "sel", opts: ["front", "back"], vals: "front, back", doc: "Which side to show." },
      { name: "mirror", kind: "sel", opts: ["left", "right"], vals: "left, right", doc: "Mirror the figure." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer." },
    ]},
    { id: "pfp", name: "Profile picture", size: 128, desc: "Styled profile picture.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "view", kind: "sel", opts: ["front", "back"], vals: "front, back", doc: "Which side to show." },
      { name: "mirror", kind: "sel", opts: ["left", "right"], vals: "left, right", doc: "Mirror the figure." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer." },
    ]},
    { id: "3dpfp", name: "3D profile picture", size: 256, desc: "Rendered 3D figure with adjustable camera.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "yaw", kind: "num", min: -360, max: 360, vals: "-360 to 360", doc: "Camera rotation around the figure." },
      { name: "pitch", kind: "num", min: -90, max: 90, vals: "-90 to 90", doc: "Camera tilt." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer. cape=0 also hides the cape on iso 3D renders." },
      { name: "aa", kind: "sel", opts: ["off", "1", "2", "3", "4"], vals: "off, 1 to 4", doc: "Anti-aliasing level." },
    ]},
    { id: "isohead", name: "Isometric head", size: 256, desc: "Head in isometric projection.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "yaw", kind: "num", min: -360, max: 360, vals: "-360 to 360", doc: "Camera rotation around the figure." },
      { name: "pitch", kind: "num", min: -90, max: 90, vals: "-90 to 90", doc: "Camera tilt." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer. cape=0 also hides the cape on iso 3D renders." },
      { name: "aa", kind: "sel", opts: ["off", "1", "2", "3", "4"], vals: "off, 1 to 4", doc: "Anti-aliasing level." },
    ]},
    { id: "isobust", name: "Isometric bust", size: 256, desc: "Bust in isometric projection.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "yaw", kind: "num", min: -360, max: 360, vals: "-360 to 360", doc: "Camera rotation around the figure." },
      { name: "pitch", kind: "num", min: -90, max: 90, vals: "-90 to 90", doc: "Camera tilt." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer. cape=0 also hides the cape on iso 3D renders." },
      { name: "aa", kind: "sel", opts: ["off", "1", "2", "3", "4"], vals: "off, 1 to 4", doc: "Anti-aliasing level." },
    ]},
    { id: "isobody", name: "Isometric body", size: 256, desc: "Body in isometric projection.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "yaw", kind: "num", min: -360, max: 360, vals: "-360 to 360", doc: "Camera rotation around the figure." },
      { name: "pitch", kind: "num", min: -90, max: 90, vals: "-90 to 90", doc: "Camera tilt." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer. cape=0 also hides the cape on iso 3D renders." },
      { name: "aa", kind: "sel", opts: ["off", "1", "2", "3", "4"], vals: "off, 1 to 4", doc: "Anti-aliasing level." },
    ]},
    { id: "mini", name: "Mini", size: 128, desc: "Chibi figure with toggleable layers.", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "view", kind: "sel", opts: ["front", "back"], vals: "front, back", doc: "Which side to show." },
      { name: "mirror", kind: "sel", opts: ["left", "right"], vals: "left, right", doc: "Mirror the figure." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer." },
      { name: "aa", kind: "sel", opts: ["off", "1", "2", "3", "4"], vals: "off, 1 to 4", doc: "Anti-aliasing level." },
    ]},
    { id: "drops", name: "Drops", size: 128, desc: "Figure with a drop shadow (2D only flat render).", params: [
      { name: "size", kind: "num", min: 8, max: 512, vals: "8 to 512", doc: "Output size in pixels (also accepted as a path segment)." },
      { name: "scale", kind: "range", min: 0.1, max: 4, step: 0.1, def: "1", vals: "0.1 to 4", doc: "Zoom the figure inside the image." },
      { name: "x", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure horizontally, in pixels." },
      { name: "y", kind: "num", min: -2048, max: 2048, vals: "-2048 to 2048", doc: "Move the figure vertically, in pixels." },
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "view", kind: "sel", opts: ["front", "back"], vals: "front, back", doc: "Which side to show." },
      { name: "mirror", kind: "sel", opts: ["left", "right"], vals: "left, right", doc: "Mirror the figure." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer." },
      { name: "outline", kind: "sel", opts: ["on", "off"], def: "on", vals: "on, off", doc: "Darkened outline around the head, arms and legs." },
      { name: "aa", kind: "sel", opts: ["off", "1", "2", "3", "4"], vals: "off, 1 to 4", doc: "Anti-aliasing level." },
    ]},
    { id: "skin", name: "Skin", size: 64, desc: "Raw skin texture (64x32 or 64x64).", params: [
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
    ]},
    { id: "download", name: "Download", size: 64, desc: "Raw skin texture as a file download.", params: [
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
    ]},
    { id: "3d", name: "3D Viewer", size: 512, desc: "Interactive 3D skin viewer (WebGL).", params: [
      { name: "model", kind: "sel", opts: ["slim", "classic"], vals: "slim, classic", doc: "Override the detected arm model." },
      { name: "priority", kind: "global", vals: "mojang, elyby, tlauncher, skmedix, drasl, blessing, littleskin, blessing2, blessing3", doc: "Comma-separated provider priority for skin lookup." },
      { name: "bg", kind: "sel", opts: ["transparent", "0f172a"], vals: "transparent, 0f172a", doc: "Background color (hex without #) or transparent." },
      { name: "rotate", kind: "sel", opts: ["true", "false"], def: "true", vals: "true, false", doc: "Auto-rotate the figure." },
      { name: "animation", kind: "sel", opts: ["walk", "run", "idle", "wave", "fly", "crouch"], def: "walk", vals: "walk, run, idle, wave, fly, crouch", doc: "Animation to play." },
      { name: "cape", kind: "sel", opts: ["true", "false"], def: "true", vals: "true, false", doc: "Show cape if available." },
      { name: "layers", kind: "layers", vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", doc: "Set to 0 to hide that skin layer." },
    ]},
  ];

  /* ---------- Derived constants from TYPES (filled after load) ---------- */
  let TYPES = FALLBACK_TYPES;
  let IMG = [];
  let ISO = [];
  let BODYLIKE = [];
  let AAABLE = [];
  let LAYERED = [];
  let CAPE_TYPES = [];
  let LAYERS = ["hat", "jacket", "sleeves", "pants", "lsleeve", "rsleeve", "lpants", "rpants"];
  let PARAMS = [];

  function deriveConstants() {
    // Derive type categories from metadata instead of hardcoding
    IMG = TYPES.filter(t => t.id !== "3d" && t.id !== "skin" && t.id !== "download").map(t => t.id);
    ISO = TYPES.filter(t => t.params?.some(p => p.name === "yaw") ?? false).map(t => t.id);
    BODYLIKE = TYPES.filter(t => t.params?.some(p => ["view", "mirror"].includes(p.name)) ?? false).map(t => t.id);
    AAABLE = TYPES.filter(t => t.params?.some(p => p.name === "aa") ?? false).map(t => t.id);
    LAYERED = TYPES.filter(t => t.params?.some(p => p.kind === "layers") ?? false).map(t => t.id);
    CAPE_TYPES = TYPES.filter(t => t.params?.some(p => p.name === "cape" || p.name === "layers") ?? false).map(t => t.id);

    // Merge all params from all types, deduplicate by name+types+kind
    const paramMap = new Map();
    for (const t of TYPES) {
      for (const p of t.params || []) {
        const key = p.name + "|" + (p.kind || "") + "|" + JSON.stringify(p.types || [t.id]);
        if (!paramMap.has(key)) {
          paramMap.set(key, { ...p, types: p.types || [t.id] });
        }
      }
    }
    // Add global params
    paramMap.set("priority|global|[\"all\"]", { name: "priority", kind: "global", types: ["all"], vals: "mojang, elyby, tlauncher, skmedix, drasl, blessing, littleskin, blessing2, blessing3", doc: "Source order: 1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix, 5 Drasl, 6 Blessing Skin, 7 LittleSkin, 8 and 9 extra Blessing Skin servers when configured. Unlisted sources follow as fallbacks." });
    paramMap.set("@name{...}|global|[\"all\"]", { name: "@name{...}", kind: "global", types: ["all"], vals: "e.g. @Notch{type=bust,view=front,size=120}", doc: "Per-player exception block inside the URL. For the player called name (any case) it applies the comma-separated params; for everyone else it is ignored. One URL template can then serve all players: /bust/{player}?scale=1&@Notch{type=bust,view=front,size=120}&@jeb_{type=drops,size=82}. Blocks concatenate — multiple @Name{...} blocks can be chained." });
    paramMap.set("default|global|[\"all\"]", { name: "default", kind: "global", types: ["all"], vals: "404", doc: "Return 404 for unknown players instead of the Steve skin." });
    PARAMS = Array.from(paramMap.values());
  }

  deriveConstants(); // initial with fallback

  const V3D = [
    { name: "animation", kind: "sel", opts: ["walk", "run", "idle", "wave", "fly", "crouch", "none"], def: "walk" },
    { name: "rotate", kind: "sel", opts: ["true", "false"], def: "true" },
    { name: "bg", kind: "text", ph: "transparent or RRGGBB" },
    { name: "layers", kind: "layers" },
  ];

  const ROUTES = [
    ["/{type}/{username}[/{size}][.png]", "Render an image. Size 8 to 512 or ?size=."],
    ["/{username}/{size}", "Shorthand for avatar."],
    ["/3d/{username}", "Interactive 3D viewer page."],
    ["/skin/{username}", "Raw texture. Header X-Skin-Model: slim or classic."],
    ["/download/{username}", "Raw texture as a file download."],
    ["/cape/{username}", "Raw cape texture, 404 when the player has none."],
    ["/capefront/{username}[/{size}]", "The outside of the cape as an image (size 8-512)."],
    ["/providers", "Sources with priority digit, capabilities and recent health (JSON)."],
    ["/trace/{player}", "Cache-bypass lookup trace showing what every source did and when."],
    ["/timings", "Average render-phase timings (Prometheus-style phases)."],
    ["/metrics", "Prometheus metrics."],
    ["/health", "Health check."],
  ];

  const EXAMPLES = [
    { title: "Back view", type: "body", q: { view: "back" } },
    { title: "Slim arms", type: "bust", q: { model: "slim" } },
    { title: "Zoom and shift", type: "avatar", q: { scale: "1.6", x: "-10", y: "20" } },
    { title: "Turn the camera", type: "isobody", q: { yaw: "-40", pitch: "25" } },
    { title: "Hide the hat", type: "mini", q: { hat: "0", jacket: "0" } },
    { title: "Source order", type: "avatar", q: { priority: "21" } },
  ];

  /* ---------- helpers ---------- */
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const h = (tag, attrs = {}, ...kids) => {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "class") el.className = v;
      else if (k === "text") el.textContent = v;
      else if (v !== false && v != null) el.setAttribute(k, v === true ? "" : v);
    }
    for (const k of kids) el.append(k);
    return el;
  };
  const debounce = (fn, ms) => { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; };

  /* ---------- base URL ---------- */
  const baseInput = $("#base");
  const qs = new URLSearchParams(location.search);
  baseInput.value = (qs.get("api") || localStorage.getItem("skinapi-base") || DEFAULT_BASE).replace(/\/+$/, "");
  const apiBase = () => baseInput.value.trim().replace(/\/+$/, "");
  const shownBase = () => apiBase() || location.origin;

  $("#base-reset").addEventListener("click", () => {
    baseInput.value = DEFAULT_BASE;
    localStorage.removeItem("skinapi-base");
    applyBase();
  });

  function buildUrl(type, user, query, base = apiBase()) {
    const u = new URLSearchParams();
    for (const [k, v] of Object.entries(query)) if (v != null && (v !== "" || k.includes("{"))) u.set(k, v);
    const s = u.toString();
    return `${base}/${type}/${encodeURIComponent(user)}${s ? "?" + s.replace(/%40/g, "@") : ""}`;
  }

  /* ---------- load types from /types.json ---------- */
  async function loadTypes() {
    try {
      const res = await fetch(apiBase() + "/types.json");
      if (res.ok) {
        const data = await res.json();
        if (Array.isArray(data) && data.length > 0) {
          TYPES = data;
          deriveConstants();
        } else if (Array.isArray(data)) {
          console.warn("[skinapi] /types.json returned empty array, using fallback");
        }
      }
    } catch (err) {
      console.warn("[skinapi] failed to load /types.json, using fallback:", err);
    }
  }

  /* ---------- tabs ---------- */
  const tabs = $$("[role=tab]");
  const panels = { "tab-docs": $("#panel-docs"), "tab-live": $("#panel-live"), "tab-play": $("#panel-play") };
  let playReady = false;

  function selectTab(tab, { focus = false, hash = true } = {}) {
    for (const t of tabs) {
      const on = t === tab;
      t.setAttribute("aria-selected", on);
      t.tabIndex = on ? 0 : -1;
      panels[t.id].hidden = !on;
    }
    if (focus) tab.focus({ preventScroll: true });
    if (!(tab.id === "tab-docs" && location.hash.startsWith("#d-"))) scrollTo(0, 0);
    if (hash && !(tab.id === "tab-play" && location.hash.startsWith("#playground"))) history.replaceState(null, "", { "tab-play": "#playground", "tab-live": "#live" }[tab.id] || "#docs");
    if (tab.id === "tab-play") initPlayground();
    if (tab.id === "tab-live") startLive(); else stopLive();
    document.title = ({ "tab-play": "Playground", "tab-live": "How it works" }[tab.id] || "Documentation") + " · Skin API";
  }
  tabs.forEach(t => t.addEventListener("click", () => selectTab(t)));
  $(".tabs").addEventListener("keydown", e => {
    const i = tabs.indexOf(document.activeElement);
    if (i < 0) return;
    const to = { ArrowRight: (i + 1) % tabs.length, ArrowLeft: (i + tabs.length - 1) % tabs.length, Home: 0, End: tabs.length - 1 }[e.key];
    if (to == null) return;
    e.preventDefault();
    selectTab(tabs[to], { focus: true });
  });
  function routeFromHash() {
    const hash = location.hash;
    if (hash.startsWith("#playground")) {
      if (playReady && loadFromHash()) syncAll();
      selectTab($("#tab-play"), { hash: false });
    } else if (hash.startsWith("#live")) {
      selectTab($("#tab-live"), { hash: false });
    } else {
      selectTab($("#tab-docs"), { hash: false });
      if (hash.startsWith("#3d-viewer")) history.replaceState(null, "", location.pathname + location.search);
      if (hash.length > 1) $(CSS.escape ? "#" + CSS.escape(hash.slice(1)) : hash)?.scrollIntoView();
    }
  }
  addEventListener("hashchange", routeFromHash);

  /* ---------- live: lookup trace and source health ---------- */
  const OUTCOME_TEXT = { found: "found", not_found: "not found", error: "error", skipped: "skipped", breaker_open: "paused", cancelled: "cancelled", not_asked: "not asked" };
  let healthTimer = null;

  async function loadHealth() {
    const body = $("#health-rows");
    try {
      const data = await (await fetch(apiBase() + "/providers")).json();
      body.replaceChildren(...data.providers.map(p => {
        const st = p.stats || {};
        return h("tr", {},
          h("td", { text: String(p.priority) }),
          h("td", { text: p.name }),
          h("td", { text: String(st.found || 0) }),
          h("td", { text: String(st.notFound || 0) }),
          h("td", { text: String(st.failed || 0) }),
          h("td", { text: st.avgMillis ? Math.round(st.avgMillis) + " ms" : "-" }),
          h("td", { text: st.lastErrorText || "-" }));
      }));
    } catch {
      body.replaceChildren(h("tr", {}, h("td", { colspan: "7", text: "Status is not available from this base URL." })));
    }
  }
  const PHASE_TEXT = {
    "image:cache_hit": "answered from the image cache",
    "image:lookup": "finding the skin (caches, then sources)",
    "image:queue": "waiting for a free render slot",
    "image:total": "whole request that had to draw an image",
  };
  async function loadPhases() {
    const body = $("#phase-rows");
    try {
      const data = await (await fetch(apiBase() + "/timings")).json();
      body.replaceChildren(...(data.phases || []).map(ph => {
        const label = PHASE_TEXT[ph.phase] || ph.phase;
        return h("tr", {}, h("td", { text: label }), h("td", { text: ph.avgMillis.toFixed(1) + " ms" }), h("td", { text: ph.count }));
      }));
    } catch {
      body.replaceChildren(h("tr", {}, h("td", { colspan: "3", text: "Timings not available from this base URL." })));
    }
  }
  function startLive() {
    loadHealth();
    loadPhases();
    healthTimer = setInterval(() => { loadHealth(); loadPhases(); }, 30000);
  }
  function stopLive() { if (healthTimer) { clearInterval(healthTimer); healthTimer = null; } }
  async function tracePlayer() {
    const user = $("#trace-user").value.trim() || player;
    const status = $("#trace-status");
    status.textContent = "Loading…";
    status.classList.remove("err");
    const btn = $("#trace-go");
    btn.disabled = true;
    try {
      const data = await (await fetch(apiBase() + "/trace/" + encodeURIComponent(user))).json();
      const body = $("#trace-rows");
      body.replaceChildren();
      for (const src of data.sources) {
        const row = h("tr", {}, h("td", { text: src.priority }), h("td", { text: src.name }), h("td", { text: OUTCOME_TEXT[src.outcome] || src.outcome }), h("td", { text: src.ms + " ms" }), h("td", { text: src.details || "-" }));
        if (src.outcome === "found") row.classList.add("ok");
        else if (src.outcome === "error") row.classList.add("err");
        body.append(row);
      }
      $("#trace-imgs").replaceChildren(
        ...data.renders.map(r => h("div", { class: "thumb" }, h("img", { alt: r.type, width: 200, height: 200, src: apiBase() + r.url, loading: "lazy" }), h("span", { text: r.type + " — " + r.ms + " ms" })))
      );
      status.textContent = "Done. Player: " + data.player + " — " + data.totalMs + " ms total";
      if (data.cached) status.textContent += " (cached)";
    } catch (err) {
      status.textContent = "Trace failed: " + err.message;
      status.classList.add("err");
    } finally {
      btn.disabled = false;
    }
  }
  $("#trace-go").addEventListener("click", tracePlayer);

  /* ---------- lazy previews ---------- */
  const lazy = new IntersectionObserver(entries => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      lazy.unobserve(e.target);
      loadThumb(e.target);
    }
  }, { rootMargin: "250px" });
  function loadThumb(box) {
    const img = $("img", box);
    box.classList.add("wait");
    img.onload = () => { box.classList.remove("wait", "err"); img.classList.add("ok"); };
    img.onerror = () => { box.classList.remove("wait"); box.classList.add("err"); };
    img.alt = img.dataset.alt.replace("{p}", player);
    img.src = buildUrl(img.dataset.type, player, JSON.parse(img.dataset.q), apiBase());
  }
  function thumb(type, query, alt) {
    const box = h("div", { class: "thumb" });
    box.append(h("img", { alt: alt.replace("{p}", player), width: 200, height: 200, decoding: "async", "data-type": type, "data-q": JSON.stringify(query), "data-alt": alt }));
    lazy.observe(box);
    return box;
  }
  function resetThumbs() {
    $$(".thumb").forEach(b => {
      const img = $("img", b);
      img.classList.remove("ok"); img.removeAttribute("src");
      b.classList.remove("err", "wait");
      lazy.observe(b);
    });
  }

  /* ---------- docs rendering ---------- */
  function renderDocs() {
    const grid = $("#type-grid");
    for (const t of TYPES) {
      const q = { size: 200 };
      grid.append(h("div", { class: "card" },
        thumb(t.id, q, `${t.name} preview of {p}`),
        h("div", { class: "meta" },
          h("b", { text: t.name }),
          h("p", { text: `${t.desc} Default size ${t.size}.` }),
          h("code", { text: `/${t.id}/{username}` }),
          openBtn(t.id, {}))));
    }
    const rl = $("#route-list");
    for (const [p, d] of ROUTES) rl.append(h("div", { class: "route" }, h("span", { class: "verb", text: "GET" }), h("code", { text: p }), h("span", { text: d })));

    const rows = $("#param-rows");
    const groups = [
      { key: "all", label: "All types", params: PARAMS.filter(p => p.types[0] === "all") },
      { key: "images", label: "Image types", params: PARAMS.filter(p => p.types[0] !== "all" && p.types.length === IMG.length) },
      { key: "3diso", label: "3D + ISO types", params: PARAMS.filter(p => p.types[0] !== "all" && p.types.length !== IMG.length && p.types.some(t => ISO.includes(t))) },
      { key: "drops", label: "Drops only", params: PARAMS.filter(p => p.types[0] !== "all" && p.types.length !== IMG.length && !p.types.some(t => ISO.includes(t)) && p.types.includes("drops")) },
      { key: "other", label: "Other specific", params: PARAMS.filter(p => p.types[0] !== "all" && p.types.length !== IMG.length && !p.types.some(t => ISO.includes(t)) && !p.types.includes("drops")) },
    ];
    for (const g of groups) {
      if (!g.params.length) continue;
      rows.append(h("tr", { class: "param-group" },
        h("td", { colspan: "4" },
          h("span", { class: "badge", text: g.label }),
          g.label
        )));
      for (const p of g.params) {
        const applies = p.types[0] === "all" ? "all" : p.types.length === IMG.length ? "all images" : p.types.join(", ");
        rows.append(h("tr", {}, h("td", {}, h("code", { text: p.name })), h("td", { text: p.vals }), h("td", { text: applies }), h("td", { text: p.doc })));
      }
    }

    const eg = $("#example-grid");
    for (const e of EXAMPLES) {
      const q = { size: 200, ...e.q };
      eg.append(h("div", { class: "card" },
        thumb(e.type, q, `${e.title} example for {p}`),
        h("div", { class: "meta" },
          h("b", { text: e.title }),
          h("code", { class: "ex-url", "data-type": e.type, "data-q": JSON.stringify(e.q), text: buildUrl(e.type, player, e.q, "") }),
          openBtn(e.type, e.q))));
    }

    fillSnippets();
    $$("pre[data-copy]").forEach(pre => {
      const b = h("button", { type: "button", class: "copy", text: "Copy", "aria-label": "Copy code" });
      b.addEventListener("click", () => copy(pre.querySelector("code").textContent, b));
      pre.append(b);
    });

    const docUser = $("#doc-user");
    const applyPlayer = debounce(() => {
      const v = docUser.value.trim();
      docUser.setAttribute("aria-invalid", !NAME_RE.test(v));
      if (!NAME_RE.test(v) || v === player) return;
      player = v;
      fillSnippets();
      $$(".ex-url").forEach(c => c.textContent = buildUrl(c.dataset.type, player, JSON.parse(c.dataset.q), ""));
      resetThumbs();
      const vf = $("#doc-viewer iframe");
      if (vf) {
        vf.src = `${apiBase()}/3d/${encodeURIComponent(player)}?animation=walk`;
        vf.title = `3D viewer for ${player}`;
      }
      if (playReady) { state.user = player; syncAll(); }
    }, 400);
    docUser.addEventListener("input", applyPlayer);

    $("#load-3d").addEventListener("click", () => {
      const box = $("#doc-viewer");
      box.replaceChildren(h("iframe", { title: `3D viewer for ${player}`, src: `${apiBase()}/3d/${encodeURIComponent(player)}?animation=walk` }));
    });

    const links = new Map($$(".toc a").map(a => [a.getAttribute("href").slice(1), a]));
    const spy = new IntersectionObserver(es => {
      for (const e of es) if (e.isIntersecting) {
        links.forEach(a => a.removeAttribute("aria-current"));
        links.get(e.target.id)?.setAttribute("aria-current", "true");
      }
    }, { rootMargin: "-20% 0px -70% 0px" });
    links.forEach((_, id) => { const s = document.getElementById(id); if (s) spy.observe(s); });
  }
  function fillSnippets() {
    $$("[data-base]").forEach(s => s.textContent = shownBase());
    $$("[data-player]").forEach(s => s.textContent = player);
  }
  function openBtn(type, q) {
    const b = h("button", { type: "button", class: "btn small", text: "Open in playground" });
    b.addEventListener("click", () => {
      state.type = type; state.p = { ...q }; state.priority = q.priority || ""; delete state.p.priority;
      selectTab($("#tab-play"), { focus: true });
      if (playReady) { syncAll(); }
    });
    return b;
  }
  async function copy(text, flashEl) {
    try { await navigator.clipboard.writeText(text.trim()); } catch {
      const ta = h("textarea"); ta.style.cssText = "position:fixed;opacity:0"; ta.value = text.trim();
      document.body.append(ta); ta.select(); document.execCommand("copy"); ta.remove();
    }
    const btn = flashEl.tagName === "BUTTON" ? flashEl : null;
    if (btn) { const o = btn.textContent; btn.textContent = "Copied"; btn.setAttribute("aria-live", "polite"); btn.classList.add("copied"); setTimeout(() => { btn.textContent = o; btn.classList.remove("copied"); }, 1500); }
  }

  /* ---------- playground ---------- */
  const state = { type: "bust", user: PLAYER, priority: "", default404: false, p: {}, exceptions: "" };
  const typeSel = $("#f-type"), userIn = $("#f-user"), prioIn = $("#f-priority"), exceptionsIn = $("#f-exceptions"), dyn = $("#dyn");
  const form = $("#form");
  const out = $("#out"), out3d = $("#out3d"), status = $("#status");
  let ctl = null, objUrl = null, seq = 0;

  function paramsFor(type) {
    if (type === "3d") return V3D;
    return PARAMS.filter(p => p.kind !== "global" && p.types.includes(type));
  }
  function queryFor() {
    const q = {};
    for (const p of paramsFor(state.type)) {
      if (p.kind === "layers") { for (const l of LAYERS) if (state.p[l] === "0") q[l] = "0"; if (CAPE_TYPES.includes(state.type) && state.p.cape === "0") q.cape = "0"; continue; }
      const v = state.p[p.name];
      if (v === "" || v == null) continue;
      if (p.kind === "range" && Number(v) === p.def) continue;
      if (p.def != null && p.kind === "sel" && v === p.def) continue;
      q[p.name] = v;
    }
    if (state.priority) q.priority = state.priority;
    if (state.default404) q.default = "404";
    if (state.exceptions) {
      for (const line of state.exceptions.split("\n")) {
        const trimmed = line.trim();
        if (!trimmed) continue;
        if (braceBlocks(trimmed)) {
          q[trimmed] = "";
        }
      }
    }
    return q;
  }
  function field(p) {
    const id = "p-" + p.name;
    const val = state.p[p.name] ?? "";
    const wrap = h("div", { class: "field" });
    const set = v => { state.p[p.name] = v; update(); };
    if (p.kind === "layers") {
      const fs = h("fieldset", {}, h("legend", { text: "Hide layers" }));
      const g = h("div", { class: "layers" });
      for (const l of LAYERS) {
        const cb = h("input", { type: "checkbox", id: id + "-" + l, checked: val !== "0" });
        cb.addEventListener("change", () => set(cb.checked ? "" : "0"));
        g.append(h("label", { for: id + "-" + l, text: l }));
      }
      fs.append(g);
      wrap.append(h("label", { text: "Hide layers" }), fs);
      return wrap;
    }
    if (p.kind === "sel") {
      const sel = h("select", { id, value: val || p.def || "" });
      for (const o of p.opts) sel.append(h("option", { value: o, text: o }));
      sel.addEventListener("change", () => set(sel.value));
      wrap.append(h("label", { for: id, text: p.name }), sel);
      return wrap;
    }
    if (p.kind === "num") {
      const inp = h("input", { id, type: "number", min: p.min, max: p.max, step: 1, placeholder: p.name === "size" ? `default ${TYPES.find(t => t.id === state.type)?.size ?? ""}` : "0", value: val });
      inp.addEventListener("input", () => set(inp.value || ""));
      wrap.append(h("label", { for: id, text: p.name }), inp);
      return wrap;
    }
    if (p.kind === "range") {
      const inp = h("input", { id, type: "range", min: p.min, max: p.max, step: p.step, value: val || p.def || 1 });
      const out = h("output", { for: id, text: inp.value });
      inp.addEventListener("input", () => { out.value = inp.value; set(inp.value); });
      wrap.append(h("label", { for: id, text: p.name }), inp, out);
      return wrap;
    }
    if (p.kind === "text") {
      const inp = h("input", { id, type: "text", placeholder: p.ph || "", value: val });
      inp.addEventListener("input", () => set(inp.value));
      wrap.append(h("label", { for: id, text: p.name }), inp);
      return wrap;
    }
    return wrap;
  }
  function buildDyn() {
    dyn.replaceChildren(...paramsFor(state.type).map(field));
  }
  function syncAll() {
    typeSel.value = state.type;
    userIn.value = state.user;
    prioIn.value = state.priority;
    buildDyn();
    render();
  }
  function update() {
    render();
  }
  async function render() {
    const t = state.type;
    if (t === "3d") {
      out.hidden = true; out3d.hidden = false;
      const q = queryFor();
      if (objUrl) { URL.revokeObjectURL(objUrl); objUrl = null; }
      const src = buildUrl("3d", state.user, q, apiBase());
      out3d.src = src;
      out3d.title = `3D viewer for ${state.user}`;
      status.textContent = "";
      return;
    }
    out3d.hidden = true; out.hidden = false;
    const q = queryFor();
    const src = buildUrl(t, state.user, q, apiBase());
    status.textContent = "Loading…";
    status.classList.remove("err");
    seq++;
    const thisSeq = seq;
    try {
      const res = await fetch(src);
      if (!res.ok) {
        if (thisSeq !== seq) return;
        status.textContent = "Error: " + res.status + " " + res.statusText;
        status.classList.add("err");
        out.src = "";
        return;
      }
      if (thisSeq !== seq) return;
      const blob = await res.blob();
      if (objUrl) URL.revokeObjectURL(objUrl);
      objUrl = URL.createObjectURL(blob);
      out.src = objUrl;
      out.title = state.user;
      status.textContent = "OK";
    } catch (err) {
      if (thisSeq !== seq) return;
      status.textContent = "Error: " + err.message;
      status.classList.add("err");
      out.src = "";
    }
  }
  typeSel.addEventListener("change", () => { state.type = typeSel.value; state.p = {}; buildDyn(); render(); });
  userIn.addEventListener("input", debounce(() => { state.user = userIn.value.trim() || PLAYER; render(); }, 400));
  prioIn.addEventListener("input", () => { state.priority = prioIn.value.trim(); render(); });
  exceptionsIn.addEventListener("input", () => { state.exceptions = exceptionsIn.value; render(); });
  $("#default404").addEventListener("change", e => { state.default404 = e.target.checked; render(); });
  form.addEventListener("submit", e => { e.preventDefault(); render(); });

  async function loadFromHash() {
    const m = location.hash.match(/#playground[?&]([^#]*)/);
    if (!m) return false;
    const params = new URLSearchParams(m[1]);
    state.type = params.get("type") || state.type;
    state.user = params.get("user") || state.user;
    state.priority = params.get("priority") || state.priority;
    state.default404 = params.get("default") === "404";
    for (const [k, v] of params) if (!["type", "user", "priority", "default"].includes(k)) state.p[k] = v;
    return true;
  }
  function initPlayground() {
    if (playReady) return;
    syncAll();
    playReady = true;
  }

  /* ---------- bootstrap ---------- */
  async function bootstrap() {
    await loadTypes(); // load /types.json from API
    renderDocs();
    routeFromHash();
    fillSnippets();
  }
  bootstrap();
})();