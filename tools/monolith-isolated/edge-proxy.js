const http = require("node:http");

http.createServer((request, response) => {
  const upstream = http.request(
    {
      hostname: "monolith",
      port: 8080,
      method: request.method,
      path: request.url,
      headers: request.headers,
    },
    (upstreamResponse) => {
      response.writeHead(upstreamResponse.statusCode, upstreamResponse.headers);
      upstreamResponse.pipe(response);
    },
  );
  upstream.on("error", (error) => {
    console.error("isolated monolith proxy failed:", error.message);
    if (!response.headersSent) {
      response.writeHead(502, { "content-type": "text/plain" });
    }
    response.end("monolith unavailable");
  });
  request.pipe(upstream);
}).listen(8080, "0.0.0.0");
