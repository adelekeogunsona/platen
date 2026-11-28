// Runs the mygo command line tool built from the MyGo module of go.mod with
// the patches in patches/mygo applied, so that every desktop entry and
// package it writes carries them.
// Run with: bun scripts/mygo.ts <mygo arguments>
import { cpSync, chmodSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const root = new URL("..", import.meta.url).pathname;
const patches = join(root, "patches", "mygo");
const cache = join(root, "node_modules", ".cache", "platen-mygo");
const bin = join(cache, "mygo");
const stamp = join(cache, "stamp");

function run(cmd: string[], cwd: string, env?: Record<string, string>): string {
  const p = Bun.spawnSync(cmd, { cwd, env: { ...process.env, ...env }, stderr: "pipe" });
  if (p.exitCode !== 0) {
    throw new Error(`${cmd.join(" ")} failed in ${cwd}:\n${p.stderr.toString()}`);
  }
  return p.stdout.toString().trim();
}

// The module's version and its folder in the module cache.
function mygoModule(): { version: string; dir: string } {
  run(["go", "mod", "download", "github.com/egoist/mygo"], root);
  const [version = "", dir = ""] = run(["go", "list", "-m", "-f", "{{.Version}} {{.Dir}}", "github.com/egoist/mygo"], root).split(" ");
  if (!version || !dir) throw new Error("go.mod names no github.com/egoist/mygo module");
  return { version, dir };
}

function build(): void {
  const { version, dir } = mygoModule();
  const files = readdirSync(patches).filter((f) => f.endsWith(".patch")).sort();
  const hasher = new Bun.CryptoHasher("sha256").update(version);
  for (const f of files) hasher.update(f).update(readFileSync(join(patches, f)));
  const key = hasher.digest("hex");
  if (existsSync(bin) && existsSync(stamp) && readFileSync(stamp, "utf8") === key) return;

  const src = join(cache, "src");
  rmSync(src, { recursive: true, force: true });
  mkdirSync(cache, { recursive: true });
  cpSync(dir, src, { recursive: true });
  // The module cache keeps its files read-only.
  const writable = (path: string) => {
    chmodSync(path, 0o755);
    for (const e of readdirSync(path, { withFileTypes: true })) {
      const p = join(path, e.name);
      if (e.isDirectory()) writable(p);
      else chmodSync(p, 0o644);
    }
  };
  writable(src);
  for (const f of files) {
    try {
      // The ceiling keeps git from taking Platen's repository, around the
      // cache, for the one to patch.
      run(["git", "apply", "-p1", join(patches, f)], src, { GIT_CEILING_DIRECTORIES: cache });
    } catch (err) {
      throw new Error(`patches/mygo/${f} does not apply to MyGo ${version}: update it for this version.\n${(err as Error).message}`);
    }
  }
  run(["go", "build", "-o", bin, "./cmd/mygo"], src, { GOWORK: "off", GOFLAGS: "-mod=mod" });
  rmSync(src, { recursive: true, force: true });
  writeFileSync(stamp, key);
  console.error(`platen: built mygo ${version} with ${files.join(", ")}`);
}

try {
  build();
} catch (err) {
  console.error(err instanceof Error ? err.message : String(err));
  process.exit(1);
}

// Become the binary, so that signals and the exit status are its own.
process.env.MYGO_CLI_BINARY = bin;
process.execve(bin, [bin, ...process.argv.slice(2)], process.env);
