//! Shared by the fixture tests.

/// True when the run rewrites the fixtures instead of comparing (`WAIFER_WRITE_FIXTURES=1`).
pub fn writing() -> bool {
    std::env::var("WAIFER_WRITE_FIXTURES").is_ok_and(|v| v == "1")
}
