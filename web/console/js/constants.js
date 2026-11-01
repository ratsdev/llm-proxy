// Static console metadata: endpoints, icons, view table and converter fallbacks.
export const API = "/api/console";

export const REQUEST_WINDOW = 500;

export const ENDPOINT_FORMATS = ["chat_completions", "responses", "messages"];

export const FALLBACK_CONVERTERS = [
  { id: "openai_chat_to_claude_messages", from: "chat_completions", to: "messages", label: "OpenAI Chat → Claude Messages" },
  { id: "claude_messages_to_openai_chat", from: "messages", to: "chat_completions", label: "Claude Messages → OpenAI Chat" },
  { id: "openai_chat_to_openai_responses", from: "chat_completions", to: "responses", label: "OpenAI Chat → OpenAI Responses" },
  { id: "openai_responses_to_openai_chat", from: "responses", to: "chat_completions", label: "OpenAI Responses → OpenAI Chat" },
  { id: "claude_messages_to_openai_responses", from: "messages", to: "responses", label: "Claude Messages → OpenAI Responses" },
  { id: "openai_responses_to_claude_messages", from: "responses", to: "messages", label: "OpenAI Responses → Claude Messages" },
];

export const ICONS = {
  overview:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="3" y="13.5" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="13.5" width="7.5" height="7.5" rx="1.6"/></svg>',
  catalog:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8h16l-1 12H5L4 8Z"/><path d="M8.5 8V6.5a3.5 3.5 0 0 1 7 0V8"/><path d="M9.5 13h5"/></svg>',
  models:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3 3 7.5l9 4.5 9-4.5L12 3Z"/><path d="m3 12 9 4.5 9-4.5"/><path d="m3 16.5 9 4.5 9-4.5"/></svg>',
  providers:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01"/></svg>',
  requests:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12h4l2.4-7 4.2 14L16 12h5"/></svg>',
  users:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="9" cy="8" r="3"/><path d="M3 20c.6-3 2.8-4.8 6-4.8S14.4 17 15 20"/><circle cx="17" cy="9" r="2.3"/><path d="M16.3 15.4c2.4.2 4.1 1.7 4.7 4.6"/></svg>',
  keys:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="15" r="4"/><path d="m11 12 8-8"/><path d="m16 5 3 3"/><path d="m13 8 3 3"/></svg>',
  account:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="8" r="3.4"/><path d="M5 20c.8-3.4 3.5-5.1 7-5.1s6.2 1.7 7 5.1"/></svg>',
  logout:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 4H5a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h4"/><path d="m16 8 4 4-4 4"/><path d="M20 12H9"/></svg>',
  refresh:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12a8 8 0 1 1-2.4-5.7"/><path d="M20 4v5h-5"/></svg>',
  search:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="6"/><path d="m20 20-4.3-4.3"/></svg>',
  stream:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12h2.2l2-6 3.2 12L14 9l2 3h4"/></svg>',
  lock:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="10" width="14" height="10" rx="2"/><path d="M8.5 10V7.5a3.5 3.5 0 0 1 7 0V10"/><path d="M12 14v2"/></svg>',
  copy:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M15 9V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h3"/></svg>',
  check:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 4 4L19 6"/></svg>',
  menu:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16"/><path d="M4 12h16"/><path d="M4 17h16"/></svg>',
  settings:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.7 1.7 0 0 0-1.87-.34 1.7 1.7 0 0 0-1 1.56V21a2 2 0 1 1-4 0v-.09a1.7 1.7 0 0 0-1.11-1.56 1.7 1.7 0 0 0-1.87.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-1.56-1H3a2 2 0 1 1 0-4h.09A1.7 1.7 0 0 0 4.6 8.9a1.7 1.7 0 0 0-.34-1.87l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.7 1.7 0 0 0 8.96 4.6H9a1.7 1.7 0 0 0 1-1.56V3a2 2 0 1 1 4 0v.09a1.7 1.7 0 0 0 1 1.56 1.7 1.7 0 0 0 1.87-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.7 1.7 0 0 0-.34 1.87V9a1.7 1.7 0 0 0 1.56 1H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.56 1Z"/></svg>',
};

export const VIEW_META = {
  overview: {
    title: "Overview",
    subtitle: "Usage and activity at a glance",
    path: "overview",
  },
  catalog: {
    title: "Models",
    subtitle: "Models your account can call through the gateway",
    path: "models",
  },
  requests: {
    title: "Requests",
    subtitle: "Request history across the gateway",
    path: "requests",
  },
  keys: {
    title: "API Keys",
    subtitle: "Credentials for your own gateway access",
    path: "keys",
  },
  account: {
    title: "Account",
    subtitle: "Security and session details",
    path: "account",
  },
  "admin-models": {
    title: "Administration",
    subtitle: "Manage models, providers, console accounts, and registration",
    tab: "Models",
    path: "admin/models",
  },
  "admin-providers": {
    title: "Administration",
    subtitle: "Manage models, providers, console accounts, and registration",
    tab: "Providers",
    path: "admin/providers",
  },
  "admin-users": {
    title: "Administration",
    subtitle: "Manage models, providers, console accounts, and registration",
    tab: "Users",
    path: "admin/users",
  },
  "admin-settings": {
    title: "Administration",
    subtitle: "Manage models, providers, console accounts, and registration",
    tab: "Settings",
    path: "admin/settings",
  },
};

export const VIEWS = Object.keys(VIEW_META);

export const VIEW_PATHS = {};
VIEWS.forEach((view) => {
  VIEW_PATHS[VIEW_META[view].path] = view;
});
// Keep the old member catalog link working after the page moved to /models.
VIEW_PATHS.catalog = "catalog";

// Administrator-only sections. Everyone can open Overview, Models, Requests,
// API keys and Account; administration pages come from the header.

export const ADMIN_VIEWS = ["admin-models", "admin-providers", "admin-users", "admin-settings"];

// A single navigation group keeps the sidebar compact.

export const VIEW_GROUPS = [
  { label: "", views: ["overview", "catalog", "requests", "keys", "account"] },
];
