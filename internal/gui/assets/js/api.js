const boot = window.AJK || {};

export class ApiError extends Error {
  constructor(message, code, status, data) {
    super(message);
    this.data = data;
    this.code = code;
    this.status = status;
  }
}

// The desktop shell's own actions: its window, its quit, its folder picker.
export const inApp = boot.shell === "app";
export const shell = (action) => api("../shell/" + action, {});

// Asks a newer backend on the Mac to leave what agents keep out of its lists:
// that can be thousands of files. An older one takes no notice.
const brief = (path) => (boot.platform !== "darwin" || path.startsWith("../") ? path : path + (path.includes("?") ? "&" : "?") + "usage=compact");

export async function api(path, body, signal) {
  const post = body !== undefined;
  let response;
  try {
    response = await fetch("/api/" + brief(path), {
      method: post ? "POST" : "GET",
      headers: post ? { "Content-Type": "application/json", "X-AJK-Token": boot.token || "" } : {},
      body: post ? JSON.stringify(body) : undefined,
      signal,
    });
  } catch {
    throw new ApiError("", signal?.aborted ? "dropped" : "offline", 0);
  }
  let data = null;
  try { data = await response.json(); } catch { /* an empty or broken body is reported below */ }
  if (signal?.aborted) throw new ApiError("", "dropped", 0); // called off half way is no broken answer
  if (!response.ok) throw new ApiError(data?.error || "", data?.code || "http", response.status, data);
  if (data === null) throw new ApiError("", "broken", response.status);
  return data;
}
