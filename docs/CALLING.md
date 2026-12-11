# Calling `go-pdf-generator` From Applications

All `/api/v1/*` endpoints require `X-API-Key: <API_KEY>` and `Content-Type: application/json` (`POST` requests). Use `Content-Encoding: gzip` for large payloads (> 1 MB).

---

## 1. cURL (Gzip + `subsidiary_ledger_mu`)

```bash
gzip -c payload.json | curl -X POST http://localhost:8484/api/v1/reports \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -H "Content-Encoding: gzip" \
  --data-binary @- \
  -o report.pdf
```

---

## 2. PHP 7.1+ / Laravel (Zero-`json_decode` Streaming Passthrough)

Use this pattern when your backend fetches a large JSON object (`{"model":[...],"countAcc":0,"nameAcc":[]}`) from an upstream service and relays the rendered PDF directly to the browser without decoding the big array in PHP memory.

### `config/services.php` (safe with `php artisan config:cache`)

```php
'pdf_service' => [
    'url'     => env('PDF_SERVICE_URL', 'http://127.0.0.1:8484'),
    'api_key' => env('PDF_SERVICE_API_KEY', ''),
],
```

### Controller Snippet

```php
set_time_limit(360);

$stream = $responseData->getBody();
if ($stream->isSeekable()) {
    $stream->rewind();
}
$rawTrimmed = ltrim($stream->getContents(), " \t\n\r\0\x0B\xEF\xBB\xBF");
if ($rawTrimmed === '' || $rawTrimmed[0] !== '{') {
    abort(502, 'Invalid JSON from upstream service');
}

// Optional: base64 logo
$logoPath = public_path('images/logo.png');
$logoBase64 = is_file($logoPath) ? base64_encode(file_get_contents($logoPath)) : '';

// Prepend metadata onto raw JSON object without json_decode().
// Switch 'template' to 'journal_memorial' for the Journal Memorial Report (sDate/date optional).
$prefix = json_encode(array(
    'template'        => 'subsidiary_ledger_mu',
    'sDate'           => $sDate,
    'date'            => $eDate,
    'paper'           => 'A4',        // 'A4' or 'A3'
    'orientation'     => 'landscape', // 'landscape' or 'portrait'
    'disposition'     => 'inline',    // 'inline' (preview) or 'attachment' (download)
    'output_filename' => 'report.pdf',
    'logo'            => $logoBase64,
), JSON_UNESCAPED_SLASHES);

$payload = substr($prefix, 0, -1) . ',' . substr($rawTrimmed, 1);
unset($prefix, $rawTrimmed);

$compressed = gzencode($payload, 6);
unset($payload);
if ($compressed === false) {
    abort(500, 'Failed to compress PDF payload');
}

$ch = curl_init(rtrim(config('services.pdf_service.url'), '/') . '/api/v1/reports');
$statusCode = 0;
$headersSent = false;
$errBody = '';

curl_setopt_array($ch, array(
    CURLOPT_POST           => true,
    CURLOPT_POSTFIELDS     => $compressed,
    CURLOPT_CONNECTTIMEOUT => 10,
    CURLOPT_TIMEOUT        => 360,
    CURLOPT_HTTPHEADER     => array(
        'X-API-Key: ' . config('services.pdf_service.api_key'),
        'Content-Type: application/json',
        'Content-Encoding: gzip',
        'Content-Length: ' . strlen($compressed),
    ),
    CURLOPT_HEADERFUNCTION => function ($curl, $line) use (&$statusCode) {
        if (preg_match('/^HTTP\/\S+\s+(\d{3})/', $line, $m)) {
            $statusCode = (int) $m[1];
        }
        return strlen($line);
    },
    CURLOPT_WRITEFUNCTION => function ($curl, $chunk) use (&$statusCode, &$headersSent, &$errBody) {
        if ($statusCode !== 200) {
            if (strlen($errBody) < 4096) {
                $errBody .= $chunk;
            }
            return strlen($chunk);
        }
        if (!$headersSent) {
            $headersSent = true;
            header('Content-Type: application/pdf');
            header('Content-Disposition: inline; filename="report.pdf"');
        }
        echo $chunk;
        if (ob_get_level() > 0) {
            @ob_flush();
        }
        flush();
        return strlen($chunk);
    },
));

$ok = curl_exec($ch);
$curlErr = curl_error($ch);
if ($statusCode === 0) {
    $statusCode = (int) curl_getinfo($ch, CURLINFO_HTTP_CODE);
}
curl_close($ch);
unset($compressed);

if ($ok === false) {
    \Log::error('PDF microservice connection failed', array('error' => $curlErr));
    abort(502, 'PDF service unreachable');
}
if ($statusCode !== 200) {
    \Log::error('PDF microservice error', array('status' => $statusCode, 'body' => $errBody));
    abort($statusCode === 503 ? 503 : 502, 'PDF generation failed');
}

return response('', 200);
```

---

## 3. Node.js (`fetch` + `zlib.gzipSync`)

```js
import { gzipSync } from "node:zlib";
import { writeFileSync } from "node:fs";

const body = gzipSync(Buffer.from(JSON.stringify({
  template: "department_ledger",
  meta: { sDate: "2026-02-01", date: "2026-02-06" },
  data: [
    { date: "2026-02-01", department: "Finance", description: "Petty cash", debit: "500000", credit: "0" }
  ]
})));

const res = await fetch("http://localhost:8484/api/v1/reports", {
  method: "POST",
  headers: {
    "X-API-Key": process.env.PDF_SERVICE_API_KEY,
    "Content-Type": "application/json",
    "Content-Encoding": "gzip",
  },
  body,
});

if (!res.ok) throw new Error(`go-pdf-generator ${res.status}: ${await res.text()}`);
writeFileSync("report.pdf", Buffer.from(await res.arrayBuffer()));
```

---

## 4. Reverse Proxy Timeouts (Large 50k+ Row Reports)

If your calling app sits behind Nginx or Apache, raise the report route timeout to match `go-pdf-generator`'s `WriteTimeout` (`300s`):

- **Nginx:** `proxy_read_timeout 360s; proxy_buffering off;`
- **Apache:** `Timeout 360` / `ProxyTimeout 360`
