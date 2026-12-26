package app

// Round-3 strings (phase A fixes): the result of an activity-log row, plain error pages, the Visit / Copy
// column, the apps list. Nine languages in the order of langOrder: en, zh-CN, de, id, ja, pt-BR, es, fr, ru.
var r3Text = map[string][9]string{
	"audit.done":             {"Done", "完成", "Erledigt", "Berhasil", "完了", "Concluído", "Hecho", "Fait", "Выполнено"},
	"audit.failed":           {"Failed", "失败", "Fehlgeschlagen", "Gagal", "失敗", "Falhou", "Falló", "Échec", "Ошибка"},
	"col.result":             {"Result", "结果", "Ergebnis", "Hasil", "結果", "Resultado", "Resultado", "Résultat", "Результат"},
	"col.open":               {"Open", "打开", "Öffnen", "Buka", "開く", "Abrir", "Abrir", "Ouvrir", "Открыть"},
	"col.clicks":             {"Clicks", "点击", "Klicks", "Klik", "クリック", "Cliques", "Clics", "Clics", "Клики"},
	"col.views":              {"Views", "浏览", "Aufrufe", "Dilihat", "表示回数", "Visualizações", "Vistas", "Vues", "Просмотры"},
	"col.size":               {"Size", "大小", "Größe", "Ukuran", "サイズ", "Tamanho", "Tamaño", "Taille", "Размер"},
	"err.tech":               {"Technical details", "技术细节", "Technische Details", "Detail teknis", "技術的な詳細", "Detalhes técnicos", "Detalles técnicos", "Détails techniques", "Технические подробности"},
	"err.h.title":            {"Not found", "未找到", "Nicht gefunden", "Tidak ditemukan", "見つかりません", "Não encontrado", "No encontrado", "Introuvable", "Не найдено"},
	"err.h.not_found":        {"This item doesn't exist any more. It may have been deleted.", "此项目已不存在,可能已被删除。", "Dieser Eintrag existiert nicht mehr. Vielleicht wurde er gelöscht.", "Item ini sudah tidak ada. Mungkin sudah dihapus.", "この項目はもうありません。削除された可能性があります。", "Este item não existe mais. Talvez tenha sido excluído.", "Este elemento ya no existe. Puede que se haya eliminado.", "Cet élément n'existe plus. Il a peut-être été supprimé.", "Этого больше нет. Возможно, его удалили."},
	"err.h.no_page":          {"%s doesn't offer this page.", "%s 没有这个页面。", "%s bietet diese Seite nicht an.", "%s tidak punya halaman ini.", "%s にはこのページがありません。", "%s não oferece esta página.", "%s no ofrece esta página.", "%s ne propose pas cette page.", "В %s нет такой страницы."},
	"err.h.unreachable":      {"%s can't be reached right now. Try again in a minute.", "目前无法连接 %s。请稍后再试。", "%s ist gerade nicht erreichbar. Versuche es in einer Minute noch einmal.", "%s sedang tidak bisa dihubungi. Coba lagi sebentar lagi.", "%s に現在接続できません。少し待ってからもう一度お試しください。", "Não foi possível acessar %s agora. Tente de novo em um minuto.", "No se puede conectar con %s ahora mismo. Inténtalo de nuevo en un minuto.", "%s est injoignable pour le moment. Réessayez dans une minute.", "%s сейчас недоступно. Попробуйте через минуту."},
	"err.h.refused":          {"%s refused Imperium's request. Its connection key may be wrong; ask whoever set up the server.", "%s 拒绝了 Imperium 的请求。连接密钥可能不对,请联系服务器管理员。", "%s hat die Anfrage von Imperium abgelehnt. Vielleicht stimmt der Verbindungsschlüssel nicht; frag die Person, die den Server eingerichtet hat.", "%s menolak permintaan Imperium. Mungkin kunci koneksinya salah; tanyakan ke orang yang memasang server.", "%s が Imperium の要求を拒否しました。接続キーが間違っている可能性があります。サーバーを設定した人に確認してください。", "%s recusou o pedido do Imperium. A chave de conexão pode estar errada; fale com quem configurou o servidor.", "%s rechazó la petición de Imperium. Puede que la clave de conexión sea incorrecta; pregunta a quien configuró el servidor.", "%s a refusé la demande d'Imperium. La clé de connexion est peut-être erronée ; demandez à la personne qui a installé le serveur.", "%s отклонило запрос Imperium. Возможно, неверный ключ подключения; спросите того, кто настраивал сервер."},
	"err.h.broken":           {"%s ran into a problem. Try again in a minute.", "%s 出了问题。请稍后再试。", "%s hatte ein Problem. Versuche es in einer Minute noch einmal.", "%s sedang bermasalah. Coba lagi sebentar lagi.", "%s で問題が起きました。少し待ってからもう一度お試しください。", "%s teve um problema. Tente de novo em um minuto.", "%s tuvo un problema. Inténtalo de nuevo en un minuto.", "%s a rencontré un problème. Réessayez dans une minute.", "В %s произошла ошибка. Попробуйте через минуту."},
	"err.h.unknown_app":      {"There is no app with this name.", "没有这个名称的应用。", "Es gibt keine App mit diesem Namen.", "Tidak ada aplikasi dengan nama ini.", "この名前のアプリはありません。", "Não existe um app com este nome.", "No hay ninguna app con este nombre.", "Aucune app ne porte ce nom.", "Приложения с таким именем нет."},
	"health.ok":              {"Working", "正常", "Läuft", "Berjalan normal", "稼働中", "Funcionando", "Funcionando", "Fonctionne", "Работает"},
	"health.down":            {"Offline (can't be reached)", "离线(无法连接)", "Offline (nicht erreichbar)", "Mati (tidak bisa dihubungi)", "オフライン(接続できません)", "Fora do ar (sem acesso)", "Sin conexión (no responde)", "Hors ligne (injoignable)", "Не в сети (недоступно)"},
	"health.down_since":      {"Can't be reached since %s", "自 %s 起无法连接", "Nicht erreichbar seit %s", "Tidak bisa dihubungi sejak %s", "%s から接続できません", "Sem acesso desde %s", "No responde desde %s", "Injoignable depuis %s", "Недоступно с %s"},
	"health.unknown":         {"Not checked yet", "尚未检查", "Noch nicht geprüft", "Belum dicek", "まだ確認していません", "Ainda não verificado", "Aún sin comprobar", "Pas encore vérifié", "Ещё не проверено"},
	"appinfo.no_admin":       {"This app can't be managed from Imperium: it has no admin connection. You can still see whether it is up.", "无法在 Imperium 中管理此应用:它没有管理连接。你仍然可以查看它是否在线。", "Diese App lässt sich nicht in Imperium verwalten: Sie hat keine Admin-Verbindung. Ob sie läuft, siehst du trotzdem.", "Aplikasi ini tidak bisa dikelola dari Imperium karena tidak punya sambungan admin. Anda tetap bisa melihat apakah aplikasinya hidup.", "このアプリには管理用の接続がないため、Imperium から管理できません。稼働しているかどうかは確認できます。", "Este app não pode ser gerenciado pelo Imperium: ele não tem conexão de administração. Você ainda pode ver se ele está no ar.", "Esta app no se puede gestionar desde Imperium: no tiene conexión de administración. Aun así puedes ver si está en marcha.", "Cette app ne peut pas être gérée depuis Imperium : elle n'a pas de connexion d'administration. Vous pouvez quand même voir si elle fonctionne.", "Этим приложением нельзя управлять из Imperium: у него нет подключения для администрирования. Но можно видеть, работает ли оно."},
	"appinfo.down":           {"%s can't be reached right now.", "目前无法连接 %s。", "%s ist gerade nicht erreichbar.", "%s sedang tidak bisa dihubungi.", "%s に現在接続できません。", "Não é possível acessar %s agora.", "No se puede conectar con %s ahora mismo.", "%s est injoignable pour le moment.", "%s сейчас недоступно."},
	"appinfo.retry":          {"Check again", "再次检查", "Erneut prüfen", "Cek lagi", "もう一度確認", "Verificar de novo", "Comprobar otra vez", "Vérifier à nouveau", "Проверить снова"},
	"appinfo.open_site":      {"Open site", "打开网站", "Seite öffnen", "Buka situs", "サイトを開く", "Abrir site", "Abrir sitio", "Ouvrir le site", "Открыть сайт"},
	"apps.hub_name":          {"HOP ID (accounts)", "HOP ID(账户)", "HOP ID (Konten)", "HOP ID (akun)", "HOP ID(アカウント)", "HOP ID (contas)", "HOP ID (cuentas)", "HOP ID (comptes)", "HOP ID (аккаунты)"},
	"apps.no_admin":          {"Can't be managed here", "无法在此管理", "Hier nicht verwaltbar", "Tidak bisa dikelola di sini", "ここでは管理できません", "Não gerenciável aqui", "No se gestiona aquí", "Non gérable ici", "Здесь не управляется"},
	"chip.email_unconfirmed": {"Email not confirmed", "邮箱未确认", "E-Mail nicht bestätigt", "Email belum dikonfirmasi", "メール未確認", "E-mail não confirmado", "Correo sin confirmar", "E-mail non confirmé", "Почта не подтверждена"},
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
