// Console entry point: boots the session, builds the shell and routes hashes.

import { api } from "./api.js";
import { ADMIN_VIEWS, REQUEST_WINDOW, VIEW_META } from "./constants.js";
import { errorState, el, icon, loadingState } from "./dom.js";
import { boot, showLogin, showRegister } from "./components/auth.js";
import { adminTabs, buildHeader, buildSidebar, searchPlaceholder, updateActiveNav } from "./components/layout.js";
import { currentView, state, viewPath } from "./state.js";
import { runtime } from "./runtime.js";
import { catalogView } from "./views/catalog.js";
import { keysView } from "./views/keys.js";
import { modelsView } from "./views/models.js";
import { accountView } from "./views/account.js";
import { overviewView } from "./views/overview.js";
import { providersView } from "./views/providers.js";
import { requestsView } from "./views/requests.js";
import { settingsView } from "./views/settings.js";
import { usersView } from "./views/users.js";

const VIEW_LOADERS = {
  overview: () => api("/overview").then(overviewView),
  catalog: () => api("/catalog").then(catalogView),
  "admin-models": () => api("/models").then(modelsView),
  "admin-providers": () => api("/providers").then(providersView),
  "admin-users": () => api("/users").then(usersView),
  "admin-settings": () =>
    Promise.all([api("/settings"), api("/models")]).then(([settings, models]) => settingsView(settings, models)),
  requests: () => api("/requests?limit=" + REQUEST_WINDOW).then(requestsView),
  keys: () => api("/keys").then(keysView),
  account: () => Promise.resolve(accountView()),
};

function startApp() {
  const app = document.getElementById("app");
  app.className = "app";
  app.replaceChildren();

  const content = el("div", { class: "content" });
  const pageTitle = el("h1", { class: "page-title" });
  const pageSub = el("p", { class: "page-sub" });
  const refreshButton = el(
    "button",
    {
      class: "icon-btn",
      type: "button",
      title: "Refresh",
      "aria-label": "Refresh",
      on: { click: () => loadCurrent(true) },
    },
    [icon("refresh")]
  );

  const header = buildHeader(app);
  const main = el("main", { class: "main" }, [
    el("header", { class: "topbar" }, [
      el("div", { class: "page-head" }, [pageTitle, pageSub]),
      el("div", { class: "topbar-actions" }, [refreshButton]),
    ]),
    content,
  ]);

  app.append(
    el("div", { class: "layout" }, [
      header.node,
      el("div", { class: "layout-body" }, [buildSidebar(), main]),
    ])
  );
  state.refs = {
    content,
    pageTitle,
    pageSub,
    refreshButton,
    globalSearch: header.search,
    setGlobalSearch: header.setGlobalSearch,
    applyFilter: null,
  };
  loadCurrent(false);
}

function onRouteChange() {
  if (!state.refs) return;
  window.scrollTo(0, 0);
  loadCurrent(false);
}

async function logout() {
  try {
    await api("/auth/logout", { method: "POST" });
  } catch (_) {
    // The cookie is cleared locally even if the request failed.
  }
  state.session = null;
  window.history.replaceState(null, "", window.location.pathname + window.location.search);
  showLogin("");
}

async function loadCurrent(manual) {
  if (!state.refs) return;
  const view = currentView();
  const path = viewPath(view);
  const rawHash = window.location.hash.replace(/^#\/?/, "").split("?")[0];
  if (rawHash && rawHash !== path) {
    window.history.replaceState(null, "", window.location.pathname + window.location.search + "#/" + path);
  }
  state.view = view;
  const meta = VIEW_META[view];
  state.refs.pageTitle.textContent = meta.title;
  state.refs.pageSub.textContent = meta.subtitle;
  state.refs.applyFilter = null;
  if (state.refs.setGlobalSearch) {
    state.refs.setGlobalSearch("", searchPlaceholder(view));
  }
  updateActiveNav();

  if (manual) state.refs.refreshButton.classList.add("spinning");
  state.refs.content.replaceChildren(loadingState());

  try {
    const node = await VIEW_LOADERS[view]();
    if (currentView() !== view) return;
    state.refs.content.replaceChildren(
      ADMIN_VIEWS.indexOf(view) >= 0 ? el("div", { class: "stack" }, [adminTabs(view), node]) : node
    );
  } catch (error) {
    // Keep the stack visible while the console is in its own module graph;
    // the error state alone makes a missing import very hard to diagnose.
    console.error(error);
    // Only a missing or expired session sends the user back to the login
    // screen. A 403 is an in-page permission error (for example, an API-key
    // session opening an administrator endpoint) and must not clear it.
    if (error.status === 401) {
      state.session = null;
      if (error.code === "registration_required") showRegister(error.message, true);
      else showLogin(error.message);
      return;
    }
    if (currentView() !== view) return;
    state.refs.content.replaceChildren(errorState(error.message, () => loadCurrent(true)));
  } finally {
    if (state.refs) state.refs.refreshButton.classList.remove("spinning");
  }
}

runtime.reload = () => loadCurrent(true);
runtime.logout = logout;

window.addEventListener("hashchange", onRouteChange);
boot(startApp);
