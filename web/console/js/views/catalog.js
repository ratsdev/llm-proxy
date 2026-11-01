// Member-facing model catalogue view.
import { chip, el, emptyState, icon } from "../dom.js";
import { entityLabel, modalityFlow } from "../labels.js";
import { isAdmin, state } from "../state.js";
import { matchesModel, modelCopyButton } from "../model.js";
import { formatNumber, countLabel, formatSize } from "../format.js";

export function catalogView(data) {
  const items = data.models || [];
  const search = el("input", {
    class: "input search",
    type: "search",
    placeholder: "Search models",
    value: state.catalogFilter,
    "aria-label": "Search models",
  });
  const note = el("span", { class: "toolbar-note", "aria-live": "polite" });
  const host = el("div");

  function render() {
    const term = state.catalogFilter.trim().toLowerCase();
    const filtered = items.filter((model) => matchesModel(model, term));
    note.textContent = countLabel(filtered.length, items.length, "model");
    if (!filtered.length) {
      host.replaceChildren(
        items.length
          ? emptyState("No Models Match Your Search", "Try a different search term.")
          : emptyState(
              "No Models Available",
              isAdmin()
                ? "Create a model alias and bind it to an upstream provider model."
                : "Your account doesn't have access to any models yet. Ask an administrator to grant access."
            )
      );
      return;
    }
    host.replaceChildren(el("div", { class: "model-grid" }, filtered.map(catalogCard)));
  }

  search.addEventListener("input", () => {
    state.catalogFilter = search.value;
    if (state.refs && state.refs.setGlobalSearch) state.refs.setGlobalSearch(search.value, "Search models");
    render();
  });
  render();

  if (state.refs) {
    state.refs.setGlobalSearch(state.catalogFilter, "Search models");
    state.refs.applyFilter = (term) => {
      state.catalogFilter = term;
      search.value = term;
      render();
    };
  }

  return el("div", { class: "stack" }, [
    el("div", { class: "toolbar" }, [
      el("div", { class: "search-wrap" }, [icon("search"), search]),
      note,
    ]),
    host,
  ]);
}

export function catalogCard(model) {
  const capabilities = [];
  if (model.reasoning) capabilities.push(chip("Reasoning"));
  if (model.tools) capabilities.push(chip("Tools"));
  const routes = Number(model.providers || 0);
  const name = entityLabel(model);
  return el("article", { class: "card model-card" }, [
    el("div", { class: "model-card-head" }, [
      el("div", { class: "model-card-title" }, [
        el("h3", { class: "model-name", title: name, text: name }),
        modelCopyButton(model),
      ]),
      chip("Available", "good"),
    ]),
    el("span", { class: "list-sub mono", title: model.id, text: model.id }),
    el("div", { class: "model-card-block" }, [
      el("span", { class: "model-card-label", text: "Modalities" }),
      modalityFlow(model.modalities, model.output_modalities),
    ]),
    el("div", { class: "model-card-block" }, [
      el("span", { class: "model-card-label", text: "Capabilities" }),
      capabilities.length
        ? el("span", { class: "row-chips" }, capabilities)
        : el("span", { class: "muted", text: "Standard Text" }),
    ]),
    el("dl", { class: "model-card-stats" }, [
      el("div", { class: "model-card-stat" }, [
        el("dt", { text: "Context" }),
        el("dd", { text: model.context_length ? formatSize(model.context_length) : "—" }),
      ]),
      el("div", { class: "model-card-stat" }, [
        el("dt", { text: "Max Output" }),
        el("dd", { text: model.max_output_length ? formatSize(model.max_output_length) : "—" }),
      ]),
      el("div", { class: "model-card-stat" }, [
        el("dt", { text: "Routes" }),
        el("dd", { text: routes ? formatNumber(routes) : "—" }),
      ]),
    ]),
  ]);
}

// bindingEditor maps a public model alias onto upstream models. The upstream
// model is chosen from the selected provider's catalog. Providers without a
// catalog fall back to a free-text field so they can be bound before their
// catalog is filled in.
