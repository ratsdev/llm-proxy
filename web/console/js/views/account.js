// Account and password view.
import { api } from "../api.js";
import { initials } from "../components/layout.js";
import { cardHeader, el, icon, metaCell, showToast } from "../dom.js";
import { entityLabel } from "../labels.js";
import { runtime } from "../runtime.js";
import { roleLabel, state } from "../state.js";
import { formatDate } from "../format.js";

export function accountView() {
  const user = state.session.user || {};
  const gateway = state.session.gateway || {};

  return el("div", { class: "stack" }, [
    el("section", { class: "card account-card" }, [
      el("div", { class: "account-head" }, [
        el("span", { class: "avatar xlarge", text: initials(entityLabel(user)) }),
        el("div", {}, [
          el("h2", { text: entityLabel(user) }),
          el("p", { class: "muted", text: roleLabel(user) }),
        ]),
        el("button", { class: "btn ghost", type: "button", on: { click: () => runtime.logout() } }, [
          icon("logout"),
          el("span", { text: "Sign Out" }),
        ]),
      ]),
      el("div", { class: "meta-grid" }, [
        metaCell("Session Expires", formatDate(state.session.expires_at)),
        metaCell("Gateway Version", gateway.version ? "v" + gateway.version : "—"),
      ]),
    ]),
    passwordCard(),
  ]);
}

export function passwordCard() {
  const current = el("input", { class: "input", type: "password", autocomplete: "current-password" });
  const next = el("input", { class: "input", type: "password", autocomplete: "new-password" });
  const confirm = el("input", { class: "input", type: "password", autocomplete: "new-password" });
  const error = el("p", { class: "form-error", role: "alert", text: "" });
  const submit = el("button", { class: "btn primary", type: "submit", text: "Update Password" });
  const form = el("form", { class: "form-grid" }, [
    el("div", { class: "form-field" }, [el("label", { class: "field-label", text: "Current Password" }), current]),
    el("div", { class: "form-field" }, [el("label", { class: "field-label", text: "New Password" }), next]),
    el("div", { class: "form-field" }, [el("label", { class: "field-label", text: "Confirm New Password" }), confirm]),
    el("div", { class: "form-field wide" }, [submit]),
    el("div", { class: "form-field wide" }, [error]),
  ]);
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    error.textContent = "";
    if (next.value.length < 8) {
      error.textContent = "The new password must be at least 8 characters.";
      return;
    }
    if (next.value !== confirm.value) {
      error.textContent = "The new passwords don't match.";
      return;
    }
    submit.disabled = true;
    try {
      await api("/auth/password", {
        method: "POST",
        body: { current_password: current.value, new_password: next.value },
      });
      current.value = "";
      next.value = "";
      confirm.value = "";
      showToast("Password updated.");
    } catch (failure) {
      error.textContent = failure.message;
    } finally {
      submit.disabled = false;
    }
  });
  return el("section", { class: "card" }, [
    cardHeader("Password", "Changing the password signs out every other session for this account."),
    form,
  ]);
}
