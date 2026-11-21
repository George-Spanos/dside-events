#!/usr/bin/env node
// check-spiti.js — watch Spiti Art Bar for new gigs, alongside check-venues.py
// (more.com) and check-snfcc.js (SNFCC).
//
// Spiti Art Bar announces on Facebook, not more.com: the weekly more.com
// check reliably reports 0 listings. FB event pages expose only one event
// at a time and FB login-walls everything else, so the source used here is
// Mood (events.musicofourdesire.com), an event aggregator that mirrors the
// venue's calendar. Mood sits behind Cloudflare TLS fingerprinting — curl
// and urllib get 403 — so like check-snfcc.js this drives puppeteer-core
// with the Chrome for Testing binary under ~/.omp/puppeteer. The venue
// page embeds a schema.org ItemList of every upcoming event (name,
// startDate, url); diff the titles against production plus the committed
// seed/*.tsv files. Exit 1 means there is something new to curate.
//
// Runs from the dside-venue-watch systemd user timer (same schedule as the
// other watchers, staggered so they don't open the browser at once).

import fs from "node:fs";
import path from "node:path";
import puppeteer from "puppeteer-core";

const REPO = path.join(import.meta.dir, "..");
const REPORT = path.join(REPO, "seed", "spiti-watch-report.txt");
const PROD_URL = "https://events.dside.studio";
const MOOD =
  "https://events.musicofourdesire.com/venue/spiti_art_bar/events/upcoming";
// Chrome for Testing installed by omp's browser prelude; keep in step with it.
const CHROME = [
  path.join(process.env.HOME, ".omp/puppeteer/chrome"),
  ...fs.readdirSync(path.join(process.env.HOME, ".omp/puppeteer/chrome")),
  "chrome-linux64/chrome",
].join("/");

const UA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0 Safari/537.36";

const lines = [];
const out = (...m) => { lines.push(...m); };

const norm = (s) => s.replace(/\s+/g, " ").trim().toLowerCase();

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Cloudflare intermittently stalls a cold browser; retry with backoff.
async function resilient(page, fn, what) {
  for (let attempt = 1; attempt <= 4; attempt++) {
    try {
      return await fn();
    } catch (e) {
      if (attempt === 4) throw new Error(`${what}: ${e.message || e}`);
      await sleep(5000 * attempt);
    }
  }
}

async function main() {
  const known = new Set();

  // What is already on the site: prod + committed seeds.
  const res = await fetch(`${PROD_URL}/upcoming`);
  const prod = await res.text();
  for (const m of prod.matchAll(/href="\/e\/[^"]*"[^>]*>([^<]+)</g)) known.add(norm(m[1]));
  for (const f of fs.readdirSync(path.join(REPO, "seed"))) {
    if (!f.endsWith(".tsv")) continue;
    for (const line of fs.readFileSync(path.join(REPO, "seed", f), "utf8").split("\n")) {
      if (line && !line.startsWith("#") && !line.startsWith("title\t")) known.add(norm(line.split("\t")[0]));
    }
  }
  out(`spiti watch ${new Date().toISOString().slice(0, 16)} UTC`,
      `${known.size} titles known (prod + seed/*.tsv)`);

  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: true,
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
  });
  const page = await browser.newPage();
  await page.setUserAgent(UA);
  try {
    await resilient(page,
      () => page.goto(MOOD, { waitUntil: "domcontentloaded", timeout: 90000 }),
      "landing on Mood venue page");

    // The page embeds one schema.org ItemList with all upcoming events.
    const rows = await resilient(page, () => page.evaluate(() => {
      const found = [];
      for (const m of document.querySelectorAll('script[type="application/ld+json"]')) {
        try {
          const j = JSON.parse(m.textContent);
          if (j["@type"] !== "ItemList") continue;
          for (const it of j.itemListElement || []) {
            const e = it.item || {};
            if (!e.startDate) continue;
            found.push({ name: e.name, start: e.startDate, url: e.url });
          }
        } catch {}
      }
      return found;
    }), "reading ItemList JSON-LD");

    // Drop the past, dedupe, flag what the site doesn't have yet.
    const seen = new Set();
    const upcoming = [];
    for (const r of rows) {
      if (new Date(r.start) < Date.now()) continue;
      const key = `${norm(r.name || "")}|${r.start}`;
      if (seen.has(key)) continue;
      seen.add(key);
      upcoming.push({ ...r, isNew: !known.has(norm(r.name || "")) });
    }

    const fresh = upcoming.filter((r) => r.isNew);
    out(`\n== Spiti Art Bar: ${upcoming.length} upcoming on Mood, ${fresh.length} not yet on the site`);
    for (const r of upcoming) {
      out(`${r.isNew ? "  NEW " : "  seen"} ${r.start} — ${r.name}`);
      if (r.isNew && r.url) out(`        ${r.url}`);
    }
    out(`\ntotal new: ${fresh.length}`);
    return fresh.length;
  } finally {
    await browser.close();
  }
}

main()
  .then((fresh) => {
    fs.writeFileSync(REPORT, lines.join("\n") + "\n");
    console.log(lines.join("\n"));
    process.exit(fresh ? 1 : 0);
  })
  .catch((e) => {
    lines.push(`SPITI WATCH FAILED: ${e.message || e}`);
    fs.writeFileSync(REPORT, lines.join("\n") + "\n");
    console.error(lines.join("\n"));
    process.exit(2);
  });
