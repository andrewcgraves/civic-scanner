#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const FPS = 25;
const FRAME = { width: 1440, height: 900 };
const LEAD_MS = 450;
const HOLD_MS = {
  chapter: 1900,
  page: 1200,
  resize: 900,
  click: 1500,
  type: 1300,
  key: 900,
  check: 1100,
  note: 2200,
  problem: 1600,
  card: 3200,
};
const MP4 = { file: "video.mp4", limit: 3_000_000, tries: [26, 30, 34] };
const GIF = {
  file: "preview.gif",
  limit: 5_000_000,
  tries: [
    { fps: 5, width: 800 },
    { fps: 4, width: 640 },
    { fps: 3, width: 480 },
  ],
};

export function readActions(out) {
  const file = join(out, "actions.jsonl");
  if (!existsSync(file)) return [];
  return readFileSync(file, "utf8").split("\n").filter(Boolean).map((line) => JSON.parse(line));
}

export function keptWindows(actions, durationMs) {
  const windows = [];
  for (const { at, kind } of actions) {
    if (HOLD_MS[kind] === undefined) continue;
    const from = Math.max(0, at - LEAD_MS);
    const to = Math.min(durationMs, at + HOLD_MS[kind]);
    const last = windows.at(-1);
    if (last && from <= last.to) last.to = Math.max(last.to, to);
    else if (to > from) windows.push({ from, to });
  }
  return windows.length > 0 ? windows : [{ from: 0, to: durationMs }];
}

export function toCutTime(windows, at) {
  let elapsed = 0;
  for (const { from, to } of windows) {
    if (at < from) return elapsed;
    if (at <= to) return elapsed + at - from;
    elapsed += to - from;
  }
  return elapsed;
}

function smallViewports(actions, durationMs) {
  const sizes = actions.filter((action) => action.kind === "resize");
  const spans = new Map();
  sizes.forEach(({ at, width, height }, index) => {
    if (width >= FRAME.width) return;
    const next = sizes.slice(index + 1).find((size) => size.width !== width || size.height !== height);
    const key = `${Math.min(width, FRAME.width)}x${Math.min(height, FRAME.height)}`;
    const span = [Math.max(0, at - 120), next ? next.at - 120 : durationMs];
    spans.set(key, [...(spans.get(key) ?? []), span]);
  });
  return spans;
}

function run(command, args) {
  const result = spawnSync(command, args, { encoding: "utf8" });
  if (result.error?.code === "ENOENT") throw new Error(`${command} is not installed`);
  if (result.status !== 0) throw new Error(`${command} failed: ${result.stderr.trim()}`);
  return result.stdout.trim();
}

const between = (spans) => spans.map(([from, to]) => `between(t,${from / 1000},${to / 1000})`).join("+");

function composeFilter(actions, windows, durationMs) {
  const small = [...smallViewports(actions, durationMs)];
  const chain = [`[0:v]fps=${FPS},split=${small.length + 1}[base]${small.map((_, i) => `[s${i}]`).join("")}`];
  let base = "base";
  small.forEach(([size, spans], index) => {
    const [width, height] = size.split("x").map(Number);
    chain.push(
      `[s${index}]crop=${width}:${height}:0:0,pad=${FRAME.width}:${FRAME.height}:(ow-iw)/2:(oh-ih)/2:color=0x17171a[p${index}]`,
      `[${base}][p${index}]overlay=enable='${between(spans)}'[o${index}]`,
    );
    base = `o${index}`;
  });
  const kept = between(windows.map(({ from, to }) => [from, to]));
  chain.push(`[${base}]select='${kept}',setpts=N/${FPS}/TB[out]`);
  return chain.join(";");
}

function encodeWithin({ file, limit, tries }, out, encode) {
  const target = join(out, file);
  for (const attempt of tries) {
    encode(attempt, target);
    if (statSync(target).size <= limit) return target;
  }
  throw new Error(`${file} is over ${limit / 1_000_000} MB at the lowest quality; record fewer steps`);
}

const clock = (ms) => {
  const seconds = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
};

function timeline(steps) {
  const rows = steps.map(
    (step) => `| ${clock(step.at)} | ${step.source} | ${step.label.replace(/\|/g, "\\|")} | \`${step.url ?? ""}\` |`,
  );
  return ["| Time | Who | What | URL |", "| --- | --- | --- | --- |", ...rows, ""].join("\n");
}

export function packageEvidence(out, report = {}) {
  const source = join(out, "video.webm");
  const durationMs =
    Number(run("ffprobe", ["-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", source])) * 1000;
  const actions = readActions(out);
  const windows = keptWindows(actions, durationMs);
  const filter = composeFilter(actions, windows, durationMs);
  const mp4 = encodeWithin(MP4, out, (crf, target) =>
    run("ffmpeg", [
      "-v", "error", "-y", "-i", source, "-filter_complex", filter, "-map", "[out]",
      "-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "veryfast", "-crf", String(crf),
      "-movflags", "+faststart", target,
    ]),
  );
  const gif = encodeWithin(GIF, out, ({ fps, width }, target) =>
    run("ffmpeg", [
      "-v", "error", "-y", "-i", mp4, "-filter_complex",
      `fps=${fps},scale=${width}:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=64[p];[b][p]paletteuse=dither=bayer`,
      target,
    ]),
  );
  const steps = actions
    .filter((action) => HOLD_MS[action.kind] !== undefined && action.kind !== "resize")
    .map(({ at, kind, source: who, label, url, ok }) => ({ at: toCutTime(windows, at), kind, source: who, label, url, ok }));
  writeFileSync(join(out, "timeline.md"), timeline(steps));

  const cutMs = windows.reduce((sum, { from, to }) => sum + to - from, 0);
  const data = { ...report, steps, durationMs: cutMs, recordedMs: durationMs };
  const viewer = join(out, "evidence.html");
  const template = readFileSync(join(fileURLToPath(new URL(".", import.meta.url)), "viewer.html"), "utf8");
  writeFileSync(
    viewer,
    template
      .replace("__TITLE__", () => `${report.feature ?? "Feature"} evidence`)
      .replace("__DATA__", () => JSON.stringify(data).replace(/</g, "\\u003c"))
      .replace("__VIDEO__", () => readFileSync(mp4).toString("base64")),
  );
  return { mp4, gif, viewer, timeline: join(out, "timeline.md"), cutMs, recordedMs: durationMs };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const out = resolve(process.argv[2] ?? "");
  if (!process.argv[2] || !existsSync(join(out, "video.webm"))) {
    console.error("usage: package-evidence <out-dir>   (the dir verify-browser recorded into)");
    process.exit(2);
  }
  try {
    const result = packageEvidence(out);
    console.log(`VIDEO_MP4=${result.mp4}\nPREVIEW_GIF=${result.gif}\nVIEWER=${result.viewer}\nTIMELINE=${result.timeline}`);
  } catch (error) {
    console.error(`package-evidence: ${error.message}`);
    process.exit(1);
  }
}
