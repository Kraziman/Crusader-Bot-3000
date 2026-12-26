# Crusader Bot 3000 · staging guide

This branch is for a separate test Discord application and server. No cutover is approved. Free Stuff, the original Tickets integration, and the historical Java bot stay untouched.

## Run locally

Open CrusaderBot3000.exe. The executable serves the embedded console at http://127.0.0.1:38764 on this computer only. Closing the tab leaves it running. Quit closes it. Use a trusted account because local processes can reach this interface.

The application starts offline. Enter the test server ID, language (EN or BG), and optionally the staff role, ticket category and voice IDs. Save before starting. Enter the test bot token locally or set DISCORD_TOKEN for the process. Do not share it. The SQLite database at %APPDATA%/CrusaderBot3000/desktop.db stores settings, ownership and operational data without the token. Back it up while stopped. No real data belongs in Git.

Start opens the gateway. Previously configured modules can act immediately. Check IDs validates the bot, core categories and permissions. Publish commands upserts commands in the selected guild. It does not remove other commands. Avoid using the same application for two deployments. No Administrator permission is needed.

## Configure in Discord

Use /setup, choose a button, enter a value, review the private response, then press Confirm. The latest pending change per administrator is applied. Use off to disable. The same flow works with /setup action:KEY VALUE then /setup action:confirm. Export shows nonsecret configuration. /admin shows uptime, configured modules, permission checks for this location and unconfirmed deliveries. Server ID, staff role, ticket category, voice IDs and base language are host-controlled. English is the command language. Bulgarian translations cover the main guide and several responses, not every tool.

| Key | Value |
|---|---|
| recruit | Ordinary membership role ID. Required for public source checks |
| party | Public text channel ID for group and event cards |
| ideas | Public text channel ID for suggestions |
| news | Approved announcement destination ID |
| live | Creator channel ID, optional Twitch integration |
| activity | Comma-separated public channel IDs. Exclude staff, private, ticket and sensitive spaces |
| highlights | Public text destination for staff-selected highlights |
| status | Channel for a single activity card, updated at most every 15 minutes |
| retention | Staff case lifetime in days, 1–365, default 30 |
| categories | Comma-separated ticket labels, up to 30 characters. Default help,bug,issue,project |
| xp | on enables optional cooldown-based XP without roles |
| stream | on permits the voice stream preset |
| links | Public community URLs |

## Member guide

In slash commands, enter examples after the command in the action field. /hub opens the private launch panel.

- /room opens controls from a temporary room. Join the entry channel to create one. Try rename Raid, limit 5, locked, hidden, public, gaming, casual, stream, invite USER_ID, block USER_ID, transfer USER_ID or claim. Configure a trusted staff role for privacy controls. Public restores the category role rules. Explicit member overrides persist. The stream preset warns participants and does not record audio. Empty rooms expire after at least a minute.
- /party create WoW | Dungeon | tank:1,heal:1,dps:3 | 60. Any game name is accepted. Use buttons to join, leave, link the host's current temporary room or close. Seats are FIFO per role. The host can link an existing room. Empty room cleanup is independent of registration.
- /event create Raid | UNIX_START | tank:2,healer:4,dps:14 | Discord | 7. Staff only. Enter a future Unix timestamp in seconds. Use 0 for no repetition. External-location events last two hours. Repeats create the next native event when registration expires. Use /event cancel ID for active bot registrations.
- /ticket asks for a category and details. A private channel is created with member, staff and bot access. Administrators bypass channel restrictions. One active case per requester.
- /suggest post TEXT creates a suggestion with reactions. Staff can use status MESSAGE_ID Planned RESPONSE. Other states are Reviewing, Done and Declined.
- /profile shows private counts. Actions include stats, games TEXT, leaderboard and forget confirm. Erasure covers personal counters, preferences and queued deliveries. Staff cases, public posts, party seats and Discord channels have separate lifetimes. Statistics store daily counts for 30 days. Voice counts are minute samples of known, non-deafened human participants in groups outside AFK. Offline intervals are missing. No message content is saved by the analytics module.
- /notify on game:WoW or on twitch, on events, on releases, on news. Use off TOPIC to opt out. quiet 22 7 uses UTC. clear removes quiet hours. digest batches up to eight feed items per day at 18 UTC or the next nonquiet hour. instant returns to direct delivery. /remind 30 Check raid sends a personal DM. /links and /stream show configured links and last known creator status.
- /news get NAME retrieves a tag. /highlight remove SOURCE_MESSAGE_ID lets the original author remove a linked highlight.

## Staff operations

- /support panel publishes or updates a persistent ticket button. /support inbox lists cases. Inside a tracked channel use claim, add USER_ID, remove USER_ID, close REASON or reopen. An existing open ticket blocks reopening another. Closed channels remain for review. The case retention setting does not delete Discord channels. /support transcript requires staff plus Manage Server, explicit retention and CB_TRANSCRIPTS=1. It shows a private, length-limited preview of up to 50 accessible messages. No automatic transcript archive or import is performed.
- Use the Report user or Report message context menu. /staff cases shows recent incidents privately to trusted staff. Use a separate reporting process for complaints against staff with access to this inbox.
- /staff warn USER_ID REASON, timeout USER_ID REASON (10 minutes), ban or unban. Confirm within 60 seconds with /staff confirm. Use cancel to discard. The acting member needs the relevant permission. Member actions check moderator and bot hierarchy.
- /staff purge COUNT (2–25 recent messages, excluding bots and pins) or lock REASON / unlock REASON previews a channel action. Use apply within 45 seconds. Requires staff, Manage Server, relevant channel rights and a Recruit-visible channel. Lock restricts the Recruit role only. Individual or additional role grants can still allow posting. Unlock refuses to overwrite a changed restriction.
- /staff clear-missing CHANNEL_ID clears a stale ownership record after checking the channel listing. Verify the channel was genuinely deleted first. Never clear merely because the bot lost visibility.
- /news preview TEXT then publish or schedule MINUTES. Use edit MESSAGE_ID TEXT for tracked announcements. tag NAME TEXT defines a reusable answer. /highlight post MESSAGE_ID shares only a link from an approved public channel. No automatic scraping.
- Native Discord onboarding, role menus, AutoMod, polls and pinned resources remain in use.

## Permissions and integrations

Grant View Channel, Read Message History and Send Messages only where needed. Add reactions for ideas. Voice management requires Manage Channels, Connect, Move Members and Manage Permissions at relevant locations. Ticket creation requires Manage Channels and Manage Permissions. Restrict changes to dedicated categories. Events require Create Events. Grant Moderate Members, Ban Members, Manage Messages or Manage Permissions only for enabled staff actions. Test a nonstaff account and a second ticket owner before rollout.

Optional environment variables belong on the host. CB_JOIN_ALERTS=1 needs the privileged Members intent and records bursts of eight joins per minute without auto-bans. CB_TRANSCRIPTS=1 needs Message Content access. Neither is needed for routine analytics. CB_PUBLIC_RELEASES=OWNER/REPO checks public GitHub releases hourly without authentication. TWITCH_CLIENT_ID and TWITCH_USER_TOKEN enable NotKraziman EventSub WebSocket subscriptions when live is configured. Supply a valid matching user token and replace expired credentials. See https://dev.twitch.tv/docs/eventsub/handling-websocket-events/ . Feed failures must be checked in staging. Pending deliveries persist. Unconfirmed sends are flagged rather than blindly retried.

## Verification and release gates

Run go mod verify, go test -cover ./..., go vet ./..., and go build -trimpath -ldflags="-s -w" -o CrusaderBot3000.exe . with the toolchain in go.mod. CI runs a Linux race test and builds a Windows artifact. CB_HEADLESS=1 suppresses browser opening. Tests use in-memory SQLite, test files, mock Discord REST and injected HTTP responses.

Before live rollout validate real command permissions, private ticket visibility and closure, category access, moderator hierarchy, voice moves, reconnection, deleted channels, event scheduling, Twitch authorization and DM restrictions in an isolated test server. No production migration is automated. A ten-minute Linux resource profile, complete bilingual copy and optional post-pilot additions remain separate acceptance work. Keep the existing Tickets integration until migration is approved.
