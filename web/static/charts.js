// Charta on the dashboards: chart data comes from data/ next to the page
// (/obec/{id}/{selection}/data/{chart}.json and .csv).
import { configure, renderAll, renderChart } from "/lib/charta/charts.js";

configure({
  dataDir: "data/",
  font: 'ui-monospace, "DejaVu Sans Mono", Menlo, monospace',
  colors: { ink: "#000", ink2: "#222", ink3: "#666", bg: "#fff" },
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
