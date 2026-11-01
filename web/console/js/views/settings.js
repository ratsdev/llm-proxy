// Administrator registration settings view.
import { api } from "../api.js";
import { modelAccessEditor } from "../components/fields.js";
import { cardHeader, el, showToast } from "../dom.js";

export function settingsView(data, modelsPayload) {
  const settings = data.settings || {};
  const choices = (modelsPayload.models || []).map((model) => ({
    id: String(model.id),
    name: String(model.name || ""),
  }));
  const access = modelAccessEditor({ value: settings.default_allowed_models || [], models: choices });

  const toggle = el("input", { type: "checkbox", class: "checkbox" });
  toggle.id = "settings-self-registration";
  toggle.checked = Boolean(settings.self_registration);
  const error = el("p", { class: "form-error", role: "alert", text: "" });
  const submit = el("button", { class: "btn primary", type: "submit", text: "Save Settings" });

  const form = el("form", { class: "form-grid" }, [
    el("label", { class: "form-field toggle-field wide", for: toggle.id }, [
      toggle,
      el("span", { class: "toggle-copy" }, [
        el("span", { class: "toggle-title", text: "Allow Self-Registration" }),
        el("span", {
          class: "field-help",
          text: "Visitors can create their own member account from the sign-in screen. The first administrator is always created through registration.",
        }),
      ]),
    ]),
    el("div", { class: "form-field wide" }, [
      el("span", { class: "field-label", text: "Default Model Access" }),
      access,
      el("span", {
        class: "field-help",
        text: "Model permissions assigned to every account created through self-registration. Used when the switch above is enabled.",
      }),
    ]),
    el("div", { class: "form-field wide" }, [submit]),
    el("div", { class: "form-field wide" }, [error]),
  ]);

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    error.textContent = "";
    submit.disabled = true;
    submit.textContent = "Saving…";
    try {
      await api("/settings", {
        method: "PUT",
        body: {
          self_registration: toggle.checked,
          default_allowed_models: access.__read(),
        },
      });
      showToast("Registration settings saved.");
    } catch (failure) {
      error.textContent = failure.message;
    } finally {
      submit.disabled = false;
      submit.textContent = "Save Settings";
    }
  });

  return el("div", { class: "stack" }, [
    el("section", { class: "card" }, [
      cardHeader("Registration", "Control who can create a console account and what those accounts can use."),
      form,
    ]),
  ]);
}

// ------------------------------------------------------------ API keys
