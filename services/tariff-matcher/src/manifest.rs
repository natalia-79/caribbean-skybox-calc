//! Shipment manifest estimation: classify each line, apply the T&T customs
//! formula per line, and compare base freight across ranked couriers.

use serde::{Deserialize, Serialize};

use crate::catalog::{category, Rates};
use crate::classify::{category_rates, classify, Match, MAX_QUERY_CHARS};
use crate::freight::{compare_freight, round2, DEFAULT_FX_RATE};

/// Maximum number of manifest lines accepted in one request.
pub const MAX_LINES: usize = 500;
/// Maximum quantity per line.
pub const MAX_QUANTITY: u32 = 10_000;
/// Maximum declared unit value in USD.
pub const MAX_VALUE_USD: f64 = 1_000_000.0;
/// Maximum package weight in pounds.
pub const MAX_WEIGHT_LB: f64 = 2_000.0;

/// One manifest line.
#[derive(Debug, Clone, Deserialize)]
pub struct ManifestLine {
    pub description: String,
    /// Declared unit value in USD.
    #[serde(default)]
    pub value_usd: f64,
    /// Unit weight in pounds, used to allocate freight when the package
    /// weight is shared across lines.
    #[serde(default)]
    pub weight_lb: Option<f64>,
    #[serde(default = "one")]
    pub quantity: u32,
    /// Optional explicit category name; skips classification.
    #[serde(default)]
    pub category: Option<String>,
}

fn one() -> u32 {
    1
}

/// Manifest estimation request.
#[derive(Debug, Clone, Deserialize)]
pub struct ManifestRequest {
    pub items: Vec<ManifestLine>,
    /// Total package weight in pounds. Defaults to the sum of line weights.
    #[serde(default)]
    pub package_weight_lb: Option<f64>,
    #[serde(default)]
    pub fx_rate: Option<f64>,
    /// Freight in USD to include in CIF. Defaults to the cheapest base freight.
    #[serde(default)]
    pub freight_usd: Option<f64>,
    /// Include the courier base-freight comparison (default true).
    #[serde(default)]
    pub compare_couriers: Option<bool>,
}

#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct RatesOut {
    pub duty_pct: f64,
    pub opt_pct: f64,
    pub vat_pct: f64,
}

impl From<Rates> for RatesOut {
    fn from(r: Rates) -> Self {
        RatesOut { duty_pct: r.duty_pct, opt_pct: r.opt_pct, vat_pct: r.vat_pct }
    }
}

#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Candidate {
    pub item: String,
    pub category: String,
    pub score: f64,
    pub rates: RatesOut,
    pub custom: bool,
}

#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct LineResult {
    pub line: usize,
    pub description: String,
    pub quantity: u32,
    pub value_usd: f64,
    pub matched: bool,
    pub matched_item: Option<String>,
    pub category: Option<String>,
    pub custom_rates: bool,
    pub confidence: Option<f64>,
    pub why: Option<String>,
    pub hs_hint: Option<String>,
    pub rates: Option<RatesOut>,
    pub freight_usd: f64,
    pub cif_usd: f64,
    pub cif_ttd: f64,
    pub duty_ttd: f64,
    pub opt_ttd: f64,
    pub vat_ttd: f64,
    pub taxes_ttd: f64,
    pub alternatives: Vec<Candidate>,
}

#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct CourierEstimate {
    pub courier_id: String,
    pub courier_name: String,
    pub base_freight_usd: Option<f64>,
    pub base_freight_ttd: Option<f64>,
    pub billed_weight_lb: Option<f64>,
    /// Line taxes recomputed with this courier's base freight in CIF.
    pub taxes_ttd: Option<f64>,
    /// Base freight plus taxes, in TTD. Excludes fuel, handling and other fees.
    pub freight_plus_taxes_ttd: Option<f64>,
    pub note: Option<String>,
}

#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Totals {
    pub lines: usize,
    pub units: u32,
    pub unmatched_lines: usize,
    pub value_usd: f64,
    pub freight_usd: f64,
    pub cif_usd: f64,
    pub cif_ttd: f64,
    pub duty_ttd: f64,
    pub opt_ttd: f64,
    pub vat_ttd: f64,
    pub taxes_ttd: f64,
    pub taxes_usd: f64,
}

#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct ManifestResult {
    pub fx_rate: f64,
    pub package_weight_lb: f64,
    pub freight_source: String,
    pub lines: Vec<LineResult>,
    pub totals: Totals,
    pub couriers: Vec<CourierEstimate>,
    pub notes: Vec<String>,
}

/// Customs charges for a CIF value.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Charges {
    pub cif_ttd: f64,
    pub duty_ttd: f64,
    pub opt_ttd: f64,
    pub vat_ttd: f64,
}

impl Charges {
    pub fn total(&self) -> f64 {
        self.duty_ttd + self.opt_ttd + self.vat_ttd
    }
}

/// Applies CIF = value + freight, Duty = CIF x duty, OPT = CIF x OPT,
/// VAT = (CIF + Duty + OPT) x VAT, all in TTD.
pub fn customs(value_usd: f64, freight_usd: f64, fx: f64, rates: Rates) -> Charges {
    let cif_ttd = (value_usd + freight_usd) * fx;
    let duty_ttd = cif_ttd * rates.duty_pct / 100.0;
    let opt_ttd = cif_ttd * rates.opt_pct / 100.0;
    let vat_ttd = (cif_ttd + duty_ttd + opt_ttd) * rates.vat_pct / 100.0;
    Charges { cif_ttd, duty_ttd, opt_ttd, vat_ttd }
}

fn finite_in(v: f64, min: f64, max: f64) -> bool {
    v.is_finite() && v >= min && v <= max
}

struct Resolved {
    matched_item: Option<String>,
    category: Option<String>,
    rates: Option<Rates>,
    custom: bool,
    confidence: Option<f64>,
    why: Option<String>,
    hs_hint: Option<String>,
    alternatives: Vec<Candidate>,
}

fn candidate(m: &Match) -> Candidate {
    Candidate {
        item: m.item.to_string(),
        category: m.category.to_string(),
        score: round2(m.score),
        rates: m.rates.into(),
        custom: m.custom,
    }
}

fn resolve(line: &ManifestLine) -> Result<Resolved, String> {
    if let Some(name) = line.category.as_deref().map(str::trim).filter(|s| !s.is_empty()) {
        let Some(rates) = category_rates(name) else {
            return Err(format!("unknown category \"{name}\""));
        };
        let cat = crate::catalog::CATEGORIES.iter().find(|c| c.name.eq_ignore_ascii_case(name)).unwrap();
        return Ok(Resolved {
            matched_item: None,
            category: Some(cat.name.to_string()),
            rates: Some(rates),
            custom: false,
            confidence: Some(1.0),
            why: Some("Category supplied on the manifest line.".to_string()),
            hs_hint: Some(cat.hs_hint.to_string()),
            alternatives: Vec::new(),
        });
    }
    let matches = classify(&line.description, 3);
    match matches.split_first() {
        Some((best, rest)) => Ok(Resolved {
            matched_item: Some(best.item.to_string()),
            category: Some(best.category.to_string()),
            rates: Some(best.rates),
            custom: best.custom,
            confidence: Some(round2(best.score) / 100.0),
            why: Some(best.why.clone()),
            hs_hint: Some(best.hs_hint.to_string()),
            alternatives: rest.iter().map(candidate).collect(),
        }),
        None => {
            let _ = category("");
            Ok(Resolved {
                matched_item: None,
                category: None,
                rates: None,
                custom: false,
                confidence: None,
                why: Some("No catalogue match. Choose a category manually before estimating taxes.".to_string()),
                hs_hint: None,
                alternatives: Vec::new(),
            })
        }
    }
}

fn validate(req: &ManifestRequest) -> Result<(f64, f64), String> {
    if req.items.is_empty() {
        return Err("items must contain at least one line".into());
    }
    if req.items.len() > MAX_LINES {
        return Err(format!("items must contain at most {MAX_LINES} lines"));
    }
    for (i, line) in req.items.iter().enumerate() {
        let n = i + 1;
        if line.description.trim().is_empty() && line.category.as_deref().unwrap_or("").trim().is_empty() {
            return Err(format!("line {n}: description is required"));
        }
        if line.description.chars().count() > MAX_QUERY_CHARS {
            return Err(format!("line {n}: description must be at most {MAX_QUERY_CHARS} characters"));
        }
        if !finite_in(line.value_usd, 0.0, MAX_VALUE_USD) {
            return Err(format!("line {n}: value_usd must be between 0 and {MAX_VALUE_USD}"));
        }
        if let Some(w) = line.weight_lb {
            if !finite_in(w, 0.0, MAX_WEIGHT_LB) {
                return Err(format!("line {n}: weight_lb must be between 0 and {MAX_WEIGHT_LB}"));
            }
        }
        if line.quantity == 0 || line.quantity > MAX_QUANTITY {
            return Err(format!("line {n}: quantity must be between 1 and {MAX_QUANTITY}"));
        }
    }
    let fx = req.fx_rate.unwrap_or(DEFAULT_FX_RATE);
    if !finite_in(fx, 0.0001, 1000.0) {
        return Err("fx_rate must be greater than 0 and at most 1000".into());
    }
    if let Some(f) = req.freight_usd {
        if !finite_in(f, 0.0, MAX_VALUE_USD) {
            return Err(format!("freight_usd must be between 0 and {MAX_VALUE_USD}"));
        }
    }
    let line_weight: f64 = req.items.iter().map(|l| l.weight_lb.unwrap_or(0.0) * l.quantity as f64).sum();
    let weight = match req.package_weight_lb {
        Some(w) => {
            if !finite_in(w, 0.0, MAX_WEIGHT_LB) || w <= 0.0 {
                return Err(format!("package_weight_lb must be greater than 0 and at most {MAX_WEIGHT_LB}"));
            }
            w
        }
        None => line_weight,
    };
    if weight <= 0.0 && req.freight_usd.is_none() {
        return Err("provide package_weight_lb, line weight_lb values, or freight_usd".into());
    }
    if weight > MAX_WEIGHT_LB {
        return Err(format!("total weight must be at most {MAX_WEIGHT_LB} lb"));
    }
    Ok((fx, weight))
}

/// Share of freight allocated to each line: by line weight when every line
/// has a weight, otherwise by declared value, otherwise equally.
fn freight_shares(items: &[ManifestLine]) -> Vec<f64> {
    let n = items.len() as f64;
    let weights: Vec<f64> = items.iter().map(|l| l.weight_lb.unwrap_or(0.0) * l.quantity as f64).collect();
    let total_w: f64 = weights.iter().sum();
    if items.iter().all(|l| l.weight_lb.is_some()) && total_w > 0.0 {
        return weights.iter().map(|w| w / total_w).collect();
    }
    let values: Vec<f64> = items.iter().map(|l| l.value_usd * l.quantity as f64).collect();
    let total_v: f64 = values.iter().sum();
    if total_v > 0.0 {
        return values.iter().map(|v| v / total_v).collect();
    }
    vec![1.0 / n; items.len()]
}

fn line_taxes(items: &[ManifestLine], resolved: &[Resolved], shares: &[f64], freight: f64, fx: f64) -> f64 {
    items
        .iter()
        .zip(resolved)
        .zip(shares)
        .map(|((line, r), share)| match r.rates {
            Some(rates) => customs(line.value_usd * line.quantity as f64, freight * share, fx, rates).total(),
            None => 0.0,
        })
        .sum()
}

/// Estimates a shipment manifest. Returns a human-readable error for invalid input.
pub fn estimate(req: &ManifestRequest) -> Result<ManifestResult, String> {
    let (fx, weight) = validate(req)?;
    let compare = req.compare_couriers.unwrap_or(true);
    let quotes = if weight > 0.0 { compare_freight(weight, fx) } else { Vec::new() };

    let (freight, freight_source) = match req.freight_usd {
        Some(f) => (f, "supplied".to_string()),
        None => {
            let best = quotes.iter().find(|q| q.freight_usd.is_some());
            match best {
                Some(q) => (q.freight_usd.unwrap(), format!("cheapest base freight ({})", q.courier_id)),
                None => (0.0, "none".to_string()),
            }
        }
    };

    let mut resolved = Vec::with_capacity(req.items.len());
    for (i, line) in req.items.iter().enumerate() {
        resolved.push(resolve(line).map_err(|e| format!("line {}: {e}", i + 1))?);
    }
    let shares = freight_shares(&req.items);

    let mut lines = Vec::with_capacity(req.items.len());
    let mut totals = Totals {
        lines: req.items.len(),
        units: 0,
        unmatched_lines: 0,
        value_usd: 0.0,
        freight_usd: round2(freight),
        cif_usd: 0.0,
        cif_ttd: 0.0,
        duty_ttd: 0.0,
        opt_ttd: 0.0,
        vat_ttd: 0.0,
        taxes_ttd: 0.0,
        taxes_usd: 0.0,
    };

    for (i, ((line, r), share)) in req.items.iter().zip(&resolved).zip(&shares).enumerate() {
        let value = line.value_usd * line.quantity as f64;
        let line_freight = freight * share;
        let charges = r.rates.map(|rates| customs(value, line_freight, fx, rates));
        if r.rates.is_none() {
            totals.unmatched_lines += 1;
        }
        totals.units += line.quantity;
        totals.value_usd += value;
        let c = charges.unwrap_or(Charges { cif_ttd: (value + line_freight) * fx, duty_ttd: 0.0, opt_ttd: 0.0, vat_ttd: 0.0 });
        totals.cif_ttd += c.cif_ttd;
        totals.duty_ttd += c.duty_ttd;
        totals.opt_ttd += c.opt_ttd;
        totals.vat_ttd += c.vat_ttd;
        lines.push(LineResult {
            line: i + 1,
            description: line.description.clone(),
            quantity: line.quantity,
            value_usd: round2(value),
            matched: r.rates.is_some(),
            matched_item: r.matched_item.clone(),
            category: r.category.clone(),
            custom_rates: r.custom,
            confidence: r.confidence,
            why: r.why.clone(),
            hs_hint: r.hs_hint.clone(),
            rates: r.rates.map(Into::into),
            freight_usd: round2(line_freight),
            cif_usd: round2(value + line_freight),
            cif_ttd: round2(c.cif_ttd),
            duty_ttd: round2(c.duty_ttd),
            opt_ttd: round2(c.opt_ttd),
            vat_ttd: round2(c.vat_ttd),
            taxes_ttd: round2(c.total()),
            alternatives: r.alternatives.clone(),
        });
    }
    totals.cif_usd = round2(totals.value_usd + freight);
    totals.value_usd = round2(totals.value_usd);
    totals.cif_ttd = round2(totals.cif_ttd);
    totals.taxes_ttd = round2(totals.duty_ttd + totals.opt_ttd + totals.vat_ttd);
    totals.duty_ttd = round2(totals.duty_ttd);
    totals.opt_ttd = round2(totals.opt_ttd);
    totals.vat_ttd = round2(totals.vat_ttd);
    totals.taxes_usd = round2(totals.taxes_ttd / fx);

    let couriers = if compare {
        quotes
            .iter()
            .map(|q| {
                let taxes = q.freight_usd.map(|f| line_taxes(&req.items, &resolved, &shares, f, fx));
                CourierEstimate {
                    courier_id: q.courier_id.to_string(),
                    courier_name: q.courier_name.to_string(),
                    base_freight_usd: q.freight_usd,
                    base_freight_ttd: q.freight_usd.map(|f| round2(f * fx)),
                    billed_weight_lb: q.billed_weight_lb,
                    taxes_ttd: taxes.map(round2),
                    freight_plus_taxes_ttd: match (q.freight_usd, taxes) {
                        (Some(f), Some(t)) => Some(round2(f * fx + t)),
                        _ => None,
                    },
                    note: q.note.map(str::to_string),
                }
            })
            .collect()
    } else {
        Vec::new()
    };

    let mut notes = vec![
        "Estimates only. Customs assesses the final amount on the CIF value in TTD.".to_string(),
        "Courier figures are base air freight from published schedules; fuel surcharges, handling, brokerage, insurance and Tobago fees are excluded. Use the rate engine for full landed-cost quotes.".to_string(),
        "HS hints are indicative headings for guidance and are not a customs ruling.".to_string(),
    ];
    if totals.unmatched_lines > 0 {
        notes.push(format!("{} line(s) could not be classified and are excluded from tax totals.", totals.unmatched_lines));
    }

    Ok(ManifestResult {
        fx_rate: fx,
        package_weight_lb: weight,
        freight_source,
        lines,
        totals,
        couriers,
        notes,
    })
}

/// Parses a CSV manifest. Header (case-insensitive) must include
/// `description`; optional columns: `value_usd`, `weight_lb`, `quantity`,
/// `category`. Quoted fields with commas and doubled quotes are supported.
pub fn parse_csv(text: &str) -> Result<Vec<ManifestLine>, String> {
    let rows = csv_rows(text)?;
    let mut rows = rows.into_iter().filter(|r| r.iter().any(|c| !c.trim().is_empty()));
    let header = rows.next().ok_or("CSV is empty")?;
    let cols: Vec<String> = header.iter().map(|h| h.trim().trim_start_matches('\u{feff}').to_ascii_lowercase()).collect();
    let idx = |name: &str| cols.iter().position(|c| c == name);
    let desc = idx("description").ok_or("CSV header must include a description column")?;
    let value = idx("value_usd").or_else(|| idx("item_value_usd"));
    let weight = idx("weight_lb");
    let qty = idx("quantity");
    let cat = idx("category");

    let mut lines = Vec::new();
    for (n, row) in rows.enumerate() {
        let get = |i: Option<usize>| i.and_then(|i| row.get(i)).map(|s| s.trim()).unwrap_or("");
        let cell = |i: usize| row.get(i).map(|s| s.trim()).unwrap_or("");
        let num = |s: &str, field: &str| -> Result<Option<f64>, String> {
            if s.is_empty() {
                Ok(None)
            } else {
                s.parse::<f64>().map(Some).map_err(|_| format!("CSV row {}: {field} \"{s}\" is not a number", n + 2))
            }
        };
        let quantity = match get(qty) {
            "" => 1,
            s => s.parse::<u32>().map_err(|_| format!("CSV row {}: quantity \"{s}\" is not a whole number", n + 2))?,
        };
        let category = match get(cat) {
            "" => None,
            s => Some(s.to_string()),
        };
        lines.push(ManifestLine {
            description: cell(desc).to_string(),
            value_usd: num(get(value), "value_usd")?.unwrap_or(0.0),
            weight_lb: num(get(weight), "weight_lb")?,
            quantity,
            category,
        });
    }
    if lines.is_empty() {
        return Err("CSV contains no manifest lines".into());
    }
    Ok(lines)
}

fn csv_rows(text: &str) -> Result<Vec<Vec<String>>, String> {
    let mut rows = Vec::new();
    let mut row = Vec::new();
    let mut field = String::new();
    let mut quoted = false;
    let mut chars = text.chars().peekable();
    while let Some(ch) = chars.next() {
        if quoted {
            if ch == '"' {
                if chars.peek() == Some(&'"') {
                    chars.next();
                    field.push('"');
                } else {
                    quoted = false;
                }
            } else {
                field.push(ch);
            }
            continue;
        }
        match ch {
            '"' if field.is_empty() => quoted = true,
            ',' => row.push(std::mem::take(&mut field)),
            '\r' => {}
            '\n' => {
                row.push(std::mem::take(&mut field));
                rows.push(std::mem::take(&mut row));
            }
            _ => field.push(ch),
        }
    }
    if quoted {
        return Err("CSV has an unterminated quoted field".into());
    }
    if !field.is_empty() || !row.is_empty() {
        row.push(field);
        rows.push(row);
    }
    Ok(rows)
}

/// Renders line results as CSV.
pub fn to_csv(result: &ManifestResult) -> String {
    fn esc(s: &str) -> String {
        if s.contains([',', '"', '\n', '\r']) {
            format!("\"{}\"", s.replace('"', "\"\""))
        } else {
            s.to_string()
        }
    }
    let mut out = String::from("line,description,quantity,value_usd,category,duty_pct,opt_pct,vat_pct,confidence,freight_usd,cif_ttd,duty_ttd,opt_ttd,vat_ttd,taxes_ttd,hs_hint\n");
    for l in &result.lines {
        let r = l.rates.clone().unwrap_or(RatesOut { duty_pct: 0.0, opt_pct: 0.0, vat_pct: 0.0 });
        let matched = l.matched;
        out.push_str(&format!(
            "{},{},{},{:.2},{},{},{},{},{},{:.2},{:.2},{:.2},{:.2},{:.2},{:.2},{}\n",
            l.line,
            esc(&l.description),
            l.quantity,
            l.value_usd,
            esc(l.category.as_deref().unwrap_or("unclassified")),
            if matched { format!("{}", r.duty_pct) } else { String::new() },
            if matched { format!("{}", r.opt_pct) } else { String::new() },
            if matched { format!("{}", r.vat_pct) } else { String::new() },
            l.confidence.map(|c| format!("{c:.2}")).unwrap_or_default(),
            l.freight_usd,
            l.cif_ttd,
            l.duty_ttd,
            l.opt_ttd,
            l.vat_ttd,
            l.taxes_ttd,
            esc(l.hs_hint.as_deref().unwrap_or("")),
        ));
    }
    out
}
