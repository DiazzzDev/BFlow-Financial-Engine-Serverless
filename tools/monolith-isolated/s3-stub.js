const http = require('node:http');
const deletedObjects = new Set();
const objects = new Map();

function objectKey(request) {
  const pathname = new URL(request.url, `http://${request.headers.host || 's3-stub'}`).pathname;
  const bucketPrefix = '/bflow-parity-unused/';
  if (pathname.startsWith(bucketPrefix)) return decodeURIComponent(pathname.slice(bucketPrefix.length));
  const host = (request.headers.host || '').split(':')[0];
  if (host.startsWith('bflow-parity-unused.')) return decodeURIComponent(pathname.replace(/^\/+/, ''));
  return decodeURIComponent(pathname.replace(/^\/+/, ''));
}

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
    objects.clear();
    response.writeHead(204);
    response.end();
    return;
  }

  const key = objectKey(request);
  const chunks = [];
  request.on('data', chunk => chunks.push(chunk));
  request.on('end', () => {
    if (request.method === 'PUT') {
      const body = Buffer.concat(chunks);
      objects.set(key, { body, contentType: request.headers['content-type'] || 'application/octet-stream' });
      response.writeHead(200, { etag: '"isolated-test-object"' });
      response.end();
      return;
    }
    if (request.method === 'HEAD') {
      const object = objects.get(key);
      if (!object) {
        response.writeHead(404);
        response.end();
        return;
      }
      response.writeHead(200, { 'content-type': object.contentType, 'content-length': object.body.length, etag: '"isolated-test-object"' });
      response.end();
      return;
    }
    if (request.method === 'GET') {
      const object = objects.get(key);
      if (!object) {
        response.writeHead(404);
        response.end();
        return;
      }
      let body = object.body;
      const range = /^bytes=(\d+)-(\d*)$/.exec(request.headers.range || '');
      if (range) {
        const start = Number(range[1]);
        const end = range[2] ? Number(range[2]) : body.length - 1;
        body = body.subarray(start, Math.min(end + 1, body.length));
        response.writeHead(206, { 'content-type': object.contentType, 'content-length': body.length, etag: '"isolated-test-object"', 'content-range': `bytes ${start}-${start + body.length - 1}/${object.body.length}` });
        response.end(body);
        return;
      }
      response.writeHead(200, { 'content-type': object.contentType, 'content-length': body.length, etag: '"isolated-test-object"' });
      response.end(body);
      return;
    }
    if (request.method === 'DELETE') {
      deletedObjects.add(key);
      objects.delete(key);
      response.writeHead(204);
      response.end();
      return;
    }
    response.writeHead(404);
    response.end();
  });
});

server.listen(9000, '0.0.0.0');
