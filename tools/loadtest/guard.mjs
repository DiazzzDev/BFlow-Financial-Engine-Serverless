export const DEFAULT_VUS = 20;
export const MAX_VUS = 20;
export const DEFAULT_DURATION = "2m";
const MAX_DURATION_SECONDS = 600;
const executeApiHost = /^[a-z0-9-]+\.execute-api\.[a-z0-9-]+\.amazonaws\.com(?:\.cn)?$/;
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const amountPattern = /^(?:0|[1-9][0-9]{0,3})(?:\.[0-9]{1,2})?$/;

export function requireExecuteApiURL(value) {
  if (typeof value !== "string" || value.trim() === "") {
    throw new Error("API_BASE_URL is required.");
  }

  let parsed;
  try {
    parsed = new URL(value.trim());
  } catch {
    throw new Error("API_BASE_URL must be a valid HTTPS execute-api URL.");
  }

  if (
    parsed.protocol !== "https:" ||
    !executeApiHost.test(parsed.hostname) ||
    parsed.username !== "" ||
    parsed.password !== "" ||
    parsed.search !== "" ||
    parsed.hash !== ""
  ) {
    throw new Error("API_BASE_URL must be an HTTPS execute-api URL without credentials or query parameters.");
  }

  return value.trim().replace(/\/+$/, "");
}

export function requireConfirmation(environment) {
  if (environment.LOADTEST_CONFIRM !== "yes") {
    throw new Error("LOADTEST_CONFIRM must be yes.");
  }
}

export function requireReadSafety(environment) {
  const apiBaseURL = requireExecuteApiURL(environment.API_BASE_URL);
  requireConfirmation(environment);
  return apiBaseURL;
}

export function requireWriteSafety(environment) {
  const apiBaseURL = requireReadSafety(environment);
  if (environment.TARGET_DB_IS_DISPOSABLE !== "yes") {
    throw new Error("TARGET_DB_IS_DISPOSABLE must be yes before a write scenario.");
  }
  return apiBaseURL;
}

export function parseVUs(value) {
  if (value === undefined || value === "") return DEFAULT_VUS;
  const vus = Number(value);
  if (!Number.isInteger(vus) || vus < 1 || vus > MAX_VUS) {
    throw new Error("LOADTEST_VUS must be an integer from 1 through 20.");
  }
  return vus;
}

export function parseDuration(value) {
  const duration = value || DEFAULT_DURATION;
  const match = /^(\d+)(s|m)$/.exec(duration);
  if (!match) throw new Error("LOADTEST_DURATION must use seconds or minutes.");
  const amount = Number(match[1]);
  const seconds = match[2] === "m" ? amount * 60 : amount;
  if (amount < 1 || seconds > MAX_DURATION_SECONDS) {
    throw new Error("LOADTEST_DURATION must be between 1 second and 10 minutes.");
  }
  return duration;
}

export function parseThresholdMode(value) {
  const mode = value || "baseline";
  if (mode !== "baseline" && mode !== "enforce") {
    throw new Error("LOADTEST_THRESHOLD_MODE must be baseline or enforce.");
  }
  return mode;
}

export function requireValue(value, name) {
  if (typeof value !== "string" || value.trim() === "") {
    throw new Error(`${name} is required.`);
  }
  return value.trim();
}

export function requireUUID(value, name) {
  const uuid = requireValue(value, name);
  if (!uuidPattern.test(uuid)) throw new Error(`${name} must be a UUID.`);
  return uuid;
}

export function parseAmount(value) {
  const amount = value || "0.01";
  if (!amountPattern.test(amount) || Number(amount) <= 0 || Number(amount) > 1000) {
    throw new Error("LOADTEST_AMOUNT must be greater than zero and no more than 1000.");
  }
  return amount;
}
