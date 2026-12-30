import http from "k6/http";
import { check } from "k6";

import { requireExecuteApiURL } from "./guard.mjs";

const apiBaseURL = requireExecuteApiURL(__ENV.API_BASE_URL);

export const options = {
  vus: 1,
  iterations: 1,
  discardResponseBodies: true,
  thresholds: { checks: ["rate==1"], http_req_failed: ["rate==0"] },
};

export default function () {
  const response = http.get(`${apiBaseURL}/api/v2/legal/terms?lang=en`, {
    tags: { endpoint: "legal-terms", method: "GET" },
  });
  check(response, { "legal terms returns 200": (result) => result.status === 200 });
}
