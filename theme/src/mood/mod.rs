//! Moods: the person describes a mood in words, an agent fills in a short list of checked values
//! ([`values`]), and the desktop changes: the current theme's colours reshaped ([`colors`]),
//! spacing, movement and the workspace layout ([`desktop`]). Moods that get a name ([`store`])
//! work without an agent. Nothing here closes a window or stops a program.

pub mod agent;
pub mod cli;
pub mod colors;
pub mod desktop;
pub mod store;
pub mod values;
