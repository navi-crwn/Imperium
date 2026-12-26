package app

// The HOP family look (phase F): the new menu, plain words instead of keys, the Today page, dialogs that say what
// will happen, and the colour sets. Nine languages in the order of langOrder: en, zh-CN, de, id, ja, pt-BR, es, fr,
// ru. Some keys replace older wording ("HOP ID users" becomes "People", "Audit" becomes "Activity log"); the file is
// named so that its init runs after the other catalogue files.
var familyText = map[string][9]string{
	// Menu and shell.
	"tagline":              {"Admin", "管理", "Admin", "Admin", "管理", "Admin", "Admin", "Admin", "Админ"},
	"nav.home":             {"Today", "今天", "Heute", "Hari ini", "今日", "Hoje", "Hoy", "Aujourd'hui", "Сегодня"},
	"nav.users":            {"People", "用户", "Personen", "Pengguna", "ユーザー", "Pessoas", "Personas", "Personnes", "Люди"},
	"users.title":          {"People", "用户", "Personen", "Pengguna", "ユーザー", "Pessoas", "Personas", "Personnes", "Люди"},
	"nav.content":          {"Content", "内容", "Inhalte", "Konten", "コンテンツ", "Conteúdo", "Contenido", "Contenus", "Контент"},
	"nav.reports":          {"Reports", "举报", "Meldungen", "Laporan", "報告", "Denúncias", "Denuncias", "Signalements", "Жалобы"},
	"nav.apps":             {"Apps", "应用", "Apps", "Aplikasi", "アプリ", "Apps", "Apps", "Apps", "Приложения"},
	"apps.title":           {"Apps", "应用", "Apps", "Aplikasi", "アプリ", "Apps", "Apps", "Apps", "Приложения"},
	"apps.sync":            {"Refresh app list", "刷新应用列表", "App-Liste aktualisieren", "Muat ulang daftar aplikasi", "アプリ一覧を更新", "Atualizar lista de apps", "Actualizar lista de apps", "Actualiser la liste des apps", "Обновить список приложений"},
	"nav.notifications":    {"Problems", "问题", "Probleme", "Masalah", "問題", "Problemas", "Problemas", "Problèmes", "Проблемы"},
	"notif.title":          {"Problems", "问题", "Probleme", "Masalah", "問題", "Problemas", "Problemas", "Problèmes", "Проблемы"},
	"nav.audit":            {"Activity log", "活动记录", "Aktivitätsprotokoll", "Log aktivitas", "アクティビティログ", "Registro de atividade", "Registro de actividad", "Journal d'activité", "Журнал действий"},
	"audit.title":          {"Activity log", "活动记录", "Aktivitätsprotokoll", "Log aktivitas", "アクティビティログ", "Registro de atividade", "Registro de actividad", "Journal d'activité", "Журнал действий"},
	"nav.my_account":       {"My account", "我的账户", "Mein Konto", "Akun saya", "マイアカウント", "Minha conta", "Mi cuenta", "Mon compte", "Мой аккаунт"},
	"search.ph":            {"Search people, links, images…", "搜索用户、链接、图片…", "Personen, Links, Bilder suchen…", "Cari pengguna, tautan, gambar…", "ユーザー、リンク、画像を検索…", "Buscar pessoas, links, imagens…", "Buscar personas, enlaces, imágenes…", "Rechercher personnes, liens, images…", "Поиск людей, ссылок, изображений…"},
	"footer":               {"Every change you make is recorded.", "你做的每项更改都会被记录。", "Jede Änderung wird protokolliert.", "Setiap perubahan yang Anda buat dicatat.", "行ったすべての変更は記録されます。", "Cada alteração que você faz fica registrada.", "Cada cambio que haces queda registrado.", "Chaque modification est enregistrée.", "Каждое изменение записывается."},
	"pal.title":            {"Colours", "配色", "Farben", "Warna", "配色", "Cores", "Colores", "Couleurs", "Цвета"},
	"pal.classic":          {"Classic", "经典", "Klassisch", "Klasik", "クラシック", "Clássico", "Clásico", "Classique", "Классика"},
	"pal.mist":             {"Mist", "薄雾", "Nebel", "Kabut", "ミスト", "Névoa", "Niebla", "Brume", "Туман"},
	"pal.sand":             {"Sand", "沙色", "Sand", "Pasir", "サンド", "Areia", "Arena", "Sable", "Песок"},
	"raw.json":             {"Technical details", "技术细节", "Technische Details", "Detail teknis", "技術的な詳細", "Detalhes técnicos", "Detalles técnicos", "Détails techniques", "Технические подробности"},
	"action.reason":        {"Why? (saved in the activity log)", "原因(会记入活动记录)", "Warum? (wird im Aktivitätsprotokoll gespeichert)", "Alasannya? (disimpan di log aktivitas)", "理由(アクティビティログに保存されます)", "Por quê? (fica no registro de atividade)", "¿Por qué? (se guarda en el registro de actividad)", "Pourquoi ? (enregistré dans le journal d'activité)", "Причина (сохраняется в журнале действий)"},
	"bulk.reason":          {"Why? (saved in the activity log)", "原因(会记入活动记录)", "Warum? (wird im Aktivitätsprotokoll gespeichert)", "Alasannya? (disimpan di log aktivitas)", "理由(アクティビティログに保存されます)", "Por quê? (fica no registro de atividade)", "¿Por qué? (se guarda en el registro de actividad)", "Pourquoi ? (enregistré dans le journal d'activité)", "Причина (сохраняется в журнале действий)"},
	"action.revoke_tokens": {"Disconnect apps and scripts", "断开应用和脚本", "Apps und Skripte trennen", "Putuskan aplikasi & skrip", "アプリとスクリプトの接続を解除", "Desconectar apps e scripts", "Desconectar apps y scripts", "Déconnecter apps et scripts", "Отключить приложения и скрипты"},
	"kpi.slug_holds":       {"Reserved link names", "保留的链接名", "Reservierte Linknamen", "Nama tautan yang dicadangkan", "予約済みのリンク名", "Nomes de link reservados", "Nombres de enlace reservados", "Noms de lien réservés", "Зарезервированные имена ссылок"},
	"kpi.users_active_30d": {"Active this month", "本月活跃", "Diesen Monat aktiv", "Aktif bulan ini", "今月アクティブ", "Ativos este mês", "Activos este mes", "Actifs ce mois-ci", "Активны в этом месяце"},
	"kpi.sessions_live":    {"Signed in now", "当前已登录", "Gerade angemeldet", "Sedang masuk", "ログイン中", "Conectados agora", "Conectados ahora", "Connectés maintenant", "Сейчас в системе"},
	"f.all":                {"All", "全部", "Alle", "Semua", "すべて", "Todos", "Todos", "Tous", "Все"},
	"f.filter":             {"Filter", "筛选", "Filtern", "Saring", "絞り込む", "Filtrar", "Filtrar", "Filtrer", "Фильтр"},

	// Today.
	"home.morning":   {"Good morning, %s", "早上好,%s", "Guten Morgen, %s", "Selamat pagi, %s", "おはようございます、%s さん", "Bom dia, %s", "Buenos días, %s", "Bonjour, %s", "Доброе утро, %s"},
	"home.afternoon": {"Good afternoon, %s", "下午好,%s", "Guten Tag, %s", "Selamat siang, %s", "こんにちは、%s さん", "Boa tarde, %s", "Buenas tardes, %s", "Bonjour, %s", "Добрый день, %s"},
	"home.evening":   {"Good evening, %s", "晚上好,%s", "Guten Abend, %s", "Selamat malam, %s", "こんばんは、%s さん", "Boa noite, %s", "Buenas noches, %s", "Bonsoir, %s", "Добрый вечер, %s"},
	"home.attention": {"Needs attention", "需要处理", "Braucht Aufmerksamkeit", "Perlu perhatian", "要対応", "Precisa de atenção", "Requiere atención", "À traiter", "Требует внимания"},
	"todo.reports":   {"Open reports", "待处理举报", "Offene Meldungen", "Laporan terbuka", "未対応の報告", "Denúncias abertas", "Denuncias abiertas", "Signalements ouverts", "Открытые жалобы"},
	"todo.feedback":  {"New feedback", "新反馈", "Neues Feedback", "Masukan baru", "新しいフィードバック", "Feedback novo", "Comentarios nuevos", "Nouveaux retours", "Новые отзывы"},
	"todo.problems":  {"App problems", "应用问题", "App-Probleme", "Masalah aplikasi", "アプリの問題", "Problemas nos apps", "Problemas de apps", "Problèmes d'apps", "Проблемы приложений"},
	"todo.offline":   {"Apps offline", "离线应用", "Apps offline", "Aplikasi mati", "オフラインのアプリ", "Apps fora do ar", "Apps sin conexión", "Apps hors ligne", "Приложения не в сети"},
	"todo.none":      {"Nothing needs you right now.", "目前没有需要你处理的事。", "Gerade gibt es nichts zu tun.", "Saat ini tidak ada yang perlu ditangani.", "今は対応が必要なものはありません。", "Nada precisa de você agora.", "Ahora mismo no hay nada pendiente.", "Rien à traiter pour le moment.", "Сейчас ничего не требует внимания."},
	"home.all_ok":    {"All apps are working.", "所有应用运行正常。", "Alle Apps laufen.", "Semua aplikasi berjalan normal.", "すべてのアプリが稼働しています。", "Todos os apps estão funcionando.", "Todas las apps funcionan.", "Toutes les apps fonctionnent.", "Все приложения работают."},
	"home.some_down": {"%d of %d apps are working.", "%d / %d 个应用运行正常。", "%d von %d Apps laufen.", "%d dari %d aplikasi berjalan normal.", "%d / %d 個のアプリが稼働しています。", "%d de %d apps estão funcionando.", "%d de %d apps funcionan.", "%d apps sur %d fonctionnent.", "Работают %d из %d приложений."},
	"home.apps":      {"Apps", "应用", "Apps", "Aplikasi", "アプリ", "Apps", "Apps", "Apps", "Приложения"},
	"home.kpi":       {"Numbers", "数据", "Zahlen", "Angka", "数値", "Números", "Cifras", "Chiffres", "Цифры"},

	// Relative times.
	"rel.now":   {"just now", "刚刚", "gerade eben", "baru saja", "たった今", "agora mesmo", "ahora mismo", "à l'instant", "только что"},
	"rel.min":   {"%d min ago", "%d 分钟前", "vor %d Min.", "%d menit lalu", "%d 分前", "há %d min", "hace %d min", "il y a %d min", "%d мин назад"},
	"rel.hour":  {"%d h ago", "%d 小时前", "vor %d Std.", "%d jam lalu", "%d 時間前", "há %d h", "hace %d h", "il y a %d h", "%d ч назад"},
	"rel.day":   {"%d days ago", "%d 天前", "vor %d Tagen", "%d hari lalu", "%d 日前", "há %d dias", "hace %d días", "il y a %d jours", "%d дн. назад"},
	"rel.never": {"never", "从未", "nie", "belum pernah", "なし", "nunca", "nunca", "jamais", "никогда"},

	// Statuses, kinds and roles as words (label()).
	"st.live":             {"Live", "在线", "Online", "Aktif", "公開中", "No ar", "Publicado", "En ligne", "Активна"},
	"st.active":           {"Active", "正常", "Aktiv", "Aktif", "有効", "Ativo", "Activo", "Actif", "Активен"},
	"st.suspended":        {"Suspended", "已停用", "Gesperrt", "Ditangguhkan", "停止中", "Suspenso", "Suspendido", "Suspendu", "Приостановлен"},
	"st.hidden":           {"Hidden", "已隐藏", "Ausgeblendet", "Disembunyikan", "非表示", "Oculto", "Oculto", "Masqué", "Скрыто"},
	"st.visible":          {"Visible", "可见", "Sichtbar", "Terlihat", "表示中", "Visível", "Visible", "Visible", "Видно"},
	"st.private":          {"Private", "私密", "Privat", "Privat", "非公開", "Privado", "Privado", "Privé", "Личное"},
	"st.expiring":         {"Expiring", "即将过期", "Läuft ab", "Akan kedaluwarsa", "期限切れ間近", "Expirando", "Por caducar", "Expire bientôt", "Истекает"},
	"st.disabled":         {"Disabled", "已停用", "Deaktiviert", "Nonaktif", "無効", "Desativado", "Desactivado", "Désactivé", "Отключено"},
	"st.reported":         {"Reported", "被举报", "Gemeldet", "Dilaporkan", "報告あり", "Denunciado", "Denunciado", "Signalé", "Есть жалоба"},
	"st.open":             {"Open", "待处理", "Offen", "Terbuka", "未対応", "Aberta", "Abierta", "Ouvert", "Открыта"},
	"st.closed":           {"Closed", "已关闭", "Geschlossen", "Ditutup", "対応済み", "Fechada", "Cerrada", "Clos", "Закрыта"},
	"st.draft":            {"Draft", "草稿", "Entwurf", "Draf", "下書き", "Rascunho", "Borrador", "Brouillon", "Черновик"},
	"st.published":        {"Published", "已发布", "Veröffentlicht", "Terbit", "公開済み", "Publicado", "Publicado", "Publié", "Опубликовано"},
	"st.pending":          {"Waiting", "等待中", "Wartet", "Menunggu", "保留中", "Aguardando", "Pendiente", "En attente", "Ожидает"},
	"st.guest":            {"Guest", "访客", "Gast", "Tamu", "ゲスト", "Visitante", "Invitado", "Invité", "Гость"},
	"st.phishing":         {"Phishing", "钓鱼", "Phishing", "Phishing", "フィッシング", "Phishing", "Phishing", "Hameçonnage", "Фишинг"},
	"st.removed":          {"Removed", "已移除", "Entfernt", "Dihapus", "削除済み", "Removido", "Eliminado", "Supprimé", "Удалено"},
	"st.takedown":         {"Taken down", "已下架", "Offline genommen", "Ditarik", "公開停止", "Retirado", "Retirado", "Retiré", "Изъято"},
	"st.nsfw":             {"Adult", "成人", "Ab 18", "Dewasa", "成人向け", "Adulto", "Adulto", "Adulte", "18+"},
	"st.sensitive":        {"Sensitive", "敏感", "Sensibel", "Sensitif", "センシティブ", "Sensível", "Sensible", "Sensible", "Чувствительное"},
	"st.flag":             {"Flagged automatically", "自动标记", "Automatisch markiert", "Ditandai otomatis", "自動で検出", "Marcado automaticamente", "Marcado automáticamente", "Signalé automatiquement", "Отмечено автоматически"},
	"st.report":           {"Visitor report", "访客举报", "Meldung von Besuchern", "Laporan pengunjung", "訪問者からの報告", "Denúncia de visitante", "Denuncia de visitante", "Signalement d'un visiteur", "Жалоба посетителя"},
	"st.image":            {"Image", "图片", "Bild", "Gambar", "画像", "Imagem", "Imagen", "Image", "Изображение"},
	"st.link":             {"Link", "链接", "Link", "Tautan", "リンク", "Link", "Enlace", "Lien", "Ссылка"},
	"st.note":             {"Note", "笔记", "Notiz", "Catatan", "ノート", "Nota", "Nota", "Note", "Заметка"},
	"st.bio_page":         {"Bio page", "Bio 页面", "Bio-Seite", "Halaman bio", "Bio ページ", "Página bio", "Página bio", "Page bio", "Bio-страница"},
	"st.album":            {"Album", "相册", "Album", "Album", "アルバム", "Álbum", "Álbum", "Album", "Альбом"},
	"st.user":             {"Person", "用户", "Person", "Pengguna", "ユーザー", "Pessoa", "Persona", "Personne", "Человек"},
	"role.name.owner":     {"Owner", "所有者", "Inhaber", "Pemilik", "オーナー", "Proprietário", "Propietario", "Propriétaire", "Владелец"},
	"role.name.admin":     {"Admin", "管理员", "Admin", "Admin", "管理者", "Admin", "Admin", "Admin", "Админ"},
	"role.name.moderator": {"Moderator", "版主", "Moderator", "Moderator", "モデレーター", "Moderador", "Moderador", "Modérateur", "Модератор"},
	"role.name.support":   {"Support", "客服", "Support", "Dukungan", "サポート", "Suporte", "Soporte", "Support", "Поддержка"},
	"role.admin_of":       {"%s admin", "%s 管理员", "%s-Admin", "Admin %s", "%s 管理者", "Admin do %s", "Admin de %s", "Admin %s", "Админ %s"},

	// Activity log sentences.
	"aud.login":           {"Signed in", "登录", "Angemeldet", "Masuk", "サインイン", "Entrou", "Inició sesión", "Connexion", "Вход"},
	"aud.logout":          {"Signed out", "退出登录", "Abgemeldet", "Keluar", "サインアウト", "Saiu", "Cerró sesión", "Déconnexion", "Выход"},
	"aud.login.denied":    {"Sign-in refused (no admin role)", "登录被拒(无管理角色)", "Anmeldung abgelehnt (keine Admin-Rolle)", "Masuk ditolak (tidak punya peran admin)", "サインイン拒否(管理ロールなし)", "Entrada recusada (sem função de admin)", "Inicio de sesión rechazado (sin rol de admin)", "Connexion refusée (pas de rôle admin)", "Вход отклонён (нет роли администратора)"},
	"aud.login.no_mfa":    {"Sign-in refused (two-step sign-in is off)", "登录被拒(未开启两步验证)", "Anmeldung abgelehnt (Zwei-Faktor aus)", "Masuk ditolak (verifikasi dua langkah belum aktif)", "サインイン拒否(2 段階認証が未設定)", "Entrada recusada (verificação em duas etapas desligada)", "Inicio de sesión rechazado (verificación en dos pasos desactivada)", "Connexion refusée (double authentification désactivée)", "Вход отклонён (двухэтапный вход выключен)"},
	"aud.apps.sync":       {"Refreshed the app list", "刷新了应用列表", "App-Liste aktualisiert", "Memuat ulang daftar aplikasi", "アプリ一覧を更新", "Atualizou a lista de apps", "Actualizó la lista de apps", "Liste des apps actualisée", "Обновлён список приложений"},
	"aud.session.revoked": {"Signed out by HOP ID (role or account changed)", "被 HOP ID 退出(角色或账户已变更)", "Von HOP ID abgemeldet (Rolle oder Konto geändert)", "Dikeluarkan oleh HOP ID (peran atau akun berubah)", "HOP ID によりサインアウト(ロールまたはアカウントが変更)", "Desconectado pelo HOP ID (função ou conta mudou)", "Sesión cerrada por HOP ID (cambió el rol o la cuenta)", "Déconnecté par HOP ID (rôle ou compte modifié)", "Выход по решению HOP ID (изменились роль или аккаунт)"},
	"aud.settings.update": {"Changed %s settings", "更改了 %s 的设置", "%s-Einstellungen geändert", "Mengubah pengaturan %s", "%s の設定を変更", "Alterou as configurações do %s", "Cambió los ajustes de %s", "Réglages de %s modifiés", "Изменены настройки %s"},
	"aud.user.note":       {"Added a note to %s", "给 %s 添加了备注", "Notiz zu %s hinzugefügt", "Menambah catatan untuk %s", "%s にメモを追加", "Adicionou uma nota a %s", "Añadió una nota a %s", "Note ajoutée à %s", "Добавлена заметка для %s"},
	"aud.user.set_roles":  {"Changed the roles of %s", "更改了 %s 的角色", "Rollen von %s geändert", "Mengubah peran %s", "%s のロールを変更", "Alterou as funções de %s", "Cambió los roles de %s", "Rôles de %s modifiés", "Изменены роли %s"},
	"col.what":            {"What", "内容", "Was", "Apa", "内容", "O quê", "Qué", "Quoi", "Что"},

	// Dialogs: one sentence that says what happens.
	"dlg.what.suspend":         {"%s can't sign in to any HOP app until you activate the account again.", "%s 将无法登录任何 HOP 应用,直到你重新启用该账户。", "%s kann sich bei keiner HOP-App mehr anmelden, bis du das Konto wieder entsperrst.", "%s tidak bisa masuk ke aplikasi HOP mana pun sampai akunnya diaktifkan lagi.", "アカウントを再び有効にするまで、%s はどの HOP アプリにもサインインできません。", "%s não poderá entrar em nenhum app HOP até você reativar a conta.", "%s no podrá entrar en ninguna app de HOP hasta que reactives la cuenta.", "%s ne pourra se connecter à aucune app HOP tant que vous ne réactivez pas le compte.", "%s не сможет войти ни в одно приложение HOP, пока вы снова не активируете аккаунт."},
	"dlg.what.activate":        {"%s can sign in again.", "%s 可以再次登录。", "%s kann sich wieder anmelden.", "%s bisa masuk lagi.", "%s は再びサインインできるようになります。", "%s poderá entrar de novo.", "%s podrá volver a entrar.", "%s pourra se reconnecter.", "%s снова сможет входить."},
	"dlg.what.revoke_sessions": {"Signs %s out of every device. They can sign in again.", "让 %s 在所有设备上退出登录。之后仍可重新登录。", "Meldet %s auf allen Geräten ab. Eine neue Anmeldung ist möglich.", "Mengeluarkan %s dari semua perangkat. Mereka masih bisa masuk lagi.", "%s をすべての端末からサインアウトさせます。再度サインインは可能です。", "Desconecta %s de todos os dispositivos. A pessoa pode entrar de novo.", "Cierra la sesión de %s en todos los dispositivos. Puede volver a entrar.", "Déconnecte %s de tous les appareils. La personne pourra se reconnecter.", "Выводит %s из системы на всех устройствах. Войти снова можно."},
	"dlg.what.revoke_tokens":   {"Apps and scripts that use the API tokens of %s stop working until new tokens are made.", "使用 %s 的 API 令牌的应用和脚本将停止工作,直到创建新令牌。", "Apps und Skripte mit den API-Token von %s funktionieren erst wieder mit neuen Token.", "Aplikasi dan skrip yang memakai token API %s berhenti bekerja sampai token baru dibuat.", "%s の API トークンを使うアプリやスクリプトは、新しいトークンを作るまで動かなくなります。", "Apps e scripts que usam os tokens de API de %s param até que novos tokens sejam criados.", "Las apps y scripts que usan los tokens de API de %s dejan de funcionar hasta que se creen otros.", "Les apps et scripts qui utilisent les jetons API de %s s'arrêtent jusqu'à la création de nouveaux jetons.", "Приложения и скрипты с API-токенами %s перестанут работать, пока не будут созданы новые токены."},
	"dlg.what.delete_user":     {"Deletes the account of %s with all their links, images and notes. This can't be undone.", "删除 %s 的账户及其所有链接、图片和笔记。此操作无法撤销。", "Löscht das Konto von %s mit allen Links, Bildern und Notizen. Das lässt sich nicht rückgängig machen.", "Menghapus akun %s beserta semua tautan, gambar, dan catatannya. Ini tidak bisa dibatalkan.", "%s のアカウントと、そのリンク・画像・ノートをすべて削除します。元に戻せません。", "Exclui a conta de %s com todos os links, imagens e notas. Não dá para desfazer.", "Elimina la cuenta de %s con todos sus enlaces, imágenes y notas. No se puede deshacer.", "Supprime le compte de %s avec tous ses liens, images et notes. Action irréversible.", "Удаляет аккаунт %s со всеми ссылками, изображениями и заметками. Отменить нельзя."},
	"dlg.what.hide":            {"Hides %s from the public. You can show it again later.", "对公众隐藏 %s。之后可以重新显示。", "Blendet %s für die Öffentlichkeit aus. Du kannst es später wieder einblenden.", "Menyembunyikan %s dari publik. Nanti bisa ditampilkan lagi.", "%s を一般公開から隠します。あとで再表示できます。", "Esconde %s do público. Dá para mostrar de novo depois.", "Oculta %s al público. Puedes volver a mostrarlo después.", "Masque %s au public. Vous pourrez le réafficher plus tard.", "Скрывает %s от всех. Позже можно показать снова."},
	"dlg.what.unhide":          {"Shows %s to the public again.", "重新向公众显示 %s。", "Zeigt %s wieder öffentlich.", "Menampilkan %s ke publik lagi.", "%s を再び公開します。", "Mostra %s ao público de novo.", "Vuelve a mostrar %s al público.", "Réaffiche %s au public.", "Снова показывает %s всем."},
	"dlg.what.delete":          {"Deletes %s for good. This can't be undone.", "永久删除 %s。此操作无法撤销。", "Löscht %s endgültig. Das lässt sich nicht rückgängig machen.", "Menghapus %s untuk selamanya. Ini tidak bisa dibatalkan.", "%s を完全に削除します。元に戻せません。", "Exclui %s de vez. Não dá para desfazer.", "Elimina %s para siempre. No se puede deshacer.", "Supprime définitivement %s. Action irréversible.", "Удаляет %s навсегда. Отменить нельзя."},
	"dlg.what.disable":         {"Turns %s off: visitors get a \"not available\" page. You can turn it on again.", "停用 %s:访客会看到“不可用”页面。之后可以重新启用。", "Schaltet %s ab: Besucher sehen „nicht verfügbar“. Du kannst es wieder einschalten.", "Mematikan %s: pengunjung akan melihat halaman \"tidak tersedia\". Nanti bisa dinyalakan lagi.", "%s を無効にします。訪問者には「利用できません」と表示されます。あとで有効にできます。", "Desativa %s: visitantes veem uma página de \"indisponível\". Dá para ativar de novo.", "Desactiva %s: las visitas ven una página de \"no disponible\". Puedes activarlo de nuevo.", "Désactive %s : les visiteurs voient une page « indisponible ». Vous pourrez le réactiver.", "Отключает %s: посетители увидят «недоступно». Позже можно включить снова."},
	"dlg.what.dismiss":         {"Closes the report and leaves %s as it is.", "关闭举报,%s 保持不变。", "Schließt die Meldung und lässt %s unverändert.", "Menutup laporan dan membiarkan %s apa adanya.", "報告を閉じ、%s はそのままにします。", "Fecha a denúncia e deixa %s como está.", "Cierra la denuncia y deja %s como está.", "Clôt le signalement et laisse %s tel quel.", "Закрывает жалобу, %s остаётся как есть."},
	"dlg.what.close":           {"Closes the report and leaves %s as it is.", "关闭举报,%s 保持不变。", "Schließt die Meldung und lässt %s unverändert.", "Menutup laporan dan membiarkan %s apa adanya.", "報告を閉じ、%s はそのままにします。", "Fecha a denúncia e deixa %s como está.", "Cierra la denuncia y deja %s como está.", "Clôt le signalement et laisse %s tel quel.", "Закрывает жалобу, %s остаётся как есть."},
	"dlg.what.resolve":         {"Marks the report about %s as handled.", "将关于 %s 的举报标记为已处理。", "Markiert die Meldung zu %s als erledigt.", "Menandai laporan tentang %s sudah ditangani.", "%s についての報告を対応済みにします。", "Marca a denúncia sobre %s como resolvida.", "Marca la denuncia sobre %s como resuelta.", "Marque le signalement concernant %s comme traité.", "Отмечает жалобу на %s как решённую."},
	"dlg.what.ban_ip":          {"Blocks the address that uploaded %s from uploading again.", "阻止上传 %s 的地址再次上传。", "Sperrt die Adresse, von der %s hochgeladen wurde, für weitere Uploads.", "Memblokir alamat yang mengunggah %s agar tidak bisa mengunggah lagi.", "%s をアップロードしたアドレスからの今後のアップロードをブロックします。", "Bloqueia o endereço que enviou %s de enviar de novo.", "Bloquea la dirección que subió %s para que no vuelva a subir.", "Empêche l'adresse qui a envoyé %s d'envoyer à nouveau.", "Запрещает адресу, с которого загружено %s, загружать снова."},
	"dlg.what.confirm":         {"%s stays blocked and the flag is closed.", "%s 保持封禁,标记关闭。", "%s bleibt gesperrt, die Markierung wird geschlossen.", "%s tetap diblokir dan tandanya ditutup.", "%s はブロックされたままになり、フラグは閉じられます。", "%s continua bloqueado e a marcação é fechada.", "%s sigue bloqueado y la marca se cierra.", "%s reste bloqué et le signalement est clos.", "%s остаётся заблокированным, отметка закрывается."},
	"dlg.what.restore":         {"%s is shown again and the flag is closed.", "%s 重新显示,标记关闭。", "%s wird wieder angezeigt, die Markierung wird geschlossen.", "%s ditampilkan lagi dan tandanya ditutup.", "%s は再び表示され、フラグは閉じられます。", "%s volta a aparecer e a marcação é fechada.", "%s vuelve a mostrarse y la marca se cierra.", "%s est de nouveau visible et le signalement est clos.", "%s снова показывается, отметка закрывается."},
	"dlg.what.generic":         {"This is written to the activity log with your reason.", "此操作会连同原因记入活动记录。", "Das wird mit deiner Begründung im Aktivitätsprotokoll gespeichert.", "Tindakan ini dicatat di log aktivitas beserta alasan Anda.", "この操作は理由とともにアクティビティログに記録されます。", "Isto fica no registro de atividade com o seu motivo.", "Esto se guarda en el registro de actividad con tu motivo.", "Ceci est enregistré dans le journal d'activité avec votre raison.", "Это записывается в журнал действий вместе с причиной."},
	"rsn.quick":                {"Quick reasons", "常用原因", "Häufige Gründe", "Alasan cepat", "よく使う理由", "Motivos rápidos", "Motivos rápidos", "Raisons rapides", "Частые причины"},
	"rsn.spam":                 {"Spam", "垃圾信息", "Spam", "Spam", "スパム", "Spam", "Spam", "Spam", "Спам"},
	"rsn.illegal":              {"Illegal content", "违法内容", "Illegaler Inhalt", "Konten ilegal", "違法なコンテンツ", "Conteúdo ilegal", "Contenido ilegal", "Contenu illégal", "Незаконный контент"},
	"rsn.copyright":            {"Copyright", "版权", "Urheberrecht", "Hak cipta", "著作権", "Direitos autorais", "Derechos de autor", "Droit d'auteur", "Авторские права"},
	"rsn.abuse":                {"Abuse or harassment", "辱骂或骚扰", "Missbrauch oder Belästigung", "Pelecehan atau penyalahgunaan", "嫌がらせ・悪用", "Abuso ou assédio", "Abuso o acoso", "Abus ou harcèlement", "Оскорбления или травля"},
	"rsn.request":              {"The owner asked for it", "本人要求", "Auf Wunsch der Person", "Permintaan pemiliknya", "本人の依頼", "Pedido do dono", "Lo pidió la persona", "À la demande de la personne", "По просьбе владельца"},

	// Reports queue.
	"rep.score":      {"Detected automatically, risk score %v/100", "自动检测,风险评分 %v/100", "Automatisch erkannt, Risikowert %v/100", "Terdeteksi otomatis, skor risiko %v/100", "自動検出、リスクスコア %v/100", "Detectado automaticamente, risco %v/100", "Detectado automáticamente, riesgo %v/100", "Détecté automatiquement, score de risque %v/100", "Найдено автоматически, риск %v/100"},
	"rep.all_apps":   {"All apps", "所有应用", "Alle Apps", "Semua aplikasi", "すべてのアプリ", "Todos os apps", "Todas las apps", "Toutes les apps", "Все приложения"},
	"rep.view":       {"View", "查看", "Ansehen", "Lihat", "見る", "Ver", "Ver", "Voir", "Открыть"},
	"rep.none":       {"No open reports. Nice.", "没有待处理的举报。", "Keine offenen Meldungen.", "Tidak ada laporan terbuka.", "未対応の報告はありません。", "Nenhuma denúncia aberta.", "No hay denuncias abiertas.", "Aucun signalement ouvert.", "Открытых жалоб нет."},
	"rep.app_failed": {"Could not read the reports of: %s", "无法读取以下应用的举报:%s", "Meldungen konnten nicht gelesen werden von: %s", "Laporan dari aplikasi ini tidak bisa dibaca: %s", "次のアプリの報告を読み込めませんでした: %s", "Não foi possível ler as denúncias de: %s", "No se pudieron leer las denuncias de: %s", "Impossible de lire les signalements de : %s", "Не удалось прочитать жалобы из: %s"},

	// Extension actions: one dialog per action.
	"ext.until":        {"Until (optional)", "截止(可选)", "Bis (optional)", "Sampai (opsional)", "期限(任意)", "Até (opcional)", "Hasta (opcional)", "Jusqu'au (facultatif)", "До (необязательно)"},
	"ext.name":         {"Name", "名称", "Name", "Nama", "名前", "Nome", "Nombre", "Nom", "Имя"},
	"ext.need":         {"Fill in: %s", "请填写:%s", "Bitte ausfüllen: %s", "Isi dulu: %s", "入力してください: %s", "Preencha: %s", "Rellena: %s", "Remplissez : %s", "Заполните: %s"},
	"ext.done.ban":     {"%s blocked.", "%s 已封禁。", "%s gesperrt.", "%s diblokir.", "%s をブロックしました。", "%s bloqueado.", "%s bloqueada.", "%s bloquée.", "%s заблокирован."},
	"ext.done.unban":   {"%s unblocked.", "%s 已解除封禁。", "%s entsperrt.", "Blokir %s dibuka.", "%s のブロックを解除しました。", "%s desbloqueado.", "%s desbloqueada.", "%s débloquée.", "%s разблокирован."},
	"ext.done.unwatch": {"%s is no longer watched.", "已停止关注 %s。", "%s wird nicht mehr beobachtet.", "%s tidak dipantau lagi.", "%s の監視をやめました。", "%s não é mais vigiado.", "%s ya no se vigila.", "%s n'est plus surveillée.", "За %s больше не следим."},
	"ext.done.add":     {"%s added.", "已添加 %s。", "%s hinzugefügt.", "%s ditambahkan.", "%s を追加しました。", "%s adicionado.", "%s añadido.", "%s ajouté.", "%s добавлен."},
	"ext.done.remove":  {"%s removed.", "已移除 %s。", "%s entfernt.", "%s dihapus.", "%s を削除しました。", "%s removido.", "%s quitado.", "%s retiré.", "%s удалён."},
	"ext.done.release": {"%s released.", "已释放 %s。", "%s freigegeben.", "%s dilepaskan.", "%s を解放しました。", "%s liberado.", "%s liberado.", "%s libéré.", "%s освобождён."},

	// Settings.
	"settings.readonly":    {"Set on the server", "在服务器上设置", "Auf dem Server festgelegt", "Diatur di server", "サーバーで設定", "Definido no servidor", "Definido en el servidor", "Défini sur le serveur", "Задано на сервере"},
	"settings.restart":     {"Takes effect after the app restarts", "应用重启后生效", "Gilt nach dem nächsten Neustart der App", "Berlaku setelah aplikasi dimulai ulang", "アプリの再起動後に反映されます", "Vale depois que o app reiniciar", "Se aplica cuando la app se reinicie", "Prend effet au redémarrage de l'app", "Вступит в силу после перезапуска приложения"},
	"settings.unsaved":     {"You have unsaved changes.", "有未保存的更改。", "Es gibt ungespeicherte Änderungen.", "Ada perubahan yang belum disimpan.", "保存していない変更があります。", "Há alterações não salvas.", "Hay cambios sin guardar.", "Des modifications ne sont pas enregistrées.", "Есть несохранённые изменения."},
	"settings.group_other": {"Other", "其他", "Sonstiges", "Lainnya", "その他", "Outros", "Otros", "Autres", "Прочее"},
	"settings.on":          {"On", "开", "An", "Aktif", "オン", "Ligado", "Activado", "Activé", "Вкл."},
	"settings.off":         {"Off", "关", "Aus", "Nonaktif", "オフ", "Desligado", "Desactivado", "Désactivé", "Выкл."},

	"dash.title":          {"Dashboard", "仪表板", "Dashboard", "Ringkasan", "ダッシュボード", "Painel", "Panel", "Tableau de bord", "Панель управления"},
	"lbl.last_attempt_at": {"Last attempt", "最近一次尝试", "Letzter Versuch", "Percobaan terakhir", "最後の試行", "Última tentativa", "Último intento", "Dernière tentative", "Последняя попытка"},
	"lbl.expires_at":      {"Expires", "到期", "Läuft ab", "Kedaluwarsa", "期限", "Expira", "Caduca", "Expire", "Истекает"},

	// Search results.
	"grp.link":     {"Links", "链接", "Links", "Tautan", "リンク", "Links", "Enlaces", "Liens", "Ссылки"},
	"grp.image":    {"Images", "图片", "Bilder", "Gambar", "画像", "Imagens", "Imágenes", "Images", "Изображения"},
	"grp.note":     {"Notes", "笔记", "Notizen", "Catatan", "ノート", "Notas", "Notas", "Notes", "Заметки"},
	"grp.album":    {"Albums", "相册", "Alben", "Album", "アルバム", "Álbuns", "Álbumes", "Albums", "Альбомы"},
	"grp.bio":      {"Bio pages", "Bio 页面", "Bio-Seiten", "Halaman bio", "Bio ページ", "Páginas bio", "Páginas bio", "Pages bio", "Bio-страницы"},
	"grp.bio_page": {"Bio pages", "Bio 页面", "Bio-Seiten", "Halaman bio", "Bio ページ", "Páginas bio", "Páginas bio", "Pages bio", "Bio-страницы"},
}

// familyActions rename protocol actions where the old word said nothing about what happens to the content.
var familyActions = map[string][9]string{
	"dismiss":       {"Keep it (close report)", "保留(关闭举报)", "Behalten (Meldung schließen)", "Biarkan (tutup laporan)", "そのままにする(報告を閉じる)", "Manter (fechar denúncia)", "Mantener (cerrar denuncia)", "Garder (clore le signalement)", "Оставить (закрыть жалобу)"},
	"close":         {"Keep it (close report)", "保留(关闭举报)", "Behalten (Meldung schließen)", "Biarkan (tutup laporan)", "そのままにする(報告を閉じる)", "Manter (fechar denúncia)", "Mantener (cerrar denuncia)", "Garder (clore le signalement)", "Оставить (закрыть жалобу)"},
	"resolve":       {"Mark as handled", "标记为已处理", "Als erledigt markieren", "Tandai sudah ditangani", "対応済みにする", "Marcar como resolvido", "Marcar como resuelto", "Marquer comme traité", "Отметить как решённое"},
	"confirm":       {"Keep blocked", "保持封禁", "Gesperrt lassen", "Tetap blokir", "ブロックしたままにする", "Manter bloqueado", "Mantener bloqueado", "Laisser bloqué", "Оставить заблокированным"},
	"investigate":   {"Look into it", "调查一下", "Prüfen", "Periksa", "調べる", "Analisar", "Revisar", "Examiner", "Проверить"},
	"revoke_tokens": {"Disconnect apps and scripts", "断开应用和脚本", "Apps und Skripte trennen", "Putuskan aplikasi & skrip", "アプリとスクリプトの接続を解除", "Desconectar apps e scripts", "Desconectar apps y scripts", "Déconnecter apps et scripts", "Отключить приложения и скрипты"},
	"ban":           {"Block an address", "封禁地址", "Adresse sperren", "Blokir alamat", "アドレスをブロック", "Bloquear endereço", "Bloquear dirección", "Bloquer une adresse", "Заблокировать адрес"},
	"unban":         {"Unblock an address", "解除封禁地址", "Adresse entsperren", "Buka blokir alamat", "アドレスのブロックを解除", "Desbloquear endereço", "Desbloquear dirección", "Débloquer une adresse", "Разблокировать адрес"},
	"unwatch":       {"Stop watching an address", "停止关注地址", "Adresse nicht mehr beobachten", "Berhenti memantau alamat", "アドレスの監視をやめる", "Parar de vigiar endereço", "Dejar de vigilar dirección", "Ne plus surveiller une adresse", "Перестать следить за адресом"},
	"add":           {"Add a domain", "添加域名", "Domain hinzufügen", "Tambah domain", "ドメインを追加", "Adicionar domínio", "Añadir dominio", "Ajouter un domaine", "Добавить домен"},
	"remove":        {"Remove a domain", "移除域名", "Domain entfernen", "Hapus domain", "ドメインを削除", "Remover domínio", "Quitar dominio", "Retirer un domaine", "Удалить домен"},
	"release":       {"Release a reserved name", "释放保留名称", "Reservierten Namen freigeben", "Lepaskan nama yang dicadangkan", "予約名を解放", "Liberar nome reservado", "Liberar nombre reservado", "Libérer un nom réservé", "Освободить зарезервированное имя"},
}

func init() {
	addText(familyText)
	for k, v := range familyActions {
		actionLabels[k] = v
	}
}
