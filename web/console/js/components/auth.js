// Sign-in, registration and notice screens.
import { api } from "../api.js";
import { brandMark, el, icon } from "../dom.js";
import { applySession, state } from "../state.js";

let onAuthenticated = () => {};

export function boot(onSuccess) {
  if (typeof onSuccess === "function") onAuthenticated = onSuccess;
  api("/auth/session")
    .then((session) => {
      applySession(session);
      onAuthenticated();
    })
    .catch((error) => {
      if (error.status === 403) {
        showNotice("Console Unavailable", error.message, false);
      } else if (error.status === 401) {
        if (error.code === "registration_required") {
          showRegister("", true);
        } else {
          showLogin(error.code === "session_expired" ? error.message : "");
        }
      } else {
        showNotice(
          "Unable to Connect",
          "The console couldn't reach the gateway. Check your connection and try again.",
          true
        );
      }
    });
}

export function authBrand() {
  return el("div", { class: "login-brand" }, [
    el("span", { class: "brand-mark large", html: brandMark() }),
    el("div", {}, [
      el("h1", { text: "LLM Proxy" }),
      el("p", { class: "muted", text: "Gateway console" }),
    ]),
  ]);
}

export function showAuthCard(children) {
  state.refs = null;
  const app = document.getElementById("app");
  app.className = "auth-screen";
  app.replaceChildren(
    el("div", { class: "login-wrap" }, [el("div", { class: "login-card" }, [authBrand(), ...children])])
  );
}

export function showLogin(message) {
  const username = el("input", {
    class: "input",
    type: "text",
    placeholder: "username",
    autocomplete: "username",
    spellcheck: "false",
    required: "required",
    "aria-label": "Username",
  });
  const password = el("input", {
    class: "input login-key",
    type: "password",
    placeholder: "Enter your password",
    autocomplete: "current-password",
    spellcheck: "false",
    required: "required",
    "aria-label": "Password",
  });
  const submit = el("button", { class: "btn primary wide login-submit", type: "submit", text: "Sign In" });
  const createAccount = el("button", {
    class: "btn ghost wide login-secondary",
    type: "button",
    text: "Create an Account",
    on: { click: () => showRegister("", false) },
  });
  createAccount.hidden = true;
  const error = el("p", { class: "form-error", role: "alert", text: message || "" });

  const form = el("form", { class: "login-form", on: { submit: onSubmit } }, [
    el("label", { class: "field-label", for: "username", text: "Username" }),
    username,
    el("label", { class: "field-label", for: "password", text: "Password" }),
    password,
    error,
    submit,
    createAccount,
  ]);
  username.id = "username";
  password.id = "password";

  showAuthCard([
    form,
    el("div", { class: "login-foot" }, [
      icon("lock"),
      el("span", {
        text: "Use your console username and password. Ask an administrator if you need an account.",
      }),
    ]),
  ]);
  username.focus();

  // Self-registration is an administrator setting, so the link only appears
  // when the current policy allows new accounts.
  api("/auth/registration")
    .then((info) => {
      if (info.first_run) {
        showRegister("", true);
        return;
      }
      createAccount.hidden = !info.enabled;
    })
    .catch(() => {});

  async function onSubmit(event) {
    event.preventDefault();
    error.textContent = "";
    if (!username.value.trim() || !password.value) {
      error.textContent = "Enter the username and password to continue.";
      if (!username.value.trim()) username.focus();
      else password.focus();
      return;
    }
    submit.disabled = true;
    submit.textContent = "Signing in…";
    try {
      const session = await api("/auth/login", {
        method: "POST",
        body: { username: username.value.trim(), password: password.value },
      });
      applySession(session);
      onAuthenticated();
    } catch (failure) {
      if (failure.code === "registration_required") {
        showRegister(failure.message, true);
        return;
      }
      error.textContent = failure.message;
      password.select();
    } finally {
      submit.disabled = false;
      submit.textContent = "Sign In";
    }
  }
}

// showRegister covers both first-run administrator creation and optional
// member self-registration. The server decides which account type is created.

export function showRegister(message, firstRun) {
  const isFirstRun = Boolean(firstRun);
  const username = el("input", {
    class: "input",
    type: "text",
    placeholder: "Choose a username",
    autocomplete: "username",
    spellcheck: "false",
    required: "required",
    "aria-label": "Username",
  });
  const displayName = el("input", {
    class: "input",
    type: "text",
    placeholder: "Display name (optional)",
    autocomplete: "name",
    spellcheck: "false",
    "aria-label": "Display name",
  });
  const password = el("input", {
    class: "input login-key",
    type: "password",
    placeholder: "At least 8 characters",
    autocomplete: "new-password",
    spellcheck: "false",
    required: "required",
    "aria-label": "Password",
  });
  const confirmation = el("input", {
    class: "input login-key",
    type: "password",
    placeholder: "Repeat your password",
    autocomplete: "new-password",
    spellcheck: "false",
    required: "required",
    "aria-label": "Confirm password",
  });
  const submitText = isFirstRun ? "Create Administrator" : "Create Account";
  const submit = el("button", { class: "btn primary wide login-submit", type: "submit", text: submitText });
  const back = isFirstRun
    ? null
    : el("button", {
        class: "btn ghost wide login-secondary",
        type: "button",
        text: "Back to Sign In",
        on: { click: () => showLogin("") },
      });
  const error = el("p", { class: "form-error", role: "alert", text: message || "" });

  const form = el("form", { class: "login-form", on: { submit: onSubmit } }, [
    el("h2", { text: isFirstRun ? "First Run" : "Create Account" }),
    el("p", {
      class: "muted",
      text: isFirstRun
        ? "No administrator exists yet. The account you create now owns this gateway."
        : "Register a console account. An administrator can change your access later.",
    }),
    el("label", { class: "field-label", for: "username", text: "Username" }),
    username,
    el("label", { class: "field-label", for: "name", text: "Display Name" }),
    displayName,
    el("label", { class: "field-label", for: "password", text: "Password" }),
    password,
    el("label", { class: "field-label", for: "confirm-password", text: "Confirm Password" }),
    confirmation,
    error,
    submit,
    back,
  ]);
  username.id = "username";
  displayName.id = "name";
  password.id = "password";
  confirmation.id = "confirm-password";

  showAuthCard([
    form,
    el("div", { class: "login-foot" }, [
      icon("lock"),
      el("span", {
        text: isFirstRun
          ? "Use a username and password you control. Registration closes once the administrator exists."
          : "New accounts receive the default model access configured by an administrator.",
      }),
    ]),
  ]);
  username.focus();

  async function onSubmit(event) {
    event.preventDefault();
    error.textContent = "";
    if (!username.value.trim()) {
      error.textContent = "Choose a username to continue.";
      username.focus();
      return;
    }
    if (password.value.length < 8) {
      error.textContent = "The password must be at least 8 characters.";
      password.focus();
      return;
    }
    if (password.value !== confirmation.value) {
      error.textContent = "The passwords don't match.";
      confirmation.focus();
      return;
    }
    submit.disabled = true;
    submit.textContent = "Creating…";
    try {
      const session = await api("/auth/register", {
        method: "POST",
        body: {
          username: username.value.trim(),
          name: displayName.value.trim(),
          password: password.value,
        },
      });
      applySession(session);
      onAuthenticated();
    } catch (failure) {
      if (failure.code === "registration_closed") {
        showLogin(failure.message);
        return;
      }
      error.textContent = failure.message;
    } finally {
      submit.disabled = false;
      submit.textContent = submitText;
    }
  }
}

export function showNotice(title, message, retryable) {
  showAuthCard([
    el("h2", { text: title }),
    el("p", { class: "muted", text: message }),
    retryable
      ? el("button", {
          class: "btn ghost wide",
          type: "button",
          text: "Try Again",
          on: { click: () => boot(onAuthenticated) },
        })
      : null,
  ]);
}

// ----------------------------------------------------------------- shell
