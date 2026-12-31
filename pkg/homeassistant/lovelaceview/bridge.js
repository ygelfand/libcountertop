(() => {
  const ask = (kind, raw) => window.countertopAuth(JSON.stringify({ kind, callback: JSON.parse(raw).callback }));
  const config = {
    hasSettingsScreen: false,
    canWriteTag: false,
    hasExoPlayer: false,
    canCommissionMatter: false,
    canImportThreadCredentials: false,
    hasAssist: false,
    hasBarCodeScanner: 0,
    canSetupImprov: false,
  };
  const header = window.countertopHeader === true;
  const sidebar = window.countertopSidebar === true;
  let resting = false;
  const dock = () => (sidebar && !resting ? "docked" : "always_hidden");
  try {
    localStorage.setItem("dockedSidebar", JSON.stringify(dock()));
  } catch (e) {}
  const headers = new Set();
  const apply = () => {
    const hidden = !header || resting;
    for (const s of headers) {
      if (!s.isConnected) headers.delete(s);
      else s.media = hidden ? "all" : "not all";
    }
    const html = document.documentElement;
    if (!html) return;
    if (hidden) html.style.setProperty("--header-height", "0px", "important");
    else html.style.removeProperty("--header-height");
  };
  window.countertopResting = (on) => {
    resting = on;
    apply();
    if (sidebar) {
      document
        .querySelector("home-assistant")
        ?.dispatchEvent(new CustomEvent("hass-dock-sidebar", { detail: { dock: dock() } }));
    }
  };
  const seen = new WeakSet();
  const watch = (root, selector, found) => {
    const check = () => {
      for (const el of root.querySelectorAll(selector)) {
        if (seen.has(el)) continue;
        seen.add(el);
        found(el);
      }
    };
    new MutationObserver(check).observe(root, { childList: true, subtree: true });
    check();
  };
  const inside = (el, then) =>
    customElements.whenDefined(el.localName).then(() => el.shadowRoot && then(el.shadowRoot));
  const hideIn = (root) => {
    const s = document.createElement("style");
    s.textContent = ".header{display:none!important}";
    headers.add(s);
    root.appendChild(s);
    apply();
  };
  watch(document, "html", apply);
  watch(document, "home-assistant", (ha) =>
    inside(ha, (r) =>
      watch(r, "home-assistant-main", (main) =>
        inside(main, (r) =>
          watch(r, "partial-panel-resolver > *", (panel) =>
            inside(panel, (r) => watch(r, "hui-root", (hui) => inside(hui, hideIn))),
          ),
        ),
      ),
    ),
  );
  window.externalApp = {
    getExternalAuth: (raw) => ask("get", raw),
    revokeExternalAuth: (raw) => ask("revoke", raw),
    externalBus: (raw) => {
      const m = JSON.parse(raw);
      if (m.type === "config/get") {
        setTimeout(() => window.externalBus({ id: m.id, type: "result", success: true, result: config }));
      }
    },
  };
})();
