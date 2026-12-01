// Stands in for Meta's Graph API: records every outgoing WhatsApp message.
import http from "http"; import fs from "fs";
const out = process.argv[2]; fs.writeFileSync(out, "");
http.createServer((req, res) => { let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
  fs.appendFileSync(out, JSON.stringify({ path: req.url, auth: req.headers.authorization, body: JSON.parse(b || "{}") }) + "\n");
  res.writeHead(200, { "Content-Type": "application/json" }); res.end('{"messages":[{"id":"wamid.x"}]}'); }); }).listen(19900, "127.0.0.1");
