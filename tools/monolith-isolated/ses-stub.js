const http = require("node:http");

let sent = 0;
const server = http.createServer((request, response) => {
  if (request.method === "GET" && request.url === "/health") {
    response.writeHead(200, { "content-type": "text/plain" }).end("ok");
    return;
  }
  if (request.method === "GET" && request.url === "/stats") {
    response.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify({ sent }));
    return;
  }
  let body = "";
  request.setEncoding("utf8");
  request.on("data", (chunk) => { body += chunk; });
  request.on("end", () => {
    if (!body.includes("Action=SendEmail")) {
      response.writeHead(400, { "content-type": "text/plain" }).end("unsupported SES request");
      return;
    }
    sent += 1;
    response.writeHead(200, { "content-type": "text/xml" }).end(
      "<SendEmailResponse xmlns=\"https://email.us-east-1.amazonaws.com/doc/2010-12-01/\"><SendEmailResult><MessageId>parity-" + sent + "</MessageId></SendEmailResult><ResponseMetadata><RequestId>local-parity</RequestId></ResponseMetadata></SendEmailResponse>"
    );
  });
});

server.listen(9001, "0.0.0.0");
