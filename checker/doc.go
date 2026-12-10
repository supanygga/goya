// Package checker type-checks a program before it runs. It records the type of every expression
// in Info.Types; the interpreter relies on those types and checks nothing itself.
//
// Errors are collected: checking goes on after one, so a run reports several. An expression with an
// error gets the type types.Invalid, which is accepted everywhere without a word: one mistake gives
// one error, not one more for every use of its result.
package checker
