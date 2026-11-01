// Application shell: header, sidebar and admin tabs.
import { ADMIN_VIEWS, VIEW_GROUPS, VIEW_META } from "../constants.js";
import { brandMark, el, icon } from "../dom.js";
import { entityLabel } from "../labels.js";
import { defaultView, isAdmin, roleLabel, state, viewPath } from "../state.js";
import { runtime } from "../runtime.js";

export function searchPlaceholder(view) {
  switch (view) {
    case "catalog":
    case "admin-models":
      return "Search models";
    case "admin-providers":
      return "Search providers";
    case "requests":
      return "Search requests";
    case "admin-users":
      return "Search users";
    case "keys":
      return "Search API keys";
    default:
      return "Search models, providers, requests";
  }
}

export function visibleGroups() {
  return VIEW_GROUPS.map((group) => ({
    label: group.label,
    views: group.views.filter((view) => isAdmin() || ADMIN_VIEWS.indexOf(view) < 0),
  })).filter((group) => group.views.length);
}

export function initials(id) {
  const text = String(id || "?").trim();
  if (!text) return "?";
  const parts = text.split(/[\s._/-]+/).filter(Boolean);
  if (parts.length > 1) return (parts[0][0] + parts[1][0]).toUpperCase();
  return text.slice(0, 2).toUpperCase();
}

export function buildHeader(app) {
  const gateway = (state.session && state.session.gateway) || {};
  const user = (state.session && state.session.user) || {};
  const version = gateway.version ? "v" + gateway.version : "";

  const toggle = el(
    "button",
    {
      class: "icon-btn header-toggle",
      type: "button",
      title: "Toggle sidebar",
      "aria-label": "Toggle sidebar",
      "aria-expanded": "true",
      on: {
        click: () => {
          const collapsed = app.classList.toggle("sidebar-collapsed");
          toggle.setAttribute("aria-expanded", String(!collapsed));
        },
      },
    },
    [icon("menu")]
  );

  const search = el("input", {
    class: "input header-search",
    type: "search",
    placeholder: "Search models, providers, requests",
    "aria-label": "Search",
    autocomplete: "off",
    spellcheck: "false",
  });

  let pending = 0;
  search.addEventListener("input", () => {
    const term = search.value;
    window.clearTimeout(pending);
    pending = window.setTimeout(() => {
      if (state.refs && state.refs.applyFilter) state.refs.applyFilter(term);
    }, 90);
  });
  search.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      search.value = "";
      if (state.refs && state.refs.applyFilter) state.refs.applyFilter("");
      return;
    }
    if (event.key !== "Enter") return;
    event.preventDefault();
    if (state.refs && state.refs.applyFilter) {
      state.refs.applyFilter(search.value);
      return;
    }
    const term = search.value.trim();
    if (!term) return;
    state.requestFilter = term;
    const path = viewPath("requests");
    if (window.location.hash === "#/" + path) runtime.reload();
    else window.location.hash = "#/" + path;
  });

  function setGlobalSearch(value, placeholder) {
    search.value = value || "";
    if (placeholder) search.placeholder = placeholder;
  }

  const node = el("header", { class: "app-header" }, [
    el("div", { class: "header-left" }, [
      toggle,
      el("a", { class: "brand", href: "#/" + viewPath(defaultView()) }, [
        el("span", { class: "brand-mark", html: brandMark() }),
        el("span", { class: "brand-copy" }, [el("strong", { text: "LLM Proxy" })]),
        version ? el("span", { class: "version-pill", text: version }) : null,
      ]),
    ]),
    el("div", { class: "header-search-wrap" }, [icon("search"), search]),
    el("div", { class: "header-actions" }, [
      isAdmin()
        ? el("a", { class: "btn ghost small header-manage", href: "#/" + viewPath("admin-models") }, [
            icon("settings"),
            el("span", { text: "Manage" }),
          ])
        : null,
      el("span", { class: "header-status" }, [
        el("span", { class: "status-dot" }),
        el("span", { text: "Online" }),
      ]),
      el("a", { class: "user-chip", href: "#/" + viewPath("account") }, [
        el("span", { class: "avatar", text: initials(entityLabel(user)) }),
        el("span", { class: "user-meta" }, [
          el("span", { class: "user-name", text: entityLabel(user) }),
          el("span", { class: "user-role", text: roleLabel(user) }),
        ]),
      ]),
    ]),
  ]);

  return { node, search, setGlobalSearch };
}

export function buildSidebar() {
  const user = state.session.user || {};
  const nav = el(
    "nav",
    { class: "nav", "aria-label": "Console sections" },
    visibleGroups().map((group) =>
      el("div", { class: "nav-group" }, [
        group.label ? el("span", { class: "nav-group-label", text: group.label }) : null,
        ...group.views.map((view) =>
          el("a", { class: "nav-link", href: "#/" + viewPath(view), dataset: { view }, title: VIEW_META[view].title }, [
            icon(view),
            el("span", { class: "nav-text", text: VIEW_META[view].title }),
          ])
        ),
      ])
    )
  );

  return el("aside", { class: "sidebar" }, [
    nav,
    el("div", { class: "sidebar-spacer" }),
    el("div", { class: "sidebar-footer" }, [
      el("a", { class: "account-mini", href: "#/" + viewPath("account") }, [
        el("span", { class: "avatar", text: initials(entityLabel(user)) }),
        el("span", { class: "user-meta" }, [
          el("span", { class: "user-name", text: entityLabel(user) }),
          el("span", { class: "user-role", text: roleLabel(user) }),
        ]),
      ]),
      el(
        "button",
        { class: "btn ghost small", type: "button", on: { click: () => runtime.logout() } },
        [icon("logout"), el("span", { class: "nav-text", text: "Sign Out" })]
      ),
    ]),
  ]);
}

export const ADMIN_TAB_ICONS = {
  "admin-models": "models",
  "admin-providers": "providers",
  "admin-users": "users",
  "admin-settings": "settings",
};

export function adminTabs(active) {
  return el("nav", { class: "admin-tabs", "aria-label": "Administration" }, [
    ...ADMIN_VIEWS.map((view) =>
      el(
        "a",
        {
          class: "admin-tab" + (view === active ? " active" : ""),
          href: "#/" + viewPath(view),
          dataset: { view },
        },
        [icon(ADMIN_TAB_ICONS[view]), el("span", { text: VIEW_META[view].tab || VIEW_META[view].title })]
      )
    ),
  ]);
}

export function updateActiveNav() {
  document.querySelectorAll(".nav-link").forEach((link) => {
    const active = link.dataset.view === state.view;
    link.classList.toggle("active", active);
    if (active) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  });
}

// -------------------------------------------------------------- overview
