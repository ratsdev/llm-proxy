// Administrator account view.
import { api } from "../api.js";
import { confirmDelete, openModal } from "../components/modal.js";
import { runtime } from "../runtime.js";
import { searchableList } from "../components/table.js";
import { addButton, chip, el, showToast } from "../dom.js";
import { matchesQuery } from "../format.js";

export function allowedModelsLabel(user) {
  const allowed = user.allowed_models || [];
  if (allowed.indexOf("*") >= 0) return "All Models, Including Future";
  if (!allowed.length) return "No Models";
  return allowed.join(", ");
}

export function matchesUser(user, term) {
  return matchesQuery(
    [
      user.id,
      user.name,
      user.is_admin ? "administrator admin" : "member",
      user.key_count,
      ...(user.allowed_models || []),
    ],
    term
  );
}

export function userRow(user) {
  const allowed = allowedModelsLabel(user);
  return el("article", { class: "list-row user-row" }, [
    el("div", { class: "list-identity" }, [
      el("div", { class: "list-title" }, [
        el("h3", { class: "model-name", title: user.name || user.id, text: user.name || user.id }),
        user.is_admin ? chip("Admin", "good") : null,
      ]),
      el("span", { class: "list-sub mono", text: user.id }),
    ]),
    el("div", { class: "list-field" }, [
      el("span", { class: "list-label", text: "Role" }),
      chip(user.is_admin ? "Administrator" : "Member", user.is_admin ? "good" : "subtle"),
    ]),
    el("div", { class: "list-field" }, [
      el("span", { class: "list-label", text: "API Keys" }),
      el("span", { class: "list-value", text: String(Number(user.key_count) || 0) }),
    ]),
    el("div", { class: "list-field" }, [
      el("span", { class: "list-label", text: "Allowed Models" }),
      el("span", { class: "list-value list-ellipsis", title: allowed, text: allowed }),
    ]),
    el("div", { class: "list-field list-actions" }, [
      el("span", { class: "list-label", text: "Actions" }),
      el("div", { class: "row-actions" }, [
        user.is_admin
          ? el("span", { class: "muted", text: "Protected" })
          : el("button", {
              class: "btn ghost small",
              type: "button",
              text: "Edit",
              on: { click: () => editUser(user) },
            }),
        user.is_admin
          ? null
          : el("button", {
              class: "btn ghost small danger",
              type: "button",
              text: "Delete",
              on: { click: () => deleteUser(user) },
            }),
      ]),
    ]),
  ]);
}

export function usersView(data) {
  return searchableList({
    items: data.users || [],
    filterKey: "userFilter",
    placeholder: "Search users",
    noun: "user",
    match: matchesUser,
    renderRow: userRow,
    rowClass: "user-row",
    columns: ["User", "Role", "API Keys", "Allowed Models", "Actions"],
    emptyTitle: "No Users Yet",
    emptyText: "Create an account so a teammate can sign in and manage their own API keys.",
    searchEmptyTitle: "No Users Match Your Search",
    action: addButton("New User", () => editUser(null)),
  });
}

export function editUser(user) {
  const load = user
    ? api("/users/" + encodeURIComponent(user.id)).then((payload) => payload.user)
    : Promise.resolve({});
  Promise.all([load, api("/models").then((payload) => payload.models || [])])
    .then(([detail, models]) => {
      const choices = models.map((model) => ({ id: model.id, name: model.name || "" }));
      const allowed = detail.allowed_models || [];
      allowed.forEach((id) => {
        if (id === "*" || choices.some((choice) => choice.id === id)) return;
        choices.push({ id, name: "" });
      });
      openModal(
        user ? "Edit User" : "New User",
        "Users sign in with this username and password, then create their own API keys.",
        [
          {
            name: "id",
            label: "User ID",
            value: detail.id,
            placeholder: "team-a",
            required: true,
            disabled: Boolean(user),
            help: user ? "The user ID cannot be changed; create a new account instead." : undefined,
          },
          { name: "name", label: "Display Name", value: detail.name, placeholder: "Team A" },
          {
            name: "password",
            label: user ? "New Password" : "Password",
            type: "password",
            placeholder: user ? "Leave blank to keep the current password" : "At least 8 characters",
            autocomplete: "new-password",
            wide: true,
            help: user
              ? "Leave blank to keep the current password. Changing it signs out that user's other sessions."
              : "At least 8 characters. Share it with the user over a secure channel.",
          },
          {
            name: "allowed_models",
            label: "Allowed Models",
            section: "Model Access",
            sectionHint: "Pick the models this account can call. Members see the resulting list on their Models page.",
            type: "models",
            value: allowed,
            models: choices,
            wide: true,
            hideLabel: true,
            help: "Select all stores the wildcard and also allows models added later. Otherwise only the checked models are allowed; no checks means no model access.",
          },
        ],
        async (values) => {
          const password = values.password;
          if (!user && password.length < 8) {
            throw new Error("The password must be at least 8 characters.");
          }
          if (password && password.length < 8) {
            throw new Error("The new password must be at least 8 characters.");
          }
          const body = {
            id: values.id.trim(),
            name: values.name.trim(),
            allowed_models: values.allowed_models,
          };
          if (password) body.password = password;
          const path = user ? "/users/" + encodeURIComponent(user.id) : "/users";
          await api(path, { method: user ? "PUT" : "POST", body });
          await runtime.reload();
        }
      );
    })
    .catch((error) => showToast(error.message));
}

export function deleteUser(user) {
  confirmDelete("user", user.id, async () => {
    await api("/users/" + encodeURIComponent(user.id), { method: "DELETE" });
    await runtime.reload();
  });
}

// --------------------------------------------------------------- settings
