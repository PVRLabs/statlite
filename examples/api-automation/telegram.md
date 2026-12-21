# Telegram application health alerts

Use a private chat or group to receive alerts and recoveries. First complete
the [shared setup](alerts.md#prepare-the-account) as the scheduling user.

## 1. Create your bot

Open [@BotFather](https://t.me/BotFather) in Telegram Web or a Telegram app.
Send `/newbot`, then follow BotFather's prompts:

- Choose a display name, such as `My App Alerts`.
- Choose an available username ending in `bot`, such as `my_app_alerts_bot`.
- Save the token BotFather gives you privately. The token lets a program act
  as your bot; treat it as a password.

You create your own bot; there is no shared StatLite notification bot.
Success means BotFather confirms creation and supplies a link to your new bot
and its token. See Telegram's [bot setup guide](https://core.telegram.org/bots/features#botfather).

Open `$HOME/.config/statlite-alerts/health.env` in an editor and save this
assignment, replacing the placeholder with your token:

```sh
TELEGRAM_BOT_TOKEN='replace-in-editor'
```

Do not paste the token into shell commands, shell history, logs, or repository
files. Do not enable shell tracing (`set -x`) or curl verbose logging. Rotate
the token through BotFather if it is exposed. This file is sourced as shell
code, so only its owner should be able to edit it.

## 2. Start a conversation with your bot

Follow the link BotFather supplied, or search Telegram for your new bot's
username. Open that bot, not BotFather, and send `/start` in the private chat.
This allows the bot to send you messages and makes your chat ID discoverable
through `getUpdates`. The bot won't reply to `/start`; it only sends
notifications through this recipe.

Success at this step is seeing your own `/start` message in the correct bot's
chat. No reply is expected. Leave that chat available to check the first alert.

## 3. Find your chat ID

The **bot token** identifies and authorizes your bot. The **chat ID** identifies
where it should send notifications. They are different values; do not put the
bot username or token in `TELEGRAM_CHAT_ID`.

As the scheduling user, run the following command to read recent messages
through Telegram's [getUpdates API](https://core.telegram.org/bots/api#getupdates).
It loads the token from the protected file and passes the token-bearing URL
to curl through stdin, keeping it out of process arguments. Output contains
chat IDs and types, not tokens.

```sh
set -a
. "$HOME/.config/statlite-alerts/health.env"
set +a
printf 'url = "https://api.telegram.org/bot%s/getUpdates"\n' "$TELEGRAM_BOT_TOKEN" |
  curl -q --config - --silent --fail --max-time 20 2>/dev/null |
  jq '.result[] | .message.chat? // empty | {id, type, title}'
```

For the private chat, expect a result shaped like this (the ID is illustrative):

```json
{"id": 123456789, "type": "private", "title": null}
```

A null title is normal for a private chat. Copy your own numeric `id` and add
this assignment to `health.env` using your editor:

```sh
TELEGRAM_CHAT_ID='replace-with-your-numeric-chat-id'
```

Success means you found a `private` chat entry and saved its ID alongside the
token. If several private chats appear, use a bot dedicated to this setup
and identify your conversation before choosing an ID.

If nothing appears, send a fresh `/start` to your bot and rerun the command.
Telegram keeps pending updates for no longer than 24 hours. Use a dedicated
bot with no webhook or other update consumer, otherwise updates may be
consumed elsewhere. If curl fails, check the saved token and network access;
never print the token to diagnose it.

## 4. Test delivery

Add this setting alongside the bot token and chat ID in `health.env`:

```sh
NOTIFIER='notify-telegram.sh'
```

Run the [shared delivery test](alerts.md#test-delivery) and confirm both
messages arrive in your chat. Then [configure and schedule the checks](alerts.md#configure-the-checks).
Existing launchers that call `notify-telegram.sh check-command` directly can
continue using their existing settings and state. Keep `notify-common.sh`
beside the notifier when upgrading.

<img src="img/telegram-alert-recovery.webp" width="420" alt="Telegram chat showing a StatLite collection-failure alert followed by recovery with application health UP, labelled my-app health on my VPS (pvrlabs-prod-01).">

Example collection-failure alert followed by recovery, captured during a
controlled test. Screenshot cropped for space. The server label is
illustrative. Create your own bot;
StatLite Example Bot is the bot used for this example.

## Optional: send to a group chat

Instead of the private-chat path, add your own bot to a group and allow it to
send messages. A plain group without topics is simplest. Send
`/start@YourBotUsername` in that group, then run the same `getUpdates` command
from step 3. Choose the entry with your group's title and type `group` or
`supergroup`, and save its numeric ID in the protected config. Group IDs are
negative; preserve the minus sign.

Use a separate config, launcher and state file for the group destination,
then repeat the first-alert and recovery test in that group before scheduling.
Success means both messages appear in the intended group, not just your
private chat.

## Message behavior and troubleshooting

Telegram defaults to `ALERT_DETAIL=full` to preserve the first line of
trusted check output. Set `ALERT_DETAIL=summary` in `health.env` to limit
details, especially for shared chats. Review
[notification detail and privacy](alerts.md#notification-detail). Telegram messages use plain text and are capped at 4,000
characters. Delivery uses
[sendMessage](https://core.telegram.org/bots/api#sendmessage).

Review your integration's health strings before forwarding them. Use the
[shared guide](alerts.md) for check semantics, retries and troubleshooting.
