package rule

import "net/http"

// Error defines error codes of compiling validation rules: parsing rule text and
// building validators from rules. they are server side faults.
// +genx:code
type Error int8

const (
	ERROR_UNDEFINED                      Error = iota
	ERROR__INVALID_RULE_LEADER                 // invalid rule name leader, expect start with '@'
	ERROR__MISSING_RULE_NAME                   // missing rule name
	ERROR__INVALID_PARAM_LEADER                // invalid rule parameter list leader, expect start with '<'
	ERROR__INVALID_PARAM_TAILER                // invalid rule parameter list tailer, expect end with '>'
	ERROR__INVALID_PARAMS                      // invalid rule parameter list content
	ERROR__INVALID_RANGE_LEADER                // invalid rule range leader, expect start with '[' or '('
	ERROR__INVALID_RANGE_TAILER                // invalid rule range tailer, expect end with ']' or ')'
	ERROR__INVALID_RANGE_COUNT                 // invalid rule range count, expect 1 or 2
	ERROR__INVALID_RANGE_MODE                  // invalid rule range mode, while length mode must be quoted with '[]'
	ERROR__INVALID_VALUE_LEADER                // invalid rule value leader, expect start with '{'
	ERROR__INVALID_VALUE_TAILER                // invalid rule value tailer, expect end with '}'
	ERROR__INVALID_REGEXP_LEADER               // invalid rule matcher leader, expect start with '/'
	ERROR__INVALID_REGEXP_TAILER               // invalid rule matcher leader, expect end with '/'
	ERROR__FAILED_COMPILE_REGEXP               // failed to compile regexp
	ERROR__INVALID_QUOTED_DEFAULT_TAILER       // invalid rule quoted default value tailer, expect quoted with `'`
	ERROR__INVALID_LITERAL                     // invalid rule literal
	ERROR__INVALID_LENGTH_RANGE                // invalid length range, expect 1 or 2 uint values
	ERROR__INVALID_VALUE_RANGE                 // invalid value range
	ERROR__INVALID_ENUM                        // invalid enumeration value
	ERROR__INVALID_MULTIPLE                    // invalid multiple
	ERROR__INVALID_FLOAT_SCALE                 // invalid float scale, expect most 2 uint, digital max 63 and decimal max 15
	ERROR__INVALID_INT_BITS                    // invalid int bits, expect most 1 uint max 64
	ERROR__INVALID_STRING_LENGTH_MODE          // invalid string length mode, expect 'byte' or 'rune'
	ERROR__INVALID_SLICE_PARAM                 // invalid slice parameter, expect 1 rule for element
	ERROR__INVALID_MAP_PARAM                   // invalid map parameter, expect 2 rules for key and element
	ERROR__UNREGISTERED_RULE                   // unregistered rule
)

func (Error) CodeStatus() int {
	return http.StatusInternalServerError
}
