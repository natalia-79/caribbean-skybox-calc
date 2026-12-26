//! Base air-freight schedules for ranked T&T skybox couriers, using the
//! published tables and the same rounding rules as the Go rate engine.
//! Fuel surcharges, handling, brokerage, insurance and Tobago delivery fees
//! are not included; the rate engine produces the full landed-cost quote.

/// Default USD to TTD rate: Central Bank of T&T selling rate.
pub const DEFAULT_FX_RATE: f64 = 6.7716;

/// Rounds half away from zero to cents, matching the rate engine.
pub fn round2(v: f64) -> f64 {
    (v * 100.0).round() / 100.0
}

fn ceil_whole(w: f64) -> f64 {
    // The epsilon keeps an exact integer from tipping over on binary noise.
    (w - 1e-9).ceil().max(0.0)
}

fn ceil_half(w: f64) -> f64 {
    ((w - 1e-9) * 2.0).ceil() / 2.0
}

/// Base freight for one courier at a given weight.
#[derive(Debug, Clone, PartialEq)]
pub struct FreightQuote {
    pub courier_id: &'static str,
    pub courier_name: &'static str,
    pub freight_usd: Option<f64>,
    pub billed_weight_lb: Option<f64>,
    pub note: Option<&'static str>,
}

const COURIERS: &[(&str, &str)] = &[
    ("jetpak", "Caribbean Airlines Jetpak"),
    ("csf", "CSF Couriers Limited"),
    ("swiftbox", "Swiftbox T&T"),
    ("aeropost", "aeropost Trinidad"),
    ("web_source", "Web Source"),
    ("tropical_express", "Tropical Express Couriers Ltd"),
    ("ship_blue_sky", "Blue Sky Shipping Limited (Ship Blue Sky)"),
    ("islanders", "Islanders Air Services Ltd"),
    ("trinebox", "Trinebox"),
    ("dexpress", "DExpress Couriers Ltd."),
    ("first_class", "First Class Couriers Limited"),
    ("jet_box", "Jet Box International Limited"),
];

/// Number of ranked couriers compared.
pub const COURIER_COUNT: usize = COURIERS.len();

// Published totals indexed by whole pounds (index = lb).
const WEB_SOURCE: &[f64] = &[0.0, 4.97, 8.99, 10.96, 13.88, 16.75, 19.92, 22.94, 25.96, 29.88, 32.6, 35.85, 39.0, 42.25, 45.25, 48.0];
const ISLANDERS: &[f64] = &[0.0, 3.5, 7.0, 10.5, 13.5, 16.5, 19.5, 22.75, 25.75, 29.0, 32.0];
const DEXPRESS: &[f64] = &[0.0, 4.97, 8.99, 10.96, 13.8, 16.75, 19.92, 22.94, 25.88, 29.98, 32.6, 35.85, 39.0, 42.25, 45.25, 48.0];
const FIRST_CLASS: &[f64] = &[0.0, 4.2, 8.2, 10.75, 14.0, 17.5, 24.0, 28.0, 32.0, 36.0, 40.0, 44.0, 48.0, 52.0, 56.0, 60.0, 64.0];
const CSF: &[(f64, f64)] = &[(0.5, 4.68), (1.0, 5.54), (2.0, 9.65), (3.0, 12.32), (4.0, 15.27), (5.0, 18.69)];

fn table(t: &[f64], lb: f64) -> Option<f64> {
    let i = lb as usize;
    if (i as f64 - lb).abs() < 1e-9 && i < t.len() && i > 0 {
        Some(t[i])
    } else {
        None
    }
}

/// Returns (freight USD, billed weight) for a courier, or None when the
/// published schedule does not cover the weight.
fn freight_for(id: &str, w: f64, fx: f64) -> (Option<f64>, Option<f64>) {
    match id {
        "jetpak" => {
            let b = ceil_whole(w).max(1.0);
            let rate = if b == 1.0 { 5.0 } else if b <= 5.0 { 4.3 } else { 3.7 };
            (Some(round2(b * rate)), Some(b))
        }
        "csf" => {
            if w <= 5.0 {
                let b = ceil_half(w).max(0.5);
                let total = CSF.iter().find(|(k, _)| (*k - b).abs() < 1e-9).map(|(_, v)| *v);
                (total, Some(b))
            } else {
                (Some(round2(w * 3.5)), Some(w))
            }
        }
        "swiftbox" => {
            let b = ceil_whole(w).max(1.0);
            (Some(round2(b * 2.49)), Some(b))
        }
        "aeropost" => {
            if w <= 0.5 {
                return (Some(5.65), Some(0.5));
            }
            let b = ceil_whole(w).max(1.0);
            let f = if b <= 3.0 {
                [6.2, 10.9, 13.6][(b as usize) - 1]
            } else if b <= 35.0 {
                13.6 + (b - 3.0) * 3.5
            } else {
                13.6 + 32.0 * 3.5 + (b - 35.0) * 3.15
            };
            (Some(round2(f)), Some(b))
        }
        "web_source" => {
            if w <= 0.5 {
                return (Some(4.49), Some(0.5));
            }
            let b = ceil_whole(w).max(1.0);
            let f = if b <= 15.0 {
                table(WEB_SOURCE, b)
            } else if b <= 99.0 {
                Some(48.0 + (b - 15.0) * 3.12)
            } else {
                Some(48.0 + (99.0 - 15.0) * 3.12 + (b - 99.0) * 3.0)
            };
            (f.map(round2), Some(b))
        }
        "tropical_express" => {
            let rate = if w <= 5.0 { 3.25 } else if w <= 25.0 { 2.95 } else { 2.7 };
            (Some(round2(w * rate)), Some(w))
        }
        "ship_blue_sky" => {
            let rate = if w <= 1.0 { 3.0 } else if w <= 5.0 { 2.5 } else if w <= 25.0 { 2.2 } else { 2.1 };
            (Some(round2(w * rate)), Some(w))
        }
        "islanders" => {
            let b = ceil_whole(w).max(1.0);
            let f = if b <= 10.0 {
                table(ISLANDERS, b)
            } else if b <= 50.0 {
                Some(b * 3.1)
            } else {
                Some(b * 3.0)
            };
            (f.map(round2), Some(b))
        }
        "trinebox" => {
            if w <= 1.0 {
                // Published as TTD 30.00 for up to 1 lb.
                (Some(round2(30.0 / fx)), Some(1.0))
            } else {
                let rate = if w <= 25.0 { 3.38 } else if w <= 50.0 { 2.95 } else { 2.8 };
                (Some(round2(w * rate)), Some(w))
            }
        }
        "dexpress" => {
            let b = ceil_whole(w).max(1.0);
            if b > 99.0 {
                return (None, Some(b));
            }
            let f = if b <= 15.0 { table(DEXPRESS, b) } else { Some(b * 3.12) };
            (f.map(round2), Some(b))
        }
        "first_class" => {
            let b = ceil_whole(w).max(1.0);
            let f = if b <= 16.0 { table(FIRST_CLASS, b) } else { Some(64.0 + (b - 16.0) * 4.0) };
            (f.map(round2), Some(b))
        }
        "jet_box" => {
            let rate = if w <= 50.0 { 2.6 } else { 2.4 };
            (Some(round2(w * rate)), Some(w))
        }
        _ => (None, None),
    }
}

fn note_for(id: &str, calculable: bool) -> Option<&'static str> {
    if !calculable {
        return Some(match id {
            "dexpress" => "DExpress publishes rates only through 99 lb.",
            _ => "No published total for this billed weight.",
        });
    }
    match id {
        "tropical_express" => Some("Member rates; annual membership of TTD 150.00 is not included."),
        "trinebox" | "jet_box" => Some("Bills dimensional weight when dimensions are larger; actual weight used."),
        _ => None,
    }
}

/// Base freight for every ranked courier, cheapest first. Couriers without a
/// published rate for the weight are listed last.
pub fn compare_freight(weight_lb: f64, fx: f64) -> Vec<FreightQuote> {
    let mut quotes: Vec<FreightQuote> = COURIERS
        .iter()
        .map(|(id, name)| {
            let (f, b) = freight_for(id, weight_lb, fx);
            FreightQuote {
                courier_id: id,
                courier_name: name,
                freight_usd: f,
                billed_weight_lb: b,
                note: note_for(id, f.is_some()),
            }
        })
        .collect();
    quotes.sort_by(|a, b| match (a.freight_usd, b.freight_usd) {
        (Some(x), Some(y)) => x.partial_cmp(&y).unwrap_or(std::cmp::Ordering::Equal),
        (Some(_), None) => std::cmp::Ordering::Less,
        (None, Some(_)) => std::cmp::Ordering::Greater,
        (None, None) => std::cmp::Ordering::Equal,
    });
    quotes
}

#[cfg(test)]
mod tests {
    use super::*;

    fn usd(id: &str, w: f64) -> Option<f64> {
        compare_freight(w, DEFAULT_FX_RATE).into_iter().find(|q| q.courier_id == id).unwrap().freight_usd
    }

    #[test]
    fn tiered_per_lb_couriers() {
        assert_eq!(usd("jetpak", 1.0), Some(5.0));
        assert_eq!(usd("jetpak", 2.0), Some(8.6));
        assert_eq!(usd("jetpak", 5.5), Some(22.2));
        assert_eq!(usd("swiftbox", 0.3), Some(2.49));
        assert_eq!(usd("swiftbox", 2.2), Some(7.47));
        assert_eq!(usd("tropical_express", 4.0), Some(13.0));
        assert_eq!(usd("tropical_express", 10.0), Some(29.5));
        assert_eq!(usd("tropical_express", 30.0), Some(81.0));
        assert_eq!(usd("ship_blue_sky", 1.0), Some(3.0));
        assert_eq!(usd("ship_blue_sky", 3.0), Some(7.5));
        assert_eq!(usd("ship_blue_sky", 10.0), Some(22.0));
        assert_eq!(usd("ship_blue_sky", 30.0), Some(63.0));
        assert_eq!(usd("jet_box", 10.0), Some(26.0));
        assert_eq!(usd("jet_box", 60.0), Some(144.0));
    }

    #[test]
    fn table_couriers() {
        assert_eq!(usd("csf", 0.2), Some(4.68));
        assert_eq!(usd("csf", 2.0), Some(9.65));
        assert_eq!(usd("csf", 1.5), None);
        assert_eq!(usd("csf", 7.0), Some(24.5));
        assert_eq!(usd("aeropost", 0.4), Some(5.65));
        assert_eq!(usd("aeropost", 3.0), Some(13.6));
        assert_eq!(usd("aeropost", 5.0), Some(20.6));
        assert_eq!(usd("aeropost", 36.0), Some(round2(13.6 + 112.0 + 3.15)));
        assert_eq!(usd("web_source", 0.5), Some(4.49));
        assert_eq!(usd("web_source", 2.0), Some(8.99));
        assert_eq!(usd("web_source", 16.0), Some(round2(48.0 + 3.12)));
        assert_eq!(usd("islanders", 2.3), Some(10.5));
        assert_eq!(usd("islanders", 12.0), Some(37.2));
        assert_eq!(usd("islanders", 51.0), Some(153.0));
        assert_eq!(usd("dexpress", 4.0), Some(13.8));
        assert_eq!(usd("dexpress", 20.0), Some(62.4));
        assert_eq!(usd("dexpress", 100.0), None);
        assert_eq!(usd("first_class", 6.0), Some(24.0));
        assert_eq!(usd("first_class", 18.0), Some(72.0));
    }

    #[test]
    fn trinebox_one_pound_rate_is_converted_from_ttd() {
        assert_eq!(usd("trinebox", 0.8), Some(round2(30.0 / DEFAULT_FX_RATE)));
        assert_eq!(usd("trinebox", 2.0), Some(6.76));
        assert_eq!(usd("trinebox", 30.0), Some(88.5));
        assert_eq!(usd("trinebox", 55.0), Some(154.0));
    }

    #[test]
    fn comparison_is_sorted_with_unpriced_last() {
        let q = compare_freight(1.5, DEFAULT_FX_RATE);
        assert_eq!(q.len(), COURIER_COUNT);
        let priced: Vec<f64> = q.iter().filter_map(|x| x.freight_usd).collect();
        assert!(priced.windows(2).all(|p| p[0] <= p[1]));
        assert!(q.last().unwrap().freight_usd.is_none());
    }

    #[test]
    fn rounding() {
        assert_eq!(round2(1.005), 1.0); // 1.005 is 1.00499... in binary, as in Go
        assert_eq!(round2(2.675_000_1), 2.68);
        assert_eq!(ceil_whole(2.0), 2.0);
        assert_eq!(ceil_whole(2.01), 3.0);
        assert_eq!(ceil_half(1.2), 1.5);
    }
}
