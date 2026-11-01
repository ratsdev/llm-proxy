// Console HTTP client for the /api/console endpoints.
import { API } from "./constants.js";

export async function api(path, options) {
  const settings = options || {};
  const init = {
    method: settings.method || "GET",
    credentials: "same-origin",
    headers: {},
  };
  if (settings.body !== undefined) {
    init.body = typeof settings.body === "string" ? settings.body : JSON.stringify(settings.body);
    init.headers["content-type"] = "application/json";
  }

  const response = await fetch(API + path, init);
  const text = await response.text();
  let data = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch (_) {
      data = null;
    }
  }
  if (!response.ok) {
    const message =
      data && data.error && data.error.message
        ? data.error.message
        : "The server returned an error (HTTP " + response.status + ").";
    const error = new Error(message);
    error.status = response.status;
    error.code = data && data.error ? data.error.code : "";
    throw error;
  }
  return data || {};
}
