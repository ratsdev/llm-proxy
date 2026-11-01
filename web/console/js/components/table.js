// Shared tables and searchable lists.
import { ICONS } from "../constants.js";
import { chip, el, emptyState, icon } from "../dom.js";
import { endpointLabel } from "../labels.js";
import { state } from "../state.js";
import { formatNumber, countLabel, compact, formatDuration, formatRate, formatTTFT, outputRate, formatDate, timeAgo } from "../format.js";

export function requestsTable(records, options) {
  const settings = options || {};
  const compactMode = settings.compact;
  const showProvider = settings.showProvider !== false;
  if (!records.length) {
    return emptyState(
      settings.emptyTitle || "No Requests Yet",
      settings.emptyText || "Requests made through the gateway will appear here."
    );
  }
  const columns = compactMode
    ? ["Time", "Model", ...(showProvider ? ["Provider"] : []), "Status", "Duration", "TTFT", "Tok/s", "Tokens"]
    : [
        "Time",
        "Request ID",
        "Model",
        ...(showProvider ? ["Provider"] : []),
        "Endpoint",
        "Status",
        "Duration",
        "TTFT",
        "Tok/s",
        "Tokens",
      ];

  const rows = records.map((record) => {
    const cells = [];
    cells.push(
      el("td", { class: "nowrap" }, [
        el("span", { title: formatDate(record.time), text: timeAgo(record.time) }),
      ])
    );
    if (!compactMode) {
      cells.push(
        el("td", {}, [
          el("code", {
            class: "mono request-id",
            title: record.request_id,
            text: record.request_id || "—",
          }),
        ])
      );
    }
    cells.push(
      el("td", {}, el("span", { class: "mono ellipsis", title: record.model, text: record.model_name || record.model || "—" }))
    );
    if (showProvider) {
      cells.push(
        el("td", {}, [
          el("span", {
            class: "mono ellipsis",
            title: "Provider: " + (record.provider || "—") + (record.upstream_model ? " · Upstream: " + record.upstream_model : ""),
            text: record.provider_name || record.provider || "—",
          }),
        ])
      );
    }
    if (!compactMode) {
      cells.push(
        el("td", {}, [
          el("span", { class: "row-chips" }, [
            chip(endpointLabel(record.inbound), "endpoint"),
            record.stream
              ? el("span", { class: "stream-chip", title: "Streaming response", html: ICONS.stream })
              : null,
            record.upstream && record.upstream !== record.inbound
              ? chip("→ " + endpointLabel(record.upstream), "subtle")
              : null,
          ]),
        ])
      );
    }
    cells.push(el("td", {}, statusBadge(record.status)));
    cells.push(el("td", { class: "nowrap", text: formatDuration(record.duration_ms) }));
    cells.push(el("td", { class: "nowrap", text: formatTTFT(record) }));
    cells.push(el("td", { class: "nowrap", text: formatRate(outputRate(record)) }));
    cells.push(
      el("td", {
        class: "nowrap",
        title: formatNumber(record.input_tokens) + " input · " + formatNumber(record.output_tokens) + " output",
        text: compact(record.total_tokens),
      })
    );
    return el("tr", {}, cells);
  });

  return el(
    "div",
    { class: "table-wrap" },
    el("table", { class: "table" }, [
      el("thead", {}, el("tr", {}, columns.map((column) => el("th", { text: column })))),
      el("tbody", {}, rows),
    ])
  );
}

export function statusBadge(status) {
  const code = Number(status || 0);
  let tone = "warn";
  if (code < 300) tone = "good";
  else if (code >= 500) tone = "bad";
  return el("span", { class: "status status-" + tone, text: String(code || "—") });
}

// ---------------------------------------------------------------- models

export function searchableList(options) {
  const search = el("input", {
    class: "input search",
    type: "search",
    placeholder: options.placeholder,
    value: state[options.filterKey],
    "aria-label": options.placeholder,
  });
  const note = el("span", { class: "toolbar-note", "aria-live": "polite" });
  const host = el("div");

  function render() {
    const term = state[options.filterKey].trim().toLowerCase();
    const filtered = options.items.filter((item) => options.match(item, term));
    note.textContent = countLabel(filtered.length, options.items.length, options.noun);
    if (!filtered.length) {
      host.replaceChildren(
        options.items.length === 0
          ? emptyState(options.emptyTitle, options.emptyText)
          : emptyState(options.searchEmptyTitle, "Try a different search term.")
      );
      return;
    }
    host.replaceChildren(
      el("div", { class: "list" }, [
        el(
          "div",
          { class: "list-head " + options.rowClass },
          options.columns.map((column) => el("span", { text: column }))
        ),
        ...filtered.map(options.renderRow),
      ])
    );
  }

  search.addEventListener("input", () => {
    state[options.filterKey] = search.value;
    if (state.refs && state.refs.setGlobalSearch) state.refs.setGlobalSearch(search.value, options.placeholder);
    render();
  });
  render();

  if (state.refs) {
    state.refs.setGlobalSearch(state[options.filterKey], options.placeholder);
    state.refs.applyFilter = (term) => {
      state[options.filterKey] = term;
      search.value = term;
      render();
    };
  }

  return el("div", { class: "stack" }, [
    el("div", { class: "toolbar" }, [
      el("div", { class: "search-wrap" }, [icon("search"), search]),
      note,
      options.action ? el("div", { class: "toolbar-actions" }, [options.action]) : null,
    ]),
    host,
  ]);
}

export function rowActions(edit, remove) {
  return el("div", { class: "row-actions" }, [
    el("button", { class: "btn ghost small", type: "button", text: "Edit", on: { click: edit } }),
    el("button", { class: "btn ghost small danger", type: "button", text: "Delete", on: { click: remove } }),
  ]);
}
