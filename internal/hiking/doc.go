// Package hiking owns the hiking evaluation's boundary types: the request a
// caller supplies, the forecast input the evaluation core consumes and the
// result it returns. The package imports no forecast-core package; the use
// cases translate forecast-core's reads and point queries into these types,
// so forecast-core types never reach the core or the result.
//
// A Request is validated before any forecast is read. Validation errors
// carry stable codes and a caller index only, never a supplied coordinate or
// altitude.
package hiking
