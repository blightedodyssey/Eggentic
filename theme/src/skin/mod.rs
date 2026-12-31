//! Skins: a folder of plain drawings and colours (a pack, `art/<name>/`) becomes the look of the
//! whole desktop, and goes away again without a trace. See `theme/SKINS.md`.
//!
//! [`pack`] reads a pack and refuses a bad one, [`look`] works out its colours, [`build`] draws
//! Omarchy's theme folder from both, [`state`] remembers the way back, [`desktop`] puts it on and
//! takes it off, and [`cli`] is the command. Only `build` and `desktop` know Omarchy: another
//! system needs those two again, and the pack stays the same.

pub mod build;
pub mod cli;
pub mod desktop;
pub mod look;
pub mod pack;
pub mod state;
