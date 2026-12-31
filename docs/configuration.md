# Configuration

Each plugin reads its own folder:

| Folder | Files | Plugin |
| --- | --- | --- |
| `simplecloud-connection/` | `config.yml`, `commands.yml`, `messages.yml` | Connection |
| `simplecloud-command/` | `messages.yml` | Command |
| `simplecloud-proxy-essentials/` | `config.yml`, `messages.yml`, `layout/*.yml`, `layout/server-icons/*` | Proxy Essentials |

They are the same folders as on Velocity. Missing files are created with
defaults on startup; existing files are never changed. The comments in the
default files explain every setting. Gate's own proxy settings are in the
separate root `config.yml`.

`SIMPLECLOUD_GATE_CONFIG_DIR` sets another path for the Connection folder. The
other folders are then created next to it. With
`SIMPLECLOUD_GATE_CONFIG_DIR=/configs/connection`, for example, Proxy Essentials
uses `/configs/simplecloud-proxy-essentials`.

A changed YAML file is loaded within a few seconds, or right away with
`/connection reload`, `/cloud reload`, or `/scproxy reload`. If a file is broken,
the reason is logged and the old settings stay in use. Only
`registration.enabled` needs a restart.

## SimpleCloud API

All plugins share one connection to SimpleCloud, with settings from environment
variables:

| Variable | Default | Description |
| --- | --- | --- |
| `SIMPLECLOUD_NETWORK_ID` | `default` | SimpleCloud network ID |
| `SIMPLECLOUD_NETWORK_SECRET` | none | Network secret |
| `SIMPLECLOUD_CONTROLLER_URL` | `https://controller.simplecloud.app` | Controller REST URL |
| `SIMPLECLOUD_NATS_URL` | `wss://nats.simplecloud.app:443` | Controller event URL |
| `SIMPLECLOUD_COMPONENT` | `simplecloud-gate` | Component header |

If SimpleCloud can't be reached, the proxy starts anyway and keeps trying. After
a lost connection, it loads the servers again.

SimpleCloud sets `SIMPLECLOUD_UNIQUE_ID` for the proxies that it starts. Without
it, Proxy Essentials always uses `initial-state` and `initial-layout`, and
`<online_players>` only counts the players of this proxy.

## Permissions

Gate has a permission list in its root `config.yml`. This gives an owner all
SimpleCloud commands and lets them join during maintenance:

```yaml
config:
  requireBuiltinCommandPermissions: true
  permissions:
    default:
      - gate.command.server
    players:
      "00000000-0000-0000-0000-000000000000": # the player's UUID
        - simplecloud.*
        - gate.command.*
```

`default` applies to everybody who isn't in `players`. Names also work as keys,
but only use them with `onlineMode: true`. A Gate plugin of yours can decide
about permissions as well.

Set `requireBuiltinCommandPermissions` to `true` in production. Without it, Gate
lets every player use `/send` and `/glist`, which need a permission on Velocity.
`/server` is open to everybody on Velocity, which `gate.command.server` in
`default` does here.

| Permission | Allows |
| --- | --- |
| `simplecloud.connection.reload` | `/connection reload` |
| `simplecloud.command.use` | `/cloud` with the list of commands |
| `simplecloud.command.group.<list\|info\|start\|stop>` | `/cloud group …` |
| `simplecloud.command.server.<list\|info\|start\|stop>` | `/cloud server …` |
| `simplecloud.command.player.<list\|info\|send\|message>` | `/cloud player …` |
| `simplecloud.command.reload` | `/cloud reload` |
| `simplecloud.proxy-essentials.command.help` | `/scproxy` with the list of commands |
| `simplecloud.proxy-essentials.command.reload` | `/scproxy reload` |
| `simplecloud.proxy-essentials.command.joinstate.<help\|info\|set>` | `/scproxy joinstate …` |
| `simplecloud.proxy-essentials.command.layout.<help\|info\|set>` | `/scproxy layout …` |
| `simplecloud.proxy-essentials.join.maintenance` | Joining during maintenance |
| `simplecloud.proxy-essentials.join.full.public` | Joining a full network |

`player.send` is also for `/cloud player sendall` and `sendfrom`, and
`joinstate.info` for `/scproxy joinstate list`. The last two permissions come
from the join states in `config.yml` and can be changed there.

## Connection

### Registration

Dynamic servers use `<group>-<numerical_id>` by default; persistent servers use
`<name>`. The available placeholders are `<group>`, `<name>`,
`<numerical_id>`, `<id>`, and every server property. Property keys are lowercased
and characters outside `a-z`, `0-9`, and `_` become `_`.

When registration is enabled, the plugin clears Gate's static server registry,
adds `registration.additional-servers`, loads all game servers that are
AVAILABLE or INGAME, and then follows their changes. Standalone servers are
skipped.

### Connections and matchers

Each connection selects servers through a matcher: `EQUALS`, `CONTAINS`,
`STARTS_WITH`, and `ENDS_WITH` ignore the case. `REGEX` and `PATTERN` are the
same and must match the whole name. `GREATER_THAN` compares numbers.

Rules can be `PERMISSION` or `ENV`, can be negated, and can define a
`bypass-permission`. They also apply to address routes.

Targets are evaluated by descending priority. If multiple servers match one
connection, the server with the fewest players connected to this Gate instance
is selected. Servers that are stopping are never selected. A kicked player isn't
sent to a server again that has already refused them.

### Commands

`commands.yml` creates proxy commands such as `/lobby` with aliases. Commands
support multiple prioritized targets, `from` restrictions, and their own
permission.

## Command

`/cloud`, with the aliases `/sc` and `/simplecloud`, manages groups, servers, and
players. `<group|ps>` says whether the target is a group or a persistent server.

| Command | Description |
| --- | --- |
| `/cloud group list` | List all groups |
| `/cloud group info <group>` | Show a group |
| `/cloud group start <group> [count]` | Start servers of a group |
| `/cloud group stop <group> [id]` | Stop servers of a group |
| `/cloud server list [group]` | List the running servers |
| `/cloud server info <group> <id>` | Show a server |
| `/cloud server start <group>` | Start a new server |
| `/cloud server stop <group> <id>` | Stop a server |
| `/cloud player list [<group\|ps> <target>]` | List the online players |
| `/cloud player info <player>` | Show a player |
| `/cloud player send <player> <group\|ps> <target>` | Send a player to a target |
| `/cloud player sendall <group\|ps> <target>` | Send all players to a target |
| `/cloud player sendfrom <source> <group\|ps> <target>` | Move the players of a source |
| `/cloud player message <player> <message>` | Send a player a message |
| `/cloud reload` | Reload the messages |

## Proxy Essentials

| Command | Description |
| --- | --- |
| `/scproxy joinstate list` | List the join states and the permissions to join |
| `/scproxy joinstate info` | Show the join states of all groups and persistent servers |
| `/scproxy joinstate info <group\|ps> <target> [id]` | Show the join state of a target |
| `/scproxy joinstate set <group\|ps> <target> <joinstate> [id]` | Change the join state of a target |
| `/scproxy layout info [group]` | Show `initial-layout` or the layout of a group |
| `/scproxy layout set <group> <layout>` | Change the layout of a group |
| `/scproxy reload` | Reload the configuration |

Join states and layouts are saved as properties in SimpleCloud, so all proxies
use them, whether they run on Gate or Velocity. To close the network, set the
join state of the proxy group:

```text
/scproxy joinstate set group proxy maintenance
```

The server list shows the first of these layouts that exists:

1. the layout of the domain that the player uses, from `domains`
2. `forced-motd-layout` of the proxy's join state
3. the layout set with `/scproxy layout set`
4. `initial-layout`

All times in the files are in ticks of 50 milliseconds.

## Text

Texts use [MiniMessage][minimessage] with all of its tags. The `palette` in
`messages.yml` adds color tags such as `<brand>`, and `variables` adds texts such
as `<prefix>`.

Proxy Essentials has more tags:

| Tag | Description |
| --- | --- |
| `<online_players>`, `<max_players>` | Player count |
| `<server_name>`, `<ping>` | Server and ping of the player, in the tab list |
| `<date>`, `<time>` | Current date and time, also with a pattern as in `<date:'HH:mm'>` |
| `<env:NAME:default>` | Environment variable |
| `<smallcaps>` | Text in small capital letters |
| `<center>` | Centers a line of the server list |

## Moving from Velocity

Copy the three folders from Velocity's `plugins/` next to the Gate binary. They
work without changes. Version 1 configs of the Connection plugin require
conversion before use.

Set up what isn't part of the plugins in Gate's root `config.yml`: the address,
player forwarding, online mode, and [permissions](#permissions). LuckPerms and
other Java plugins don't run on Gate.

These things are different on Gate:

- There is no console to run commands in. Use them in the game.
- Gate has its own texts for `/server`, kicks, failed connections, and commands
  with wrong or missing arguments. They are always in English.
- `/cloud`, `/scproxy`, and `/connection` are case-sensitive.
- Names of servers can only have the characters that Gate allows. Others are
  logged and not registered.
- `REGEX` doesn't support possessive quantifiers, `\Q…\E`, and intersections of
  character classes.
- Patterns of `<date>` and `<time>` don't support time zones and the letters `B`
  and `p`.
- The click actions `open_file` and `show_dialog` don't work.
- Clients with Minecraft 1.20.3 or newer don't see backslashes in texts.
- While `version.name` is enabled in a layout, clients with Minecraft 1.16.0 only
  see the 16 standard colors in the server list.
- If the server list isn't changed by a layout, Gate's defaults are shown instead
  of Velocity's.

[minimessage]: https://docs.papermc.io/adventure/minimessage/format/
