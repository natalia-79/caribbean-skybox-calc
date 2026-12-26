//! LandedTT tariff matcher: T&T customs classification for everyday online
//! purchases, shipment manifest estimation and courier base-freight comparison.

pub mod catalog;
pub mod classify;
pub mod freight;
pub mod http;
pub mod manifest;

/// Version reported by health endpoints, metrics and `--version`.
pub const VERSION: &str = match option_env!("APP_VERSION") {
    Some(v) => v,
    None => env!("CARGO_PKG_VERSION"),
};
