// Pins a PDFium build of bblanchon/pdfium-binaries for Platen. It takes the
// library of each platform out of its archive, names it after the build and
// platform, and writes the names, links and SHA-256 into
// internal/viewers/pdf/mygo-plugin.json, which `mygo build` and `mygo dev`
// read to download each library and ship it among the app's resources.
// It also puts the libraries in MyGo's download cache, so this machine
// builds before the upload, and the licenses into resources/licenses/pdfium.
// --upload publishes the libraries on the release pdfium-<build> of
// Platen's repository, which the links name.
// Run with: bun scripts/pdfium.ts <build, such as 8193> [--upload]
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

const build = process.argv[2];
const upload = process.argv.includes("--upload");
if (!build || !/^\d+$/.test(build)) {
  console.error("Name the PDFium build, such as: bun scripts/pdfium.ts 8193");
  process.exit(1);
}

const root = new URL("..", import.meta.url).pathname;
const work = join(root, ".mygo", "pdfium", build);
const repo = (JSON.parse(readFileSync(join(root, "package.json"), "utf8")).homepage as string).replace("https://github.com/", "");
const tag = `pdfium-${build}`;

// Each platform of Platen's builds, with its archive and the library in it.
const targets = [
  { platform: "linux-amd64", archive: "linux-x64", lib: "lib/libpdfium.so", name: "libpdfium.so" },
  { platform: "darwin-arm64", archive: "mac-arm64", lib: "lib/libpdfium.dylib", name: "libpdfium.dylib" },
  { platform: "darwin-amd64", archive: "mac-x64", lib: "lib/libpdfium.dylib", name: "libpdfium.dylib" },
  { platform: "windows-amd64", archive: "win-x64", lib: "bin/pdfium.dll", name: "pdfium.dll" },
];

function run(cmd: string[], cwd = root): string {
  const p = Bun.spawnSync(cmd, { cwd, stderr: "pipe" });
  if (p.exitCode !== 0) throw new Error(`${cmd.join(" ")} failed:\n${p.stderr.toString()}`);
  return p.stdout.toString().trim();
}

// MyGo's download cache, as Go's os.UserCacheDir names it.
function mygoCache(): string {
  if (process.platform === "darwin") return join(homedir(), "Library", "Caches", "mygo", "natives");
  if (process.platform === "win32") return join(process.env.LOCALAPPDATA ?? "", "mygo", "natives");
  return join(process.env.XDG_CACHE_HOME || join(homedir(), ".cache"), "mygo", "natives");
}

rmSync(work, { recursive: true, force: true });
mkdirSync(work, { recursive: true });

const files: Record<string, { name: string; url: string; sha256: string }> = {};
const published: string[] = [];
for (const t of targets) {
  const url = `https://github.com/bblanchon/pdfium-binaries/releases/download/chromium%2F${build}/pdfium-${t.archive}.tgz`;
  const res = await fetch(url);
  if (!res.ok) throw new Error(`${url}: ${res.status} ${res.statusText}`);
  const dir = join(work, t.archive);
  mkdirSync(dir);
  writeFileSync(join(dir, "pdfium.tgz"), new Uint8Array(await res.arrayBuffer()));
  run(["tar", "-xzf", "pdfium.tgz"], dir);

  const data = readFileSync(join(dir, t.lib));
  const sha256 = new Bun.CryptoHasher("sha256").update(data).digest("hex");
  const file = `pdfium-${build}-${t.platform}${t.name.slice(t.name.indexOf("."))}`;
  writeFileSync(join(work, file), data);
  published.push(join(work, file));
  files[t.platform] = { name: t.name, url: `https://github.com/${repo}/releases/download/${tag}/${file}`, sha256 };

  const cached = join(mygoCache(), sha256);
  mkdirSync(cached, { recursive: true });
  writeFileSync(join(cached, t.name), data);
}

const licenses = join(root, "resources", "licenses", "pdfium");
rmSync(licenses, { recursive: true, force: true });
mkdirSync(licenses, { recursive: true });
const linux = join(work, "linux-x64");
cpSync(join(linux, "LICENSE"), join(licenses, "pdfium.txt"));
for (const f of readdirSync(join(linux, "licenses"))) {
  if (f !== "pdfium.txt") cpSync(join(linux, "licenses", f), join(licenses, f));
}

const manifest = { libraries: [{ name: "pdfium", files }] };
writeFileSync(join(root, "internal", "viewers", "pdf", "mygo-plugin.json"), JSON.stringify(manifest, null, 2) + "\n");
console.error(`platen: pinned PDFium ${build} in internal/viewers/pdf/mygo-plugin.json`);

if (upload) {
  if (!existsSync(published[0]!)) throw new Error("The libraries are missing.");
  const exists = Bun.spawnSync(["gh", "release", "view", tag, "--repo", repo], { stderr: "pipe" }).exitCode === 0;
  if (!exists) {
    run(["gh", "release", "create", tag, "--repo", repo, "--title", `PDFium ${build}`, "--latest=false", "--notes", `PDFium ${build} from bblanchon/pdfium-binaries, which Platen's builds ship.`]);
  }
  run(["gh", "release", "upload", tag, "--repo", repo, "--clobber", ...published]);
  console.error(`platen: uploaded PDFium ${build} to ${repo} release ${tag}`);
}
