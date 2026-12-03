// Charta on the dashboards: chart data comes from data/ next to the page
// (/obec/{id}/{selection}/data/{chart}.json and .csv).
import { configure, renderAll, renderChart } from "/lib/charta/charts.js";

configure({
  dataDir: "data/",
  font: 'ui-monospace, "DejaVu Sans Mono", Menlo, monospace',
  colors: { ink: "#000", ink2: "#222", ink3: "#666", bg: "#fff" },
  // after the sources in a downloaded PNG (a logo to come)
  address: "Obce v kostce · obcevkostce.ceske-priority.cz",
});
renderAll();

// Charts of the text are drawn when first opened (a hidden figure has no width), then
// switched to the view the sentence is about: data-tab = position of the tab, data-facet.
window.showChart = async (el) => {
  if (!el || el.dataset.drawn) return;
  el.dataset.drawn = "1";
  await renderChart(el, el.dataset.lazyChart);
  const tab = +el.dataset.tab;
  if (tab > 0) el.querySelectorAll(".chart-switch .chart-tab")[tab]?.click();
  if (el.dataset.facet === "true") el.querySelector(".chart-facet-toggle")?.click();
};

// The text's charts all show next to it: draw each one in the view its sentence is about.
const textCharts = [...document.querySelectorAll(".text-charts [data-lazy-chart]")].map((el) => showChart(el).then(() => el));

// Word or PDF of the text: the page sends the PNGs of its charts (as drawn here, in the view each
// sentence is about), the server writes the document with each chart under its sentences, all at
// the end (grafy = "konec") or none ("zadne": nothing to draw).
window.exportDoc = async (format, grafy) => {
  const charts = [];
  for (const el of grafy === "zadne" ? [] : await Promise.all(textCharts)) { // one at a time: each export draws the chart off screen
    if (!el.chartPng) throw new Error(`export: chart ${el.dataset.lazyChart} was not drawn`); // never a document without its charts
    charts.push({ key: el.dataset.key, png: (await el.chartPng()).split(",")[1] });
  }
  const res = await fetch(`demografie.${format}${location.search}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ charts, grafy }),
  });
  if (!res.ok) throw new Error(`export: ${res.status}`);
  const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? `demografie.${format}`;
  const url = URL.createObjectURL(await res.blob());
  Object.assign(document.createElement("a"), { href: url, download: name }).click();
  setTimeout(() => URL.revokeObjectURL(url), 60000);
};
