#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";

const MAX_BYTES = { "video.mp4": 3_000_000, "preview.gif": 5_000_000 };

const out = resolve(process.argv[2] ?? "");
if (!process.argv[2] || !existsSync(join(out, "video.webm"))) {
  console.error("usage: package-evidence <out-dir>   (the dir verify-browser recorded into)");
  process.exit(2);
}

const ffmpeg = (args) => {
  const result = spawnSync("ffmpeg", ["-v", "error", "-y", ...args], { stdio: "inherit" });
  if (result.error?.code === "ENOENT") {
    console.error("package-evidence: ffmpeg is not installed");
    process.exit(1);
  }
  if (result.status !== 0) process.exit(result.status ?? 1);
};

const video = join(out, "video.webm");
ffmpeg([
  "-i", video,
  "-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "veryfast", "-crf", "26",
  "-movflags", "+faststart",
  "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
  join(out, "video.mp4"),
]);
ffmpeg([
  "-i", video,
  "-filter_complex",
  "fps=5,scale=800:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=64[p];[b][p]paletteuse=dither=bayer",
  join(out, "preview.gif"),
]);

const stamp = (ms) => {
  const seconds = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
};
const actions = existsSync(join(out, "actions.jsonl"))
  ? readFileSync(join(out, "actions.jsonl"), "utf8")
      .split("\n")
      .filter(Boolean)
      .map((line) => JSON.parse(line))
  : [];
const rows = actions.map(
  (a) => `| ${stamp(a.at)} | ${a.source} | ${a.label.replace(/\|/g, "\\|")} | \`${a.url}\` |`,
);
writeFileSync(
  join(out, "timeline.md"),
  ["| Time | Who | What | URL |", "| --- | --- | --- | --- |", ...rows, ""].join("\n"),
);

const megabytes = (bytes) => `${(bytes / 1_000_000).toFixed(1)} MB`;
const oversize = Object.entries(MAX_BYTES)
  .map(([file, limit]) => ({ file, limit, size: statSync(join(out, file)).size }))
  .filter(({ size, limit }) => size > limit);
for (const { file, size, limit } of oversize) {
  console.error(`package-evidence: ${file} is ${megabytes(size)}, over the ${megabytes(limit)} limit`);
}
if (oversize.length > 0) {
  console.error("package-evidence: record fewer steps; do not raise the limits");
  process.exit(1);
}

console.log(`VIDEO_MP4=${join(out, "video.mp4")}`);
console.log(`PREVIEW_GIF=${join(out, "preview.gif")}`);
console.log(`TIMELINE=${join(out, "timeline.md")}`);
