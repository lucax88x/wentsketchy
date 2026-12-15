package items

import "strings"

type Batches = [][]string

func batch(arr Batches, args []string) Batches {
	return append(arr, args)
}

func s(args ...string) []string {
	return args
}

func m(left []string, right []string) []string {
	return append(left, right...)
}

func pointer(i int) *int {
	return &i
}

func Flatten(slices ...[]string) []string {
	result := []string{}
	for _, slice := range slices {
		result = append(result, slice...)
	}
	return result
}

// cleanText drops control characters, which would break a label or menu row.
func cleanText(value string) string {
	return strings.Join(strings.FieldsFunc(value, func(r rune) bool { return r < 32 || r == 127 }), " ")
}
