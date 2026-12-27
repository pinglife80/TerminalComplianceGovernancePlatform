#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";
import zlib from "node:zlib";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const dist = path.join(root, "dist");
const indexPath = path.join(dist, "index.html");
if (!fs.existsSync(indexPath)) {
  console.error("ERROR: 缺少 dist/index.html，请先执行 pnpm build");
  process.exit(1);
}
const budget = JSON.parse(
  fs.readFileSync(path.join(root, "bundle-budget.json"), "utf8"),
);
const html = fs.readFileSync(indexPath, "utf8");
const assets = [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)]
  .map((match) => match[1])
  .filter((asset) => /\.(?:js|css)$/.test(asset));
let totalGzip = 0;
console.log("首屏预加载资源（gzip）：");
for (const asset of assets) {
  const file = path.join(dist, asset);
  const size = zlib.gzipSync(fs.readFileSync(file)).length;
  totalGzip += size;
  console.log(`  ${asset} ${size} B`);
}
const routeChunks = fs
  .readdirSync(path.join(dist, "assets"))
  .filter((name) => /Page-.*\.js$/.test(name))
  .map((name) => {
    const gzip = zlib.gzipSync(fs.readFileSync(path.join(dist, "assets", name))).length;
    return { name, gzip };
  });
const maxRoute = routeChunks.reduce(
  (max, item) => (item.gzip > max.gzip ? item : max),
  { name: "none", gzip: 0 },
);
console.log(`首屏 gzip 合计：${totalGzip} B；最大路由 chunk：${maxRoute.name} ${maxRoute.gzip} B`);

let failed = false;
if (totalGzip > budget.firstScreenGzipBytes) {
  console.error(
    `FAIL: 首屏 gzip ${totalGzip} B 超过预算 ${budget.firstScreenGzipBytes} B`,
  );
  failed = true;
}
if (maxRoute.gzip > budget.maxRouteChunkGzipBytes) {
  console.error(
    `FAIL: 路由 chunk ${maxRoute.name} gzip ${maxRoute.gzip} B 超过预算 ${budget.maxRouteChunkGzipBytes} B`,
  );
  failed = true;
}
if (budget.previousFirstScreenGzipBytes) {
  const limit = Math.floor(budget.previousFirstScreenGzipBytes * 1.1);
  if (totalGzip > limit) {
    console.error(
      `FAIL: 首屏 gzip 相较基线 ${budget.previousFirstScreenGzipBytes} B 回退超过 10%（当前 ${totalGzip} B）`,
    );
    failed = true;
  }
}
if (failed) {
  process.exit(1);
}
console.log("PASS 前端包体预算检查通过");
