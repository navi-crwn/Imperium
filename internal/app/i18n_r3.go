package app

// Round-3 strings (phase A fixes): the result of an activity-log row, plain error pages, the Visit / Copy
// column, the apps list. Nine languages in the order of langOrder: en, zh-CN, de, id, ja, pt-BR, es, fr, ru.
var r3Text = map[string][9]string{
	"audit.done":   {"Done", "完成", "Erledigt", "Berhasil", "完了", "Concluído", "Hecho", "Fait", "Выполнено"},
	"audit.failed": {"Failed", "失败", "Fehlgeschlagen", "Gagal", "失敗", "Falhou", "Falló", "Échec", "Ошибка"},
	"col.result":   {"Result", "结果", "Ergebnis", "Hasil", "結果", "Resultado", "Resultado", "Résultat", "Результат"},
	"col.open":     {"Open", "打开", "Öffnen", "Buka", "開く", "Abrir", "Abrir", "Ouvrir", "Открыть"},
	"col.clicks":   {"Clicks", "点击", "Klicks", "Klik", "クリック", "Cliques", "Clics", "Clics", "Клики"},
	"col.views":    {"Views", "浏览", "Aufrufe", "Dilihat", "表示回数", "Visualizações", "Vistas", "Vues", "Просмотры"},
	"col.size":     {"Size", "大小", "Größe", "Ukuran", "サイズ", "Tamanho", "Tamaño", "Taille", "Размер"},
}

func init() { addText(r3Text) }

// addText merges a table of nine translations per key into the catalog.
func addText(t map[string][9]string) {
	for key, vals := range t {
		for i, lang := range langOrder {
			if catalog[lang] == nil {
				catalog[lang] = map[string]string{}
			}
			catalog[lang][key] = vals[i]
		}
	}
}
