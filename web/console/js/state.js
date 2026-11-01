// Console session state and navigation helpers.
import { ADMIN_VIEWS, FALLBACK_CONVERTERS, VIEW_META, VIEW_PATHS } from "./constants.js";

export let CONVERTERS = FALLBACK_CONVERTERS.slice();

export const state = {
  session: null,
  view: "overview",
  refs: null,
  catalogFilter: "",
  modelFilter: "",
  providerFilter: "",
  requestFilter: "",
  requestStatus: "all",
  userFilter: "",
  keyFilter: "",
};

// ---------------------------------------------------------------- helpers

export function isAdmin() {
  return Boolean(state.session && state.session.user && state.session.user.is_admin);
}

export function roleLabel(user) {
  return user && user.is_admin ? "Administrator" : "Member";
}

export function defaultView() {
  return isAdmin() ? "overview" : "catalog";
}

export function viewPath(view) {
  return (VIEW_META[view] && VIEW_META[view].path) || view;
}

export function currentView() {
  const hash = window.location.hash.replace(/^#\/?/, "").split("?")[0].replace(/\/+$/, "");
  const view = VIEW_PATHS[hash] || defaultView();
  if (!isAdmin() && ADMIN_VIEWS.indexOf(view) >= 0) return defaultView();
  return view;
}

export function applySession(session) {
  state.session = session;
  const gateway = (session && session.gateway) || {};
  if (Array.isArray(gateway.converters) && gateway.converters.length) {
    CONVERTERS = gateway.converters;
  }
}

// ------------------------------------------------------------------ boot
