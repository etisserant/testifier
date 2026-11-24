// Package require is a stand-in for testify's package of the same name.
package require

type TestingT interface {
	Errorf(format string, args ...interface{})
	FailNow()
}

func NoError(t TestingT, err error, msgAndArgs ...interface{})        {}
func NoErrorf(t TestingT, err error, msg string, args ...interface{}) {}
func Error(t TestingT, err error, msgAndArgs ...interface{})          {}
func Errorf(t TestingT, err error, msg string, args ...interface{})   {}
func True(t TestingT, value bool, msgAndArgs ...interface{})          {}
