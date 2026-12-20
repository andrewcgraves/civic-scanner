import type { Locator, Page } from "@playwright/test";

const drawCursor = () => {
  const key = "pw-cursor-position";
  const ensure = () => {
    let cursor = document.getElementById("pw-cursor");
    if (cursor?.isConnected) return cursor;
    cursor = document.createElement("div");
    cursor.id = "pw-cursor";
    cursor.innerHTML =
      '<svg width="28" height="28" viewBox="0 0 24 24"><path d="M4 2l15 11-6.5 1.2L16 21l-3 1.4-3.4-6.9L4 20z" fill="#111" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>';
    Object.assign(cursor.style, {
      position: "fixed",
      left: "0",
      top: "0",
      width: "28px",
      height: "28px",
      pointerEvents: "none",
      zIndex: "2147483647",
      transform: "translate(-4px, -2px)",
      transition: "filter 120ms",
    });
    document.documentElement.appendChild(cursor);
    const saved = sessionStorage.getItem(key);
    if (saved) {
      const [x, y] = saved.split(",");
      cursor.style.left = `${x}px`;
      cursor.style.top = `${y}px`;
    }
    return cursor;
  };
  const ripple = (x: number, y: number) => {
    const ring = document.createElement("div");
    Object.assign(ring.style, {
      position: "fixed",
      left: `${x - 18}px`,
      top: `${y - 18}px`,
      width: "36px",
      height: "36px",
      borderRadius: "50%",
      border: "3px solid #2563eb",
      pointerEvents: "none",
      zIndex: "2147483646",
      transition: "transform 450ms ease-out, opacity 450ms ease-out",
    });
    document.documentElement.appendChild(ring);
    requestAnimationFrame(() => {
      ring.style.transform = "scale(1.8)";
      ring.style.opacity = "0";
    });
    setTimeout(() => ring.remove(), 500);
  };
  document.addEventListener(
    "mousemove",
    (event) => {
      const cursor = ensure();
      cursor.style.left = `${event.clientX}px`;
      cursor.style.top = `${event.clientY}px`;
      sessionStorage.setItem(key, `${event.clientX},${event.clientY}`);
    },
    true,
  );
  document.addEventListener(
    "mousedown",
    (event) => {
      ensure().style.filter = "drop-shadow(0 0 6px #2563eb)";
      ripple(event.clientX, event.clientY);
    },
    true,
  );
  document.addEventListener(
    "mouseup",
    () => {
      ensure().style.filter = "";
    },
    true,
  );
  window.addEventListener("load", () => ensure());
};

export async function showCursor(page: Page) {
  await page.addInitScript(drawCursor);
}

export async function moveTo(page: Page, target: Locator) {
  await target.scrollIntoViewIfNeeded();
  const box = await target.boundingBox();
  if (!box) throw new Error("target has no box");
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, {
    steps: 30,
  });
  await page.waitForTimeout(400);
}

export async function humanClick(page: Page, target: Locator) {
  await moveTo(page, target);
  await page.mouse.down();
  await page.waitForTimeout(120);
  await page.mouse.up();
  await page.waitForTimeout(900);
}

export async function scrollBy(page: Page, pixels: number) {
  const step = pixels / 10;
  for (let i = 0; i < 10; i += 1) {
    await page.mouse.wheel(0, step);
    await page.waitForTimeout(60);
  }
  await page.waitForTimeout(600);
}
