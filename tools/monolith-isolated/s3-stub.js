const http = require('node:http');

const server = http.createServer((request, response) => {
  if (request.url === '/health') {
    response.writeHead(200, { 'content-type': 'text/plain' });
    response.end('ok');
    return;
  }

  request.resume();
  request.on('end', () => {
    if (request.method === 'PUT') {
      response.writeHead(200, { etag: '"isolated-test-object"' });
      response.end();
      return;
    }
    if (request.method === 'DELETE') {
      response.writeHead(204);
      response.end();
      return;
    }
    response.writeHead(404);
    response.end();
  });
});

server.listen(9000, '0.0.0.0');
