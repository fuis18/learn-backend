import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { defineConfig } from "vite";

// Builds src/sw/sw.ts into dist/sw.js as the LAST step of `pnpm build`,
// after vite has written the app: the precache list and the shell cache
// version are derived from the files that exist in dist at this moment.

const root = import.meta.dirname;

/** Every file currently in dist/, relative to it and sorted. */
function distFiles(dist: string): string[] {
  if (!fs.existsSync(dist)) {
    throw new Error(
      'dist/ not found: run "vite build" before building the service worker',
    );
  }
  const found: string[] = [];
  const walk = (dir: string) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) walk(full);
      else found.push(path.relative(dist, full));
    }
  };
  walk(dist);
  // sw.js is written here next; it must never precache itself.
  return found.filter((rel) => rel !== "sw.js").sort();
}

export default defineConfig(() => {
  const dist = path.resolve(root, "dist");
  const files = distFiles(dist);

  // A content hash of the whole build: any deploy produces a new shell
  // cache name and activate() drops the previous one. Hashing bytes (not
  // just names) also catches an index.html edit, whose name never
  // changes — the asset URLs inside it are content-hashed, so the shell
  // and its version always move together.
  const hash = crypto.createHash("sha256");
  for (const rel of files) {
    hash.update(rel);
    hash.update(fs.readFileSync(path.join(dist, rel)));
  }
  const version = hash.digest("hex").slice(0, 12);

  const precache = files.map((rel) => `/${rel.split(path.sep).join("/")}`);

  return {
    resolve: {
      alias: { "@": path.resolve(root, "src") },
    },
    define: {
      // Double stringify: define injects CODE, so the value must be a
      // string literal that itself contains the JSON manifest (the
      // runtime JSON.parse in sw.ts turns it back into the list).
      __PRECACHE_MANIFEST__: JSON.stringify(JSON.stringify(precache)),
      __SW_VERSION__: JSON.stringify(version),
    },
    build: {
      // Same outDir the app build just filled: never wipe it.
      outDir: dist,
      emptyOutDir: false,
      rolldownOptions: {
        input: path.resolve(root, "src/sw/sw.ts"),
        output: { entryFileNames: "sw.js" },
      },
    },
  };
});
