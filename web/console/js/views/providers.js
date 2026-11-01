// Administrator provider view.
import { api } from "../api.js";
import { runtime } from "../runtime.js";
import { confirmDelete, openModal } from "../components/modal.js";
import { rowActions, searchableList } from "../components/table.js";
import { ENDPOINT_FORMATS } from "../constants.js";
import { addButton, el, showToast } from "../dom.js";
import { converterLabel, endpointLabel, entityLabel } from "../labels.js";
import { matchesQuery } from "../format.js";

export function providersView(data) {
  return searchableList({
    items: data.providers || [],
    filterKey: "providerFilter",
    placeholder: "Search providers",
    noun: "provider",
    match: matchesProvider,
    renderRow: providerRow,
    rowClass: "provider-row",
    columns: ["Provider", "Endpoints", "Upstream Models", "Retries", "Actions"],
    emptyTitle: "No Providers Available",
    emptyText: "Add an upstream provider to connect models to an API.",
    searchEmptyTitle: "No Providers Match Your Search",
    action: addButton("New Provider", () => editProvider(null)),
  });
}

// endpointEditor renders NewAPI-style channel rows. Every row shares the
// provider base URL and sets its own upstream path plus converter.

export function editProvider(provider) {
  const load = provider
    ? api("/providers/" + encodeURIComponent(provider.id)).then((payload) => payload.provider)
    : Promise.resolve({});
  load
    .then((detail) => {
      openModal(
        provider ? "Edit Provider" : "New Provider",
        "Connection, catalog, endpoints and routing for one upstream provider.",
        [
          {
            name: "id",
            label: "Provider ID",
            section: "Identity",
            sectionHint: "Stable identifier used by model bindings and the API.",
            value: detail.id,
            placeholder: "openai",
            required: true,
            disabled: Boolean(provider),
            help: provider ? "The provider ID cannot be changed; create a new provider instead." : undefined,
          },
          { name: "name", label: "Display Name", value: detail.name, placeholder: "OpenAI" },
          {
            name: "base_url",
            label: "Base URL",
            section: "Connection",
            sectionHint: "Every endpoint joins its path to this URL; query parameters on the base URL are kept.",
            value: detail.base_url,
            placeholder: "https://api.openai.com/v1",
            required: true,
            wide: true,
          },
          {
            name: "api_key",
            label: "API Key",
            type: "password",
            value: detail.api_key,
            autocomplete: "new-password",
            wide: true,
            help: "Sent as the upstream credential. Leave blank to keep the stored key on edit.",
          },
          {
            name: "upstream_models",
            label: "Upstream Models",
            section: "Upstream Catalog",
            sectionHint:
              "Model IDs this provider serves. Type a name and press Enter to add it; models bind to these IDs.",
            type: "tags",
            value: detail.upstream_models || [],
            placeholder: "gpt-4o",
            wide: true,
            help: "Enter or comma adds a model. Backspace removes the last label; × removes a specific one.",
          },
          {
            name: "endpoints",
            label: "Endpoints",
            section: "Endpoints",
            sectionHint:
              "One row per client protocol. Passthrough forwards the request unchanged; a converter translates requests, responses and streams. Paths default to the canonical upstream route.",
            type: "endpoints",
            wide: true,
            hideLabel: true,
            value: detail.endpoints || {},
          },
          {
            name: "max_retries",
            label: "Max Retries",
            section: "Advanced",
            sectionHint: "Retry policy, transport and extra headers applied to every upstream request.",
            grid: "three",
            type: "number",
            value: detail.max_retries ?? 2,
          },
          { name: "timeout", label: "Timeout (Seconds)", type: "number", value: detail.timeout, step: "0.1" },
          { name: "proxy", label: "Proxy URL", value: detail.proxy, placeholder: "socks5://127.0.0.1:1080" },
          {
            name: "headers",
            label: "Custom Headers (JSON)",
            type: "textarea",
            rows: 4,
            wide: true,
            value: JSON.stringify(detail.headers || {}, null, 2),
            help: "Merged into every upstream request. Configured headers can override defaults.",
          },
        ],
        async (values) => {
          let headers;
          try {
            headers = JSON.parse(values.headers || "{}");
          } catch (error) {
            throw new Error("Headers must be valid JSON.");
          }
          const body = {
            id: values.id.trim(),
            name: values.name.trim(),
            base_url: values.base_url.trim(),
            api_key: values.api_key,
            max_retries: values.max_retries,
            timeout: values.timeout,
            proxy: values.proxy.trim(),
            headers,
            endpoints: values.endpoints,
            upstream_models: values.upstream_models,
          };
          const path = provider ? "/providers/" + encodeURIComponent(provider.id) : "/providers";
          await api(path, { method: provider ? "PUT" : "POST", body });
          await runtime.reload();
        },
        "Save",
        { wide: true }
      );
    })
    .catch((error) => showToast(error.message));
}

export function deleteProvider(provider) {
  confirmDelete("provider", provider.id, async () => {
    await api("/providers/" + encodeURIComponent(provider.id), { method: "DELETE" });
    await runtime.reload();
  });
}

export function matchesProvider(provider, term) {
  const endpoints = provider.endpoints || {};
  const converters = Object.values(endpoints).map((endpoint) => endpoint.converter);
  const paths = Object.values(endpoints).map((endpoint) => endpoint.path);
  return matchesQuery(
    [
      provider.id,
      provider.name,
      provider.base_url,
      ...Object.keys(endpoints),
      ...converters,
      ...paths,
      ...(provider.upstream_models || []),
      ...(provider.models || []),
      ...Object.values(provider.model_names || {}),
    ],
    term
  );
}

// endpointField lists the shared base URL plus each endpoint's path and
// converter, so the upstream target stays identifiable.

export function endpointField(provider) {
  const endpoints = provider.endpoints || {};
  const configured = ENDPOINT_FORMATS.filter((format) => endpoints[format]);
  if (!configured.length) return el("span", { class: "list-value", text: "—" });
  return el(
    "span",
    { class: "list-urls" },
    configured.map((format) => {
      const endpoint = endpoints[format];
      const target = String(provider.base_url || "") + String(endpoint.path || "");
      const converter = endpoint.converter && endpoint.converter !== "none"
        ? " · " + converterLabel(endpoint.converter)
        : "";
      return el("span", { class: "url-endpoint" }, [
        el("span", { class: "url-protocol", text: endpointLabel(format) }),
        el("code", { class: "mono url-full", title: target, text: target }),
        converter ? el("span", { class: "list-sub", text: converter }) : null,
      ]);
    })
  );
}

export function providerRow(provider) {
  const upstreamModels = provider.upstream_models || [];
  const aliasNames = (provider.models || []).map((model) => (provider.model_names || {})[model] || model);
  return el("article", { class: "list-row provider-row" }, [
    el("div", { class: "list-identity" }, [
      el("div", { class: "list-title" }, [
        el("h3", { class: "provider-name", title: provider.id, text: entityLabel(provider) }),
      ]),
      el("div", { class: "list-sub-row" }, [
        el("span", { class: "list-sub mono", title: provider.id, text: provider.id }),
      ]),
    ]),
    el("div", { class: "list-field list-base-url" }, [
      el("span", { class: "list-label", text: "Endpoints" }),
      endpointField(provider),
    ]),
    el("div", { class: "list-field list-models" }, [
      el("span", { class: "list-label", text: "Upstream Models" }),
      el("span", {
        class: "list-value list-ellipsis",
        title: (upstreamModels.join(", ") || "—") + (aliasNames.length ? " · Aliases: " + aliasNames.join(", ") : ""),
        text: upstreamModels.join(", ") || "—",
      }),
    ]),
    el("div", { class: "list-field" }, [
      el("span", { class: "list-label", text: "Retries" }),
      el("span", { class: "list-value", text: String(Number(provider.max_retries) || 0) }),
    ]),
    el("div", { class: "list-field list-actions" }, [
      el("span", { class: "list-label", text: "Actions" }),
      rowActions(
        () => editProvider(provider),
        () => deleteProvider(provider)
      ),
    ]),
  ]);
}

// ----------------------------------------------------------------- users
