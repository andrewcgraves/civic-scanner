(() => {
  if (window.__verifyOverlay) return;

  const POSITION_KEY = "__verify_pointer";
  const ROLE_BY_TAG = {
    A: "link",
    BUTTON: "button",
    SUMMARY: "disclosure",
    SELECT: "combobox",
    TEXTAREA: "textbox",
    INPUT: "textbox",
    LABEL: "label",
  };
  const INTERACTIVE =
    "a[href], button, summary, select, textarea, input, label, [role], [tabindex]";

  const store = {
    get(key) {
      try {
        return sessionStorage.getItem(key);
      } catch {
        return null;
      }
    },
    set(key, value) {
      try {
        sessionStorage.setItem(key, value);
      } catch {
        return;
      }
    },
  };

  const report = (entry) => {
    const send = window.__verifyReport;
    if (typeof send !== "function") return;
    Promise.resolve(
      send({ ...entry, url: location.pathname + location.hash }),
    ).catch(() => {});
  };

  const accessibleName = (element) => {
    const label = element.getAttribute("aria-label");
    if (label) return label.trim();
    const labelledBy = element.getAttribute("aria-labelledby");
    if (labelledBy) {
      const text = labelledBy
        .split(/\s+/)
        .map((id) => document.getElementById(id)?.textContent ?? "")
        .join(" ")
        .trim();
      if (text) return text;
    }
    if (element.labels?.length) return element.labels[0].textContent.trim();
    const text = (element.innerText || element.textContent || "")
      .split("\n")
      .map((line) => line.replace(/\s+/g, " ").trim())
      .find(Boolean) ?? "";
    if (text) return text.length > 60 ? `${text.slice(0, 57)}...` : text;
    return (
      element.getAttribute("placeholder") ||
      element.getAttribute("title") ||
      element.getAttribute("alt") ||
      element.getAttribute("href") ||
      ""
    );
  };

  const describe = (target) => {
    const element =
      target instanceof Element ? (target.closest(INTERACTIVE) ?? target) : null;
    if (!element) return "the page";
    const role =
      element.getAttribute("role") ||
      ROLE_BY_TAG[element.tagName] ||
      element.tagName.toLowerCase();
    const name = accessibleName(element);
    return name ? `${role} "${name}"` : role;
  };

  const css = `
    :host { all: initial; }
    .layer { position: fixed; inset: 0; pointer-events: none; z-index: 2147483647;
      font: 600 15px/1.35 ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif; }
    .cursor { position: absolute; left: 0; top: 0; width: 26px; height: 26px; opacity: 0;
      transition: transform 420ms cubic-bezier(.2,.7,.2,1), opacity 200ms;
      filter: drop-shadow(0 1px 2px rgba(0,0,0,.45)); }
    .ripple { position: absolute; width: 46px; height: 46px; margin: -23px 0 0 -23px;
      border-radius: 50%; border: 3px solid #e5484d; background: rgba(229,72,77,.28);
      animation: ripple 700ms ease-out forwards; }
    @keyframes ripple { from { transform: scale(.35); opacity: 1; } to { transform: scale(1.5); opacity: 0; } }
    .caption { position: absolute; left: 50%; bottom: 22px; transform: translateX(-50%);
      max-width: 86%; padding: 9px 16px; border-radius: 10px; color: #fff;
      background: rgba(17,17,17,.86); box-shadow: 0 4px 18px rgba(0,0,0,.3);
      opacity: 0; transition: opacity 180ms; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .caption.top { bottom: auto; top: 96px; }
    .caption .who { display: inline-block; margin-right: 10px; padding: 1px 8px; border-radius: 6px;
      font-size: 12px; letter-spacing: .04em; text-transform: uppercase; background: #3e63dd; }
    .caption .who.agent { background: #e5484d; }
    .chapter { position: absolute; left: 50%; top: 18px; transform: translateX(-50%);
      min-width: 320px; max-width: 80%; padding: 12px 20px; border-radius: 12px; text-align: center;
      color: #fff; background: rgba(17,17,17,.9); box-shadow: 0 6px 24px rgba(0,0,0,.35);
      opacity: 0; transition: opacity 220ms; }
    .chapter .title { font-size: 18px; }
    .chapter .sub { margin-top: 3px; font-weight: 500; font-size: 13px; opacity: .8; }
  `;

  const cursorSvg =
    '<svg viewBox="0 0 26 26" width="26" height="26"><path d="M3 2 L3 21 L8.2 16.4 L11.6 24 L15 22.5 L11.7 15 L18.5 15 Z" fill="#111" stroke="#fff" stroke-width="1.6" stroke-linejoin="round"/></svg>';

  let ui = null;
  let captionTimer = 0;
  let chapterTimer = 0;
  let typingTimer = 0;
  let source = "driver";
  let pointerY = 0;

  const mount = () => {
    if (ui || !document.documentElement) return;
    const host = document.createElement("verify-overlay");
    host.setAttribute("aria-hidden", "true");
    const root = host.attachShadow({ mode: "closed" });
    root.innerHTML = `<style>${css}</style><div class="layer"><div class="cursor">${cursorSvg}</div><div class="caption"></div><div class="chapter"><div class="title"></div><div class="sub"></div></div></div>`;
    document.documentElement.appendChild(host);
    ui = {
      layer: root.querySelector(".layer"),
      cursor: root.querySelector(".cursor"),
      caption: root.querySelector(".caption"),
      chapter: root.querySelector(".chapter"),
    };
    const saved = store.get(POSITION_KEY);
    if (saved) {
      const [x, y] = saved.split(",").map(Number);
      moveCursor(x, y, false);
    }
  };

  const ensure = () => {
    mount();
    if (ui && !ui.layer.isConnected) {
      ui = null;
      mount();
    }
    return ui;
  };

  const moveCursor = (x, y, animate = true) => {
    const view = ensure();
    if (!view) return;
    if (!animate) view.cursor.style.transition = "none";
    view.cursor.style.transform = `translate(${x - 3}px, ${y - 2}px)`;
    view.cursor.style.opacity = "1";
    pointerY = y;
    if (!animate) {
      void view.cursor.offsetWidth;
      view.cursor.style.transition = "";
    }
    store.set(POSITION_KEY, `${x},${y}`);
  };

  const showCaption = (who, text, ms = 2600) => {
    const view = ensure();
    if (!view) return;
    const badge = document.createElement("span");
    badge.className = who === "agent" ? "who agent" : "who";
    badge.textContent = who;
    view.caption.replaceChildren(badge, document.createTextNode(text));
    view.caption.classList.toggle("top", pointerY > window.innerHeight * 0.75);
    view.caption.style.opacity = "1";
    clearTimeout(captionTimer);
    captionTimer = setTimeout(() => {
      view.caption.style.opacity = "0";
    }, ms);
  };

  const ripple = (x, y) => {
    const view = ensure();
    if (!view) return;
    const ring = document.createElement("div");
    ring.className = "ripple";
    ring.style.left = `${x}px`;
    ring.style.top = `${y}px`;
    view.layer.appendChild(ring);
    setTimeout(() => ring.remove(), 750);
  };

  window.addEventListener(
    "pointermove",
    (event) => moveCursor(event.clientX, event.clientY),
    { capture: true, passive: true },
  );

  window.addEventListener(
    "pointerdown",
    (event) => {
      moveCursor(event.clientX, event.clientY, false);
      ripple(event.clientX, event.clientY);
      const label = `Click ${describe(event.target)}`;
      showCaption(source, label);
      report({ kind: "click", source, label, x: event.clientX, y: event.clientY });
    },
    { capture: true, passive: true },
  );

  window.addEventListener(
    "input",
    (event) => {
      const target = event.target;
      clearTimeout(typingTimer);
      typingTimer = setTimeout(() => {
        const value = "value" in target ? String(target.value) : "";
        const label = `Type "${value}" into ${describe(target)}`;
        showCaption(source, label);
        report({ kind: "type", source, label });
      }, 250);
    },
    { capture: true, passive: true },
  );

  window.addEventListener(
    "keydown",
    (event) => {
      if (!["Enter", "Escape", "Tab", "ArrowDown", "ArrowUp"].includes(event.key)) return;
      const label = `Press ${event.key} on ${describe(event.target)}`;
      showCaption(source, label);
      report({ kind: "key", source, label });
    },
    { capture: true, passive: true },
  );

  window.addEventListener("hashchange", () => {
    report({ kind: "navigate", source, label: `Scroll to ${location.hash}` });
  });

  const announcePage = () => {
    ensure();
    report({ kind: "page", source, label: `Page "${document.title}"` });
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", announcePage, { once: true });
  } else {
    announcePage();
  }

  window.__verifyOverlay = {
    setSource(next) {
      source = next;
      store.set("__verify_source", next);
    },
    note(text, ms) {
      showCaption(source, text, ms);
      report({ kind: "note", source, label: text });
    },
    chapter(title, subtitle = "", ms = 2200) {
      const view = ensure();
      if (!view) return;
      view.chapter.querySelector(".title").textContent = title;
      view.chapter.querySelector(".sub").textContent = subtitle;
      view.chapter.style.opacity = "1";
      clearTimeout(chapterTimer);
      chapterTimer = setTimeout(() => {
        view.chapter.style.opacity = "0";
      }, ms);
      report({ kind: "chapter", source, label: subtitle ? `${title}: ${subtitle}` : title });
    },
  };

  const savedSource = store.get("__verify_source");
  if (savedSource) source = savedSource;
})();
