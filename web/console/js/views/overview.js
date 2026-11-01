// Overview dashboard view.
import { requestsTable } from "../components/table.js";
import { ENDPOINT_FORMATS } from "../constants.js";
import { append, cardHeader, chip, el, emptyState, metaCell } from "../dom.js";
import { endpointLabel } from "../labels.js";
import { isAdmin, viewPath } from "../state.js";
import { plural, formatNumber, compact, formatLatency, formatRate, formatDate, formatClock, formatUptime } from "../format.js";

export function overviewView(data) {
  const gateway = data.gateway || {};
  const summary = data.summary || {};
  const counts = data.counts || {};
  const history = data.history || {};
  const requests = Number(summary.requests || 0);
  const requestsDetail = history.full
    ? "Within the last " + formatNumber(history.capacity) + (isAdmin() ? " gateway requests" : " requests")
    : isAdmin()
      ? "Since gateway start"
      : "Your requests since gateway start";
  const heroMeta = [
    metaCell("Uptime", formatUptime(gateway.uptime_seconds)),
    metaCell("Models", formatNumber(counts.models)),
  ];
  if (isAdmin()) heroMeta.push(metaCell("Providers", formatNumber(counts.providers)));
  heroMeta.push(metaCell("Started", formatDate(gateway.started_at)));

  const hero = el("section", { class: "card hero" }, [
    el("div", { class: "hero-main" }, [
      el("div", { class: "hero-status" }, [el("span", { class: "status-dot" }), el("span", { text: "Online" })]),
      el("h2", { text: "Gateway Is Running" }),
      el("p", {
        class: "hero-version",
        text: gateway.version
          ? "LLM Proxy v" + gateway.version + " is accepting requests across every configured protocol."
          : "LLM Proxy is accepting requests across every configured protocol.",
      }),
      el(
        "div",
        { class: "hero-endpoints" },
        ENDPOINT_FORMATS.map((format) => chip(endpointLabel(format), "endpoint"))
      ),
    ]),
    el("div", { class: "hero-meta" }, heroMeta),
  ]);

  const metrics = el("section", { class: "metrics" }, [
    metricCard("Requests", formatNumber(requests), requestsDetail),
    metricCard(
      "Success Rate",
      requests ? Number(summary.success_rate || 0).toFixed(1) + "%" : "—",
      requests
        ? formatNumber(summary.errors) + " " + plural(summary.errors, "failure", "failures")
        : "No requests yet",
      requests ? (Number(summary.errors) > 0 ? "bad" : "good") : ""
    ),
    metricCard(
      "Tokens",
      compact(summary.total_tokens),
      compact(summary.input_tokens) + " input · " + compact(summary.output_tokens) + " output"
    ),
    metricCard(
      "Avg TTFT",
      formatLatency(summary.avg_ttft_ms),
      "Time to first token"
    ),
    metricCard("Output Speed", formatRate(summary.avg_output_tps), "Tokens per second"),
  ]);

  const activity = el("section", { class: "card" }, [
    cardHeader("Request Volume", "Requests per hour over the last 24 hours"),
    activityChart(data.series || []),
  ]);

  const modelTraffic = isAdmin()
    ? el("section", { class: "grid two" }, [
        breakdownCard("Top Models", data.by_model || [], "Model activity will appear here.", "Model"),
        breakdownCard("Top Providers", data.by_provider || [], "Provider activity will appear here.", "Provider"),
      ])
    : breakdownCard("Top Models", data.by_model || [], "Model activity will appear here.", "Model");

  const recent = el("section", { class: "card" }, [
    el("div", { class: "card-head" }, [
      el("div", {}, [
        el("h2", { text: "Recent Requests" }),
        el("p", { class: "card-sub", text: "Latest requests for your account" }),
      ]),
      el("a", { class: "link", href: "#/" + viewPath("requests"), text: "View All" }),
    ]),
    requestsTable(data.recent || [], { compact: true, showProvider: isAdmin() }),
  ]);

  return el("div", { class: "stack" }, [hero, metrics, activity, modelTraffic, recent]);
}

export function metricCard(label, value, detail, tone) {
  return el("div", { class: "card metric" + (tone ? " " + tone : "") }, [
    el("span", { class: "metric-label", text: label }),
    el("strong", { class: "metric-value", text: value }),
    el("span", { class: "metric-detail", text: detail || "" }),
  ]);
}

export function activityChart(series) {
  const total = series.reduce((sum, bucket) => sum + Number(bucket.requests || 0), 0);
  if (!series.length || total === 0) {
    return emptyState(
      "No Requests in the Last 24 Hours",
      "Volume will appear here as soon as your account starts making requests."
    );
  }
  const peak = Math.max(...series.map((bucket) => Number(bucket.requests || 0)));
  const max = Math.max(1, peak);
  const bars = el("div", { class: "chart-bars" });
  series.forEach((bucket) => {
    const requests = Number(bucket.requests || 0);
    const height = requests ? Math.max(6, Math.round((requests / max) * 100)) : 2;
    const bar = el("div", {
      class: "chart-bar" + (requests ? "" : " idle"),
      title:
        formatDate(bucket.start) +
        " · " +
        formatNumber(requests) +
        " requests" +
        (Number(bucket.errors || 0) ? " · " + formatNumber(bucket.errors) + " errors" : "") +
        " · " +
        compact(bucket.total_tokens) +
        " tokens",
    });
    bar.style.height = height + "%";
    bars.append(el("div", { class: "chart-col" }, [bar]));
  });

  const labels = el(
    "div",
    { class: "chart-labels" },
    series.map((bucket, index) =>
      el("span", { text: index % 6 === 0 || index === series.length - 1 ? formatClock(bucket.start) : "" })
    )
  );

  return el("div", { class: "chart" }, [
    el("div", { class: "chart-plot" }, [bars]),
    labels,
    el("div", { class: "chart-foot" }, [
      el("span", { text: "Peak: " + formatNumber(peak) + " requests/hour" }),
      el("span", { text: "Local time" }),
    ]),
  ]);
}

export function breakdownCard(title, rows, emptyText, nameColumn) {
  const body = rows.length
    ? el(
        "div",
        { class: "table-wrap" },
        el("table", { class: "table compact" }, [
          el(
            "thead",
            {},
            el("tr", {}, [
              el("th", { text: nameColumn || "Name" }),
              el("th", { text: "Requests" }),
              el("th", { text: "Tokens" }),
              el("th", { text: "TTFT" }),
              el("th", { text: "Tok/s" }),
            ])
          ),
          el(
            "tbody",
            {},
            rows.slice(0, 8).map((row) =>
              el("tr", {}, [
                el("td", {}, el("span", { class: "mono ellipsis", title: row.name, text: row.name })),
                el("td", { text: formatNumber(row.requests) }),
                el("td", { text: compact(row.total_tokens) }),
                el("td", { text: formatLatency(row.avg_ttft_ms) }),
                el("td", { text: formatRate(row.avg_output_tps) }),
              ])
            )
          ),
        ])
      )
    : emptyState("No Activity Yet", emptyText);

  return el("section", { class: "card" }, [cardHeader(title, ""), body]);
}

// ---------------------------------------------------------------- tables
