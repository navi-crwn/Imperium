package app

import (
	"html/template"
	"strings"
)

// Labels of the Visit and Copy link buttons on content rows and detail pages, in the order of langOrder.
var visitText = map[string][9]string{
	"row.visit":  {"Visit", "访问", "Öffnen", "Kunjungi", "開く", "Visitar", "Visitar", "Visiter", "Открыть"},
	"row.copy":   {"Copy link", "复制链接", "Link kopieren", "Salin tautan", "リンクをコピー", "Copiar link", "Copiar enlace", "Copier le lien", "Копировать ссылку"},
	"row.copied": {"Copied", "已复制", "Kopiert", "Disalin", "コピーしました", "Copiado", "Copiado", "Copié", "Скопировано"},
}

func init() {
	for key, vals := range visitText {
		for i, lang := range langOrder {
			if catalog[lang] == nil {
				catalog[lang] = map[string]string{}
			}
			catalog[lang][key] = vals[i]
		}
	}
}

// webURL reports whether u is an http(s) address: only those become links (javascript:, data: stay text).
func webURL(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

// visitButtons is "Visit ↗" (new tab) and "Copy link" for a public address, so a row opens the user's page, link or
// file straight away instead of through the detail page. Empty for anything that is not an http(s) address.
func visitButtons(l, u string) template.HTML {
	if !webURL(u) {
		return ""
	}
	return template.HTML(`<span class="visit-links"><a class="btn sm" href="` + esc(u) + `" target="_blank" rel="noopener noreferrer">` +
		esc(tl(l, "row.visit")) + ` ↗</a><button type="button" class="btn sm" data-copy="` + esc(u) + `" data-copied="` +
		esc(tl(l, "row.copied")) + `">` + esc(tl(l, "row.copy")) + `</button></span>`)
}
