// Package i18n is Open App Localizer's model of i18next JSON v4 files
// (SPEC §9): language codes and their English names (§9.2), an
// order-preserving token tree with its parser and writer (§9.3, §9.7), key
// paths and dotted/nested collisions (§9.4), placeholders, $t() references
// and Trans tags (§9.5), and plural groups with the CLDR rules embedded
// (§9.6).
//
// The package knows nothing about projects or snapshots; it reads and
// writes single files and compares values.
package i18n
