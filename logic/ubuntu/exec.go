package ubuntu

import "strings"

// ParseExec separa la clave Exec de un archivo .desktop en programa y
// argumentos. Respeta las comillas y quita los códigos de campo como %U, que
// solo sirven para abrir archivos con el programa.
func ParseExec(line string) []string {
	var (
		args    []string
		current strings.Builder
		quoted  bool
		started bool
	)
	flush := func() {
		if started {
			args = append(args, current.String())
			current.Reset()
			started = false
		}
	}

	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		hasNext := i+1 < len(runes)
		switch {
		case r == '"':
			quoted = !quoted
			started = true
		case r == '\\' && quoted && hasNext:
			i++
			current.WriteRune(runes[i])
		case r == '%' && hasNext:
			i++
			if runes[i] == '%' {
				current.WriteRune('%')
				started = true
			}
		case !quoted && (r == ' ' || r == '\t'):
			flush()
		default:
			current.WriteRune(r)
			started = true
		}
	}
	flush()
	return args
}
