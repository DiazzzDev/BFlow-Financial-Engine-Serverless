const http = require('node:http');
const deletedObjects = new Set();

const server = http.createServer((request, response) => {
  if (request.url === '/health') {
    response.writeHead(200, { 'content-type': 'text/plain' });
    response.end('ok');
    return;
  }

  if (request.url === '/__deleted') {
    response.writeHead(200, { 'content-type': 'application/json' });
    response.end(JSON.stringify([...deletedObjects].sort()));
    return;
  }

  if (request.url === '/__reset' && request.method === 'POST') {
    deletedObjects.clear();
    response.writeHead(204);
    response.end();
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
      const pathname = new URL(request.url, 'http://s3-stub').pathname;
      const bucketPrefix = '/bflow-parity-unused/';
      const objectKey = pathname.startsWith(bucketPrefix)
        ? pathname.slice(bucketPrefix.length)
        : pathname.replace(/^\/+/, '');
      deletedObjects.add(decodeURIComponent(objectKey));
      response.writeHead(204);
      response.end();
      return;
    }
    response.writeHead(404);
    response.end();
  });
});

server.listen(9000, '0.0.0.0');
