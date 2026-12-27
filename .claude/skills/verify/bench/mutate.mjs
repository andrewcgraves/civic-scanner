#!/usr/bin/env node
import { spawn } from "node:child_process";
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { option } from "../scripts/tools.mjs";
import { ERROR_MUTANTS, MUTANTS, labelOf } from "./mutants.mjs";

const HERE = dirname(fileURLToPath(import.meta.url));
const RELOAD_MS = 4000;
const PAGES = ["/", "/agencies", "/agencies/la-metro", "/meetings/22222222-2222-4222-8222-222222222222"];

const argv = process.argv.slice(2);
const stacks = (option(argv, "--stacks") ?? "").split(",").filter(Boolean).map((stack) => stack.split("="));
if (stacks.length === 0) {
  console.error("usage: mutate --stacks <checkout>=<web-url>[,...] [--arms mcp,hybrid|none] [--runs 1] [--first 1] [--errors] [--variants <dir>] [--only <mutant,...>]");
  process.exit(2);
}
const only = option(argv, "--only")?.split(",");
const queue = (argv.includes("--errors") ? ERROR_MUTANTS : MUTANTS).filter((mutant) => !only || only.includes(mutant.id));
const arms = option(argv, "--arms", "mcp,hybrid");
const pass = ["--runs", "--first", "--model", "--effort", "--variants"].flatMap((name) => (option(argv, name) ? [name, option(argv, name)] : []));

const node = (args) =>
  new Promise((done) => {
    const child = spawn(process.execPath, args, { stdio: ["ignore", "pipe", "inherit"] });
    let text = "";
    child.stdout.on("data", (chunk) => (text += chunk));
    child.on("exit", (code) => done({ code, text }));
  });

async function withMutant(checkout, webUrl, mutant, body) {
  const file = join(checkout, mutant.file);
  const original = readFileSync(file, "utf8");
  const changed = mutant.edits.reduce((text, [find, replace]) => {
    if (text.split(find).length !== 2) throw new Error(`${mutant.id}: "${find}" is not in ${file} exactly once`);
    return text.replace(find, () => replace);
  }, original);
  const added = mutant.adds && join(checkout, mutant.adds.file);
  if (added) {
    mkdirSync(dirname(added), { recursive: true });
    writeFileSync(added, mutant.adds.text);
  }
  writeFileSync(file, changed);
  try {
    await new Promise((next) => setTimeout(next, RELOAD_MS));
    for (const path of PAGES) await fetch(webUrl + path);
    await body();
  } finally {
    writeFileSync(file, original);
    if (added) rmSync(dirname(added), { recursive: true });
  }
}

await Promise.all(
  stacks.map(async ([checkout, webUrl]) => {
    for (let mutant = queue.shift(); mutant; mutant = queue.shift()) {
      const { id, task } = mutant;
      await withMutant(resolve(checkout), webUrl, mutant, async () => {
        const out = join(homedir(), ".cache", "civic-verify", "ab", labelOf(id), task, "script-only");
        mkdirSync(out, { recursive: true });
        const script = join(HERE, "..", "features", `${task}.mjs`);
        const [scripted, agents] = await Promise.all([
          node([script, "--web-url", webUrl, "--out", out]),
          arms === "none" ? { text: "" } : node([join(HERE, "ab.mjs"), "--web-url", webUrl, "--tasks", task, "--arms", arms, "--label", labelOf(id), "--parallel", "2", ...pass]),
        ]);
        const { checks } = JSON.parse(readFileSync(join(out, "script.json"), "utf8"));
        const failed = checks.find((check) => !check.ok);
        console.log(`## ${id}: ${mutant.bug}\nscript alone: ${failed ? `caught by ${failed.id}` : "missed"} (exit ${scripted.code})\n${agents.text}`);
      }).catch((error) => console.error(`${id}: ${error.message}`));
    }
  }),
);
