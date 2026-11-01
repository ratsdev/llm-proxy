// Request history view.
import { requestsTable } from "../components/table.js";
import { REQUEST_WINDOW } from "../constants.js";
import { el, icon } from "../dom.js";
import { isAdmin, state } from "../state.js";
import { plural, formatNumber, matchesQuery, compact } from "../format.js";

export function requestsView(data) {
  const records = data.records || [];
  const total = Number(data.total || 0);

  const search = el("input", {
    class: "input search",
    type: "search",
    placeholder: "Search requests",
    value: state.requestFilter,
    "aria-label": "Search requests",
  });
  const status = el(
    "select",
    {
      class: "select",
      "aria-label": "Filter by status",
      on: {
        change: () => {
          state.requestStatus = status.value;
          render();
        },
      },
    },
    [
      el("option", { value: "all", text: "All Statuses", selected: state.requestStatus === "all" }),
      el("option", { value: "success", text: "Successful", selected: state.requestStatus === "success" }),
      el("option", { value: "error", text: "Failed", selected: state.requestStatus === "error" }),
    ]
  );
  const note = el("span", { class: "toolbar-note", "aria-live": "polite" });
  const host = el("div");

  function render() {
    const term = state.requestFilter.trim().toLowerCase();
    const filtered = records.filter((record) => {
      if (state.requestStatus === "success" && Number(record.status) >= 400) return false;
      if (state.requestStatus === "error" && Number(record.status) < 400) return false;
      return matchesQuery(
        [
          record.request_id,
          record.model,
          record.model_name,
          record.provider,
          record.provider_name,
          record.upstream_model,
          record.status,
          record.inbound,
        ],
        term
      );
    });
    note.textContent =
      filtered.length === total
        ? formatNumber(filtered.length) + " " + plural(filtered.length, "request")
        : "Showing " + formatNumber(filtered.length) + " of " + formatNumber(total) + " requests";
    host.replaceChildren(
      requestsTable(filtered, {
        compact: false,
        showProvider: isAdmin(),
        emptyTitle: records.length === 0 ? "No Requests Yet" : "No Requests Match Your Filters",
        emptyText:
          records.length === 0
            ? "Requests made through the gateway will appear here."
            : "Try a different search term or status filter.",
      })
    );
  }

  let pending = 0;
  search.addEventListener("input", () => {
    state.requestFilter = search.value;
    if (state.refs && state.refs.setGlobalSearch) state.refs.setGlobalSearch(search.value, "Search requests");
    window.clearTimeout(pending);
    pending = window.setTimeout(render, 120);
  });
  render();

  if (state.refs) {
    state.refs.setGlobalSearch(state.requestFilter, "Search requests");
    state.refs.applyFilter = (term) => {
      state.requestFilter = term;
      search.value = term;
      render();
    };
  }

  return el("div", { class: "stack" }, [
    el("section", { class: "card" }, [
      el("div", { class: "toolbar card-toolbar" }, [
        el("div", { class: "search-wrap" }, [icon("search"), search]),
        status,
        note,
      ]),
      host,
    ]),
    el("p", {
      class: "footnote",
      text:
        "Only the latest " +
        formatNumber(REQUEST_WINDOW) +
        (isAdmin() ? " gateway requests" : " requests for your account") +
        " are shown. History resets when the gateway restarts.",
    }),
  ]);
}

// --------------------------------------------------------------- account
