// Package windows is the hiking evaluation's pure core. Given a forecast
// input, a duration and "now", it derives the forecast horizon and returns
// every candidate window in it. It is deterministic: it performs no I/O,
// reads no clock and imports no forecast-core package.
package windows
