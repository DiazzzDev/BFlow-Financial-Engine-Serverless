import http from "k6/http";
import { check } from "k6";

const api = (__ENV.READ_API_URL || "").replace(/\/+$/, "");
const token = __ENV.READ_API_TOKEN || "";
const walletID = __ENV.WALLET_ID || "";
const budgetID = __ENV.BUDGET_ID || "";
const mode = __ENV.MODE || "load";
const vus = Number(__ENV.VUS || 50);
const duration = __ENV.DURATION || "2m";

if (!api || !token) {
  throw new Error("READ_API_URL and READ_API_TOKEN are required");
}
if (!walletID || !budgetID) {
  throw new Error("WALLET_ID and BUDGET_ID are required");
}

const endpoints = [
  { name: "dashboard-balance", path: "/api/v1/dashboard/balance" },
  { name: "dashboard-averages", path: "/api/v1/dashboard/averages" },
  { name: "dashboard-recent-activity", path: "/api/v1/dashboard/recent-activity" },
  { name: "dashboard-budgets-health", path: "/api/v1/dashboard/budgets-health" },
  { name: "wallets-list", path: "/api/v1/wallets?page=0&size=20" },
  { name: "wallet-detail", path: `/api/v1/wallets/${walletID}` },
  { name: "wallet-info", path: `/api/v1/wallets/${walletID}/info` },
  { name: "wallet-expenses", path: `/api/v1/wallets/${walletID}/expenses?page=0&size=20` },
  { name: "wallet-incomes", path: `/api/v1/wallets/${walletID}/incomes?page=0&size=20` },
  { name: "wallet-members", path: `/api/v1/wallets/${walletID}/members` },
  { name: "transactions-global", path: "/api/v1/transactions?page=0&size=20" },
  { name: "transactions-wallet", path: `/api/v1/wallets/${walletID}/transactions?page=0&size=20` },
  { name: "budgets-list", path: "/api/v1/budgets?page=0&size=20" },
  { name: "budget-detail", path: `/api/v1/budgets/${budgetID}/detail` },
  { name: "budgets-wallet", path: `/api/v1/budgets/wallet/${walletID}` },
  { name: "budget-status", path: `/api/v1/budgets/${budgetID}/status` },
  { name: "budgets-wallet-summary", path: `/api/v1/budgets/wallet/${walletID}/summary` },
  { name: "categories", path: "/api/v1/categories" },
  { name: "notifications", path: "/api/v1/notifications" },
  { name: "notifications-unread", path: "/api/v1/notifications/unread-count" },
];

const coldCandidates = [
  endpoints[0],
  endpoints[5],
  endpoints[10],
  endpoints[15],
  endpoints[17],
  endpoints[19],
];

export const options = mode === "cold"
  ? { vus: 1, iterations: 1, thresholds: { checks: ["rate==1"] } }
  : {
      vus,
      duration,
      thresholds: { checks: ["rate==1"] },
    };

function request(endpoint, classification) {
  const response = http.get(`${api}${endpoint.path}`, {
    headers: {
      Authorization: `Bearer ${token}`,
      Accept: "application/json",
      "Accept-Language": "en",
    },
    tags: { endpoint: endpoint.name, classification },
  });
  check(response, {
    [`${endpoint.name} returns 200`]: (result) => result.status === 200,
  });
}

export default function () {
  if (mode === "cold") {
    for (const endpoint of coldCandidates) {
      request(endpoint, "first-invocation-candidate");
    }
    return;
  }
  for (const endpoint of endpoints) {
    request(endpoint, "concurrent-load");
  }
}
