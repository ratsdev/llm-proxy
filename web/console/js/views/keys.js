// Self-service API-key view.
import { api } from "../api.js";
import { confirmDelete, openModal } from "../components/modal.js";
import { runtime } from "../runtime.js";
import { searchableList } from "../components/table.js";
import { addButton, cardHeader, chip, copyValue, el, icon, showToast } from "../dom.js";
import { endpointLabel } from "../labels.js";
import { matchesQuery, formatDate } from "../format.js";

export function matchesKey(key, term) {
  return matchesQuery([key.id, key.name, key.key, key.created_at, key.disabled ? "disabled" : ""], term);
}

export function keyRow(key) {
  const disabled = Boolean(key.disabled);
  const copy = el(
    "button",
    {
      class: "copy-btn",
      type: "button",
      title: "Copy API key",
      "aria-label": "Copy API key",
      on: { click: () => copyValue(key.key, copy, "Copy API key") },
    },
    [icon("copy")]
  );
  return el("article", { class: "list-row key-row" + (disabled ? " is-disabled" : "") }, [
    el("div", { class: "list-identity" }, [
      el("div", { class: "list-title" }, [
        el("h3", { class: "model-name", text: key.name || "API Key" }),
        disabled ? chip("Disabled", "warn") : null,
      ]),
      el("span", { class: "list-sub mono", text: key.id }),
    ]),
    el("div", { class: "key-value" }, [
      el("code", { class: "mono key-secret", title: key.key, text: key.key }),
      copy,
    ]),
    el("div", { class: "list-field" }, [
      el("span", { class: "list-label", text: "Created" }),
      el("span", { class: "list-value", text: formatDate(key.created_at) }),
    ]),
    el("div", { class: "list-field list-actions" }, [
      el("span", { class: "list-label", text: "Actions" }),
      el("div", { class: "row-actions" }, [
        el("button", {
          class: "btn ghost small",
          type: "button",
          text: disabled ? "Enable" : "Disable",
          on: { click: () => toggleKey(key) },
        }),
        el("button", {
          class: "btn ghost small danger",
          type: "button",
          text: "Delete",
          on: { click: () => deleteKey(key) },
        }),
      ]),
    ]),
  ]);
}

export function apiEndpointCard() {
  const root = window.location.origin + "/api";
  const rows = [
    { label: endpointLabel("chat_completions"), value: root + "/v1/chat/completions" },
    { label: endpointLabel("responses"), value: root + "/v1/responses" },
    { label: endpointLabel("messages"), value: root + "/v1/messages" },
  ];
  return el("section", { class: "card" }, [
    cardHeader("API Endpoints", "Authenticate with one of the keys below."),
    el(
      "div",
      { class: "list-urls" },
      rows.map((row) => {
        const copy = el(
          "button",
          {
            class: "copy-btn",
            type: "button",
            title: "Copy " + row.label,
            "aria-label": "Copy " + row.label,
          },
          [icon("copy")]
        );
        copy.addEventListener("click", () => copyValue(row.value, copy, "Copy " + row.label));
        return el("span", { class: "url-endpoint" }, [
          el("span", { class: "url-protocol", text: row.label }),
          el("code", { class: "mono url-full", title: row.value, text: row.value }),
          copy,
        ]);
      })
    ),
  ]);
}

export function keysView(data) {
  return el("div", { class: "stack" }, [
    apiEndpointCard(),
    searchableList({
      items: data.keys || [],
      filterKey: "keyFilter",
      placeholder: "Search API keys",
      noun: "API Key",
      match: matchesKey,
      renderRow: keyRow,
      rowClass: "key-row",
      columns: ["Name", "Key", "Created", "Actions"],
      emptyTitle: "No API Keys Yet",
      emptyText: "Create a key and send it as Authorization: Bearer <key> or x-api-key.",
      searchEmptyTitle: "No API Keys Match Your Search",
      action: addButton("New Key", () => createKey()),
    }),
  ]);
}

export function createKey() {
  openModal(
    "New API Key",
    "Name the key so you can recognize which client uses it.",
    [{ name: "name", label: "Key Name", placeholder: "Laptop", required: true }],
    async (values) => {
      await api("/keys", { method: "POST", body: { name: values.name.trim() } });
      await runtime.reload();
      showToast("API key created.");
    }
  );
}

export function deleteKey(key) {
  confirmDelete("API key", key.name || "API key", async () => {
    await api("/keys/" + encodeURIComponent(key.id), { method: "DELETE" });
    await runtime.reload();
  });
}

// toggleKey suspends or restores a key. Disabling is reversible, so it takes
// effect immediately instead of asking for the delete confirmation.

export async function toggleKey(key) {
  const disabled = !key.disabled;
  try {
    await api("/keys/" + encodeURIComponent(key.id), { method: "PUT", body: { disabled } });
    await runtime.reload();
    showToast(disabled ? "API key disabled." : "API key enabled.");
  } catch (failure) {
    showToast(failure.message);
  }
}

// -------------------------------------------------------------- requests
