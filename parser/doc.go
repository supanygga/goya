// Package parser builds an AST from tokens: recursive descent for declarations and statements,
// Pratt for expressions. The grammar is LL(1): every decision is made on the current token.
//
// Errors are collected, not raised: after one, the parser recovers and goes on, so a run reports
// several. To keep one mistake from causing a cascade of follow-up errors, a statement (or a
// function header) reports at most one error, and a broken statement is skipped up to its ';'.
package parser
