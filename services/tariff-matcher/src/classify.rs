//! Keyword and synonym scoring that maps an everyday item description to a
//! T&T customs category, mirroring the browser category helper.

use crate::catalog::{category, Entry, Rates, CATEGORIES, ENTRIES};

/// Minimum score for a catalogue entry to be considered a match.
pub const MIN_SCORE: f64 = 30.0;
/// Longest description accepted, in characters.
pub const MAX_QUERY_CHARS: usize = 200;

/// One ranked classification candidate.
#[derive(Debug, Clone, PartialEq)]
pub struct Match {
    pub item: &'static str,
    pub category: &'static str,
    pub why: String,
    pub rates: Rates,
    /// True when the item uses published rates that differ from its category,
    /// so the calculator's custom duty / OPT / VAT option applies.
    pub custom: bool,
    pub score: f64,
    pub hs_hint: &'static str,
}

/// Lowercases and replaces every run of non-alphanumeric characters with a space.
pub fn normalise(text: &str) -> String {
    let mut out = String::with_capacity(text.len());
    let mut pending_space = false;
    for ch in text.chars() {
        for lower in ch.to_lowercase() {
            if lower.is_ascii_alphanumeric() {
                if pending_space && !out.is_empty() {
                    out.push(' ');
                }
                pending_space = false;
                out.push(lower);
            } else {
                pending_space = true;
            }
        }
    }
    out
}

fn singular(word: &str) -> &str {
    let len = word.len();
    if len > 3 && word.ends_with("es") && !word.ends_with("ses") {
        return &word[..len - 2];
    }
    if len > 3 && word.ends_with('s') && !word.ends_with("ss") {
        return &word[..len - 1];
    }
    word
}

fn tokens(text: &str) -> Vec<String> {
    normalise(text)
        .split(' ')
        .filter(|t| !t.is_empty())
        .map(|t| singular(t).to_string())
        .collect()
}

fn score_entry(query: &str, entry: &Entry) -> f64 {
    let q = normalise(query);
    if q.is_empty() {
        return 0.0;
    }
    let names: Vec<String> = std::iter::once(entry.item)
        .chain(entry.aliases.iter().copied())
        .map(normalise)
        .collect();
    if names.iter().any(|n| *n == q) {
        return 100.0;
    }
    let q_tokens = tokens(query);
    let mut best: f64 = 0.0;
    for name in &names {
        if name.starts_with(&q) || q.starts_with(name.as_str()) {
            best = best.max(80.0);
        } else if name.contains(&q) || (q.chars().count() >= 4 && q.contains(name.as_str())) {
            best = best.max(70.0);
        }
        let name_tokens = tokens(name);
        let overlap = q_tokens
            .iter()
            .filter(|token| {
                name_tokens
                    .iter()
                    .any(|n| n == *token || (token.len() >= 4 && n.starts_with(token.as_str())))
            })
            .count();
        if overlap > 0 {
            let denom = q_tokens.len().max(name_tokens.len()) as f64;
            best = best.max(30.0 + 40.0 * overlap as f64 / denom);
        }
    }
    best
}

/// Returns up to `limit` distinct category candidates for `query`, best first.
pub fn classify(query: &str, limit: usize) -> Vec<Match> {
    let mut scored: Vec<(usize, &Entry, f64)> = ENTRIES
        .iter()
        .enumerate()
        .map(|(index, entry)| (index, entry, score_entry(query, entry)))
        .filter(|(_, _, score)| *score >= MIN_SCORE)
        .collect();
    scored.sort_by(|a, b| b.2.partial_cmp(&a.2).unwrap_or(std::cmp::Ordering::Equal).then(a.0.cmp(&b.0)));

    let mut matches: Vec<Match> = Vec::new();
    for (_, entry, score) in scored {
        let Some(cat) = category(entry.category) else {
            continue;
        };
        let rates = entry.rates.unwrap_or(cat.rates);
        if matches.iter().any(|m| m.category == entry.category && m.rates == rates) {
            continue;
        }
        matches.push(Match {
            item: entry.item,
            category: entry.category,
            why: entry.why.to_string(),
            rates,
            custom: entry.rates.is_some(),
            score,
            hs_hint: entry.hs_hint,
        });
        if matches.len() >= limit {
            break;
        }
    }
    matches
}

/// Resolves a category chosen explicitly by name (case-insensitive).
pub fn category_rates(name: &str) -> Option<Rates> {
    CATEGORIES
        .iter()
        .find(|c| c.name.eq_ignore_ascii_case(name.trim()))
        .map(|c| c.rates)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn best(q: &str) -> Match {
        classify(q, 3).into_iter().next().unwrap_or_else(|| panic!("no match for {q}"))
    }

    #[test]
    fn normalise_collapses_punctuation_and_case() {
        assert_eq!(normalise("  Pull-Up   BAR!! "), "pull up bar");
        assert_eq!(normalise("***"), "");
    }

    #[test]
    fn singular_matches_browser_rules() {
        assert_eq!(singular("boxes"), "box");
        assert_eq!(singular("glasses"), "glasse");
        assert_eq!(singular("dumbbells"), "dumbbell");
        assert_eq!(singular("dress"), "dress");
        assert_eq!(singular("gas"), "gas");
    }

    #[test]
    fn helper_examples_map_to_expected_categories() {
        let cases = [
            ("dumbbells", "Exercise equipment (duty & tax waived)"),
            ("kettlebell", "Exercise equipment (duty & tax waived)"),
            ("treadmill", "Exercise & fitness equipment"),
            ("yoga mat", "Exercise & fitness equipment"),
            ("resistance bands", "Exercise & fitness equipment"),
            ("weight bench", "Exercise & fitness equipment"),
            ("sneakers", "Footwear / shoes"),
            ("laptop", "Laptops / computers"),
            ("headphones", "Electronics / accessories"),
            ("skincare", "Cosmetics / skincare"),
            ("books", "Books"),
            ("supplements", "Supplements / vitamins"),
            ("car parts", "Auto parts"),
        ];
        for (q, cat) in cases {
            let m = best(q);
            assert_eq!(m.category, cat, "{q}");
            assert!(m.why.len() > 10, "{q}");
        }
    }

    #[test]
    fn waived_exercise_items_have_zero_rates() {
        for q in ["dumb bells", "barbell", "foam rollers", "jump rope", "boxing gloves", "golf clubs", "soccer ball"] {
            let m = best(q);
            assert_eq!(m.category, "Exercise equipment (duty & tax waived)", "{q}");
            assert_eq!(m.rates, Rates { duty_pct: 0.0, opt_pct: 0.0, vat_pct: 0.0 }, "{q}");
        }
    }

    #[test]
    fn item_specific_rates_are_flagged_custom() {
        let m = best("stroller");
        assert!(m.custom);
        assert_eq!(m.rates, Rates { duty_pct: 0.0, opt_pct: 7.0, vat_pct: 12.5 });
        let w = best("apple watch");
        assert_eq!(w.category, "Electronics / accessories");
        assert!(w.custom);
        assert_eq!(w.rates.duty_pct, 0.0);
        let p = best("treadmill parts");
        assert_eq!(p.rates.duty_pct, 10.0);
    }

    #[test]
    fn exact_alias_scores_full_marks() {
        assert_eq!(best("iphone").score, 100.0);
        assert_eq!(best("LEGO").category, "Toys");
    }

    #[test]
    fn empty_and_unknown_queries_return_nothing() {
        assert!(classify("", 3).is_empty());
        assert!(classify("   ", 3).is_empty());
        assert!(classify("zzqxv", 3).is_empty());
    }

    #[test]
    fn limit_is_respected_and_categories_are_distinct() {
        let m = classify("watch", 10);
        assert!(!m.is_empty());
        for (i, a) in m.iter().enumerate() {
            for b in &m[i + 1..] {
                assert!(a.category != b.category || a.rates != b.rates);
            }
        }
        assert!(classify("watch", 1).len() <= 1);
        for pair in m.windows(2) {
            assert!(pair[0].score >= pair[1].score);
        }
    }

    #[test]
    fn every_entry_references_a_known_category() {
        for e in ENTRIES {
            assert!(category(e.category).is_some(), "{}", e.item);
            assert!(!classify(e.item, 1).is_empty(), "{}", e.item);
        }
    }

    #[test]
    fn category_lookup_is_case_insensitive() {
        assert_eq!(category_rates("books").unwrap().duty_pct, 0.0);
        assert_eq!(category_rates(" Auto parts ").unwrap().duty_pct, 30.0);
        assert!(category_rates("spaceships").is_none());
    }
}
