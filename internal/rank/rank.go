// Package rank holds the keys that order the items of a list and the
// placement algorithm every store follows to pick them. It is the reference
// a store in another language ports; testdata/vectors.json lets the port
// check itself against it.
package rank

import (
	"errors"
	"fmt"
	"strings"
)

const (
	digits          = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	zero            = '0'
	lastDigit       = 'z'
	smallestInteger = "A00000000000000000000000000"
)

var (
	ErrInvalidKey = errors.New("invalid rank key")
	ErrOrder      = errors.New("lower rank must sort before upper rank")
)

// Between returns a key that sorts strictly between lower and upper, ""
// meaning no bound on that side. It fails with ErrInvalidKey when a bound is
// not a valid key and with ErrOrder when lower does not sort before upper.
func Between(lower, upper string) (string, error) {
	if lower != "" {
		if err := validate(lower); err != nil {
			return "", err
		}
	}
	if upper != "" {
		if err := validate(upper); err != nil {
			return "", err
		}
	}
	if lower != "" && upper != "" && lower >= upper {
		return "", fmt.Errorf("%w: %q >= %q", ErrOrder, lower, upper)
	}
	switch {
	case lower == "" && upper == "":
		return "a" + string(zero), nil
	case lower == "":
		return before(upper)
	case upper == "":
		return after(lower)
	default:
		return between(lower, upper)
	}
}

// Spread returns n keys in increasing order, strictly between lower and
// upper. With an open end ("") the keys step away from the other bound the
// way repeated appends or prepends would, which keeps them short; between
// two keys they split the gap evenly.
func Spread(lower, upper string, n int) ([]string, error) {
	keys := make([]string, max(n, 0))
	if n <= 0 {
		return keys, nil
	}
	switch {
	case upper == "":
		return keys, stepUp(lower, keys)
	case lower == "":
		return keys, stepDown(upper, keys)
	}
	return keys, split(lower, upper, keys)
}

func stepUp(lower string, keys []string) error {
	for i := range keys {
		key, err := Between(lower, "")
		if err != nil {
			return err
		}
		keys[i], lower = key, key
	}
	return nil
}

func stepDown(upper string, keys []string) error {
	for i := len(keys) - 1; i >= 0; i-- {
		key, err := Between("", upper)
		if err != nil {
			return err
		}
		keys[i], upper = key, key
	}
	return nil
}

func split(lower, upper string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	mid, err := Between(lower, upper)
	if err != nil {
		return err
	}
	left := (len(keys) - 1) / 2
	keys[left] = mid
	if err := split(lower, mid, keys[:left]); err != nil {
		return err
	}
	return split(mid, upper, keys[left+1:])
}

func before(upper string) (string, error) {
	integer, err := integerPart(upper)
	if err != nil {
		return "", err
	}
	fraction := upper[len(integer):]
	if integer == smallestInteger {
		return integer + midpoint("", fraction), nil
	}
	if integer < upper {
		return integer, nil
	}
	decremented := decrement(integer)
	if decremented == smallestInteger {
		return decremented + midpoint("", ""), nil
	}
	return decremented, nil
}

func after(lower string) (string, error) {
	integer, err := integerPart(lower)
	if err != nil {
		return "", err
	}
	fraction := lower[len(integer):]
	if incremented, ok := increment(integer); ok {
		return incremented, nil
	}
	return integer + midpoint(fraction, ""), nil
}

func between(lower, upper string) (string, error) {
	lowerInt, err := integerPart(lower)
	if err != nil {
		return "", err
	}
	upperInt, err := integerPart(upper)
	if err != nil {
		return "", err
	}
	lowerFrac, upperFrac := lower[len(lowerInt):], upper[len(upperInt):]
	if lowerInt == upperInt {
		return lowerInt + midpoint(lowerFrac, upperFrac), nil
	}
	if incremented, ok := increment(lowerInt); ok && incremented < upper {
		return incremented, nil
	}
	return lowerInt + midpoint(lowerFrac, ""), nil
}

func midpoint(lower, upper string) string {
	if upper != "" {
		common := 0
		for common < len(upper) && digitAt(lower, common) == upper[common] {
			common++
		}
		if common > 0 {
			rest := ""
			if common < len(lower) {
				rest = lower[common:]
			}
			return upper[:common] + midpoint(rest, upper[common:])
		}
	}
	lowDigit := 0
	if lower != "" {
		lowDigit = strings.IndexByte(digits, lower[0])
	}
	highDigit := len(digits)
	if upper != "" {
		highDigit = strings.IndexByte(digits, upper[0])
	}
	if highDigit-lowDigit > 1 {
		return string(digits[(lowDigit+highDigit+1)/2])
	}
	if len(upper) > 1 {
		return upper[:1]
	}
	rest := ""
	if len(lower) > 1 {
		rest = lower[1:]
	}
	return string(digits[lowDigit]) + midpoint(rest, "")
}

func digitAt(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return zero
}

func increment(integer string) (string, bool) {
	head, tail := integer[0], []byte(integer[1:])
	carry := true
	for i := len(tail) - 1; carry && i >= 0; i-- {
		next := strings.IndexByte(digits, tail[i]) + 1
		if next == len(digits) {
			tail[i] = zero
		} else {
			tail[i] = digits[next]
			carry = false
		}
	}
	if !carry {
		return string(head) + string(tail), true
	}
	switch head {
	case 'Z':
		return "a" + string(zero), true
	case 'z':
		return "", false
	}
	head++
	if head > 'a' {
		tail = append(tail, zero)
	} else {
		tail = tail[:len(tail)-1]
	}
	return string(head) + string(tail), true
}

// decrement returns the integer just below integer, which must be larger
// than smallestInteger.
func decrement(integer string) string {
	head, tail := integer[0], []byte(integer[1:])
	borrow := true
	for i := len(tail) - 1; borrow && i >= 0; i-- {
		previous := strings.IndexByte(digits, tail[i]) - 1
		if previous == -1 {
			tail[i] = lastDigit
		} else {
			tail[i] = digits[previous]
			borrow = false
		}
	}
	if !borrow {
		return string(head) + string(tail)
	}
	if head == 'a' {
		return "Z" + string(lastDigit)
	}
	head--
	if head < 'Z' {
		tail = append(tail, lastDigit)
	} else {
		tail = tail[:len(tail)-1]
	}
	return string(head) + string(tail)
}

func integerPart(key string) (string, error) {
	length, err := integerLength(key[0])
	if err != nil {
		return "", err
	}
	if length > len(key) {
		return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	return key[:length], nil
}

func integerLength(head byte) (int, error) {
	switch {
	case head >= 'a' && head <= 'z':
		return int(head-'a') + 2, nil
	case head >= 'A' && head <= 'Z':
		return int('Z'-head) + 2, nil
	}
	return 0, fmt.Errorf("%w: bad head %q", ErrInvalidKey, string(head))
}

func validate(key string) error {
	if key == smallestInteger {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	integer, err := integerPart(key)
	if err != nil {
		return err
	}
	if strings.Trim(integer[1:], digits) != "" {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	fraction := key[len(integer):]
	if strings.Trim(fraction, digits) != "" || strings.HasSuffix(fraction, string(zero)) {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	return nil
}
