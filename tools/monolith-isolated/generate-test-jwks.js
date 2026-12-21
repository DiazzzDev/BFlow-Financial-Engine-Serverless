const fs = require("node:fs");
const path = require("node:path");
const { createPublicKey, generateKeyPairSync } = require("node:crypto");

const outputDirectory = path.join(__dirname, "generated");
const { privateKey, publicKey } = generateKeyPairSync("rsa", {
  modulusLength: 2048,
  publicExponent: 0x10001,
  privateKeyEncoding: { type: "pkcs1", format: "pem" },
  publicKeyEncoding: { type: "spki", format: "pem" },
});
const jwk = createPublicKey(publicKey).export({ format: "jwk" });
jwk.alg = "RS256";
jwk.use = "sig";
jwk.kid = "bflow-parity-test";

fs.mkdirSync(outputDirectory, { recursive: true });
fs.writeFileSync(path.join(outputDirectory, "private.pem"), privateKey, { mode: 0o600 });
fs.writeFileSync(path.join(outputDirectory, "jwks.json"), JSON.stringify({ keys: [jwk] }));
