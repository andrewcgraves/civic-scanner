(() => {
  if (window.__verifyOverlay) return;

  const POSITION_KEY = "__verify_pointer";
  const LAST_CLICK_KEY = "__verify_click";
  const GLIDE_MS = 420;
  const CARRY_MS = 1500;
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
    @media (max-width: 480px) { .caption { white-space: normal !important; width: max-content; font-size: 13px; } }
    .cursor { position: absolute; left: 0; top: 0; width: 26px; height: 26px; opacity: 0;
      transition: transform ${GLIDE_MS}ms cubic-bezier(.2,.7,.2,1), opacity 200ms;
      filter: drop-shadow(0 1px 2px rgba(0,0,0,.45)); }
    .ripple { position: absolute; width: 46px; height: 46px; margin: -23px 0 0 -23px;
      border-radius: 50%; border: 3px solid #e5484d; background: rgba(229,72,77,.28);
      animation: ripple 700ms ease-out forwards; }
    @keyframes ripple { from { transform: scale(.35); opacity: 1; } to { transform: scale(1.5); opacity: 0; } }
    .actor { position: absolute; inset: 0 auto 0 0; width: 8px; background: #3e63dd; display: none; }
    .actor span { position: absolute; left: 0; top: 50%; transform: translateY(-50%) rotate(180deg); writing-mode: vertical-rl;
      padding: 18px 5px; border-radius: 10px 0 0 10px; color: #fff; background: inherit; font-size: 20px; line-height: 1.2;
      letter-spacing: .08em; text-transform: uppercase; }
    @media (max-width: 480px) { .actor { width: 4px; } .actor span { padding: 10px 1px; font-size: 11px; border-radius: 5px 0 0 5px; } }
    .actor.script, .actor.agent { display: block; }
    .actor.agent { background: #ab4aba; }
    .caption { position: absolute; left: 50%; bottom: 36px; transform: translateX(-50%);
      max-width: 86%; padding: 9px 16px; border-radius: 10px; color: #fff;
      background: rgba(17,17,17,.86); box-shadow: 0 4px 18px rgba(0,0,0,.3);
      opacity: 0; transition: opacity 180ms; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .caption.top { bottom: auto; top: 96px; }
    .caption .who { display: inline-block; margin-right: 10px; padding: 1px 8px; border-radius: 6px;
      font-size: 12px; letter-spacing: .04em; text-transform: uppercase; background: #3e63dd; }
    .caption .who.agent { background: #ab4aba; }
    .caption .who.pass { background: #2b9a66; }
    .caption .who.fail { background: #ce2c31; }
    .card { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center;
      gap: 10px; color: #fff; background: rgba(17,17,20,.94); opacity: 0; transition: opacity 260ms; text-align: center; padding: 24px; }
    .card .title { font-size: clamp(22px, 3vw, 38px); font-weight: 650; }
    .card .line { font-size: clamp(14px, 1.4vw, 19px); font-weight: 500; opacity: .86; max-width: 900px; }
    .card .line.fail { color: #ff9592; opacity: 1; }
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
  let glideUntil = 0;

  source = store.get("__verify_source") ?? source;

  const mount = () => {
    if (ui || !document.documentElement) return;
    const host = document.createElement("verify-overlay");
    host.setAttribute("aria-hidden", "true");
    const root = host.attachShadow({ mode: "closed" });
    root.innerHTML = `<style>${css}</style><div class="layer"><div class="cursor">${cursorSvg}</div><div class="actor"><span></span></div><div class="caption"></div><div class="chapter"><div class="title"></div><div class="sub"></div></div><div class="card"></div></div>`;
    document.documentElement.appendChild(host);
    ui = {
      layer: root.querySelector(".layer"),
      cursor: root.querySelector(".cursor"),
      caption: root.querySelector(".caption"),
      actor: root.querySelector(".actor"),
      chapter: root.querySelector(".chapter"),
      card: root.querySelector(".card"),
    };
    const quiet = document.createElement("style");
    quiet.textContent = "nextjs-portal { display: none !important; }";
    document.documentElement.appendChild(quiet);
    showActor();
    const saved = store.get(POSITION_KEY);
    if (saved) {
      const [x, y] = saved.split(",").map(Number);
      moveCursor(x, y, false);
    }
    const click = JSON.parse(store.get(LAST_CLICK_KEY) ?? "null");
    if (click && Date.now() - click.time < CARRY_MS) {
      ripple(click.x, click.y);
      showCaption(source, click.label, CARRY_MS);
    }
  };

  const showActor = () => {
    ui.actor.className = `actor ${source}`;
    ui.actor.firstChild.textContent = source;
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
    badge.className = ["agent", "pass", "fail"].includes(who) ? `who ${who}` : "who";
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
    (event) => {
      if (!store.get(POSITION_KEY)?.startsWith(`${event.clientX},${event.clientY}`)) glideUntil = Date.now() + GLIDE_MS;
      moveCursor(event.clientX, event.clientY);
    },
    { capture: true, passive: true },
  );

  window.addEventListener(
    "pointerdown",
    (event) => {
      const { clientX: x, clientY: y } = event;
      const label = `Click ${describe(event.target)}`;
      store.set(LAST_CLICK_KEY, JSON.stringify({ x, y, label, time: Date.now() }));
      setTimeout(() => ripple(x, y), Math.max(0, glideUntil - Date.now()));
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

  const reportSize = () =>
    report({ kind: "resize", source, label: `Viewport ${size().join("x")}`, width: size()[0], height: size()[1] });
  const size = () => [document.documentElement.clientWidth, Math.round(window.visualViewport?.height ?? window.innerHeight)];
  const sidewaysScroll = () => {
    const root = document.documentElement;
    return root.scrollWidth - root.clientWidth;
  };
  const checkWidth = () => {
    if (size()[0] > 480 || sidewaysScroll() <= 1) return;
    report({ kind: "problem", rule: "sideways scroll", label: `page is ${sidewaysScroll()}px wider than ${size()[0]}px at ${location.pathname}` });
  };

  let sizeTimer = 0;
  window.addEventListener("resize", () => {
    clearTimeout(sizeTimer);
    sizeTimer = setTimeout(() => {
      reportSize();
      checkWidth();
    }, 120);
  });
  for (const event of ["click", "toggle"]) {
    window.addEventListener(event, () => setTimeout(checkWidth, 500), { capture: true, passive: true });
  }

  const settled = async () => {
    let last = null;
    for (let tries = 0; tries < 15; tries += 1) {
      const now = `${location.href} ${Math.round(window.scrollY)} ${document.readyState}`;
      if (now === last && document.readyState === "complete") return;
      last = now;
      await new Promise((next) => setTimeout(next, 150));
    }
  };

  const inventory = () => {
    const names = [...document.querySelectorAll("a[href], button, summary, select, textarea, input")]
      .filter((element) => !element.closest("nextjs-portal") && !element.disabled)
      .map(describe);
    return [...new Set(names)];
  };

  const announcePage = () => {
    ensure();
    report({ kind: "page", source, label: `Page "${document.title}"` });
    reportSize();
    setTimeout(() => {
      checkWidth();
      report({ kind: "inventory", source, label: "controls", controls: inventory() });
    }, 700);
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", announcePage, { once: true });
  } else {
    announcePage();
  }

  window.__verifyOverlay = {
    check(ok, text, ms = 2400) {
      showCaption(ok ? "pass" : "fail", text, ms);
      report({ kind: "check", source, ok, label: text });
    },
    card(title, lines = []) {
      const view = ensure();
      if (!view) return;
      view.caption.style.opacity = "0";
      view.chapter.style.opacity = "0";
      const row = (className, text) => {
        const element = document.createElement("div");
        element.className = className;
        element.textContent = text;
        return element;
      };
      view.card.replaceChildren(
        row("title", title),
        ...lines.map((line) => row(line.startsWith("✗") ? "line fail" : "line", line)),
      );
      view.card.style.opacity = "1";
      report({ kind: "card", source, label: title });
    },
    async state() {
      await settled();
      const target = location.hash.length > 1 ? document.getElementById(location.hash.slice(1)) : null;
      const text = (element) => (element.innerText || element.textContent || "").trim().replace(/\s+/g, " ").slice(0, 80);
      return {
        url: location.pathname + location.hash,
        width: size()[0],
        scrollY: Math.round(window.scrollY),
        atBottom: window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2,
        targetTop: target ? Math.round(target.getBoundingClientRect().top) : null,
        heading: text(document.querySelector("h1") ?? document.body),
        current: [...document.querySelectorAll("[aria-current]")]
          .filter((element) => element.checkVisibility())
          .map((element) => `${element.getAttribute("aria-current")}: ${text(element)}`),
        open: [...document.querySelectorAll("details[open] > summary")].filter((e) => e.checkVisibility()).map(text),
        disabled: [...document.querySelectorAll("button:disabled")].map(describe),
        focused: document.activeElement === document.body ? null : describe(document.activeElement),
        focusVisible: document.activeElement?.matches(":focus-visible") ?? false,
        sidewaysScroll: sidewaysScroll(),
        problems: await window.__verifyProblems?.(),
      };
    },
    setSource(next) {
      source = next;
      store.set("__verify_source", next);
      if (ensure()) showActor();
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

})();
