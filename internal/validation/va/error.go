package va

import "net/http"

// Error defines error codes of validating input values by compiled rules, they
// are client side faults.
// +genx:code
// @code domain=VALIDATION
type Error int8

const (
	ERROR_UNDEFINED                 Error = iota
	ERROR__MISSING_REQUIRED               // missing required input value
	ERROR__INPUT_TYPE                     // invalid input type
	ERROR__INPUT_VALUE                    // invalid input value
	ERROR__OUT_OF_LENGTH                  // input value out of length limitation
	ERROR__OUT_OF_VALUE_RANGE             // input value out of value range
	ERROR__OUT_OF_ENUMERATED_VALUES       // input value out of enumerated values
	ERROR__OUT_OF_INT_BITS                // input value out of int bits
	ERROR__OUT_OF_FLOAT_SCALE             // input value out of float scale
	ERROR__NOT_MATCH_MULTIPLE             // input value not match multiple
	ERROR__NOT_MATCH_REGEXP               // input value not match regexp
)

func (Error) CodeStatus() int {
	return http.StatusBadRequest
}
