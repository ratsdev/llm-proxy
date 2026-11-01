// DOM primitives shared by the console views.
import { ICONS } from "./constants.js";

export function el(tag, props, children) {
  const node = document.createElement(tag);
  if (props) {
    Object.entries(props).forEach(([key, value]) => {
      if (value === undefined || value === null) return;
      if (key === "class") node.className = value;
      else if (key === "text") node.textContent = String(value);
      else if (key === "html") node.innerHTML = value;
      else if (key === "on") {
        Object.entries(value).forEach(([event, handler]) => node.addEventListener(event, handler));
      } else if (key === "dataset") {
        Object.assign(node.dataset, value);
      } else if (key === "value" || key === "checked" || key === "disabled" || key === "selected") {
        node[key] = value;
      } else {
        node.setAttribute(key, String(value));
      }
    });
  }
  append(node, children);
  return node;
}

export function append(node, children) {
  if (children === undefined || children === null) return;
  const list = Array.isArray(children) ? children : [children];
  list.forEach((child) => {
    if (child === undefined || child === null || child === false) return;
    node.append(child instanceof Node ? child : document.createTextNode(String(child)));
  });
}

export function icon(name, extraClass) {
  return el("span", {
    class: "icon" + (extraClass ? " " + extraClass : ""),
    html: ICONS[name] || "",
    "aria-hidden": "true",
  });
}

export function brandMark() {
  return (
    '<svg viewBox="0 0 32 32" aria-hidden="true">' +
    '<rect x="1" y="1" width="30" height="30" rx="9" fill="url(#g)"/>' +
    '<path d="M9 21V11h4v7h6v3H9Z" fill="#fff"/>' +
    '<circle cx="23" cy="12" r="2.2" fill="#d9d2ff"/>' +
    '<defs><linearGradient id="g" x1="1" y1="1" x2="31" y2="31" gradientUnits="userSpaceOnUse">' +
    '<stop stop-color="#7c5cff"/><stop offset="1" stop-color="#22d3ee"/></linearGradient></defs>' +
    "</svg>"
  );
}

export async function copyText(value) {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(value);
      return true;
    } catch (_) {
      // Fall through to the selection-based fallback.
    }
  }
  const area = document.createElement("textarea");
  area.value = value;
  area.setAttribute("readonly", "");
  area.style.position = "fixed";
  area.style.top = "-1000px";
  area.style.opacity = "0";
  document.body.append(area);
  area.select();
  let copied = false;
  try {
    copied = document.execCommand("copy");
  } catch (_) {
    copied = false;
  }
  area.remove();
  return copied;
}

export async function copyValue(value, button, label) {
  const copied = await copyText(value);
  if (!copied) {
    showToast("Copy failed. Select the value and copy it manually.");
    return;
  }
  button.classList.add("copied");
  button.title = "Copied";
  button.setAttribute("aria-label", "Copied");
  button.replaceChildren(icon("check"));
  setTimeout(() => {
    button.classList.remove("copied");
    button.title = label;
    button.setAttribute("aria-label", label);
    button.replaceChildren(icon("copy"));
  }, 1400);
}

export function copyModelID(value, button) {
  return copyValue(value, button, "Copy model ID");
}

export function cardHeader(title, subtitle) {
  return el("div", { class: "card-head" }, [
    el("div", {}, [
      el("h2", { text: title }),
      subtitle ? el("p", { class: "card-sub", text: subtitle }) : null,
    ]),
  ]);
}

export function emptyState(title, detail) {
  return el("div", { class: "empty" }, [
    el("strong", { text: title }),
    detail ? el("p", { text: detail }) : null,
  ]);
}

export function loadingState() {
  return el("div", { class: "loading", role: "status" }, [
    el("span", { class: "spinner" }),
    el("span", { text: "Loading…" }),
  ]);
}

export function errorState(message, retry) {
  return el("div", { class: "empty error" }, [
    el("strong", { text: "Couldn't Load This Page" }),
    el("p", { text: message }),
    el("button", { class: "btn ghost", type: "button", text: "Try Again", on: { click: retry } }),
  ]);
}

// ------------------------------------------------------------ admin forms

export function addButton(label, onClick) {
  return el("button", { class: "btn primary small", type: "button", on: { click: onClick } }, [
    el("span", { text: "+ " + label }),
  ]);
}

export function metaCell(label, value) {
  return el("div", { class: "meta" }, [
    el("span", { class: "meta-label", text: label }),
    el("strong", { class: "meta-value", text: value }),
  ]);
}

export function chip(label, tone) {
  return el("span", { class: "chip" + (tone ? " " + tone : ""), text: label });
}

export function showToast(message) {
  const toast = el("div", { class: "toast", role: "status", text: message });
  document.body.append(toast);
  setTimeout(() => toast.remove(), 4200);
}
