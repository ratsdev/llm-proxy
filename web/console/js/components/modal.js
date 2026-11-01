// Modal and confirmation dialogs.
import { collect, fieldControl } from "../components/fields.js";
import { append, el } from "../dom.js";
import { titleCase } from "../format.js";

export function openModal(title, subtitle, fields, onSubmit, submitLabel, options) {
  const settings = options || {};
  const error = el("p", { class: "form-error modal-error", role: "alert", text: "" });
  const form = el("form", { class: "modal-form" });
  const body = el("div", { class: "modal-body" });
  const controls = {};

  let sectionKey = null;
  let sectionGrid = null;

  fields.forEach((field) => {
    const startsSection = field.section !== undefined;
    if (!sectionGrid || (startsSection && field.section !== sectionKey)) {
      const section = el("section", { class: "form-section" });
      if (field.section) {
        section.append(
          el("div", { class: "form-section-head" }, [
            el("h3", { text: field.section }),
            field.sectionHint ? el("p", { text: field.sectionHint }) : null,
          ])
        );
      }
      sectionGrid = el("div", { class: "form-grid" + (field.grid ? " " + field.grid : "") });
      section.append(sectionGrid);
      body.append(section);
      sectionKey = field.section || "";
    }

    const control = fieldControl(field);
    controls[field.name] = control;
    const focusTarget = control.__input || control;
    focusTarget.id = "f-" + field.name;

    if (field.type === "checkbox") {
      sectionGrid.append(
        el("label", { class: "form-field toggle-field" + (field.wide ? " wide" : ""), for: focusTarget.id }, [
          control,
          el("span", { class: "toggle-copy" }, [
            el("span", { class: "toggle-title", text: field.label }),
            field.help ? el("span", { class: "field-help", text: field.help }) : null,
          ]),
        ])
      );
      return;
    }

    sectionGrid.append(
      el("div", { class: "form-field" + (field.wide ? " wide" : "") }, [
        el("label", {
          class: "field-label" + (field.hideLabel ? " sr-only" : ""),
          text: field.label,
          for: focusTarget.id,
        }),
        control,
        field.help ? el("span", { class: "field-help", text: field.help }) : null,
      ])
    );
  });

  const submit = el("button", {
    class: "btn primary" + (settings.danger ? " danger" : ""),
    type: "submit",
    text: submitLabel || "Save",
  });
  const cancel = el("button", { class: "btn ghost", type: "button", text: "Cancel", on: { click: close } });
  form.append(
    body,
    el("div", { class: "modal-foot" }, [
      error,
      el("div", { class: "modal-actions" }, [cancel, submit]),
    ])
  );

  const overlay = el("div", { class: "modal-backdrop", role: "presentation" }, [
    el(
      "section",
      {
        class: "modal" + (settings.wide ? " wide" : ""),
        role: "dialog",
        "aria-modal": "true",
        "aria-label": title,
      },
      [
        el("div", { class: "modal-head" }, [
          el("div", { class: "modal-title" }, [
            el("h2", { text: title }),
            subtitle ? el("p", { class: "modal-sub", text: subtitle }) : null,
          ]),
          el("button", {
            class: "icon-btn modal-close",
            type: "button",
            "aria-label": "Close",
            text: "×",
            on: { click: close },
          }),
        ]),
        form,
      ]
    ),
  ]);

  function close() {
    overlay.remove();
    document.removeEventListener("keydown", onKey);
  }
  function onKey(event) {
    if (event.key === "Escape") close();
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    error.textContent = "";
    submit.disabled = true;
    submit.textContent = "Saving…";
    try {
      await onSubmit(collect(fields, controls));
      close();
    } catch (failure) {
      error.textContent = failure.message;
    } finally {
      submit.disabled = false;
      submit.textContent = submitLabel || "Save";
    }
  });

  document.body.append(overlay);
  document.addEventListener("keydown", onKey);
  const first = form.querySelector("input:not([disabled]), textarea, select");
  if (first) first.focus();
}

// tagInput turns free-form text into removable labels. Enter or a comma
// commits the current value; Backspace on an empty field removes the last
// tag. It reads back as an array so provider catalogs stay structured.

export function confirmDelete(kind, name, onConfirm) {
  const kindLabel = kind === "API key" ? "API Key" : titleCase(kind);
  // API keys are deleted by display name; the other records by ID.
  const identifier = kind === "API key" ? "name" : "ID";
  openModal(
    "Delete " + kindLabel,
    "This cannot be undone.",
    [{ name: "confirm", label: "Type the " + kindLabel + " " + identifier + " to confirm", placeholder: name }],
    async (values) => {
      if (values.confirm.trim() !== name) {
        throw new Error("The " + identifier + " you typed doesn't match.");
      }
      await onConfirm();
    },
    "Delete",
    { danger: true }
  );
}
