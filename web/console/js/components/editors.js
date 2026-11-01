// Reusable row editors shared by the model and provider forms.

import { el, icon } from "../dom.js";
import { converterOptions, defaultEndpointPath, endpointLabel, entityLabel } from "../labels.js";
import { ENDPOINT_FORMATS } from "../constants.js";

export function bindingEditor(bindings, providers) {
  const rowsNode = el("div", { class: "binding-rows" });
  const rows = [];
  const add = el("button", {
    class: "btn ghost small editor-add binding-add",
    type: "button",
    text: "+ Add Binding",
  });

  function upstreamModels(providerID) {
    const provider = providers.find((item) => item.id === providerID);
    return (provider && provider.upstream_models) || [];
  }

  function syncOrder() {
    rows.forEach((row, index) => {
      row.up.disabled = index === 0;
      row.down.disabled = index === rows.length - 1;
    });
  }

  function move(entry, delta) {
    const index = rows.indexOf(entry);
    const target = index + delta;
    if (index < 0 || target < 0 || target >= rows.length) return;
    rows.splice(index, 1);
    rows.splice(target, 0, entry);
    rowsNode.replaceChildren(...rows.map((row) => row.row));
    syncOrder();
  }

  function addRow(binding) {
    const current = binding || {};
    const options = providers.map((provider) =>
      el("option", {
        value: provider.id,
        text: entityLabel(provider) + (provider.name ? " (" + provider.id + ")" : ""),
        selected: provider.id === current.provider_id,
      })
    );
    if (!providers.length) {
      options.push(el("option", { value: "", text: "No Providers Configured" }));
    }
    if (current.provider_id && !providers.some((provider) => provider.id === current.provider_id)) {
      options.push(el("option", { value: current.provider_id, text: current.provider_id, selected: true }));
    }
    const select = el("select", { class: "input" }, options);
    if (current.provider_id) select.value = current.provider_id;

    const modelCell = el("div", { class: "binding-model-cell" });

    function renderModel(value, keepMissing) {
      const models = upstreamModels(select.value);
      let control;
      if (models.length) {
        const choices = models.slice();
        if (keepMissing && value && !choices.includes(value)) choices.push(value);
        control = el(
          "select",
          { class: "input mono" },
          choices.map((model) =>
            el("option", {
              value: model,
              text: model === value && !models.includes(model) ? model + " (not in catalog)" : model,
            })
          )
        );
        control.value = value && choices.includes(value) ? value : models[0];
      } else {
        control = el("input", {
          class: "input mono",
          type: "text",
          placeholder: "No catalog — type a model ID",
          autocomplete: "off",
          spellcheck: "false",
        });
        control.value = value || "";
      }
      modelCell.replaceChildren(control);
    }

    renderModel(current.upstream_model || "", true);

    const retry = el("input", {
      class: "input",
      type: "number",
      step: "0.1",
      min: "0",
      placeholder: "default",
      "aria-label": "Max retry after seconds",
    });
    retry.value =
      current.max_retry_after === undefined || current.max_retry_after === null
        ? ""
        : String(current.max_retry_after);

    const up = el("button", {
      class: "icon-btn binding-move",
      type: "button",
      "aria-label": "Move binding up",
      title: "Move up",
      text: "↑",
    });
    const down = el("button", {
      class: "icon-btn binding-move",
      type: "button",
      "aria-label": "Move binding down",
      title: "Move down",
      text: "↓",
    });
    const order = el("div", { class: "binding-order" }, [up, down]);
    const remove = el("button", {
      class: "icon-btn editor-remove binding-remove",
      type: "button",
      "aria-label": "Remove binding",
      text: "×",
    });

    const row = el("div", { class: "editor-row binding-row" }, [
      order,
      el("label", { class: "editor-cell binding-cell" }, [
        el("span", { class: "field-label editor-label", text: "Provider" }),
        select,
      ]),
      el("label", { class: "editor-cell binding-cell binding-model" }, [
        el("span", { class: "field-label editor-label", text: "Upstream Model" }),
        modelCell,
      ]),
      el("label", { class: "editor-cell binding-cell binding-retry" }, [
        el("span", { class: "field-label editor-label", text: "Retry After (s)" }),
        retry,
      ]),
      remove,
    ]);

    select.addEventListener("change", () => {
      const previous = modelCell.querySelector("input, select");
      const value = previous ? previous.value : "";
      const models = upstreamModels(select.value);
      renderModel(models.includes(value) ? value : "", false);
    });
    up.addEventListener("click", () => move(entry, -1));
    down.addEventListener("click", () => move(entry, 1));
    remove.addEventListener("click", () => {
      const index = rows.indexOf(entry);
      if (index >= 0) rows.splice(index, 1);
      row.remove();
      syncOrder();
    });

    const entry = { select, modelCell, retry, row, up, down };
    rows.push(entry);
    rowsNode.append(row);
    syncOrder();
  }

  if (bindings.length) {
    bindings.forEach((binding) => addRow(binding));
  } else {
    addRow();
  }
  add.addEventListener("click", () => addRow());

  return {
    node: el("div", { class: "editor binding-editor" }, [
      el("div", { class: "editor-head binding-head" }, [
        el("span", { class: "binding-head-order", text: "↕", title: "Order" }),
        el("span", { text: "Provider" }),
        el("span", { text: "Upstream Model" }),
        el("span", { text: "Retry After (s)" }),
        el("span", { class: "editor-head-end" }),
      ]),
      rowsNode,
      el("div", { class: "editor-foot" }, [add]),
    ]),
    read() {
      if (!rows.length) throw new Error("Add at least one provider binding.");
      const seen = new Set();
      return rows.map((row) => {
        const providerID = row.select.value;
        const modelControl = row.modelCell.querySelector("input, select");
        const upstreamModel = modelControl ? modelControl.value.trim() : "";
        if (!providerID) throw new Error("Choose a provider for every binding.");
        if (!upstreamModel) throw new Error("Choose an upstream model for every binding.");
        const key = providerID + "\u0000" + upstreamModel;
        if (seen.has(key)) {
          throw new Error("Each upstream model can only be bound once per provider.");
        }
        seen.add(key);
        const binding = { provider_id: providerID, upstream_model: upstreamModel };
        const retry = row.retry.value.trim();
        if (retry !== "") binding.max_retry_after = Number(retry);
        return binding;
      });
    },
  };
}

export function endpointEditor(configured) {
  const rowsNode = el("div", { class: "endpoint-rows" });
  const rows = [];
  const add = el("button", {
    class: "btn ghost small editor-add endpoint-add",
    type: "button",
    text: "+ Add Endpoint",
  });

  function usedTypes() {
    return new Set(rows.map((row) => row.select.value));
  }

  function syncOptions() {
    const used = usedTypes();
    rows.forEach((row) => {
      Array.from(row.select.options).forEach((option) => {
        option.disabled = option.value !== row.select.value && used.has(option.value);
      });
    });
    add.disabled = rows.length >= ENDPOINT_FORMATS.length;
  }

  function fillConverters(select, format, selected) {
    select.replaceChildren(
      ...converterOptions(format).map((option) =>
        el("option", { value: option.value, text: option.label })
      )
    );
    const valid = Array.from(select.options).some((option) => option.value === selected);
    select.value = valid ? selected : "none";
  }

  function addRow(type, endpoint) {
    const initial =
      type || ENDPOINT_FORMATS.find((format) => !usedTypes().has(format)) || ENDPOINT_FORMATS[0];
    const select = el(
      "select",
      { class: "input" },
      ENDPOINT_FORMATS.map((format) => el("option", { value: format, text: endpointLabel(format) }))
    );
    select.value = initial;
    const converter = el("select", { class: "input" });
    fillConverters(converter, initial, (endpoint && endpoint.converter) || "none");
    const path = el("input", {
      class: "input mono",
      placeholder: defaultEndpointPath(initial),
      spellcheck: "false",
    });
    path.value = (endpoint && endpoint.path) || "";
    const remove = el("button", {
      class: "icon-btn editor-remove endpoint-remove",
      type: "button",
      "aria-label": "Remove endpoint",
      text: "×",
    });
    const row = el("div", { class: "editor-row endpoint-row" }, [
      el("label", { class: "editor-cell endpoint-cell" }, [
        el("span", { class: "field-label editor-label", text: "Endpoint" }),
        select,
      ]),
      el("label", { class: "editor-cell endpoint-cell" }, [
        el("span", { class: "field-label editor-label", text: "Converter" }),
        converter,
      ]),
      el("label", { class: "editor-cell endpoint-cell" }, [
        el("span", { class: "field-label editor-label", text: "Upstream Path (Optional)" }),
        path,
      ]),
      remove,
    ]);
    const entry = { select, converter, path, row };
    let previousType = initial;
    select.addEventListener("change", () => {
      // The old path may belong to the previous endpoint type; reset a blank
      // or default path so the new type uses its own default instead.
      const current = path.value.trim();
      if (!current || current === defaultEndpointPath(previousType)) path.value = "";
      path.placeholder = defaultEndpointPath(select.value);
      fillConverters(converter, select.value, converter.value);
      syncOptions();
      previousType = select.value;
    });
    remove.addEventListener("click", () => {
      const index = rows.indexOf(entry);
      if (index >= 0) rows.splice(index, 1);
      row.remove();
      syncOptions();
    });
    rows.push(entry);
    rowsNode.append(row);
    syncOptions();
  }

  const configuredTypes = ENDPOINT_FORMATS.filter((format) => configured && configured[format]);
  if (configuredTypes.length) {
    configuredTypes.forEach((format) => addRow(format, configured[format]));
  } else {
    addRow();
  }
  add.addEventListener("click", () => addRow());

  return {
    node: el("div", { class: "editor endpoint-editor" }, [
      el("div", { class: "editor-head endpoint-head" }, [
        el("span", { text: "Endpoint" }),
        el("span", { text: "Converter" }),
        el("span", { text: "Upstream Path (Optional)" }),
        el("span", { class: "editor-head-end" }),
      ]),
      rowsNode,
      el("div", { class: "editor-foot" }, [add]),
    ]),
    read() {
      if (!rows.length) throw new Error("Add at least one endpoint.");
      const result = {};
      rows.forEach((row) => {
        const type = row.select.value;
        if (result[type]) throw new Error("Each endpoint type can be configured only once.");
        const endpoint = { converter: row.converter.value };
        const path = row.path.value.trim();
        if (path) endpoint.path = path;
        result[type] = endpoint;
      });
      return result;
    },
  };
}

