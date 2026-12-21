const fs = require("node:fs");
const http = require("node:http");

const jwks = fs.readFileSync("/srv/jwks.json");
const path = "/test-issuer/.well-known/jwks.json";

http.createServer((request, response) => {
  if (request.url !== path) {
    response.writeHead(404);
    response.end();
    return;
  }
  response.writeHead(200, {
    "content-type": "application/json",
    "cache-control": "no-store",
  });
  response.end(jwks);
}).listen(8080, "0.0.0.0");
