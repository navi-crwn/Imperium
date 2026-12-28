# Imperium

[English](README.md) · [简体中文](README.zh-CN.md) · [Deutsch](README.de.md) · [Bahasa Indonesia](README.id.md) · [日本語](README.ja.md) · **Português (Brasil)** · [Español](README.es.md) · [Français](README.fr.md) · [Русский](README.ru.md)

O painel de administração e console de operações da família de apps HOP (LinkHop, BioHop, PixelHop, NoteHop, FileHop, PayHop). Ele é open source como o resto da família, e **opcional**: todo app funciona sem ele. Você só precisa dele se quiser um único lugar para gerenciar os usuários, o conteúdo, as denúncias de abuso, as configurações e a saúde de todos os seus apps.

O que ele faz:

- Faz o login dos admins pelo HOP ID (o hub, [HEL.ink](https://github.com/navi-crwn/HEL.ink)); só entram contas com papel de admin, com login em dois fatores por padrão.
- Lê a lista de apps do hub e conversa com cada um pela API de administração assinada dele (o HOP App Protocol em `protocol/`).
- Mostra saúde, números, usuários, conteúdo, denúncias de abuso e configurações por app, e agrupa os erros HTTP 500 que os apps reportam.
- Busca pessoas e conteúdo em todos os apps, com todo o conteúdo em uma lista e todas as denúncias em uma fila. Ações sobre pessoas, conteúdo e denúncias pedem um motivo e ficam no registro de atividade. Depois de ocultar ou desativar algo, ou de suspender alguém, você pode desfazer durante dez segundos.
- Age sobre pessoas e conteúdo dentro de cada app, até onde o app permite: contas do PixelHop (aviso, limite de armazenamento, bloqueio, suspensão, chaves de API, exclusão), contas do NoteHop (excluir notas, redefinir o cofre, exclusão), também as do NoteHop sem HOP ID, e avisos de conteúdo.
- Publica avisos, mostra o feedback que as pessoas enviam pelos apps e gerencia os endereços IP bloqueados (LinkHop, PixelHop), os domínios bloqueados (LinkHop) e os nomes retidos (NoteHop).
- Envia alertas pelo Telegram se você configurar um bot: um app cai ou volta, as tarefas em segundo plano dele param, alguém entra ou é recusado, ou aparece um erro novo.

O que há neste repositório:

- `cmd/imperium/`: o binário único do servidor Go (interface web, cliente servidor-a-servidor assinado)
- `internal/`: o código da aplicação
- `protocol/`: o HOP App Protocol, o contrato da API de administração e dos webhooks que todo app implementa
- `docs/`: notas de arquitetura, ideias de recursos da fase de planejamento e inventários de administração por app (escritos em indonésio)
- `deploy/`: uma unidade systemd reforçada, um exemplo de ambiente e os arquivos de nginx e de túnel Cloudflare da instalação de produção do hel.ink
- `scripts/`: backup e restauração de toda a família (`hop-backup.sh`, `hop-restore.sh`, veja [Backup](#backup)) e os scripts de configuração da produção do hel.ink (`tahap*.sh`, `deploy-*.sh`)
- `install.sh`, `update.sh`, `uninstall.sh`: instalam o Imperium ao lado do seu hub, atualizam e removem

## Como executar

O instalador faz algumas perguntas, compila o Imperium, registra-o no seu hub (ou instala um hub novo junto) e testa o resultado. Ele precisa do Go 1.27 ou mais recente.

```bash
curl -fsSL https://raw.githubusercontent.com/navi-crwn/Imperium/main/install.sh | bash
```

`./update.sh` copia primeiro o banco de dados e depois atualiza. `./uninstall.sh` remove o programa e mantém suas configurações e seus dados; com `--purge`, apaga isso também. `--help` mostra as opções de cada script.

Para compilar à mão, você precisa do Go 1.27 ou mais recente e de um hub em execução com pelo menos um app.

```bash
git clone https://github.com/navi-crwn/Imperium.git && cd Imperium
make build                       # writes bin/imperium
IMPERIUM_ADDR=127.0.0.1:8100 IMPERIUM_DB=imperium.db \
IMPERIUM_BASE_URL=http://127.0.0.1:8100 HOP_URL=http://localhost:8000 \
HOP_SSO_CLIENT=imperium HOP_SSO_SECRET=<32+ caracteres> ./bin/imperium
```

No hub, defina `HOP_CONTROL_URL` com o endereço do Imperium e `HOP_SSO_SECRET_IMPERIUM` com o mesmo segredo. Depois rode `php artisan db:seed --class='Database\Seeders\HopAppsSeeder' --force` lá: isso registra o Imperium como um app oculto que pode chamar a API de administração. `make test` roda os testes.

Em um servidor, use `deploy/imperium.service` (systemd, com usuário próprio e sistema somente leitura) e um arquivo de ambiente como `deploy/imperium.env.example`. Esse exemplo traz os valores de produção do hel.ink; troque os endereços pelos seus. Mantenha o Imperium fora da internet aberta: coloque-o atrás de uma VPN (Tailscale, WireGuard) ou de um proxy de acesso, e sirva-o por HTTPS. Os scripts `tahap*.sh` e `deploy-*.sh` configuram o servidor de produção do hel.ink. Eles são só exemplos; no seu próprio servidor, use `install.sh`.

## Hospedagem própria

<!-- self-hosting:start -->
Tudo o que o Imperium precisa está em repositórios públicos: nenhum repositório privado, nenhum token e nenhuma conta no hel.ink. Os detalhes estão no guia da família: [docs/self-hosting.md](https://github.com/navi-crwn/HEL.ink/blob/main/docs/self-hosting.md) (em inglês).

| Peça | Para o Imperium | O que faz |
| --- | --- | --- |
| [HEL.ink](https://github.com/navi-crwn/HEL.ink) (hub, HOP ID) | **Obrigatório**: login e lista de apps | Contas e login para todos os apps |
| [Imperium](https://github.com/navi-crwn/Imperium) | Este repositório | Painel de administração de toda a família; precisa do hub |
| Fontes e blocos da família | Nada a instalar: fazem parte do Imperium | A aparência da família; nada é carregado do hel.ink |

- **Ordem de instalação**: o [hub](https://github.com/navi-crwn/HEL.ink), depois os apps, depois o Imperium.
- **Configuração mínima**: `IMPERIUM_BASE_URL`, `IMPERIUM_DB`, `HOP_URL`, `HOP_SSO_CLIENT=imperium`, `HOP_SSO_SECRET`; no hub: `HOP_CONTROL_URL`, `HOP_SSO_SECRET_IMPERIUM`.
- **Sozinho ou na família**: o Imperium sozinho não faz nada: ele gerencia um hub e os apps registrados nele. Mantenha-o fora da internet aberta (VPN ou proxy de acesso).
<!-- self-hosting:end -->

## Backup

`scripts/hop-backup.sh` coloca a família inteira em um arquivo. No hel.ink, ele roda toda noite. O arquivo contém:

- os bancos de dados de todos os apps: o que o hub, o LinkHop e o BioHop compartilham, e os do PixelHop, NoteHop, FileHop, PayHop e do próprio Imperium
- os arquivos enviados do hub (fotos de perfil, imagens de feedback), do LinkHop e do BioHop, e as imagens do PixelHop
- o arquivo `.env` de cada app, criptografado com GnuPG, e as configurações de nginx, systemd e cron do servidor

Os arquivos ficam 14 dias no servidor. Se você configurar um repositório do [restic](https://restic.net), cada um também vai para fora do servidor, onde ficam 14 cópias diárias, 8 semanais e 12 mensais. Quando um backup para, não pode começar porque o anterior ainda está rodando, ou falta algo nele, chega uma mensagem no chat do Telegram do Imperium. O envio tem um limite de 4 horas, então um armazenamento que não responde não segura o próximo backup. `hop-restore.sh verify <pasta>` confere um arquivo sem mudar nada, e `hop-restore.sh apply <pasta>` o restaura. O código e os programas dos aplicativos precisam estar antes no servidor novo; o `apply` confere isso antes de parar qualquer coisa. Se uma parte falha, as outras continuam. No fim você lê o que voltou, o que não voltou, quais serviços estão parados e o que digitar em seguida. O código de saída só é 0 quando tudo voltou.

Os scripts usam as pastas do servidor do hel.ink, então troque os caminhos pelos seus. Os arquivos `.env` só são criptografados quando `~/.config/hop/backup-passphrase` existe; sem ele, o script avisa. As cópias dos bancos de dados não são criptografadas no servidor, então mantenha a pasta de backup privada.

## Idiomas

Todas as páginas estão nos nove idiomas da família HOP (`en`, `zh-CN`, `de`, `id`, `ja`, `pt-BR`, `es`, `fr`, `ru`). Cada pessoa escolhe o seu no menu de idiomas da barra superior, e o navegador guarda a escolha. `IMPERIUM_LANG` (veja `deploy/imperium.env.example`) define o idioma para quem ainda não escolheu e para as mensagens do Telegram; o padrão é `en`. Valores desconhecidos voltam para o inglês, e o `<html lang>` da página sempre corresponde ao idioma em uso.

Um teste confere se cada idioma tem todos os textos. Nomes de produtos, HOP ID, 2FA, IP, JSON, slug e ISO não são traduzidos.

## Problemas (relatórios de HTTP 500)

Os apps HOP reportam cada HTTP 500 que servem para `POST /hop/notify` no listener de loopback do Imperium, assinado com o segredo de registro do próprio app (detalhes, payload e limites: `protocol/PROTOCOL.md` seção 10). Erros idênticos são agrupados e mostrados na página **Problemas** (o selo conta os grupos que ainda são novos); um admin pode reconhecer, resolver, silenciar (com um motivo) ou reabrir um grupo, e toda ação fica no registro de atividade. As ocorrências são mantidas por 30 dias, os grupos por 90 dias e os grupos resolvidos por 30 dias. O Telegram recebe no máximo uma mensagem por grupo a cada `IMPERIUM_NOTIFY_COOLDOWN_MINUTES` (padrão 60), com o app, o erro e a rota, mas sem dados de usuários. O banco de dados se migra sozinho ao iniciar (`schema_version`). Para testar localmente: `scripts/fakehop` mais `NOTIFY_SECRET=... go run ./scripts/notifysend`.

## Família HOP

<!-- hop-family:start -->
<!-- Generated from HEL.ink resources/hop-assets/apps.source.json; edit there, then run scripts/hop_assets.py build. -->
| App | Address | Repository | What it does |
| --- | --- | --- | --- |
| **HOP ID** | [hel.ink](https://hel.ink) · accounts at `hub.hel.ink` | [navi-crwn/HEL.ink](https://github.com/navi-crwn/HEL.ink) | One account for every HOP app. |
| **LinkHop** | [link.hel.ink](https://link.hel.ink) · `hel.ink/l/…` | [navi-crwn/LinkHop](https://github.com/navi-crwn/LinkHop) | Short links, QR codes and click analytics. |
| **BioHop** | [bio.hel.ink](https://bio.hel.ink) · `hel.ink/b/…` | [navi-crwn/BioHop](https://github.com/navi-crwn/BioHop) | One link-in-bio page for everything you do. |
| **PixelHop** | [pixel.hel.ink](https://pixel.hel.ink) · `p.hel.ink/…` | [navi-crwn/PixelHop](https://github.com/navi-crwn/PixelHop) | Image hosting with albums and direct links. |
| **NoteHop** | [note.hel.ink](https://note.hel.ink) · `n.hel.ink/…` | [navi-crwn/NoteHop](https://github.com/navi-crwn/NoteHop) | Encrypted notes you share with a link. |
| **FileHop** | [file.hel.ink](https://file.hel.ink) | [navi-crwn/FileHop](https://github.com/navi-crwn/FileHop) | Convert files in your browser; nothing is uploaded. |
| **PayHop** | [pay.hel.ink](https://pay.hel.ink) | [navi-crwn/PayHop](https://github.com/navi-crwn/PayHop) | Make a payment QR and split a bill; nothing leaves your browser. |
| **Imperium** | not public-facing: optional, for admins | [navi-crwn/Imperium](https://github.com/navi-crwn/Imperium) | The HOP control panel. |
<!-- hop-family:end -->

## Segurança e licença

Encontrou uma vulnerabilidade? Reporte-a de forma privada pelos alertas de segurança (security advisories) do GitHub deste repositório: [github.com/navi-crwn/Imperium/security/advisories](https://github.com/navi-crwn/Imperium/security/advisories). O Imperium é distribuído sob a [licença MIT](LICENSE).
