//! Integration tests: library behaviour and the HTTP API over a real socket.

use std::io::{Read, Write};
use std::net::{TcpListener, TcpStream};
use std::thread;

use serde_json::{json, Value};
use tariff_matcher::http::serve;
use tariff_matcher::manifest::{estimate, parse_csv, to_csv, ManifestRequest};

fn req(items: Value) -> ManifestRequest {
    serde_json::from_value(json!({ "items": items })).unwrap()
}

#[test]
fn customs_formula_matches_published_example() {
    // Clothing: 20% duty, 7% OPT, 12.5% VAT. US$100 item + US$10 freight at 6.7716.
    let r = estimate(&serde_json::from_value(json!({
        "items": [{ "description": "jeans", "value_usd": 100 }],
        "freight_usd": 10,
        "package_weight_lb": 2
    })).unwrap())
    .unwrap();
    let cif = 110.0 * 6.7716;
    let duty = cif * 0.20;
    let opt = cif * 0.07;
    let vat = (cif + duty + opt) * 0.125;
    let line = &r.lines[0];
    assert_eq!(line.category.as_deref(), Some("Clothing / apparel"));
    assert!((line.cif_ttd - tariff_matcher::freight::round2(cif)).abs() < 0.011);
    assert!((line.duty_ttd - tariff_matcher::freight::round2(duty)).abs() < 0.011);
    assert!((line.opt_ttd - tariff_matcher::freight::round2(opt)).abs() < 0.011);
    assert!((line.vat_ttd - tariff_matcher::freight::round2(vat)).abs() < 0.011);
    assert_eq!(r.freight_source, "supplied");
}

#[test]
fn quantity_multiplies_value_and_weight_allocates_freight() {
    let r = estimate(&req(json!([
        { "description": "dumbbells", "value_usd": 30, "weight_lb": 6, "quantity": 1 },
        { "description": "laptop", "value_usd": 500, "weight_lb": 2, "quantity": 2 }
    ])))
    .unwrap();
    assert_eq!(r.package_weight_lb, 10.0);
    assert_eq!(r.lines[1].value_usd, 1000.0);
    let f = r.totals.freight_usd;
    assert!((r.lines[0].freight_usd - (f * 0.6 * 100.0).round() / 100.0).abs() < 0.02);
    assert_eq!(r.lines[0].taxes_ttd, 0.0, "waived dumbbells carry no taxes");
    assert_eq!(r.lines[1].taxes_ttd, 0.0, "laptops are exempt");
    assert_eq!(r.totals.taxes_ttd, 0.0);
    assert!(!r.couriers.is_empty());
    let priced: Vec<f64> = r.couriers.iter().filter_map(|c| c.freight_plus_taxes_ttd).collect();
    assert!(priced.windows(2).all(|w| w[0] <= w[1]));
}

#[test]
fn explicit_category_overrides_classification() {
    let r = estimate(&req(json!([{ "description": "gift", "category": "books", "value_usd": 20, "weight_lb": 1 }]))).unwrap();
    assert_eq!(r.lines[0].category.as_deref(), Some("Books"));
    assert_eq!(r.lines[0].rates.as_ref().unwrap().duty_pct, 0.0);
    assert_eq!(r.lines[0].rates.as_ref().unwrap().opt_pct, 7.0);
}

#[test]
fn unmatched_lines_are_reported_not_taxed() {
    let r = estimate(&req(json!([
        { "description": "zzqxv", "value_usd": 10, "weight_lb": 1 },
        { "description": "perfume", "value_usd": 50, "weight_lb": 1 }
    ])))
    .unwrap();
    assert!(!r.lines[0].matched);
    assert_eq!(r.totals.unmatched_lines, 1);
    assert!(r.lines[1].taxes_ttd > 0.0);
    assert!(r.notes.iter().any(|n| n.contains("could not be classified")));
}

#[test]
fn invalid_manifests_are_rejected() {
    assert!(estimate(&req(json!([]))).is_err());
    assert!(estimate(&req(json!([{ "description": "", "weight_lb": 1 }]))).is_err());
    assert!(estimate(&req(json!([{ "description": "book", "value_usd": -1, "weight_lb": 1 }]))).is_err());
    assert!(estimate(&req(json!([{ "description": "book", "quantity": 0, "weight_lb": 1 }]))).is_err());
    assert!(estimate(&req(json!([{ "description": "book", "value_usd": 5 }]))).is_err(), "needs a weight or freight");
    assert!(estimate(&req(json!([{ "description": "book", "category": "spaceships", "weight_lb": 1 }]))).is_err());
    let bad_fx: ManifestRequest = serde_json::from_value(json!({ "items": [{ "description": "book", "weight_lb": 1 }], "fx_rate": 0 })).unwrap();
    assert!(estimate(&bad_fx).is_err());
}

#[test]
fn csv_parsing_handles_quotes_crlf_and_aliases() {
    let csv = "\u{feff}Description,Item_Value_USD,Weight_lb,Quantity,Category\r\n\"Shoes, running\",80,2.5,2,\r\nnovel,12,,1,Books\r\n";
    let lines = parse_csv(csv).unwrap();
    assert_eq!(lines.len(), 2);
    assert_eq!(lines[0].description, "Shoes, running");
    assert_eq!(lines[0].quantity, 2);
    assert_eq!(lines[0].weight_lb, Some(2.5));
    assert_eq!(lines[1].category.as_deref(), Some("Books"));
    assert!(parse_csv("value_usd\n1\n").is_err());
    assert!(parse_csv("description,value_usd\nbook,abc\n").is_err());
    assert!(parse_csv("description\n\"unterminated\n").is_err());
}

#[test]
fn csv_output_escapes_commas() {
    let lines = parse_csv("description,value_usd,weight_lb\n\"Dumbbells, rubber\",45,8\n").unwrap();
    let r = estimate(&ManifestRequest { items: lines, package_weight_lb: None, fx_rate: None, freight_usd: None, compare_couriers: Some(false) }).unwrap();
    let csv = to_csv(&r);
    assert!(csv.starts_with("line,description,"));
    assert!(csv.contains("\"Dumbbells, rubber\""));
    assert!(r.couriers.is_empty());
}

// ---- HTTP -----------------------------------------------------------------

fn start_server() -> u16 {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let port = listener.local_addr().unwrap().port();
    thread::spawn(move || serve(listener, "test", "*".into()));
    port
}

fn call(port: u16, method: &str, path: &str, body: &str, extra: &str) -> (u16, String, String) {
    let mut s = TcpStream::connect(("127.0.0.1", port)).unwrap();
    let req = format!(
        "{method} {path} HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\n{extra}Content-Length: {}\r\nConnection: close\r\n\r\n{body}",
        body.len()
    );
    s.write_all(req.as_bytes()).unwrap();
    let mut raw = String::new();
    s.read_to_string(&mut raw).unwrap();
    let status: u16 = raw.split_whitespace().nth(1).unwrap().parse().unwrap();
    let (head, body) = raw.split_once("\r\n\r\n").unwrap();
    (status, head.to_string(), body.to_string())
}

#[test]
fn http_endpoints() {
    let port = start_server();

    let (st, head, body) = call(port, "GET", "/healthz", "", "Origin: https://example.test\r\n");
    assert_eq!(st, 200);
    assert!(head.to_lowercase().contains("access-control-allow-origin: *"));
    assert_eq!(serde_json::from_str::<Value>(&body).unwrap()["status"], "ok");

    let (st, _, body) = call(port, "GET", "/readyz", "", "");
    assert_eq!(st, 200);
    assert!(serde_json::from_str::<Value>(&body).unwrap()["catalogue_entries"].as_u64().unwrap() >= 40);

    let (st, _, body) = call(port, "GET", "/api/v1/tariff/categories", "", "");
    assert_eq!(st, 200);
    assert_eq!(serde_json::from_str::<Value>(&body).unwrap()["categories"].as_array().unwrap().len(), 14);

    let (st, _, body) = call(port, "GET", "/api/v1/tariff/classify?description=kettle%20bells", "", "");
    // "kettle bells" is an alias of kettlebells.
    assert_eq!(st, 200, "{body}");
    let v: Value = serde_json::from_str(&body).unwrap();
    assert_eq!(v["best"]["category"], "Exercise equipment (duty & tax waived)");

    let (st, _, body) = call(port, "POST", "/api/v1/tariff/classify", r#"{"description":"treadmill","limit":2}"#, "");
    assert_eq!(st, 200);
    assert_eq!(serde_json::from_str::<Value>(&body).unwrap()["best"]["category"], "Exercise & fitness equipment");

    let (st, _, _) = call(port, "POST", "/api/v1/tariff/classify", r#"{"description":""}"#, "");
    assert_eq!(st, 400);
    let (st, _, _) = call(port, "POST", "/api/v1/tariff/classify", "not json", "");
    assert_eq!(st, 400);
    let (st, _, body) = call(port, "GET", "/api/v1/tariff/classify?q=zzqxv", "", "");
    assert_eq!(st, 200);
    assert_eq!(serde_json::from_str::<Value>(&body).unwrap()["matched"], false);
    let (st, _, _) = call(port, "GET", "/api/v1/tariff/classify?q=book&limit=50", "", "");
    assert_eq!(st, 400);

    let manifest = r#"{"items":[{"description":"sneakers","value_usd":80,"weight_lb":2},{"description":"phone case","value_usd":15,"weight_lb":0.5}]}"#;
    let (st, _, body) = call(port, "POST", "/api/v1/tariff/manifest", manifest, "");
    assert_eq!(st, 200, "{body}");
    let v: Value = serde_json::from_str(&body).unwrap();
    assert_eq!(v["lines"][0]["category"], "Footwear / shoes");
    assert_eq!(v["lines"][1]["category"], "Electronics / accessories");
    assert_eq!(v["couriers"].as_array().unwrap().len(), 12);

    let (st, head, body) = call(port, "POST", "/api/v1/tariff/manifest?format=csv", manifest, "");
    assert_eq!(st, 200);
    assert!(head.contains("text/csv"));
    assert!(body.starts_with("line,description"));

    let (st, head, body) = call(port, "POST", "/api/v1/tariff/manifest/csv?format=json", "description,value_usd,weight_lb\nwatch,120,0.5\n", "");
    assert_eq!(st, 200, "{body}");
    assert!(head.contains("application/json"));
    assert_eq!(serde_json::from_str::<Value>(&body).unwrap()["lines"][0]["category"], "Jewellery / watches");

    let (st, _, _) = call(port, "POST", "/api/v1/tariff/manifest", "{\"items\":[]}", "");
    assert_eq!(st, 400);

    let (st, _, _) = call(port, "GET", "/nope", "", "");
    assert_eq!(st, 404);
    let (st, _, _) = call(port, "DELETE", "/healthz", "", "");
    assert_eq!(st, 405);
    let (st, _, _) = call(port, "OPTIONS", "/api/v1/tariff/classify", "", "");
    assert_eq!(st, 204);

    let (st, _, body) = call(port, "GET", "/metrics", "", "");
    assert_eq!(st, 200);
    assert!(body.contains("tariff_matcher_requests_total"));
    assert!(body.contains("tariff_matcher_build_info{version=\"test\"} 1"));
}
