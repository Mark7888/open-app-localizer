// Package ai translates and reviews tokens with large language models
// through OpenRouter (SPEC §14).
//
// The package knows nothing about files: the caller hands it items (a token
// with the context the models need, SPEC §14.6) grouped per language, and
// gets results back chunk by chunk through hooks, which write them to disk
// at once (SPEC §14.7). In between it runs the translate → review loop
// (SPEC §14.3), the code checks that come before every review, retries with
// backoff (SPEC §14.10), cost tracking and the spending cap (SPEC §14.9),
// and keeps each token's history (SPEC §14.5).
//
// The OpenRouter API sits behind the Client interface, so the loop is
// tested with a fake. Prompt and response bodies are never logged (SPEC
// §21).
package ai
