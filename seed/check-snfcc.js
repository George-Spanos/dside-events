#!/usr/bin/env node
// check-snfcc.js — watch the Stavros Niarchos Foundation Cultural Center
// (SNFCC / ΚΠΙΣΝ) for new events, alongside check-venues.py.
//
// snfcc.org is a WordPress site behind an Akamai bot gate: plain HTTP
// clients get 403 (TLS fingerprinting), so this uses puppeteer-core with
// the Chrome for Testing binary that omp keeps under ~/.omp/puppeteer.
// The WP REST API (`/wp-json/wp/v2/event`) lists events ordered by
// modification date, and every event page carries a schema.org `Event`
// JSON-LD block with the real startDate — the REST record itself has no
// date fields. So: take events modified since the last look, open each
// page, read the JSON-LD, keep what is still upcoming, and diff the titles
// against production plus the committed seed/*.tsv files. Exit 1 means
// there is something new to curate.
//
// Runs from the dside-venue-watch systemd user timer (same schedule as
// check-venues.py, staggered so both don't open the browser at once).

import fs from "node:fs";
import path from "node:path";
import puppeteer from "puppeteer-core";

const REPO = path.join(import.meta.dir, "..");
const REPORT = path.join(REPO, "seed", "snfcc-watch-report.txt");
// Machine-readable snapshot the auto-publisher pushes to production.
const DRAFT = path.join(REPO, "seed", "drafts", "auto", "snfcc.tsv");
const TSV_HEADER = ["title", "date", "time", "venue", "price", "tags", "description",
  "label1", "url1", "label2", "url2", "label3", "url3", "until", "weekdays"];
const STATE = path.join(import.meta.dir, ".snfcc-watch-state"); // last run timestamp
const PROD_URL = "https://events.dside.studio";
const SNFCC = "https://www.snfcc.org";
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

const cell = (v) => String(v ?? "").replace(/[\t\r\n]+/g, " ").trim();

// "2026-12-01 20:30:00" or "2026-12-01T20:30:00+02:00" → { date, time:"HH:MM" }.
function dateTimeParts(s) {
  const m = String(s || "").match(/(\d{4}-\d{2}-\d{2})(?:[T ](\d{2}):(\d{2}))?/);
  return m ? { date: m[1], time: m[2] ? `${m[2]}:${m[3]}` : "" } : { date: "", time: "" };
}

// JSON-LD offers can be an object or an array; price may be absent.
function offerPrice(offers) {
  const o = Array.isArray(offers) ? offers[0] : offers;
  if (!o || typeof o !== "object") return "";
  const p = o.price ?? o.lowPrice;
  if (p === undefined || p === null || p === "") return "";
  return cell(o.priceCurrency ? `${p} ${o.priceCurrency}` : String(p));
}

// One row per calendar day of a (possibly multi-day) event, capped at 14.
function eventDates(startDate, endDate) {
  const start = dateTimeParts(startDate).date;
  const end = dateTimeParts(endDate).date;
  if (!start) return [];
  if (!end || end <= start) return [start];
  const days = [];
  // A range listing may have started days ago (season runs Nov→Jan): the
  // draft covers only the days still ahead, never the past ones.
  const today = new Date().toISOString().slice(0, 10);
  const first = start < today ? today : start;
  const last = new Date(`${end}T00:00:00Z`);
  for (let d = new Date(`${first}T00:00:00Z`); d <= last && days.length < 14; d = new Date(d.getTime() + 864e5)) {
    days.push(d.toISOString().slice(0, 10));
  }
  return days;
}

// Full regenerated snapshot: header comments + one row per upcoming show.
function writeDraft(source, file, rows) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const head = [`# auto-source: ${source}`,
                `# generated: ${new Date().toISOString()}`,
                `# ${TSV_HEADER.join("\t")}`];
  fs.writeFileSync(file, [...head, ...rows.map((r) => r.map(cell).join("\t"))].join("\n") + "\n");
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Akamai intermittently serves an HTML error page instead of the answer.
// Retry a few times with backoff before giving up on the whole run.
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

  // Product scope filter. dside events lists concerts, theater, film and
  // exhibitions (PROJECT.md; the Tag enum is exactly those four). SNFCC's
  // archive also lists sports classes, fitness, tours, volunteering drives,
  // workshops and wellness — out of scope; auto-publishing them would turn
  // the site into an activities board. Blacklisting keywords lost a race
  // with the venue's imagination (workshop names dodge every pattern), so
  // this is an ALLOWLIST: a listing must look like a concert / theater /
  // film / exhibition to be auto-posted. Anything else stays for the human
  // curators, who can post it by hand if it ever fits.
  // Regex lives OUTSIDE page.evaluate (a closure cannot see outer scopes).
  const IN_SCOPE = new RegExp(
    "jazz|concert|μουσική|μουσικ|τζαζ|orchestra|orchī|quartet|quintet|trio|duo|"
    + "band|sings|swing|blues|rock|trib|tribute|"
    + "θέατρο|theater|theatre|παράσταση|σκηνή|"
    + "ταινία|ταινίας|film|κινηματογρ|σινεμά|προβολή|screening|"
    + "έκθεση|εκθεση|exhibition|εγκαίνια|εγκαίνια|συλλογή|"
    + "φεστιβάλ|festival|όπερα|opera|συμφωνητικ|symphon|"
    + "αφιέρωμα|tribute to| live | live$|^live", "i");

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
  out(`snfcc watch ${new Date().toISOString().slice(0, 16)} UTC`,
      `${known.size} titles known (prod + seed/*.tsv)`);

  const since = fs.existsSync(STATE)
    ? new Date(fs.readFileSync(STATE, "utf8").trim())
    : new Date(Date.now() - 14 * 864e5);
  out(`events modified since ${since.toISOString().slice(0, 10)}`);

  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: true,
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
  });
  const page = await browser.newPage();
  await page.setUserAgent(UA);
  try {
    // Land once; after that everything is same-origin fetches, cheap and JSON.
    await resilient(page,
      () => page.goto(`${SNFCC}/en`, { waitUntil: "domcontentloaded", timeout: 90000 }),
      "landing on snfcc.org");

    // Modified-descending REST pages until we pass the watermark.
    let recent = [];
    for (let paged = 1; paged <= 5; paged++) {
      const recs = await resilient(page, () => page.evaluate(async (p) => {
        const r = await fetch(`/wp-json/wp/v2/event?per_page=100&orderby=modified&order=desc&_fields=id,link,title,modified&paged=${p}`);
        const j = await r.json();
        if (!Array.isArray(j)) throw new Error("REST returned " + JSON.stringify(j).slice(0, 80));
        return j;
      }, paged), `REST page ${paged}`);
      recent.push(...recs);
      if (recs.length < 100) break;
    }
    // The draft must be a FULL snapshot of every upcoming event, so the
    // auto-publisher can diff it against production; the modified-since
    // filter would starve it (events already listed before the watermark
    // would never be re-fetched or published). The watermark still governs
    // the REPORT (what to tell the curator about) and the page-fetch budget:
    // touched events first, then every unvisited upcoming event.
    recent = recent.filter((r) => new Date(r.modified) > since);
    // Each event exists once per language translation with the same link.
    const touched = [...new Map(recent.map((r) => [r.link, r])).values()];
    out(`${touched.length} event(s) touched since then on snfcc.org (${recent.length} records)`);

    // Full upcoming list for the draft: the REST API's meta_query/meta_key
    // filters 403/400 behind the site's edge cache, so scan the /events
    // archive instead — it is the venue's own "what's on" page (single page,
    // upcoming only, ~44 links). Touched events (from the modified-since
    // scan) are merged in; each unique link's JSON-LD is fetched once below.
    const upcomingLinks = new Set(touched.map((t) => t.link));
    // /events 302s to /ekdiloseis (the Greek archive); read its final URL.
    const archiveLinks = await resilient(page, () => page.evaluate(async () => {
      const r = await fetch("/events", { headers: { "Accept": "text/html" } });
      const t = await r.text();
      return [...new Set([...t.matchAll(/href="(https?:\/\/www\.snfcc\.org\/event\/[^"]+)"/g)].map(m => m[1]))];
    }), "reading /events archive links");
    for (const link of archiveLinks) {
      if (!upcomingLinks.has(link)) {
        upcomingLinks.add(link);
        touched.push({ link });
      }
    }
    const unique = [...new Map(touched.map((r) => [r.link, r])).values()];

    const rows = [];
    const seenRow = new Set();
    for (const ev of unique) {
      // Each event page's JSON-LD carries the real startDate/endDate.
      // NOTE: everything referenced here must be INSIDE the closure —
      // page.evaluate stringifies this function and runs it in the page
      // context, so outer-scope helpers (offerPrice, norm) do not exist
      // there. An exception thrown inside would be swallowed by the bare
      // catch below and silently empty every event. Keep it primitive.
      const events = await resilient(page, () => page.evaluate(async (url) => {
        const html = await fetch(url).then((r) => r.text());
        const found = [];
        for (const m of html.matchAll(/<script type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/g)) {
          try {
            const j = JSON.parse(m[1]);
            for (const n of j["@graph"] || [j]) {
              if (n["@type"] === "Event" || (Array.isArray(n["@type"]) && n["@type"].includes("Event"))) {
                const o = Array.isArray(n.offers) ? n.offers[0] : n.offers;
                const pv = o && (o.price ?? o.lowPrice);
                const price = (pv === undefined || pv === null || pv === "") ? ""
                  : (o.priceCurrency ? `${pv} ${o.priceCurrency}` : String(pv));
                found.push({ name: n.name, start: n.startDate, end: n.endDate,
                             description: n.description, price,
                             offers: n.offers?.url || n.url });
              }
            }
          } catch (e) { found.push({ parseError: String(e).slice(0, 80) }); }
        }
        return found;
      }, ev.link), `JSON-LD for ${ev.link}`);
      for (const e of events) {
        if (e.parseError || !e.name || !IN_SCOPE.test(e.name)) continue;
        // Skip only when the whole listing is over: a range listing
        // (start passed, end in the future — the Christmas season, open-air
        // installations) is still live and must reach the draft. The date
        // expansion in eventDates() below then pins the remaining days.
        if (!e.start) continue;
        const startPast = new Date(e.start.replace(" ", "T")) < Date.now();
        const endFuture = e.end && new Date(e.end.replace(" ", "T")) >= Date.now();
        if (startPast && !endFuture) continue;
        // One JSON-LD block per language on the page; same (name, start) repeats.
        const key = `${norm(e.name || "")}|${e.start}`;
        if (seenRow.has(key)) continue;
        seenRow.add(key);
        rows.push({ ...e, page: ev.link, isNew: !known.has(norm(e.name || "")) });
      }
    }

    const fresh = rows.filter((r) => r.isNew);
    out(`\n== Stavros Niarchos Foundation Cultural Center (SNFCC): ${rows.length} upcoming, ${fresh.length} not yet on the site`);
    for (const r of rows) {
      out(`${r.isNew ? "  NEW " : "  seen"} ${r.start} – ${r.end || "?"} — ${r.name}`);
      if (r.isNew) out(`        ${r.page}`);
    }
    out(`\ntotal new: ${fresh.length}`);

    const draft = [];
    const seenDraft = new Set();
    for (const r of rows) {
      const { time } = dateTimeParts(r.start);
      for (const day of eventDates(r.start, r.end)) {
        const row = [cell(r.name), day, time,
          "Stavros Niarchos Foundation Cultural Center (SNFCC)",
          cell(r.price), "concert", cell(r.description),
          "Event page (SNFCC)", cell(r.offers || r.page),
          "", "", "", "", "", ""];
        const key = row.join("\t");
        if (seenDraft.has(key)) continue;
        seenDraft.add(key);
        draft.push(row);
      }
    }
    writeDraft("snfcc", DRAFT, draft);

    fs.writeFileSync(STATE, new Date().toISOString());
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
    lines.push(`SNFCC WATCH FAILED: ${e.message || e}`);
    fs.writeFileSync(REPORT, lines.join("\n") + "\n");
    console.error(lines.join("\n"));
    process.exit(2);
  });
