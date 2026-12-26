//! tariff-matcher CLI and HTTP server.
//!
//! Usage:
//!   tariff-matcher serve [--port PORT] [--bind ADDR]
//!   tariff-matcher classify <description> [--limit N] [--json]
//!   tariff-matcher manifest <file.csv|file.json|-> [--fx RATE] [--weight LB] [--freight USD] [--format json|csv]
//!   tariff-matcher categories [--json]
//!   tariff-matcher --healthcheck
//!   tariff-matcher --version

use std::io::{Read, Write};
use std::net::{TcpListener, TcpStream};
use std::process::ExitCode;
use std::time::Duration;

use serde_json::json;
use tariff_matcher::catalog::CATEGORIES;
use tariff_matcher::http::{classify_payload, serve};
use tariff_matcher::manifest::{estimate, parse_csv, to_csv, ManifestRequest};
use tariff_matcher::VERSION;

const USAGE: &str = "tariff-matcher - LandedTT T&T customs tariff classification

Usage:
  tariff-matcher serve [--port PORT] [--bind ADDR]
  tariff-matcher classify <description> [--limit N] [--json]
  tariff-matcher manifest <file.csv|file.json|-> [--fx RATE] [--weight LB] [--freight USD] [--format json|csv]
  tariff-matcher categories [--json]
  tariff-matcher --healthcheck
  tariff-matcher --version

Environment:
  PORT                   listen port for serve (default 8082)
  TARIFF_MATCHER_ADDR    full listen address, overrides PORT
  CORS_ALLOWED_ORIGINS   comma-separated allowed origins (default *)
";

fn flag_value(args: &[String], name: &str) -> Option<String> {
    args.iter().position(|a| a == name).and_then(|i| args.get(i + 1)).cloned()
}

fn fail(msg: impl std::fmt::Display) -> ExitCode {
    eprintln!("error: {msg}");
    ExitCode::from(1)
}

fn cmd_serve(args: &[String]) -> ExitCode {
    let port = flag_value(args, "--port").or_else(|| std::env::var("PORT").ok()).unwrap_or_else(|| "8082".into());
    let addr = flag_value(args, "--bind")
        .map(|b| format!("{b}:{port}"))
        .or_else(|| std::env::var("TARIFF_MATCHER_ADDR").ok())
        .unwrap_or_else(|| format!("0.0.0.0:{port}"));
    let cors = std::env::var("CORS_ALLOWED_ORIGINS").unwrap_or_else(|_| "*".into());
    let listener = match TcpListener::bind(&addr) {
        Ok(l) => l,
        Err(e) => return fail(format!("cannot listen on {addr}: {e}")),
    };
    println!("{{\"level\":\"info\",\"msg\":\"tariff-matcher listening\",\"addr\":\"{addr}\",\"version\":\"{VERSION}\"}}");
    let _ = std::io::stdout().flush();
    serve(listener, VERSION, cors);
    ExitCode::SUCCESS
}

fn cmd_classify(args: &[String]) -> ExitCode {
    let limit = match flag_value(args, "--limit") {
        Some(v) => match v.parse::<usize>() {
            Ok(n) if (1..=10).contains(&n) => n,
            _ => return fail("--limit must be between 1 and 10"),
        },
        None => 3,
    };
    let mut words = Vec::new();
    let mut skip = false;
    for a in args {
        if skip {
            skip = false;
            continue;
        }
        if a == "--limit" {
            skip = true;
            continue;
        }
        if a.starts_with("--") {
            continue;
        }
        words.push(a.as_str());
    }
    let query = words.join(" ");
    match classify_payload(&query, limit) {
        Ok(v) => {
            if args.iter().any(|a| a == "--json") {
                println!("{}", serde_json::to_string_pretty(&v).unwrap());
            } else if v["matched"] == json!(false) {
                println!("No catalogue match for \"{}\". Choose a category manually.", query.trim());
            } else {
                for m in v["matches"].as_array().into_iter().flatten() {
                    println!(
                        "{} -> {} | duty {}% | OPT {}% | VAT {}%{} | score {} | HS {}",
                        m["item"].as_str().unwrap_or(""),
                        m["category"].as_str().unwrap_or(""),
                        m["duty_pct"],
                        m["opt_pct"],
                        m["vat_pct"],
                        if m["custom"] == json!(true) { " (custom rates)" } else { "" },
                        m["score"],
                        m["hs_hint"].as_str().unwrap_or(""),
                    );
                    println!("    {}", m["why"].as_str().unwrap_or(""));
                }
            }
            ExitCode::SUCCESS
        }
        Err(e) => fail(e),
    }
}

fn read_input(path: &str) -> std::io::Result<String> {
    if path == "-" {
        let mut s = String::new();
        std::io::stdin().read_to_string(&mut s)?;
        Ok(s)
    } else {
        std::fs::read_to_string(path)
    }
}

fn cmd_manifest(args: &[String]) -> ExitCode {
    let flags = ["--fx", "--weight", "--freight", "--format"];
    let path = args.iter().enumerate().find(|(i, a)| {
        !a.starts_with("--") && !(*i > 0 && flags.contains(&args[i - 1].as_str()))
    });
    let Some((_, path)) = path else {
        return fail("manifest requires a CSV or JSON file path (or - for stdin)");
    };
    let text = match read_input(path) {
        Ok(t) => t,
        Err(e) => return fail(format!("cannot read {path}: {e}")),
    };
    let parse_num = |name: &str| -> Result<Option<f64>, String> {
        match flag_value(args, name) {
            Some(v) => v.parse::<f64>().map(Some).map_err(|_| format!("{name} must be a number")),
            None => Ok(None),
        }
    };
    let (fx, weight, freight) = match (parse_num("--fx"), parse_num("--weight"), parse_num("--freight")) {
        (Ok(a), Ok(b), Ok(c)) => (a, b, c),
        (Err(e), _, _) | (_, Err(e), _) | (_, _, Err(e)) => return fail(e),
    };
    let trimmed = text.trim_start();
    let req = if trimmed.starts_with('{') {
        match serde_json::from_str::<ManifestRequest>(trimmed) {
            Ok(mut r) => {
                if fx.is_some() {
                    r.fx_rate = fx;
                }
                if weight.is_some() {
                    r.package_weight_lb = weight;
                }
                if freight.is_some() {
                    r.freight_usd = freight;
                }
                r
            }
            Err(e) => return fail(format!("invalid JSON manifest: {e}")),
        }
    } else {
        match parse_csv(&text) {
            Ok(items) => ManifestRequest { items, package_weight_lb: weight, fx_rate: fx, freight_usd: freight, compare_couriers: None },
            Err(e) => return fail(e),
        }
    };
    let format = flag_value(args, "--format").unwrap_or_else(|| "json".into());
    match estimate(&req) {
        Ok(result) => {
            match format.as_str() {
                "csv" => print!("{}", to_csv(&result)),
                "json" => println!("{}", serde_json::to_string_pretty(&result).unwrap()),
                other => return fail(format!("unknown --format {other}; use json or csv")),
            }
            ExitCode::SUCCESS
        }
        Err(e) => fail(e),
    }
}

fn cmd_categories(args: &[String]) -> ExitCode {
    if args.iter().any(|a| a == "--json") {
        let cats: Vec<_> = CATEGORIES
            .iter()
            .map(|c| json!({ "category": c.name, "duty_pct": c.rates.duty_pct, "opt_pct": c.rates.opt_pct, "vat_pct": c.rates.vat_pct, "hs_hint": c.hs_hint }))
            .collect();
        println!("{}", serde_json::to_string_pretty(&cats).unwrap());
    } else {
        for c in CATEGORIES {
            println!("{:<42} duty {:>5}%  OPT {:>4}%  VAT {:>5}%  HS {}", c.name, c.rates.duty_pct, c.rates.opt_pct, c.rates.vat_pct, c.hs_hint);
        }
    }
    ExitCode::SUCCESS
}

/// Probes the local server's /healthz endpoint; used by container HEALTHCHECK.
fn cmd_healthcheck() -> ExitCode {
    let port = std::env::var("PORT").unwrap_or_else(|_| "8082".into());
    let addr = format!("127.0.0.1:{port}");
    let Ok(sock) = addr.parse() else {
        return ExitCode::from(1);
    };
    let Ok(mut stream) = TcpStream::connect_timeout(&sock, Duration::from_secs(2)) else {
        return ExitCode::from(1);
    };
    let _ = stream.set_read_timeout(Some(Duration::from_secs(2)));
    if stream.write_all(b"GET /healthz HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n").is_err() {
        return ExitCode::from(1);
    }
    let mut buf = String::new();
    if stream.read_to_string(&mut buf).is_err() || !buf.starts_with("HTTP/1.1 200") {
        return ExitCode::from(1);
    }
    ExitCode::SUCCESS
}

/// Restores the default SIGPIPE handler so piping output into a command such
/// as `head` ends quietly instead of panicking on a broken pipe.
#[cfg(unix)]
fn reset_sigpipe() {
    extern "C" {
        fn signal(sig: i32, handler: usize) -> usize;
    }
    // SIGPIPE = 13, SIG_DFL = 0.
    unsafe {
        signal(13, 0);
    }
}

#[cfg(not(unix))]
fn reset_sigpipe() {}

fn main() -> ExitCode {
    reset_sigpipe();
    let args: Vec<String> = std::env::args().skip(1).collect();
    match args.first().map(String::as_str) {
        Some("serve") => cmd_serve(&args[1..]),
        Some("classify") => cmd_classify(&args[1..]),
        Some("manifest") => cmd_manifest(&args[1..]),
        Some("categories") => cmd_categories(&args[1..]),
        Some("--healthcheck") | Some("healthcheck") => cmd_healthcheck(),
        Some("--version") | Some("-V") | Some("version") => {
            println!("tariff-matcher {VERSION}");
            ExitCode::SUCCESS
        }
        Some("--help") | Some("-h") | Some("help") | None => {
            print!("{USAGE}");
            ExitCode::SUCCESS
        }
        Some(other) => {
            eprintln!("error: unknown command {other}\n");
            eprint!("{USAGE}");
            ExitCode::from(2)
        }
    }
}
