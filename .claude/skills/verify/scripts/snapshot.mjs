const LONG_CHARS = 5000;
const RUN_KEPT = 6;

const NODE = /^(\s*)uid=(\S+) (.*)$/;
const role = (rest) => rest.match(/^([A-Za-z]+)/)?.[1] ?? "";

export function compactSnapshot(text) {
  if (text.length <= LONG_CHARS || !text.includes("page snapshot")) return text;
  const kept = [];
  let run = { key: "", count: 0 };
  const endRun = () => {
    if (run.count > RUN_KEPT) kept.push(`${run.indent}... ${run.count - RUN_KEPT} more ${run.role} (uids up to ${run.last})`);
    run = { key: "", count: 0 };
  };
  for (const line of text.split("\n")) {
    const node = line.match(NODE);
    if (!node) {
      endRun();
      kept.push(line);
      continue;
    }
    const [, indent, uid, rest] = node;
    if (role(rest) === "" || role(rest) === "StaticText") continue;
    const key = `${indent}${role(rest)}`;
    if (key !== run.key) {
      endRun();
      run = { key, indent, role: role(rest), count: 0 };
    }
    run.count += 1;
    run.last = uid;
    if (run.count <= RUN_KEPT) kept.push(line.replace(/ url="[^"]*(#[^"]*)"/, ' url="$1"'));
  }
  endRun();
  return `${kept.join("\n")}\nText and repeated controls are left out of this long page. To reach one, pass filePath to take_snapshot and search the file.`;
}
