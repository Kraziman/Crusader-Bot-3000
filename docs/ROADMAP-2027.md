# Crusader Bot 3000 — Roadmap 2027, ревизия 3

**Статус:** продуктовата концепция е приета по принцип от собственика; предстои уточняване и имплементация. Не представлява вече разработени функции.  
**Обхват:** един лек Discord бот за Underworld Crusaders. Само това хранилище се редактира.

## 1. Какъв бот правим?

**Community operating system за Underworld Crusaders** — не поредния generic бот с 200 команди. Модерен, но с възможно най-малко компоненти за поддръжка, бързи действия и минимално натоварване. Използва интерфейса на Discord вместо да кара всеки потребител да учи команди.

- Постоянни интерактивни панели, контекстни менюта, бутони, dropdown-и и форми. Интерфейсите остават работещи след рестарт.
- Стегнат графитно-виолетов дизайн, съобразен с визуалната идентичност на общността. Български и английски; кратки, групирани английски команди.
- Един bot process, локална база, само активирани модули. Няма задължителни cloud услуги, AI API или отделен уеб сървър.
- Без нежелани известия, постоянни публични отговори, награди за spam или дублирани Discord механики.

## 2. Какво запазваме, заменяме или премахваме

Изходен код на main при commit `67208b3135681942a60e63c39a6a9c27c40ef9a3` (4 юли 2025): три Java класа, JDA 5 beta, пет slash команди, периодична статистика по канали; няма база и реални тестове. Предишните разговори за XP, SQLite, дуели и анкети не са качен код.

| Стара идея | Решение за новия план |
|---|---|
| `!help`, prefix команди, огромни command lists | Не използваме prefix команди. `/hub` като навигация, `/setup` за админи и малък брой slash команди за бързи действия. |
| `/ping`, `/uptime` | Част от частен `/admin status`, а не основни членски команди. |
| `/members`, `/serverinfo`, `/userinfo` | Обединени в модерен server/member overview. Не дублираме всяко поле от Discord профила. |
| Три locked voice counters на всеки 5 секунди | Заменяме по подразбиране със status/analytics панел, обновяван ограничено; до един опционален брояч при желание. Без постоянни заявки и дублирани канали. |
| `/poll` само за модератори | Native Discord polls + permissions. Ботът не създава отделна voting система; добавяме специфични решения за предложения и събития само при нужда. |
| Reaction roles, welcome captcha, rules бот | Native Onboarding, Rules Screening и Channels & Roles при поддържан сървър. Custom panel само за специфични notification/game preferences или fallback. |
| Общ anti-spam | Native AutoMod като основа; ботът добавя контекст, staff actions, отчети и защита от специфични злоупотреби без два конфликтни филтъра. |
| Custom календар | Discord Scheduled Events като централен календар; ботът добавя групови слотове, повторяемост и напомняния, не създава втори календар. |
| XP, нива, leaderboard | Опционален модул след стабилно core. Първо реални activity данни, после XP само ако собственика го иска. Без level roles и задължителни quests. |
| `/duel`, RNG и vanity fun | Не са основен модул. Остават в backlog при доказан интерес. |
| Bot-wide икономика, магазини, лотарии, RPG chores | Извън обхвата. |
| Music bot, recorder, AI във всеки канал | Не в базовата версия. Тежки, външни или чувствителни интеграции се разглеждат отделно. |

### Съществуващи външни ботове

| Бот в Underworld Crusaders | Решение |
|---|---|
| Free Stuff | **Остава.** Продължава да отговаря за известията за безплатни игри. Не разработваме дублаж на тази функционалност, не променяме настройките му. |
| Ticket Bot | **Планирана замяна** с Crusader Bot 3000 Ticket System. Текущият бот остава до успешно тестване и одобрено прехвърляне. |

Целта не е непременно да остане само един бот, а всяка система да има ясно предназначение и да не се дублира.

Старият bot код остава непокътнат до готова и проверена замяна. Не променяме production токена, приложението или сървъра по време на планиране.

## 3. Системи, които си заслужава да изградим

### P0 — Discord-native control center

`/setup`: администраторски wizard за избор на канали, роли, език, enabled modules и проверка на нужните права. Предварителен преглед на създаваните ресурси и потвърждение; идемпотентност при повторно стартиране. Ботът никога не изтрива канали, които не е създал или изрично управлява.

`/hub`: персонален private (ephemeral) панел. Достъп до търсене на група, стаи, събития, профил, известия, полезни линкове и support. Само активни системи и достъпни действия.

`/admin`: настройки, модерация, модулен health check, диагностична информация, export на настройки и повторно публикуване на изгубени панели. Не изискваме отделен web dashboard за първите версии.

### P1 — Voice Hub (най-висок потребителски приоритет)

Влизаш в един join-to-create канал и получаваш временна стая; ботът премества потребителя след създаване. Собственикът управлява стаята чрез панел в text chat на voice канала, или личен панел:

- име, лимит, public/private/hidden режим и позволени/блокирани участници;
- покани, прехвърляне на собственост, claim ако собственикът напусне;
- избираеми room presets: Casual, Gaming, Private, AFK не като нова стая, Stream — само при избрана конфигурация;
- автоматично премахване, когато няма хора след кратък grace period; възстановяване на state след restart;
- един потребител може да създаде ограничен брой стаи; модераторите запазват достъпа си; защитени постоянни канали никога не се изтриват.

Това управлява Discord voice state и канали, без ботът да се присъединява в разговор или да записва/обработва звук.

### P1 — Party Finder (LFG)

Не е просто slash команда за публикуване на текст. Един постоянен панел „Създай група“ отваря форма за игра, режим/активност, роля в групата, брой хора, час (с Discord timestamp).

- Интерактивна карта с актуални свободни места; присъединяване, напускане, листа на чакащите; host може да затвори/прехвърли групата.
- Създаване на опционална временна voice стая директно от картата.
- Групи с роли Tank/Healer/DPS или свободни слотове; конфигурируемо според играта.
- Автоматично затваряне на приключили обяви, без спам при всяка промяна.
- Доброволни известия по игра/режим, без автоматични mass mentions.
- Каталог за Minecraft/Hypixel SkyBlock, WoW, Warframe, Path of Exile и произволни допълнителни игри. Не зависим от игрови API за базовия LFG.
- Може да бъде свързано с Discord Scheduled Event, но не е задължително.

**Пример:** WoW dungeon, 1 tank, 1 healer, 3 DPS. След заети слотове бутонът за нови участници става waitlist; host може да отвори voice room. След приключване стаята и обявата се почистват.

### P1 — Notification Center & Creator Hub

Потребителят избира какво иска да получава: Twitch, събития, LFG по игра, project releases, анонси; може да избере тих режим/часове или digest. По подразбиране няма масови пингове. За известия, базирани на Discord роли, ясно обясняваме, че локалните quiet hours не спират глобалните role pings; използваме индивидуални известия само с изричен opt-in, когато е възможно.

- Twitch NotKraziman: уведомление при начало, игра и заглавие, линк, обновяване на съществуващата карта при приключване; един пост на broadcast.
- Twitch EventSub през WebSocket при локален хост и необходимата авторизация, или webhook ако наличната инфраструктура го позволява; ограничена проверка за възстановяване след прекъсване.
- `/stream` дава актуален статус и линк; няма изискване за OBS или StreamElements промяна.
- Stream room preset с правила и предупреждение на участниците. Не обещава аудио цензура или гаранция срещу санкции.
- `/links` и project updates от избрани публични GitHub releases, changelog и новини. Никакъв автоматичен достъп или публикация на private repo данни.

### P1 — Staff Desk

- Message/user context menu „Докладвай“ с форма за причина и видим staff-only incident inbox.
- Стандартизирани moderation cases с ID, причина, отговорен модератор, срок и действие; история с ограничен срок за съхранение.
- Контролирани timeout, warn, ban/unban, purge (ако е нужно) с проверка на roles/hierarchy и потвърждение при рисковани операции.
- Сигнали за подозрителна поредица от joins; заключване на избран канал само чрез изрично staff действие или потвърден, ограничен anti-raid режим; no auto mass bans.
- Native AutoMod alerts, без запис на всяко изтрито/редактирано съобщение по подразбиране.
- Одит за настройките на бота и повторно извършените действия; без пълен архив на разговорите.
- Контроли за данни и изтриване на aggregate/member data в рамките на приложимите задължения.

### P1 — Ticket System (замества Ticket Bot)

- Един постоянен Support панел с конфигурируеми категории: помощ, проблем, сигнал, bug report или заявка към проект; администраторът избира кои категории, роли и канали използва.
- Modal с кратка причина и подробности, уникално case ID и частен ticket канал/нишка с проверени permissions. Заявителят и упълномощеният staff имат достъп; останалите членове нямат.
- Контролен панел: Claim, Add/Remove participant, Close/Resolve, Reopen, статус и причина за приключване. Проверка на правата за всяко действие; защита от дублирани tickets и spam.
- Staff inbox с отворени заявки, отговорник и статус; опционални известия при нови tickets, без нежелани пингове.
- История само при необходимо и разрешено архивиране. Избираем retention, staff-only transcripts, без публично качване. Никакво автоматично копиране на стари разговори от Ticket Bot.
- Устойчиви бутони и състояние след рестарт; обработка на липсващи канали, роли и permissions. Тестове за isolation на private tickets и конкурентно натискане на бутони.

**Преминаване:** разработваме и тестваме новия модул в тестов сървър, конфигурираме производствения панел след одобрение и проверяваме реален ticket lifecycle. Старите отворени tickets се приключват или прехвърлят по договорен план; не изтриваме канали или история, които другият бот е създал. Едва след потвърждение от собственика Ticket Bot се премахва. Free Stuff остава активен.

### P2 — Suggestions & Ideas

- Suggestions: предложение в подходящ Forum/канал с гласуване чрез Discord или реакция, staff статус (Reviewing, Planned, Done, Declined) и отговор. Не повтаря native poll за общо гласуване.

### P2 — Events

- Създаване на Discord Scheduled Events, recurring templates, Discord timestamps, RSVP слотове ако native interested status не е достатъчен (напр. WoW raid).
- Напомняния за заинтересованите участници при opt-in, waitlist, автоматично затваряне на регистрация.
- Събитията и напомнянията се пазят при рестарт; запис на delivery IDs предпазва от дублиране.
- Не изграждаме отделен календар за същите събития.

### P2 — Community Insights

- Server overview: общо членове, активни членове за 7/30 дни, voice време, message counts, най-използвани канали и натоварване по дни.
- Личен private профил: собствени агрегати и игрови предпочитания; публично споделян профил само по избор.
- По подразбиране статистиката не пази текст, voice audio или подробен дневник на всеки статус. Няма backfill с измислени данни; offline периоди се показват като липсващи.
- Времеви класации/XP — опционални. При XP: ограничен cooldown, без bot/AFK/сам в voice и неподходящи канали; без level roles, без награди за spam.
- Един status panel с ограничено обновяване, един опционален voice counter за тези, които го харесват. Не обновяваме статична информация през 5 секунди.

### P3 — Полезни малки инструменти (избор след пилот)

- Rich announcements: preview + publish, шаблони, планиране и редакция на публикации.
- Starboard/Highlights: избрани интересни моменти от публични канали, без private/sensitive канали, авторът може да поиска премахване.
- FAQ snippets / custom tags: бързи отговори за често задавани въпроси, без произволен код; ограничение на mentions.
- Personal reminders: лични напомняния; opt-in и контрол на доставката.
- Sticky information само при нужда, с throttling — предпочитаме pinned panel и Discord ресурси.
- Role menu само за специфични случаи, които native onboarding не покрива.

### P4 — Само при доказана нужда

Лек уеб dashboard (само ако Discord интерфейсът не е достатъчен), повече game integrations, Crusader AI за одобрена публична документация/FAQ, music/audio отделно. Всеки експеримент е изключен по подразбиране, с измерване на ресурсите и ясна политика за данни. Няма персонални или непублични източници без изрично разрешение.

## 4. UX карта

| Повърхност | Кой я използва | Основни действия |
|---|---|---|
| #hub (или /hub) | Членове | Party, Voice, Events, Notifications, Support, Profile |
| #looking-for-group | Членове | Create, Join, Leave, Waitlist, Open voice |
| Join to Create (voice) | Членове | Влез, създай стая и управлявай |
| #announcements / #live | Членове | Преглед на съобщения и stream карти |
| Support панел | Членове | Open ticket, Suggest, Report |
| Staff inbox | Модератори | Claim, Review, Resolve |
| /setup и /admin | Администратори | Config, Permissions, Modules, Status |

Това са примерни повърхности; на съществуващия сървър ги свързваме към налични канали вместо автоматично да създаваме всички. Използваме Discord Components V2, native embeds за подходящи случаи, modals, context menus и ephemeral responses. Няма копие на интерфейса на друг бот; собствена последователна визуална идентичност.

## 5. Какво ще използваме (избрано за ниско натоварване)

| Компонент | Избор |
|---|---|
| Runtime | Go, стабилен поддържан toolchain |
| Discord library | Disgo (проверена стабилна версия с необходимите Components V2, gateway, REST функции; pin в go.mod) |
| DB | SQLite през database/sql и modernc.org/sqlite (без CGO), WAL, versioned migrations, ограничен брой connections |
| Deployment | Един executable за Windows/Linux; systemd или Docker по желание, постоянен data directory |
| Config | Environment secrets + DB guild config; никави реални токени в GitHub |
| Logs/Tests | Вграден slog, Go testing, benchmarks, go vet, race tests, GitHub Actions |
| Integrations | Discord Gateway/REST, Twitch EventSub и официални разрешени API; без агресивно polling |

Go е практичен компромис между малък ресурсен отпечатък, портируемост, concurrency и поддръжка. Не е избран заради мода или обещание за теоретично най-бърз език. Няма нужда от JVM, Node frontend, Redis, PostgreSQL, Kubernetes или постоянно работещ отделен backend в базовия вариант. Ако техническият spike покаже проблем с библиотеката, променяме зависимостта, а не продуктовата цел.

Вътрешно: модулен монолит, леки in-memory кешове само при нужда, един устойчив scheduler за deadlines, bounded work queues, DB транзакции за конкурентни действия, idempotency, rate-limit aware REST. Discord voice room управление не е audio connection. Няма privileged presence intent по подразбиране. Message Content и Members intents се включват само ако включен модул има доказана нужда и достъп.

## 6. Измерими цели, не обещания

Преди release ще измерим върху описан референтен Linux x86-64 хост, 1 vCPU, с тестова конфигурация за една активна guild и симулирани burst събития.

| Показател | Цел за initial core |
|---|---|
| Idle RAM (RSS след warm-up) | ≤ 64 MiB |
| Работна RAM при тестов товар | ≤ 128 MiB |
| Idle CPU | средно < 1% от едно ядро за 10 минути извън startup/backup |
| Локално обработване на стандартно interaction | p95 ≤ 250 ms, без външна network latency |
| Външни операции | бърз acknowledgement/defer; потребителят вижда статус, не timeout |
| Persistence | рестарт не дублира канали, заявки, групи, tickets или известия |
| Traffic | няма периодични преименувания на непроменени канали, липсват tight polling loops |
| Resilience | недостъпен Twitch/API не спира Discord core |

Тези числа са инженерни цели, не текущи измервания или гарантирани резултати за всеки сървър. Тества се с изрично описани guild size, активирани модули и натоварване; докладваме реалните измервания. Offline време не се брои за активност. 24/7 работа изисква постоянен хост.

## 7. Последователност на разработка

| Етап | Deliverable | Критерий за приемане |
|---|---|---|
| 0 — Technical spike | Go/Disgo + SQLite, bot login, native interaction, тестов build/benchmark, CI | Чист build, отделен test token, измерени CPU/RAM, безопасни permissions |
| 1 — Core | /setup, /hub, /admin, persistent config, BG/EN, Components V2 | Рестарт без загуба на контролите, setup без дубликати, permission checks |
| 2 — Ticket System | Support панел, категории, private tickets, staff workflow | Permissions isolation, restart, duplicate protection; замяна на Ticket Bot само след одобрено преминаване |
| 3 — Voice & Parties | Join-to-create, room ownership, LFG, waitlist, voice linkage | Race tests за слотове и claim; ботът не изтрива чужди канали; cleanup и restart reconciliation |
| 4 — Notifications & Staff | Twitch, preferences, staff inbox, moderation cases | Без повторни broadcast постове, opt-in, надеждни контроли и ограничен достъп |
| 5 — Suggestions & Events | Събития, suggestions, recurring reminders | Persistent interactions, isolation на частни данни, без duplicate deliveries |
| 6 — Insights & extras | Activity aggregates, доброволни XP/leaderboard, announcements и starboard според нуждата | Измерена полза и ресурсен бюджет, retention, no level roles |
| 7 — Optional | Dashboard/Crusader AI/game adapters | Само при потвърдена нужда и отделен бюджет/граници |

Миграция: запазваме историческия Java проект и commit history; новият Go бот се разработва на отделен branch, тества се със самостоятелно Discord приложение/сървър и минава cutover само след одобрение. Не стартираме два production процеса с едни и същи отговорности. Планът е в draft PR, main остава непокътнат.

## 8. Източници и вдъхновение

Взимаме полезни концепции, не копираме код, branding или конкретни интерфейси:
- [Discord server setup](https://support.discord.com/hc/en-us/articles/33023827550359-Discord-Server-Setup-Guide), [Onboarding](https://discord.com/blog/community-onboarding-welcome-your-new-members), [Polls](https://support.discord.com/hc/en-us/articles/22163184112407-Polls-FAQ), [Scheduled Events](https://support.discord.com/hc/en-us/articles/4409494125719-Scheduled-Events), [AutoMod](https://support.discord.com/hc/en-us/articles/4421269296535-AutoMod-FAQ)
- [Discord components and modals](https://github.com/discord/discord-api-docs/blob/main/developers/platform/components.mdx), [Components V2](https://github.com/discord/discord-api-docs/blob/main/developers/components/overview.mdx)
- [TempVoice](https://tempvoice.xyz/) — динамични voice rooms
- [Ori LFG](https://oribot.org/features/looking-for-group) — групи с интерактивни действия и voice rooms
- [Carl-bot](https://carl.gg/) и [Dyno](https://docs.dyno.gg/) — модулност, staff utilities, предложения
- [Statbot](https://docs.statbot.net/docs/faq/general/what-is-statbot/) — activity analytics
- [Sesh](https://sesh.fyi/manual/) — събития и RSVP
- [Ticket Tool](https://ticket-tool.app/docs/guides/discord-ticket-transcripts) — support workflow; transcript policy тук е наш избор
- [Twitch EventSub](https://dev.twitch.tv/docs/eventsub/)
- [Disgo releases](https://github.com/disgoorg/disgo/releases), [Go build](https://go.dev/doc/tutorial/compile-install), [SQLite driver](https://pkg.go.dev/modernc.org/sqlite)

## 9. Дискусионни въпроси

- Free Stuff остава, Ticket Bot се заменя. Преди разработката на ticket модула уточняваме съществуващите категории, staff роли, панел и политиката за историята.
- Да запазим ли опционален XP/leaderboard и един server counter, или само полезни статистики?
- Предложен ред: Ticket System веднага след Core, следван от Voice и Party. Другите P1 модули остават в плана.
- В каква среда ще работи 24/7 и кои съществуващи канали/роли ще използва?
