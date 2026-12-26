# Crusader Bot 3000 for Windows

Run **CrusaderBot3000.exe** and leave the console window open. The browser opens a local control panel at http://127.0.0.1:38764. Closing the tab leaves the process running. Use Quit for a clean exit. Only run it on a trusted Windows account, since other processes on the same PC can reach the console.

## First run

1. Use a separate test server and bot application with bot and applications.commands access. Do not start the Java and Go bots with the same token.
2. Enter the test server ID, select EN or BG and save. Leave both optional pairs empty to test the basic commands.
3. Enter the **bot token** locally or supply DISCORD_TOKEN in the process environment. Never paste the token into chat or commit it. The app stores only settings and channel ownership in %APPDATA%/CrusaderBot3000/desktop.db.
4. Start, wait for Running, then Check IDs. This validates identifiers, not every permission. Publish commands upserts guild commands of the same name. Unrelated commands are preserved. Previously registered commands are not removed automatically.
5. Try /hub, /setup and /admin. The latter two require Manage Server. /admin reports the bot's permissions at the invocation location. /setup is a read-only overview. Change settings by stopping, saving and starting again.

## Optional modules

Voice Hub starts listening on Start when both entry voice channel and temporary category IDs are saved. Use a dedicated category with tested permissions. Members joining the entry are moved to one room per owner. The bot checks its own saved room IDs and matching parent before cleanup. Empty rooms expire after at least 60 seconds. A room can remain if the process stops, permissions change or storage fails. The bot never connects to audio.

Private tickets require a separate category ID and trusted staff role ID. Publish /ticket after enabling. It opens or locates a text channel restricted to the requester, bot, staff role and administrators. Verify with a second member before use. Staff close by deleting the test channel manually while the bot is online. No transcript is created. If channels are deleted offline, stale ownership records may need manual reconciliation.

Grant View Channel, Send Messages and Read Message History where needed. Voice requires Move Members and Connect at source and destination. Channel creation needs Manage Channels. Ticket overrides need Manage Permissions and the permissions being delegated. Test without Administrator. Limit access to dedicated categories. Bot actions can affect Discord immediately after Start if modules are configured.

## Build and verification

With Go matching go.mod, run go mod verify, go test ./..., go vet ./... and go build -trimpath -ldflags="-s -w" -o CrusaderBot3000.exe . from the repository root. No external SQLite server or Java installation is needed for this version. Set CB_HEADLESS=1 to suppress browser launch.

This is the first desktop build. Advanced room controls, ticket close and transcript workflow, full Discord setup wizard, Party Finder, Twitch, moderation automation and XP remain in the [roadmap](docs/ROADMAP-2027.md). The historical Java project is preserved.

