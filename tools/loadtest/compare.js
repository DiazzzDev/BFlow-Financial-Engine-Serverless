import http from "k6/http";
import { check } from "k6";

import { requireReadSafety } from "./guard.mjs";

const apiBaseURL = requireReadSafety(__ENV);

function comparableEnvelope(response) {
  try {
    const envelope = JSON.parse(response.body);
    return JSON.stringify({
      success: envelope.success,
      message: envelope.message,
      data: envelope.data,
      code: envelope.code,
      errors: envelope.errors,
    });
  } catch {
    return null;
  }
}

export const options = {
  vus: 1,
  iterations: 1,
  thresholds: { checks: ["rate==1"], http_req_failed: ["rate==0"] },
};

export default function () {
  const v1 = http.get(`${apiBaseURL}/api/v1/plans`, { tags: { endpoint: "plans-v1", method: "GET" } });
  const v2 = http.get(`${apiBaseURL}/api/v2/plans`, { tags: { endpoint: "plans-v2", method: "GET" } });
  check(v1, { "v1 plans returns 200": (response) => response.status === 200 });
  check(v2, { "v2 plans returns 200": (response) => response.status === 200 });
  check([v1, v2], {
    "v1 and v2 plan payloads match": ([first, second]) => {
      const firstPayload = comparableEnvelope(first);
      const secondPayload = comparableEnvelope(second);
      return first.status === second.status &&
        firstPayload !== null &&
        secondPayload !== null &&
        firstPayload === secondPayload;
    },
  });
}
