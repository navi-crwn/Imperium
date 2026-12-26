package app

// Labels of the pager's Previous button and page number, in the order of langOrder.
var pagerText = map[string][9]string{
	"page.prev": {"Previous", "上一页", "Zurück", "Sebelumnya", "前へ", "Anterior", "Anterior", "Précédente", "Назад"},
	"page.n":    {"Page %d", "第 %d 页", "Seite %d", "Halaman %d", "%d ページ", "Página %d", "Página %d", "Page %d", "Страница %d"},
}

func init() {
	for key, vals := range pagerText {
		for i, lang := range langOrder {
			if catalog[lang] == nil {
				catalog[lang] = map[string]string{}
			}
			catalog[lang][key] = vals[i]
		}
	}
}
