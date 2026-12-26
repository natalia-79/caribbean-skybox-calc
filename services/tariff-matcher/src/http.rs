//! Minimal HTTP/1.1 server built on the standard library.

use std::collections::HashMap;
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::Arc;
use std::thread;
use std::time::{Duration, Instant};

use serde::Deserialize;
use serde_json::{json, Value};

use crate::catalog::{CATEGORIES, ENTRIES};
use crate::classify::{classify, MAX_QUERY_CHARS};
use crate::manifest::{estimate, parse_csv, to_csv, ManifestLine, ManifestRequest};

/// Largest accepted request body (1 MiB).
pub const MAX_BODY: usize = 1024 * 1024;
const MAX_HEADER_BYTES: usize = 16 * 1024;


#[derive(Default)]
pub struct Metrics {
    pub requests: AtomicU64,
    pub classify: AtomicU64,
    pub manifest: AtomicU64,
    pub errors: AtomicU64,
    started: Option<Instant>,
}

impl Metrics {
    pub fn new() -> Self {
        Metrics { started: Some(Instant::now()), ..Default::default() }
    }
}

pub struct Response {
    pub status: u16,
    pub content_type: &'static str,
    pub body: String,
}

impl Response {
    fn json(status: u16, value: Value) -> Self {
        Response { status, content_type: "application/json; charset=utf-8", body: value.to_string() }
    }
    fn error(status: u16, message: impl Into<String>) -> Self {
        Response::json(status, json!({ "error": message.into() }))
    }
}

pub struct Request {
    pub method: String,
    pub path: String,
    pub query: HashMap<String, String>,
    pub headers: HashMap<String, String>,
    pub body: String,
}

fn percent_decode(s: &str) -> String {
    let bytes = s.as_bytes();
    let mut out = Vec::with_capacity(bytes.len());
    let mut i = 0;
    while i < bytes.len() {
        match bytes[i] {
            b'+' => out.push(b' '),
            b'%' if i + 2 < bytes.len() => {
                let hex = std::str::from_utf8(&bytes[i + 1..i + 3]).ok().and_then(|h| u8::from_str_radix(h, 16).ok());
                match hex {
                    Some(b) => {
                        out.push(b);
                        i += 2;
                    }
                    None => out.push(b'%'),
                }
            }
            b => out.push(b),
        }
        i += 1;
    }
    String::from_utf8_lossy(&out).into_owned()
}

pub fn parse_query(q: &str) -> HashMap<String, String> {
    q.split('&')
        .filter(|p| !p.is_empty())
        .map(|p| {
            let (k, v) = p.split_once('=').unwrap_or((p, ""));
            (percent_decode(k), percent_decode(v))
        })
        .collect()
}

fn read_request(stream: &TcpStream) -> Result<Request, Response> {
    let mut reader = BufReader::new(stream);
    let mut line = String::new();
    reader.read_line(&mut line).map_err(|_| Response::error(400, "could not read request"))?;
    let mut parts = line.split_whitespace();
    let method = parts.next().unwrap_or("").to_string();
    let target = parts.next().unwrap_or("").to_string();
    if method.is_empty() || target.is_empty() {
        return Err(Response::error(400, "malformed request line"));
    }
    let (path, query) = match target.split_once('?') {
        Some((p, q)) => (p.to_string(), parse_query(q)),
        None => (target.clone(), HashMap::new()),
    };
    let mut headers = HashMap::new();
    let mut header_bytes = 0;
    loop {
        let mut h = String::new();
        let n = reader.read_line(&mut h).map_err(|_| Response::error(400, "could not read headers"))?;
        if n == 0 || h == "\r\n" || h == "\n" {
            break;
        }
        header_bytes += n;
        if header_bytes > MAX_HEADER_BYTES {
            return Err(Response::error(431, "request headers too large"));
        }
        if let Some((k, v)) = h.split_once(':') {
            headers.insert(k.trim().to_ascii_lowercase(), v.trim().to_string());
        }
    }
    if headers.contains_key("transfer-encoding") {
        return Err(Response::error(411, "chunked transfer encoding is not supported; send Content-Length"));
    }
    let len: usize = match headers.get("content-length") {
        Some(v) => v.parse().map_err(|_| Response::error(400, "invalid Content-Length"))?,
        None => 0,
    };
    if len > MAX_BODY {
        return Err(Response::error(413, "request body too large"));
    }
    let mut body = vec![0u8; len];
    reader.read_exact(&mut body).map_err(|_| Response::error(400, "could not read request body"))?;
    let body = String::from_utf8(body).map_err(|_| Response::error(400, "request body must be UTF-8"))?;
    Ok(Request { method, path, query, headers, body })
}

fn status_text(code: u16) -> &'static str {
    match code {
        200 => "OK",
        204 => "No Content",
        400 => "Bad Request",
        404 => "Not Found",
        405 => "Method Not Allowed",
        411 => "Length Required",
        413 => "Payload Too Large",
        431 => "Request Header Fields Too Large",
        _ => "Internal Server Error",
    }
}

fn cors_origin(req_origin: Option<&String>, allowed: &str) -> Option<String> {
    if allowed.trim() == "*" {
        return Some("*".to_string());
    }
    let origin = req_origin?;
    allowed.split(',').map(str::trim).find(|a| *a == origin).map(str::to_string)
}

fn write_response(stream: &mut TcpStream, resp: &Response, cors: Option<String>, head_only: bool) -> std::io::Result<()> {
    let mut head = format!(
        "HTTP/1.1 {} {}\r\nContent-Type: {}\r\nContent-Length: {}\r\nConnection: close\r\nX-Content-Type-Options: nosniff\r\nCache-Control: no-store\r\n",
        resp.status,
        status_text(resp.status),
        resp.content_type,
        resp.body.len()
    );
    if let Some(origin) = cors {
        head.push_str(&format!("Access-Control-Allow-Origin: {origin}\r\nAccess-Control-Allow-Methods: GET, POST, OPTIONS\r\nAccess-Control-Allow-Headers: Content-Type\r\nVary: Origin\r\n"));
    }
    head.push_str("\r\n");
    stream.write_all(head.as_bytes())?;
    if !head_only {
        stream.write_all(resp.body.as_bytes())?;
    }
    stream.flush()
}

fn parse_limit(v: Option<&String>) -> Result<usize, String> {
    match v {
        None => Ok(3),
        Some(s) => {
            let n: usize = s.parse().map_err(|_| "limit must be a whole number between 1 and 10".to_string())?;
            if !(1..=10).contains(&n) {
                return Err("limit must be a whole number between 1 and 10".to_string());
            }
            Ok(n)
        }
    }
}

fn match_json(m: &crate::classify::Match) -> Value {
    json!({
        "item": m.item,
        "category": m.category,
        "why": m.why,
        "duty_pct": m.rates.duty_pct,
        "opt_pct": m.rates.opt_pct,
        "vat_pct": m.rates.vat_pct,
        "custom": m.custom,
        "score": crate::freight::round2(m.score),
        "confidence": crate::freight::round2(m.score) / 100.0,
        "hs_hint": m.hs_hint,
    })
}

/// Classifies a description and builds the JSON payload.
pub fn classify_payload(query: &str, limit: usize) -> Result<Value, String> {
    let q = query.trim();
    if q.is_empty() {
        return Err("description is required".into());
    }
    if q.chars().count() > MAX_QUERY_CHARS {
        return Err(format!("description must be at most {MAX_QUERY_CHARS} characters"));
    }
    let matches = classify(q, limit);
    Ok(json!({
        "query": q,
        "matched": !matches.is_empty(),
        "best": matches.first().map(match_json),
        "matches": matches.iter().map(match_json).collect::<Vec<_>>(),
    }))
}

#[derive(Deserialize)]
struct ClassifyBody {
    #[serde(default, alias = "q", alias = "query")]
    description: Option<String>,
    #[serde(default)]
    limit: Option<usize>,
}

fn categories_payload() -> Value {
    let cats: Vec<Value> = CATEGORIES
        .iter()
        .map(|c| {
            let items: Vec<&str> = ENTRIES.iter().filter(|e| e.category == c.name).map(|e| e.item).collect();
            json!({
                "category": c.name,
                "duty_pct": c.rates.duty_pct,
                "opt_pct": c.rates.opt_pct,
                "vat_pct": c.rates.vat_pct,
                "hs_hint": c.hs_hint,
                "example_items": items,
            })
        })
        .collect();
    json!({ "categories": cats, "catalogue_entries": ENTRIES.len() })
}

fn manifest_response(req: ManifestRequest, csv: bool) -> Response {
    match estimate(&req) {
        Ok(result) if csv => Response { status: 200, content_type: "text/csv; charset=utf-8", body: to_csv(&result) },
        Ok(result) => Response::json(200, serde_json::to_value(result).unwrap_or(Value::Null)),
        Err(e) => Response::error(400, e),
    }
}

fn metrics_body(m: &Metrics, version: &str) -> String {
    let uptime = m.started.map(|s| s.elapsed().as_secs()).unwrap_or(0);
    format!(
        "# HELP tariff_matcher_requests_total HTTP requests handled.\n# TYPE tariff_matcher_requests_total counter\ntariff_matcher_requests_total {}\n# HELP tariff_matcher_classify_requests_total Classification requests.\n# TYPE tariff_matcher_classify_requests_total counter\ntariff_matcher_classify_requests_total {}\n# HELP tariff_matcher_manifest_requests_total Manifest estimation requests.\n# TYPE tariff_matcher_manifest_requests_total counter\ntariff_matcher_manifest_requests_total {}\n# HELP tariff_matcher_errors_total Responses with a 4xx or 5xx status.\n# TYPE tariff_matcher_errors_total counter\ntariff_matcher_errors_total {}\n# HELP tariff_matcher_uptime_seconds Seconds since start.\n# TYPE tariff_matcher_uptime_seconds gauge\ntariff_matcher_uptime_seconds {}\n# HELP tariff_matcher_build_info Build information.\n# TYPE tariff_matcher_build_info gauge\ntariff_matcher_build_info{{version=\"{version}\"}} 1\n",
        m.requests.load(Ordering::Relaxed),
        m.classify.load(Ordering::Relaxed),
        m.manifest.load(Ordering::Relaxed),
        m.errors.load(Ordering::Relaxed),
        uptime,
        version = version,
    )
}

/// Routes a parsed request to a response.
pub fn route(req: &Request, metrics: &Metrics, version: &str) -> Response {
    let method = req.method.as_str();
    let path = req.path.trim_end_matches('/');
    let path = if path.is_empty() { "/" } else { path };
    let wants_csv = req.query.get("format").map(|f| f.eq_ignore_ascii_case("csv")).unwrap_or(false)
        || req.headers.get("accept").map(|a| a.contains("text/csv")).unwrap_or(false);

    match (method, path) {
        ("OPTIONS", _) => Response { status: 204, content_type: "text/plain", body: String::new() },
        ("GET" | "HEAD", "/healthz") => Response::json(200, json!({ "status": "ok", "service": "tariff-matcher", "version": version })),
        ("GET" | "HEAD", "/readyz") => Response::json(200, json!({ "status": "ready", "catalogue_entries": ENTRIES.len() })),
        ("GET" | "HEAD", "/metrics") => Response { status: 200, content_type: "text/plain; version=0.0.4; charset=utf-8", body: metrics_body(metrics, version) },
        ("GET" | "HEAD", "/") => Response::json(200, json!({
            "service": "tariff-matcher",
            "version": version,
            "endpoints": [
                "GET /healthz", "GET /readyz", "GET /metrics",
                "GET /api/v1/tariff/categories",
                "GET /api/v1/tariff/classify?description=...",
                "POST /api/v1/tariff/classify",
                "POST /api/v1/tariff/manifest",
                "POST /api/v1/tariff/manifest/csv"
            ]
        })),
        ("GET" | "HEAD", "/api/v1/tariff/categories") => Response::json(200, categories_payload()),
        ("GET" | "HEAD", "/api/v1/tariff/classify") => {
            metrics.classify.fetch_add(1, Ordering::Relaxed);
            let q = req.query.get("description").or_else(|| req.query.get("q")).cloned().unwrap_or_default();
            match parse_limit(req.query.get("limit")).and_then(|l| classify_payload(&q, l)) {
                Ok(v) => Response::json(200, v),
                Err(e) => Response::error(400, e),
            }
        }
        ("POST", "/api/v1/tariff/classify") => {
            metrics.classify.fetch_add(1, Ordering::Relaxed);
            let body: ClassifyBody = match serde_json::from_str(if req.body.trim().is_empty() { "{}" } else { &req.body }) {
                Ok(b) => b,
                Err(e) => return Response::error(400, format!("invalid JSON body: {e}")),
            };
            let limit = match body.limit {
                Some(l) if (1..=10).contains(&l) => l,
                Some(_) => return Response::error(400, "limit must be a whole number between 1 and 10"),
                None => 3,
            };
            match classify_payload(body.description.as_deref().unwrap_or(""), limit) {
                Ok(v) => Response::json(200, v),
                Err(e) => Response::error(400, e),
            }
        }
        ("POST", "/api/v1/tariff/manifest") => {
            metrics.manifest.fetch_add(1, Ordering::Relaxed);
            match serde_json::from_str::<ManifestRequest>(&req.body) {
                Ok(m) => manifest_response(m, wants_csv),
                Err(e) => Response::error(400, format!("invalid JSON body: {e}")),
            }
        }
        ("POST", "/api/v1/tariff/manifest/csv") => {
            metrics.manifest.fetch_add(1, Ordering::Relaxed);
            let lines: Result<Vec<ManifestLine>, String> = parse_csv(&req.body);
            match lines {
                Ok(items) => {
                    let num = |k: &str| -> Result<Option<f64>, String> {
                        match req.query.get(k) {
                            Some(v) => v.parse::<f64>().map(Some).map_err(|_| format!("{k} must be a number")),
                            None => Ok(None),
                        }
                    };
                    let built = (|| {
                        Ok::<_, String>(ManifestRequest {
                            items,
                            package_weight_lb: num("package_weight_lb")?,
                            fx_rate: num("fx_rate")?,
                            freight_usd: num("freight_usd")?,
                            compare_couriers: None,
                        })
                    })();
                    match built {
                        Ok(m) => manifest_response(m, wants_csv || !req.query.get("format").map(|f| f == "json").unwrap_or(false)),
                        Err(e) => Response::error(400, e),
                    }
                }
                Err(e) => Response::error(400, e),
            }
        }
        (_, "/healthz" | "/readyz" | "/metrics" | "/" | "/api/v1/tariff/categories" | "/api/v1/tariff/classify" | "/api/v1/tariff/manifest" | "/api/v1/tariff/manifest/csv") => {
            Response::error(405, "method not allowed")
        }
        _ => Response::error(404, "not found"),
    }
}

fn handle(mut stream: TcpStream, metrics: &Metrics, version: &str, cors_allowed: &str) {
    let _ = stream.set_read_timeout(Some(Duration::from_secs(15)));
    let _ = stream.set_write_timeout(Some(Duration::from_secs(15)));
    metrics.requests.fetch_add(1, Ordering::Relaxed);
    let (resp, origin, head_only) = match read_request(&stream) {
        Ok(req) => {
            let origin = req.headers.get("origin").cloned();
            let head_only = req.method == "HEAD";
            (route(&req, metrics, version), origin, head_only)
        }
        Err(resp) => (resp, None, false),
    };
    if resp.status >= 400 {
        metrics.errors.fetch_add(1, Ordering::Relaxed);
    }
    let cors = cors_origin(origin.as_ref(), cors_allowed);
    let _ = write_response(&mut stream, &resp, cors, head_only);
}

/// Serves HTTP on `listener` until the process exits. Each connection is
/// handled on its own thread.
pub fn serve(listener: TcpListener, version: &'static str, cors_allowed: String) {
    let metrics = Arc::new(Metrics::new());
    let cors = Arc::new(cors_allowed);
    for stream in listener.incoming() {
        match stream {
            Ok(stream) => {
                let metrics = Arc::clone(&metrics);
                let cors = Arc::clone(&cors);
                thread::spawn(move || handle(stream, &metrics, version, &cors));
            }
            Err(e) => eprintln!("{{\"level\":\"warn\",\"msg\":\"accept failed\",\"error\":\"{e}\"}}"),
        }
    }
}
