import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";

import {
  parseAmount,
  requireValue,
  requireUUID,
  requireWriteSafety,
} from "./guard.mjs";

const apiBaseURL = requireWriteSafety(__ENV);
const bearerToken = requireValue(__ENV.LOADTEST_BEARER_TOKEN, "LOADTEST_BEARER_TOKEN");
const fromWalletID = requireUUID(__ENV.LOADTEST_FROM_WALLET_ID, "LOADTEST_FROM_WALLET_ID");
const toWalletID = requireUUID(__ENV.LOADTEST_TO_WALLET_ID, "LOADTEST_TO_WALLET_ID");
const amount = parseAmount(__ENV.LOADTEST_AMOUNT);

export const options = {
  vus: 1,
  iterations: 1,
  thresholds: { checks: ["rate==1"], http_req_failed: ["rate==0"] },
};

export default function () {
  const key = `k6-disposable-${Date.now()}-${exec.vu.idInTest}-${exec.scenario.iterationInTest}`;
  const body = JSON.stringify({
    fromWalletId: fromWalletID,
    toWalletId: toWalletID,
    amount: Number(amount),
    description: "synthetic idempotency replay",
  });
  const request = {
    headers: {
      Authorization: `Bearer ${bearerToken}`,
      "Content-Type": "application/json",
      "Idempotency-Key": key,
    },
    tags: { endpoint: "transfer-idempotency-replay", method: "POST" },
  };

  const first = http.post(`${apiBaseURL}/api/v2/transfers`, body, request);
  const replay = http.post(`${apiBaseURL}/api/v2/transfers`, body, request);
  check([first, replay], {
    "transfer succeeds and replay returns the same response": ([original, repeated]) =>
      original.status === 201 && repeated.status === 201 && original.body === repeated.body,
  });
}
