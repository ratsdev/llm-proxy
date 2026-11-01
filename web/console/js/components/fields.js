// Form controls used by the console dialogs.
import { append, el } from "../dom.js";
import { bindingEditor, endpointEditor } from "./editors.js";
import { formatNumber, splitList } from "../format.js";

export function tagInput(field) {
  const values = Array.isArray(field.value)
    ? field.value.map((item) => String(item).trim()).filter(Boolean)
    : splitList(String(field.value || ""));
  const node = el("div", { class: "tag-input", role: "group" });
  const chips = el("div", { class: "tag-chips" });
  const input = el("input", {
    class: "tag-field",
    type: "text",
    placeholder: field.placeholder || "Type a value and press Enter",
    autocomplete: "off",
    spellcheck: "false",
  });
  node.append(chips, input);
  node.__input = input;

  function render() {
    chips.replaceChildren(
      ...values.map((value) => {
        const remove = el("button", {
          class: "tag-remove",
          type: "button",
          "aria-label": "Remove " + value,
          text: "×",
        });
        remove.addEventListener("click", (event) => {
          event.stopPropagation();
          removeValue(value);
        });
        return el("span", { class: "tag" }, [el("span", { text: value }), remove]);
      })
    );
  }

  function add(value) {
    const trimmed = value.trim();
    if (!trimmed || values.includes(trimmed)) return;
    values.push(trimmed);
    render();
  }

  function removeValue(value) {
    const index = values.indexOf(value);
    if (index >= 0) {
      values.splice(index, 1);
      render();
    }
  }

  function commit() {
    if (!input.value.trim()) return;
    input.value.split(",").forEach(add);
    input.value = "";
  }

  input.addEventListener("keydown", (event) => {
    if (event.key === "Enter" || event.key === ",") {
      event.preventDefault();
      commit();
    } else if (event.key === "Backspace" && input.value === "" && values.length) {
      values.pop();
      render();
    } else if (event.key === "Escape") {
      input.value = "";
    }
  });
  input.addEventListener("blur", commit);
  node.addEventListener("click", (event) => {
    if (event.target === node || event.target === chips) input.focus();
  });
  node.__read = () => {
    commit();
    return values.slice();
  };
  render();
  return node;
}

// modelAccessEditor turns the user allow-list into checkboxes. Checking
// "Select all" persists the "*" wildcard, which also allows models added later.
// Without it, only the individually checked models are allowed; saving no
// checks stores an empty list and grants no model access.

export function modelAccessEditor(field) {
  const raw = Array.isArray(field.value) ? field.value.slice() : [];
  const wildcard = raw.indexOf("*") >= 0;
  const choices = (field.models || []).map((model) => ({
    id: String(model.id),
    name: String(model.name || ""),
  }));
  raw.forEach((id) => {
    if (id === "*" || choices.some((choice) => choice.id === id)) return;
    choices.push({ id, name: "" });
  });

  const grid = el("div", { class: "model-access-grid" });
  const note = el("span", { class: "model-access-note", "aria-live": "polite" });
  const selectAll = el("input", { type: "checkbox", class: "checkbox" });
  selectAll.checked = wildcard;

  if (!choices.length) {
    grid.append(
      el("span", {
        class: "model-access-empty",
        text: "No models are configured yet. Select all to allow every model, including future additions.",
      })
    );
  }

  const boxes = choices.map((choice) => {
    const box = el("input", { type: "checkbox", class: "checkbox" });
    box.checked = wildcard || raw.indexOf(choice.id) >= 0;
    const name = choice.name || choice.id;
    const option = el("label", { class: "model-option" }, [
      box,
      el("span", { class: "model-option-copy" }, [
        el("span", { class: "model-option-name", text: name }),
        choice.name && choice.name !== choice.id
          ? el("span", { class: "model-option-id mono", text: choice.id })
          : null,
      ]),
    ]);
    box.addEventListener("change", sync);
    grid.append(option);
    return box;
  });

  function sync() {
    const checked = boxes.filter((box) => box.checked).length;
    boxes.forEach((box) => {
      box.disabled = selectAll.checked;
    });
    if (selectAll.checked) {
      selectAll.indeterminate = false;
      note.textContent = "All Models, Including Future Additions";
    } else {
      selectAll.indeterminate = checked > 0 && checked < boxes.length;
      note.textContent =
        formatNumber(checked) +
        " of " +
        formatNumber(boxes.length) +
        " selected · future models excluded";
    }
  }

  selectAll.addEventListener("change", () => {
    if (selectAll.checked) {
      boxes.forEach((box) => {
        box.checked = true;
      });
    }
    sync();
  });
  sync();

  const node = el("div", { class: "model-access" }, [
    el("div", { class: "model-access-bar" }, [
      el("label", { class: "inline-check" }, [
        selectAll,
        el("span", { text: "Select All, Including Future Models" }),
      ]),
      note,
    ]),
    grid,
  ]);
  node.__read = () => {
    if (selectAll.checked) return ["*"];
    return choices.filter((_, index) => boxes[index].checked).map((choice) => choice.id);
  };
  return node;
}

export function fieldControl(field) {
  if (field.type === "models") {
    return modelAccessEditor(field);
  }
  if (field.type === "tags") {
    return tagInput(field);
  }
  if (field.type === "endpoints") {
    const editor = endpointEditor(field.value || {});
    editor.node.__read = editor.read;
    return editor.node;
  }
  if (field.type === "bindings") {
    const editor = bindingEditor(field.value || [], field.providers || []);
    editor.node.__read = editor.read;
    return editor.node;
  }
  if (field.type === "tokens") {
    const values = field.options || [];
    const chosen = new Set(
      splitList(String(field.value || ""))
        .map((item) => item.toLowerCase())
        .filter(Boolean)
    );
    const node = el("div", { class: "token-select", role: "group", "aria-label": field.label });
    values.forEach((option) => {
      const value = String(option.value).toLowerCase();
      const button = el("button", {
        class: "token" + (chosen.has(value) ? " active" : ""),
        type: "button",
        "aria-pressed": chosen.has(value) ? "true" : "false",
        text: option.label,
        on: {
          click: () => {
            if (chosen.has(value)) chosen.delete(value);
            else chosen.add(value);
            button.classList.toggle("active", chosen.has(value));
            button.setAttribute("aria-pressed", chosen.has(value) ? "true" : "false");
          },
        },
      });
      node.append(button);
    });
    node.__read = () => Array.from(chosen).join(", ");
    return node;
  }
  if (field.type === "textarea") {
    return el("textarea", {
      class: "input textarea",
      rows: field.rows || 4,
      placeholder: field.placeholder || "",
      spellcheck: "false",
    }, field.value || "");
  }
  if (field.type === "select") {
    return el("select", { class: "input" }, (field.options || []).map((option) =>
      el("option", { value: option.value, text: option.label, selected: option.value === field.value })
    ));
  }
  if (field.type === "checkbox") {
    const input = el("input", { type: "checkbox", class: "checkbox" });
    input.checked = Boolean(field.value);
    return input;
  }
  const input = el("input", {
    class: "input",
    type: field.type || "text",
    placeholder: field.placeholder || "",
    step: field.step,
    min: field.min,
    autocomplete: field.autocomplete || "off",
    spellcheck: "false",
    disabled: Boolean(field.disabled),
  });
  input.value = field.value === undefined || field.value === null ? "" : String(field.value);
  return input;
}

export function collect(fields, controls) {
  const body = {};
  fields.forEach((field) => {
    const control = controls[field.name];
    if (typeof control.__read === "function") {
      body[field.name] = control.__read();
    } else if (field.type === "checkbox") {
      body[field.name] = control.checked;
    } else if (field.type === "number") {
      body[field.name] = control.value === "" ? null : Number(control.value);
    } else {
      body[field.name] = control.value;
    }
  });
  return body;
}
