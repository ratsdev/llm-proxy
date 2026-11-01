// Administrator model catalogue view.
import { api } from "../api.js";
import { runtime } from "../runtime.js";
import { confirmDelete, openModal } from "../components/modal.js";
import { rowActions, searchableList } from "../components/table.js";
import { addButton, chip, el, showToast } from "../dom.js";
import { entityLabel, modalityFlow, modalityOptions, routingLabel } from "../labels.js";
import { formatSize, splitList } from "../format.js";
import { matchesModel, modelCopyButton } from "../model.js";

export function modelsView(data) {
  return searchableList({
    items: data.models || [],
    filterKey: "modelFilter",
    placeholder: "Search models",
    noun: "model",
    match: matchesModel,
    renderRow: modelRow,
    rowClass: "model-row",
    columns: ["Model", "Modalities", "Capabilities", "Context", "Max Output", "Providers", "Actions"],
    emptyTitle: "No Models Available",
    emptyText: "Create a model alias and bind it to an upstream provider model.",
    searchEmptyTitle: "No Models Match Your Search",
    action: addButton("New Model", () => editModel(null)),
  });
}

export function editModel(model) {
  const detailPromise = model
    ? api("/models/" + encodeURIComponent(model.id)).then((payload) => payload.model)
    : Promise.resolve({});
  const providersPromise = api("/providers").then((payload) => payload.providers || []);
  Promise.all([detailPromise, providersPromise])
    .then(([detail, providers]) => {
      openModal(
        model ? "Edit Model" : "New Model",
        "Bind the public model ID to an upstream model and describe its capabilities.",
        [
          {
            name: "id",
            label: "Model ID",
            section: "Identity",
            sectionHint: "Public alias API clients call, plus the name shown across the console.",
            value: detail.id,
            placeholder: "gpt-4o",
            required: true,
            disabled: Boolean(model),
            help: model ? "The model ID cannot be changed; create a new model instead." : undefined,
          },
          {
            name: "name",
            label: "Display Name",
            value: detail.name,
            placeholder: "GPT-4o",
            help: "Console label only. API clients still use the model ID.",
          },
          {
            name: "context_length",
            label: "Context Length",
            section: "Limits",
            sectionHint: "Token budgets advertised to clients and the request timeout.",
            grid: "three",
            type: "number",
            value: detail.context_length,
          },
          { name: "max_output_length", label: "Max Output Tokens", type: "number", value: detail.max_output_length },
          { name: "timeout", label: "Timeout (Seconds)", type: "number", value: detail.timeout, step: "0.1" },
          {
            name: "modalities",
            label: "Input Modalities",
            section: "Capabilities",
            sectionHint: "Declare what this model accepts and which protocol features it supports.",
            type: "tokens",
            options: modalityOptions((detail.modalities || ["text"]).join(", ")),
            value: (detail.modalities || ["text"]).join(", "),
            wide: true,
          },
          {
            name: "output_modalities",
            label: "Output Modalities",
            type: "tokens",
            options: modalityOptions((detail.output_modalities || ["text"]).join(", ")),
            value: (detail.output_modalities || ["text"]).join(", "),
            wide: true,
          },
          {
            name: "reasoning",
            label: "Reasoning",
            type: "checkbox",
            value: Boolean(detail.reasoning),
            help: "Accepts reasoning controls.",
          },
          {
            name: "tools",
            label: "Tools",
            type: "checkbox",
            value: Boolean(detail.tools),
            help: "Accepts tool and function calling.",
          },
          {
            name: "routing",
            label: "Routing Strategy",
            section: "Provider Bindings",
            sectionHint:
              "Choose how a new conversation picks its first provider. Once an upstream serves a request, that conversation stays on it for later turns.",
            type: "select",
            value: detail.routing || "priority",
            options: [
              { value: "priority", label: "Priority — declared order, fail over to the next" },
              { value: "round_robin", label: "Round Robin — rotate new conversations" },
              { value: "random", label: "Random — shuffle new conversations" },
            ],
            wide: true,
            help: "Send x-session-id to guarantee affinity when clients do not resend a stable first message.",
          },
          {
            name: "providers",
            label: "Provider Bindings",
            section: "Provider Bindings",
            type: "bindings",
            wide: true,
            hideLabel: true,
            value: detail.providers || [],
            providers,
          },
        ],
        async (values) => {
          const body = {
            id: values.id.trim(),
            name: values.name.trim(),
            routing: values.routing,
            context_length: values.context_length,
            max_output_length: values.max_output_length,
            timeout: values.timeout,
            modalities: splitList(values.modalities),
            output_modalities: splitList(values.output_modalities),
            reasoning: values.reasoning,
            tools: values.tools,
            providers: values.providers,
          };
          const path = model ? "/models/" + encodeURIComponent(model.id) : "/models";
          await api(path, { method: model ? "PUT" : "POST", body });
          await runtime.reload();
        },
        "Save",
        { wide: true }
      );
    })
    .catch((error) => showToast(error.message));
}

export function deleteModel(model) {
  confirmDelete("model", model.id, async () => {
    await api("/models/" + encodeURIComponent(model.id), { method: "DELETE" });
    await runtime.reload();
  });
}

export function modelRow(model) {
  const providers = model.providers || [];
  const name = entityLabel(model);
  const providerNames = providers.map(entityLabel).join(", ");
  const capabilities = [];
  if (model.reasoning) capabilities.push(chip("Reasoning"));
  if (model.tools) capabilities.push(chip("Tools"));
  return el("article", { class: "list-row model-row" }, [
    el("div", { class: "list-identity" }, [
      el("div", { class: "list-title" }, [
        el("h3", { class: "model-name", title: name, text: name }),
        modelCopyButton(model),
      ]),
      name !== model.id ? el("span", { class: "list-sub mono", title: model.id, text: model.id }) : null,
    ]),
    el("div", { class: "list-field list-modalities" }, [
      el("span", { class: "list-label", text: "Modalities" }),
      modalityFlow(model.modalities, model.output_modalities),
    ]),
    el("div", { class: "list-field list-capabilities" }, [
      el("span", { class: "list-label", text: "Capabilities" }),
      capabilities.length
        ? el("span", { class: "row-chips" }, capabilities)
        : el("span", { class: "list-value", text: "—" }),
    ]),
    el("div", { class: "list-field" }, [
      el("span", { class: "list-label", text: "Context" }),
      el("span", { class: "list-value", text: model.context_length ? formatSize(model.context_length) : "—" }),
    ]),
    el("div", { class: "list-field" }, [
      el("span", { class: "list-label", text: "Max Output" }),
      el("span", { class: "list-value", text: model.max_output_length ? formatSize(model.max_output_length) : "—" }),
    ]),
    el("div", { class: "list-field list-providers" }, [
      el("span", { class: "list-label", text: "Providers" }),
      el("span", {
        class: "list-value list-ellipsis",
        title: providerNames || "—",
        text: providerNames || "—",
      }),
      el("span", {
        class: "list-sub",
        title: "First-provider strategy for a new conversation",
        text: routingLabel(model.routing) + " routing",
      }),
    ]),
    el("div", { class: "list-field list-actions" }, [
      el("span", { class: "list-label", text: "Actions" }),
      rowActions(
        () => editModel(model),
        () => deleteModel(model)
      ),
    ]),
  ]);
}

// ------------------------------------------------------------- providers
