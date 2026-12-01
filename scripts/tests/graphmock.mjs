// Stands in for Meta's Graph API (WhatsApp Cloud API) on 127.0.0.1:19900.
// - POST /{phone-id}/messages   records each outgoing message
// - POST /{phone-id}/media      records an uploaded document, returns a media id
// - GET  /{media-id}            media metadata for incoming files (fixtures)
// - GET  /bytes/{media-id}      the file itself (requires the bearer token)
// Usage: node graphmock.mjs <sent.jsonl> [fixtures-dir]
//   fixtures-dir may hold bill-ganesh.png (media id "bill1") and statement.csv ("stmt1").
import http from "http"; import fs from "fs"; import path from "path";
const out = process.argv[2], fx = process.argv[3]; fs.writeFileSync(out, "");
const media = { bill1: ["bill-ganesh.png", "image/png"], stmt1: ["statement.csv", "text/csv"] };
let uploads = 0;
const rec = (o) => fs.appendFileSync(out, JSON.stringify(o) + "\n");
http.createServer((req, res) => {
  const chunks = []; req.on("data", (c) => chunks.push(c)); req.on("end", () => {
    const raw = Buffer.concat(chunks), url = req.url.split("?")[0], json = (o, code = 200) => { res.writeHead(code, { "Content-Type": "application/json" }); res.end(JSON.stringify(o)); };
    if (req.method === "POST" && url.endsWith("/media")) {
      const s = raw.toString("latin1"); uploads++;
      rec({ path: url, kind: "upload", auth: req.headers.authorization, bytes: raw.length,
        filename: (s.match(/filename="([^"]*)"/) || [])[1], type: (s.match(/name="type"\r\n\r\n([^\r]*)/) || [])[1], xlsx: s.includes("PK\x03\x04") });
      return json({ id: "media-" + uploads });
    }
    if (req.method === "POST") { rec({ path: url, auth: req.headers.authorization, body: JSON.parse(raw.toString() || "{}") }); return json({ messages: [{ id: "wamid.x" }] }); }
    const id = url.replace(/^\/(bytes\/)?/, "");
    const m = media[id], file = m && fx && path.join(fx, m[0]);
    if (!file || !fs.existsSync(file)) return json({ error: { code: 100, message: "unknown media" } }, 404);
    if (req.headers.authorization !== "Bearer test-access") return json({ error: { code: 190, message: "bad token" } }, 401);
    if (url.startsWith("/bytes/")) { res.writeHead(200, { "Content-Type": m[1] }); return res.end(fs.readFileSync(file)); }
    return json({ url: "http://127.0.0.1:19900/bytes/" + id, mime_type: m[1], file_size: fs.statSync(file).size, id });
  });
}).listen(19900, "127.0.0.1");
