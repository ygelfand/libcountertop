(() => {
  const tell = (m) => window.countertopBrowser(JSON.stringify(m));
  const acted = () => !navigator.userActivation || navigator.userActivation.hasBeenActive;
  const find = (e, kind) => e.composedPath().find((n) => n instanceof kind);

  window.open = (url) => {
    if (url && navigator.userActivation?.isActive) {
      window.top.location.href = new URL(url, document.baseURI).href;
    }
    return null;
  };
  const here = (el) => {
    const name = el.target;
    if (!name || name === "_self" || name === "_top" || name === "_parent") return;
    if (document.querySelector(`iframe[name="${CSS.escape(name)}"]`)) return;
    el.target = "_top";
  };
  document.addEventListener("click", (e) => {
    const link = find(e, HTMLAnchorElement);
    if (link) here(link);
  }, true);
  document.addEventListener("submit", (e) => here(e.target), true);

  document.addEventListener("mousedown", (e) => {
    const list = find(e, HTMLSelectElement);
    if (!list || list.disabled || list.multiple || list.size > 1) return;
    try {
      window.top.countertopPick = (at) => {
        list.selectedIndex = at;
        list.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
        list.dispatchEvent(new Event("change", { bubbles: true }));
      };
    } catch {
      return;
    }
    e.preventDefault();
    tell({
      kind: "choose",
      at: list.selectedIndex,
      options: Array.from(list.options, (o) => ({
        text: o.label || o.text,
        off: o.disabled || o.hidden || o.parentElement.disabled === true,
      })),
    });
  }, true);

  const tops = new WeakMap();
  let away = false;
  document.addEventListener("scroll", (e) => {
    const el = e.target === document ? document.scrollingElement : e.target;
    if (!el || el.clientHeight < window.innerHeight / 2) return;
    const y = el.scrollTop;
    const was = tops.get(el) ?? 0;
    if (y > 8 && Math.abs(y - was) < 48) return;
    tops.set(el, y);
    const down = y > 8 && y > was;
    if (down === away) return;
    away = down;
    tell({ kind: "scroll", down });
  }, true);

  const play = HTMLMediaElement.prototype.play;
  HTMLMediaElement.prototype.play = function () {
    if (this.muted || acted()) return play.call(this);
    return Promise.reject(new DOMException("play() needs a tap first", "NotAllowedError"));
  };
  document.addEventListener("play", (e) => {
    if (!e.target.muted && !acted()) e.target.pause();
  }, true);
})();
