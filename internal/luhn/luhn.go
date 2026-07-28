package luhn

import "unicode"

// Valid проверяет, что строка состоит только из цифр и проходит проверку по алгоритму Луна
func Valid(number string) bool {
	if number == "" {
		return false
	}

	sum := 0
	alternate := false
	for i := len(number) - 1; i >= 0; i-- {
		r := rune(number[i])
		if !unicode.IsDigit(r) {
			return false
		}
		n := int(r - '0')
		if alternate {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
		alternate = !alternate
	}
	return sum%10 == 0
}
