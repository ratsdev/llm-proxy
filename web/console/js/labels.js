// Human-readable labels for protocols, converters and modalities.
import { chip, el } from "./dom.js";
import { CONVERTERS } from "./state.js";
import { titleCase, splitList } from "./format.js";

export function endpointLabel(value) {
  switch (value) {
    case "chat_completions":
      return "OpenAI Chat";
    case "responses":
      return "OpenAI Responses";
    case "messages":
      return "Claude Messages";
    case "none":
      return "None";
    case "":
    case undefined:
    case null:
      return "—";
    default:
      return titleCase(value);
  }
}

export function converterLabel(value) {
  if (!value || value === "none") return "None (Passthrough)";
  const found = CONVERTERS.find((item) => item.id === value);
  return found ? found.label : titleCase(value);
}

export function converterOptions(format) {
  const options = [{ value: "none", label: "None (Passthrough)" }];
  CONVERTERS.filter((item) => item.from === format).forEach((item) => {
    options.push({ value: item.id, label: item.label || converterLabel(item.id) });
  });
  return options;
}

export function defaultEndpointPath(value) {
  switch (value) {
    case "chat_completions":
      return "/chat/completions";
    case "responses":
      return "/responses";
    case "messages":
      return "/v1/messages";
    default:
      return "";
  }
}

export function entityLabel(entity) {
  return (entity && entity.name) || (entity && entity.id) || "unknown";
}

export function routingLabel(value) {
  switch (value) {
    case "round_robin":
      return "Round Robin";
    case "random":
      return "Random";
    default:
      return "Priority";
  }
}



export function modalityLabel(value) {
  switch (value) {
    case "text":
      return "Text";
    case "image":
      return "Image";
    case "video":
      return "Video";
    case "audio":
      return "Audio";
    default:
      return titleCase(value);
  }
}

// modalityOptions keeps the editor's token list in sync with the model's
// current values, including any custom modality an upstream may report.

export function modalityOptions(value) {
  const base = ["text", "image", "audio", "video"];
  const extra = splitList(String(value || ""))
    .map((item) => item.toLowerCase())
    .filter((item) => item && base.indexOf(item) < 0);
  return base.concat(extra).map((item) => ({ value: item, label: modalityLabel(item) }));
}

// modalityFlow renders the "input → output" modality pair used by model rows
// and cards, mirroring the OpenRouter listing style.

export function modalityFlow(modalities, outputModalities) {
  const inputs = modalities && modalities.length ? modalities : ["text"];
  const outputs = outputModalities && outputModalities.length ? outputModalities : ["text"];
  return el("span", { class: "modality-flow" }, [
    el(
      "span",
      { class: "row-chips" },
      inputs.map((item) => chip(modalityLabel(item)))
    ),
    el("span", { class: "modality-arrow", "aria-hidden": "true", text: "→" }),
    el(
      "span",
      { class: "row-chips" },
      outputs.map((item) => chip(modalityLabel(item), "subtle"))
    ),
  ]);
}
