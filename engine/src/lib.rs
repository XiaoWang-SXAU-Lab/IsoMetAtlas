//! IsoMetAtlas Rust data engine.
//!
//! M2 scope: read mzML MS2 scans with precursor metadata, associate them to
//! OpenMS featureXML features per sample, and emit an auditable assignment
//! table. No MGF, no cross-sample matching, no identity claims.

pub mod associate;
pub mod batch;
pub mod export;
pub mod features;
pub mod isotope;
pub mod library;
pub mod ms2_mirror;
pub mod mzml;
pub mod network;

pub const ENGINE_VERSION: &str = env!("CARGO_PKG_VERSION");
