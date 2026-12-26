package app

import (
	"html/template"
	"strings"
)

// partOf fills the name into the translated "Part of {name}" sentence; the name
// stays "HEL.ink" in every language, as in the hop-ui footer.
func partOf(s string) template.HTML {
	return template.HTML(strings.Replace(template.HTMLEscapeString(s), "{name}", "<b>HEL.ink</b>", 1))
}
