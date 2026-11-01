// Model helpers shared by the administrator and member model views.
import { copyModelID, el, icon } from "./dom.js";
import { matchesQuery } from "./format.js";

export function matchesModel(model, term) {
  const parts = [
    model.id,
    model.name,
    ...(model.modalities || []),
    ...(model.output_modalities || []),
    model.reasoning ? "reasoning" : "",
    model.tools ? "tools" : "",
  ];
  const bindings = Array.isArray(model.providers) ? model.providers : [];
  bindings.forEach((provider) => {
    parts.push(provider.id, provider.name, provider.upstream_model, ...(provider.endpoints || []));
  });
  return matchesQuery(parts, term);
}

export function modelCopyButton(model) {
  const button = el(
    "button",
    {
      class: "copy-btn",
      type: "button",
      title: "Copy model ID",
      "aria-label": "Copy model ID",
      on: { click: () => copyModelID(model.id, button) },
    },
    [icon("copy")]
  );
  return button;
}
