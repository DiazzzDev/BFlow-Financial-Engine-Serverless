import http from "k6/http";
import { check, sleep } from "k6";

import {
  parseDuration,
  parseThresholdMode,
  parseVUs,
  requireReadSafety,
} from "./guard.mjs";

const apiBaseURL = requireReadSafety(__ENV);
const vus = parseVUs(__ENV.LOADTEST_VUS);
const duration = parseDuration(__ENV.LOADTEST_DURATION);
const thresholdMode = parseThresholdMode(__ENV.LOADTEST_THRESHOLD_MODE);
const configuredThresholds = JSON.parse(open("./thresholds.json"));

export const options = {
  vus,
  duration,
  discardResponseBodies: true,
  ...(thresholdMode === "enforce" ? { thresholds: configuredThresholds } : {}),
};

export default function () {
  const response = http.get(`${apiBaseURL}/api/v2/plans`, {
    tags: { endpoint: "plans-list", method: "GET" },
  });
  check(response, { "plans list returns 200": (result) => result.status === 200 });
  sleep(1);
}
