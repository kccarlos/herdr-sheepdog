// Package docscheck holds the documentation checks that run in CI: every
// relative link in the Markdown files resolves, and every `sheepdog ...`
// command in the user docs' shell blocks names a subcommand and flags that
// the built binary's --help knows. It also checks the shape of the code
// (code_shape_test.go): the package map is complete, the app's colours and
// fonts come from its theme, and the largest files stop growing. It has
// tests only; no network is used.
package docscheck
