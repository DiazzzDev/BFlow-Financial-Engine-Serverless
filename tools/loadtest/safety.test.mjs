import assert from "node:assert/strict";
import test from "node:test";

import {
  DEFAULT_VUS,
  MAX_VUS,
  parseAmount,
  parseDuration,
  parseThresholdMode,
  parseVUs,
  requireExecuteApiURL,
  requireReadSafety,
  requireUUID,
  requireWriteSafety,
} from "./guard.mjs";

test("execute-api URL guard accepts HTTPS API Gateway stage URLs", () => {
  assert.equal(
    requireExecuteApiURL("https://a1b2c3.execute-api.us-east-1.amazonaws.com/read/"),
    "https://a1b2c3.execute-api.us-east-1.amazonaws.com/read",
  );
});

test("execute-api URL guard rejects custom, local, query, and lookalike URLs", () => {
  for (const value of [
    "http://a1b2c3.execute-api.us-east-1.amazonaws.com/read",
    "https://api.example.com/read",
    "http://localhost:8080",
    "https://a1b2c3.execute-api.us-east-1.amazonaws.com.evil.example/read",
    "https://a1b2c3.execute-api.us-east-1.amazonaws.com/read?token=hidden",
    "https://user@a1b2c3.execute-api.us-east-1.amazonaws.com/read",
  ]) {
    assert.throws(() => requireExecuteApiURL(value));
  }
});

test("read scenarios require explicit confirmation", () => {
  assert.throws(() => requireReadSafety({ API_BASE_URL: "https://a1b2c3.execute-api.us-east-1.amazonaws.com/read" }));
  assert.equal(
    requireReadSafety({
      API_BASE_URL: "https://a1b2c3.execute-api.us-east-1.amazonaws.com/read",
      LOADTEST_CONFIRM: "yes",
    }),
    "https://a1b2c3.execute-api.us-east-1.amazonaws.com/read",
  );
});

test("write scenario requires both confirmation and disposable target", () => {
  const base = "https://a1b2c3.execute-api.us-east-1.amazonaws.com/read";
  assert.throws(() => requireWriteSafety({ API_BASE_URL: base, LOADTEST_CONFIRM: "yes" }));
  assert.equal(
    requireWriteSafety({ API_BASE_URL: base, LOADTEST_CONFIRM: "yes", TARGET_DB_IS_DISPOSABLE: "yes" }),
    base,
  );
});

test("VUs default to 20 and cannot exceed the hard cap", () => {
  assert.equal(DEFAULT_VUS, 20);
  assert.equal(MAX_VUS, 20);
  assert.equal(parseVUs(undefined), 20);
  assert.equal(parseVUs("1"), 1);
  assert.throws(() => parseVUs("21"));
  assert.throws(() => parseVUs("1.5"));
});

test("duration and threshold modes have bounded defaults", () => {
  assert.equal(parseDuration(undefined), "2m");
  assert.equal(parseDuration("10m"), "10m");
  assert.throws(() => parseDuration("11m"));
  assert.equal(parseThresholdMode(undefined), "baseline");
  assert.equal(parseThresholdMode("enforce"), "enforce");
  assert.throws(() => parseThresholdMode("ignore"));
});

test("write inputs accept only UUIDs and a small positive amount", () => {
  assert.equal(requireUUID("00000000-0000-4000-8000-000000000001", "wallet id"), "00000000-0000-4000-8000-000000000001");
  assert.throws(() => requireUUID("wallet-1", "wallet id"));
  assert.equal(parseAmount("0.01"), "0.01");
  assert.throws(() => parseAmount("1000.01"));
  assert.throws(() => parseAmount("0"));
});
